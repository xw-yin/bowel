package main

// Day and night over the map, how its land stands out near you and the
// exits, and the part of it that goes on behind the title bar.

import (
	"image"
	"image/color"
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// mapNightStep is how often the night moves on: 1.25° of longitude a time.
const mapNightStep = 5 * time.Minute

// sun is where the sun is overhead at a moment, in radians.
type sun struct{ lon, sinDecl, cosDecl float64 }

func sunAt(at time.Time) sun {
	const rad = math.Pi / 180
	at = at.UTC()
	day := float64(at.YearDay())
	hours := float64(at.Hour()) + float64(at.Minute())/60
	decl := -23.44 * math.Cos(2*math.Pi*(day+10)/365) * rad
	// The equation of time, in minutes: the sun runs up to a quarter of
	// an hour ahead of the clock, or behind it.
	b := 2 * math.Pi * (day - 81) / 364
	eot := 9.87*math.Sin(2*b) - 7.53*math.Cos(b) - 1.5*math.Sin(b)
	return sun{lon: -15 * (hours - 12 + eot/60) * rad, sinDecl: math.Sin(decl), cosDecl: math.Cos(decl)}
}

// night is how dark it is at a place, in degrees: 0 by day, 1 by night,
// easing between them over a twilight wider than the real one, so that the
// map shows no edge.
func (s sun) night(lat, lon float64) float32 { return s.row(lat).at(s.hour(lon)) }

// sunRow is the sun over one latitude, and hour how near noon a longitude
// is, from -1 to 1: a picture of the night works out each once for a row or
// a column of it.
type sunRow struct{ up, swing float64 }

func (s sun) row(lat float64) sunRow {
	sin, cos := math.Sincos(max(-90, min(lat, 90)) * math.Pi / 180)
	return sunRow{up: sin * s.sinDecl, swing: cos * s.cosDecl}
}

func (s sun) hour(lon float64) float64 { return math.Cos(lon*math.Pi/180 - s.lon) }

func (r sunRow) at(hour float64) float32 {
	alt := math.Asin(max(-1, min(r.up+r.swing*hour, 1))) * 180 / math.Pi
	return 1 - smooth(float32((alt+20)/34))
}

// smooth eases t from 0 to 1.
func smooth(t float32) float32 {
	t = max(0, min(t, 1))
	return t * t * (3 - 2*t)
}

// mapFrame is the map's box as it is painted, and what is around it: how
// far it goes on above, behind the title bar, and whether its left side is
// the window's. Its right side always is.
type mapFrame struct {
	ui.Rect
	above float32
	left  bool
}

// all is the box with what goes on above it.
func (f mapFrame) all() ui.Rect {
	return ui.Rect{X: f.X, Y: f.Y - f.above, W: f.W, H: f.H + f.above}
}

// head is the part above the box.
func (f mapFrame) head() ui.Rect { return ui.Rect{X: f.X, Y: f.Y - f.above, W: f.W, H: f.above} }

// rise is how much shows at y of what goes on above the box, less and less
// up to the window's top.
func (f mapFrame) rise(y float32) float32 {
	if f.above <= 0 || y >= f.Y {
		return 1
	}
	return smooth((y - f.Y + f.above) / f.above)
}

// fade is how much of the ground shows at (x, y): it runs out over reach
// DIPs to the sides where the map meets another cell.
func (f mapFrame) fade(x, y, reach float32) float32 {
	return f.fadeX(x, reach) * f.fadeY(y, reach)
}

func (f mapFrame) fadeX(x, reach float32) float32 {
	if f.left {
		return 1
	}
	return smooth((x - f.X) / min(reach, f.W*.25))
}

func (f mapFrame) fadeY(y, reach float32) float32 {
	reach = min(reach, f.H*.3)
	k := smooth((f.Y+f.H-y)/reach) * f.rise(y)
	if f.above <= 0 {
		k *= smooth((y - f.Y) / reach)
	}
	return k
}

// mapShade is the night over the map's ground: a small picture of it,
// stretched over the map, made again as the map moves or time passes.
type mapShade struct {
	frame mapFrame
	pr    projection
	at    time.Time
	on    float32

	sun    sun
	col    style.Color
	alpha  float32 // where it is darkest
	bitmap *ui.Bitmap
}

// nightReach is how far from the map's sides the night runs out.
const nightReach = 120

// where is the place at (x, y) on a map of pr in f.
func (f mapFrame) where(pr projection, x, y float32) (lat, lon float64) {
	return pr.lat1 - float64((y-f.Y)/f.H)*(pr.lat1-pr.lat0), pr.lon0 + float64((x-f.X)/(f.W*pr.spanOr1()))*(pr.lon1-pr.lon0)
}

// update has the shade fit the map. on is how much it shows, 0–1.
func (s *mapShade) update(f mapFrame, pr projection, at time.Time, ground, ink style.Color, on float32) {
	col, alpha := ink, float32(.036) // a tint of the ink on paper
	if darkGround(ground) {
		col, alpha = style.RGB(0, 0, 6), .34
	}
	if s.bitmap != nil && s.frame == f && s.pr == pr && s.at.Equal(at) && s.on == on && s.col == col {
		return
	}
	s.frame, s.pr, s.at, s.on, s.col, s.alpha = f, pr, at, on, col, alpha*on
	s.sun = sunAt(at)
	const step = 8
	a := f.all()
	w, h := max(2, int(a.W/step)), max(2, int(a.H/step))
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	hours, fades := make([]float64, w), make([]float32, w)
	for x := range w {
		px := a.X + (float32(x)+.5)*a.W/float32(w)
		_, lon := f.where(pr, px, a.Y)
		hours[x], fades[x] = s.sun.hour(lon), f.fadeX(px, nightReach)
	}
	for y := range h {
		py := a.Y + (float32(y)+.5)*a.H/float32(h)
		lat, _ := f.where(pr, a.X, py)
		row, fade := s.sun.row(lat), s.alpha*f.fadeY(py, nightReach)
		for x := range w {
			k := row.at(hours[x]) * fades[x] * fade
			img.SetNRGBA(x, y, color.NRGBA{col.R, col.G, col.B, uint8(k*255 + .5)})
		}
	}
	s.bitmap = ui.NewBitmap(img)
}

// alphaAt is how strong the shade is at (x, y).
func (s *mapShade) alphaAt(x, y float32) float32 {
	lat, lon := s.frame.where(s.pr, x, y)
	return s.alpha * s.sun.night(lat, lon) * s.frame.fade(x, y, nightReach)
}

// over is ground as the shade leaves it at (x, y).
func (s *mapShade) over(ground style.Color, x, y float32) style.Color {
	if s.bitmap == nil {
		return ground
	}
	return ground.Mix(s.col, s.alphaAt(x, y))
}

// paint lays the shade over the map and what goes on above it.
func (s *mapShade) paint(pt *ui.Painter) {
	if s.bitmap != nil && s.alpha > 0 {
		pt.ImageRegion(s.bitmap, ui.Rect{}, s.frame.all())
	}
}

func darkGround(c style.Color) bool {
	return .3*float32(c.R)+.6*float32(c.G)+.1*float32(c.B) < 110
}

// mapGlow is a place the land stands out around, within r DIPs or so, in
// its color.
type mapGlow struct {
	x, y, r float32
	col     style.Color
}

// landLook is how the land's dots look.
type landLook struct {
	frame mapFrame
	pr    projection
	shade *mapShade
	dot   style.Color
	dark  bool // the ground is
	glows []mapGlow
	quiet []ui.Rect // what they keep clear of
}

// at is the color of the dot at (x, y): fainter by night, clearer and in
// the color of a place near it, and running out at the map's sides.
func (l *landLook) at(x, y float32) style.Color {
	k := l.frame.fade(x, y, 44) * clearOf(l.quiet, x, y)
	if k <= .01 {
		return style.Transparent
	}
	lat, lon := l.frame.where(l.pr, x, y)
	if n := l.shade.sun.night(lat, lon); l.dark {
		k *= 1.5 - n
	} else {
		k *= 1.3 - .75*n
	}
	near, tint := float32(0), style.Color{}
	for _, g := range l.glows {
		d := ((x-g.x)*(x-g.x) + (y-g.y)*(y-g.y)) / (g.r * g.r)
		if d > 6 {
			continue
		}
		if v := float32(math.Exp(-float64(d))); v > near {
			near, tint = v, g.col
		}
	}
	dot := l.dot
	if near > 0 {
		dot = dot.Mix(tint.Alpha(.95), near*.72)
	}
	return dot.Alpha(k * (.78 + .3*near))
}

// clearOf is how much shows at (x, y) of what keeps clear of rects: none
// within 4 DIPs of one, all from 24.
func clearOf(rects []ui.Rect, x, y float32) float32 {
	k := float32(1)
	for _, b := range rects {
		k = min(k, (outside(b, x, y)-4)/20)
	}
	return max(0, k)
}

// mapHead is what the map paints behind the title bar: the land with the
// arcs that rise there, and the comets on them. The map sets how, and the
// home page, which is under the title bar, has the elements.
type mapHead struct {
	land, motion     func(pt *ui.Painter, all ui.Rect)
	landEl, motionEl ui.Element
	bar              []ui.Element // what is on the title bar
	hot              float32      // how far the map's cell is lit under the pointer
}

func (h *mapHead) repaint() {
	for _, e := range []ui.Element{h.landEl, h.motionEl} {
		if e.Valid() {
			e.Repaint()
		}
	}
}

// barRects are the title bar's controls, which the map keeps clear of.
func (h *mapHead) barRects() []ui.Rect {
	var rs []ui.Rect
	for _, e := range h.bar {
		if e.Valid() {
			rs = append(rs, e.LayoutBounds())
		}
	}
	return rs
}

// mapHeadView has the map go on above its cell, box, behind the title bar.
// It covers the cell too, so that it moves and grows with it, but paints
// only above it. It is hidden where the cell isn't under the title bar.
func (u *UI) mapHeadView(box func() ui.Rect, shown func() bool) {
	h := &u.hero.head
	bar := ui.Current().TitleBar()
	above := func() float32 { return max(bar.Get().Height, 50) }
	ui.Show(shown, func() {
		e := ui.Box().Key("map-head").Style(style.Position(style.Absolute),
			style.Left(func() float32 { return box().X }), style.Top(func() float32 { return box().Y - above() }),
			style.Width(func() float32 { return box().W }), style.Height(func() float32 { return box().H + above() }),
			ui.Animate(&ui.Transition{Animation: motion, Position: true, Size: true})).IgnoreInput(true).AccessHidden(true)
		e.Children(func() {
			fill := style.Of(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(style.Fill), style.Height(style.Fill))
			layer := func(key string, paint func() func(pt *ui.Painter, all ui.Rect)) ui.Element {
				return ui.Box().Key(key).Style(fill).IgnoreInput(true).AccessHidden(true).Draw(func(pt *ui.Painter, r ui.Rect) {
					if fn := paint(); fn != nil {
						pt.Clip(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: ui.Untrack(above)}, 0, func() { fn(pt, r) })
					}
				})
			}
			h.landEl = layer("map-head-land", func() func(*ui.Painter, ui.Rect) { return h.land })
			h.motionEl = layer("map-head-motion", func() func(*ui.Painter, ui.Rect) { return h.motion })
		})
		ui.OnCleanup(func() { h.landEl, h.motionEl = ui.Element{}, ui.Element{} })
	})
}
