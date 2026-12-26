package main

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

func TestHomeBoard(t *testing.T) {
	for _, dark := range []bool{false, true} {
		u := fixtureUI()
		tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: dark})
		suffix := map[bool]string{false: "", true: "-dark"}[dark]
		tt.Advance(time.Second)
		shot(t, tt, "home"+suffix)
		for _, id := range []string{"hero", "takeover", "map", "traffic", "routes", "apps"} {
			u.home.open(id, "")
			tt.Frame()
			tt.Advance(2 * time.Second)
			if dark && id != "hero" {
				continue
			}
			shot(t, tt, "x-"+id+suffix)
		}
		u.home.open("routes", "ai")
		tt.Frame()
		tt.Advance(2 * time.Second)
		shot(t, tt, "x-routes-ai"+suffix)
		u.home.x.Set("")
		u.editSnap(func(s *Snapshot) { s.Takeover.On, s.State = false, StateOff })
		tt.Frame()
		tt.Advance(2 * time.Second)
		shot(t, tt, "off"+suffix)
		if !tt.HasText("未接管") {
			t.Errorf("off board lacks its headline: %q", tt.Texts())
		}
		noUntracked(t, tt)
	}
}

// Switching between expanded cells changes the hero's summary from a strip
// to a column. The direct exit's title keeps to one line throughout.
func TestDirectExitStaysOnOneLine(t *testing.T) {
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Mode = "direct" })
	u.home.x.Set("routes")
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	u.home.x.Set("map")
	tt.Frame()
	for elapsed := time.Duration(0); elapsed < time.Second; elapsed += 16 * time.Millisecond {
		if r, ok := tt.Find("直接连接"); ok && r.H > 30 {
			t.Fatalf("the direct exit wraps at %v: %+v", elapsed, r)
		}
		tt.Advance(16 * time.Millisecond)
	}
	noUntracked(t, tt)
}

// What the hero holds fits it at every height the window can have: the
// TUN row at its foot shows whole, under the modes, with a name too long
// for one line and in every skin.
func TestExitFitsItsCell(t *testing.T) {
	defer i18n.Set("zh")
	for _, id := range []string{"paper", "samaritan", "machine"} {
		for _, lang := range []string{"zh", "en"} {
			i18n.Set(lang)
			for _, name := range []string{"香港 03 IPLC", "US CN2-NTT Raksmart", "Origin-Hysteria2-443 Los Angeles Premium"} {
				for _, sz := range [][2]float32{{960, 660}, {1060, 660}, {960, 700}, {960, 720}, {960, 740}, {1060, 760}, {1060, 800}, {1060, 840}} {
					u, dark := skinned(fixtureUI(), id)
					u.editSnap(func(s *Snapshot) {
						n := &s.Nodes[0]
						n.Display = name
						n.Where.IP, n.Where.ASN, n.Where.Org = "203.0.113.7", 64500, "Example Networks"
					})
					tt := ui.NewTesterWith(u.view, sz[0], sz[1], ui.TesterOptions{Dark: dark, ReduceMotion: true})
					tt.Advance(300 * time.Millisecond)
					at := fmt.Sprintf("%s, %s, %.0fx%.0f, %q", id, lang, sz[0], sz[1], name)

					// 当前出口 ends where 模式 and 接管, with TUN, start: 50 is the title bar.
					end := 50 + u.home.layout().final[slices.Index(controlCells[:], "mode")].Y
					btn, ok := tt.Find(i18n.T("换节点", "Change node"))
					if !ok || btn.H < 12 || btn.Y+btn.H > end+.5 {
						t.Errorf("%s: the buttons (%+v) run out of 当前出口, which ends at %.0f", at, btn, end)
					}
					tun, ok := tt.Find("TUN")
					if !ok || tun.Y < end {
						t.Errorf("%s: TUN (%+v) is not in 接管, under %.0f", at, tun, end)
					}
					noUntracked(t, tt)
				}
			}
		}
	}
}

// Not taken over is the same board: nothing moves or goes away when the
// last way in is turned off, and the cells still open.
func TestBoardStaysWhenOff(t *testing.T) {
	onTablet(t)
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Takeover.On, s.State = false, StateOff })
	u.home.devOpen.Set(true) // 局域网 is under 开发者配置
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(2 * time.Second)
	for _, s := range []string{"未接管", "TUN", "局域网", "路由组", "流量", "完整日志 →"} {
		if !tt.HasText(s) {
			t.Errorf("no %q on the board: %q", s, tt.Texts())
		}
	}
	if err := tt.Click("没设代理的应用直接上网"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(2 * time.Second)
	if u.home.x.Peek() != "hero" {
		t.Errorf("the hero did not open: %q", u.home.x.Peek())
	}
	noUntracked(t, tt)
}

// 接管 turns it on and off; the ways under it are picked, not switched:
// a press on either stays on the board, and a press on a row with no
// control of its own opens the cell.
func TestEntrySwitches(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(2 * time.Second)
	if _, ok := tt.AccessByRole(ui.RoleSwitch, "使用 TUN"); ok {
		t.Error("TUN still has a switch of its own on the board")
	}
	for _, label := range []string{"TUN", "系统代理"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if u.home.x.Peek() != "" {
			t.Fatalf("%s opened cell %q", label, u.home.x.Peek())
		}
	}
	if err := tt.Click("局域网共享 · 关 ›"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(2 * time.Second)
	if u.home.x.Peek() != "takeover" {
		t.Errorf("the LAN's name opened %q", u.home.x.Peek())
	}
	noUntracked(t, tt)
}

func TestHomeMidMorph(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	u.home.x.Set("hero")
	tt.Frame()
	tt.Advance(180 * time.Millisecond)
	shot(t, tt, "morph-180ms")
	tt.Advance(160 * time.Millisecond)
	shot(t, tt, "morph-340ms")
	noUntracked(t, tt)
}

func TestPasteAnywhere(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	tt.SetClipboard("hello")
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	if u.page.Peek() != "home" {
		t.Fatalf("plain text switched the page to %q", u.page.Peek())
	}
	tt.SetClipboard(" trojan://pw@example.com:443#东京 \n")
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	if u.page.Peek() != "providers" || u.prov.input.Peek() != "trojan://pw@example.com:443#东京" {
		t.Fatalf("page %q, input %q", u.page.Peek(), u.prov.input.Peek())
	}
	noUntracked(t, tt)
}

func TestHeader(t *testing.T) {
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) {
		s.State = StateDegraded
		s.Issue = &Issue{Level: "warn", Text: "还没有节点，流量正在直连", Action: "providers", Label: "添加提供商"}
	})
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	shot(t, tt, "header")
	tabs := []string{"总控", "活动", "提供商"}
	var prev ui.Rect
	for i, s := range tabs {
		r, ok := tt.Find(s)
		if !ok {
			t.Fatalf("no tab %q: %q", s, tt.Texts())
		}
		if r.Y > 50 || (i > 0 && r.X <= prev.X) {
			t.Errorf("tab %q at %+v", s, r)
		}
		prev = r
	}
	if prev.X > 400 {
		t.Errorf("tabs are not on the left: 提供商 at %+v", prev)
	}
	n, ok := tt.Find("还没有节点，流量正在直连")
	if !ok || n.Y > 50 || n.X <= prev.X {
		t.Errorf("the issue is not in the title bar's light after the tabs: %+v %v", n, ok)
	}
	// A tab switches the page in the same frame: no fade.
	if err := tt.Click("活动"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if u.page.Peek() != "activity" || !tt.HasText("日志") || !tt.HasText("筛选连接") || tt.HasText("此刻速度") {
		t.Errorf("page %q after one frame: %q", u.page.Peek(), tt.Texts())
	}
	// The issue's action is in the light's popover.
	if err := tt.Click("还没有节点，流量正在直连"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	popClick(t, tt, "添加提供商")
	tt.Frame()
	if u.page.Peek() != "providers" {
		t.Errorf("the issue's action went to %q", u.page.Peek())
	}
	shot(t, tt, "header-providers")
	noUntracked(t, tt)
}

// TestNoticeShortens: a long issue ends in "…" inside the title bar's
// light, which keeps its first action and how many more there are in
// view, never reaches the tabs, and leaves 设置 where it is with no issue,
// at every width the window can be (#262 in the group), with the update
// waiting or not.
func TestNoticeShortens(t *testing.T) {
	issues := []*Issue{
		{Level: "warn", Text: "其他流量：🇯🇵 [IPLC]AWS日本03 | 电信移动联通推荐 不可用，已换到 🇭🇰 香港 02", Action: "activity", Label: "查看"},
		{Level: "warn", Text: "其他流量：🇯🇵 [IPLC]AWS日本03 | 电信移动联通推荐 x2.0 不可用，已换到 🇭🇰 [IPLC]香港HKT 05 | 电信移动联通推荐 x1.5 | Netflix | Disney+", Action: "activity", Label: "查看"},
		{Level: "error", Text: "「其他流量」固定的 🇯🇵 [IPLC]AWS日本03 | 电信移动联通推荐 不通", Action: "fix:default", Label: "换节点"},
	}
	render := func(w float32, is *Issue, up bool) *ui.Tester {
		u := fixtureUI()
		u.editSnap(func(s *Snapshot) {
			s.State = StateDegraded
			s.Issue = is
			if up {
				s.Update = &UpdateView{Status: updateAvailable, Version: "9.9.9"}
			}
		})
		tt := ui.NewTester(u.view, w, 760)
		tt.Advance(time.Second)
		return tt
	}
	for _, w := range []float32{960, 1060, 1280} {
		for _, up := range []bool{false, true} {
			bare := render(w, nil, up)
			gear, ok := bare.Find("设置")
			if !ok {
				t.Fatalf("no 设置 at %v: %q", w, bare.Texts())
			}
			noUntracked(t, bare)
			for i, is := range issues {
				tt := render(w, is, up)
				shot(t, tt, fmt.Sprintf("notice-%.0f-%d-%v", w, i, up))
				noUntracked(t, tt)
				if g, _ := tt.Find("设置"); g != gear {
					t.Errorf("width %.0f, issue %d, update %v: 设置 moved from %+v to %+v", w, i, up, gear, g)
				}
				tabs, _ := tt.Find("提供商")
				b := statePillBounds(t, tt)
				if b.X < tabs.X+tabs.W || b.X+b.W > gear.X {
					t.Errorf("width %.0f, issue %d, update %v: the light %+v runs past the tabs (to %v) or 设置 (%v)", w, i, up, b, tabs.X+tabs.W, gear.X)
				}
				want := []string{is.Label}
				if up {
					want = append(want, "+1")
				}
				for _, s := range want {
					if r, ok := tt.Find(s); !ok || r.X+r.W > b.X+b.W || r.X < b.X {
						t.Errorf("width %.0f, issue %d, update %v: %q at %+v, outside the light %+v", w, i, up, s, r, b)
					}
				}
			}
		}
	}
}

// TestSharedPiecesLand: the route groups' names, shared between a cell's
// views, fly from where they showed in the view that goes rather than showing in place at once, and have landed by the time the
// cell has: none is left on its way.
func TestSharedPiecesLand(t *testing.T) {
	t.Run("control", func(t *testing.T) {
		sharedPiecesLand(t, []string{">groups", "groups>", "groups>mode", ">takeover", ">mode", "mode>"})
	})
	t.Run("tablet", func(t *testing.T) {
		onTablet(t)
		sharedPiecesLand(t, []string{">routes", "routes>", "routes>apps", "hero>speed", ">apps", ">map", "map>"})
	})
}

func sharedPiecesLand(t *testing.T, moves []string) {
	for _, move := range moves {
		from, to, _ := strings.Cut(move, ">")
		u := fixtureUI()
		tt := ui.NewTester(u.view, 1060, 760)
		u.home.x.Set(from)
		tt.Frame()
		tt.Advance(2 * time.Second)
		var names []string
		for _, r := range u.snap.Peek().Routes {
			names = append(names, r.Name)
		}
		at := func() map[string]ui.Rect {
			m := map[string]ui.Rect{}
			for _, n := range names {
				if r, ok := tt.Find(n); ok {
					m[n] = r
				}
			}
			return m
		}
		u.home.x.Set(to)
		tt.Frame()
		flying := 0
		for _, f := range tt.Flights() {
			if _, ok := f.Match.(routeNameMatch); !ok {
				continue
			}
			flying++
			if d := abs32(f.Shown.X-f.From.X) + abs32(f.Shown.Y-f.From.Y); d > 8 {
				t.Errorf("%s: %v starts at %+v, not where it showed, %+v", move, f.Match, f.Shown, f.From)
			}
		}
		tt.Advance(600 * time.Millisecond)
		landed := at()
		tt.Advance(2 * time.Second)
		for n, end := range at() {
			if r := landed[n]; abs32(r.X-end.X)+abs32(r.Y-end.Y)+abs32(r.W-end.W) > 1 {
				t.Errorf("%s: %s is at %+v 600 ms in, %+v once still", move, n, r, end)
			}
		}
		// The hero and the speed show no group's name.
		if move != "hero>speed" && flying == 0 {
			t.Errorf("%s: no name flew: all showed in place at once", move)
		}
		noUntracked(t, tt)
	}
}

// The expanded map pans as it is dragged, zooms as it is pinched or the
// wheel turns, keeps the place under the pointer where it is, and folds
// up on a click that doesn't drag.
func TestMapPanZoom(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 760)
	u.home.x.Set("map")
	tt.Frame()
	tt.Advance(2 * time.Second)
	v := u.hero.mapView.Peek

	tt.Press(ui.Point{X: 300, Y: 300}, 0)
	for i := 1; i <= 10; i++ {
		tt.MoveTo(ui.Point{X: 300 + float32(i)*12, Y: 300 + float32(i)*6})
	}
	tt.Release(ui.Point{X: 420, Y: 360})
	tt.Advance(100 * time.Millisecond)
	if u.home.x.Peek() != "map" {
		t.Fatal("a drag folded the map up")
	}
	if v().dlon >= 0 || v().dlat <= 0 {
		t.Errorf("dragging right and down should show what is west and north: dlon %.1f dlat %.1f", v().dlon, v().dlat)
	}

	before := v()
	tt.Pinch(ui.Point{X: 400, Y: 300}, 2)
	tt.Advance(100 * time.Millisecond)
	if v().zoom < 1.9 || v().zoom > 2.1 {
		t.Errorf("pinching by 2 zoomed to %.2f", v().zoom)
	}
	tt.Wheel(ui.Point{X: 400, Y: 300}, 0, 200, false, 0)
	tt.Advance(100 * time.Millisecond)
	if v().zoom >= 2 {
		t.Errorf("the wheel turned toward the user should zoom out: %.2f", v().zoom)
	}
	if v() == before {
		t.Error("nothing changed")
	}
	shot(t, tt, "x-map-zoomed")

	tt.ClickAt(ui.Point{X: 400, Y: 300})
	tt.Advance(time.Second)
	if u.home.x.Peek() != "" {
		t.Error("a click on the map should fold it up")
	}
	if v() != (mapView{}) {
		t.Errorf("the view should reset once folded: %+v", v())
	}
	noUntracked(t, tt)
}

// On the expanded map, a node name too long for its route card ends in …
// inside the card, and the delay keeps one line at the card's right
// (#288: the name ran past the card and pushed "194 ms" onto two lines
// over its edge).
func TestMapCardLongName(t *testing.T) {
	const name = "新加坡 01 Hysteria2 IPv6 直连 · 家宽 · 0.5x 倍率 · 解锁 Netflix"
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) {
		for i := range s.Nodes {
			if s.Nodes[i].Display == "新加坡 01" {
				s.Nodes[i].Display = name
			}
		}
	})
	const w, h = 1060, 760
	// The map paints as what it shows changes: the trace keeps its last.
	var r, d ui.Rect
	var ok bool
	cardTrace = func(rid string, name, delay ui.Rect) {
		if rid == "media" {
			r, d, ok = name, delay, true
		}
	}
	defer func() { cardTrace = nil }()
	tt := ui.NewTester(u.view, w, h)
	u.home.x.Set("map")
	tt.Frame()
	tt.Advance(2 * time.Second)
	shot(t, tt, "x-map-long-name")
	// The cards are 270 wide, 18 from the right, with 10 of padding.
	right := float32(w - 18 - 10)
	if !ok {
		t.Fatalf("no card for the long name: %q", tt.Texts())
	}
	if r.X+r.W > right {
		t.Errorf("the name ends at %v, past the card's padding at %v", r.X+r.W, right)
	}
	if d.X+d.W > right || d.Y < r.Y-10 || d.Y > r.Y+r.H+10 {
		t.Errorf("the delay at %+v is not beside the name at %+v within the card", d, r)
	}
	if d.H > 24 {
		t.Errorf("the delay takes %v DIPs of height: it broke onto two lines", d.H)
	}
	noUntracked(t, tt)
}

// The world goes round: the land repeats east and west, and so do you,
// the routes and the places on it. A view panned a whole turn draws them
// where they were; however far it is dragged, the pan stays within half a
// turn; and zoomed out to the whole world in a wide window, each turn
// that shows draws them, every one on a land dot as the first is.
func TestMapGoesRound(t *testing.T) {
	u := fixtureUI()
	// The map paints as what it shows changes: the traces keep its last.
	var x, y, lx, ly float32
	var names []mapName
	var turns []float32
	youTrace = func(a, b, c, d float32) { x, y, lx, ly = a, b, c, d }
	mapTrace = func(_ ui.Rect, n []mapName) { names = slices.Clone(n) }
	turnsTrace = func(s []float32) { turns = slices.Clone(s) }
	defer func() { youTrace, mapTrace, turnsTrace = nil, nil, nil }()
	tt := ui.NewTester(u.view, 1060, 760)
	u.home.x.Set("map")
	tt.Frame()
	tt.Advance(2 * time.Second)
	v := u.hero.mapView.Peek
	x0, y0, names0 := x, y, names

	u.hero.mapMoved = true
	u.hero.mapView.Update(func(m mapView) mapView { m.dlon += 360; return m })
	tt.Frame()
	if abs32(x-x0) > .5 || abs32(y-y0) > .5 {
		t.Errorf("a whole turn east: you at %.1f,%.1f, were at %.1f,%.1f", x, y, x0, y0)
	}
	if len(names) != len(names0) {
		t.Errorf("a whole turn east: %d names, were %d", len(names), len(names0))
	}

	// Dragged far west, many turns' worth.
	for i := 0; i < 40; i++ {
		tt.Press(ui.Point{X: 200, Y: 300}, 0)
		for j := 1; j <= 5; j++ {
			tt.MoveTo(ui.Point{X: 200 + float32(j)*80, Y: 300})
		}
		tt.Release(ui.Point{X: 600, Y: 300})
		tt.Advance(16 * time.Millisecond)
		if v().dlon < -180 || v().dlon > 180 {
			t.Fatalf("drag %d: the pan is %.1f°, past half a turn", i, v().dlon)
		}
	}
	if len(turns) == 0 {
		t.Fatal("no turn drawn")
	}

	// The whole world, in a window wide enough to show more than a turn of
	// it: the map zooms out until its width is the world's.
	tt.Resize(2600, 700)
	tt.Advance(time.Second)
	for i := 0; i < 30; i++ {
		tt.Wheel(ui.Point{X: 1200, Y: 300}, 0, 400, false, 0)
		tt.Advance(16 * time.Millisecond)
	}
	// The routes dragged to the right edge: the turn west of them shows
	// at the left.
	tt.Press(ui.Point{X: 900, Y: 300}, 0)
	for j := 1; j <= 10; j++ {
		tt.MoveTo(ui.Point{X: 900 + float32(j)*100, Y: 300})
	}
	tt.Release(ui.Point{X: 1900, Y: 300})
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	if len(turns) < 2 {
		t.Errorf("zoomed out to the whole world, %d turn drawn: %v", len(turns), turns)
	}
	if x != lx || y != ly {
		t.Errorf("zoomed out: you at %.1f,%.1f but the land's dots go from %.1f,%.1f", x, y, lx, ly)
	}
	shot(t, tt, "x-map-round")
	noUntracked(t, tt)
}

// As the map zooms, you go with it smoothly: one of the land's dots stays
// under you rather than sliding past (they were laid out from 0°, 0°,
// half a world away, so each step shifted them up to a pitch around
// you), and where you are not known you stay put in the view rather than
// ease after it.
func TestMapZoomKeepsYou(t *testing.T) {
	for _, known := range []bool{true, false} {
		u := fixtureUI()
		if !known {
			u.editSnap(func(s *Snapshot) { s.You = nil })
		}
		// The map paints as what it shows changes: the trace keeps its last.
		var x, y, lx, ly float32
		youTrace = func(a, b, c, d float32) { x, y, lx, ly = a, b, c, d }
		tt := ui.NewTester(u.view, 1060, 760)
		u.home.x.Set("map")
		tt.Frame()
		tt.Advance(2 * time.Second)
		x0, y0 := x, y
		for i, s := range []float32{1.2, 1.2, 1.2, 1 / 1.2, 1 / 1.2} {
			tt.Pinch(ui.Point{X: 300, Y: 250}, s)
			tt.Advance(16 * time.Millisecond)
			if known && (x != lx || y != ly) {
				t.Errorf("step %d: you at %.1f,%.1f but the land's dots go from %.1f,%.1f", i, x, y, lx, ly)
			}
			if !known && (abs32(x-x0) > .01 || abs32(y-y0) > .01) {
				t.Errorf("step %d: you, not known, moved from %.1f,%.1f to %.1f,%.1f", i, x0, y0, x, y)
			}
		}
		youTrace = nil
		noUntracked(t, tt)
	}
}

// The names on the map cover neither one another nor a mark, 你 or the
// legend, and stay on it. An exit known only by its country is drawn at
// its main city, 美国 at 洛杉矶, which an exit there shares: one mark,
// both names. So do 香港 and 深圳, a few pixels apart, and two exits not
// located yet, which wait on one spot. A name beside the legend, or
// beside you in your own city, goes to another side of its mark.
func TestMapNamesKeepClear(t *testing.T) {
	onTablet(t)
	pl := func(cc, city string, lat, lon float64) *Place {
		return &Place{Country: cc, City: city, Lat: lat, Lon: lon}
	}
	hz, tokyo := pl("CN", "杭州", 30.27, 120.15), pl("JP", "东京", 35.68, 139.69)
	cases := []struct {
		name  string
		you   *Place
		exits []*Place // nil: not located yet; then "unknown"
		want  []string
	}{
		{"美国 at 洛杉矶", hz, []*Place{pl("HK", "香港", 22.32, 114.17), pl("US", "洛杉矶", 34.05, -118.24), pl("JP", "日本", 35.68, 139.69), pl("US", "美国", 34.05, -118.24)},
			[]string{"香港", "洛杉矶", "日本", "美国"}},
		{"香港 by 深圳", hz, []*Place{pl("HK", "香港", 22.32, 114.17), pl("CN", "深圳", 22.54, 114.06), tokyo}, []string{"香港", "深圳", "东京"}},
		{"not located", hz, []*Place{nil, nil, tokyo}, []string{"定位中…", "位置未知", "东京"}},
		{"by the legend", pl("SG", "新加坡", 1.35, 103.82), []*Place{pl("GB", "伦敦", 51.51, -0.13), pl("NZ", "奥克兰", -36.85, 174.76)}, []string{"伦敦", "奥克兰"}},
		{"you in its city", tokyo, []*Place{pl("JP", "日本", 35.68, 139.69), pl("HK", "香港", 22.32, 114.17)}, []string{"日本", "香港"}},
	}
	for _, k := range cases {
		for _, skin := range []string{"paper", "machine", "samaritan"} {
			for _, size := range [][2]float32{{1060, 760}, {1646, 1077}, {2400, 1300}} {
				u, dark := skinned(fixtureUI(), skin)
				u.editSnap(func(s *Snapshot) {
					s.You = &Located{Place: k.you, Source: "probe"}
					s.Exit = nil
					s.Nodes = nil
					for i, x := range k.exits {
						src := "name"
						if x == nil {
							src = []string{"locating", "unknown"}[i%2]
						}
						s.Nodes = append(s.Nodes, NodeView{Name: itoa(i), Display: itoa(i), Where: Located{Place: x, Source: src}})
					}
					// Nine routes, as many as fill the legend's right side.
					s.Routes = []RouteView{{ID: "default", Name: "其他流量", Direct: true}}
					for i, n := range []string{"Netflix", "Self", "V.PS-JP-Yutoo-AnyTLS", "AI", "Apple", "Duolingo", "Global-Media", "Download", "Meta"} {
						s.Routes = append(s.Routes, RouteView{ID: "r" + itoa(i), Name: n, Node: s.Nodes[i%len(s.Nodes)].Name, Share: .1})
					}
				})
				// The map paints as what it shows changes: the traces
				// keep its last.
				var box ui.Rect
				var names []mapName
				var rows []ui.Rect
				mapTrace = func(r ui.Rect, n []mapName) { box, names = r, slices.Clone(n) }
				legendTrace = func(r []ui.Rect) { rows = slices.Clone(r) }
				tt := ui.NewTesterWith(u.view, size[0], size[1], ui.TesterOptions{Dark: dark})
				tt.Advance(2 * time.Second)
				mapTrace, legendTrace = nil, nil
				at := fmt.Sprintf("%s, %s, %.0fx%.0f", k.name, skin, size[0], size[1])
				shot(t, tt, "map-names-"+strings.ReplaceAll(at, ", ", "-"))
				for _, w := range k.want {
					if !slices.ContainsFunc(names, func(n mapName) bool { return strings.Contains(n.text, w) }) {
						t.Errorf("%s: no %s among %+v", at, w, names)
					}
				}
				var legend []ui.Rect
				for _, b := range rows {
					if inside(b, box) {
						legend = append(legend, b)
					}
				}
				if len(legend) != 9 {
					t.Fatalf("%s: %d of the legend's 9 rows on the map", at, len(legend))
				}
				for i, n := range names {
					if n.label.X < box.X || n.label.X+n.label.W > box.X+box.W {
						t.Errorf("%s: %s at %+v leaves the map %+v", at, n.text, n.label, box)
					}
					for j, o := range names {
						if j > i && meets(n.label, o.label) {
							t.Errorf("%s: %s %+v covers %s %+v", at, n.text, n.label, o.text, o.label)
						}
						if j != i && meets(n.label, o.mark) {
							t.Errorf("%s: %s %+v covers the mark of %s %+v", at, n.text, n.label, o.text, o.mark)
						}
					}
					for _, l := range legend {
						if meets(n.label, l) {
							t.Errorf("%s: %s %+v covers the legend's %+v", at, n.text, n.label, l)
						}
					}
				}
				noUntracked(t, tt)
			}
		}
	}
}

// meets says whether a and b overlap by more than half a DIP each way.
func meets(a, b ui.Rect) bool {
	return min(a.X+a.W, b.X+b.W)-max(a.X, b.X) > .5 && min(a.Y+a.H, b.Y+b.H)-max(a.Y, b.Y) > .5
}

func inside(a, b ui.Rect) bool {
	return a.X >= b.X && a.Y >= b.Y && a.X+a.W <= b.X+b.W && a.Y+a.H <= b.Y+b.H
}

// Zooming keeps the place under the pointer where it is.
func TestMapZoomAt(t *testing.T) {
	fit := projection{lon0: 90, lon1: 150, lat0: -10, lat1: 50, span: .7}
	var v mapView
	v.pan(fit, 700, 500, 40, -30)
	where := func() (float64, float64) {
		pr := fit.view(v)
		fx, fy := 300/(700*.7), 200/500.0
		return pr.lon0 + fx*(pr.lon1-pr.lon0), pr.lat1 - fy*(pr.lat1-pr.lat0)
	}
	lon, lat := where()
	for _, s := range []float64{2, 1.5, .3, 4} {
		v.zoomAt(fit, 700, 500, 300, 200, s)
		if l2, a2 := where(); math.Abs(l2-lon) > 1e-6 || math.Abs(a2-lat) > 1e-6 {
			t.Fatalf("zooming by %v moved %.3f,%.3f to %.3f,%.3f", s, lon, lat, l2, a2)
		}
	}
}

// TestFitMapLeavesTheLegend: the places fit left of the legend on a
// cell's map, and left of the route cards on the expanded one, whatever
// the legend was.
func TestFitMapLeavesTheLegend(t *testing.T) {
	places := []*Place{{Lat: 30, Lon: 120}, {Lat: 35, Lon: 139}}
	box := ui.Rect{W: 800, H: 400}
	for _, c := range []struct {
		v       string
		legendW float32
		want    float32
	}{
		{"normal", 0, 1},
		{"normal", 200, (800 - 200 - 28) / 800.},
		{"normal", 300, 1}, // wider than a third: over the map
		{"expanded", 200, (800 - 300) / 800.},
	} {
		if _, span := fitMap(places, 120, c.v, box, c.legendW); span != c.want {
			t.Errorf("%s, legend %v: the places fit %v of the width, want %v", c.v, c.legendW, span, c.want)
		}
	}
}

// TestPaintEase: a value eased as the map paints heads for its newest
// target from where it is, jumps there when told, and keeps a curve of
// its own.
func TestPaintEase(t *testing.T) {
	var h heroUI
	pe := h.paintEase("k", 0)
	if h.paintEase("k", 10) != pe || !pe.pending || pe.next != 10 {
		t.Fatalf("a new target: %+v", *pe)
	}
	pe.jump(10)
	if pe.pending || pe.value(time.Now()) != 10 {
		t.Fatalf("jumped: %+v", *pe)
	}
	at := time.Unix(100, 0)
	pe.curve(ui.Linear, time.Second)
	pe.from, pe.to, pe.at0 = 0, 10, at
	if v := pe.value(at.Add(500 * time.Millisecond)); v != 5 {
		t.Errorf("half way on a linear second: %v", v)
	}
	if v := pe.value(at.Add(2 * time.Second)); v != 10 {
		t.Errorf("after its second: %v", v)
	}
}

// TestRegionMenus: the node picker's regions are menus with each region's
// nodes counted, 🇹🇼 (which the emoji font may not draw) among them: the
// range's 地区 in 自动最快, the list's filter in the others.
func TestRegionMenus(t *testing.T) {
	onTablet(t)
	for _, dark := range []bool{false, true} {
		u := fixtureUI()
		tw := &Place{Country: "TW", City: "台北", Flag: "🇹🇼", Lat: 25.03, Lon: 121.57}
		u.editSnap(func(s *Snapshot) {
			s.Settings = settings.Defaults.Clone()
			s.Nodes = append(s.Nodes, NodeView{Name: "台北 01​‹b", Display: "台北 01", Provider: "b", Type: "Trojan", Delay: 96, Tested: true, Where: Located{Place: tw, Source: "name"}})
		})
		tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: dark})
		u.home.open("routes", "ai")
		tt.Frame()
		tt.Advance(2 * time.Second)
		chooseScope(t, tt, "地区", "TW · 台湾")
		if m := menuOf(t, tt, "地区 TW"); !slices.Contains(m, "TW · 台湾") || !slices.Contains(m, "调整常用地区…") {
			t.Errorf("the range's regions: %q", m)
		}
		if q := u.policy("ai"); !slices.Equal(q.Regions, []string{"TW"}) {
			t.Errorf("range after choosing TW: %v", q.Regions)
		}

		u.setStrategy("ai", routes.ModeFixed)
		tt.Frame()
		tt.Advance(time.Second)
		chooseScope(t, tt, "地区", "🇹🇼 TW · 台湾")
		m := menuOf(t, tt, "地区 🇹🇼 TW")
		if !slices.Contains(m, "🇹🇼 TW · 台湾") || !slices.Contains(m, "未知") && !slices.Contains(m, "Unknown") {
			t.Errorf("the filter's regions: %q", m)
		}
		shot(t, tt, "region-menu"+map[bool]string{false: "", true: "-dark"}[dark])
		if u.home.region.Peek() != "TW" || !tt.HasText("🇹🇼 TW") || !tt.HasText("台北 01") || tt.HasText("香港 02") {
			t.Errorf("filtered to TW: region %q, %q", u.home.region, tt.Texts())
		}
		noUntracked(t, tt)
	}
}

// TestRouteCollapseTarget keeps the routes cell's × a real target, not
// just the glyph's few pixels, and Escape folding the cell from a group,
// as the list and the group show side by side.
func TestRouteCollapseTarget(t *testing.T) {
	onTablet(t)
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	u.home.open("routes", "ai")
	tt.Frame()
	tt.Advance(2 * time.Second)
	r, ok := tt.Find("收起")
	if !ok {
		t.Fatalf("no ×: %q", tt.Texts())
	}
	if r.W < 30 || r.H < 30 {
		t.Fatalf("× is %.0f×%.0f, want at least 30×30", r.W, r.H)
	}
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	shot(t, tt, "x-routes-ai-collapse-hover")
	tt.ClickAt(ui.Point{X: r.X + 3, Y: r.Y + r.H - 3}) // a corner, well off the glyph
	tt.Frame()
	if u.home.x.Peek() != "" || u.home.sub.Peek() != "" {
		t.Fatalf("after ×: x %q sub %q, want the board", u.home.x.Peek(), u.home.sub.Peek())
	}

	// Off every control: a tooltip under the pointer takes the first Escape.
	tt.MoveTo(ui.Point{X: 1040, Y: 740})
	tt.Advance(time.Second)
	u.home.open("routes", "ai")
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if u.home.x.Peek() != "" {
		t.Fatalf("Escape in a group left x %q", u.home.x.Peek())
	}
	noUntracked(t, tt)
}

// TestInactiveWindowFades: a window's primary button is the accent
// while the window has the user's input, a gray with ink on it while
// another window has it, and the accent again when it comes back.
func TestInactiveWindowFades(t *testing.T) {
	for _, dark := range []bool{false, true} {
		tt := ui.NewTesterWith(designUI().designView, 1180, 820, ui.TesterOptions{Dark: dark})
		suffix := map[bool]string{false: "", true: "-dark"}[dark]
		tt.Advance(time.Second)
		if err := tt.Click("按钮"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		r, ok := tt.Find("添加")
		if !ok {
			t.Fatalf("no 添加 button among %q", tt.Texts())
		}
		face := func() style.Color {
			img := tt.Image()
			s := float32(img.Bounds().Dx()) / 1180
			c := img.RGBAAt(int((r.X+5)*s), int((r.Y+r.H/2)*s))
			return style.RGBA(c.R, c.G, c.B, 1)
		}
		// The default skin's palette, which the window drew with.
		p := skinByID("paper").pal(dark)
		near := func(a, b style.Color) bool {
			d := func(x, y uint8) int { return max(int(x)-int(y), int(y)-int(x)) }
			return d(a.R, b.R)+d(a.G, b.G)+d(a.B, b.B) < 12
		}
		if c := face(); !near(c, p.accent) {
			t.Errorf("dark %v: active button %v, not the accent %v", dark, c, p.accent)
		}
		tt.SetWindowActive(false)
		gray := p.paper.Mix(p.ink, inactiveMix(p))
		if c := face(); !near(c, gray) {
			t.Errorf("dark %v: inactive button %v, not the gray %v", dark, c, gray)
		}
		shot(t, tt, "inactive"+suffix)
		tt.SetWindowActive(true)
		if c := face(); !near(c, p.accent) {
			t.Errorf("dark %v: button %v after coming back, not the accent %v", dark, c, p.accent)
		}
		noUntracked(t, tt)
	}
}

// TestHomeBackInPlace: coming back to 代理 from another tab, in a window
// that isn't the size the window opens at, the board is in place on its
// first frame. It used to be laid out for 1060×686 on that frame and then
// moved to the window's size: a blank strip at the bottom and a bounce
// (issue 68).
func TestHomeBackInPlace(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1061, 800)
	labels := []string{"换节点", "分组出口", "全部连接 →", "流量", "应用"}
	where := func() (out []ui.Rect) {
		t.Helper()
		for _, s := range labels {
			r, ok := tt.Find(s)
			if !ok {
				t.Fatalf("no %q: %q", s, tt.Texts())
			}
			out = append(out, r)
		}
		return out
	}
	tt.Frame()
	opened := where()
	tt.Advance(2 * time.Second)
	settled := where()
	if !slices.Equal(opened, settled) {
		t.Errorf("the board moved after the window opened:\n%v\n%v", opened, settled)
	}
	if low := settled[2]; low.Y < 800-736+500 {
		t.Fatalf("the board doesn't use the window's height: 全部连接 at %v", low)
	}
	u.page.Set("activity")
	tt.Frame()
	tt.Advance(time.Second)
	u.page.Set("home")
	tt.Frame()
	shot(t, tt, "home-back-first-frame")
	if back := where(); !slices.Equal(back, settled) {
		t.Errorf("back on 总控 the board is out of place on its first frame:\n%v\n%v", back, settled)
	}
	noUntracked(t, tt)
}

// The board's ways say where the picked one stands: in use, waiting for
// 接管, or both on, which the settings window set.
func TestBoardWayLine(t *testing.T) {
	onTablet(t)
	u := fixtureUI() // the system proxy in use
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	if !tt.HasText("生效中") {
		t.Errorf("system proxy: no 生效中: %q", tt.Texts())
	}
	u.editSnap(func(s *Snapshot) { s.Takeover.Tun = Entry{Wanted: true, Status: "on"} })
	tt.Frame()
	tt.Advance(time.Second)
	if !tt.HasText("两个都开着 · 在设置里改") {
		t.Errorf("both: %q", tt.Texts())
	}
	u.editSnap(func(s *Snapshot) {
		s.Takeover.Tun = Entry{Status: "install"}
		s.Takeover.On, s.State = false, StateOff
	})
	tt.Frame()
	tt.Advance(2 * time.Second)
	if !tt.HasText("接管后生效") {
		t.Errorf("not taken over: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// Each way's row says what it takes: TUN names an app that ignores the
// system proxy.
func TestTakeoverCardNamesAnAppThatIgnoresTheSystemProxy(t *testing.T) {
	u := fixtureUI()
	u.home.x.Set("takeover")
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(2 * time.Second)
	if !tt.HasText("所有应用，包括不认系统代理的，比如 EA App") || !tt.HasText("TUN") {
		t.Errorf("TUN's line in the card: %q", tt.Texts())
	}
	noUntracked(t, tt)
}
