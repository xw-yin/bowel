package main

// Skins: the interface's looks as a whole. A skin is a pack
// (docs/skin-format.md, internal/skinpack): data, not code. It has a
// palette for the light Mac and one for the dark, or one only, which it
// keeps whatever the Mac is set to; its faces, for text and for the big
// type; how round its corners are; a glow for the big type and what is
// pressed; and what it draws over the window, the map and some controls,
// under nothing that takes input (skin_pack.go). What the interface does
// stays the same in every skin: only how it is drawn changes. The theme
// color stays the user's, but picking a skin picks its own with it
// (skinPick).

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/skinpack"
)

type skin struct {
	id   string
	pack *skinpack.Pack
	// light and dark are its palettes; one nil, it keeps the other.
	light, dark *pal
	// accent is the theme color picking it sets.
	accent string
}

func (k *skin) name() string { return k.pack.Name(i18n.Lang()) }
func (k *skin) note() string { return k.pack.Note(i18n.Lang()) }

// pal is its palette for a Mac in the dark or not.
func (k *skin) pal(dark bool) *pal {
	if k.light == nil || dark && k.dark != nil {
		return k.dark
	}
	return k.light
}

// fixed is the appearance it keeps, "" when it follows the setting.
func (k *skin) fixed() string {
	switch {
	case k.light == nil:
		return "dark"
	case k.dark == nil:
		return "light"
	}
	return ""
}

// The skins' faces (skinpack.Faces). Jost and IBM Plex Mono are bundled
// (registerFonts); the rest are the desktop's, each falling to a face that
// is there. A desktop without the Mac's monospace faces gets the bundled
// one, not whichever its system calls monospace.
const (
	faceMono    = skinpack.FaceMono
	facePlex    = skinpack.FacePlex
	faceJost    = skinpack.FaceJost
	faceSerif   = skinpack.FaceSerif
	faceDIN     = skinpack.FaceDIN
	faceFutura  = skinpack.FaceFutura
	faceRounded = skinpack.FaceRounded
	faceDidot   = skinpack.FaceDidot
)

// skinByID is the skin of pack id, the default one when there is none.
func skinByID(id string) *skin {
	if k := skinsMade.get(id); k != nil {
		return k
	}
	if k := skinsMade.get(builtinSkins[0]); k != nil {
		return k
	}
	panic("no skins")
}

// themeSkin is the skin the windows draw with, which each window's view
// sets (useLook) before it draws, as themeAccent.
var themeSkin = settings.Defaults.Skin

// themeStill is the setting that holds skins' motion still
// (settings.SkinStill), which useLook sets with the skin.
var themeStill bool

// useLook makes s's skin and theme color what is drawn next.
func useLook(s settings.Settings) {
	useAccent(s.Accent)
	themeSkin, themeStill = s.Skin, s.SkinStill
}

// skinMoves says whether what moves in a skin may move: not when the user
// asked skins to hold still, nor for a desktop that asks for less motion.
func skinMoves(pt *ui.Painter) bool {
	return !themeStill && !pt.Preferences().ReduceMotion
}

// appearanceOf is the appearance the Mac draws the windows' frames in: the
// setting's, or the one the skin keeps.
func appearanceOf(s settings.Settings) string {
	if f := skinByID(s.Skin).fixed(); f != "" {
		return f
	}
	return s.Appearance
}

// skinPick sets skin id and its theme color.
func skinPick(s *settings.Settings, id string) {
	s.Skin, s.Accent = id, skinByID(id).accent
}

// r is a corner radius in p's skin: square, as drawn, or rounder.
func (p *pal) r(v float32) float32 { return v * p.round }

// baseRadius is the toolkit's own radius for controls.
var baseRadius = ui.LightTheme().Radius

const largeTextScale = 1.25

// ui.ShapeText measures outside the window, without the theme's TextScale.
func (p *pal) measureSize(size float32) float32 {
	if p.largeText {
		return size * largeTextScale
	}
	return size
}

// applyTheme makes the skin's palettes (themeSkin), with the theme color,
// the toolkit's themes for the window, light and dark, which follows the
// system's appearance between them: their colors, their corners and their face.
func applyTheme(large bool) {
	k := skinByID(themeSkin)
	light, dark := k.pal(false), k.pal(true)
	for _, p := range []*pal{light, dark} {
		if p.accentOf != themeAccent {
			p.setAccent(themeAccent)
		}
	}
	ui.Current().SetThemes(themeOf(light, large), themeOf(dark, large))
}

// themeOf is the toolkit's theme in p's colors.
func themeOf(p *pal, large bool) *ui.Theme {
	t := ui.LightTheme()
	if p.dark {
		t = ui.DarkTheme()
	}
	t.Dark = p.dark
	t.Background, t.Text, t.TextMuted, t.Border = p.paper, p.ink, p.mute, p.hair
	t.Surface, t.SurfaceHover = p.card, p.paper2
	accentTheme(t, p)
	t.Inverse, t.InverseText = p.ink, p.paper
	if remoteUI() {
		t.Spatial = remoteLook(p)
	}
	t.Radius = baseRadius * p.round
	t.Font = p.font
	if large {
		t.TextScale = largeTextScale
	}
	return t
}

// disp is big type in p's skin: its display face, and its glow.
func disp(e ui.Element, p *pal) ui.Element {
	if p.display != "" && p.display != p.font {
		e.Style(style.Font(p.display))
	}
	if p.glow.A > 0 {
		e.Style(ui.TextShadow(0, 0, 12, p.glow))
	}
	return e
}

// dispIn is disp for big type in col, which may be dimmed: only type in
// ink, or another color that stands out on the paper, glows.
func dispIn(e ui.Element, p *pal, col style.Color) ui.Element {
	if p.glow.A > 0 && col != p.ink && contrast(col, p.paper) < 4.5 {
		q := *p
		q.glow = style.Color{}
		return disp(e, &q)
	}
	return disp(e, p)
}

// face is a to measure text by (ui.ShapeText), in p's face: the toolkit
// measures in its own, knowing nothing of the window's theme.
func (p *pal) face(a style.Attr) style.Attr {
	if p.font == "" {
		return a
	}
	return style.Of(a, style.Font(p.font))
}

// mono says whether p sets its text in a monospace face, which is wider
// than the faces the layout was drawn for: what holds a fixed width asks.
func (p *pal) mono() bool { return p.font == faceMono || p.font == facePlex }

// lit is what is filled with the accent, glowing in a skin that glows,
// unless it has a terminal's manners: there only the big type glows.
func lit(e ui.Element, p *pal) ui.Element {
	if p.glow.A > 0 && !p.console {
		e.Style(style.Shadow(style.BoxShadow{Blur: 14, Color: p.accent.Alpha(.5)}))
	}
	return e
}

// hash is the packs' hash (skinpack.Hash): a cheap, fixed scatter, the
// same specks in every frame.
func hash(i int) float32 { return skinpack.Hash(i) }

// cornerBrackets draws an L in each corner of r, its arms arm long and w
// thick, inside r.
func cornerBrackets(pt *ui.Painter, r ui.Rect, arm, w float32, col style.Color) {
	for _, x := range []float32{r.X, r.X + r.W - arm} {
		pt.Fill(ui.Rect{X: x, Y: r.Y, W: arm, H: w}, col, 0)
		pt.Fill(ui.Rect{X: x, Y: r.Y + r.H - w, W: arm, H: w}, col, 0)
	}
	for _, y := range []float32{r.Y, r.Y + r.H - arm} {
		pt.Fill(ui.Rect{X: r.X, Y: y, W: w, H: arm}, col, 0)
		pt.Fill(ui.Rect{X: r.X + r.W - w, Y: y, W: w, H: arm}, col, 0)
	}
}

// bracketBox is the box a camera puts round what it found: a dashed line
// round r with a solid bracket in each corner, and with ticks a short
// mark out of the middle of each side.
func bracketBox(pt *ui.Painter, r ui.Rect, col style.Color, ticks bool) {
	var box ui.Path
	box.MoveTo(r.X+.5, r.Y+.5).LineTo(r.X+r.W-.5, r.Y+.5).LineTo(r.X+r.W-.5, r.Y+r.H-.5).LineTo(r.X+.5, r.Y+r.H-.5).Close().Dash(0, 3, 3)
	pt.StrokePath(&box, 1, col.Alpha(.55))
	cornerBrackets(pt, r, min(8, min(r.W, r.H)/3), 2, col)
	if !ticks {
		return
	}
	const tick = 5
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	pt.Fill(ui.Rect{X: cx - 1, Y: r.Y - tick, W: 2, H: tick}, col, 0)
	pt.Fill(ui.Rect{X: cx - 1, Y: r.Y + r.H, W: 2, H: tick}, col, 0)
	pt.Fill(ui.Rect{X: r.X - tick, Y: cy - 1, W: tick, H: 2}, col, 0)
	pt.Fill(ui.Rect{X: r.X + r.W, Y: cy - 1, W: tick, H: 2}, col, 0)
}

// picked marks e as the one chosen in a skin that says so with brackets,
// while on, a value or a binding; the fill or the ring the other skins
// give it is the caller's to leave out. It takes e's Draw.
func picked[V bool | func() bool](e ui.Element, p *pal, on V) ui.Element {
	if !p.brackets() {
		return e
	}
	get := boolOf(on)
	e.Draw(func(pt *ui.Painter, r ui.Rect) {
		if ui.Untrack(get) {
			if p.draws("picked") {
				drawFace(pt, r, p, "picked", true, "")
				return
			}
			bracketBox(pt, r, p.accentLine, false)
		}
	})
	if _, follows := any(on).(func() bool); follows {
		repaintOn(e, get)
	}
	return e
}
