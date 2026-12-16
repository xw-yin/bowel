//go:build linux && !android && (amd64 || arm64)

package gl

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/internal/gpu"
	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/scene"
)

// makeClasses has r make the program of every set of classes.
func makeClasses(t *testing.T, r *Renderer) {
	t.Helper()
	for i, set := range classSets {
		r.classes[i] = r.makeClass(set)
		if r.classes[i].program == 0 {
			t.Fatalf("no program of the classes %#b", set)
		}
	}
}

// TestClassesDrawTheSamePixels draws every scene with the program of each
// batch's classes, small batches joined and apart (gpu.Builder.NoJoin),
// with the one holding every class, and with the general one.
func TestClassesDrawTheSamePixels(t *testing.T) {
	cases := []gputest.CullCase{{Name: "opaque scene", Scene: gputest.OpaqueScene(900, 700)},
		{Name: "window fills", Scene: gputest.FillScene(1031, 700)},
		{Name: "reference scene", Scene: gputest.Scene()}, {Name: "transformed scene", Scene: gputest.TransformedScene()},
		{Name: "perspective scene", Scene: gputest.PerspectiveScene()}, {Name: "axis clip scene", Scene: gputest.AxisClipScene()},
		{Name: "card", Scene: gputest.BorderedCardScene(false)},
		{Name: "pixelated sprites", Scene: gputest.SpriteScene(320, 240, 1.5, 2, 30)},
		{Name: "boxes", Scene: gputest.BoxesScene(640, 400, 120, false)},
		{Name: "rows", Scene: gputest.RowsScene(640, 400, 30)},
		{Name: "canvases", Scene: gputest.CanvasScene()}}
	cases = append(cases, gputest.CullCases()...)
	for _, c := range gputest.RingCases() {
		cases = append(cases, gputest.CullCase{Name: "ring " + c.Name, Scene: c.Scene})
	}
	for i, c := range gputest.ShadowCases() {
		cases = append(cases, gputest.CullCase{Name: fmt.Sprint("shadow case ", i), Scene: gputest.ShadowPanelScene(c)})
	}
	for _, c := range gputest.MaskedCases() {
		cases = append(cases, gputest.CullCase{Name: c.Name, Scene: c.Scene})
	}
	variants := []struct {
		name string
		set  func(r *Renderer)
	}{
		{"general", func(r *Renderer) { r.b.NoClasses, r.b.NoClipSkip = true, true }},
		{"joined", func(r *Renderer) {}},
		{"apart", func(r *Renderer) { r.b.NoJoin = true }},
		{"all in one", func(r *Renderer) {
			for i, set := range classSets {
				if set&transformed == 0 {
					r.classes[i] = r.classes[8]
				} else {
					r.classes[i] = r.classes[len(r.classes)-1]
				}
			}
		}},
	}
	for _, api := range apis {
		t.Run(api.name, func(t *testing.T) {
			for _, c := range cases {
				t.Run(c.Name, func(t *testing.T) {
					read := offscreen(t, api.es, c.Scene.Width, c.Scene.Height)
					var general []byte
					for _, v := range variants {
						r, err := New()
						if err != nil {
							t.Fatal(err)
						}
						makeClasses(t, r)
						made := r.classes
						v.set(r)
						c.Scene.EachCanvas(func(img *scene.Image) { img.Changed() })
						if err := r.Render(c.Scene); err != nil {
							t.Fatal(err)
						}
						pix := read()
						r.classes = made
						r.Release()
						if general == nil {
							general = pix
							continue
						}
						n, most := 0, 0
						for i := range pix {
							if d := max(int(pix[i])-int(general[i]), int(general[i])-int(pix[i])); d != 0 {
								n, most = n+1, max(most, d)
							}
						}
						// Drivers round the programs apart.
						if most > 1 {
							t.Errorf("%s: %d bytes differ from the general program's, by %d at most", v.name, n, most)
						}
					}
				})
			}
		})
	}
}

// TestPhonePagesDrawWithoutTheGeneralProgram checks that a phone's pages,
// once their programs are made, one in a frame and none in the first, draw
// no batch with the general one, which a phone's GPU runs several times
// slower (Bowel #548).
func TestPhonePagesDrawWithoutTheGeneralProgram(t *testing.T) {
	for _, c := range gputest.PageCases() {
		t.Run(c.Name, func(t *testing.T) {
			offscreen(t, true, c.Scene.Width, c.Scene.Height)
			r, err := New()
			if err != nil {
				t.Fatal(err)
			}
			defer r.Release()
			made := func() (n int) {
				for _, p := range r.classes {
					if p.program != 0 {
						n++
					}
				}
				return n
			}
			for frame := range len(classSets) + 1 {
				was := made()
				if err := r.Render(c.Scene); err != nil {
					t.Fatal(err)
				}
				if n := made() - was; n > 1 || frame == 0 && n != 0 {
					t.Errorf("frame %d made %d programs", frame, n)
				}
			}
			if len(r.b.Batches) == 0 {
				t.Fatal("nothing drawn")
			}
			for i := range r.b.Batches {
				if bt := &r.b.Batches[i]; bt.Class == gpu.ClassGeneral && bt.Joined == 0 || r.batchKey(i)>>1 == uint64(r.program) {
					t.Errorf("batch %d, of the classes %#b, draws with the general program", i, bt.Classes())
				}
			}
		})
	}
}
