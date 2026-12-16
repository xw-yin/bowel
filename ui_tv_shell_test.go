package main

import (
	"fmt"
	"image/color"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// tvFrame draws one more frame of tt and lets what moves settle.
func tvSettle(tt *ui.Tester) {
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
}

// TestTVHomeFitsTwoGroupRows: 主页's first screen holds the takeover and
// the three modes in one control card of about 160, and under it both
// rows of groups whole, above the screen's foot (#1177, #1186).
func TestTVHomeFitsTwoGroupRows(t *testing.T) {
	asTV(t)
	u := fixtureUI()
	tt := ui.NewTester(u.view, 960, 540)
	tt.Advance(time.Second)
	tt.Frame()
	find := func(ok func(a ui.AccessInfo) bool) (ui.Rect, bool) {
		for _, a := range tt.AccessAll() {
			if ok(a) {
				return a.Bounds, true
			}
		}
		return ui.Rect{}, false
	}
	card, ok := find(func(a ui.AccessInfo) bool { return a.Role == ui.RoleGroup && a.Name == "接管与模式" })
	if !ok {
		t.Fatalf("no control card: %q", tt.Texts())
	}
	if card.H > 160 {
		t.Errorf("the control card is %v high, want at most 160", card.H)
	}
	inside := func(r ui.Rect) bool {
		return r.X >= card.X && r.Y >= card.Y && r.X+r.W <= card.X+card.W && r.Y+r.H <= card.Y+card.H
	}
	hero, ok := find(func(a ui.AccessInfo) bool {
		return a.Role == ui.RoleSwitch && strings.HasPrefix(a.Name, "关闭接管")
	})
	if !ok || !inside(hero) {
		t.Errorf("the takeover at %v, not in the card at %v", hero, card)
	}
	for _, m := range []string{"规则", "全局", "直连"} {
		r, ok := find(func(a ui.AccessInfo) bool { return a.Role == ui.RoleRadio && a.Name == m })
		if !ok || !inside(r) {
			t.Errorf("mode %s at %v, not in the card at %v", m, r, card)
		}
	}
	for _, g := range u.phoneGroupsShown() {
		r, ok := find(func(a ui.AccessInfo) bool { return strings.HasPrefix(a.Name, g.Name+" · ") })
		if !ok || r.H < 80 || r.Y+r.H > 540 {
			t.Errorf("group %s at %v: not whole on the first screen", g.Name, r)
		}
	}
	// Beside the card, the traffic keeps its legend: which color is which
	// group, on one line inside its card.
	tvCheckLegend(t, tt, u)
}

// tvCheckLegend: the traffic card's legend names the busiest groups on one
// line, whole inside the card, and counts the others (+n).
func tvCheckLegend(t *testing.T, tt *ui.Tester, u *UI) {
	t.Helper()
	var traffic ui.Rect
	for _, a := range tt.AccessAll() {
		if a.Name == "活动" && a.Bounds.H > 100 {
			traffic = a.Bounds
		}
	}
	if traffic.H == 0 {
		t.Fatalf("no traffic card: %q", tt.Texts())
	}
	in := func(r ui.Rect) bool {
		return r.X >= traffic.X && r.Y >= traffic.Y && r.X+r.W <= traffic.X+traffic.W && r.Y+r.H <= traffic.Y+traffic.H
	}
	items, more := tvLegendItems(u.phoneGroupsShown(), u.tvLegendTraffic())
	if len(items) == 0 {
		t.Fatal("no legend")
	}
	var line float32 = -1
	for _, l := range items {
		if l.name == panelModeWord("direct") || l.name == modeWord("direct") {
			continue // 直连's word is also a mode's, which Find meets first
		}
		r, ok := tt.Find(l.name)
		if !ok || !in(r) {
			t.Errorf("legend %s at %v, not whole in the traffic card at %v", l.name, r, traffic)
			continue
		}
		if line < 0 {
			line = r.Y
		} else if d := r.Y - line; d > 1 || d < -1 {
			t.Errorf("legend %s at y %v, not on the line at %v", l.name, r.Y, line)
		}
	}
	if more > 0 {
		r, ok := tt.Find(fmt.Sprintf("+%d", more))
		if !ok || !in(r) {
			t.Errorf("+%d at %v, not in the traffic card at %v", more, r, traffic)
		}
	}
}

// TestTVModeSaysBreaksAtClause: beside the modes, what 规则 does takes two
// lines broken between its clauses, never inside 没命中.
func TestTVModeSaysBreaksAtClause(t *testing.T) {
	asTV(t)
	u := fixtureUI()
	tt := ui.NewTester(u.view, 960, 540)
	tt.Advance(time.Second)
	tt.Frame()
	for _, s := range tt.Texts() {
		if !strings.HasPrefix(s, "按 79 条规则分流") {
			continue
		}
		if !strings.Contains(s, "分流\n没命中") {
			t.Errorf("the mode's words %q break where the line runs out, not between the clauses", s)
		}
		if r, _ := tt.Find(s); r.H > 40 {
			t.Errorf("the mode's words %q take %v high, more than two lines", s, r.H)
		}
		return
	}
	t.Fatalf("no words for 规则: %q", tt.Texts())
}

// TestTVTrafficLegendFitsOneLine: a crowded home keeps the busiest three
// route colors and counts the rest, instead of wrapping below the card.
func TestTVTrafficLegendFitsOneLine(t *testing.T) {
	groups := make([]RouteView, 13)
	traffic := map[string]int64{}
	for i := range groups {
		groups[i] = RouteView{ID: fmt.Sprintf("route-%02d", i), Name: fmt.Sprintf("Route %02d", i)}
		traffic[groups[i].ID] = int64(i)
	}
	groups[12].Reject = true // refused: no color, not in the legend
	traffic[groups[12].ID] = 99
	items, more := tvLegendItems(groups, traffic)
	if len(items) != 3 || more != 9 {
		t.Fatalf("legend has %d items and +%d, want 3 and +9", len(items), more)
	}
	for i, item := range items {
		if want := fmt.Sprintf("route-%02d", 11-i); item.id != want {
			t.Errorf("legend item %d is %q, want %s, the busiest first", i, item.id, want)
		}
	}
}

// TestTVHomeLegendWithTwelveGroups: twelve groups and more keep the legend
// on one line in the traffic card.
func TestTVHomeLegendWithTwelveGroups(t *testing.T) {
	asTV(t)
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) {
		for i := len(s.Routes); i < 13; i++ {
			s.Routes = append(s.Routes, RouteView{ID: fmt.Sprintf("extra-%d", i), Name: fmt.Sprintf("分组 %d", i), Direct: true})
		}
	})
	tt := tvShot(t, u, "tvn-legend-12")
	if n := len(u.phoneGroupsShown()); n < 13 {
		t.Fatalf("%d groups", n)
	}
	tvCheckLegend(t, tt, u)
}

// TestTVShellPages: a TV draws its own window, page by page: the pages
// along the top, large cards, and the way to the desktop's page; the
// desktop's window has none of it.
func TestTVShellPages(t *testing.T) {
	u := fixtureUI()
	tt := tvShot(t, u, "tvn-desktop")
	if tt.HasText("全部设置") || tt.HasText("开启接管") || tt.HasText("关闭接管") {
		t.Fatalf("desktop draws the TV's window: %q", tt.Texts())
	}

	asTV(t)
	pages := map[string][]string{
		"home":      {"主页", "分组", "颜色 = 路由", "规则", "全局", "直连"},
		"activity":  {"谁在用", "刚刚", "全部连接与日志"},
		"providers": {"节点来源", "从手机发送链接", "管理提供商"},
		"settings":  {"在手机上设置", "VPN", "共享给局域网", "全部设置"},
	}
	for page, want := range pages {
		u := fixtureUI()
		u.page.Set(page)
		tt := tvShot(t, u, "tvn-"+page)
		for _, s := range want {
			if !tt.HasText(s) {
				t.Errorf("%s: no %q in %q", page, s, tt.Texts())
			}
		}
		if tt.HasText("拖动调整顺序") {
			t.Errorf("%s: a desktop tooltip", page)
		}
	}
}

// TestTVShellPicker: OK on a group's card opens its nodes over the page,
// and back closes them, the focus back on the card.
func TestTVShellPicker(t *testing.T) {
	asTV(t)
	u := fixtureUI()
	tt := tvShot(t, u, "tvn-home")
	var r RouteView
	for _, g := range u.phoneGroupsShown() {
		if u.tvCanPick(g) && !g.Direct {
			r = g
			break
		}
	}
	// The card, by its label: the name alone is also the legend's.
	label := r.Name
	for _, s := range tt.Texts() {
		if strings.HasPrefix(s, r.Name+" · ") {
			label = s
			break
		}
	}
	rect, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no card for %s: %q", r.Name, tt.Texts())
	}
	tt.ClickAt(ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2})
	tvSettle(tt)
	shot(t, tt, "tvn-picker")
	if u.tvs().pick.Peek() != r.ID || !tt.HasText("自动最快") || !tt.HasText("按返回键关闭") {
		t.Fatalf("picker not open for %s (%q): %q", r.ID, u.tvs().pick.Peek(), tt.Texts())
	}
	if !u.tvTakesBack() {
		t.Fatal("back not taken with the list open")
	}
	u.tvBack()
	tvSettle(tt)
	if u.tvs().pick.Peek() != "" || tt.HasText("按返回键关闭") {
		t.Fatalf("back left the list open: %q", tt.Texts())
	}
	if u.tvTakesBack() {
		t.Error("back taken on 主页: it is the system's")
	}
}

// tvWalk presses keys on tt, letting each settle, and returns the name of
// what has the focus after each.
func tvWalk(tt *ui.Tester, keys ...ui.Key) []string {
	var out []string
	for _, k := range keys {
		tt.Key(0, k)
		tt.Advance(300 * time.Millisecond)
		out = append(out, tvFocused(tt))
	}
	return out
}

// TestTVShellRemote walks the TV's home with the remote alone: shown, the
// focus is on the takeover; down goes row by row (the modes, the groups'
// two rows), up comes back the same way to the pages along the top, and
// left and right stay in a row.
func TestTVShellRemote(t *testing.T) {
	asTV(t)
	tvRemote.Store(true)
	t.Cleanup(func() { tvRemote.Store(false) })
	u := fixtureUI()
	tt := ui.NewTester(u.view, 960, 540)
	tt.Advance(time.Second)
	if got := tvFocused(tt); !strings.HasPrefix(got, "关闭接管") {
		t.Fatalf("shown with the focus on %q, want the takeover", got)
	}
	got := tvWalk(tt, ui.KeyDown, ui.KeyRight, ui.KeyRight, ui.KeyLeft, ui.KeyLeft)
	want := []string{"规则", "全局", "直连", "全局", "规则"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("modes: step %d on %q, want %q (%q)", i, got[i], want[i], got)
		}
	}
	got = tvWalk(tt, ui.KeyDown, ui.KeyDown, ui.KeyUp, ui.KeyUp, ui.KeyUp, ui.KeyUp)
	for i, pre := range []string{"拦截", "直连 ·", "拦截", "规则", "关闭接管", "主页"} {
		if !strings.HasPrefix(got[i], pre) {
			t.Fatalf("rows: step %d on %q, want %q… (%q)", i, got[i], pre, got)
		}
	}
	got = tvWalk(tt, ui.KeyRight, ui.KeyRight, ui.KeyEnter)
	if got[2] != "提供商" || u.page.Peek() != "providers" {
		t.Fatalf("pages: %q, on %q", got, u.page.Peek())
	}
	if !u.tvTakesBack() {
		t.Fatal("back not taken on 提供商")
	}
	u.tvBack()
	tt.Advance(300 * time.Millisecond)
	if u.page.Peek() != "home" {
		t.Fatalf("back from 提供商 to %q", u.page.Peek())
	}
}

// TestTVShellPickByRemote: OK on a group's card opens its nodes with the
// focus on the one in use; down and OK uses another; back closes the
// list with the focus on the card again.
func TestTVShellPickByRemote(t *testing.T) {
	asTV(t)
	tvRemote.Store(true)
	t.Cleanup(func() { tvRemote.Store(false) })
	u := fixtureUI()
	tt := ui.NewTester(u.view, 960, 540)
	tt.Advance(time.Second)
	got := tvWalk(tt, ui.KeyDown, ui.KeyDown, ui.KeyRight, ui.KeyEnter)
	if !strings.HasPrefix(got[2], "AI 服务") || u.tvs().pick.Peek() == "" {
		t.Fatalf("no list opened: %q, pick %q", got, u.tvs().pick.Peek())
	}
	r := u.snap.Peek().route(u.tvs().pick.Peek())
	n, _ := u.node(r.Node)
	if got[3] != n.Display {
		t.Fatalf("list opened with the focus on %q, want %q, in use", got[3], n.Display)
	}
	// Up from the list lands on the way it chooses now, wherever the
	// arrow would have gone.
	want := ""
	for _, t := range policyTypes(r.ID) {
		if q := u.policy(r.ID); t[0] == q.Mode && !q.Direct {
			want = t[1]
		}
	}
	labels := map[string]bool{}
	for _, t := range policyTypes(r.ID) {
		labels[t[1]] = true
	}
	up := ""
	for i := 0; i < 20 && !labels[up]; i++ {
		up = tvWalk(tt, ui.KeyUp)[0]
	}
	if want == "" || up != want {
		t.Fatalf("up from the list on %q, want %q", up, want)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
	if u.tvs().pick.Peek() != "" || !strings.HasPrefix(tvFocused(tt), "AI 服务") {
		t.Fatalf("back: pick %q, focus on %q", u.tvs().pick.Peek(), tvFocused(tt))
	}
}

// TestTVFocusHasNoRing: the remote's focus on a card is its lift, with no
// ring: the ring's reach is only the room a scroll keeps around it, a
// card's width past it, where a ring crossed the page.
func TestTVFocusHasNoRing(t *testing.T) {
	asTV(t)
	tvRemote.Store(true)
	t.Cleanup(func() { tvRemote.Store(false) })
	u := fixtureUI()
	tt := ui.NewTesterWith(u.view, 960, 540, ui.TesterOptions{})
	tt.Advance(time.Second)
	tt.Frame()
	name, r := tvFocusedBox(tt)
	if name == "" {
		t.Fatal("no focus")
	}
	img := tt.Image()
	scale := float32(img.Bounds().Dx()) / 960
	ring := 0
	// Down the page from the card's foot, past where a ring at the reveal
	// room would cross: the theme's focus color, not paper or shadow.
	x := int((r.X + r.W + 8) * scale)
	for y := int((r.Y + r.H) * scale); y < int((r.Y+r.H+tvRevealRoom+12)*scale) && y < img.Bounds().Dy(); y++ {
		c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
		if int(c.G)-int(c.B) > 40 && int(c.G)-int(c.R) > 10 {
			ring++
		}
	}
	if ring > 0 {
		t.Errorf("a ring around the focus at %v: %d pixels of it under its corner", r, ring)
	}
}

// TestTVFocusIsALift: the remote's focus lifts a card, as 0.4.13's did: a
// soft surface rimmed in the theme color, not filled with the ink, in the
// dark and the light (#1177, #1186).
func TestTVFocusIsALift(t *testing.T) {
	asTV(t)
	tvRemote.Store(true)
	t.Cleanup(func() { tvRemote.Store(false) })
	for _, dark := range []bool{true, false} {
		u := fixtureUI()
		tt := ui.NewTesterWith(u.view, 960, 540, ui.TesterOptions{Dark: dark})
		tt.Advance(time.Second)
		tvWalk(tt, ui.KeyDown, ui.KeyDown, ui.KeyRight) // a group's card
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
		name, r := tvFocusedBox(tt)
		if !strings.HasPrefix(name, "AI 服务") {
			t.Fatalf("dark %v: the focus on %q, want a group's card", dark, name)
		}
		tvCheckLift(t, tt, dark, name, r)
	}
}

// tvCheckLift checks that the focus on name at r is a lift rimmed in the
// theme color, not the ink's capsule.
func tvCheckLift(t *testing.T, tt *ui.Tester, dark bool, name string, r ui.Rect) {
	t.Helper()
	p := skinByID(themeSkin).pal(dark)
	p.setAccent(themeAccent)
	p = tvLook(p)
	img := tt.Image()
	scale := float32(img.Bounds().Dx()) / 960
	at := func(x, y float32) color.NRGBA {
		return color.NRGBAModel.Convert(img.At(int(x*scale), int(y*scale))).(color.NRGBA)
	}
	rgb := func(c style.Color) color.NRGBA { return color.NRGBA{c.R, c.G, c.B, 255} }
	near := func(a, b color.NRGBA) int {
		return max(absDiff(a.R, b.R), absDiff(a.G, b.G), absDiff(a.B, b.B))
	}
	if fill := at(r.X+r.W-4, r.Y+r.H/2); near(fill, rgb(p.ink)) < 80 {
		t.Errorf("dark %v: the focus %q at %v is filled %v, the ink: a capsule, not a lift", dark, name, r, fill)
	}
	if rim := at(r.X+1, r.Y+r.H/2); near(rim, rgb(p.accentLine)) > 40 {
		t.Errorf("dark %v: the focus %q at %v rimmed %v, want the theme color %v", dark, name, r, rim, rgb(p.accentLine))
	}
}

func absDiff(a, b uint8) int { return max(int(a)-int(b), int(b)-int(a)) }

// TestTVFocusKeepsOwnBorder: out of the focus, what the remote may land on
// keeps its own edge (a 1dp hairline, or none): the focus's rim is drawn
// only while it is focused.
func TestTVFocusKeepsOwnBorder(t *testing.T) {
	asTV(t)
	p := tvLook(skinByID(themeSkin).pal(false))
	edge := style.RGB(255, 0, 0)
	var lined, bare ui.Element
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Padding(20), style.Gap(20), style.Background(p.paper)).Children(func() {
			lined = tvFocusRoom(ui.ButtonBase().Label("lined").Style(style.Width(120), style.Height(48), style.BorderWidth(1), style.BorderColor(edge)), p)
			bare = tvFocusRoom(ui.ButtonBase().Label("bare").Style(style.Width(120), style.Height(48), style.Background(p.card)), p)
		})
	}, 200, 200)
	tt.Frame()
	img := tt.Image()
	at := func(x, y float32) color.NRGBA {
		return color.NRGBAModel.Convert(img.At(int(x), int(y))).(color.NRGBA)
	}
	r := lined.Bounds()
	if c := at(r.X+r.W/2, r.Y); c.R < 200 || c.G > 80 {
		t.Fatalf("the lined button's own edge is %v, not its red", c)
	}
	if c := at(r.X+r.W/2, r.Y+1); c.R > 200 && c.G < 80 {
		t.Errorf("the lined button's edge is 2dp out of the focus: %v at its second row", c)
	}
	b := bare.Bounds()
	card := color.NRGBA{p.card.R, p.card.G, p.card.B, 255}
	if c := at(b.X+b.W/2, b.Y); max(absDiff(c.R, card.R), absDiff(c.G, card.G), absDiff(c.B, card.B)) > 8 {
		t.Errorf("the bare card's edge is %v out of the focus, want its fill %v", c, card)
	}
}

// TestTVSkinWornIsNoFocus: the skin worn is marked by its dot, not by an
// ink edge round its swatch, which reads as the focus's rim.
func TestTVSkinWornIsNoFocus(t *testing.T) {
	asTV(t)
	p := tvLook(skinByID(themeSkin).pal(false))
	var sw ui.Element
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Padding(20), style.Background(p.paper)).Children(func() {
			sw = tvSkinSwatch(p, skinByID(themeSkin)).Style(style.Width(148), style.Height(80))
		})
	}, 200, 140)
	tt.Frame()
	r := sw.Bounds()
	c := color.NRGBAModel.Convert(tt.Image().At(int(r.X+r.W/2), int(r.Y)+1)).(color.NRGBA)
	if max(absDiff(c.R, p.ink.R), absDiff(c.G, p.ink.G), absDiff(c.B, p.ink.B)) < 60 {
		t.Errorf("the worn skin's swatch is edged %v, the ink", c)
	}
}

// TestTVTabFocusIsALift: a page's tab along the top takes the remote's
// focus as the cards do, a lift with no ring past it, and the rule under
// the page shown still shows in it, in the dark and the light.
func TestTVTabFocusIsALift(t *testing.T) {
	asTV(t)
	tvRemote.Store(true)
	t.Cleanup(func() { tvRemote.Store(false) })
	for _, dark := range []bool{true, false} {
		u := fixtureUI()
		tt := ui.NewTesterWith(u.view, 960, 540, ui.TesterOptions{Dark: dark})
		tt.Advance(time.Second)
		tvWalk(tt, ui.KeyUp) // from the hero onto the page shown's tab
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
		name, r := tvFocusedBox(tt)
		if name != "主页" {
			t.Fatalf("dark %v: up from the hero put the focus on %q, want the 主页 tab", dark, name)
		}
		img := tt.Image()
		scale := float32(img.Bounds().Dx()) / 960
		at := func(x, y float32) color.NRGBA {
			return color.NRGBAModel.Convert(img.At(int(x*scale), int(y*scale))).(color.NRGBA)
		}
		near := func(a, b color.NRGBA) int {
			return max(absDiff(a.R, b.R), absDiff(a.G, b.G), absDiff(a.B, b.B))
		}
		tvCheckLift(t, tt, dark, name, r)
		ring := 0
		for d := float32(2); d <= 6; d++ { // past the rim's own edge
			for x := r.X - d; x <= r.X+r.W+d; x++ {
				for _, y := range []float32{r.Y - d, r.Y + r.H + d} {
					if c := at(x, y); int(c.G)-int(c.B) > 40 && int(c.G)-int(c.R) > 10 {
						ring++
					}
				}
			}
		}
		if ring > 0 {
			t.Errorf("dark %v: a ring around the tab at %v: %d pixels of it", dark, r, ring)
		}
		// The rule, 2 high and 18 wide, 5 over the tab's foot, against the
		// tab beside it.
		y := r.Y + r.H - 6
		if d := near(at(r.X+r.W/2, y), at(r.X+r.W/2-14, y)); d < 100 {
			t.Errorf("dark %v: the rule under the page shown is not seen in its focused tab (%d apart)", dark, d)
		}
	}
}

// TestTVShellLook takes the TV's window as a TV shows it, dark and with
// the remote's focus, at each stop of a walk: only with MOHO_SHOTS.
func TestTVShellLook(t *testing.T) {
	if os.Getenv("MOHO_SHOTS") == "" {
		t.Skip()
	}
	asTV(t)
	tvRemote.Store(true)
	t.Cleanup(func() { tvRemote.Store(false) })
	for _, dark := range []bool{true, false} {
		name := map[bool]string{true: "dark", false: "light"}[dark]
		u := fixtureUI()
		tt := ui.NewTesterWith(u.view, 960, 540, ui.TesterOptions{Dark: dark})
		tt.Advance(time.Second)
		look := func(stop string, keys ...ui.Key) {
			tvWalk(tt, keys...)
			tt.Advance(400 * time.Millisecond)
			tt.Frame()
			shot(t, tt, "look-"+name+"-"+stop)
		}
		look("0-tab", ui.KeyUp)
		look("1-hero", ui.KeyDown)
		look("2-numbers", ui.KeyRight)
		look("3-mode", ui.KeyDown)
		look("4-group", ui.KeyDown, ui.KeyRight)
		look("5-picker", ui.KeyEnter)
		look("6-policy", ui.KeyUp, ui.KeyUp, ui.KeyUp, ui.KeyUp, ui.KeyUp)
		look("7-home-end", ui.KeyEscape, ui.KeyDown, ui.KeyDown, ui.KeyDown)
		for _, pg := range []string{"activity", "providers", "settings"} {
			u.page.Set(pg)
			look("8-"+pg, ui.KeyDown)
		}
	}
}

// TestTVShellPhoneCode: OK on 在手机上设置 opens the phone's code with the
// focus on 关闭, in the TV's own dialog; back closes it, with the focus on
// the row again.
func TestTVShellPhoneCode(t *testing.T) {
	asTV(t)
	tvRemote.Store(true)
	t.Cleanup(func() { tvRemote.Store(false) })
	u := fixtureUI()
	u.page.Set("settings")
	tt := ui.NewTesterWith(u.view, 960, 540, ui.TesterOptions{Dark: true})
	tt.Advance(time.Second)
	got := tvWalk(tt, ui.KeyDown, ui.KeyEnter)
	tt.Advance(time.Second)
	tt.Frame()
	shot(t, tt, "tvn-phone-code")
	if !u.tv().open.Peek() || got[1] != i18n.T("关闭", "Close") {
		t.Fatalf("code not open with the focus on 关闭: open %v, %q", u.tv().open.Peek(), got)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
	if u.tv().open.Peek() || !strings.HasPrefix(tvFocused(tt), "在手机上设置") {
		t.Fatalf("back: open %v, focus on %q", u.tv().open.Peek(), tvFocused(tt))
	}
}

// TestTVShellFastKeys: arrows pressed faster than frames come (a TV busy
// starting up) each go where they should: up then right from the
// takeover is 活动, not 主页 again.
func TestTVShellFastKeys(t *testing.T) {
	asTV(t)
	tvRemote.Store(true)
	t.Cleanup(func() { tvRemote.Store(false) })
	u := fixtureUI()
	tt := ui.NewTester(u.view, 960, 540)
	tt.Advance(time.Second)
	tt.Key(0, ui.KeyUp)
	tt.Key(0, ui.KeyRight)
	tt.Key(0, ui.KeyRight)
	tt.Advance(300 * time.Millisecond)
	if got := tvFocused(tt); got != "提供商" {
		t.Fatalf("up, right, right in one frame: on %q, want 提供商", got)
	}
}

// TestTVShellUpFromHero: one up from the takeover, as the window shows,
// is the pages along the top: the card's lift doesn't make the page
// scroll first.
func TestTVShellUpFromHero(t *testing.T) {
	asTV(t)
	tvRemote.Store(true)
	t.Cleanup(func() { tvRemote.Store(false) })
	for _, on := range []bool{true, false} {
		u := fixtureUI()
		u.editSnap(func(s *Snapshot) { s.Takeover.On = on })
		tt := ui.NewTester(u.view, 960, 540)
		tt.Advance(time.Second)
		if got := tvWalk(tt, ui.KeyUp); got[0] != "主页" {
			t.Fatalf("taken over %v: up from the takeover on %q, want 主页", on, got[0])
		}
	}
}

// Back steps out a level at a time: a list, a desktop page, a page other
// than 主页; on 主页 it is the system's.
func TestTVBackSteps(t *testing.T) {
	u := snapUI()
	s := u.tvs()
	u.page.Set("settings")
	s.full.Set("settings")
	s.setSec.Set("dns")
	s.choice.Set(&tvChoice{key: "dns-mode"})
	steps := []func() bool{
		func() bool { return s.choice.Peek() == nil && s.setSec.Peek() == "dns" },
		func() bool { return s.setSec.Peek() == "" && s.full.Peek() == "settings" },
		func() bool { return s.full.Peek() == "" && u.page.Peek() == "settings" },
		func() bool { return u.page.Peek() == "home" },
	}
	for i, ok := range steps {
		if !u.tvTakesBack() {
			t.Fatalf("step %d: back not taken", i)
		}
		u.tvBack()
		if !ok() {
			t.Fatalf("step %d: back left page %q full %q section %q", i, u.page.Peek(), s.full.Peek(), s.setSec.Peek())
		}
	}
	if u.tvTakesBack() {
		t.Error("back taken on 主页: it is the system's")
	}
	s.pick.Set("ai")
	if !u.tvTakesBack() {
		t.Fatal("back not taken with a group's list open")
	}
	u.tvBack()
	if s.pick.Peek() != "" || u.page.Peek() != "home" {
		t.Errorf("back from the list: pick %q, page %q", s.pick.Peek(), u.page.Peek())
	}
}

// A switch's row follows its setting: its word, its state and the words
// under it, made once.
func TestTVSwitchRowFollows(t *testing.T) {
	u := snapUI()
	on, sub := ui.NewSignal(false), ui.NewSignal("没有生效")
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			u.tvSwitchRow(palette(), "tv-set-vpn", "VPN", sub.Get, on.Get, func() bool { return false }, func(bool) error { return nil })
		})
	}, 960, 300)
	tt.Advance(time.Second)
	if !tt.HasText("关") || tt.HasText("开") || !tt.HasText("没有生效") {
		t.Fatalf("off: %q", tt.Texts())
	}
	on.Set(true)
	sub.Set("已生效")
	tt.Advance(time.Second)
	if !tt.HasText("开") || !tt.HasText("已生效") {
		t.Fatalf("on: %q", tt.Texts())
	}
	for _, a := range tt.AccessAll() {
		if a.Name == "VPN" && !a.Checked {
			t.Error("the row doesn't say it is on")
		}
	}
	noUntracked(t, tt)
}
