package skinpack

import (
	"bytes"
	"fmt"
	"image"
	"io/fs"
	"math"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Finding is one thing Check found, at a field of skin.json: an error,
// which keeps the pack from being installed, or a warning.
type Finding struct {
	Path string
	Msg  string
	Warn bool
}

func (f Finding) String() string {
	if f.Warn {
		return f.Path + ": warning: " + f.Msg
	}
	return f.Path + ": " + f.Msg
}

// The budgets of the spec.
const (
	maxJSON        = 256 << 10
	maxPack        = 2 << 20
	maxImage       = 1 << 20
	maxImageSide   = 2048
	maxStatic      = 4000
	maxTwinkle     = 600
	minDensity     = 1500
	maxFramesLayer = 2
	maxFPS         = 30
	maxDepth       = 4
)

// BudgetSize is the window the budgets are counted at.
var BudgetSize = [2]float32{1440, 900}

// Langs are the languages of names and notes.
var Langs = []string{"zh", "en", "ja", "zh-Hant"}

var semverRe = regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$`)

type checker struct {
	p   *Pack
	out []Finding
}

func (c *checker) err(path, format string, a ...any) {
	c.out = append(c.out, Finding{Path: path, Msg: fmt.Sprintf(format, a...)})
}

func (c *checker) warn(path, format string, a ...any) {
	c.out = append(c.out, Finding{Path: path, Msg: fmt.Sprintf(format, a...), Warn: true})
}

// Check validates the pack against the spec: its fields, its references
// (every $color, $param, symbol and image), the contrast of its palettes
// and its budgets. Each finding names the field, as
// surfaces.window.layers[2].items[0].fill.
func (p *Pack) Check() []Finding {
	c := &checker{p: p}
	c.top()
	sort.SliceStable(c.out, func(i, j int) bool { return !c.out[i].Warn && c.out[j].Warn })
	return c.out
}

func join(base, key string) string {
	if base == "" {
		return key
	}
	return base + "." + key
}

func idx(base string, i int) string { return fmt.Sprintf("%s[%d]", base, i) }

func (c *checker) known(path string, o *Obj, keys ...string) {
	for _, k := range o.Keys {
		if !slices.Contains(keys, k) {
			c.warn(join(path, k), "unknown field (known: %s)", strings.Join(keys, ", "))
		}
	}
}

func (c *checker) top() {
	p, o := c.p, c.p.raw
	c.known("", o, "$schema", "format", "id", "version", "minApp", "author", "license", "names", "notes", "tags",
		"accent", "motion", "look", "colors", "light", "dark", "symbols", "surfaces", "adorn")
	if f, ok := o.Get("format").(float64); !ok || f != Format {
		c.err("format", "must be %d", Format)
	}
	if p.folder != "" && p.folder != p.ID {
		c.err("id", "%q is not the folder's name, %q", p.ID, p.folder)
	}
	if !semverRe.MatchString(p.Version) {
		c.err("version", "%q is not a semver like 1.0.0", p.Version)
	}
	if !semverRe.MatchString(p.MinApp) {
		c.err("minApp", "%q is not a version like 0.5.0", p.MinApp)
	}
	c.langMap("names", o.Get("names"), true)
	if o.Has("notes") {
		c.langMap("notes", o.Get("notes"), false)
	}
	if t := o.Get("tags"); t != nil {
		if a, ok := t.([]any); !ok {
			c.err("tags", "must be a list of strings")
		} else {
			for i, v := range a {
				if _, ok := v.(string); !ok {
					c.err(idx("tags", i), "must be a string")
				}
			}
		}
	}
	if !accentRe.MatchString(p.Accent) {
		c.err("accent", "%q is not #RRGGBB", p.Accent)
	}
	if m := o.Get("motion"); m != nil {
		mo, ok := m.(*Obj)
		if !ok {
			c.err("motion", "must be an object, as {\"twinkle\": 900}")
		} else {
			c.known("motion", mo, "twinkle")
			if t, ok := mo.Get("twinkle").(float64); mo.Has("twinkle") && (!ok || t < 100 || t > 10000) {
				c.err("motion.twinkle", "must be the ms per step, 100 to 10000")
			}
		}
	}
	c.look()
	c.colors()
	if o.Get("light") == nil && o.Get("dark") == nil {
		c.err("light", "the pack has neither a light nor a dark palette")
	}
	for _, k := range []string{"light", "dark"} {
		if v := o.Get(k); v != nil {
			c.palette(k, v)
		}
	}
	c.symbols()
	c.surfaces()
	c.adorn()
	c.files()
}

var accentRe = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

func (c *checker) langMap(path string, v any, required bool) {
	o, ok := v.(*Obj)
	if !ok {
		if required || v != nil {
			c.err(path, "must be a map of language to text, with zh and en")
		}
		return
	}
	for _, l := range []string{"zh", "en"} {
		if s, _ := o.Get(l).(string); s == "" && required {
			c.err(join(path, l), "is required")
		}
	}
	for _, k := range o.Keys {
		if !slices.Contains(Langs, k) {
			c.warn(join(path, k), "unknown language (known: %s)", strings.Join(Langs, ", "))
		}
		if _, ok := o.M[k].(string); !ok {
			c.err(join(path, k), "must be text")
		}
	}
}

// genericFaces end a family list.
var genericFaces = []string{"serif", "sans-serif", "monospace", "system-ui"}

// knownFaces are faces the platforms are known to have, or Bowel bundles.
var knownFaces = []string{"Raise Sans", "PingFang SC", "Jost", "IBM Plex Mono", "Georgia", "Songti SC", "SF Mono",
	"Menlo", "Helvetica", "Helvetica Neue", "Arial", "Times New Roman", "Courier New", "Didot", "Bodoni 72",
	"Futura", "DIN Alternate", "Arial Rounded MT Bold", "Avenir", "Avenir Next", "Gill Sans", "Palatino",
	"Hiragino Sans", "Noto Sans", "Noto Serif", "Roboto", "Segoe UI", "Consolas"}

func (c *checker) face(path string, v any) {
	if v == nil {
		return
	}
	s, ok := v.(string)
	if !ok {
		c.err(path, "must be a face preset or a family list")
		return
	}
	if _, ok := Faces[s]; ok {
		return
	}
	fams := strings.Split(s, ",")
	last := strings.TrimSpace(fams[len(fams)-1])
	if !slices.Contains(genericFaces, last) {
		c.err(path, "%q is not a preset (%s) and does not end in a generic family (%s)", s, strings.Join(sortedKeys(Faces), ", "), strings.Join(genericFaces, ", "))
	}
	for _, f := range fams {
		if slices.Contains(knownFaces, strings.TrimSpace(f)) {
			return
		}
	}
	c.warn(path, "none of %q is a face the platforms are known to have", s)
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (c *checker) look() {
	v := c.p.raw.Get("look")
	if v == nil {
		return
	}
	o, ok := v.(*Obj)
	if !ok {
		c.err("look", "must be an object")
		return
	}
	c.known("look", o, "font", "display", "label", "round", "caps", "pick", "tags", "marker", "console")
	for _, k := range []string{"font", "display", "label"} {
		c.face(join("look", k), o.Get(k))
	}
	if r := o.Get("round"); r != nil {
		if f, ok := r.(float64); !ok || f < 0 || f > 2 {
			c.err("look.round", "must be a number from 0 (square) to 2")
		}
	}
	for _, k := range []string{"caps", "console"} {
		if v := o.Get(k); v != nil {
			if _, ok := v.(bool); !ok {
				c.err(join("look", k), "must be true or false")
			}
		}
	}
	for k, allowed := range map[string][]string{"pick": {"", "bracket", "block"}, "tags": {"", "solid", "outline"}, "marker": {"", "box", "cross"}} {
		if v := o.Get(k); v != nil {
			if s, ok := v.(string); !ok || !slices.Contains(allowed, s) {
				c.err(join("look", k), "must be one of %q", allowed)
			}
		}
	}
}

// reserved are the names a skin color can't take.
func reserved(name string) bool {
	return slices.Contains(tokens, name) || slices.Contains(appTokens, name) || name == "route" || name == "glow" ||
		name == "param" || name == "radius" || name == "w" || name == "h"
}

func (c *checker) colors() {
	v := c.p.raw.Get("colors")
	if v == nil {
		return
	}
	o, ok := v.(*Obj)
	if !ok {
		c.err("colors", "must be an object of names to colors")
		return
	}
	for _, k := range o.Keys {
		path := join("colors", k)
		if reserved(k) {
			c.err(path, "%q is a palette token's name", k)
		}
		c.value(path, o.M[k], tColor, ctx{})
	}
}

func (c *checker) palette(key string, v any) {
	o, ok := v.(*Obj)
	if !ok {
		c.err(key, "must be an object of the palette's tokens")
		return
	}
	known := append(slices.Clone(tokens), "route", "glow")
	c.known(key, o, known...)
	for _, t := range tokens {
		if _, err := fixedColor(o.Get(t)); err != nil {
			c.err(join(key, t), "%v", err)
		}
	}
	if r, ok := o.Get("route").(*Obj); !ok {
		c.err(join(key, "route"), "must be an object with a color for each of %s", strings.Join(Routes, ", "))
	} else {
		c.known(join(key, "route"), r, Routes...)
		for _, id := range Routes {
			if _, err := fixedColor(r.Get(id)); err != nil {
				c.err(join(key, "route."+id), "%v", err)
			}
		}
	}
	if g := o.Get("glow"); g != nil {
		if _, err := fixedColor(g); err != nil {
			c.err(join(key, "glow"), "%v (or null for none)", err)
		}
	}
	pal := c.p.Light
	if key == "dark" {
		pal = c.p.Dark
	}
	if pal == nil {
		return
	}
	for _, need := range []struct {
		token string
		min   float64
	}{{"ink", 7}, {"ink2", 4.5}, {"mute", 3}} {
		col, _ := pal.Token(need.token)
		if r := Contrast(col, pal.Paper); r < need.min {
			c.err(join(key, need.token), "contrast on paper is %.2f:1, under %.1f:1", r, need.min)
		}
	}
	// Routes are lines and marks, not text: 3:1 is the aim, and under
	// 2.5:1 (2:1 for direct, which bypasses the proxy and is drawn faint
	// on purpose) an error.
	for _, id := range Routes {
		r, floor := Contrast(pal.Route[id], pal.Paper), 2.5
		if id == "direct" {
			floor = 2
		}
		switch {
		case r < floor:
			c.err(join(key, "route."+id), "contrast on paper is %.2f:1, under %.1f:1", r, floor)
		case r < 3:
			c.warn(join(key, "route."+id), "contrast on paper is %.2f:1, under the 3:1 a route should have", r)
		}
	}
}

// Contrast is WCAG's contrast ratio of a and b.
func Contrast(a, b style.Color) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + .05) / (lb + .05)
}

func luminance(c style.Color) float64 {
	ch := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= .03928 {
			return s / 12.92
		}
		return math.Pow((s+.055)/1.055, 2.4)
	}
	return .2126*ch(c.R) + .7152*ch(c.G) + .0722*ch(c.B)
}

func (c *checker) symbols() {
	v := c.p.raw.Get("symbols")
	if v == nil {
		return
	}
	o, ok := v.(*Obj)
	if !ok {
		c.err("symbols", "must be an object of names to symbols")
		return
	}
	for _, name := range o.Keys {
		path := join("symbols", name)
		so, ok := o.M[name].(*Obj)
		if !ok {
			c.err(path, "must be an object with items")
			continue
		}
		c.known(path, so, "params", "unit", "items")
		if u := so.Get("unit"); u != nil {
			if f, ok := u.(float64); !ok || f <= 0 {
				c.err(join(path, "unit"), "must be a number above 0")
			}
		}
		var params []string
		if pv := so.Get("params"); pv != nil {
			po, ok := pv.(*Obj)
			if !ok {
				c.err(join(path, "params"), "must be an object of names to defaults")
			} else {
				params = po.Keys
				for _, k := range po.Keys {
					c.paramValue(join(path, "params."+k), po.M[k])
				}
			}
		}
		items, ok := so.Get("items").([]any)
		if !ok {
			c.err(join(path, "items"), "must be a list of items")
			continue
		}
		cx := ctx{symbol: name, params: params, motion: "symbol"}
		for i, it := range items {
			c.item(idx(join(path, "items"), i), it, cx)
		}
		// Depth, and no symbol in itself.
		if d, cyc := c.symDepth(name, nil); cyc != "" {
			c.err(path, "uses itself (%s)", cyc)
		} else if d > maxDepth {
			c.err(path, "symbols use symbols %d deep; at most %d", d, maxDepth)
		}
	}
}

func (c *checker) paramValue(path string, v any) {
	switch t := v.(type) {
	case float64, bool:
	case string:
		if strings.HasPrefix(t, "#") || strings.HasPrefix(t, "$") {
			c.value(path, t, tColor, ctx{})
		}
	case *Obj:
		if varyingKind(t) == "theme" {
			c.paramValue(join(path, "light"), t.Get("light"))
			c.paramValue(join(path, "dark"), t.Get("dark"))
			return
		}
		c.err(path, "a parameter's default must be a color, a number or a string")
	default:
		c.err(path, "a parameter's default must be a color, a number or a string")
	}
}

// symDepth is how deep name's uses of symbols go, and the cycle when one
// uses itself.
func (c *checker) symDepth(name string, seen []string) (int, string) {
	if slices.Contains(seen, name) {
		return 0, strings.Join(append(seen, name), " → ")
	}
	sym := c.p.Symbols[name]
	if sym == nil {
		return 0, ""
	}
	deepest := 0
	var cyc string
	walkUses(sym.Items, func(n string) {
		if cyc != "" {
			return
		}
		d, cy := c.symDepth(n, append(seen, name))
		if cy != "" {
			cyc = cy
		}
		deepest = max(deepest, d)
	})
	return deepest + 1, cyc
}

func walkUses(v any, fn func(string)) {
	switch t := v.(type) {
	case *Obj:
		if k, _ := t.Get("kind").(string); k == "use" {
			if s, ok := t.Get("symbol").(string); ok {
				fn(s)
			}
		}
		for _, k := range t.Keys {
			walkUses(t.M[k], fn)
		}
	case []any:
		for _, e := range t {
			walkUses(e, fn)
		}
	}
}

var surfaceNames = []string{"window", "card", "map"}

func (c *checker) surfaces() {
	v := c.p.raw.Get("surfaces")
	if v == nil {
		return
	}
	o, ok := v.(*Obj)
	if !ok {
		c.err("surfaces", "must be an object with window, card or map")
		return
	}
	for _, name := range o.Keys {
		path := join("surfaces", name)
		if !slices.Contains(surfaceNames, name) {
			c.err(path, "unknown surface (known: %s)", strings.Join(surfaceNames, ", "))
		}
		so, ok := o.M[name].(*Obj)
		if !ok {
			c.err(path, "must be an object with layers")
			continue
		}
		c.known(path, so, "layers", "minSize")
		if ms := so.Get("minSize"); ms != nil {
			a, ok := ms.([]any)
			if !ok || len(a) != 2 {
				c.err(join(path, "minSize"), "must be [width, height]")
			} else {
				for i, e := range a {
					if _, ok := e.(float64); !ok {
						c.err(idx(join(path, "minSize"), i), "must be a number")
					}
				}
			}
		}
		layers, ok := so.Get("layers").([]any)
		if !ok {
			c.err(join(path, "layers"), "must be a list of layers")
			continue
		}
		frames := 0
		ids := map[string]bool{}
		for i, lv := range layers {
			lpath := idx(join(path, "layers"), i)
			lo, ok := lv.(*Obj)
			if !ok {
				c.err(lpath, "must be an object with items")
				continue
			}
			c.known(lpath, lo, "id", "motion", "scale", "when", "items")
			motion := "static"
			if m := lo.Get("motion"); m != nil {
				s, ok := m.(string)
				if !ok || !slices.Contains([]string{"static", "twinkle", "frames"}, s) {
					c.err(join(lpath, "motion"), "must be static, twinkle or frames")
				} else {
					motion = s
				}
			}
			if motion == "frames" {
				frames++
			}
			if id, _ := lo.Get("id").(string); id != "" {
				if ids[id] {
					c.warn(join(lpath, "id"), "another layer of %s is called %q", name, id)
				}
				ids[id] = true
			}
			if sc := lo.Get("scale"); sc != nil {
				c.layerScale(join(lpath, "scale"), sc)
			}
			if w := lo.Get("when"); w != nil {
				c.when(join(lpath, "when"), w)
			}
			items, ok := lo.Get("items").([]any)
			if !ok {
				c.err(join(lpath, "items"), "must be a list of items")
				continue
			}
			cx := ctx{motion: motion}
			for j, it := range items {
				c.item(idx(join(lpath, "items"), j), it, cx)
			}
			if motion == "twinkle" && !usesValue(items, "twinkle") && !usesValue(items, "blink") && !c.symbolsUse(items, "twinkle") {
				c.warn(join(lpath, "motion"), "a twinkle layer with no twinkle in it repaints for nothing; make it static")
			}
			c.budget(lpath, name, i)
		}
		if frames > maxFramesLayer {
			c.err(join(path, "layers"), "%d frames layers; at most %d", frames, maxFramesLayer)
		}
	}
}

// symbolsUse says whether a symbol the items use has a varying value of
// kind.
func (c *checker) symbolsUse(items any, kind string) bool {
	found := false
	walkUses(items, func(n string) {
		if s := c.p.Symbols[n]; s != nil && (usesValue(s.Items, kind) || c.symbolsUse(s.Items, kind)) {
			found = true
		}
	})
	return found
}

func (c *checker) layerScale(path string, v any) {
	switch t := v.(type) {
	case float64:
	case *Obj:
		c.known(path, t, "by", "ref", "min", "max")
		if by, ok := t.Get("by").(string); t.Has("by") && (!ok || !slices.Contains([]string{"width", "height", "min", "max"}, by)) {
			c.err(join(path, "by"), "must be width, height, min or max")
		}
		if r, ok := t.Get("ref").(float64); !ok || r <= 0 {
			c.err(join(path, "ref"), "must be a number above 0")
		}
		for _, k := range []string{"min", "max"} {
			if v := t.Get(k); v != nil {
				if _, ok := v.(float64); !ok {
					c.err(join(path, k), "must be a number")
				}
			}
		}
	default:
		c.err(path, "must be {\"by\": \"width\", \"ref\": 1000, \"max\": 1}")
	}
}

var whenKeys = []string{"dark", "minWidth", "maxWidth", "minHeight", "maxHeight", "platform", "tabBar", "motion", "on", "cell"}

// cellNames are the board's cells, for when.cell.
var cellNames = []string{"hero", "map", "mode", "takeover", "groups", "traffic", "apps", "events"}

func (c *checker) when(path string, v any) {
	o, ok := v.(*Obj)
	if !ok {
		c.err(path, "must be an object of conditions")
		return
	}
	for _, k := range o.Keys {
		val := o.M[k]
		p := join(path, k)
		switch k {
		case "dark", "tabBar", "motion", "on":
			if _, ok := val.(bool); !ok {
				c.err(p, "must be true or false")
			}
		case "minWidth", "maxWidth", "minHeight", "maxHeight":
			if _, ok := val.(float64); !ok {
				c.err(p, "must be a number of DIPs")
			}
		case "cell":
			if s, ok := val.(string); !ok || !slices.Contains(cellNames, s) {
				c.err(p, "must be one of %q", cellNames)
			}
		case "platform":
			if s, ok := val.(string); !ok || (s != "desktop" && s != "mobile") {
				c.err(p, "must be desktop or mobile")
			}
		default:
			c.err(p, "unknown condition (known: %s)", strings.Join(whenKeys, ", "))
		}
	}
}

// adornTargets are the controls a pack may adorn. The desktop has no
// tab-bar (Android's bottom tab bar); it checks it and draws nothing there.
var adornTargets = []string{"tab-track", "status-pill", "round-button", "primary-button", "tab-bar",
	"cell", "button", "picked", "exit", "pill", "switch-track", "switch-knob"}

func (c *checker) adorn() {
	v := c.p.raw.Get("adorn")
	if v == nil {
		return
	}
	o, ok := v.(*Obj)
	if !ok {
		c.err("adorn", "must be an object of targets to items")
		return
	}
	for _, k := range o.Keys {
		path := join("adorn", k)
		if k == "room" {
			if f, ok := o.M[k].(float64); !ok || f < 0 || f > 24 {
				c.err(path, "must be a number of DIPs, 0 to 24")
			}
			continue
		}
		if !slices.Contains(adornTargets, k) {
			c.err(path, "unknown target (known: %s)", strings.Join(adornTargets, ", "))
		}
		items, ok := o.M[k].([]any)
		if !ok {
			c.err(path, "must be a list of items")
			continue
		}
		for i, it := range items {
			c.item(idx(path, i), it, ctx{adorn: true, motion: "static"})
		}
	}
}

// files checks the pack's size and its images.
func (c *checker) files() {
	if len(c.p.data) > maxJSON {
		c.err("", "skin.json is %d KB; at most %d KB", len(c.p.data)>>10, maxJSON>>10)
	}
	total := 0
	_ = fs.WalkDir(c.p.fsys, ".", func(name string, de fs.DirEntry, err error) error {
		if err != nil || de.IsDir() {
			return nil
		}
		if info, err := de.Info(); err == nil {
			total += int(info.Size())
		}
		return nil
	})
	if total > maxPack {
		c.err("", "the pack is %d KB; at most %d KB", total>>10, maxPack>>10)
	}
}

// ctx is where an item is.
type ctx struct {
	symbol string
	params []string
	motion string // the layer's; "symbol" in a symbol, which may be in any
	adorn  bool
	copy   bool
}

type vtype int

const (
	tNum vtype = iota
	tLength
	tPos
	tColor
	tPaint
	tStr
	tBool
	tAlpha
	tRotate
)

// kindFields are each kind's own fields.
var kindFields = map[string][]string{
	"rect":      {"size", "radius", "cut", "fill", "stroke", "width", "origin"},
	"circle":    {"r", "fill", "stroke", "width"},
	"path":      {"d", "fill", "stroke", "width", "cap", "join", "dash"},
	"line":      {"to", "width", "color", "cap"},
	"glow":      {"r", "color"},
	"fill":      {"fill"},
	"vignette":  {"color", "from"},
	"grid":      {"step", "width", "color", "major"},
	"lines":     {"step", "width", "color", "angle"},
	"dots":      {"step", "r", "color", "angle", "center", "reach"},
	"grain":     {"amount", "color", "seed"},
	"image":     {"src", "size", "fit", "anchor"},
	"text":      {"text", "face", "size", "italic", "weight", "color", "maxWidth"},
	"group":     {"items", "clip"},
	"use":       {"symbol", "params"},
	"scatter":   {"count", "density", "region", "seed", "item"},
	"along":     {"curve", "every", "count", "from", "to", "orient", "seed", "item"},
	"ridge":     {"edge", "points", "depth", "ease", "bumps", "rough", "seed", "fill", "lift"},
	"drift":     {"depth", "lumps", "icicles", "fill", "shade"},
	"particles": {"density", "shapes", "starAbove", "size", "speed", "sway", "fall", "spin", "color", "alpha", "fps"},
}

// required are the fields a kind can't do without.
var required = map[string][]string{
	"rect": {"size"}, "circle": {"r"}, "path": {"d"}, "line": {"to"}, "glow": {"r", "color"}, "fill": {"fill"},
	"vignette": {"color"}, "grid": {"step", "color"}, "lines": {"step", "color"}, "dots": {"step", "r", "color"},
	"grain": {"amount", "color"}, "image": {"src"}, "text": {"text", "color"}, "group": {"items"},
	"use": {"symbol"}, "scatter": {"item"}, "along": {"curve", "item"}, "ridge": {"edge", "fill"},
	"drift": {"fill"}, "particles": {"density", "color"},
}

func (c *checker) item(path string, v any, cx ctx) {
	o, ok := v.(*Obj)
	if !ok {
		c.err(path, "must be an object with a kind")
		return
	}
	kind, _ := o.Get("kind").(string)
	fields, ok := kindFields[kind]
	if !ok {
		c.err(join(path, "kind"), "%q is not a kind (known: %s)", kind, strings.Join(sortedKeys(kindFields), ", "))
		return
	}
	c.known(path, o, append([]string{"kind", "at", "scale", "rotate", "alpha", "when", "id"}, fields...)...)
	for _, k := range required[kind] {
		if !o.Has(k) {
			c.err(join(path, k), "%s needs %s", kind, k)
		}
	}
	if o.Has("at") {
		c.point(join(path, "at"), o.Get("at"), cx)
	}
	if o.Has("rotate") {
		c.value(join(path, "rotate"), o.Get("rotate"), tRotate, cx)
	}
	if o.Has("alpha") && kind != "particles" {
		c.value(join(path, "alpha"), o.Get("alpha"), tAlpha, cx)
	}
	if o.Has("when") {
		c.when(join(path, "when"), o.Get("when"))
	}
	if o.Has("scale") {
		c.itemScale(join(path, "scale"), o.Get("scale"), cx)
	}
	f := func(k string, t vtype) {
		if o.Has(k) {
			c.value(join(path, k), o.Get(k), t, cx)
		}
	}
	enum := func(k string, allowed ...string) {
		if v := o.Get(k); v != nil {
			if s, ok := v.(string); !ok || !slices.Contains(allowed, s) {
				c.err(join(path, k), "must be one of %q", allowed)
			}
		}
	}
	switch kind {
	case "rect":
		c.pair(join(path, "size"), o.Get("size"), tLength, cx)
		f("radius", tLength)
		f("fill", tPaint)
		f("stroke", tPaint)
		f("width", tLength)
		if a, ok := o.Get("cut").([]any); ok {
			if len(a) != 4 {
				c.err(join(path, "cut"), "must be a length, or four: top left, top right, bottom right, bottom left")
			}
			for i, v := range a {
				c.value(idx(join(path, "cut"), i), v, tLength, cx)
			}
		} else {
			f("cut", tLength)
		}
		if fo, ok := o.Get("fill").(*Obj); ok && o.Has("cut") && fo.Has("radial") {
			c.err(join(path, "fill"), "a rect with cut corners takes a color or a linear gradient")
		}
		enum("origin", "center", "top-left")
	case "circle":
		f("r", tLength)
		f("fill", tPaint)
		f("stroke", tPaint)
		f("width", tLength)
	case "path":
		if ds, ok := o.Get("d").(string); !ok {
			c.err(join(path, "d"), "must be SVG path data")
		} else if err := checkPath(ds); err != nil {
			c.err(join(path, "d"), "%v", err)
		}
		f("fill", tPaint)
		f("stroke", tPaint)
		f("width", tLength)
		enum("cap", "butt", "round", "square")
		enum("join", "miter", "round", "bevel")
		if o.Has("dash") {
			c.pair(join(path, "dash"), o.Get("dash"), tNum, cx)
		}
		if !o.Has("fill") && !o.Has("stroke") {
			c.err(path, "a path needs a fill or a stroke")
		}
	case "line":
		c.point(join(path, "to"), o.Get("to"), cx)
		f("width", tLength)
		f("color", tColor)
		enum("cap", "butt", "round", "square")
		if !o.Has("color") {
			c.err(join(path, "color"), "line needs color")
		}
	case "glow":
		f("r", tLength)
		f("color", tColor)
	case "fill":
		f("fill", tPaint)
	case "vignette":
		f("color", tColor)
		f("from", tNum)
	case "grid":
		f("step", tLength)
		f("width", tLength)
		f("color", tColor)
		if m := o.Get("major"); m != nil {
			mo, ok := m.(*Obj)
			if !ok {
				c.err(join(path, "major"), "must be {\"every\": 5, \"color\": …}")
			} else {
				c.known(join(path, "major"), mo, "every", "color")
				c.value(join(path, "major.every"), mo.Get("every"), tNum, cx)
				c.value(join(path, "major.color"), mo.Get("color"), tColor, cx)
			}
		}
	case "lines":
		f("step", tLength)
		f("width", tLength)
		f("color", tColor)
		f("angle", tNum)
	case "dots":
		f("step", tLength)
		f("r", tLength)
		f("color", tColor)
		f("angle", tNum)
		if o.Has("center") {
			c.point(join(path, "center"), o.Get("center"), cx)
			if !o.Has("reach") {
				c.err(join(path, "reach"), "dots with a center need reach")
			}
		}
		f("reach", tLength)
	case "grain":
		f("amount", tNum)
		f("color", tColor)
		f("seed", tNum)
		if a, ok := o.Get("amount").(float64); ok && a < 300 {
			c.err(join(path, "amount"), "one speck per %g DIP² is too many; at least 300", a)
		}
	case "image":
		c.image(path, o, cx)
	case "text":
		c.langMap(join(path, "text"), o.Get("text"), false)
		if t, ok := o.Get("text").(*Obj); ok && !t.Has("en") {
			c.err(join(path, "text.en"), "is required; it is shown where a language has no text")
		}
		c.face(join(path, "face"), o.Get("face"))
		f("size", tLength)
		f("weight", tNum)
		f("color", tColor)
		f("maxWidth", tLength)
		if v := o.Get("italic"); v != nil {
			if _, ok := v.(bool); !ok {
				c.err(join(path, "italic"), "must be true or false")
			}
		}
	case "group":
		enum("clip", "self")
		if o.Get("clip") == "self" && !cx.adorn && cx.motion != "symbol" {
			c.err(join(path, "clip"), "\"self\" is the control's shape; only in adorn")
		}
		items, ok := o.Get("items").([]any)
		if !ok && o.Has("items") {
			c.err(join(path, "items"), "must be a list of items")
		}
		for i, it := range items {
			c.item(idx(join(path, "items"), i), it, cx)
		}
	case "use":
		name, _ := o.Get("symbol").(string)
		sym := c.p.Symbols[name]
		if sym == nil {
			c.err(join(path, "symbol"), "no symbol %q (there are: %s)", name, strings.Join(sortedKeys(c.p.Symbols), ", "))
			return
		}
		if pv := o.Get("params"); pv != nil {
			po, ok := pv.(*Obj)
			if !ok {
				c.err(join(path, "params"), "must be an object of the symbol's parameters")
			} else {
				for _, k := range po.Keys {
					if !sym.Params.Has(k) {
						c.err(join(path, "params."+k), "symbol %q has no parameter %q", name, k)
					}
					c.paramUse(join(path, "params."+k), po.M[k], cx)
				}
			}
		}
	case "scatter":
		f("count", tNum)
		f("density", tNum)
		f("seed", tNum)
		if !o.Has("count") && !o.Has("density") {
			c.err(path, "scatter needs count or density")
		}
		if r := o.Get("region"); r != nil {
			ro, ok := r.(*Obj)
			if !ok {
				c.err(join(path, "region"), "must be {\"rect\": [x0, y0, x1, y1]} or {\"polygon\": [[x, y], …]}")
			} else {
				c.known(join(path, "region"), ro, "rect", "polygon")
				if rc := ro.Get("rect"); rc != nil {
					a, ok := rc.([]any)
					if !ok || len(a) != 4 {
						c.err(join(path, "region.rect"), "must be [x0, y0, x1, y1]")
					} else {
						for i, e := range a {
							c.value(idx(join(path, "region.rect"), i), e, tPos, cx)
						}
					}
				}
				if pg := ro.Get("polygon"); pg != nil {
					a, ok := pg.([]any)
					if !ok || len(a) < 3 {
						c.err(join(path, "region.polygon"), "must be 3 or more [x, y] points")
					} else {
						for i, e := range a {
							c.point(idx(join(path, "region.polygon"), i), e, cx)
						}
					}
				}
			}
		}
		cc := cx
		cc.copy = true
		c.item(join(path, "item"), o.Get("item"), cc)
	case "along":
		c.curve(join(path, "curve"), o.Get("curve"), cx)
		f("every", tLength)
		f("count", tNum)
		f("from", tNum)
		f("to", tNum)
		f("seed", tNum)
		if !o.Has("every") && !o.Has("count") {
			c.err(path, "along needs every or count")
		}
		cc := cx
		cc.copy = true
		c.item(join(path, "item"), o.Get("item"), cc)
	case "ridge":
		enum("edge", "top", "bottom", "left", "right")
		enum("ease", "linear", "quad", "smooth")
		f("fill", tPaint)
		f("lift", tLength)
		f("bumps", tNum)
		f("seed", tNum)
		if pts := o.Get("points"); pts != nil {
			a, ok := pts.([]any)
			if !ok || len(a) == 0 {
				c.err(join(path, "points"), "must be a list of [fraction, height]")
			}
			for i, e := range a {
				pr, ok := e.([]any)
				if !ok || len(pr) != 2 {
					c.err(idx(join(path, "points"), i), "must be [fraction, height]")
					continue
				}
				c.value(idx(join(path, "points"), i)+"[0]", pr[0], tNum, cx)
				c.value(idx(join(path, "points"), i)+"[1]", pr[1], tPos, cx)
			}
		} else if !o.Has("depth") {
			c.err(path, "ridge needs points or depth")
		}
		if d := o.Get("depth"); d != nil {
			if a, ok := d.([]any); ok {
				c.pair(join(path, "depth"), a, tLength, cx)
			} else {
				f("depth", tLength)
			}
		}
		if o.Has("rough") {
			c.pair(join(path, "rough"), o.Get("rough"), tLength, cx)
		}
	case "drift":
		if !cx.adorn {
			c.err(join(path, "kind"), "drift lies on a control; only in adorn")
		}
		f("depth", tNum)
		f("lumps", tNum)
		f("fill", tColor)
		f("shade", tColor)
		if o.Has("icicles") {
			c.pair(join(path, "icicles"), o.Get("icicles"), tNum, cx)
		}
	case "particles":
		if cx.motion != "frames" && cx.motion != "symbol" {
			c.warn(join(path, "kind"), "particles move only in a frames layer; here they hold still")
		}
		if d, ok := o.Get("density").(float64); !ok || d < minDensity {
			c.err(join(path, "density"), "must be at least %d (DIP² per particle)", minDensity)
		}
		if fps, ok := o.Get("fps").(float64); o.Has("fps") && (!ok || fps <= 0 || fps > maxFPS) {
			c.err(join(path, "fps"), "must be above 0 and at most %d", maxFPS)
		}
		if sh, ok := o.Get("shapes").([]any); ok {
			for i, s := range sh {
				if _, ok := Shapes[fmt.Sprint(s)]; !ok {
					c.err(idx(join(path, "shapes"), i), "%v is not a shape (known: %s)", s, strings.Join(sortedKeys(Shapes), ", "))
				}
			}
		} else if o.Has("shapes") {
			c.err(join(path, "shapes"), "must be a list of shapes")
		}
		enum("fall", "down", "up", "left", "right")
		for _, k := range []string{"size", "speed", "sway"} {
			if o.Has(k) {
				c.pair(join(path, k), o.Get(k), tNum, cx)
			}
		}
		if a := o.Get("alpha"); a != nil {
			c.particleAlpha(join(path, "alpha"), a)
		}
		f("color", tColor)
		f("spin", tNum)
		f("starAbove", tNum)
	}
}

func (c *checker) particleAlpha(path string, v any) {
	if o, ok := v.(*Obj); ok && varyingKind(o) == "theme" {
		for _, k := range []string{"light", "dark"} {
			if o.Has(k) {
				c.particleAlpha(join(path, k), o.Get(k))
			}
		}
		return
	}
	a, ok := v.([]any)
	if !ok || len(a) != 2 {
		c.err(path, "must be [far, near], each 0 to 1")
		return
	}
	for i, e := range a {
		if f, ok := e.(float64); !ok || f < 0 || f > 1 {
			c.err(idx(path, i), "must be 0 to 1")
		}
	}
}

func (c *checker) paramUse(path string, v any, cx ctx) {
	switch t := v.(type) {
	case float64, bool:
	case string:
		if strings.HasPrefix(t, "#") || strings.HasPrefix(t, "$") {
			c.value(path, t, tColor, cx)
		}
	case *Obj:
		c.value(path, t, tStr, cx)
	case []any:
	default:
		c.err(path, "must be a color, a number or a string")
	}
}

func (c *checker) itemScale(path string, v any, cx ctx) {
	switch t := v.(type) {
	case string:
		if _, err := parsePos(t); err != nil {
			c.err(path, "%v", err)
		}
	case []any:
		c.pair(path, t, tPos, cx)
	default:
		c.value(path, v, tNum, cx)
	}
}

func (c *checker) pair(path string, v any, t vtype, cx ctx) {
	if o, ok := v.(*Obj); ok && varyingKind(o) == "theme" {
		for _, k := range []string{"light", "dark"} {
			if o.Has(k) {
				c.pair(join(path, k), o.Get(k), t, cx)
			}
		}
		return
	}
	if s, ok := v.(string); ok && strings.HasPrefix(s, "$param.") {
		c.value(path, s, tStr, cx)
		return
	}
	a, ok := v.([]any)
	if !ok || len(a) != 2 {
		c.err(path, "must be a pair, [a, b]")
		return
	}
	for i, e := range a {
		c.value(idx(path, i), e, t, cx)
	}
}

func (c *checker) point(path string, v any, cx ctx) { c.pair(path, v, tPos, cx) }

func (c *checker) curve(path string, v any, cx ctx) {
	o, ok := v.(*Obj)
	if !ok {
		c.err(path, "must be {\"catenary\": …} or {\"d\": \"M0 0 …\"}")
		return
	}
	c.known(path, o, "catenary", "d")
	if cat, ok := o.Get("catenary").(*Obj); ok {
		cp := join(path, "catenary")
		c.known(cp, cat, "from", "to", "through", "sag")
		if th, ok := cat.Get("through").([]any); ok {
			if len(th) < 2 {
				c.err(join(cp, "through"), "must be 2 or more points")
			}
			for i, e := range th {
				c.point(idx(join(cp, "through"), i), e, cx)
			}
		} else {
			if !cat.Has("from") || !cat.Has("to") {
				c.err(cp, "needs from and to, or through")
			}
			if cat.Has("from") {
				c.point(join(cp, "from"), cat.Get("from"), cx)
			}
			if cat.Has("to") {
				c.point(join(cp, "to"), cat.Get("to"), cx)
			}
		}
		if cat.Has("sag") {
			c.value(join(cp, "sag"), cat.Get("sag"), tLength, cx)
		}
		return
	}
	if ds, ok := o.Get("d").(string); ok {
		if _, err := flatten(ds); err != nil {
			c.err(join(path, "d"), "%v", err)
		}
		return
	}
	c.err(path, "needs catenary or d")
}

func (c *checker) image(path string, o *Obj, cx ctx) {
	src, _ := o.Get("src").(string)
	sp := join(path, "src")
	switch strings.ToLower(path_ext(src)) {
	case ".png", ".webp", ".svg":
	default:
		c.err(sp, "%q is not a PNG, WebP or SVG", src)
		return
	}
	data, err := c.p.readFile(src)
	if err != nil {
		c.err(sp, "%v", err)
		return
	}
	if len(data) > maxImage {
		c.err(sp, "%q is %d KB; at most %d KB", src, len(data)>>10, maxImage>>10)
	}
	if strings.HasSuffix(strings.ToLower(src), ".png") {
		if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil {
			c.err(sp, "%q: %v", src, err)
		} else if cfg.Width > maxImageSide || cfg.Height > maxImageSide {
			c.err(sp, "%q is %d×%d px; at most %d on a side", src, cfg.Width, cfg.Height, maxImageSide)
		}
	}
	if o.Has("size") {
		c.pair(join(path, "size"), o.Get("size"), tLength, cx)
	}
	if v := o.Get("fit"); v != nil {
		if s, ok := v.(string); !ok || !slices.Contains([]string{"fill", "contain", "cover", "tile"}, s) {
			c.err(join(path, "fit"), "must be fill, contain, cover or tile")
		}
	}
}

func path_ext(s string) string { return path.Ext(s) }

// value checks a value of type t, varying values and references
// included.
func (c *checker) value(path string, v any, t vtype, cx ctx) {
	switch x := v.(type) {
	case nil:
		c.err(path, "is null")
	case float64:
		switch t {
		case tColor, tPaint:
			c.err(path, "%v is not a color", x)
		case tAlpha:
			if x < 0 || x > 1 {
				c.err(path, "must be 0 to 1")
			}
		case tStr:
		case tBool:
			c.err(path, "must be true or false")
		}
	case bool:
		if t != tBool && t != tStr {
			c.err(path, "%v is not a %s", x, typeName(t))
		}
	case string:
		c.str(path, x, t, cx)
	case []any:
		if t == tStr {
			return
		}
		c.err(path, "a list is not a %s", typeName(t))
	case *Obj:
		c.obj(path, x, t, cx)
	}
}

func typeName(t vtype) string {
	switch t {
	case tColor:
		return "color"
	case tPaint:
		return "color or gradient"
	case tLength:
		return "length"
	case tPos:
		return "position"
	case tBool:
		return "boolean"
	case tStr:
		return "string"
	}
	return "number"
}

func (c *checker) str(path, s string, t vtype, cx ctx) {
	if name, ok := strings.CutPrefix(s, "$param."); ok {
		name, _, _ = strings.Cut(name, "@")
		if cx.symbol == "" {
			c.err(path, "%q: $param can only be used inside a symbol", s)
		} else if !slices.Contains(cx.params, name) {
			c.err(path, "%q: symbol %q has no parameter %q (it has: %s)", s, cx.symbol, name, strings.Join(cx.params, ", "))
		}
		return
	}
	if s == "$radius" || s == "$w" || s == "$h" {
		if !cx.adorn {
			c.err(path, "%s is a control's; only in adorn", s)
		}
		if t == tColor || t == tPaint {
			c.err(path, "%s is a number, not a color", s)
		}
		return
	}
	switch t {
	case tColor, tPaint:
		if strings.HasPrefix(s, "$") {
			name, alpha, hasAlpha := strings.Cut(s[1:], "@")
			if hasAlpha {
				if _, err := parseAlpha(alpha); err != nil {
					c.err(path, "%q: %v", s, err)
				}
			}
			if !c.colorName(name) {
				c.err(path, "%q: no such color; a palette token (%s, route.<id>, glow, accent…) or a name in colors (%s)",
					s, strings.Join(tokens, ", "), strings.Join(sortedKeys(c.p.colors), ", "))
			}
			return
		}
		if _, err := fixedColor(s); err != nil {
			c.err(path, "%v", err)
		}
	case tLength, tPos:
		if _, err := parsePos(s); err != nil {
			c.err(path, "%v", err)
		}
	case tNum, tAlpha, tRotate:
		c.err(path, "%q is not a number", s)
	case tBool:
		c.err(path, "%q is not true or false", s)
	}
}

func (c *checker) colorName(name string) bool {
	if slices.Contains(tokens, name) || slices.Contains(appTokens, name) || name == "glow" {
		return true
	}
	if id, ok := strings.CutPrefix(name, "route."); ok {
		return slices.Contains(Routes, id)
	}
	_, ok := c.p.colors[name]
	return ok
}

func (c *checker) obj(path string, o *Obj, t vtype, cx ctx) {
	switch k := varyingKind(o); k {
	case "theme":
		c.known(path, o, "light", "dark")
		for _, side := range []string{"light", "dark"} {
			if o.Has(side) {
				c.value(join(path, side), o.Get(side), t, cx)
			}
		}
	case "pick":
		c.known(path, o, "pick", "rand")
		list, ok := o.Get("pick").([]any)
		if !ok || len(list) == 0 {
			c.err(join(path, "pick"), "must be a list of values")
			return
		}
		if r := o.Get("rand"); r != nil {
			if _, ok := r.(bool); !ok {
				c.err(join(path, "rand"), "with pick, rand is true or false")
			}
		}
		for i, e := range list {
			c.value(idx(join(path, "pick"), i), e, t, cx)
		}
	case "rand":
		c.known(path, o, "rand")
		if t == tColor || t == tPaint {
			c.err(path, "rand gives a number, not a color; pick colors with {\"pick\": [...], \"rand\": true}")
			return
		}
		c.pair(join(path, "rand"), o.Get("rand"), tNum, cx)
	case "twinkle", "blink":
		c.known(path, o, k)
		if t != tAlpha && t != tColor {
			c.err(path, "%s can only be used for alpha and color alpha", k)
		}
		if cx.motion != "twinkle" && cx.motion != "symbol" {
			c.err(path, "%s can only be used in a twinkle layer (this one is %s)", k, cx.motion)
		}
		if t == tColor {
			return
		}
		c.pair(join(path, k), o.Get(k), tAlpha, cx)
	case "swing":
		c.known(path, o, "swing")
		if t != tRotate {
			c.err(path, "swing can only be used for rotate")
		}
		if cx.motion != "frames" && cx.motion != "symbol" {
			c.err(path, "swing can only be used in a frames layer (this one is %s)", cx.motion)
		}
		so, ok := o.Get("swing").(*Obj)
		if !ok {
			c.err(join(path, "swing"), "must be {\"deg\": 4, \"period\": 4.8, \"phase\": 0}")
			return
		}
		c.known(join(path, "swing"), so, "deg", "period", "phase")
		for _, f := range []string{"deg", "period"} {
			if !so.Has(f) {
				c.err(join(path, "swing."+f), "is required")
			} else {
				c.value(join(path, "swing."+f), so.Get(f), tNum, cx)
			}
		}
		if so.Has("phase") {
			c.value(join(path, "swing.phase"), so.Get("phase"), tNum, cx)
		}
	default:
		if t == tPaint && (o.Has("linear") || o.Has("radial")) {
			c.gradient(path, o, cx)
			return
		}
		if t == tStr {
			return
		}
		c.err(path, "an object is not a %s here", typeName(t))
	}
}

func (c *checker) gradient(path string, o *Obj, cx ctx) {
	c.known(path, o, "linear", "radial")
	kind := "linear"
	if o.Has("radial") {
		kind = "radial"
	}
	g, ok := o.Get(kind).(*Obj)
	gp := join(path, kind)
	if !ok {
		c.err(gp, "must be an object with stops")
		return
	}
	if kind == "linear" {
		c.known(gp, g, "angle", "stops")
		if g.Has("angle") {
			c.value(join(gp, "angle"), g.Get("angle"), tNum, cx)
		}
	} else {
		c.known(gp, g, "center", "r", "stops")
		if g.Has("center") {
			c.pair(join(gp, "center"), g.Get("center"), tNum, cx)
		}
		if g.Has("r") {
			c.value(join(gp, "r"), g.Get("r"), tNum, cx)
		}
	}
	stops, ok := g.Get("stops").([]any)
	if !ok || len(stops) < 2 {
		c.err(join(gp, "stops"), "must be 2 or more [color, at]")
		return
	}
	for i, s := range stops {
		sp := idx(join(gp, "stops"), i)
		pr, ok := s.([]any)
		if !ok || len(pr) != 2 {
			c.err(sp, "must be [color, at]")
			continue
		}
		c.value(sp+"[0]", pr[0], tColor, cx)
		if f, ok := pr[1].(float64); !ok || f < 0 || f > 1 {
			c.err(sp+"[1]", "must be 0 to 1")
		}
	}
}

// budget counts what a layer draws at the budgets' window, in each
// palette.
func (c *checker) budget(lpath, surface string, li int) {
	s := c.p.Surfaces[surface]
	if s == nil || li >= len(s.Layers) {
		return
	}
	l := s.Layers[li]
	worst, parts := 0, 0
	for _, pal := range []*Palette{c.p.Light, c.p.Dark} {
		if pal == nil {
			continue
		}
		env := &Env{Dark: pal.Dark, Platform: "desktop", Scale: 2}
		d := c.p.newDrawer(nil, ui.Rect{W: BudgetSize[0], H: BudgetSize[1]}, env)
		d.layer(l)
		worst, parts = max(worst, d.n), max(parts, d.particles)
	}
	switch l.Motion {
	case "static", "":
		if worst > maxStatic {
			c.err(lpath, "draws %d primitives at %gx%g; a static layer draws at most %d", worst, BudgetSize[0], BudgetSize[1], maxStatic)
		}
	case "twinkle":
		if worst > maxTwinkle {
			c.err(lpath, "draws %d primitives at %gx%g; a twinkle layer draws at most %d", worst, BudgetSize[0], BudgetSize[1], maxTwinkle)
		}
	case "frames":
		if worst > maxTwinkle {
			c.err(lpath, "draws %d primitives at %gx%g in each frame, besides particles; at most %d", worst, BudgetSize[0], BudgetSize[1], maxTwinkle)
		}
	}
	_ = parts
}
