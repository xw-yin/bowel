package main

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/skinpack"
)

// bakedSkins are the palettes whose window surface has layers that hold
// still, which are baked.
func bakedSkins() map[string]*pal {
	out := map[string]*pal{}
	for i := range skins {
		k := &skins[i]
		for _, p := range []*pal{k.light, k.dark} {
			if p == nil || p.pack == nil {
				continue
			}
			s := p.pack.Surface("window")
			if s == nil {
				continue
			}
			for _, l := range s.Layers {
				if l.Motion == "" || l.Motion == "static" {
					name := k.id
					if p.dark {
						name += "-dark"
					}
					out[name] = p
					break
				}
			}
		}
	}
	return out
}

// bakeable says whether p's window surface, w×h DIPs at scale, has a
// layer that holds still and draws few enough masks to be baked; one of
// more is drawn live (paintLayers).
func bakeable(p *pal, w, h int, scale float32) bool {
	env := &skinpack.Env{Dark: p.dark, Platform: "desktop", Lang: i18n.Lang(), Scale: scale}
	for _, l := range p.pack.Surface("window").Layers {
		if (l.Motion == "" || l.Motion == "static") && p.pack.LayerOn(l, float32(w), float32(h), env) &&
			p.pack.Masks(l, float32(w), float32(h), env) <= bakeMasksMax {
			return true
		}
	}
	return false
}

// windowLayers paints p's window surface over r, from place.
func windowLayers(pt *ui.Painter, r ui.Rect, p *pal, place string) {
	paintLayers(pt, r, p, p.pack.Surface("window").Layers, place, true)
}

// textureImage is p's window surface on its paper, w×h DIPs at scale,
// painted from place once its size has stood still. live paints it as it
// is drawn while a window is resized, not baked.
func textureImage(p *pal, place string, w, h int, scale float32, live bool) *image.RGBA {
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.paper)).Draw(func(pt *ui.Painter, r ui.Rect) {
			if live {
				env := skinEnv(pt, p, r, true)
				for _, l := range p.pack.Surface("window").Layers {
					if p.pack.LayerOn(l, r.W, r.H, env) {
						p.pack.DrawLayer(pt, r, l, env)
					}
				}
				return
			}
			windowLayers(pt, r, p, place)
		})
	}, float32(w), float32(h))
	tt.SetScale(scale)
	tt.Advance(time.Second)
	tt.Frame()
	return tt.Image()
}

// TestBakedTextureLooksLive: a baked surface shows as the surface painted
// live does: its specks, dots and hairlines on the same pixels, at the
// same size, and its gradients within a step of each channel.
func TestBakedTextureLooksLive(t *testing.T) {
	for name, p := range bakedSkins() {
		for _, sz := range [][3]float32{{1180, 760, 2}, {220, 92, 2}, {1180, 760, 1.25}, {1180, 760, 1}} {
			w, h, scale := int(sz[0]), int(sz[1]), sz[2]
			place := "test-baked-" + name
			want := textureImage(p, "", w, h, scale, true)
			got := textureImage(p, place, w, h, scale, false)
			if b := bakes[place+"#0"]; !bakeable(p, w, h, scale) {
				if b != nil {
					t.Fatalf("%s %dx%d: baked, though each layer that holds still has more than %d masks", name, w, h, bakeMasksMax)
				}
			} else if b == nil || b.key.scale != scale {
				t.Fatalf("%s: not baked at scale %v: %+v", name, scale, b)
			}
			if want.Bounds() != got.Bounds() {
				t.Fatalf("%s: bounds %v, want %v", name, got.Bounds(), want.Bounds())
			}
			var far, total int
			for i := 0; i < len(want.Pix); i++ {
				d := int(want.Pix[i]) - int(got.Pix[i])
				if d < 0 {
					d = -d
				}
				total += d
				if d > 24 {
					far++
				}
			}
			mean := float64(total) / float64(len(want.Pix))
			if mean > .35 || far > 20 {
				t.Errorf("%s %dx%d at %v: baked differs from live: mean %.3f per channel, %d channels off by more than 24", name, w, h, scale, mean, far)
			}
			for k := range bakes {
				delete(bakes, k)
			}
		}
	}
}

// TestTextureBakedOnce: a baked surface is painted once, and once more in
// the next paint (for masks the atlas had no room for), not in each frame
// that paints the window whole; resized, it is painted live while the size
// keeps changing, and baked again once it stands still.
func TestTextureBakedOnce(t *testing.T) {
	var calls int
	paint := func(pt *ui.Painter, r ui.Rect, bake float32) { calls++ }
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(pt *ui.Painter, r ui.Rect) { paintBaked(pt, r, "test-once", 1, paint) })
	}, 800, 500)
	calls = 0
	tt.SetScale(2)
	defer delete(bakes, "test-once")
	for i := 0; i < 6; i++ {
		tt.Frame()
	}
	if calls != 2 {
		t.Fatalf("after 6 frames: %d paintings, want 2 (the bake and the one after)", calls)
	}
	for i := 1; i <= 3; i++ {
		tt.Resize(float32(800+10*i), 500)
		tt.Advance(16 * time.Millisecond)
	}
	if calls == 2 {
		t.Fatalf("resizing: no live paintings")
	}
	if k := bakes["test-once"].key; k.w != 1600 {
		t.Fatalf("resizing: baked again at %d px, want the old bake kept (1600)", k.w)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if k := bakes["test-once"].key; k.w != 1660 {
		t.Fatalf("still: baked at %d px, want 1660", k.w)
	}
	before := calls
	for i := 0; i < 5; i++ {
		tt.Frame()
	}
	if calls != before {
		t.Fatalf("still: %d paintings in 5 frames, want 0", calls-before)
	}
}

// BenchmarkTexturePaint is what painting each baked skin's window surface
// over a 1180×760 window at scale 2 costs in a frame that paints the
// window whole, as µs/paint.
//
//	CGO_ENABLED=0 go test -run xxx -bench TexturePaint .
func BenchmarkTexturePaint(b *testing.B) {
	for name, p := range bakedSkins() {
		b.Run(name, func(b *testing.B) {
			place := "bench-" + name
			var spent time.Duration
			var n int
			tt := ui.NewTester(func() {
				ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(pt *ui.Painter, r ui.Rect) {
					t0 := time.Now()
					windowLayers(pt, r, p, place)
					spent += time.Since(t0)
					n++
				})
			}, 1180, 760)
			tt.SetScale(2)
			tt.Advance(time.Second)
			spent, n = 0, 0
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				tt.Frame()
			}
			b.ReportMetric(float64(spent.Nanoseconds())/1e3/float64(max(n, 1)), "µs/paint")
		})
	}
}

// TestBakeDroppedForPlainSkin: a place that turns to a skin baking fewer
// runs lets go of the bitmaps it held.
func TestBakeDroppedForPlainSkin(t *testing.T) {
	p := skinByID("aurora").pal(true)
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(pt *ui.Painter, r ui.Rect) {
			if s := p.pack.Surface("window"); s != nil {
				paintLayers(pt, r, p, s.Layers, "test-drop", true)
			} else {
				paintLayers(pt, r, p, nil, "test-drop", true)
			}
		})
	}, 400, 300)
	tt.SetScale(2)
	defer func() {
		for k := range bakes {
			delete(bakes, k)
		}
	}()
	tt.Frame()
	if bakes["test-drop#0"] == nil {
		t.Fatal("aurora: nothing baked")
	}
	p = skinByID("neon").pal(true)
	tt.Frame()
	if s := p.pack.Surface("window"); s == nil && bakes["test-drop#0"] != nil {
		t.Fatal("neon: aurora's bitmap still held")
	}
}
