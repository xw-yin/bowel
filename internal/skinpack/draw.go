package skinpack

import (
	"math"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Env is what a drawing depends on besides the pack and its area.
type Env struct {
	Dark bool
	// Platform is "desktop" or "mobile"; "" is desktop.
	Platform string
	// TabBar says the area has a tab bar under it.
	TabBar bool
	// Motion says skins may move here (when.motion). The app holds Phase
	// and Time still when it is false.
	Motion bool
	// Phase is the twinkle step, Time the seconds of a frames layer.
	Phase int
	Time  float64
	// Lang is the interface's language, for text items.
	Lang string
	// Scale is the device pixels a DIP; 0 is 1. Bake, when above 0, is
	// the scale of a canvas the drawing is baked into (see fillRect).
	Scale float32
	Bake  float32
	// Token gives the app's colors (the accent and those made from it)
	// over the palette's.
	Token func(name string) (style.Color, bool)
	// Radius is an adorned control's corner radius.
	Radius float32
	// On says an adorned control is on or chosen, or is the primary one
	// (when.on); Cell is the board's cell that is drawn (when.cell).
	On   bool
	Cell string
}

type copyState struct{ i, seed int }

type scope struct {
	params map[string]any
	up     *scope
}

// drawer draws a pack's items on pt, or with pt nil counts the
// primitives they would draw (the checker's budgets).
type drawer struct {
	p   *Pack
	env *Env
	pal *Palette
	pt  *ui.Painter
	// W and H are the area's size; ax and ay its origin in the window.
	W, H, ax, ay float32
	// unit multiplies lengths: the layer's k at its top level, 1 inside a
	// group, symbol or path, whose transform carries it.
	unit float32
	// sx and sy are how much the frame drawn in is scaled from the area.
	sx, sy float32
	alpha  float32
	scope  *scope
	cp     copyState
	root   any
	depth  int
	adorn  bool
	// n counts primitives; particles counts particles; masks counts the
	// paths and text, which draw from masks in the atlas.
	n, particles, masks int
}

func (p *Pack) newDrawer(pt *ui.Painter, r ui.Rect, env *Env) *drawer {
	if env == nil {
		env = &Env{}
	}
	return &drawer{p: p, env: env, pal: p.Palette(env.Dark), pt: pt, W: r.W, H: r.H, ax: r.X, ay: r.Y,
		unit: 1, sx: 1, sy: 1, alpha: 1}
}

// LayerOn says whether l is drawn in an area w×h.
func (p *Pack) LayerOn(l *Layer, w, h float32, env *Env) bool {
	d := p.newDrawer(nil, ui.Rect{W: w, H: h}, env)
	return d.cond(l.When)
}

// DrawLayer draws l over r.
func (p *Pack) DrawLayer(pt *ui.Painter, r ui.Rect, l *Layer, env *Env) {
	d := p.newDrawer(pt, r, env)
	d.layer(l)
}

// Masks is how many paths and texts l draws in an area w×h, which draw
// from masks in the atlas the frame shares: a layer that draws many is
// better drawn in the frame, which paints again when the atlas has no room
// for them, than baked once into a canvas, which keeps what it missed.
func (p *Pack) Masks(l *Layer, w, h float32, env *Env) int {
	d := p.newDrawer(nil, ui.Rect{W: w, H: h}, env)
	d.layer(l)
	return d.masks
}

func (d *drawer) layer(l *Layer) {
	if !d.cond(l.When) {
		return
	}
	d.unit = d.layerScale(l.Scale)
	d.root = l.raw
	d.inArea(func() {
		for _, it := range l.Items {
			d.item(it)
		}
	})
}

// DrawSurface draws the layers of surface name over r that keep returns
// true for (nil: all).
func (p *Pack) DrawSurface(pt *ui.Painter, r ui.Rect, name string, env *Env, keep func(*Layer) bool) {
	s := p.Surface(name)
	if s == nil {
		return
	}
	for _, l := range s.Layers {
		if keep == nil || keep(l) {
			p.DrawLayer(pt, r, l, env)
		}
	}
}

// HasAdorn says whether the pack draws on target.
func (p *Pack) HasAdorn(target string) bool { return len(p.Adorn[target]) > 0 }

// DrawAdorn draws target's items in a control's box r.
func (p *Pack) DrawAdorn(pt *ui.Painter, r ui.Rect, target string, env *Env) {
	items := p.Adorn[target]
	if len(items) == 0 {
		return
	}
	d := p.newDrawer(pt, r, env)
	d.adorn = true
	d.root = items
	d.inArea(func() {
		for _, it := range items {
			d.item(it)
		}
	})
}

func (d *drawer) inArea(fn func()) {
	if d.pt == nil || d.ax == 0 && d.ay == 0 {
		fn()
		return
	}
	d.pt.Transform(ui.Translation(d.ax, d.ay), fn)
}

// layerScale is a layer's k.
func (d *drawer) layerScale(v any) float32 {
	o, ok := d.res(v).(*Obj)
	if !ok {
		if f, ok := d.res(v).(float64); ok {
			return float32(f)
		}
		return 1
	}
	ref := d.num(o.Get("ref"))
	if ref <= 0 {
		return 1
	}
	var by float32
	switch d.str(o.Get("by")) {
	case "height":
		by = d.H
	case "min":
		by = min(d.W, d.H)
	case "max":
		by = max(d.W, d.H)
	default:
		by = d.W
	}
	k := by / ref
	if o.Has("min") {
		k = max(k, d.num(o.Get("min")))
	}
	if o.Has("max") {
		k = min(k, d.num(o.Get("max")))
	}
	return k
}

// xf draws fn in a frame transformed by t, scaled sx, sy.
func (d *drawer) xf(t ui.Matrix, sx, sy float32, fn func()) {
	osx, osy := d.sx, d.sy
	d.sx, d.sy = d.sx*sx, d.sy*sy
	if d.pt != nil {
		d.pt.Transform(t, fn)
	} else {
		fn()
	}
	d.sx, d.sy = osx, osy
}

// px is the device pixels a DIP of the drawing.
func (d *drawer) px() float32 {
	if d.env.Bake > 0 {
		return d.env.Bake
	}
	if d.env.Scale > 0 {
		return d.env.Scale
	}
	return 1
}

// strokeWidth is a width; 0 is a hairline, one device pixel.
func (d *drawer) strokeWidth(v any, def float32) float32 {
	if v == nil {
		return def * d.unit
	}
	w := d.length(v, 0)
	if w <= 0 {
		return 1 / (d.px() * max(d.sx, d.sy, 1e-3))
	}
	return w
}

// scaleOf is an item's scale: abs says it is absolute, not multiplied by
// the unit.
func (d *drawer) scaleOf(o *Obj, kind string) (sx, sy float32, abs bool) {
	v := d.res(o.Get("scale"))
	switch t := v.(type) {
	case nil:
		return 1, 1, false
	case float64:
		return float32(t), float32(t), false
	case string:
		e, ok := d.p.expr(t)
		if !ok {
			return 1, 1, false
		}
		s := d.length(t, 0)
		if e.side != 0 {
			unit := float32(1)
			if kind == "use" {
				if sym := d.p.Symbols[d.str(o.Get("symbol"))]; sym != nil {
					unit = sym.Unit
				}
			}
			return s / unit, s / unit, true
		}
		return s, s, false
	case []any:
		if len(t) != 2 {
			return 1, 1, false
		}
		pct := false
		for _, e := range t {
			if _, ok := d.res(e).(string); ok {
				pct = true
			}
		}
		if !pct {
			return d.num(t[0]), d.num(t[1]), false
		}
		// A share of the area: a path drawn in a 0–1 box spans it.
		f := func(v any, axis int) float32 {
			if s, ok := d.res(v).(string); ok {
				return d.length(s, axis)
			}
			n := d.num(v)
			if kind == "group" || kind == "use" || kind == "path" {
				n *= d.unit
			}
			return n
		}
		return f(t[0], 0), f(t[1], 1), true
	}
	return 1, 1, false
}

// item draws one item.
func (d *drawer) item(v any) {
	o, ok := v.(*Obj)
	if !ok || !d.cond(o.Get("when")) {
		return
	}
	saved := *d
	defer func() {
		n, np, nm := d.n, d.particles, d.masks
		*d = saved
		d.n, d.particles, d.masks = n, np, nm
	}()
	kind := d.str(o.Get("kind"))
	if o.Has("alpha") && kind != "particles" {
		d.alpha *= min(max(d.num(o.Get("alpha")), 0), 1)
		if d.alpha <= 0 {
			return
		}
	}
	var x, y float32
	if o.Has("at") {
		x, y = d.point(o.Get("at"))
	}
	rot := d.num(o.Get("rotate"))
	sx, sy, abs := d.scaleOf(o, kind)
	frame := kind == "group" || kind == "use" || kind == "path"
	if frame && !abs {
		sx, sy = sx*d.unit, sy*d.unit
	}
	draw := func() {
		if frame {
			d.unit = 1
		}
		d.kind(kind, o)
	}
	if x == 0 && y == 0 && rot == 0 && sx == 1 && sy == 1 {
		draw()
		return
	}
	t := ui.Scaling(sx, sy)
	if rot != 0 {
		t = t.Then(ui.Rotation(rot))
	}
	d.xf(t.Then(ui.Translation(x, y)), sx, sy, draw)
}

func (d *drawer) kind(kind string, o *Obj) {
	switch kind {
	case "rect":
		w, h := d.size(o.Get("size"))
		var x, y float32
		if d.str(o.Get("origin")) == "center" {
			x, y = -w/2, -h/2
		}
		rad := min(d.length(o.Get("radius"), 0), w/2, h/2)
		r := ui.Rect{X: x, Y: y, W: w, H: h}
		if o.Has("cut") {
			d.cutRect(r, d.cuts(o.Get("cut"), min(w, h)/2), o)
			return
		}
		d.fillShape(r, max(rad, 0), d.paint(o.Get("fill")))
		if s := d.paint(o.Get("stroke")); s.ok && d.prim() {
			d.strokeRect(r, s.c, rad, d.strokeWidth(o.Get("width"), 1))
		}
	case "circle":
		rad := d.length(o.Get("r"), 0)
		r := ui.Rect{X: -rad, Y: -rad, W: 2 * rad, H: 2 * rad}
		d.fillShape(r, rad, d.paint(o.Get("fill")))
		if s := d.paint(o.Get("stroke")); s.ok && d.prim() {
			d.strokeRect(r, s.c, rad, d.strokeWidth(o.Get("width"), 1))
		}
	case "path":
		d.path(o)
	case "line":
		var x0, y0 float32
		if o.Has("at") {
			// The item's frame has moved its origin to at.
			x0, y0 = d.point(o.Get("at"))
		}
		x1, y1 := d.point(o.Get("to"))
		c := d.col(o.Get("color"))
		if cp := d.str(o.Get("cap")); d.pt == nil && cp != "" && cp != "butt" {
			d.masks++
		}
		if c.A == 0 || !d.prim() {
			return
		}
		w := d.strokeWidth(o.Get("width"), 1)
		k := d.pixels()
		if cp := d.str(o.Get("cap")); cp != "" && cp != "butt" {
			d.masks++
			path := d.newPath()
			path.MoveTo(0, 0).LineTo(x1-x0, y1-y0)
			path.Cap(lineCap(cp))
			d.inPixels(k, func() { d.pt.StrokePath(&path.Path, w*k, c) })
			return
		}
		// A butt line draws without a mask.
		d.inPixels(k, func() { d.pt.Line(0, 0, (x1-x0)*k, (y1-y0)*k, w*k, c) })
	case "glow":
		rad := d.length(o.Get("r"), 0)
		c := d.col(o.Get("color"))
		if rad <= 0 || c.A == 0 || !d.prim() {
			return
		}
		d.pt.FillRadialGradient(ui.Rect{X: -rad, Y: -rad, W: 2 * rad, H: 2 * rad}, ui.RadialGradient{Radius: rad, Stops: []ui.GradientStop{
			{Color: c, At: 0}, {Color: c.Alpha(.45), At: .4}, {Color: c.Alpha(0), At: 1},
		}}, 0)
	case "fill":
		d.fillShape(ui.Rect{W: d.W, H: d.H}, 0, d.paint(o.Get("fill")))
	case "vignette":
		c := d.col(o.Get("color"))
		from := float32(.55)
		if o.Has("from") {
			from = d.num(o.Get("from"))
		}
		if c.A == 0 || !d.prim() {
			return
		}
		d.pt.FillRadialGradient(ui.Rect{W: d.W, H: d.H}, ui.RadialGradient{Stops: []ui.GradientStop{
			{Color: c.Alpha(0), At: 0}, {Color: c.Alpha(0), At: from}, {Color: c, At: 1},
		}}, 0)
	case "grid":
		d.grid(o)
	case "lines":
		d.lines(o)
	case "dots":
		d.dots(o)
	case "grain":
		d.grain(o)
	case "image":
		d.image(o)
	case "text":
		d.text(o)
	case "group":
		items, _ := d.res(o.Get("items")).([]any)
		body := func() {
			for _, it := range items {
				d.item(it)
			}
		}
		if d.str(o.Get("clip")) == "self" && d.pt != nil {
			rad := min(d.env.Radius, d.W/2, d.H/2)
			d.pt.Clip(ui.Rect{W: d.W, H: d.H}, rad, body)
			return
		}
		body()
	case "use":
		d.use(o)
	case "scatter":
		d.scatter(o)
	case "along":
		d.along(o)
	case "ridge":
		d.ridge(o)
	case "drift":
		d.drift(o)
	case "particles":
		d.particlesOf(o)
	}
}

// prim counts a primitive and says whether to draw it.
func (d *drawer) prim() bool {
	d.n++
	return d.pt != nil
}

// col is a color, at the drawing's alpha.
func (d *drawer) col(v any) style.Color { return d.color(v).Alpha(d.alpha) }

func (d *drawer) size(v any) (float32, float32) {
	a, _ := d.res(v).([]any)
	if len(a) != 2 {
		return 0, 0
	}
	return d.length(a[0], 0), d.length(a[1], 1)
}

func lineCap(s string) ui.LineCap {
	switch s {
	case "round":
		return ui.RoundCap
	case "square":
		return ui.SquareCap
	}
	return ui.ButtCap
}

func lineJoin(s string) ui.LineJoin {
	switch s {
	case "round":
		return ui.RoundJoin
	case "bevel":
		return ui.BevelJoin
	}
	return ui.MiterJoin
}

// fillShape fills r, rounded by radius, with f.
func (d *drawer) fillShape(r ui.Rect, radius float32, f paint) {
	if !f.ok || r.W <= 0 || r.H <= 0 {
		return
	}
	switch {
	case f.linear != nil:
		if d.prim() {
			k := d.pixels()
			d.inPixels(k, func() { d.pt.FillGradient(scaleRect(r, k), *f.linear, radius*k) })
		}
	case f.radial != nil:
		if d.prim() {
			k := d.pixels()
			d.inPixels(k, func() { r := scaleRect(r, k); d.pt.FillRadialGradient(r, d.radialIn(r, f.radial), radius*k) })
		}
	default:
		d.fillRect(r, f.c, radius)
	}
}

func (d *drawer) radialIn(r ui.Rect, g *radial) ui.RadialGradient {
	return ui.RadialGradient{Center: ui.Point{X: g.cx, Y: g.cy}, Radius: g.r * min(r.W, r.H) / 2, Stops: g.stops}
}

// fillRect fills a rectangle. Baked, a canvas's painter rounds a
// rectangle to its own pixels, one a DIP, before the scale it is drawn at,
// which would set a speck of a pixel on a grid of two; so it is filled in
// the canvas's pixels.
func (d *drawer) fillRect(r ui.Rect, c style.Color, radius float32) {
	if c.A == 0 || !d.prim() {
		return
	}
	k := d.pixels()
	d.inPixels(k, func() { d.pt.Fill(scaleRect(r, k), c, radius*k) })
}

// strokeRect strokes a rectangle, as fillRect fills one.
func (d *drawer) strokeRect(r ui.Rect, c style.Color, radius, w float32) {
	k := d.pixels()
	d.inPixels(k, func() { d.pt.Border(scaleRect(r, k), c, w*k, radius*k) })
}

// pixels is what lengths are multiplied by to draw in a canvas's pixels:
// baked, the canvas's painter rounds shapes to its own pixels, one a DIP,
// and flattens and strokes paths in them, before the scale it is drawn at,
// which would set a speck of a pixel on a grid of two, widen a hairline
// to two and turn a curve into a polygon; so what a baked layer draws is
// drawn at the bake's scale, in a frame that divides by it. Drawn live,
// it is 1.
func (d *drawer) pixels() float32 {
	if d.env.Bake > 0 {
		return d.env.Bake
	}
	return 1
}

// inPixels draws fn in a frame divided by k (pixels).
func (d *drawer) inPixels(k float32, fn func()) {
	if k == 1 || d.pt == nil {
		fn()
		return
	}
	d.xf(ui.Scaling(1/k, 1/k), 1/k, 1/k, fn)
}

// cuts are the corners a rect has cut off, clockwise from the top left:
// one length for all, or one each. None is longer than most.
func (d *drawer) cuts(v any, most float32) (c [4]float32) {
	if a, ok := d.res(v).([]any); ok && len(a) == 4 {
		for i := range c {
			c[i] = min(max(d.length(a[i], 0), 0), most)
		}
		return c
	}
	n := min(max(d.length(v, 0), 0), most)
	return [4]float32{n, n, n, n}
}

// cutRect draws a rect with its corners cut off at 45 degrees. A stroke
// runs inside the shape, as a rect's border does.
func (d *drawer) cutRect(r ui.Rect, c [4]float32, o *Obj) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	shape := func(in float32) *kPath {
		// Moved in by in, a cut's ends move by in·tan(22.5°).
		t := in * .41421356
		x0, y0, x1, y1 := r.X+in, r.Y+in, r.X+r.W-in, r.Y+r.H-in
		k := c
		for i := range k {
			if k[i] > 0 {
				k[i] = max(k[i]-in+t, 0)
			}
		}
		p := d.newPath()
		p.MoveTo(x0+k[0], y0).LineTo(x1-k[1], y0).LineTo(x1, y0+k[1]).LineTo(x1, y1-k[2]).
			LineTo(x1-k[2], y1).LineTo(x0+k[3], y1).LineTo(x0, y1-k[3]).LineTo(x0, y0+k[0])
		p.Close()
		return p
	}
	k := d.pixels()
	if f := d.paint(o.Get("fill")); f.ok && f.linear == nil && max(r.W, r.H)*d.px() > cutMask {
		if d.prim() {
			d.cutFill(r, c, f.c)
		}
	} else if f.ok {
		d.masks++
		if d.prim() {
			p := shape(0)
			d.inPixels(k, func() {
				if f.linear != nil {
					d.pt.FillPathGradient(&p.Path, *f.linear)
				} else {
					d.pt.FillPath(&p.Path, f.c)
				}
			})
		}
	}
	if s := d.paint(o.Get("stroke")); s.ok {
		d.masks++
		if d.prim() {
			w := d.strokeWidth(o.Get("width"), 1)
			if s.linear == nil && max(r.W, r.H)*d.px() > cutMask {
				d.cutStroke(r, d.cuts(o.Get("cut"), min(r.W, r.H)/2), w, s.c)
				return
			}
			p := shape(w / 2)
			d.inPixels(k, func() { d.pt.StrokePath(&p.Path, w*k, s.c) })
		}
	}
}

// cutMask is the size in pixels past which a shape's mask is made of tiles.
const cutMask = 400

// cutFill fills a rect with cut corners in one color: rects, and a small
// triangle for each corner. As one path, a plate as large as a cell takes a
// mask as large, whose tiles show a seam where they meet.
func (d *drawer) cutFill(r ui.Rect, c [4]float32, col style.Color) {
	k := d.pixels()
	for i := range c { // whole pixels, so that the pieces meet without a seam
		c[i] = float32(math.Round(float64(c[i]*k))) / k
	}
	fill := func(x0, y0, x1, y1 float32) {
		if x1 > x0 && y1 > y0 {
			d.pt.Fill(ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}, col, 0)
		}
	}
	x0, y0, x1, y1 := r.X, r.Y, r.X+r.W, r.Y+r.H
	top, bottom := max(c[0], c[1]), max(c[2], c[3])
	// At a scale of 1.5 the pieces don't end on whole pixels of the screen:
	// opaque ones reach a little under each other, so that none of what is
	// behind shows between them.
	var o float32
	if col.A >= 1 {
		o = min(1, (r.H-top-bottom)/2, r.W/4)
	}
	fill(x0, y0+top, x1, y1-bottom)
	fill(x0+c[0], y0, x1-c[1], y0+top+o)
	fill(x0, y0+c[0], x0+c[0]+o, y0+top+o)
	fill(x1-c[1]-o, y0+c[1], x1, y0+top+o)
	fill(x0+c[3], y1-bottom-o, x1-c[2], y1)
	fill(x0, y1-bottom-o, x0+c[3]+o, y1-c[3])
	fill(x1-c[2]-o, y1-bottom-o, x1, y1-c[2])
	// The corner at x, y, cut by n, its inside towards sx, sy.
	corner := func(n, x, y, sx, sy float32) {
		if n <= 0 {
			return
		}
		p := d.newPath()
		p.MoveTo(x, y+sy*n).LineTo(x+sx*n, y)
		if o > 0 {
			p.LineTo(x+sx*(n+o), y).LineTo(x+sx*(n+o), y+sy*(n+o)).LineTo(x, y+sy*(n+o))
		} else {
			p.LineTo(x+sx*n, y+sy*n)
		}
		p.Close()
		d.inPixels(k, func() { d.pt.FillPath(&p.Path, col) })
	}
	corner(c[0], x0, y0, 1, 1)
	corner(c[1], x1, y0, -1, 1)
	corner(c[2], x1, y1, -1, -1)
	corner(c[3], x0, y1, 1, -1)
}

// cutStroke draws the border of a rect with cut corners inside it: a rect
// for each side and a small path for each corner, for cutFill's reason.
func (d *drawer) cutStroke(r ui.Rect, c [4]float32, w float32, col style.Color) {
	k := d.pixels()
	for i := range c {
		c[i] = float32(math.Round(float64(c[i]*k))) / k
	}
	x0, y0, x1, y1 := r.X, r.Y, r.X+r.W, r.Y+r.H
	// A square corner is the top's or the bottom's.
	l := func(v float32) float32 {
		if v > 0 {
			return v
		}
		return w
	}
	d.pt.Fill(ui.Rect{X: x0 + c[0], Y: y0, W: x1 - c[1] - x0 - c[0], H: w}, col, 0)
	d.pt.Fill(ui.Rect{X: x0 + c[3], Y: y1 - w, W: x1 - c[2] - x0 - c[3], H: w}, col, 0)
	d.pt.Fill(ui.Rect{X: x0, Y: y0 + l(c[0]), W: w, H: r.H - l(c[0]) - l(c[3])}, col, 0)
	d.pt.Fill(ui.Rect{X: x1 - w, Y: y0 + l(c[1]), W: w, H: r.H - l(c[1]) - l(c[2])}, col, 0)
	// The inner edge of a cut meets the sides' w further along by w·tan(22.5°).
	t := w * .41421356
	corner := func(n, x, y, sx, sy float32) {
		if n <= 0 {
			return
		}
		p := d.newPath()
		p.MoveTo(x, y+sy*n).LineTo(x+sx*n, y).LineTo(x+sx*(n+t), y+sy*w).LineTo(x+sx*w, y+sy*(n+t))
		p.Close()
		d.inPixels(k, func() { d.pt.FillPath(&p.Path, col) })
	}
	corner(c[0], x0, y0, 1, 1)
	corner(c[1], x1, y0, -1, 1)
	corner(c[2], x1, y1, -1, -1)
	corner(c[3], x0, y1, 1, -1)
}

func scaleRect(r ui.Rect, k float32) ui.Rect {
	return ui.Rect{X: r.X * k, Y: r.Y * k, W: r.W * k, H: r.H * k}
}

// kPath is a path built with its points multiplied by k, to be drawn in a
// frame divided by it (pixels, inPixels).
type kPath struct {
	ui.Path
	k float32
}

func (d *drawer) newPath() *kPath { return &kPath{k: d.pixels()} }

func (p *kPath) MoveTo(x, y float32) *kPath { p.Path.MoveTo(x*p.k, y*p.k); return p }
func (p *kPath) LineTo(x, y float32) *kPath { p.Path.LineTo(x*p.k, y*p.k); return p }
func (p *kPath) QuadTo(cx, cy, x, y float32) *kPath {
	p.Path.QuadTo(cx*p.k, cy*p.k, x*p.k, y*p.k)
	return p
}
func (p *kPath) Close() *kPath { p.Path.Close(); return p }

type pathKey struct {
	d, cap, join string
	on, off      float32
	// k is what the path's numbers are multiplied by (0 is 1): see path.
	k float32
}

func (p *Pack) parsedPath(k pathKey) *ui.Path {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.parsed == nil {
		p.parsed = map[pathKey]*ui.Path{}
	}
	if path, ok := p.parsed[k]; ok {
		return path
	}
	ds := k.d
	if k.k > 0 {
		ds = scalePathData(ds, k.k)
	}
	path, err := ui.ParsePath(ds)
	if err != nil && path == nil {
		path = &ui.Path{}
	}
	if k.cap != "" {
		path.Cap(lineCap(k.cap))
	}
	if k.join != "" {
		path.Join(lineJoin(k.join))
	}
	if k.on > 0 || k.off > 0 {
		path.Dash(0, k.on, k.off)
	}
	p.parsed[k] = path
	return path
}

func (d *drawer) path(o *Obj) {
	k := pathKey{d: d.str(o.Get("d")), cap: d.str(o.Get("cap")), join: d.str(o.Get("join"))}
	if dash, ok := d.res(o.Get("dash")).([]any); ok && len(dash) == 2 {
		k.on, k.off = d.num(dash[0]), d.num(dash[1])
	}
	if k.d == "" {
		return
	}
	f, s := d.paint(o.Get("fill")), d.paint(o.Get("stroke"))
	if !f.ok && !s.ok {
		return
	}
	// A path drawn much larger than its numbers, as one in a box of 0 to 1
	// scaled to the area, is flattened by a canvas (a baked layer) in its
	// own units, which loses its shape: its numbers are multiplied by a
	// power of ten, and the frame divided by it.
	// Baked, it is drawn in the canvas's pixels too (pixels).
	w := d.strokeWidth(o.Get("width"), 1)
	kk := d.pixels()
	if big := max(d.sx, d.sy); big > 4 {
		kk *= float32(math.Pow(10, math.Ceil(math.Log10(float64(big)))))
	}
	if kk != 1 && d.pt != nil {
		k.k = kk
		if k.on > 0 || k.off > 0 {
			k.on, k.off = k.on*kk, k.off*kk
		}
		d.inPixels(kk, func() { d.drawPath(k, f, s, w*kk) })
		return
	}
	d.drawPath(k, f, s, w)
}

func (d *drawer) drawPath(k pathKey, f, s paint, w float32) {
	if d.pt == nil {
		d.masks++
		d.prim()
		return
	}
	path := d.p.parsedPath(k)
	if f.ok && d.prim() {
		switch {
		case f.linear != nil:
			d.pt.FillPathGradient(path, *f.linear)
		case f.radial != nil:
			b := path.Bounds()
			d.pt.ClipPath(path, func() { d.pt.FillRadialGradient(b, d.radialIn(b, f.radial), 0) })
		default:
			if f.c.A > 0 {
				d.pt.FillPath(path, f.c)
			}
		}
	}
	if s.ok && d.prim() {
		switch {
		case s.linear != nil:
			d.pt.StrokePathGradient(path, w, *s.linear)
		default:
			if s.c.A > 0 {
				d.pt.StrokePath(path, w, s.c)
			}
		}
	}
}

// use draws a symbol with its parameters.
func (d *drawer) use(o *Obj) {
	name := d.str(o.Get("symbol"))
	sym := d.p.Symbols[name]
	if sym == nil || d.depth >= 4 {
		return
	}
	params := map[string]any{}
	if sym.Params != nil {
		for _, k := range sym.Params.Keys {
			params[k] = d.resDeep(sym.Params.M[k])
		}
	}
	if given, ok := d.res(o.Get("params")).(*Obj); ok {
		for _, k := range given.Keys {
			params[k] = d.resDeep(given.M[k])
		}
	}
	d.scope = &scope{params: params, up: d.scope}
	d.depth++
	d.root = sym.raw
	for _, it := range sym.Items {
		d.item(it)
	}
}

func (d *drawer) grid(o *Obj) {
	step := d.length(o.Get("step"), 0)
	if step < 1 {
		return
	}
	w := d.strokeWidth(o.Get("width"), 0)
	c := d.col(o.Get("color"))
	every, major := 0, c
	if m, ok := d.res(o.Get("major")).(*Obj); ok {
		every = int(d.num(m.Get("every")))
		major = d.col(m.Get("color"))
	}
	at := func(i int) style.Color {
		if every > 0 && i%every == 0 {
			return major
		}
		return c
	}
	for i := 0; float32(i)*step < d.W; i++ {
		d.fillRect(ui.Rect{X: float32(i) * step, W: w, H: d.H}, at(i), 0)
	}
	for i := 0; float32(i)*step < d.H; i++ {
		d.fillRect(ui.Rect{Y: float32(i) * step, W: d.W, H: w}, at(i), 0)
	}
}

func (d *drawer) lines(o *Obj) {
	step := d.length(o.Get("step"), 0)
	if step < 1 {
		return
	}
	w := d.strokeWidth(o.Get("width"), 0)
	c := d.col(o.Get("color"))
	angle := d.num(o.Get("angle"))
	switch angle {
	case 0:
		for y := float32(0); y < d.H; y += step {
			d.fillRect(ui.Rect{Y: y, W: d.W, H: w}, c, 0)
		}
	case 90:
		for x := float32(0); x < d.W; x += step {
			d.fillRect(ui.Rect{X: x, W: w, H: d.H}, c, 0)
		}
	default:
		// Long lines across the diagonal, turned, clipped to the area.
		diag := float32(math.Hypot(float64(d.W), float64(d.H)))
		body := func() {
			d.xf(ui.Translation(-d.W/2, -d.H/2).Then(ui.Rotation(angle)).Then(ui.Translation(d.W/2, d.H/2)), 1, 1, func() {
				for y := -diag / 2; y < d.H+diag/2; y += step {
					d.fillRect(ui.Rect{X: d.W/2 - diag/2 - d.W/2, Y: y, W: diag + d.W, H: w}, c, 0)
				}
			})
		}
		if d.pt != nil {
			d.pt.Clip(ui.Rect{W: d.W, H: d.H}, 0, body)
		} else {
			body()
		}
	}
}

// dots is a halftone screen: rows staggered by half a step. With a
// center, each dot's radius falls from r to nothing at reach.
func (d *drawer) dots(o *Obj) {
	step := d.length(o.Get("step"), 0)
	if step < 1 {
		return
	}
	rad := d.length(o.Get("r"), 0)
	c := d.col(o.Get("color"))
	falloff := o.Has("center")
	var cx, cy, reach float32
	if falloff {
		cx, cy = d.point(o.Get("center"))
		reach = d.length(o.Get("reach"), 0)
		if reach <= 0 {
			return
		}
	}
	for gy := 0; float32(gy)*step < d.H; gy++ {
		y := float32(gy) * step
		if falloff && (y < cy-reach || y > cy+reach) {
			continue
		}
		for gx := 0; float32(gx)*step < d.W; gx++ {
			x := float32(gx)*step + float32(gy%2)*step/2
			s := rad
			if falloff {
				dist := float32(math.Hypot(float64(x-cx), float64(y-cy))) / reach
				if dist >= 1 {
					continue
				}
				s = rad * (1 - dist) * (1 - dist)
				if s < .3 {
					continue
				}
			}
			d.fillRect(ui.Rect{X: x - s, Y: y - s, W: 2 * s, H: 2 * s}, c, s)
		}
	}
}

// grain is fixed speckle: a speck of one or two device pixels per amount
// DIP² of the area.
func (d *drawer) grain(o *Obj) {
	amount := d.num(o.Get("amount"))
	if amount < 50 {
		amount = 50
	}
	c := d.col(o.Get("color"))
	seed := int(d.num(o.Get("seed")))
	n := int(d.W * d.H / amount)
	q := d.px()
	for i := 0; i < n; i++ {
		x, y := Hash(seed+2*i)*d.W, Hash(seed+2*i+1)*d.H
		s := 1 / q * float32(1+int(Hash(seed+i+7)*2))
		d.fillRect(ui.Rect{X: x, Y: y, W: s, H: s}, c, 0)
	}
}

func (d *drawer) image(o *Obj) {
	bm := d.p.bitmap(d.str(o.Get("src")))
	if bm == nil {
		return
	}
	w, h := d.W, d.H
	if o.Has("size") {
		w, h = d.size(o.Get("size"))
	}
	if w <= 0 || h <= 0 || !d.prim() {
		return
	}
	r := ui.Rect{W: w, H: h}
	draw := func() { d.pt.Image(bm, r, ui.FillBox) }
	switch d.str(o.Get("fit")) {
	case "contain":
		d.pt.Image(bm, r, ui.Contain)
	case "cover":
		d.pt.Clip(r, 0, func() { d.pt.Image(bm, r, ui.Cover) })
	case "tile":
		iw, ih := bm.Size()
		tw, th := float32(iw)/d.px(), float32(ih)/d.px()
		if tw < 1 || th < 1 {
			return
		}
		d.pt.Clip(r, 0, func() {
			for y := float32(0); y < h; y += th {
				for x := float32(0); x < w; x += tw {
					d.pt.Image(bm, ui.Rect{X: x, Y: y, W: tw, H: th}, ui.FillBox)
				}
			}
		})
	default:
		draw()
	}
}

func (d *drawer) text(o *Obj) {
	s := pick(strMap(d.res(o.Get("text"))), d.env.Lang)
	if s == "" {
		return
	}
	d.masks++
	face := d.p.Look.Font
	if f := d.str(o.Get("face")); f != "" {
		face = f
	}
	size := float32(13) * d.unit
	if o.Has("size") {
		size = d.length(o.Get("size"), 0)
	}
	maxW := float32(10000)
	if o.Has("maxWidth") {
		maxW = d.length(o.Get("maxWidth"), 0)
	}
	c := d.col(o.Get("color"))
	if c.A == 0 || !d.prim() {
		return
	}
	d.pt.RichText(0, 0, maxW, ui.Span{Text: s, Style: style.Of(style.Font(Face(face)), style.FontSize(size), style.Italic(d.boolean(o.Get("italic"))),
		style.FontWeight(style.Weight(
			int(d.num(o.Get("weight"))))), style.TextColor(c))})
}

// scatter draws count copies of an item, placed by hash in a region.
func (d *drawer) scatter(o *Obj) {
	item := o.Get("item")
	seed := int(d.num(o.Get("seed")))
	x0, y0, x1, y1 := float32(0), float32(0), d.W, d.H
	var poly [][2]float32
	if reg, ok := d.res(o.Get("region")).(*Obj); ok {
		if rc, ok := d.res(reg.Get("rect")).([]any); ok && len(rc) == 4 {
			x0, y0, x1, y1 = d.length(rc[0], 0), d.length(rc[1], 1), d.length(rc[2], 0), d.length(rc[3], 1)
		}
		if pg, ok := d.res(reg.Get("polygon")).([]any); ok && len(pg) >= 3 {
			x0, y0, x1, y1 = float32(math.Inf(1)), float32(math.Inf(1)), float32(math.Inf(-1)), float32(math.Inf(-1))
			for _, pv := range pg {
				px, py := d.point(pv)
				poly = append(poly, [2]float32{px, py})
				x0, y0, x1, y1 = min(x0, px), min(y0, py), max(x1, px), max(y1, py)
			}
		}
	}
	count := int(d.num(o.Get("count")))
	if o.Has("density") {
		if den := d.num(o.Get("density")); den > 0 {
			area := (x1 - x0) * (y1 - y0)
			if poly != nil {
				area = polyArea(poly)
			}
			count = max(count, int(area/den))
		}
	}
	for i := 0; i < count; i++ {
		var x, y float32
		placed := false
		for a := 0; a < 32; a++ {
			x = x0 + (x1-x0)*Hash(seed+i+1000*a)
			y = y0 + (y1-y0)*Hash(seed+40+i+1000*a)
			if poly == nil || inPoly(poly, x, y) {
				placed = true
				break
			}
		}
		if placed {
			d.copyAt(item, i, seed, x, y, 0)
		}
	}
}

// copyAt draws copy i of item at x, y, turned by angle (radians).
func (d *drawer) copyAt(item any, i, seed int, x, y, angle float32) {
	cp, root := d.cp, d.root
	d.cp, d.root = copyState{i: i, seed: seed}, item
	t := ui.Translation(x, y)
	if angle != 0 {
		t = ui.Rotation(angle * 180 / math.Pi).Then(t)
	}
	d.xf(t, 1, 1, func() { d.item(item) })
	d.cp, d.root = cp, root
}

func polyArea(p [][2]float32) float32 {
	var a float32
	for i := range p {
		j := (i + 1) % len(p)
		a += p[i][0]*p[j][1] - p[j][0]*p[i][1]
	}
	return float32(math.Abs(float64(a))) / 2
}

func inPoly(p [][2]float32, x, y float32) bool {
	in := false
	for i, j := 0, len(p)-1; i < len(p); j, i = i, i+1 {
		xi, yi, xj, yj := p[i][0], p[i][1], p[j][0], p[j][1]
		if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			in = !in
		}
	}
	return in
}

// ridge fills from an edge to a soft, lumpy silhouette.
func (d *drawer) ridge(o *Obj) {
	edge := d.str(o.Get("edge"))
	L, D := d.W, d.H // along the edge, and across it
	if edge == "left" || edge == "right" {
		L, D = d.H, d.W
	}
	// at maps a point u along the edge and v away from it.
	at := func(u, v float32) (float32, float32) {
		switch edge {
		case "top":
			return u, v
		case "left":
			return v, u
		case "right":
			return d.W - v, u
		}
		return u, d.H - v
	}
	across := func(v any) float32 {
		// A height: DIPs, or a share of the area across the edge.
		axis := 1
		if edge == "left" || edge == "right" {
			axis = 0
		}
		return d.length(v, axis)
	}
	_ = D
	lift := d.length(o.Get("lift"), 0)
	seed := int(d.num(o.Get("seed")))
	path := d.newPath()
	path.MoveTo(at(0, 0))
	if pts, ok := d.res(o.Get("points")).([]any); ok {
		pu, pv := float32(0), float32(0)
		path.LineTo(at(0, lift))
		six := 6 * d.unit
		for _, q := range pts {
			pair, _ := d.res(q).([]any)
			if len(pair) != 2 {
				continue
			}
			u, v := L*d.num(pair[0]), across(pair[1])+lift
			cx, cy := at((pu+u)/2, max(pv, v)+six)
			ex, ey := at(u, v)
			path.QuadTo(cx, cy, ex, ey)
			pu, pv = u, v
		}
	} else {
		lo, hi := float32(0), float32(0)
		if dep, ok := d.res(o.Get("depth")).([]any); ok && len(dep) == 2 {
			lo, hi = d.length(dep[0], 0), d.length(dep[1], 0)
		} else {
			lo = d.length(o.Get("depth"), 0)
			hi = lo
		}
		var r0, r1 float32
		if rough, ok := d.res(o.Get("rough")).([]any); ok && len(rough) == 2 {
			r0, r1 = d.length(rough[0], 0), d.length(rough[1], 0)
		}
		bumps := int(d.num(o.Get("bumps")))
		if bumps < 1 {
			bumps = 1
		}
		ease := d.str(o.Get("ease"))
		path.LineTo(at(0, lo+lift))
		for j := 1; j <= bumps; j++ {
			t := float32(j) / float32(bumps)
			e := t
			switch ease {
			case "quad":
				e = t * t
			case "smooth":
				e = t * t * (3 - 2*t)
			}
			v := lo + (hi-lo)*e + lift + r0*Hash(seed+j)
			ex, ey := at(L*t, v)
			cx, cy := at(L*(float32(j)-.5)/float32(bumps), v+r1*Hash(seed+40+j))
			path.QuadTo(cx, cy, ex, ey)
		}
	}
	path.LineTo(at(L, 0))
	path.Close()
	f := d.paint(o.Get("fill"))
	if d.pt == nil {
		d.masks++
	}
	if !f.ok || !d.prim() {
		return
	}
	d.inPixels(path.k, func() {
		switch {
		case f.linear != nil:
			d.pt.FillPathGradient(&path.Path, *f.linear)
		case f.radial != nil:
			b := path.Bounds()
			d.pt.ClipPath(&path.Path, func() { d.pt.FillRadialGradient(b, d.radialIn(b, f.radial), 0) })
		default:
			d.pt.FillPath(&path.Path, f.c)
		}
	})
}

// drift is snow lying on the top edge of a rounded box: thickest along
// its straight, thinning down the corners, lumpy, with icicles under the
// straight. Its shape follows from where the box is, so it stays the
// same from frame to frame.
func (d *drawer) drift(o *Obj) {
	W, H := d.W, d.H
	if W < 12 {
		return
	}
	snow, shade := d.col(o.Get("fill")), d.col(o.Get("shade"))
	depth := float32(5)
	if o.Has("depth") {
		depth = d.num(o.Get("depth"))
	}
	lumps := float32(22)
	if o.Has("lumps") {
		lumps = max(d.num(o.Get("lumps")), 2)
	}
	icLo, icHi := 1, 2
	if ic, ok := d.res(o.Get("icicles")).([]any); ok && len(ic) == 2 {
		icLo, icHi = int(d.num(ic[0])), int(d.num(ic[1]))
	}
	seed := int(d.ax)*7 + int(W)*13
	rad := max(0, min(d.env.Radius, H/2, W/2))
	edge := func(x float32) float32 {
		dd := float32(0)
		if l := rad - x; l > 0 {
			dd = l
		} else if rr := x - (W - rad); rr > 0 {
			dd = rr
		}
		dd = min(dd, rad)
		return rad - float32(math.Sqrt(float64(rad*rad-dd*dd)))
	}
	x0, x1 := rad*.2, W-rad*.2
	if rad < 3 {
		x0, x1 = 1, W-1
	}
	deep := min(depth, W/14)
	lump := func(x float32) float32 {
		k := (x - x0) / lumps
		i := int(math.Floor(float64(k)))
		f := k - float32(i)
		f = f * f * (3 - 2*f)
		return .6 + .4*(Hash(seed+i)*(1-f)+Hash(seed+i+1)*f)
	}
	thick := func(x float32) float32 {
		u := (x - x0) / (x1 - x0)
		end := min(u, 1-u) * (x1 - x0) / max(rad*1.6, 10)
		end = min(1, end)
		end = end * end * (3 - 2*end)
		return deep * lump(x) * (.15 + .85*end)
	}
	steps := max(8, int((x1-x0)/3))
	shape := func(dy float32) *ui.Path {
		path := d.newPath()
		for j := 0; j <= steps; j++ {
			x := x0 + (x1-x0)*float32(j)/float32(steps)
			if j == 0 {
				path.MoveTo(x, edge(x)+dy)
			}
			path.LineTo(x, edge(x)-thick(x)+dy)
		}
		for j := steps; j >= 0; j-- {
			x := x0 + (x1-x0)*float32(j)/float32(steps)
			path.LineTo(x, edge(x)+.8+dy)
		}
		path.Close()
		return &path.Path
	}
	k := d.pixels()
	if d.pt == nil {
		d.masks += 2
	}
	if shade.A > 0 && d.prim() {
		d.inPixels(k, func() { d.pt.FillPath(shape(1.2), shade) })
	}
	if snow.A > 0 && d.prim() {
		d.inPixels(k, func() { d.pt.FillPath(shape(0), snow) })
	}
	if straight := W - 2*rad; straight > 24 && icHi > 0 {
		n := icLo + int(Hash(seed+7)*float32(icHi-icLo+1))
		n = min(max(n, icLo), icHi)
		for j := 1; j <= n; j++ {
			dx := rad + straight*float32(j)/float32(n+1) + (Hash(seed+j)-.5)*8
			dl := 2.5 + Hash(seed*3+j)*3.5
			if !d.prim() {
				continue
			}
			drip := d.newPath()
			drip.MoveTo(dx-2.2, .5).QuadTo(dx-1.4, dl, dx, dl+1).QuadTo(dx+1.4, dl, dx+2.2, .5).Close()
			d.inPixels(k, func() { d.pt.FillPath(&drip.Path, snow.Alpha(.95)) })
		}
	}
}

// along draws copies of an item along a curve.
func (d *drawer) along(o *Obj) {
	spans := d.curve(o.Get("curve"))
	if len(spans) == 0 {
		return
	}
	item := o.Get("item")
	seed := int(d.num(o.Get("seed")))
	from, to := float32(0), float32(1)
	if o.Has("from") {
		from = d.num(o.Get("from"))
	}
	if o.Has("to") {
		to = d.num(o.Get("to"))
	}
	orient := d.boolean(o.Get("orient"))
	i := 0
	for _, sp := range spans {
		var ts []float32
		if o.Has("count") {
			n := int(d.num(o.Get("count")))
			for j := 0; j < n; j++ {
				if n == 1 {
					ts = append(ts, (from+to)/2)
					continue
				}
				ts = append(ts, from+(to-from)*float32(j)/float32(n-1))
			}
		} else {
			// A copy every so many DIPs from the start, measured along
			// the span's chord.
			every := d.length(o.Get("every"), 0)
			if every <= 0 || sp.length <= 0 {
				continue
			}
			n := int(sp.length*(to-from)/every + 1e-3)
			for j := 0; j <= n && j < 4096; j++ {
				ts = append(ts, from+float32(j)*every/sp.length)
			}
		}
		for _, t := range ts {
			x, y, ang := sp.at(t)
			if !orient {
				ang = 0
			}
			d.copyAt(item, i, seed, x, y, ang)
			i++
		}
	}
}

// containsKind says whether a JSON tree has an item of kind.
func containsKind(v any, kind string) bool {
	switch t := v.(type) {
	case *Obj:
		if k, _ := t.Get("kind").(string); k == kind {
			return true
		}
		for _, k := range t.Keys {
			if containsKind(t.M[k], kind) {
				return true
			}
		}
	case []any:
		for _, e := range t {
			if containsKind(e, kind) {
				return true
			}
		}
	}
	return false
}

// usesValue says whether a JSON tree has a varying value of kind
// ("twinkle", "swing", "blink").
func usesValue(v any, kind string) bool {
	switch t := v.(type) {
	case *Obj:
		if t.Has(kind) {
			return true
		}
		for _, k := range t.Keys {
			if usesValue(t.M[k], kind) {
				return true
			}
		}
	case []any:
		for _, e := range t {
			if usesValue(e, kind) {
				return true
			}
		}
	}
	return false
}

var _ = strings.TrimSpace
