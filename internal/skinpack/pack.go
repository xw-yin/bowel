// Package skinpack reads skin packs, the declarative skins of
// docs/skin-format.md: a folder holding one skin.json and the images it
// names. It loads them (Load, LoadDir), checks them against the spec
// (Check), keeps the packs the app knows (Register, Get, All) and draws
// them on a ui.Painter (Draw, DrawLayer).
package skinpack

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Format is the version of the spec this engine draws; a pack of a higher
// one is refused.
const Format = 1

// EngineVersion changes whenever the same pack would draw differently:
// the engine's drawing, or the app around it in bowel skin render
// --surface app. With a pack's Digest it keys a cache of its previews.
const EngineVersion = 2

// Digest is the sha256 of the pack in dir, hex: of each file's path,
// relative and with '/', and contents, in path order. It changes whenever
// any of the pack's files do.
func Digest(dir string) (string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err == nil && !strings.HasPrefix(path.Base(filepath.ToSlash(rel)), ".") {
			files = append(files, filepath.ToSlash(rel))
		}
		return err
	})
	if err != nil {
		return "", err
	}
	slices.Sort(files)
	h := sha256.New()
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(f)))
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s\x00%d\x00", f, len(b))
		h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// The faces a look may name by preset. Jost and IBM Plex Mono are bundled
// with Bowel; the rest are the desktop's, each falling to a face that is
// there.
const (
	FaceSans    = "Raise Sans, PingFang SC, system-ui"
	FaceMono    = "SF Mono, Menlo, IBM Plex Mono, PingFang SC, monospace"
	FacePlex    = "IBM Plex Mono, Raise Sans, PingFang SC, monospace"
	FaceJost    = "Jost, Raise Sans, PingFang SC, system-ui"
	FaceSerif   = "Georgia, Songti SC, serif"
	FaceDIN     = "DIN Alternate, Raise Sans, PingFang SC"
	FaceFutura  = "Futura, Raise Sans, PingFang SC"
	FaceRounded = "Arial Rounded MT Bold, Raise Sans, PingFang SC"
	FaceDidot   = "Didot, Bodoni 72, Georgia, Songti SC, serif"
)

// Faces are the presets by name.
var Faces = map[string]string{
	"sans": FaceSans, "mono": FaceMono, "plex": FacePlex, "jost": FaceJost, "serif": FaceSerif,
	"din": FaceDIN, "futura": FaceFutura, "rounded": FaceRounded, "didot": FaceDidot,
}

// Face is the family list a look's face names: a preset's, or the list
// itself.
func Face(name string) string {
	if f, ok := Faces[name]; ok {
		return f
	}
	return name
}

// Pack is one skin pack, loaded.
type Pack struct {
	Format  int
	ID      string
	Version string
	MinApp  string
	Author  string
	License string
	Names   map[string]string
	Notes   map[string]string
	Tags    []string
	Accent  string
	// Twinkle is the ms per twinkle step (motion.twinkle).
	Twinkle int
	Look    Look
	// Light and Dark are the palettes; one is nil in a pack that keeps
	// the other.
	Light, Dark *Palette
	Symbols     map[string]*Symbol
	Surfaces    map[string]*Surface
	// Adorn is the items drawn on each target, and Room how far above
	// its control they may rise.
	Adorn map[string][]any
	Room  float32

	// Dir is the folder the pack came from, "" for a built-in one.
	Dir string
	// Builtin says it is embedded in the app.
	Builtin bool
	// Serial is different for each pack loaded, a key for what is drawn
	// from it.
	Serial uint64

	raw     *Obj
	data    []byte
	fsys    fs.FS
	folder  string // the folder's name, when known
	colors  map[string]any
	mu      sync.Mutex
	images  map[string]*ui.Bitmap
	slots   map[any]map[*Obj]int
	parsed  map[pathKey]*ui.Path
	curves  map[string][]pt2
	exprs   map[string]posExpr
	present map[string]bool // which top-level keys there are, for Check
}

// Look is what a skin changes in how the interface is drawn, the same in
// light and dark.
type Look struct {
	Font, Display, Label string
	Round                float32
	Caps                 bool
	Pick, Tags, Marker   string
	Console              bool
}

// Palette is a pack's light or dark palette.
type Palette struct {
	Dark                       bool
	Paper, Paper2, Card, Sheet style.Color
	Ink, Ink2, Mute, Faint     style.Color
	Hair, Hair2, Hover         style.Color
	Signal, Good, Warn         style.Color
	Route                      map[string]style.Color
	Glow                       style.Color
}

// Symbol is a reusable drawing.
type Symbol struct {
	Unit   float32
	Params *Obj
	Items  []any
	raw    *Obj
}

// Surface is what is drawn over a whole area.
type Surface struct {
	Layers  []*Layer
	MinSize [2]float32
}

// Layer is one layer of a surface.
type Layer struct {
	ID     string
	Motion string // static, twinkle or frames
	Scale  any
	When   any
	Items  []any
	FPS    float32 // a frames layer's, from its particles; 0 is 30
	raw    *Obj
}

var serials atomic.Uint64

// Routes are the routes a palette colors, in order.
var Routes = []string{"default", "ai", "media", "dev", "direct"}

// tokens are a palette's colors by name.
var tokens = []string{"paper", "paper2", "card", "sheet", "ink", "ink2", "mute", "faint",
	"hair", "hair2", "hover", "signal", "good", "warn"}

// appTokens are the colors the app adds to a palette from the accent the
// user picks.
var appTokens = []string{"accent", "onAccent", "accentLine"}

var idRe = regexp.MustCompile(`^[a-z0-9-]{2,32}$`)

// Name is the pack's name in lang, English when it has none there.
func (p *Pack) Name(lang string) string { return pick(p.Names, lang) }

// Note is the pack's note in lang.
func (p *Pack) Note(lang string) string { return pick(p.Notes, lang) }

func pick(m map[string]string, lang string) string {
	if s, ok := m[lang]; ok && s != "" {
		return s
	}
	if lang == "zh-Hant" {
		if s := m["zh"]; s != "" {
			return s
		}
	}
	return m["en"]
}

// Palette is the palette drawn for dark or not: the pack's own for it, or
// the one it keeps.
func (p *Pack) Palette(dark bool) *Palette {
	if p.Light == nil || dark && p.Dark != nil {
		return p.Dark
	}
	return p.Light
}

// Fixed is the appearance the pack keeps, "" when it has both.
func (p *Pack) Fixed() string {
	switch {
	case p.Light == nil:
		return "dark"
	case p.Dark == nil:
		return "light"
	}
	return ""
}

// Surface is the surface by name; "card" falls back to "window".
func (p *Pack) Surface(name string) *Surface {
	if s := p.Surfaces[name]; s != nil || name != "card" {
		return s
	}
	return p.Surfaces["window"]
}

// LoadDir loads the pack in dir.
func LoadDir(dir string) (*Pack, error) {
	p, err := load(os.DirFS(dir), filepath.Base(dir))
	if err != nil {
		return nil, err
	}
	p.Dir = dir
	return p, nil
}

// Load loads the pack at the root of fsys.
func Load(fsys fs.FS) (*Pack, error) { return load(fsys, "") }

func load(fsys fs.FS, folder string) (*Pack, error) {
	data, err := fs.ReadFile(fsys, "skin.json")
	if err != nil {
		return nil, err
	}
	v, err := decode(data)
	if err != nil {
		return nil, fmt.Errorf("skin.json: %v", err)
	}
	o, ok := v.(*Obj)
	if !ok {
		return nil, errors.New("skin.json: not an object")
	}
	p := &Pack{raw: o, data: data, fsys: fsys, folder: folder, Serial: serials.Add(1)}
	if err := p.parse(); err != nil {
		return nil, err
	}
	return p, nil
}

// parse fills p's fields from its JSON. It fails only on what leaves
// nothing to draw; Check reports the rest.
func (p *Pack) parse() error {
	o := p.raw
	f, _ := o.Get("format").(float64)
	p.Format = int(f)
	if p.Format > Format {
		return fmt.Errorf("format: %d is newer than this app draws (%d)", p.Format, Format)
	}
	p.ID, _ = o.Get("id").(string)
	if !idRe.MatchString(p.ID) {
		return fmt.Errorf("id: %q is not 2-32 of a-z, 0-9 and -", p.ID)
	}
	p.Version, _ = o.Get("version").(string)
	p.MinApp, _ = o.Get("minApp").(string)
	p.Author, _ = o.Get("author").(string)
	p.License, _ = o.Get("license").(string)
	p.Names = strMap(o.Get("names"))
	p.Notes = strMap(o.Get("notes"))
	if a, ok := o.Get("tags").([]any); ok {
		for _, t := range a {
			if s, ok := t.(string); ok {
				p.Tags = append(p.Tags, s)
			}
		}
	}
	p.Accent, _ = o.Get("accent").(string)
	p.Twinkle = 900
	if m, ok := o.Get("motion").(*Obj); ok {
		if t, ok := m.Get("twinkle").(float64); ok && t > 0 {
			p.Twinkle = int(t)
		}
	}
	p.Look = Look{Font: "sans", Round: 1}
	if l, ok := o.Get("look").(*Obj); ok {
		str := func(k string, dst *string) {
			if s, ok := l.Get(k).(string); ok {
				*dst = s
			}
		}
		str("font", &p.Look.Font)
		p.Look.Display = p.Look.Font
		str("display", &p.Look.Display)
		str("label", &p.Look.Label)
		str("pick", &p.Look.Pick)
		str("tags", &p.Look.Tags)
		str("marker", &p.Look.Marker)
		if r, ok := l.Get("round").(float64); ok {
			p.Look.Round = float32(r)
		}
		p.Look.Caps, _ = l.Get("caps").(bool)
		p.Look.Console, _ = l.Get("console").(bool)
	}
	p.colors = map[string]any{}
	if c, ok := o.Get("colors").(*Obj); ok {
		for _, k := range c.Keys {
			p.colors[k] = c.M[k]
		}
	}
	for _, dark := range []bool{false, true} {
		key := map[bool]string{false: "light", true: "dark"}[dark]
		po, ok := o.Get(key).(*Obj)
		if !ok {
			continue
		}
		pal := &Palette{Dark: dark, Route: map[string]style.Color{}}
		for _, t := range tokens {
			c, _ := fixedColor(po.Get(t))
			*pal.field(t) = c
		}
		if r, ok := po.Get("route").(*Obj); ok {
			for _, id := range Routes {
				pal.Route[id], _ = fixedColor(r.Get(id))
			}
		}
		pal.Glow, _ = fixedColor(po.Get("glow"))
		if dark {
			p.Dark = pal
		} else {
			p.Light = pal
		}
	}
	if p.Light == nil && p.Dark == nil {
		return errors.New("light, dark: the pack has no palette")
	}
	p.Symbols = map[string]*Symbol{}
	if s, ok := o.Get("symbols").(*Obj); ok {
		for _, name := range s.Keys {
			so, _ := s.M[name].(*Obj)
			sym := &Symbol{Unit: 1, raw: so}
			if so != nil {
				if u, ok := so.Get("unit").(float64); ok && u > 0 {
					sym.Unit = float32(u)
				}
				sym.Params, _ = so.Get("params").(*Obj)
				sym.Items, _ = so.Get("items").([]any)
			}
			p.Symbols[name] = sym
		}
	}
	p.Surfaces = map[string]*Surface{}
	if s, ok := o.Get("surfaces").(*Obj); ok {
		for _, name := range s.Keys {
			so, _ := s.M[name].(*Obj)
			sf := &Surface{}
			if ms, ok := so.Get("minSize").([]any); ok && len(ms) == 2 {
				w, _ := ms[0].(float64)
				h, _ := ms[1].(float64)
				sf.MinSize = [2]float32{float32(w), float32(h)}
			}
			ls, _ := so.Get("layers").([]any)
			for _, lv := range ls {
				lo, _ := lv.(*Obj)
				l := &Layer{raw: lo, Motion: "static"}
				if lo != nil {
					l.ID, _ = lo.Get("id").(string)
					if m, ok := lo.Get("motion").(string); ok {
						l.Motion = m
					}
					l.Scale = lo.Get("scale")
					l.When = lo.Get("when")
					l.Items, _ = lo.Get("items").([]any)
					l.FPS = framesFPS(l.Items)
				}
				sf.Layers = append(sf.Layers, l)
			}
			p.Surfaces[name] = sf
		}
	}
	p.Adorn = map[string][]any{}
	p.Room = 8
	if a, ok := o.Get("adorn").(*Obj); ok {
		for _, k := range a.Keys {
			if k == "room" {
				if r, ok := a.M[k].(float64); ok {
					p.Room = float32(r)
				}
				continue
			}
			p.Adorn[k], _ = a.M[k].([]any)
		}
	}
	return nil
}

// framesFPS is the fps a frames layer asks for: its particles' highest.
func framesFPS(items []any) float32 {
	fps := float32(0)
	for _, it := range items {
		o, _ := it.(*Obj)
		if o == nil {
			continue
		}
		if f, ok := o.Get("fps").(float64); ok && o.Get("kind") == "particles" {
			fps = max(fps, float32(f))
		}
		if sub, ok := o.Get("items").([]any); ok {
			fps = max(fps, framesFPS(sub))
		}
	}
	return fps
}

func (pal *Palette) field(t string) *style.Color {
	switch t {
	case "paper":
		return &pal.Paper
	case "paper2":
		return &pal.Paper2
	case "card":
		return &pal.Card
	case "sheet":
		return &pal.Sheet
	case "ink":
		return &pal.Ink
	case "ink2":
		return &pal.Ink2
	case "mute":
		return &pal.Mute
	case "faint":
		return &pal.Faint
	case "hair":
		return &pal.Hair
	case "hair2":
		return &pal.Hair2
	case "hover":
		return &pal.Hover
	case "signal":
		return &pal.Signal
	case "good":
		return &pal.Good
	case "warn":
		return &pal.Warn
	}
	return nil
}

// Token is the palette's color by name ("ink", "route.media", "glow").
func (pal *Palette) Token(name string) (style.Color, bool) {
	if id, ok := strings.CutPrefix(name, "route."); ok {
		c, ok := pal.Route[id]
		return c, ok
	}
	if name == "glow" {
		return pal.Glow, true
	}
	if f := pal.field(name); f != nil {
		return *f, true
	}
	return style.Color{}, false
}

func strMap(v any) map[string]string {
	m := map[string]string{}
	if o, ok := v.(*Obj); ok {
		for _, k := range o.Keys {
			if s, ok := o.M[k].(string); ok {
				m[k] = s
			}
		}
	}
	return m
}

// fixedColor parses "#rrggbb", "#rrggbbaa" and either with "@alpha".
func fixedColor(v any) (style.Color, error) {
	s, ok := v.(string)
	if !ok {
		if v == nil {
			return style.Color{}, errors.New("no color")
		}
		return style.Color{}, fmt.Errorf("%v is not a color", v)
	}
	hex, alpha, hasAlpha := strings.Cut(s, "@")
	if !strings.HasPrefix(hex, "#") || (len(hex) != 7 && len(hex) != 9) {
		return style.Color{}, fmt.Errorf("%q is not #rrggbb or #rrggbbaa", s)
	}
	for _, r := range hex[1:] {
		if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return style.Color{}, fmt.Errorf("%q is not #rrggbb or #rrggbbaa", s)
		}
	}
	c := style.Hex(hex)
	if hasAlpha {
		a, err := parseAlpha(alpha)
		if err != nil {
			return style.Color{}, fmt.Errorf("%q: %v", s, err)
		}
		c = c.Alpha(a)
	}
	return c, nil
}

func parseAlpha(s string) (float32, error) {
	a, err := strconv.ParseFloat(s, 32)
	if err != nil || a < 0 || a > 1 {
		return 0, fmt.Errorf("alpha %q is not a number from 0 to 1", s)
	}
	return float32(a), nil
}

// readFile reads a file of the pack by its path in skin.json.
func (p *Pack) readFile(name string) ([]byte, error) {
	clean := path.Clean(name)
	if path.IsAbs(clean) || strings.HasPrefix(clean, "../") || clean == ".." {
		return nil, fmt.Errorf("%q is outside the pack", name)
	}
	return fs.ReadFile(p.fsys, clean)
}
