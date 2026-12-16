package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/routes"
)

// TestBoardReadingOrder: the board reads 主控 top left beside the map,
// 开发者配置 under it beside 路由组, and 流量 with 连接 along the bottom
// right, at the desktop's sizes; and the kicker of a cell starts where its
// rows do (paneX), not two DIPs off.
func TestBoardReadingOrder(t *testing.T) {
	for _, sz := range [][2]int{{960, 660}, {1060, 760}, {1440, 900}} {
		u := fixtureUI()
		tt := ui.NewTester(u.view, float32(sz[0]), float32(sz[1]))
		actPhoneSettle(tt)
		cols, rows := u.tracks("")
		bx := boxes(cols, rows, float32(sz[0]), float32(sz[1]))
		hero, mp, tk, rt, tr, ap := bx["hero"], bx["map"], bx["takeover"], bx["routes"], bx["traffic"], bx["apps"]
		switch {
		case hero.X != 0 || hero.Y != 0:
			t.Errorf("%v: 主控 not top left: %v", sz, hero)
		case mp.X <= hero.X || mp.Y != hero.Y:
			t.Errorf("%v: map not beside 主控: %v %v", sz, mp, hero)
		case tk.X != 0 || tk.Y <= hero.Y:
			t.Errorf("%v: 开发者配置 not under 主控: %v", sz, tk)
		case rt.Y != tk.Y || rt.X <= tk.X:
			t.Errorf("%v: 路由组 not beside 开发者配置: %v %v", sz, rt, tk)
		case tr.Y <= rt.Y || ap.X <= tr.X:
			t.Errorf("%v: 流量 and 连接 not along the bottom: %v %v", sz, tr, ap)
		}
		k, ok := tt.Find("模式与接管")
		r, ok2 := tt.Find("系统代理")
		if ok && ok2 && abs32(k.X-r.X) > 1 {
			t.Errorf("%v: 模式与接管's kicker at x %v, its rows at %v", sz, k.X, r.X)
		}
	}
}

// TestShortBoardHeroWhole: on a phone on its side (the rail's board, as
// short as 335), 主控 shows its exit and the exit's delay inside the cell,
// not cut off under the node's line; the state line keeps "正在接管"
// whole; and 路由组 still lists every group.
func TestShortBoardHeroWhole(t *testing.T) {
	railTest = true
	defer func() { railTest = false }()
	u := fixtureUI()
	for _, h := range []int{363, 335} {
		tt := ui.NewTester(u.view, 792, float32(h))
		tt.SetInsets(0, 48, 0, 32)
		actPhoneSettle(tt)
		shot(t, tt, "short-board-hero")
		ex, _ := u.exitNode()
		d, ok := tt.Find(fmtDelay(ex))
		if !ok {
			t.Fatalf("%d: no %q on the short board: %q", h, fmtDelay(ex), tt.Texts())
		}
		// 主控 ends where 开发者配置 begins, under it.
		if k, ok := tt.Find("模式与接管"); ok && d.Y+d.H > k.Y-8 {
			t.Errorf("%d: the delay at %v runs into 开发者配置 at %v", h, d, k)
		}
		if !tt.HasText("正在接管 ·") {
			t.Errorf("%d: the state line cut 正在接管: %q", h, tt.Texts())
		}
		for _, r := range u.snap.Peek().Routes {
			if _, ok := tt.Find(r.Name); !ok {
				t.Errorf("%d: route group %q not on the short board", h, r.Name)
			}
		}
	}
}

// TestTVHomeRemote: on a TV's home, down from the takeover lands on the
// mode in use and down again on the groups; the groups' heading counts
// them when a row can't show them all, as the rows past the first are
// under the screen's edge.
func TestTVHomeRemote(t *testing.T) {
	asTV(t)
	tvRemote.Store(true)
	t.Cleanup(func() { tvRemote.Store(false) })
	u := fixtureUI()
	tt := ui.NewTester(u.view, 960, 540)
	tt.Advance(time.Second)
	got := tvWalk(tt, ui.KeyDown, ui.KeyDown)
	if got[0] != "规则" {
		t.Fatalf("down from the takeover on %q, want 规则", got[0])
	}
	in := false
	for _, r := range u.phoneGroupsShown() {
		in = in || strings.HasPrefix(got[1], r.Name)
	}
	if !in {
		t.Fatalf("down from the modes on %q, not a group", got[1])
	}
	if n := len(u.phoneGroupsShown()); n > tvGroupsPerRow && !tt.HasText(fmt.Sprintf("分组 · %d", n)) {
		t.Errorf("the groups' heading doesn't count %d: %q", n, tt.Texts())
	}
	noUntracked(t, tt)
}

// TestPhoneOneTakeoverSwitch: the phone's home follows the board: 接管 is
// the one switch, and under it the way, picked rather than switched (on a
// computer's phone-wide window 系统代理 or TUN; on Android TUN alone, the
// VPN, which 接管's switch turns on), so TUN has no switch of its own.
func TestPhoneOneTakeoverSwitch(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.view, phoneW, phoneH)
	tt.SetInsets(32, 0, 16, 0)
	actPhoneSettle(tt)
	shot(t, tt, "phone-one-switch")
	// The way picker under 接管 (the old home had a TUN switch there and
	// no 系统代理).
	sw, ok := tt.Find("接管")
	way, ok2 := tt.Find("系统代理")
	if !ok || !ok2 || way.Y <= sw.Y {
		t.Fatalf("no way picked under 接管: 接管 %v, 系统代理 %v: %q", sw, way, tt.Texts())
	}
	if tt.HasText("使用 TUN") {
		t.Error("TUN still has a switch of its own on the phone's home")
	}
	// Picking TUN doesn't open anything or leave the home.
	if err := tt.Click("TUN"); err != nil {
		t.Fatal(err)
	}
	actPhoneSettle(tt)
	if u.page.Peek() != "home" || u.home.x.Peek() != "" {
		t.Errorf("picking TUN went to %q / %q", u.page.Peek(), u.home.x.Peek())
	}
	noUntracked(t, tt)
}

// TestPadUprightCells: a board just wide enough for two columns (a tablet
// whose page beside the rail is a little over columnBoard) gives 流量 and
// 连接 under 260 DIPs each. 连接's lines keep their words
// inside the cell (an app's name clear of its rate, an event cut with an
// ellipsis at the cell's edge) and its foot's 暂停 clear of 完整日志, with
// the count, which the open cell has, left out.
func TestPadUprightCells(t *testing.T) {
	railTest = true
	defer func() { railTest = false }()
	u := fixtureUI()
	const W = 790
	tt := ui.NewTester(u.view, W, 1000)
	tt.SetInsets(30, 0, 16, 0)
	actPhoneSettle(tt)
	shot(t, tt, "pad-upright-board")
	if u.home.layout().column {
		t.Fatal("a column at 790 wide: not the narrow cells' case")
	}
	pause, ok := tt.Find("暂停")
	log, ok2 := tt.Find("完整日志 →")
	if !ok || !ok2 {
		t.Fatalf("no foot: %q", tt.Texts())
	}
	if pause.X+pause.W > log.X {
		t.Errorf("暂停 %v runs into 完整日志 %v", pause, log)
	}
	if log.X+log.W > W {
		t.Errorf("完整日志 off the screen: %v", log)
	}
	for _, s := range tt.Texts() {
		if strings.Contains(s, "个连接 · ") {
			t.Errorf("the foot still has its count: %q", s)
		}
	}
	for _, a := range u.tick.Peek().Apps {
		n, ok := tt.Find(a.App)
		if !ok {
			continue
		}
		r, ok := tt.Find(fmtRate(a.Down))
		if ok && abs32(r.Y-n.Y) < 4 && n.X+n.W > r.X {
			t.Errorf("%s %v runs into its rate %v", a.App, n, r)
		}
	}
	for _, ev := range u.events() {
		if e, ok := tt.Find(ev.Text); ok && e.X+e.W > W {
			t.Errorf("event %q runs past the screen: %v", ev.Text, e)
		}
	}
	noUntracked(t, tt)
}

// TestSetupUpright: a tablet held upright has no room for the art beside
// the first step: the steps take the width, and 添加 is on the screen at
// the paste box's right, not under the art.
func TestSetupUpright(t *testing.T) {
	railTest = true
	defer func() { railTest = false }()
	for _, sz := range [][2]int{{640, 960}, {960, 640}} {
		u := setupFixture(t)
		tt := ui.NewTester(u.view, float32(sz[0]), float32(sz[1]))
		tt.SetInsets(30, 0, 16, 0)
		actPhoneSettle(tt)
		shot(t, tt, fmt.Sprintf("setup-%dx%d", sz[0], sz[1]))
		add, ok := tt.Find("添加")
		if !ok {
			t.Fatalf("%v: no 添加: %q", sz, tt.Texts())
		}
		if add.X+add.W > float32(sz[0]) {
			t.Errorf("%v: 添加 off the screen: %v", sz, add)
		}
		// Upright, the box spans the width; on its side, the art's 44%
		// stays on the right of 添加.
		if sz[0] < sz[1] && add.X+add.W < float32(sz[0])*.75 {
			t.Errorf("%v: 添加 at %v: the steps still share the width with the art", sz, add)
		}
		if sz[0] > sz[1] && add.X+add.W > float32(sz[0])*.56 {
			t.Errorf("%v: 添加 at %v runs under the art", sz, add)
		}
	}
}

// TestPadUprightColumn: on a tablet held upright the board is one column
// that scrolls, 主控 first, then the map, 开发者配置, 路由组, 流量 and
// 连接, each the page's width; a cell opens over the page where it is
// scrolled to and shuts back there. On its side, and on the desktop, the
// board is as it was.
func TestPadUprightColumn(t *testing.T) {
	railTest = true
	defer func() { railTest = false }()
	u := fixtureUI()
	tt := ui.NewTester(u.view, 640, 960)
	tt.SetInsets(30, 0, 16, 0)
	actPhoneSettle(tt)
	if !u.home.layout().column {
		t.Fatal("no column at 640×960")
	}
	bx, total := u.columnBoxes(560)
	var y float32 = -1
	for _, id := range columnOrder {
		if bx[id].Y <= y || bx[id].W != 560 {
			t.Errorf("%s at %v, after %v", id, bx[id], y)
		}
		y = bx[id].Y
	}
	if total <= 960 {
		t.Errorf("the column is %v tall: nothing to scroll", total)
	}
	// 主控's lines whole at the page's width.
	for _, s := range []string{"正在接管 ·", "开发者配置", "系统代理"} {
		if !tt.HasText(s) {
			t.Errorf("no %q at the top: %q", s, tt.Texts())
		}
	}
	// Down to the end: 连接's foot is on the page.
	u.home.colScroll.ScrollTo(0, 1e6)
	actPhoneSettle(tt)
	if f, ok := tt.Find("完整日志 →"); !ok || f.Y+f.H > 960 || f.X+f.W > 640 {
		t.Errorf("连接's foot not on the page at the end: %v %v", f, ok)
	}
	at := u.home.colScroll.Y()
	if at <= 0 {
		t.Fatalf("the column didn't scroll: %v", at)
	}
	// The map opens over the page and shuts back where it was.
	u.home.open("map", "")
	actPhoneSettle(tt)
	if u.home.colScroll.Y() != at {
		t.Errorf("opening the map scrolled the page: %v, was %v", u.home.colScroll.Y(), at)
	}
	if !tt.HasText("洛杉矶") {
		t.Errorf("the open map shows no places: %q", tt.Texts())
	}
	u.home.fold()
	actPhoneSettle(tt)
	if u.home.colScroll.Y() != at {
		t.Errorf("shutting the map moved the page: %v, was %v", u.home.colScroll.Y(), at)
	}
	for _, sz := range [][2]int{{960, 640}, {960, 660}, {1440, 900}} {
		tt := ui.NewTester(u.view, float32(sz[0]), float32(sz[1]))
		actPhoneSettle(tt)
		if u.home.layout().column {
			t.Errorf("%v: a column", sz)
		}
	}
	noUntracked(t, tt)
}

// The dialog lists a route's targets, the first as the main one.
func TestTargetsDialog(t *testing.T) {
	u := fixtureUI()
	r := RouteView{ID: "media", Name: "流媒体", Main: routes.Target{Name: "YouTube", URL: "https://www.youtube.com/generate_204"},
		Targets: routes.DefaultTargets("media"), Sites: []SiteDelay{{Name: "Netflix", URL: "https://www.netflix.com", Delay: 321, Tested: true}}}
	u.editSnap(func(s *Snapshot) { s.Routes = []RouteView{r} })
	u.home.targetsOpen.Set(true)
	tt := ui.NewTesterWith(func() { u.targetsDialog(palette(), r.ID) }, 800, 600, ui.TesterOptions{})
	tt.Advance(time.Second)
	shot(t, tt, "home-targets-dialog")
	for _, want := range []string{"YouTube", "Netflix", "主目标", "设为主目标", "恢复默认"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	noUntracked(t, tt)
}
