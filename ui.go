package main

// The native interface: one window of MyGo's `ui`, drawn on the GPU. The
// view reads u.snap and u.tick on the main thread; the app pushes new ones
// with setSnapshot and setTick. Actions run on goroutines through u.do,
// which turns errors into toasts.
//
// Design: docs/product-ia.md (§4–5.1) and prototype/index.html (v8).

import (
	"embed"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/geo"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/provider"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/skinpack"
)

type UI struct {
	// quitOpen: the dialog saying what quitting will break is up.
	quitOpen bool
	// stateOpen: the light's popover, with every issue whole, is up;
	// stateHad, that the last frame had an issue or the update to list.
	stateOpen, stateHad bool
	// lockAsk is the route group whose exit lock, the first one, waits for
	// the dialog saying what it does; "" when none does.
	lockAsk string
	// panelCopied is when the panel last copied the terminal proxy command.
	panelCopied time.Time
	app         *App
	win         *mygo.Window
	// closes counts the windows ⌘W or Escape put away (hideWindow, closeWin), for the
	// tests, which have none.
	closes int
	snap   Snapshot
	tick   Tick
	// snapSeq counts the snapshots taken (setSnapshot), for what is
	// worked out from one to be kept until the next.
	snapSeq int
	// tickLast is the last tick setTick was given, and tickSame how many
	// in a row were the same; read and written on the monitor's goroutine.
	tickLast Tick
	tickSame int

	page string // home, activity, providers
	// drop is a backup dropped on the window, waiting for its password.
	drop dropState
	// link is a bowel:// link waiting to be confirmed (ui_link.go).
	link linkAsk
	// nearLink is a Bowel's code the camera opened Bowel with, waiting
	// to be confirmed (ui_link_nearby.go).
	nearLink nearbyLinkAsk
	toasts   []string
	// seeing is the list the frame being drawn adds to, drawn each window's
	// last one, and seen what the app was told of each (watch).
	seeing *viewing
	drawn  map[string]*viewing
	seen   map[string]viewing

	home   homeUI
	routes routesUI
	act    activityUI
	prov   providersUI
	setup  setupUI
	set    settingsUI
	clog   changelogUI
	panel  panelUI
	gw     gatewayUI
	near   nearbyUI
	phone  phoneUI // the window at a phone's width (ui_phone_shell.go)
}

func newUI(a *App) *UI { return &UI{app: a, page: "home", home: newHomeUI()} }

func (u *UI) setSnapshot(s Snapshot) {
	if u.win == nil {
		u.snap = s
		u.snapSeq++
		return
	}
	u.win.Update(func() { u.snap = s; u.snapSeq++; u.settingsRedraw() })
}

// tickIdle is how many ticks the same in a row leave the window as it is,
// on a phone: the 90 seconds of history are then all that tick, and
// another one draws nothing new.
const tickIdle = 90

func (u *UI) setTick(t Tick) {
	if u.win == nil {
		u.tick = t
		return
	}
	// On a phone, idle, the page is not drawn anew every second for
	// nothing (setTick runs on the monitor's one goroutine).
	if onAndroid {
		if reflect.DeepEqual(t, u.tickLast) {
			u.tickSame++
		} else {
			u.tickLast, u.tickSame = t, 0
		}
		if u.tickSame >= tickIdle {
			return
		}
	}
	u.win.Update(func() { u.tick = t; u.home.pushTick(t) })
}

// do runs an action off the main thread; a failure becomes a toast.
func (u *UI) do(fn func() error) {
	go func() {
		if err := fn(); err != nil {
			u.toast(err.Error())
		}
	}()
}

func (u *UI) toast(msg string) {
	if u.win == nil {
		return
	}
	u.win.Update(func() { u.toasts = append(u.toasts, msg) })
}

func (u *UI) pending(key string) bool {
	for _, p := range u.snap.Pending {
		if p == key {
			return true
		}
	}
	return false
}

// ---- Palette and type ----

// pal is the editorial palette: paper and ink (in the dark, a warm
// graphite, not a blue-black), one signal color, and the
// route colors, which appear only on the map and as small marks.
type pal struct {
	paper, paper2, card, sheet ui.Color
	ink, ink2, mute, faint     ui.Color
	hair, hair2, hover         ui.Color
	signal, good, warn         ui.Color
	route                      map[string]ui.Color
	// accent fills what is chosen and what to press, the theme color of
	// the settings; onAccent is text on it. accentLine is the accent where
	// it must read on paper, as a line or a word: ink when it is too pale.
	// accentOf is the setting they were made from.
	accent, onAccent, accentLine ui.Color
	accentOf                     string
	// dark is the dark palette's: the presets have a color for each.
	dark bool
	// The skin's (skins.go): font is the face of text, display of big
	// type; round scales corners, 0 square; glow, when not clear, haloes
	// big type and what is filled with the accent.
	font, display string
	round         float32
	glow          ui.Color
	// What a skin may also change, each as every skin had it when left
	// zero. pick is how what is chosen shows: "" filled or raised,
	// "bracket" a dashed box with corner brackets and no fill, "block"
	// filled, with the current exit's name on a block of the accent. tags
	// is how a small tag is drawn: "" tinted, "solid", "outline". caps sets
	// short Latin labels in capitals, and label is their face, "" for
	// font. marker is how the map marks an exit: "" a ring, "box" a
	// bracket box, "cross" a crosshair with a boxed name. console is a
	// terminal's manners: a square switch, the sidebar's icons in gray,
	// a primary button that can't be pressed as an outline, no halo
	// around what is filled, and a failure as a solid tag.
	pick, tags, marker string
	caps, console      bool
	label              string
	// pack is the skin's pack, which draws over the window, the map and
	// some controls (skin_pack.go); nil draws nothing.
	pack *skinpack.Pack
}

// lightPal and darkPal are the default skin's palettes, 纸墨's.
var lightPal, darkPal = func() (pal, pal) {
	k := skinByID("paper")
	return *k.light, *k.dark
}()

// themeAccent is the theme color the windows draw with: the settings'
// Accent, which each window's view sets (useAccent) before it draws.
var themeAccent = settings.Defaults.Accent

// useAccent makes a the theme color of what is drawn next; "" is the
// default's.
func useAccent(a string) {
	if a == "" {
		a = settings.Defaults.Accent
	}
	themeAccent = a
}

// windowPal is p for a window that fades when it loses the user's input,
// as AppKit fades an inactive window's selection: there the accent, what
// is chosen and what to press, goes a quiet gray with ink on it, and the
// accent's lines and selected text go muted. The menu bar's panel and the
// QR hint, never the active window, keep the accent.
func windowPal(c *ui.Context, p *pal) *pal {
	if c.WindowActive() {
		return p
	}
	q := *p
	q.accent, q.onAccent, q.accentLine = p.paper.Mix(p.ink, inactiveMix(p)), p.ink, p.mute
	return &q
}

// inactiveMix is how much ink the inactive gray takes over the paper: a
// touch more in the dark, where the same share reads fainter.
func inactiveMix(p *pal) float32 {
	if p.dark {
		return .2
	}
	return .14
}

// palette is the skin's palette (themeSkin) for the Mac's appearance.
func palette(c *ui.Context) *pal {
	p := skinByID(themeSkin).pal(c.Theme().Dark)
	if p.accentOf != themeAccent {
		p.setAccent(themeAccent)
	}
	return p
}

// accentPresets are the theme colors the settings offer as swatches, with
// their names; "ink" is none, the interface in black and white. hex is
// what the settings keep; light and dark are the colors drawn on each
// paper, "" for hex itself: a lime that glows on graphite is all but
// white on paper, and an indigo that reads on paper sinks into graphite.
var accentPresets = []struct{ hex, light, dark, zh, en string }{
	{"#DDFB4C", "#7A9E00", "", "青柠", "Lime"},
	{"#4B3BF5", "", "#7B6DFF", "靛蓝", "Indigo"},
	{"#FF6A3D", "#E8552A", "", "珊瑚", "Coral"},
	{"#14B8A6", "#0E9F8F", "", "青绿", "Teal"},
	{"#FF5FA2", "#E54888", "", "桃红", "Pink"},
	{"ink", "", "", "墨色", "Ink"},
}

// accentHex is the color theme color a draws as on the dark paper or the
// light: a preset's own for it, or a itself, as a color typed in is.
func accentHex(a string, dark bool) string {
	for _, pr := range accentPresets {
		if !strings.EqualFold(pr.hex, a) {
			continue
		}
		if dark && pr.dark != "" {
			return pr.dark
		}
		if !dark && pr.light != "" {
			return pr.light
		}
	}
	return a
}

// setAccent makes p's accent colors from a theme color (settings.Accent).
func (p *pal) setAccent(a string) {
	p.accentOf = a
	if a == "ink" || !settings.ValidAccent(a) {
		p.accent, p.onAccent, p.accentLine = p.ink, p.paper, p.ink
		return
	}
	p.accent = ui.Hex(accentHex(a, p.dark))
	p.onAccent = inkOn(p.accent, p.ink)
	p.accentLine = p.accent
	if contrast(p.accent, p.paper) < 2.2 {
		p.accentLine = p.ink
	}
}

// accentTheme puts p's accent in t: the fills of switches, selections and
// primary buttons, and the focus ring.
func accentTheme(t *ui.Theme, p *pal) {
	t.Accent, t.AccentText = p.accent, p.onAccent
	t.AccentHover, t.AccentPressed = p.accent.Mix(p.onAccent, .1), p.accent.Mix(p.onAccent, .2)
	// Not the toolkit's own fade: the panel, never active, keeps the
	// accent, and the windows fade theirs to a gray made for ink on it
	// (windowPal), where a pale accent's dark text would fade with it.
	t.InactiveAccent = p.accent
	t.Focus = p.accentLine.Alpha(.55)
	t.Selection = p.accentLine.Alpha(.25)
}

// inkOn is the text drawn on a fill of color fill, in a skin whose own
// text is ink. Pure black or white on a bright color reads as a sticker
// laid on it, and a color halfway between them takes neither well; so the
// text is the fill's own hue, darkened (or, on a dark fill, lightened)
// until it reads:
//
//   - dark or light: whichever of black and white reads better on it;
//   - dark, and the skin's ink is a colored dark that reads (riso's blue
//     ink): that ink, so a control does not hold two darks side by side;
//   - dark otherwise: the fill's hue at a little of its chroma, its
//     lightness lowered until it reads at 7:1, or at 85% of black's
//     contrast where black itself reads at less (never under 4.5:1);
//   - light: near white, with a trace of the fill's hue, or plain white
//     where that trace would take it under 4.5:1.
func inkOn(fill, ink ui.Color) ui.Color {
	black, white := contrast(ui.Hex("#000000"), fill), contrast(ui.Hex("#ffffff"), fill)
	_, fc, fh := oklchOf(fill)
	if white > black {
		// The trace of hue costs a little contrast: where that takes it
		// under 4.5:1, plain white.
		if t := ui.Oklch(.985, min(fc*.15, .025), fh).SRGB(); contrast(t, fill) >= 4.5 {
			return t
		}
		return ui.Hex("#ffffff")
	}
	if il, ic, _ := oklchOf(ink); il < .45 && ic >= .03 && contrast(ink, fill) >= 4.45 {
		return ink
	}
	want := min(7, max(4.5, black*.85))
	c := float32(min(fc*.45, .08))
	for l := float32(.40); l > .10; l -= .005 {
		if t := ui.Oklch(l, c, fh).SRGB(); contrast(t, fill) >= want {
			return t
		}
	}
	return ui.Oklch(.10, c, fh).SRGB()
}

// oklchOf is c in OKLCH: lightness 0 to 1, chroma and hue in degrees.
func oklchOf(c ui.Color) (l, ch, h float32) {
	lin := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= .04045 {
			return s / 12.92
		}
		return math.Pow((s+.055)/1.055, 2.4)
	}
	r, g, b := lin(c.R), lin(c.G), lin(c.B)
	lc := math.Cbrt(.4122214708*r + .5363325363*g + .0514459929*b)
	mc := math.Cbrt(.2119034982*r + .6806995451*g + .1073969566*b)
	sc := math.Cbrt(.0883024619*r + .2817188376*g + .6299787005*b)
	L := .2104542553*lc + .7936177850*mc - .0040720468*sc
	A := 1.9779984951*lc - 2.4285922050*mc + .4505937099*sc
	B := .0259040371*lc + .7827717662*mc - .8086757660*sc
	H := math.Mod(math.Atan2(B, A)*180/math.Pi+360, 360)
	return float32(L), float32(math.Hypot(A, B)), float32(H)
}

// toContrast is c at the opacity over bg that sets it want:1 apart from
// bg, or opaque where it is no farther even so: a texture as loud in
// every skin, though one skin's ink stands 12:1 from its paper and
// another's 18:1.
func toContrast(c, bg ui.Color, want float64) ui.Color {
	if contrast(c, bg) <= want {
		return c
	}
	lo, hi := float32(0), float32(1)
	for range 12 {
		mid := (lo + hi) / 2
		if contrast(c.Alpha(mid).Over(bg), bg) < want {
			lo = mid
		} else {
			hi = mid
		}
	}
	return c.Alpha(hi)
}

// contrast is WCAG's contrast ratio of two opaque colors, 1 to 21.
func contrast(a, b ui.Color) float64 {
	lum := func(c ui.Color) float64 {
		ch := func(v uint8) float64 {
			s := float64(v) / 255
			if s <= .04045 {
				return s / 12.92
			}
			return math.Pow((s+.055)/1.055, 2.4)
		}
		return .2126*ch(c.R) + .7152*ch(c.G) + .0722*ch(c.B)
	}
	l1, l2 := lum(a), lum(b)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + .05) / (l2 + .05)
}

func (p *pal) routeColor(id string) ui.Color {
	if id == routes.Reject {
		return p.signal
	}
	if col, ok := p.route[id]; ok {
		return col
	}
	if n, err := strconv.Atoi(strings.TrimPrefix(id, "g")); err == nil { // a group the user made
		return customRouteColors[(n-1)%len(customRouteColors)]
	}
	return p.mute
}

// customRouteColors mark the groups the user made, in turn.
var customRouteColors = []ui.Color{ui.Hex("#d9722b"), ui.Hex("#3f9d4e"), ui.Hex("#b0902a"), ui.Hex("#c44fc0"), ui.Hex("#4f7f9d"), ui.Hex("#a0694a")}

// sans is the face of all text, headlines included: Raise Sans, bundled on
// Windows and Linux (registerFonts), PingFang on a Mac, and the system's for
// what they lack or when it did not load.
const sans = "Raise Sans, PingFang SC, system-ui"

// motion is the one curve of the interface (the prototype's cubic-bezier(.32,.86,.22,1)).
var motion = ui.Animation{Duration: 520 * time.Millisecond, Ease: ui.CubicBezier(.32, .86, .22, 1)}

// ---- The window ----

func (u *UI) view(c *ui.Context) {
	defer u.watch("window")()
	useLook(u.shownSettings())
	p := tvLook(windowPal(c, palette(c))) // a TV's, read from afar (ui_tv_skins.go)
	applyTheme(c, p, true)
	// The caret in ink: the accent may be too pale for a line on paper.
	c.Root().CaretColor(p.ink)
	for _, m := range u.toasts {
		c.Toast(m)
	}
	u.toasts = nil
	u.setupTick()
	c.OnShortcut(ui.Cmd, ui.KeyW, u.hideWindow)
	c.OnShortcut(ui.Cmd, ui.KeyComma, u.openSettings)
	if !u.setup.on {
		c.OnShortcut(ui.Cmd, ui.Key1, func() { u.page = "home" })
		c.OnShortcut(ui.Cmd, ui.Key2, func() { u.page = "activity" })
		c.OnShortcut(ui.Cmd, ui.Key3, func() { u.page = "providers" })
		c.OnShortcut(ui.Cmd, ui.Key4, func() { u.openRoutes("", "") }) // where 路由组 was
		// ⌘V outside a text field, on another page, with a link or node list on
		// the clipboard: open Provider with it in the add bar. Provider's own
		// page handles ⌘V itself.
		if u.page != "providers" && !c.FocusTakesText() && c.Shortcut(ui.Cmd, ui.KeyV) {
			if s := strings.TrimSpace(c.ReadClipboard()); strings.Contains(s, "://") || strings.Contains(s, "proxies:") {
				u.page, u.prov.input, u.prov.focus = "providers", s, true
			}
		}
	}

	phone := onPhone(c)
	u.phone.shown = phone
	ui.Column(c).Fill().Background(p.paper).Children(func() {
		if !u.setup.on && phone {
			// A phone's width: one column, tabs at the bottom (ui_phone_shell.go).
			u.phoneView(c, p)
		} else if !u.setup.on && tvNative() {
			u.tvView(c, p) // a TV's own window, for a remote (ui_tv_shell.go)
		} else if !u.setup.on {
			// Android's or a TV's, 600 wide or more: the pages down the
			// left, on the navigation rail (ui_phone_rail.go), in place of
			// the title bar's tabs, light and settings button.
			rail := railShown(c)
			ui.Row(c.Key("main-row")).Grow(1).Children(func() {
				if rail {
					u.navRail(c, p)
				}
				u.mainPages(c, p, rail)
			})
		}
		// After the main column: leaving, it fades off what it covered.
		if u.setup.on {
			ui.Box(c.Key("setup")).Absolute().Fill().Background(p.paper).Transition(setupLeave).Children(func() { u.setupPage(c, p) })
		}
		// At a phone's width the shell lays it over its pages, clear of the
		// tabs (phoneView).
		if !phone || u.setup.on {
			skinDeco(c, p, "window")
		}
		u.quitDialog(c, p)
		u.lockDialog(c, p)
		u.dropDialog(c, p)
		u.linkDialog(c, p)
		u.nearbyLinkDialog(c, p)
		if tvNative() {
			u.tvNearbyAsk(c, p) // for a remote (ui_tv_nearby.go)
		} else {
			u.nearbyDialog(c, p)
		}
		if onAndroid || onTV {
			u.tvFrame(c, p) // a phone's dialog for a TV's links (ui_tv.go)
		}
	})
	// Escape with nothing left to step back from puts the window away, as
	// its × does. Declared after the pages, whose steps back come first,
	// and not in the first setup or in a text field, where it would lose
	// what was typed.
	if !u.setup.on && !c.FocusTakesText() {
		switch {
		case phone:
			// Android's back is Escape: a page pushed goes back first, then
			// another tab comes back to 代理. On 代理 itself it is not taken,
			// and the system puts the app in the background.
			if u.phoneTakesBack() {
				escAway(c, u.phoneEscape)
			}
		case tvNative():
			if u.tvTakesBack() { // on 主页 the system's: the app goes away
				escAway(c, u.tvBack)
			}
		case !onAndroid:
			// (Android's window, hidden, would come back empty.)
			escAway(c, u.hideWindow)
		case u.page != "home":
			// A tablet's back: a search cleared, then to 代理; there it is
			// the system's.
			escAway(c, func() {
				if u.page == "settings" && u.set.query != "" {
					u.set.query = ""
					return
				}
				u.page = "home"
			})
		}
	}
}

// mainPages is the window's column of pages, under the title bar or, with
// the navigation rail (rail), beside it.
func (u *UI) mainPages(c *ui.Context, p *pal, rail bool) {
	ui.Column(c.Key("main")).Grow(1).MinWidth(0).FillHeight().Children(func() {
		if !rail {
			u.titleBar(c, p)
		}
		// Pages switch at once: a tab is a place, not a story.
		ui.Box(c).Grow(1).Children(func() {
			ui.Column(c.Key(u.page)).Absolute().Fill().Children(func() {
				switch u.page {
				case "activity":
					u.activityPage(c, p)
				case "providers":
					u.providersPage(c, p)
				case "settings":
					// Only Android's, as wide as a tablet: there the
					// settings are a page of the window (openSettings).
					u.settingsPage(c, p)
				default:
					u.homePage(c, p)
				}
			})
		})
	})
}

// settingsPage is the settings as a page of the main window, on an
// Android tablet or a phone turned wide, where they have no window of
// their own: the settings window's sidebar of sections and its pane, as
// a list and its detail, which a wide screen has room for side by side.
func (u *UI) settingsPage(c *ui.Context, p *pal) {
	for _, m := range u.set.toasts {
		c.Toast(m)
	}
	u.set.toasts = nil
	sec := u.settingsSection()
	words := searchWords(u.set.query)
	title, scroll := sec.name(), sec.id
	if len(words) > 0 {
		title, scroll = i18n.T("搜索", "Search"), "search"
	}
	ui.Row(c.Key("settings-page")).Absolute().Fill().AlignItems(ui.Stretch).BorderWidth(1, 0, 0, 0).BorderColor(p.hair2).Children(func() {
		u.settingsSidebar(c, p)
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
			ui.Row(c).Height(56).Shrink(0).Padding(0, 26).Gap(12).AlignItems(ui.Center).Children(func() {
				disp(ui.Text(c, title), p).FontSize(textSection).FontWeight(700).TextColor(p.ink).Grow(1)
				if busy := u.pending("settings"); busy {
					shimmer(ui.Text(c, i18n.T("正在应用…", "Applying…")).FontSize(12).FontWeight(500).TextColor(p.mute), busy, p)
				}
			})
			ui.Scroll(c.Key("set:"+scroll)).Grow(1).Padding(0, 26, 24, 26).Children(func() {
				if len(words) > 0 {
					u.searchResults(c, p, words)
					return
				}
				optLit = u.set.lighting(sec.id)
				defer func() { optLit = nil }()
				ui.Column(c).Children(func() { sec.body(u, c, p, u.shownSettings()) })
			})
		})
	})
}

// hideWindow puts the main window away: bowel stays in the tray.
func (u *UI) hideWindow() {
	u.closes++
	if u.win != nil {
		u.win.Hide()
	}
}

// closeWin closes a settings or What's new window, if it is open.
func (u *UI) closeWin(w *atomic.Pointer[mygo.Window]) {
	u.closes++
	if win := w.Load(); win != nil {
		win.Close()
	}
}

// escAway declares Escape as a window's way out: away runs on a press,
// not on the repeats of one held down, which would carry a step back
// on through the window it was in.
func escAway(c *ui.Context, away func()) {
	c.OnWindowShortcut(0, ui.KeyEscape, func() {
		if !c.ShortcutRepeated() {
			away()
		}
	})
}

// pages are the window's tabs, named in each language.
var pages = []struct{ id, zh, en string }{
	{"home", "代理", "Proxy"},
	{"activity", "活动", "Activity"},
	{"providers", "提供商", "Provider"},
}

// titleBarHeight is how tall titleBar is; the pages have the rest of the window.
func titleBarHeight(c *ui.Context) float32 { return max(c.TitleBar().Height, 50) }

// titleBar: the window's controls, the tabs, what needs attention, and the
// state on the right. No line under it. Its 50 is what app.go's
// TrafficLightPosition gives, so the controls center with the tabs.
func (u *UI) titleBar(c *ui.Context, p *pal) {
	bar := c.TitleBar()
	ui.Row(c).Height(titleBarHeight(c)).Padding(0, bar.Right+16, 0, bar.Left+14).Gap(16).AlignItems(ui.Center).DragWindow().Children(func() {
		track := ui.Row(c).Gap(2).Padding(3).Radius(p.r(10)).Shrink(0)
		if !p.brackets() {
			track.Background(p.hair2)
		}
		track.Children(func() {
			adorn(c, p, "tab-track", p.r(10))
			for _, pg := range pages {
				id := pg.id
				on := u.page == id
				b := ui.ButtonBase(c.Key(id)).Padding(4, 16).Radius(p.r(7))
				if on && !p.brackets() {
					lit(b.Background(p.accent), p)
				}
				picked(b, p, on).OnClick(func() { u.page = id }).Children(func() {
					ui.Row(c).Gap(6).Children(func() {
						col := p.ink2
						switch {
						case on && p.brackets():
							col = p.ink
						case on:
							col = p.onAccent
						}
						p.word(c, i18n.T(pg.zh, pg.en)).FontSize(13).FontWeight(600).TextColor(col)
						if id == "providers" && u.providerWarn() {
							ui.Box(c).Size(5, 5).Radius(p.r(3)).Background(p.warn)
						}
					})
				})
			}
		})
		ui.Spacer(c)
		u.statePill(c, p)
		// An Android tablet's settings are a page (settingsPage): the
		// button shows it is the one open.
		set := ui.Box(c.Key("settings-on")).Radius(p.r(7)).Shrink(0)
		if u.page == "settings" {
			set.Background(p.hair2)
		}
		set.Children(func() { u.settingsButton(c, p) })
	})
}

// stateName is a state in the interface's language.
func stateName(s State) string {
	switch s {
	case StateOK:
		return i18n.T("正常", "OK")
	case StateDegraded:
		return i18n.T("部分可用", "Partly working")
	case StateError:
		return i18n.T("异常", "Error")
	}
	return i18n.T("未接管", "Off")
}

// stateWord is the light's word: for a partly working state, what is wrong
// (Issue.Short), since 部分可用 alone doesn't say.
func stateWord(s State, is *Issue) string {
	if s == StateDegraded && is != nil && is.Short != "" {
		return is.Short
	}
	return stateName(s)
}

func (u *UI) stateColor(p *pal) ui.Color {
	switch u.snap.State {
	case StateOK:
		return p.good
	case StateDegraded:
		return p.warn
	case StateError:
		return p.signal
	}
	return p.faint
}

// stateItem is one thing the light's popover lists: an issue the app
// judged, or the update. Each says what it is and has its own actions.
type stateItem struct {
	key   string
	level string // error, warn, info: its dot
	// short is what the pill says when the item heads the list.
	short  string
	text   string
	detail string
	issue  *Issue      // its actions are issueButtons'
	up     *updateLine // its actions are the update's
}

// stateItems are the issues, most important first, then the update.
func (u *UI) stateItems() []stateItem {
	var out []stateItem
	if u.snap.State != StateOff {
		for i, is := range append([]*Issue{u.snap.Issue}, u.snap.More...) {
			if is == nil {
				continue
			}
			lv := "warn"
			if is.Level == "error" {
				lv = "error"
			}
			out = append(out, stateItem{key: fmt.Sprint("issue-", i), level: lv, short: is.Text, text: is.Text, detail: is.Detail, issue: is})
		}
	}
	if l := u.updateLine(); l != nil {
		lv := "info"
		if l.dot == "signal" {
			lv = "error"
		}
		out = append(out, stateItem{key: "update", level: lv, short: l.short, text: l.text, detail: l.detail, up: l})
	}
	return out
}

// updating is the update running after its button was pressed: the pill
// shows its progress in place of anything else.
func (u *UI) updating() (*updateLine, bool) {
	up := u.snap.Update
	if up == nil || (up.Status != updateDownloading && up.Status != updateRestarting) {
		return nil, false
	}
	return u.updateLine(), true
}

// pillText is what the pill says while updating.
func pillProgress(up *UpdateView) string {
	switch {
	case up.Status == updateRestarting:
		return i18n.T("正在重启…", "Restarting…")
	case up.Percent >= 100:
		return i18n.T("正在安装…", "Installing…")
	}
	return fmt.Sprintf(i18n.T("正在更新 %d%%", "Updating %d%%"), up.Percent)
}

// statePill is the one light and its word, as the prototype's .state: the
// most important issue and how many more, the update, or the update's
// progress; with none of them, the state. Pressed, it lists every issue,
// each with its actions, or says how things stand.
func (u *UI) statePill(c *ui.Context, p *pal) {
	items := u.stateItems()
	// The last issue gone, the list that showed it goes too; a dialog
	// opened from it takes Escape and the window.
	if len(items) == 0 && u.stateHad || u.quitOpen || u.lockAsk != "" || u.drop.open || u.link.open {
		u.stateOpen = false
	}
	u.stateHad = len(items) > 0
	l, progress := u.updating()
	bg, dot, strong := p.hair2, u.stateColor(p), p.ink
	switch {
	case progress:
		bg, dot = p.accent.Alpha(.2), p.accent
	case len(items) > 0 && items[0].up != nil:
		bg, dot = p.accent.Alpha(.2), items[0].up.dotColor(p)
		if items[0].level == "error" {
			bg, strong = p.signal.Alpha(.14), p.signal
		}
	case u.snap.State == StateError:
		bg, strong = p.signal.Alpha(.14), p.signal
	case u.snap.State == StateDegraded:
		bg, strong = p.warn.Alpha(.16), p.warn
	}
	pill := ui.ButtonBase(c.Key("state")).Padding(4, 11).Radius(p.r(999)).Background(bg).Shrink(1).MinWidth(0).MaxWidth(460).Clip().
		Transition(ui.ElementTransition{Colors: true}).
		Tooltip(i18n.T("查看状态", "See how things stand")).OnClick(func() { u.stateOpen = !u.stateOpen })
	if pill.Hovered() || u.stateOpen {
		pill.Background(bg.Mix(p.hover, .5))
	}
	pill.Children(func() {
		adorn(c, p, "status-pill", 999)
		ui.Row(c).Gap(6).AlignItems(ui.Center).MinWidth(0).Children(func() {
			ui.Box(c).Size(7, 7).Radius(p.r(4)).Background(dot).Shrink(0).Transition(ui.ElementTransition{Colors: true})
			switch {
			case progress:
				shimmer(p.word(c, pillProgress(u.snap.Update)).FontSize(12).FontWeight(600).TextColor(p.ink).FontFeatures("tnum").NoWrap(), l != nil && l.busy, p)
			case len(items) > 0:
				top := items[0]
				p.word(c, top.short).FontSize(12).FontWeight(600).TextColor(p.ink).SingleLine().Shrink(1).MinWidth(0)
				if len(items) > 1 {
					ui.Text(c, fmt.Sprintf("+%d", len(items)-1)).FontSize(11).FontWeight(600).TextColor(p.mute).NoWrap().Shrink(0)
				}
				if a := top.firstAction(); a != "" {
					ui.Text(c, "·").FontSize(12).TextColor(p.mute).Shrink(0)
					ui.Text(c, a).FontSize(12).FontWeight(700).TextColor(strong).NoWrap().Shrink(0)
				}
			default:
				p.word(c, stateName(u.snap.State)).FontSize(12).FontWeight(600).TextColor(p.ink2).NoWrap()
			}
		})
		if progress && u.snap.Update.Percent > 0 {
			pct := float32(min(100, u.snap.Update.Percent))
			ui.Box(c.Key("state-bar")).Absolute().Left(0).Bottom(0).Height(2).WidthPercent(pct).Background(p.accent)
		}
	})
	ui.PopoverBase(c.Key("state-why"), pill, &u.stateOpen, func(panel ui.Element) {
		panel.AttachTo(pill, ui.AnchorBottomEnd, ui.AnchorTopEnd).Margin(6, 0, 0, 0)
		u.stateList(c, p, panel, items)
	})
}

// stateList fills the state's popover panel: the items, or the calm line.
// The title bar's pill opens it, and the navigation rail's light.
func (u *UI) stateList(c *ui.Context, p *pal, panel ui.Element, items []stateItem) {
	panel.Padding(5).Radius(p.r(12)).Background(p.sheet).Border(1, p.hair).Shadow(0, 16, 40, 0, ui.RGBA(0, 0, 0, .2)).
		Width(340)
	ui.Column(c).Children(func() {
		if len(items) == 0 {
			u.stateCalm(c, p)
			return
		}
		for i, it := range items {
			u.stateEntry(c, p, it, i > 0)
		}
	})
}

// firstAction is the label of the item's first action, which the pill
// names after the item.
func (it stateItem) firstAction() string {
	if it.issue != nil {
		return it.issue.Label
	}
	if it.up != nil && len(it.up.actions) > 0 {
		return it.up.actions[0].label
	}
	return ""
}

func (it stateItem) dotColor(p *pal) ui.Color {
	switch it.level {
	case "error":
		return p.signal
	case "info":
		return p.accent
	}
	return p.warn
}

// stateEntry is one item of the popover: its dot, what it is, more about
// it, and its actions.
func (u *UI) stateEntry(c *ui.Context, p *pal, it stateItem, rule bool) {
	ui.Column(c.Key(it.key)).Children(func() {
		if rule {
			ui.Box(c).Height(1).Background(p.hair2).Margin(0, 12)
		}
		ui.Row(c).Gap(11).Padding(11, 12, 12, 12).AlignItems(ui.Start).Children(func() {
			ui.Box(c).Size(8, 8).Radius(p.r(4)).Background(it.dotColor(p)).Margin(5, 0, 0, 0).Shrink(0)
			ui.Column(c).Gap(3).Grow(1).Basis(0).MinWidth(0).Children(func() {
				if it.up != nil {
					updateText(c, p, it.up, func(c *ui.Context) ui.Element {
						return ui.Text(c, it.text).FontSize(13).FontWeight(650).TextColor(p.ink)
					})
				} else {
					ui.Text(c, it.text).FontSize(13).FontWeight(650).LineHeight(1.35).TextColor(p.ink)
				}
				if it.detail != "" {
					ui.Text(c, it.detail).FontSize(12).LineHeight(1.5).TextColor(p.ink2)
				}
				ui.Row(c).Gap(14).AlignItems(ui.Center).Margin(6, 0, 0, 0).Children(func() {
					if it.issue != nil {
						u.issueButtons(c, p, it.issue)
						return
					}
					if it.up.percent >= 0 {
						updateBar(c, p, it.up.percent)
					}
					for _, a := range it.up.actions {
						ui.ButtonBase(c.Key(a.key)).Shrink(0).Padding(5, 6).Margin(-5, -6).OnClick(func() {
							u.stateOpen = false
							a.click()
						}).Children(func() {
							t := ui.Text(c, a.label).FontSize(12.5).FontWeight(600).Underline().TextColor(p.ink).NoWrap()
							if a.tip != "" {
								t.Tooltip(a.tip)
							}
						})
					}
				})
			})
		})
	})
}

// stateCalm is the popover with nothing to fix: how things stand.
func (u *UI) stateCalm(c *ui.Context, p *pal) {
	off := u.snap.State == StateOff
	ui.Row(c.Key("calm")).Gap(11).Padding(11, 12, 12, 12).AlignItems(ui.Start).Children(func() {
		col := p.good
		if off {
			col = p.faint
		}
		ui.Box(c).Size(8, 8).Radius(p.r(4)).Background(col).Margin(5, 0, 0, 0).Shrink(0)
		ui.Column(c).Gap(3).Grow(1).Basis(0).MinWidth(0).Children(func() {
			title, line := i18n.T("一切正常", "All good"), u.calmLine()
			if off {
				title, line = stateName(StateOff), i18n.T("所有应用直接上网。打开主区域的总开关开始接管。", "Every app goes online directly. Turn on the main switch to take over.")
			}
			ui.Text(c, title).FontSize(13).FontWeight(650).TextColor(p.ink)
			ui.Text(c, line).FontSize(12).LineHeight(1.5).FontFeatures("tnum").TextColor(p.ink2)
			ui.Row(c).Margin(6, 0, 0, 0).Children(func() {
				ui.ButtonBase(c.Key("state-log")).Shrink(0).Padding(5, 6).Margin(-5, -6).OnClick(func() {
					u.stateOpen = false
					u.page = "activity"
				}).Children(func() {
					ui.Text(c, i18n.T("查看日志", "View log")).FontSize(12.5).FontWeight(600).Underline().TextColor(p.ink).NoWrap()
				})
			})
		})
	})
}

// calmLine is how things stand when nothing is wrong: how many exits the
// route groups go out by, their average delay, and the connections open.
func (u *UI) calmLine() string {
	seen := map[string]bool{}
	sum, tested := 0, 0
	for _, r := range u.snap.Routes {
		if r.Direct || r.Node == "" || seen[r.Node] {
			continue
		}
		seen[r.Node] = true
		if n, ok := u.node(r.Node); ok {
			if n = n.On(r.ID); n.Tested && n.Delay > 0 {
				sum += n.Delay
				tested++
			}
		}
	}
	avg := "—"
	if tested > 0 {
		avg = fmt.Sprint(sum / tested)
	}
	return fmt.Sprintf(i18n.T("%d 个出口 · 平均 %s ms · %d 个连接", "%d exits · %s ms on average · %d connections"), len(seen), avg, u.tick.Active)
}

func (u *UI) providerWarn() bool {
	for _, pv := range u.snap.Providers {
		if pv.Warn != "" || pv.Error != "" {
			return true
		}
	}
	return false
}

// issueButtons are an issue's actions, in the popover the light opens.
func (u *UI) issueButtons(c *ui.Context, p *pal, is *Issue) {
	if is.Action != "" {
		busy := (is.Action == "retake" || is.Action == "tun-update" || is.Action == authorizeNet) && u.pending(is.Action) ||
			is.Action == "tun-service-update" && u.pending("tun-service")
		label := is.Label
		if busy && is.Action == "retake" {
			label = i18n.T("正在重新接管…", "Retaking…")
		} else if busy && is.Action == authorizeNet {
			label = i18n.T("正在授权…", "Authorizing…")
		} else if busy && u.snap.Settings.Tun && u.snap.Takeover.Tun.Detail != "" { // the missing rule, not a stale core
			label = i18n.T("正在授权…", "Authorizing…")
		} else if busy {
			label = i18n.T("正在更新…", "Updating…")
		}
		ui.ButtonBase(c).Shrink(0).Padding(5, 6).Margin(-5, -6).OnClick(func() { u.issueAction(is.Action) }).Children(func() {
			shimmer(ui.Text(c, label).FontSize(12.5).FontWeight(600).Underline().TextColor(p.ink).NoWrap(), busy, p)
		})
	}
	if id, ok := strings.CutPrefix(is.Action, "fix:"); ok {
		ui.ButtonBase(c.Key("all-auto")).Shrink(0).Padding(5, 6).Margin(-5, -6).OnClick(func() {
			u.undraftScope(id) // the range is set here, at once: not the draft's any more
			u.changePolicy(id, func(q *routes.Policy) {
				q.Mode, q.Regions = routes.ModeAuto, nil
				q.Providers, q.ExceptProviders = nil, false
				q.Nodes, q.ExceptNodes = nil, false
			})
		}).Children(func() {
			ui.Text(c, i18n.T("改用全部节点自动", "Use all nodes")).FontSize(12.5).FontWeight(600).Underline().TextColor(p.ink).NoWrap()
		})
	}
}

func (u *UI) issueAction(action string) {
	u.stateOpen = false
	switch action {
	case "retake":
		u.do(u.app.retake)
	case "tun-update":
		u.do(u.app.updateTun)
	case "tun-service-update":
		if u.app != nil {
			u.do(u.app.installTunService)
		}
	case "take-dns":
		u.do(u.app.takeDNSNow)
	case authorizeNet:
		u.do(u.app.authorizeNetsetup)
	case "activity":
		// An issue's details are in the core's log.
		u.act.showLogs()
		u.page = "activity"
	case "providers":
		u.page = "providers"
	default:
		if id, ok := strings.CutPrefix(action, "fix:"); ok {
			u.fixRoute(id)
		}
		u.openSite(action)
	}
}

// openSite opens the website a "site:<url>" action names, and says whether
// action was one. The URL came from a subscription, so it is checked again
// here, where it is handed to the system.
func (u *UI) openSite(action string) bool {
	s, ok := strings.CutPrefix(action, "site:")
	if !ok {
		return false
	}
	if s = provider.SiteURL(s); s != "" {
		u.do(func() error { return openURL(s) })
	}
	return true
}

// projectURL is bowel's repository: its source, issues and releases.
const projectURL = "https://github.com/21stware/bowel"

// docsURL is the user guide at bowel.dev: the Chinese one for either
// Chinese, the English one otherwise.
func docsURL() string {
	if strings.HasPrefix(i18n.Lang(), "zh") {
		return "https://bowel.dev/docs/"
	}
	return "https://bowel.dev/en/docs/"
}

// openWeb is openURL, which tests swap out so as not to open a browser.
var openWeb = openURL

// browse opens one of bowel's own websites in the default browser.
func (u *UI) browse(url string) { u.do(func() error { return openWeb(url) }) }

// fixRoute opens where a broken group's strategy can be changed: the
// group, on its strategy, in 代理's routes.
func (u *UI) fixRoute(id string) {
	u.openRoutes(id, "")
	u.home.dtab = ""
}

// ---- Shared parts ----

// kicker is the small spaced label above a section.
func kicker(c *ui.Context, p *pal, s string) ui.Element {
	return p.word(c, s).FontSize(textLabel).FontWeight(600).LetterSpacing(1.5).TextColor(p.mute)
}

// pageHead is the head of a list page (活动, 提供商): kicker, big count
// and a muted line beside it, with the page's own controls on the right.
// One function, so switching between the pages doesn't shift the head.
// morph animates the count as it changes; leave it off for counts that
// tick every second.
func pageHead(c *ui.Context, p *pal, kick, title, sub string, morph bool, right func()) {
	ui.Row(c).Gap(18).Padding(18, 26, 12, 26).AlignItems(ui.End).Children(func() {
		ui.Column(c).Gap(4).Grow(1).Children(func() {
			kicker(c, p, kick)
			ui.Row(c).Gap(12).AlignItems(ui.Baseline).Children(func() {
				t := disp(ui.Text(c, title), p).FontSize(34).FontWeight(700).LetterSpacing(-.6).TextColor(p.ink).NoWrap()
				if morph {
					t.ContentTransition(morphText)
				}
				ui.Text(c, sub).FontSize(13).FontWeight(500).FontFeatures("tnum").TextColor(p.mute).NoWrap()
			})
		})
		if right != nil {
			right()
		}
	})
}

// shimmer makes a text show that what it names is being applied: a band
// of ink passes over it, as the prototype's .shimmer.
func shimmer(e ui.Element, on bool, p *pal) ui.Element {
	if !on {
		return e
	}
	t := e.Loop("shimmer", 1100*time.Millisecond, ui.Linear)
	return e.TextColor(p.faint).MaskLinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
		{Color: ui.RGBA(0, 0, 0, .35), At: 0},
		{Color: ui.RGBA(0, 0, 0, .35), At: max(0, t-.25)},
		{Color: ui.RGBA(0, 0, 0, 1), At: t},
		{Color: ui.RGBA(0, 0, 0, .35), At: min(1, t+.25)},
		{Color: ui.RGBA(0, 0, 0, .35), At: 1},
	}}).TextColor(p.ink)
}

// pill is a dialog's or a card's own button, ctlM tall: the accent, or
// the hairline of every other button; with the skin's adornments.
func pill(c *ui.Context, p *pal, label string, primary bool) ui.Element {
	k := ctlPlain
	if primary {
		k = ctlPrimary
	}
	b := ui.ButtonBase(c).Label(label)
	col := ctlFrame(b, p, k, ctlM)
	if (p.caps || p.mono()) && latin(label) {
		// Capitals are wider, and so is a monospace: closer, the three
		// under the exit's name stay inside their cell.
		b.Padding(0, 10)
	}
	return b.Children(func() {
		adorn(c, p, "round-button", p.r(ctlR))
		if primary {
			adorn(c, p, "primary-button", p.r(ctlR))
		}
		ctlWord(c, p, label, col, 600)
	})
}

// btn is a small outlined button, ctlS tall (ui_controls.go).
func btn(c *ui.Context, p *pal, label string) ui.Element {
	if optTV { // a TV's settings (ui_tv_settings.go): large enough for a room
		b := ui.ButtonBase(c).Row().Height(48).Padding(0, 20).AlignItems(ui.Center).Radius(24).Border(1, p.hair).Label(label)
		tvFocusRoom(b, p)
		return b.Children(func() { p.word(c, label).FontSize(optTVScale.value).FontWeight(600).TextColor(p.ink).NoWrap() })
	}
	return button(c, p, label, ctlPlain, ctlS)
}

// chevron is the mark of something that opens: a small drawn V, pointing
// down while it is shut and up while it is open. Both are the one shape
// mirrored, so they are the same size in the same place; the font's two
// small triangles are not (the up one is drawn smaller).
func chevron(c *ui.Context, col ui.Color, up bool) ui.Element {
	return ui.Box(c).Size(chevronW, chevronH).Shrink(0).AccessHidden(true).Draw(func(pt *ui.Painter, r ui.Rect) {
		tip, ends := r.Y+r.H-chevronInset, r.Y+chevronInset
		if up {
			tip, ends = ends, tip
		}
		var path ui.Path
		path.MoveTo(r.X+chevronInset, ends).LineTo(r.X+r.W/2, tip).LineTo(r.X+r.W-chevronInset, ends).Cap(ui.RoundCap)
		pt.StrokePath(&path, 1.3, col)
	})
}

// The chevron's box, and how far its stroke stays inside it so that the
// round ends are not cut off.
const (
	chevronW     = 9
	chevronH     = 6
	chevronInset = 1
)

// btnChevron is btn with a chevron after its label: a button that opens
// (down) or closes (up) what is under it.
func btnChevron(c *ui.Context, p *pal, label string, up bool) ui.Element {
	return selectBtn(c, p, label, ctlS, up)
}

// iconBtn is a bare glyph button (‹, ×) with a 32pt target and a hover
// wash, so it is not just the few pixels of the glyph. Callers pull it
// into place with negative margins where the glyph has to line up.
func iconBtn(c *ui.Context, p *pal, glyph string, size float32, label string) ui.Element {
	b := ui.ButtonBase(c).Size(ctlM, ctlM).Shrink(0).Radius(p.r(ctlR + 1)).Justify(ui.Center).AlignItems(ui.Center).
		Label(label).Tooltip(label + " · Esc")
	col := p.mute
	if b.Pressed() {
		b.Background(p.hair)
		col = p.ink
	} else if b.Hovered() {
		b.Background(p.hair2)
		col = p.ink
	}
	return b.Children(func() { ui.Text(c, glyph).FontSize(size).TextColor(col) })
}

// swatch is a route's color mark.
func swatch(c *ui.Context, col ui.Color, size float32) ui.Element {
	return ui.Box(c).Size(size, size).Radius(2).Background(col)
}

// ---- Formatting ----

func fmtBytes(b int64) string {
	v := float64(b)
	units := []string{"B", "KB", "MB", "GB", "TB"}
	i := 0
	for v >= 1000 && i < len(units)-1 {
		v /= 1024
		i++
	}
	switch {
	case i == 0:
		return fmt.Sprintf("%d B", b)
	case v < 10:
		return fmt.Sprintf("%.2f %s", v, units[i])
	case v < 100:
		return fmt.Sprintf("%.1f %s", v, units[i])
	}
	return fmt.Sprintf("%.0f %s", v, units[i])
}

func fmtRate(b int64) string { return fmtBytes(b) + "/s" }

// splitRate is "1.31" and "MB/s", for a large number beside a small unit.
func splitRate(b int64) (string, string) {
	s := fmtBytes(b)
	v, unit, _ := strings.Cut(s, " ")
	return v, unit + "/s"
}

// toggle is a switch, 36×20 as the toolkit's; bigToggle is the one that
// takes over, beside the big word for the state, 44×26.
func toggle(c *ui.Context, p *pal, on *bool) ui.Element {
	if optTV { // a TV's settings: larger, and still ringed by the remote's focus
		return switchOf(c, p, on, 48, 28)
	}
	return switchOf(c, p, on, 36, 20)
}

func bigToggle(c *ui.Context, p *pal, on *bool) ui.Element { return switchOf(c, p, on, 44, 26) }

// switchOf is a switch w×h DIPs: a pill whose white knob slides to the
// end on a fill of the theme color, as the toolkit's; or, in a skin with
// a terminal's manners, a square box whose square knob takes the theme
// color when on. Off, the pill is the ink at 2:1 on the paper, in every
// skin: the toolkit's off is its hairline's color, which a pale skin draws
// so faint that the white knob all but vanishes into the paper.
func switchOf(c *ui.Context, p *pal, on *bool, w, h float32) ui.Element {
	var target float32
	if *on {
		target = 1
	}
	sw := ui.SwitchBase(c, on).Size(w, h)
	return switchFace(sw, p, sw.Animate("knob", target, 140*time.Millisecond), false)
}

// switchFace draws a switch on e, its knob at pos (0 off, 1 on): the look
// of switchOf, which the phone's switch rows share (phoneSwitchMark). A
// dim switch (one that cannot be changed) draws in the hairlines.
func switchFace(e ui.Element, p *pal, pos float32, dim bool) ui.Element {
	if p.console {
		e.BorderWidth(1).BorderColor(p.hair)
		if pos > .5 && !dim {
			e.BorderColor(p.accentLine)
		}
		on := p.accent
		if dim {
			on = p.hair
		}
		return e.Draw(func(pt *ui.Painter, r ui.Rect) {
			in := r.H / 5
			d := r.H - 2*in
			pt.Fill(ui.Rect{X: r.X + in + pos*(r.W-d-2*in), Y: r.Y + in, W: d, H: d}, p.mute.Mix(on, pos), 0)
		})
	}
	off, on := toContrast(p.ink, p.paper, 2).Over(p.paper), p.accent
	if dim {
		off, on = p.hair2, p.hair
	}
	e.Radius(9999).Background(off.Mix(on, pos))
	return e.Draw(func(pt *ui.Painter, r ui.Rect) {
		in := float32(2)
		d := r.H - 2*in
		knob := ui.Rect{X: r.X + in + pos*(r.W-r.H), Y: r.Y + in, W: d, H: d}
		pt.Shadow(knob, d/2, 0, 1, 3, 0, ui.RGBA(0, 0, 0, .25))
		pt.Fill(knob, ui.RGB(255, 255, 255), d/2)
	})
}

// failTag is a status word for a failure, 失败 or 超时, as a skin with a
// terminal's manners says it: on a solid block of the signal color. Where
// the theme color is a red too, the word alone in red reads as one more
// thing chosen. The other skins keep the word in the signal color.
func failTag(c *ui.Context, p *pal, text string, size float32) ui.Element {
	on := p.paper
	if w := ui.Hex("#ffffff"); contrast(w, p.signal) > contrast(on, p.signal) {
		on = w
	}
	e := ui.Row(c).Padding(1, 5).Shrink(0).Background(p.signal)
	e.Children(func() {
		p.word(c, text).FontSize(size).FontWeight(700).TextColor(on).NoWrap()
	})
	return e
}

// timedOut says whether a delay is one p says in a failTag: tested, and
// nothing came back.
func (p *pal) timedOut(ms int, tested bool) bool { return p.console && tested && ms <= 0 }

func fmtDelay(n NodeView) string { return fmtTest(n.Delay, n.Tested, n.Refused) }

func fmtSite(s SiteDelay) string { return fmtTest(s.Delay, s.Tested, s.Refused) }

func fmtMs(ms int, tested bool) string { return fmtTest(ms, tested, false) }

// fmtTest is a test's result in words: its delay, or how it failed.
func fmtTest(ms int, tested, refused bool) string {
	switch {
	case !tested:
		return "—"
	case ms <= 0:
		return failWord(refused)
	}
	return fmt.Sprintf("%d ms", ms)
}

// failWord is what a failed test is called: refused when the site answered
// and turned the node away, a timeout when nothing answered.
func failWord(refused bool) string {
	if refused {
		return i18n.T("被拒绝", "Refused")
	}
	return i18n.T("超时", "Timeout")
}

// delayColor is a node's delay: green up to 200 ms, yellow up to 500, red
// beyond that or when the test failed. Cross-border routes answer in the
// 100–250 ms range as a rule, so a lower green left nearly every working
// node looking like a problem; the CLI's table has always used these two
// numbers (internal/cli/render.go, delayCell).
func delayColor(p *pal, ms int, tested bool) ui.Color {
	switch {
	case !tested:
		return p.mute
	case ms <= 0:
		return p.signal
	case ms < 200:
		return p.good
	case ms < 500:
		return p.warn
	}
	return p.signal
}

// siteColor is delayColor for a whole request to a site, which takes
// longer than the small test URL.
func siteColor(p *pal, ms int, tested bool) ui.Color {
	switch {
	case !tested:
		return p.mute
	case ms <= 0:
		return p.signal
	case ms < 400:
		return p.good
	case ms < 900:
		return p.warn
	}
	return p.signal
}

// uiNow is the wall clock for the times the interface shows relative to
// now ("3 min ago", "expires today"); a cover render pins it (skin_cli.go).
var uiNow = time.Now

func ago(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	d := uiNow().Sub(t)
	switch {
	case d < time.Minute:
		return i18n.T("刚刚", "Just now")
	case d < time.Hour:
		return fmt.Sprintf(i18n.T("%d 分钟前", "%d min ago"), int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf(i18n.T("%d 小时前", "%d h ago"), int(d.Hours()))
	}
	return fmt.Sprintf(i18n.T("%d 天前", "%d d ago"), int(d.Hours()/24))
}

// ---- Lookups ----

func (u *UI) node(name string) (NodeView, bool) {
	for _, n := range u.snap.Nodes {
		if n.Name == name {
			return n, true
		}
	}
	return NodeView{}, false
}

func (u *UI) route(id string) RouteView {
	for _, r := range u.snap.Routes {
		if r.ID == id {
			return r
		}
	}
	return RouteView{}
}

func (u *UI) providerName(id string) string {
	for _, pv := range u.snap.Providers {
		if pv.ID == id {
			return pv.Name
		}
	}
	return ""
}

// trafficSeen says whether bowel has traffic to show: a connection now, a
// recent event, a connection the Log page still lists, or bytes in the
// history the graph draws. It does not ask whether bowel has taken over:
// an application pointed at the mixed port passes traffic either way.
func (u *UI) trafficSeen() bool {
	return u.tick.Active > 0 || len(u.tick.Events) > 0 || len(u.act.conns) > 0 || u.home.moved()
}

// active says whether a route carries traffic in the current mode.
func (u *UI) active(id string) bool {
	return u.snap.Takeover.On && u.inMode(id)
}

// inMode says whether the mode lets route id carry traffic, taken over or
// not: the lists dim only the groups the mode leaves out, so that they
// stay readable, and can be set up, before anything is taken over.
func (u *UI) inMode(id string) bool {
	switch u.snap.Mode {
	case "global":
		return id == "default"
	case "direct":
		return id == "direct"
	}
	return true
}

// nodeFlag is the flag emoji of where n is, "" while that is not known.
func nodeFlag(n NodeView) string {
	if n.Where.Place != nil {
		return n.Where.Place.Flag
	}
	return ""
}

// flagged lays out n's flag before its name, a round badge sized to the
// name's text (size) sitting on its baseline, as a small picture in a line
// of text does.
func flagged(c *ui.Context, p *pal, n NodeView, size float32, name func()) ui.Element {
	return ui.Row(c).Gap(round(size * .34)).AlignItems(ui.Baseline).Children(func() {
		flagBadge(c, p, nodeFlag(n), round(size*.8))
		name()
	})
}

// flagBadge is the round flag of a place (its flag emoji) d DIPs across,
// drawn from assets/flags, with a hairline so that white flags show on
// paper. No flag is a dashed ring: the place isn't known. A country with
// no picture shows its letters on a plain disc.
func flagBadge(c *ui.Context, p *pal, flag string, d float32) ui.Element {
	cc := countryCode(flag)
	pic := flagSVG(cc)
	return ui.Box(c).Size(d, d).Shrink(0).Draw(func(pt *ui.Painter, r ui.Rect) {
		rad := r.W / 2
		switch {
		case flag == "":
			var ring ui.Path
			ring.Circle(r.X+rad, r.Y+rad, rad-.5).Dash(0, 2, 2)
			pt.StrokePath(&ring, 1, p.faint)
			return
		case pic != nil:
			pt.Image(pic, r, ui.Contain)
		default:
			pt.Fill(r, p.hair2, rad)
			span := ui.Span{Text: cc, Size: d * .4, Weight: 700, Color: p.ink2}
			tw, th := pt.MeasureText(0, span)
			pt.RichText(r.X+(r.W-tw)/2, r.Y+(r.H-th)/2, 0, span)
		}
		pt.Stroke(r, p.ink.Alpha(.12), rad, .75)
	})
}

//go:embed assets/flags/*.svg
var flagFiles embed.FS

var flagSVGs sync.Map // country code → *ui.SVG, nil when there is none

// flagSVG is the round flag of country cc ("HK"), parsed once; nil when
// assets/flags has none.
func flagSVG(cc string) *ui.SVG {
	if v, ok := flagSVGs.Load(cc); ok {
		return v.(*ui.SVG)
	}
	var s *ui.SVG
	if b, err := flagFiles.ReadFile("assets/flags/" + strings.ToLower(cc) + ".svg"); err == nil {
		s, _ = ui.ParseSVG(b)
	}
	flagSVGs.Store(cc, s)
	return s
}

// countryCode is the letters of a flag emoji, "HK" of 🇭🇰.
func countryCode(flag string) string {
	var b []rune
	for _, r := range flag {
		if r >= 0x1F1E6 && r <= 0x1F1FF {
			b = append(b, 'A'+r-0x1F1E6)
		}
	}
	return string(b)
}

func round(v float32) float32 { return float32(math.Round(float64(v))) }

func placeName(n NodeView) string {
	if n.Where.Place != nil {
		return geo.Display(n.Where.Place.City)
	}
	if n.Where.Source == "locating" {
		return i18n.T("定位中", "Locating")
	}
	return i18n.T("位置未知", "Unknown location")
}

// exitNet is a measured exit's IP and the network it belongs to, e.g.
// "203.0.113.7 · AS13335 Cloudflare, Inc."; "" until there is an IP.
func exitNet(l Located) string {
	if l.IP == "" {
		return ""
	}
	s := l.IP
	if l.ASN != 0 {
		s += fmt.Sprintf(" · AS%d", l.ASN)
		if l.Org != "" {
			s += " " + l.Org
		}
	}
	return s
}

// locTag is the small label saying how a place is known.
func locTag(c *ui.Context, p *pal, src string) {
	text, col := i18n.T("未知", "Unknown"), p.warn
	switch src {
	case "probe":
		text, col = i18n.T("实测", "Measured"), p.good
	case "name":
		text, col = i18n.T("按名称", "By name"), p.mute
	case "locating":
		text, col = i18n.T("定位中", "Locating"), p.warn
	}
	tag(c, p, text, col)
}

// tag is a small label in col: tinted with it, or as the skin's tags
// are, a solid block of it or a hairline box.
func tag(c *ui.Context, p *pal, text string, col ui.Color) ui.Element {
	// A tag never breaks: squeezed, its letters would stack one a line.
	b := ui.Box(c).Padding(1, 6).Radius(p.r(4)).Shrink(0)
	fg := col
	switch p.tags {
	case "solid":
		b.Background(col)
		if fg = p.paper; contrast(p.ink, col) > contrast(fg, col) {
			fg = p.ink
		}
	case "outline":
		b.Border(1, col.Alpha(.6))
	default:
		b.Background(col.Alpha(.12))
	}
	b.Children(func() {
		p.word(c, text).FontSize(10.5).FontWeight(600).TextColor(fg).NoWrap()
	})
	return b
}

// cap is s as p's short labels say it: in capitals, where the skin sets
// them and every letter of s is Latin. 代理, ログ and 香港 03 have no
// capitals, and a label half in them reads worse than one left alone.
// It is for labels only: a name or a sentence is not passed through it.
func (p *pal) cap(s string) string {
	if !p.caps || !latin(s) {
		return s
	}
	return strings.ToUpper(s)
}

// latin says whether every letter of s is a Latin one.
func latin(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) && !unicode.Is(unicode.Latin, r) {
			return false
		}
	}
	return true
}

// word is s, a short label, as p draws its labels: in their face, and in
// capitals where the skin sets them. Capitals are how it is drawn, not
// what it is called: assistive technology gets it as written.
func (p *pal) word(c *ui.Context, s string) ui.Element {
	e := p.lab(ui.Text(c, p.cap(s)))
	if p.cap(s) != s {
		e.Label(s)
	}
	return e
}

// lab sets e, a short label, in p's label face, spaced a little where it
// is in capitals. Set a letter spacing of the label's own after it.
func (p *pal) lab(e ui.Element) ui.Element {
	if p.label != "" {
		e.Font(p.label)
	}
	if p.caps {
		e.LetterSpacing(.6)
	}
	return e
}

// labelFace is the face of p's short labels, for what is painted, not laid
// out.
func (p *pal) labelFace() string {
	if p.label != "" {
		return p.label
	}
	return p.font
}

// brackets says whether p marks what is chosen with a box of brackets,
// in place of a fill or a ring.
func (p *pal) brackets() bool { return p.pick == "bracket" }

var _ = math.Pi
