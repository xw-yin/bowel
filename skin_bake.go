package main

// Baked layers. What a skin draws is painted in every frame that paints
// the window whole: about once a second at rest, but in every frame of an
// animation, as a cell of the board opening. Its layers that hold still
// (motion "static"), which may be thousands of specks, strips or dots,
// are painted once into a bitmap of the GPU (ui.Canvas), which those
// frames draw as one image: painted again only when what they show
// changes, their skin, its colors, the size of what they cover or the
// display's scale. While that size keeps changing, as a window is
// resized, they are painted as they were, and baked once it has stood
// still a moment.

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// bakeSettle is how long the size of what a texture covers must stand
// still before it is baked at that size.
const bakeSettle = 250 * time.Millisecond

// bakeKey is what a baked texture shows: the colors its painting reads,
// and its size in pixels at its scale.
type bakeKey struct {
	look  uint64
	w, h  int
	scale float32
}

// baked is the texture baked in one place, as the main window or a card
// of the skin picker.
type baked struct {
	key bakeKey
	cv  *ui.Canvas
	// sized is the size last asked for, and since when.
	sized bakeKey
	since time.Time
	// again says it is to be baked once more in the next paint: the masks
	// of a bake's paths may find no room in the atlas, which the runtime
	// makes room in for the frame it paints next (MyGo v0.11.1 says nothing
	// of it to a canvas's painter), and a bake that missed some would show
	// without them for as long as it is kept. It is how many more times,
	// soon after, without waiting for a frame asked for otherwise: a TV
	// bakes layers of more paths than others (paintLayers), whose masks
	// may take the atlas more frames to find room for.
	again int
}

// bakeAgainAfter is how soon a bake is baked again (baked.again).
const bakeAgainAfter = 40 * time.Millisecond

// bakes are the textures baked by place. Views are built and painted on
// one goroutine.
var bakes = map[string]*baked{}

// clearBakes drops all cached baked skin canvases when the app sits hidden in
// the system tray; they re-bake automatically on the next visible frame.
// Must run on the UI thread.
func clearBakes() {
	clear(bakes)
}

// paintBaked paints, over r, what paint draws, from a bitmap baked for
// place: painted again only when look, a print of what it shows, or the
// size or scale of r changes. paint draws at r, and is given the scale
// it is baked at, 0 when it paints live.
func paintBaked(pt *ui.Painter, r ui.Rect, place string, look uint64, paint func(pt *ui.Painter, r ui.Rect, bake float32)) {
	if r.W <= 0 || r.H <= 0 {
		delete(bakes, place)
		paint(pt, r, 0)
		return
	}
	s := pt.Scale()
	key := bakeKey{look: look, w: int(math.Ceil(float64(r.W * s))), h: int(math.Ceil(float64(r.H * s))), scale: s}
	b := bakes[place]
	if b == nil {
		b = &baked{}
		bakes[place] = b
	}
	now := pt.Now()
	if b.again > 0 && b.cv != nil && b.key == key {
		b.again--
		b.cv.Draw(pt, func(cp *ui.Painter) {
			cp.Transform(ui.Scaling(s, s).Around(0, 0), func() { paint(cp, ui.Rect{W: r.W, H: r.H}, s) })
		})
		if b.again > 0 {
			pt.RepaintAfter(bakeAgainAfter)
		}
	}
	if b.cv == nil || b.key != key {
		if b.sized != key {
			b.sized, b.since = key, now
		}
		// Baked before at another size (same look and scale), and the size still
		// changing: as it was, until it stands still.
		if b.cv != nil && b.key.look == key.look && b.key.scale == key.scale && now.Sub(b.since) < bakeSettle {
			paint(pt, r, 0)
			pt.RepaintAfter(bakeSettle - now.Sub(b.since))
			return
		}
		cv := ui.NewCanvas(key.w, key.h)
		cv.Draw(pt, func(cp *ui.Painter) {
			cp.Transform(ui.Scaling(s, s).Around(0, 0), func() {
				paint(cp, ui.Rect{W: r.W, H: r.H}, s)
			})
		})
		b.key, b.cv = key, cv
		b.again = 1
		if tvPlain() || strings.HasPrefix(place, pickPlace) {
			b.again = 3 // many masks, which the atlas may have no room for at once
		}
		pt.RepaintAfter(bakeAgainAfter)
	}
	pt.Image(b.cv.Bitmap(), ui.Rect{X: r.X, Y: r.Y, W: float32(key.w) / s, H: float32(key.h) / s}, ui.FillBox)
}

// look is a print of the colors a texture is painted in.
func (p *pal) look() uint64 {
	h := uint64(14695981039346656037)
	mix := func(c style.Color) {
		for _, v := range [4]uint8{c.R, c.G, c.B, c.A} {
			h = (h ^ uint64(v)) * 1099511628211
		}
	}
	for _, c := range []style.Color{p.paper, p.ink, p.accent, p.signal, p.good, p.warn} {
		mix(c)
	}
	for _, id := range []string{"default", "ai", "media", "dev", "direct"} {
		mix(p.route[id])
	}
	if p.dark {
		h ^= 1
	}
	return h
}
