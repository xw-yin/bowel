package skinpack

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Hash is the spec's hash, the same on every platform: a cheap, fixed
// scatter from 0 to 1.
func Hash(i int) float32 {
	x := uint32(i)*2654435761 ^ 0x9e3779b9
	x ^= x >> 15
	x *= 2246822519
	x ^= x >> 13
	return float32(x%10000) / 10000
}

// The constants of rand: copy i's value for its slot'th rand field is
// hash(seed + i·randM + randSlot·slot).
const (
	randM    = 7919
	randSlot = 101
)

// posExpr is a position or size as a string: pct of the area's width or
// height (or its larger or smaller side) plus dips.
type posExpr struct {
	pct, dips float32
	side      byte // 0: the axis's; 'M': the larger side; 'm': the smaller
}

var posRe = regexp.MustCompile(`^(-?[0-9]*\.?[0-9]+)%(?:\s*([+-])\s*([0-9]*\.?[0-9]+))?$`)

func parsePos(s string) (posExpr, error) {
	s = strings.TrimSpace(s)
	for _, side := range []struct {
		prefix string
		b      byte
	}{{"%max ", 'M'}, {"%min ", 'm'}} {
		if rest, ok := strings.CutPrefix(s, side.prefix); ok {
			n, err := strconv.ParseFloat(strings.TrimSpace(rest), 32)
			if err != nil {
				return posExpr{}, fmt.Errorf("%q: %s wants a number", s, strings.TrimSpace(side.prefix))
			}
			return posExpr{pct: float32(n) / 100, side: side.b}, nil
		}
	}
	m := posRe.FindStringSubmatch(s)
	if m == nil {
		return posExpr{}, fmt.Errorf(`%q is not a number, "37%%", "100%% - 38", "%%max 50" or "%%min 50"`, s)
	}
	pct, _ := strconv.ParseFloat(m[1], 32)
	e := posExpr{pct: float32(pct) / 100}
	if m[2] != "" {
		d, _ := strconv.ParseFloat(m[3], 32)
		e.dips = float32(d)
		if m[2] == "-" {
			e.dips = -e.dips
		}
	}
	return e, nil
}

func (p *Pack) expr(s string) (posExpr, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.exprs == nil {
		p.exprs = map[string]posExpr{}
	}
	if e, ok := p.exprs[s]; ok {
		return e, true
	}
	e, err := parsePos(s)
	if err != nil {
		return posExpr{}, false
	}
	p.exprs[s] = e
	return e, true
}

// isVarying says whether o is one of the varying values.
func varyingKind(o *Obj) string {
	for _, k := range []string{"pick", "rand", "twinkle", "blink", "swing"} {
		if o.Has(k) {
			return k
		}
	}
	if o.Has("light") && o.Has("dark") && len(o.Keys) == 2 {
		return "theme"
	}
	return ""
}

// res resolves v to a plain value: varying values, {light, dark} and
// $param references give what they stand for here.
func (d *drawer) res(v any) any {
	for range 16 {
		switch t := v.(type) {
		case string:
			switch t {
			case "$radius":
				return float64(d.env.Radius)
			case "$w":
				return float64(d.W)
			case "$h":
				return float64(d.H)
			}
			if name, ok := strings.CutPrefix(t, "$param."); ok && !strings.Contains(name, "@") {
				pv, ok := d.param(name)
				if !ok {
					return nil
				}
				return pv
			}
			return t
		case *Obj:
			switch varyingKind(t) {
			case "pick":
				list, _ := t.Get("pick").([]any)
				if len(list) == 0 {
					return nil
				}
				var idx int
				if r, _ := t.Get("rand").(bool); r {
					idx = int(Hash(d.cp.seed+d.cp.i*randM) * float32(len(list)))
				} else {
					idx = d.cp.i % len(list)
				}
				v = list[min(max(idx, 0), len(list)-1)]
				continue
			case "rand":
				a, b := d.pair(t.Get("rand"))
				return float64(a + (b-a)*Hash(d.cp.seed+d.cp.i*randM+randSlot*d.slot(t)))
			case "twinkle":
				a, b := d.pair(t.Get("twinkle"))
				return float64(a + (b-a)*Hash(d.cp.i*17+d.env.Phase))
			case "blink":
				a, b := d.pair(t.Get("blink"))
				if d.env.Phase%2 != 0 {
					return float64(b)
				}
				return float64(a)
			case "swing":
				s, _ := t.Get("swing").(*Obj)
				deg := d.num(s.Get("deg"))
				period := d.num(s.Get("period"))
				phase := d.num(s.Get("phase"))
				if period <= 0 {
					return float64(0)
				}
				return float64(deg) * math.Sin(2*math.Pi*d.env.Time/float64(period)+float64(phase))
			case "theme":
				if d.env.Dark {
					v = t.Get("dark")
				} else {
					v = t.Get("light")
				}
				continue
			}
			return t
		default:
			return v
		}
	}
	return nil
}

// resDeep resolves v and, inside lists, each element: a symbol's
// parameters are resolved where the symbol is used.
func (d *drawer) resDeep(v any) any {
	v = d.res(v)
	if a, ok := v.([]any); ok {
		out := make([]any, len(a))
		for i, e := range a {
			out[i] = d.resDeep(e)
		}
		return out
	}
	if s, ok := v.(string); ok && strings.HasPrefix(s, "$param.") {
		// "$param.x@0.4" of the scope that uses the symbol: resolved to a
		// color there.
		return d.color(s)
	}
	return v
}

func (d *drawer) param(name string) (any, bool) {
	for s := d.scope; s != nil; s = s.up {
		if v, ok := s.params[name]; ok {
			return v, true
		}
		break // a symbol sees only its own parameters
	}
	return nil, false
}

func (d *drawer) pair(v any) (float32, float32) {
	a, _ := v.([]any)
	if len(a) != 2 {
		return 0, 0
	}
	return d.num(a[0]), d.num(a[1])
}

// slot is o's place among the rand fields of the drawing being copied,
// counted from 1, depth first in JSON order.
func (d *drawer) slot(o *Obj) int {
	root := d.root
	if root == nil {
		return 1
	}
	d.p.mu.Lock()
	defer d.p.mu.Unlock()
	if d.p.slots == nil {
		d.p.slots = map[any]map[*Obj]int{}
	}
	key := rootKey(root)
	m := d.p.slots[key]
	if m == nil {
		m = map[*Obj]int{}
		n := 0
		var walk func(v any)
		walk = func(v any) {
			switch t := v.(type) {
			case *Obj:
				if _, isList := t.Get("rand").([]any); isList && !t.Has("pick") {
					n++
					m[t] = n
				}
				for _, k := range t.Keys {
					walk(t.M[k])
				}
			case []any:
				for _, e := range t {
					walk(e)
				}
			}
		}
		walk(root)
		d.p.slots[key] = m
	}
	if s, ok := m[o]; ok {
		return s
	}
	return 1
}

// rootKey is a map key for a root, which may be a list.
func rootKey(root any) any {
	if a, ok := root.([]any); ok {
		if len(a) == 0 {
			return nil
		}
		return &a[0]
	}
	return root
}

// num is v as a number; a string is a length along x.
func (d *drawer) num(v any) float32 {
	switch t := d.res(v).(type) {
	case float64:
		return float32(t)
	case string:
		return d.length(t, 0)
	case bool:
		if t {
			return 1
		}
	}
	return 0
}

// length is a position or size along axis (0 x, 1 y) in the frame being
// drawn: DIPs times unit, or a share of the area.
func (d *drawer) length(v any, axis int) float32 {
	switch t := d.res(v).(type) {
	case float64:
		return float32(t) * d.unit
	case string:
		e, ok := d.p.expr(t)
		if !ok {
			return 0
		}
		dim := d.W
		switch {
		case e.side == 'M':
			dim = max(d.W, d.H)
		case e.side == 'm':
			dim = min(d.W, d.H)
		case axis == 1:
			dim = d.H
		}
		return e.pct*dim + e.dips*d.unit
	}
	return 0
}

// point is an [x, y].
func (d *drawer) point(v any) (float32, float32) {
	a, _ := d.res(v).([]any)
	if len(a) != 2 {
		return 0, 0
	}
	return d.length(a[0], 0), d.length(a[1], 1)
}

func (d *drawer) str(v any) string {
	s, _ := d.res(v).(string)
	return s
}

func (d *drawer) boolean(v any) bool {
	b, _ := d.res(v).(bool)
	return b
}

// color is v as a color: fixed, a palette token, a skin color or a
// parameter, each with an optional alpha.
func (d *drawer) color(v any) style.Color {
	c, _ := d.colorErr(v, 0)
	return c
}

var errNoColor = errors.New("no color")

func (d *drawer) colorErr(v any, depth int) (style.Color, error) {
	v = d.res(v)
	if c, ok := v.(style.Color); ok {
		return c, nil
	}
	s, ok := v.(string)
	if !ok {
		return style.Color{}, errNoColor
	}
	if !strings.HasPrefix(s, "$") {
		return fixedColor(s)
	}
	name, alpha, hasAlpha := strings.Cut(s[1:], "@")
	c, err := d.named(name, depth)
	if err != nil {
		return style.Color{}, err
	}
	if hasAlpha {
		a, err := parseAlpha(alpha)
		if err != nil {
			return style.Color{}, err
		}
		c = c.Alpha(a)
	}
	return c, nil
}

// named is the color called name: a parameter, the app's, the palette's,
// or the skin's own.
func (d *drawer) named(name string, depth int) (style.Color, error) {
	if depth > 8 {
		return style.Color{}, fmt.Errorf("$%s refers back to itself", name)
	}
	if pname, ok := strings.CutPrefix(name, "param."); ok {
		pv, ok := d.param(pname)
		if !ok {
			return style.Color{}, fmt.Errorf("$param.%s: no such parameter", pname)
		}
		return d.colorErr(pv, depth+1)
	}
	if d.env.Token != nil {
		if c, ok := d.env.Token(name); ok {
			return c, nil
		}
	}
	if d.pal != nil {
		if c, ok := d.pal.Token(name); ok {
			return c, nil
		}
	}
	if cv, ok := d.p.colors[name]; ok {
		return d.colorErr(cv, depth+1)
	}
	if name == "accent" || name == "accentLine" {
		if c, err := fixedColor(d.p.Accent); err == nil {
			return c, nil
		}
	}
	if name == "onAccent" && d.pal != nil {
		return d.pal.Paper, nil
	}
	return style.Color{}, fmt.Errorf("$%s: no such color", name)
}

// paint is a fill or a stroke: a color or a gradient.
type paint struct {
	ok     bool
	c      style.Color
	linear *ui.LinearGradient
	radial *radial
}

type radial struct {
	cx, cy, r float32
	stops     []ui.GradientStop
}

func (d *drawer) paint(v any) paint {
	v = d.res(v)
	if v == nil {
		return paint{}
	}
	o, ok := v.(*Obj)
	if !ok {
		c, err := d.colorErr(v, 0)
		if err != nil {
			return paint{}
		}
		return paint{ok: true, c: c.Alpha(d.alpha)}
	}
	stops := func(g *Obj) []ui.GradientStop {
		var out []ui.GradientStop
		list, _ := d.res(g.Get("stops")).([]any)
		for _, s := range list {
			pair, _ := d.res(s).([]any)
			if len(pair) != 2 {
				continue
			}
			out = append(out, ui.GradientStop{Color: d.color(pair[0]).Alpha(d.alpha), At: d.num(pair[1])})
		}
		return out
	}
	if g, ok := d.res(o.Get("linear")).(*Obj); ok {
		return paint{ok: true, linear: &ui.LinearGradient{Angle: d.num(g.Get("angle")), Stops: stops(g)}}
	}
	if g, ok := d.res(o.Get("radial")).(*Obj); ok {
		r := &radial{cx: .5, cy: .5, r: 1, stops: stops(g)}
		if c, ok := d.res(g.Get("center")).([]any); ok && len(c) == 2 {
			r.cx, r.cy = d.num(c[0]), d.num(c[1])
		}
		if g.Has("r") {
			r.r = d.num(g.Get("r"))
		}
		return paint{ok: true, radial: r}
	}
	return paint{}
}

// cond is a when.
func (d *drawer) cond(v any) bool {
	// A when is an object of conditions, never a varying value: {"dark":
	// true} is no {light, dark}.
	o, ok := v.(*Obj)
	if !ok {
		o, ok = d.res(v).(*Obj)
	}
	if !ok {
		return true
	}
	for _, k := range o.Keys {
		val := d.res(o.M[k])
		switch k {
		case "dark":
			if b, _ := val.(bool); b != d.env.Dark {
				return false
			}
		case "minWidth":
			if f, _ := val.(float64); d.W < float32(f) {
				return false
			}
		case "maxWidth":
			if f, _ := val.(float64); d.W >= float32(f) {
				return false
			}
		case "minHeight":
			if f, _ := val.(float64); d.H < float32(f) {
				return false
			}
		case "maxHeight":
			if f, _ := val.(float64); d.H >= float32(f) {
				return false
			}
		case "platform":
			plat := d.env.Platform
			if plat == "" {
				plat = "desktop"
			}
			if s, _ := val.(string); s != plat {
				return false
			}
		case "on":
			if b, _ := val.(bool); b != d.env.On {
				return false
			}
		case "cell":
			if s, _ := val.(string); s != d.env.Cell {
				return false
			}
		case "tabBar":
			if b, _ := val.(bool); b != d.env.TabBar {
				return false
			}
		case "motion":
			if b, _ := val.(bool); b != d.env.Motion {
				return false
			}
		}
	}
	return true
}
