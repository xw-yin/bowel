package ui

import (
	"math"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// The plate: what has a remote's focus shows turned over, on a plate of
// the page's ink. What it painted is recolored as a whole after it has,
// so every control shows it alike without knowing of it.

// regionUnder paints the background of region id while the focus is on it.
func (s *spatialNav) regionUnder(p *Painter, id nodeID, box Rect, pr [4]float32) {
	if l := s.look(); l != nil && s.e.focused == id && l.Lift.A != 0 && !s.resting {
		if r := s.e.remote(id); r != nil && r.region != nil {
			least := p.pixelRadii([4]float32{l.LiftRadius, l.LiftRadius, l.LiftRadius, l.LiftRadius})
			for i := range pr {
				pr[i] = max(pr[i], least[i])
			}
			in := min(l.LiftInset, box.W/4, box.H/4)
			box = Rect{box.X + in, box.Y + in, box.W - 2*in, box.H - 2*in}
			p.fillRadii(box, pr, l.Lift, 0, style.Color{})
		}
	}
}

// regionOver paints the veil over region id.
func (s *spatialNav) regionOver(p *Painter, id nodeID, box Rect, pr [4]float32) {
	r := s.e.remote(id)
	l := s.look()
	if r == nil || r.region == nil || l == nil {
		return
	}
	if v := r.veil.now(s.e.clock()); v > 0 {
		p.fillRadii(box, pr, l.Page.Alpha(v), 0, style.Color{})
	}
}

// plate paints the plate under id's box.
func (s *spatialNav) plate(p *Painter, id nodeID, box Rect, radii [4]float32) {
	l := s.look()
	e := s.e
	// Words flush with the box's sides get room on the plate; a small
	// control, as a check box, some all around.
	if left, right := e.inkSides(id, box); box.W > 60 {
		box.X -= max(0, min(10, 10-left))
		box.W += max(0, min(10, 10-left)) + max(0, min(10, 10-right))
	}
	menu := false // its rows touch, above and below
	if x := e.ext[id]; x != nil {
		menu = x.role == RoleMenuItem || x.role == RoleMenuItemCheckBox || x.role == RoleMenuItemRadio
	}
	if box.H < 30 && !menu {
		d := min(5, (30-box.H)/2+2)
		box.X, box.Y, box.W, box.H = box.X-min(d, 5), box.Y-d, box.W+2*min(d, 5), box.H+2*d
	}
	for i := range radii {
		radii[i] = min(max(radii[i], l.Radius), box.H/2)
	}
	if s.moving != nil {
		box = Rect{box.X - 4, box.Y - 2, box.W + 8, box.H + 4}
		p.boxShadow(box, radii, p.pixelRadii(radii), style.BoxShadow{Y: 10, Blur: 26, Spread: -4, Color: style.RGBA(0, 0, 0, .5)})
	}
	p.fillRadii(box, p.pixelRadii(radii), l.Plate, 0, style.Color{})
}

// inkSides returns how far what id shows is from the left and the right of
// its box.
func (e *engine) inkSides(id nodeID, box Rect) (left, right float32) {
	left, right = box.W, box.W
	var walk func(nodeID)
	walk = func(n nodeID) {
		for c := e.n(n).first; c != 0; c = e.n(c).next {
			// What is placed over the rest, as a handle, sits at a side on
			// purpose.
			if e.n(c).flags&flagHidden != 0 || e.style(c).outOfFlow() {
				continue
			}
			if e.n(c).first != 0 {
				walk(c)
				continue
			}
			if r := e.absRect(c); r.W > 0 && r.H > 0 {
				o := e.absRect(id)
				left, right = min(left, r.X-o.X), min(right, o.X+o.W-r.X-r.W)
			}
		}
	}
	walk(id)
	if left == box.W {
		return 10, 10
	}
	return max(left, 0), max(right, 0)
}

// turnOver recolors what painted from op, glyph and stop start on.
func (s *spatialNav) turnOver(p *Painter, start [3]int) {
	l := s.look()
	t := turner{page: sceneColor(p.e.theme.Resolve(l.Page)), ink: sceneColor(p.e.theme.Resolve(l.Ink)),
		plate: sceneColor(p.e.theme.Resolve(l.Plate)), text: sceneColor(p.e.theme.Resolve(l.PlateText))}
	t.lo, t.hi = lightOf(t.page), lightOf(t.ink)
	ops := p.s.Ops[start[0]:]
	for i := range ops {
		op := &ops[i]
		switch op.Kind {
		case scene.OpFill:
			op.Color, op.Color2, op.BorderColor = t.fill(op.Color), t.fill(op.Color2), t.fill(op.BorderColor)
			op.Wide = 0
		case scene.OpGlyphs:
			op.Color, op.Color2 = t.mark(op.Color), t.mark(op.Color2)
			op.Wide = 0
		case scene.OpImage:
			if op.Color != (scene.Color{}) {
				op.Color = t.mark(op.Color)
				op.Wide = 0
			}
		}
	}
	for i := range p.s.Glyphs[start[1]:] {
		g := &p.s.Glyphs[start[1]+i]
		if !g.Colored {
			g.Color, g.Wide = t.mark(g.Color), 0
		}
	}
	for i := range p.s.Stops[start[2]:] {
		st := &p.s.Stops[start[2]+i]
		st.Color = t.fill(st.Color)
	}
}

// turner turns the page's colors over to the plate's.
type turner struct {
	page, ink, plate, text scene.Color
	lo, hi                 float32
}

// gray reports whether c is one of the page's grays, and how far it is
// from its paper, 0, to its ink, 1.
func (t *turner) gray(c scene.Color) (float32, bool) {
	hi, lo := max(c.R, c.G, c.B), min(c.R, c.G, c.B)
	if int(hi)-int(lo) > 36 || t.hi == t.lo {
		return 0, false
	}
	return min(max((lightOf(c)-t.lo)/(t.hi-t.lo), 0), 1), true
}

// fill turns a box's color over: paper to plate, ink to the plate's text.
func (t *turner) fill(c scene.Color) scene.Color {
	if c.A == 0 {
		return c
	}
	if f, ok := t.gray(c); ok {
		return blendTo(t.plate, t.text, f, c.A)
	}
	return t.against(c, 1.6)
}

// mark turns a word's or an icon's color over. One near the page's paper
// was on a filled box, and stays.
func (t *turner) mark(c scene.Color) scene.Color {
	if c.A == 0 {
		return c
	}
	if f, ok := t.gray(c); ok {
		if f < .3 {
			return c
		}
		return blendTo(t.plate, t.text, .3+.7*f, c.A)
	}
	return t.against(c, 3.4)
}

// against moves c towards the plate's text until it stands out from the
// plate by ratio.
func (t *turner) against(c scene.Color, ratio float32) scene.Color {
	for f := float32(0); f < .9; f += .1 {
		if m := blendTo(c, t.text, f, c.A); contrastOf(m, t.plate) >= ratio {
			return m
		}
	}
	return blendTo(c, t.text, .9, c.A)
}

func blendTo(a, b scene.Color, f float32, alpha uint8) scene.Color {
	m := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*f + .5) }
	return scene.Color{R: m(a.R, b.R), G: m(a.G, b.G), B: m(a.B, b.B), A: alpha}
}

// lightOf is how light c looks, from 0 to 1, in sRGB's own steps.
func lightOf(c scene.Color) float32 {
	return (.2126*float32(c.R) + .7152*float32(c.G) + .0722*float32(c.B)) / 255
}

// contrastOf is WCAG's contrast ratio.
func contrastOf(a, b scene.Color) float32 {
	lin := func(v uint8) float64 {
		f := float64(v) / 255
		if f <= .04045 {
			return f / 12.92
		}
		return math.Pow((f+.055)/1.055, 2.4)
	}
	l := func(c scene.Color) float64 { return .2126*lin(c.R) + .7152*lin(c.G) + .0722*lin(c.B) }
	x, y := l(a), l(b)
	return float32((max(x, y) + .05) / (min(x, y) + .05))
}
