package main

// The window at a phone's width (onPhone): one column, the four places in
// a bar of tabs along the bottom, as the prototype's mobile-v2 has them
// (代理 / 活动 / 提供商 / 设置), pages deeper than a tab pushed over the
// whole screen from the right, and menus as sheets from the bottom. The
// desktop's title bar, its three columns and its separate settings window
// are not drawn here; every place they lead to has its way in below.
//
// The shared parts, for the pages the other files draw (see the notes of
// the parallel phone work):
//
//	phonePage(pattern, build)   a full-screen page, registered in an init
//	u.phonePush(path)           shows it, over the tabs, from the right
//	u.phoneBack()               back a page, as Android's back does
//	phoneSettingsTab            the 设置 tab's body, set by its file
//	phoneSheet / phonePick      a sheet from the bottom; a list of choices in one
//	phoneRow / phoneSec         a 52-DIP row, pressed darker; a section's title
//	phoneTitle                  a tab page's big title
//
// The settings' file (ui_phone_settings.go) has the controls these use.

import (
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/skinpack"
)

// phoneTap is the least height of what a finger presses.
const phoneTap = 44

// phoneRowH is a list row's least height, as the prototype's .row.
const phoneRowH = 52

// phoneX is the phone's left and right inset.
const phoneX = space4

// phoneUI is the phone shell's state.
type phoneUI struct {
	// router holds the pages pushed over the tabs; "/" is the tabs.
	router *ui.Router
	// heroPick: the sheet choosing the group whose exit the home shows.
	heroPick *ui.Signal[bool]
	// addRule: the sheet asking which group a rule from the home goes to
	// (phoneAddRuleSheet).
	addRule *ui.Signal[bool]
	// nodePickOpen / nodePickGroup: the quick node picker sheet opened from
	// a group's row in 路由组 (phoneRouteNodeSheet).
	nodePickOpen  *ui.Signal[bool]
	nodePickGroup *ui.Signal[string]
	// tabBefore is the group's tab 加规则 turned to 分组规则, given back as
	// the cell folds or another opens (phoneGiveTabBack); tabTaken says
	// one is held. Read in handlers only.
	tabBefore string
	tabTaken  bool
	// groupDirect: the group open in 路由组 came from 换节点 on the
	// controls, not from the list, so back goes to the controls. Read in
	// handlers only.
	groupDirect *ui.Signal[bool]
	// row is the row of 谁在用 or 刚刚 open in its place, its details
	// under it ("app:<name>", "ev:<when>"), "" for none.
	row *ui.Signal[string]
	// dragging: a finger is pulling the open cell's handle down.
	dragging *ui.Signal[bool]
	// pageAt is the tab a page was pushed from: a page that changes the tab
	// (a link to 活动) takes the pushed pages away, to show it.
	pageAt string
	// splashDone: the opening (ui_phone_splash.go) is over.
	splashDone *ui.Signal[bool]
}

func newPhoneUI() phoneUI {
	return phoneUI{
		// No Transition: pages slide as the system's own do, which mygo's
		// Router picks by platform: Android's activity transition and
		// predictive back, iOS's navigation push.
		router:        ui.NewRouter("/"),
		heroPick:      ui.NewSignal(false),
		addRule:       ui.NewSignal(false),
		nodePickOpen:  ui.NewSignal(false),
		nodePickGroup: ui.NewSignal(""),
		row:           ui.NewSignal(""),
		dragging:      ui.NewSignal(false),
		splashDone:    ui.NewSignal(false),
		groupDirect:   ui.NewSignal(false),
	}
}

// phonePage, phoneDef and phonePages are in ui_phone.go: inits call it.

// phoneSettingsTab makes the 设置 tab, set by the settings' file in an
// init; nil, the tab holds the desktop's settings window as it is.
var phoneSettingsTab func(u *UI, p *pal)

func (u *UI) phoneRouter() *ui.Router { return u.phone.router }

// phonePush shows the page at path over the tabs.
func (u *UI) phonePush(path string) {
	if u.phoneGroupInPlace(path) { // from 路由组 open: in place
		return
	}
	u.phone.pageAt = u.page.Peek()
	u.phone.router.Push(path)
}

// phoneBack goes back a page, if one is pushed.
func (u *UI) phoneBack() {
	if r := u.phone.router; ui.Untrack(r.CanGoBack) {
		r.Back()
	}
}

// phoneEscape is Android's back (Escape) with nothing over the page to
// close: back a page, else to the first tab.
func (u *UI) phoneEscape() {
	if ui.Untrack(u.phone.router.CanGoBack) {
		u.phoneBack()
		return
	}
	if u.page.Peek() == "home" && u.home.x.Peek() != "" {
		// What is under way in the cell first, as the desktop's Escape:
		// a service's page in a group's rules; then the cell folds.
		h := &u.home
		if h.x.Peek() == "routes" && h.dtab.Peek() == "rules" && u.routes.svc.Peek() != "" {
			u.popService()
			return
		}
		// A group shown from the list goes back to the list first.
		if h.x.Peek() == "routes" && u.home.sub.Peek() != "" && !u.phone.groupDirect.Peek() {
			u.phoneSetGroup("")
			return
		}
		u.phoneFold()
		return
	}
	u.page.Set("home")
}

// phoneTakesBack reports whether back has something to do in the app: a
// page to go back from, a cell to fold, or a tab other than 主控. Read in
// a binding, it follows them.
func (u *UI) phoneTakesBack() bool {
	return u.phone.router.CanGoBack() || u.page.Get() != "home" || u.home.x.Get() != "" || u.phone.nodePickOpen.Get()
}

// phoneTabDef is a tab: the page of u.page it shows, its name and its icon.
type phoneTabDef struct {
	id, zh, en string
	icon       *ui.SVG
}

// phoneTabs are the tabs, by the pages of u.page.
var phoneTabs = []phoneTabDef{
	{"home", "主控", "Control", tabRoute},
	{"activity", "活动", "Activity", tabActivity},
	{"providers", "提供商", "Provider", tabLayers},
	{"settings", "设置", "Settings", gear},
}

// The tabs' icons, in the line of the settings' (icon, as their sidebar
// draws them): 主控 a route between two places, 活动 traffic both ways, 提供商 the
// stack of servers its subscriptions are, 设置 the gear of the title bar;
// 路由组, on a tablet's rail, one way that splits in two.
var (
	tabSplit    = icon(`<path d="M16 3h5v5"/><path d="M8 3H3v5"/><path d="M12 22v-8.3a4 4 0 0 0-1.17-2.87L3 3"/><path d="M15 9l6-6"/>`)
	tabRoute    = icon(`<circle cx="6" cy="19" r="2.5"/><circle cx="18" cy="5" r="2.5"/><path d="M8.5 19H16a3.5 3.5 0 0 0 0-7H8a3.5 3.5 0 0 1 0-7h7.5"/>`)
	tabActivity = icon(`<path d="M7 20V4"/><path d="M3 8l4-4 4 4"/><path d="M17 4v16"/><path d="M13 16l4 4 4-4"/>`)
	tabLayers   = icon(`<rect x="3" y="4" width="18" height="7" rx="2"/><rect x="3" y="13" width="18" height="7" rx="2"/><path d="M7 7.5h.01M7 16.5h.01"/>`)
)

// phoneView is the window at a phone's width: the tabs, and the pages
// pushed over them.
func (u *UI) phoneView(p *pal) {
	c := ui.Current()
	r := u.phone.router
	// Keep background delay tests scoped to the visible phone tab or pushed
	// page so hidden keep-alive tabs do not keep nodes tested in the background.
	phoneViewPage := func() string {
		path := r.Path()
		switch {
		case path == "/":
			return u.phoneTab()
		case strings.HasPrefix(path, "/providers"):
			return "providers"
		default:
			return "home"
		}
	}
	u.setViewPage(c, ui.Untrack(phoneViewPage))
	ui.Watch(phoneViewPage, func(pg, _ string) { u.setViewPage(c, pg) })
	// A tab changed under a pushed page (a link to 活动): the pages go, to
	// show it.
	ui.Watch(u.page.Get, func(pg, _ string) {
		if pg != u.phone.pageAt {
			for ui.Untrack(r.CanGoBack) {
				r.Back()
			}
		}
	})
	ui.Column().Key("phone").Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Background(p.paper)).Children(func() {
		r.View(func(rt *ui.Route) {
			if rt.Match("/") {
				rt.Title("Bowel")
				u.phoneTabsPage(p)
				return
			}
			for _, d := range phonePages {
				if rt.Match(d.pattern) {
					u.phoneSubPage(p, rt, d.build)
					return
				}
			}
			// A path no page has: nothing to show, so back.
			path := rt.Path()
			c.Post(func() {
				if ui.Untrack(r.Path) == path {
					r.Back()
				}
			})
		}).Style(style.Grow(1), style.Basis(0), style.MinHeight(0))
		// The skin's texture over the pages, but not over the tabs: what
		// it sets along the bottom (the snow, the presents) would hide
		// their names.
		ui.Box().Key("phone-deco").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(func() float32 {
			if r.Path() == "/" && phoneTabBarShown() {
				return phoneTabBarH
			}
			return 0
		})).IgnoreInput(true).AccessHidden(true).Children(func() { skinDeco(p, "window") })
	})
	u.phoneRouteNodeSheet(p)
	u.phoneSplash(p)
}

// phoneShown reports whether rt is the page shown, not one going away;
// read in a binding, it follows the router.
func (u *UI) phoneShown(rt *ui.Route) bool { return rt.Path() == u.phone.router.Path() }

// phoneTab is the tab shown: u.page, 主控 for a page without a tab.
func (u *UI) phoneTab() string {
	if pg := u.page.Get(); phoneTabKnown(pg) {
		return pg
	}
	return "home"
}

// phoneTabsPage is "/": the tab chosen, and the bar of tabs.
func (u *UI) phoneTabsPage(p *pal) {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.paper)).Children(func() {
		// A tab is a place, not a story: they switch at once. Keep visited
		// phone tabs alive lazily (matching desktop mainPages) so switching
		// between tabs does not destroy and rebuild the whole page tree.
		ui.Box().Style(style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
			tab := func(pg string, body func()) {
				seen := ui.NewSignal(ui.Untrack(func() bool { return u.phoneTab() == pg }))
				ui.Watch(func() bool { return u.phoneTab() == pg }, func(on, _ bool) {
					if on && !seen.Peek() {
						seen.Set(true)
					}
				})
				ui.Show(seen.Get, func() {
					ui.Column().Key("tab-"+pg).
						Hidden(func() bool { return u.phoneTab() != pg }).
						Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Padding(func() style.Edges { return style.Edges{Bottom: decoFoot(p)} })).
						Children(body)
				})
			}
			tab("home", func() { u.homePhone(p) })
			tab("activity", func() { u.activityPage(p) })
			tab("providers", func() { u.providersPage(p) })
			tab("settings", func() {
				if phoneSettingsTab != nil {
					phoneSettingsTab(u, p)
				} else {
					u.settingsView()
				}
			})
		})
		ui.Show(phoneTabBarShown, func() { u.phoneTabBar(p) })
	})
}

func phoneTabKnown(id string) bool {
	for _, t := range phoneTabs {
		if t.id == id {
			return true
		}
	}
	return false
}

// phoneTabBar is the bar of tabs, as the prototype's .tabs: down to the
// screen's edge, under the system's bar, which the window's root keeps
// the content above.
func (u *UI) phoneTabBar(p *pal) {
	safe := ui.Current().SafeArea()
	// Material 3's navigation bar: 80 tall over the system's bar, each
	// tab an indicator 64×32 with the icon in its middle, 12 from the top,
	// and the label 4 under it.
	bar := ui.Row().Key("tabbar").Style(style.Width(style.Fill), style.NoShrink(true), style.Background(p.card), style.BorderColor(p.hair2), style.BorderWidth(1, 0, 0, 0),
		style.Dynamic(func() style.Attr {
			bottom := safe.Get().Bottom
			return style.Of(style.Height(phoneTabBarH+bottom), style.Padding(0, 8, bottom, 8), style.Margin(0, 0, -bottom, 0))
		})).Role(ui.RoleTabList)
	bar.Children(func() {
		for _, t := range phoneTabs { // the tabs are fixed
			id := t.id
			on := func() bool { return u.phoneTab() == id }
			label := i18n.T(t.zh, t.en)
			b := ui.ButtonBase().Key("tab:"+id).Style(style.Direction(style.Vertical), style.Grow(1), style.Basis(0), style.Height(style.Fill), style.Align(style.Center), style.Padding(12, 0, 0, 0), style.Gap(4)).
				Role(ui.RoleTab).Label(label).Checked(on)
			b.OnClick(func() {
				switch {
				case u.page.Peek() != id:
					u.page.Set(id)
				case id == "home" && u.home.x.Peek() != "":
					u.phoneFold() // the tab shown, pressed again: back to its top
				}
			})
			u.phoneTabFace(p, b, id, t.icon, label, on)
		}
	})
}

// phoneTabFace is a tab's face in b, its button: Material 3's indicator,
// 64×32 with the icon in its middle, growing out from its middle when the
// tab is chosen (on), and the label under it. The bar's and the rail's
// (ui_phone_rail.go) are this one.
func (u *UI) phoneTabFace(p *pal, b ui.Element, id string, icon *ui.SVG, label string, on func() bool) {
	num := func(v bool) float32 {
		if v {
			return 1
		}
		return 0
	}
	// The tab chosen: its indicator grows out from its middle; the one
	// left fades where it is, and is gone once it has, to grow from
	// nothing the next time. Its ink turns as it does.
	fade := ui.AnimateTo(func() float32 { return num(on()) }, phoneTabFade)
	iw := ui.NewAnimated(64*num(ui.Untrack(on)), phoneTabGrow)
	ui.Watch(on, func(v, _ bool) {
		if v {
			iw.Set(64)
		}
	})
	ui.Watch(func() bool { return fade.Get() == 0 }, func(gone, _ bool) {
		if gone && !ui.Untrack(on) {
			iw.Jump(0)
		}
	})
	lit := ui.AnimateTo(func() float32 { return num(on()) }, phoneTabInk)
	down := ui.NewSignal(false)
	b.OnPress(down.Set)
	press := ui.AnimateTo(func() float32 { return num(down.Get()) }, phoneTabPress)
	ind := phoneTabIndicator(p)
	col := func() style.Color { return p.ink2.Mix(p.ink, lit.Get()) }
	b.Children(func() {
		ui.Box().Key("ind").Style(style.Width(64), style.Height(32), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			// Its fade is in its color: a layer of its own would be put
			// over the icon on the phone's GPU.
			ui.Box().Key("pill").Style(style.Position(style.Absolute), style.Top(0), style.Height(32), style.Radius(radiusPill),
				style.Left(func() float32 { return (64 - iw.Get()) / 2 }), style.Width(iw.Get),
				style.Background(func() style.Color {
					if remoteUI() && b.Focused() {
						return style.Transparent // the focus's plate stands for it
					}
					return ind.Alpha(fade.Get())
				})).
				IgnoreInput(true).AccessHidden(true)
			// The state layer under the finger.
			ui.Box().Key("press").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Radius(radiusPill),
				style.Background(func() style.Color { return p.ink.Alpha(.08 * press.Get()) })).IgnoreInput(true).AccessHidden(true)
			// Placed as the pill is, so that it is drawn over it: what is
			// placed draws over what flows.
			ui.Box().Key("glyph").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).IgnoreInput(true).Children(func() {
				ui.Icon(icon).Style(style.Width(22), style.Height(22), style.TextColor(col))
			})
			if id == "providers" {
				ui.Show(u.providerWarn, func() {
					ui.Box().Style(style.Position(style.Absolute), style.Top(5), style.Right(18), style.Radius(p.r(radiusTag)), style.Background(p.warn), style.Width(7), style.Height(7))
				})
			}
		})
		p.word(label).Style(style.FontSize(phoneTextLabel), style.LineHeight(16.0/12), style.FontWeight(500), style.TextColor(col), style.NoWrap(true),
			style.When(on, style.FontWeight(600)))
	})
}

// phoneTabIndicator is the chosen tab's indicator, as Material's
// secondaryContainer: the bar's own color drawn toward the skin's accent,
// far enough to stand out from it, not so far as to glare.
func phoneTabIndicator(p *pal) style.Color {
	k := float32(.24)
	if p.dark {
		k = .30
	}
	// A deep accent in the dark, or a pale one in the light, hardly shows
	// on the bar: the pill is then drawn on toward the ink until it stands
	// as clear of the bar as Material's secondary container does of its
	// surface.
	c := p.card.Mix(p.accent, k)
	for i := 0; i < 12 && contrast(c, p.card) < 1.45; i++ {
		c = c.Mix(p.ink, .06)
	}
	// And never so near the ink that the icon on it stops reading.
	for i := 0; i < 12 && contrast(p.ink, c) < 4.5 && contrast(c, p.card) > 1.45; i++ {
		c = c.Mix(p.card, .08)
	}
	return c
}

// How the tab bar moves: the indicator grows out from its middle in 200
// ms, Material's emphasized decelerate; the one left fades in 120; the ink
// turns in 200; a press shows in 90.
var (
	phoneTabGrow  = ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.CubicBezier(.05, .7, .1, 1)}
	phoneTabFade  = ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut, NonMotion: true}
	phoneTabInk   = ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut, NonMotion: true}
	phoneTabPress = ui.Animation{Duration: 90 * time.Millisecond, Ease: ui.EaseOut, NonMotion: true}
)

// phoneTabBarH is how tall the bar of tabs stands over the system's bar:
// Material's 80, and its top rule.
const phoneTabBarH = 80 + 1

// phoneTabBarShown says whether the bar of tabs is drawn: not while the
// keyboard is up, which covers it. Read in a binding, it follows it.
func phoneTabBarShown() bool {
	return ui.Current().SafeArea().Get().Bottom <= 120
}

// decoFoot is how tall p's texture stands along the window's bottom at
// its width, so that a page can end above it: the snow and presents of a
// Christmas skin; nothing in a skin whose texture is a wash. Read in a
// binding, it follows the width.
func decoFoot(p *pal) float32 {
	if !packFoot(p) {
		return 0
	}
	w := ui.Current().Size().Get().Width
	return 46*min(1, w/1000) + 6
}

// railFoot is decoFoot for the pages of the window with the navigation
// rail. Beside the rail the window is wide enough for the presents and the
// holly to be at full size, and a page's last line ends in a link at the
// right, over them.
func railFoot(p *pal) float32 {
	f := decoFoot(p)
	if f > 0 && !railUnderNow() {
		f += 10
	}
	return f
}

// packFoot reports whether p's pack lays something along the window's
// bottom edge (a snowbank's ridge), which a page ends above.
func packFoot(p *pal) bool {
	if p.pack == nil || tvPlain() {
		return false
	}
	sf := p.pack.Surface("window")
	if sf == nil {
		return false
	}
	for _, l := range sf.Layers {
		for _, it := range l.Items {
			if o, ok := it.(*skinpack.Obj); ok && o.Get("edge") == "bottom" {
				return true
			}
		}
	}
	return false
}

// phoneSubPage is a page pushed over the tabs: a bar with the way back
// and the page's title, over its body.
func (u *UI) phoneSubPage(p *pal, rt *ui.Route, build func(u *UI, p *pal, r *ui.Route)) {
	r := u.phone.router
	// The title the page last had while it showed: one going away keeps
	// its own as the next one's comes.
	var last string
	title := func() string {
		if u.phoneShown(rt) {
			last = r.Title()
		}
		return last
	}
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.paper)).Children(func() {
		// The body first, which names the page (r.Title), under the bar.
		ui.Column().Key("subbody").Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Margin(phoneSubHeadH, 0, 0, 0), style.Overflow(style.Clip),
			style.Padding(func() style.Edges { return style.Edges{Bottom: decoFoot(p)} })).Children(func() { build(u, p, rt) })
		// No bar of its own: the page's big title, with the way back just
		// before it, the chevron on the title's middle. It stays: every
		// page scrolls its own body under it, and back is always at hand.
		ui.Row().Key("subbar").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Height(phoneSubHeadH), style.Background(p.paper), style.Padding(space1, phoneX, 0, 4), style.Gap(2), style.Align(style.Center)).Children(func() {
			ui.ButtonBase().Key("back").Style(style.Width(phoneTap), style.Height(phoneTap), style.NoShrink(true), style.Radius(p.r(radiusPill)), style.Align(style.Center), style.Justify(style.Center),
				style.Pressed(style.Background(p.hair2))).
				Label(i18n.T("返回", "Back")).OnClick(u.phoneBack).
				Children(func() { phoneChevron(p.ink, true) })
			disp(p.wordOf(title), p).Style(style.FontSize(phoneTextTitle), style.FontWeight(600), style.LineHeight(leadTight), style.TextColor(p.ink), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Role(ui.RoleHeading)
		})
	})
}

// phoneSubHeadH is a pushed page's head: its title, back before it.
const phoneSubHeadH = 60

// phoneChevron is a chevron pointing back (left) or on (right).
func phoneChevron(col style.Color, back bool) ui.Element {
	return ui.Box().Style(style.Width(20), style.Height(20), style.NoShrink(true)).AccessHidden(true).Draw(func(pt *ui.Painter, r ui.Rect) {
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		d := float32(5)
		pts := [][2]float32{{cx - d/2 - 1, cy - d - 1}, {cx + d/2, cy}, {cx - d/2 - 1, cy + d + 1}}
		if back {
			pts = [][2]float32{{cx + d/2 + 1, cy - d - 1}, {cx - d/2, cy}, {cx + d/2 + 1, cy + d + 1}}
		}
		pt.StrokePolyline(pts, 2, col)
	})
}

// phoneTitle is a tab page's big title, as the prototype's .ptitle.
func phoneTitle(p *pal, s string) ui.Element {
	return disp(ui.Text(s), p).Style(style.FontSize(phoneTextPage), style.FontWeight(600), style.LineHeight(leadTight), style.TextColor(p.ink), style.Padding(space3, phoneX, space2, phoneX)).Role(ui.RoleHeading)
}

// phoneTitleEdge is the line between a tab page's title and its list once
// the list has left its top: the row cut at the list's edge is under an
// edge then, not half a row under the title's words. It lies in the last
// of the title's own room below its words and takes none of the list's:
// a row at the list's end is where it was.
func phoneTitleEdge(p *pal, st *ui.ScrollState) ui.Element {
	return ui.Box().Style(style.Height(1), style.Margin(-1, 0, 0, 0), style.NoShrink(true), style.Background(func() style.Color {
		if st.Y() > 0 {
			return p.hair2
		}
		return style.Transparent
	}))
}

// phoneSec is a section's title in a list, as the prototype's .sec.
func phoneSec(p *pal, s string) ui.Element {
	return p.word(s).Style(style.FontSize(phoneTextMeta), style.FontWeight(500), style.TextColor(p.mute), style.Padding(20, phoneX, 4, phoneX))
}

// phoneRow is a row of a list: at least 52 high, 16 in at the sides,
// darker while pressed. Its content and its click are the caller's.
func phoneRow(p *pal) ui.Element {
	return ui.ButtonBase().Style(style.Direction(style.Horizontal), style.MinHeight(phoneRowH), style.Padding(space2, phoneX), style.Gap(space3), style.Align(style.Center),
		style.Pressed(style.Background(p.hair2)))
}

// phoneRule is the line between two rows, in from the left as the rows' text.
func phoneRule(p *pal) {
	ui.Box().Style(style.Height(1), style.NoShrink(true), style.Margin(0, 0, 0, phoneX), style.Background(p.hair2))
}

// phoneSheet is a sheet up from the bottom while open: dragged down, a tap
// outside it and back put it away. Its head is title in 17, sub under it
// in 13, then body, made anew each time it opens: body reads the state
// with Peek, or follows it in bindings.
func phoneSheet(p *pal, open *ui.Signal[bool], title, sub string, body func()) {
	phoneSheetFit(p, open, title, sub, nil, body)
}

// phoneSheetFit is phoneSheet as tall as need DIPs of content under its
// head, need read as it opens; nil, as tall as its body was the last time
// it showed, most of the window the first time. Its height is set as it
// opens: the sheet's detents hold while it is up.
func phoneSheetFit(p *pal, open *ui.Signal[bool], title, sub string, need func(w float32) float32, body func()) {
	phoneSheetOf(p, open, func() string { return title }, func() string { return sub }, need, body)
}

// phoneSheetOf is phoneSheetFit with a head that follows title and sub.
func phoneSheetOf(p *pal, open *ui.Signal[bool], title, sub func() string, need func(w float32) float32, body func()) {
	c := ui.Current()
	measured := float32(0)
	at, was := float32(0), false
	detent := func() float32 {
		o := open.Get()
		if o && !was || at == 0 {
			at = ui.Untrack(func() float32 {
				n, sz := measured, c.Size().Get()
				if need != nil {
					n = need(sz.Width)
				}
				return phoneSheetDetent(p, sz, c.SafeArea().Get(), title(), sub(), n)
			})
		}
		was = o
		return at
	}
	ui.DynamicOn(detent, func(d float32) {
		mobile.Sheet(open, mobile.SheetOptions{Detents: []float32{d}, Background: p.sheet, Label: ui.Untrack(title)}, func() {
			ui.Column().Style(style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
				ui.Show(func() bool { return title() != "" }, func() {
					ui.Column().Style(style.Padding(4, phoneX, space2, phoneX), style.Gap(2), style.NoShrink(true)).Children(func() {
						p.wordOf(title).Style(style.FontSize(phoneTextHead), style.FontWeight(600), style.TextColor(p.ink))
						ui.Show(func() bool { return sub() != "" }, func() {
							ui.Text(sub).Style(style.FontSize(phoneTextMeta), style.LineHeight(leadText), style.TextColor(p.mute))
						})
					})
				})
				ui.ScrollView().Key("sheet-body").Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(0, 0, space5, 0)).Children(func() {
					m := ui.Column().Key("sheet-measure").Style(style.NoShrink(true)).Children(body)
					ms := m.Size()
					ui.Watch(func() float32 { return ms.Get().Height }, func(h, _ float32) {
						if h > 0 {
							measured = h
						}
					})
				})
			})
		})
	})
}

// phoneSheetDetent is the share of a window sz, with the insets safe,
// that a sheet takes for need DIPs of body under its head (a title, a sub
// under it); need 0, the most it takes (phoneSheetMax).
func phoneSheetDetent(p *pal, sz ui.Size, safe ui.Insets, title, sub string, need float32) float32 {
	h := sz.Height
	d := phoneSheetMax(h, safe.Top)
	if need <= 0 || h <= 0 {
		return d
	}
	head := float32(20 + space2) // the grabber
	if title != "" {
		w := sz.Width - 2*phoneX
		head += 4 + space2 + phoneTextH(p, title, phoneTextHead, 0, 0, w)
		if sub != "" {
			head += 2 + phoneTextH(p, sub, phoneTextMeta, leadText, 0, w)
		}
	}
	return min(d, max(.15, (head+need+space5+safe.Bottom)/h))
}

// phoneSheetMax is the most of a window h high a sheet takes: all but
// the status bar, top high, and 56 under it.
func phoneSheetMax(h, top float32) float32 {
	if h <= 0 {
		return .6
	}
	return min(1, max(.4, (h-top-56)/h))
}

// phoneLine is the text of a row of a sheet (phoneRow): its label in
// size, and sub, in 13, under it, each in up to two lines.
type phoneLine struct {
	label string
	size  float32
	sub   string
}

// phoneRowsNeed is how tall rows are in a sheet w wide, their text in all
// of a row's width but side (what is beside it: a tick, a trail), with the
// rules between them: a sheet's need. The text is laid out as the window
// lays it out, wrapped, in p's font, so the sheet fits it on every
// platform.
func phoneRowsNeed(p *pal, w, side float32, rows []phoneLine) float32 {
	tw := max(1, w-2*phoneX-side)
	h := float32(0)
	for _, r := range rows {
		t := phoneTextH(p, r.label, r.size, 0, 2, tw)
		if r.sub != "" {
			t += 2 + phoneTextH(p, r.sub, phoneTextMeta, 0, 2, tw)
		}
		h += max(phoneRowH, 2*space2+t) + 1
	}
	return h
}

// phoneTextH is how tall s is in p's font of size, lh its line height
// (0, the font's), wrapped at w, in up to lines lines (0, any).
func phoneTextH(p *pal, s string, size, lh float32, lines int, w float32) float32 {
	a := []style.Attr{style.FontSize(size)}
	if p.font != "" {
		a = append(a, style.Font(p.font))
	}
	if lh > 0 {
		a = append(a, style.LineHeight(lh))
	}
	if lines > 0 {
		a = append(a, style.MaxLines(lines))
	}
	return ui.ShapeText(s, style.Of(a...), w).Height
}

// phoneOpt is a choice of phonePick.
type phoneOpt struct {
	ID, Label, Sub, Trail string
}

// phonePick is a sheet of choices, opts and the one chosen, cur, followed
// while it shows: the one chosen ticked, and a press on one picks it and
// puts the sheet away.
func phonePick(p *pal, open *ui.Signal[bool], title string, opts func() []phoneOpt, cur func() string, pick func(id string)) {
	need := func(w float32) float32 {
		var rows []phoneLine
		side := float32(18 + space3) // the tick
		for _, o := range opts() {
			rows = append(rows, phoneLine{o.Label, phoneTextBody, o.Sub})
			if o.Trail != "" {
				side = 18 + 2*space3 + 150
			}
		}
		return phoneRowsNeed(p, w, side, rows)
	}
	phoneSheetFit(p, open, title, "", need, func() {
		ui.For(opts, func(o phoneOpt) string { return o.ID }, func(o phoneOpt) {
			id := o.ID
			on := func() bool { return cur() == id }
			ui.Column().Children(func() {
				ui.Show(func() bool { os := opts(); return len(os) > 0 && os[0].ID != id }, func() { phoneRule(p) })
				phoneRow(p).Role(ui.RoleRadio).Checked(on).Label(o.Label).OnClick(func() {
					open.Set(false)
					if !ui.Untrack(on) {
						pick(id)
					}
				}).Children(func() {
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
						ui.Text(o.Label).Style(style.FontSize(phoneTextBody), style.FontWeight(500), style.TextColor(p.ink), style.MaxLines(2), style.Ellipsis("…"))
						if o.Sub != "" {
							ui.Text(o.Sub).Style(style.FontSize(phoneTextMeta), style.TextColor(p.mute), style.MaxLines(2), style.Ellipsis("…"))
						}
					})
					if o.Trail != "" {
						ui.Text(o.Trail).Style(style.FontSize(phoneTextNote), style.TextColor(p.mute), style.NoWrap(true), style.Shrink(1), style.MaxWidth(150), style.Ellipsis("…"))
					}
					ui.Text(func() string {
						if on() {
							return "✓"
						}
						return ""
					}).Style(style.FontSize(phoneTextRow), style.FontWeight(600), style.TextColor(p.accLine()), style.Width(18), style.NoShrink(true))
				})
			})
		})
	})
}

// phoneSeg is a segmented control of 44-DIP segments, as the prototype's
// .seg: ids and their labels, the one on a block of its own, followed, and while busy
// its word muted.
func phoneSeg(p *pal, ids, labels []string, on func() string, busy func() bool, pick func(id string)) {
	// A block on the track: on a dark paper the card is all but the
	// track's own color, so it is lifted toward the ink.
	lift := p.card
	if p.dark {
		lift = p.paper.Mix(p.ink, .16)
	}
	ui.Row().Style(style.Gap(2), style.Padding(3), style.Radius(p.r(radiusPanel)), style.Background(p.hair2)).Children(func() {
		for i, id := range ids { // the segments are fixed
			sel := func() bool { return on() == id }
			b := ui.ButtonBase().Key("seg:"+id).Style(style.Grow(1), style.Basis(0), style.Height(phoneTap-4), style.Radius(p.r(radiusPanel-3)), style.Align(style.Center), style.Justify(style.Center)).
				Role(ui.RoleRadio).Checked(sel).Label(labels[i])
			if p.brackets() {
				b.Style(style.Pressed(style.Background(p.hair2)))
			} else {
				b.Style(style.When(sel, style.Background(lift)),
					style.When(func() bool { return !sel() }, style.Pressed(style.Background(p.hair2))))
			}
			picked(b, p, sel).OnClick(func() {
				if !ui.Untrack(sel) {
					pick(id)
				}
			}).Children(func() {
				p.word(labels[i]).Style(style.FontSize(phoneTextBody), style.FontWeight(500), style.TextColor(p.ink2), style.NoWrap(true),
					style.When(sel, style.FontWeight(600), style.TextColor(p.ink)),
					style.When(func() bool { return sel() && busy() }, style.TextColor(p.mute)))
			})
		}
	})
}

// phoneTrim cuts s to its first line.
func phoneTrim(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// phonePickSheet is phonePick, by the name the notes once gave it.
func phonePickSheet(p *pal, open *ui.Signal[bool], title string, opts func() []phoneOpt, cur func() string, pick func(id string)) {
	phonePick(p, open, title, opts, cur, pick)
}
