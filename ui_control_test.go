package main

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

func boardTester(u *UI, w, h float32) *ui.Tester {
	tt := ui.NewTester(u.view, w, h)
	tt.Advance(time.Second)
	return tt
}

// TestControlBoardFills: 总控's cells fill the board at every size, open or
// not.
func TestControlBoardFills(t *testing.T) {
	for _, sz := range [][2]float32{{960, 660}, {1280, 800}, {1600, 1000}} {
		for _, x := range append([]string{""}, controlCells[1:]...) {
			u := fixtureUI()
			u.home.x.Set(x)
			tt := boardTester(u, sz[0], sz[1])
			l := u.home.layout()
			if l.ids != controlCells {
				t.Fatalf("cells %q", l.ids)
			}
			for i, a := range l.final {
				if a.W < 60 || a.H < 40 || a.X < 0 || a.Y < 0 || a.X+a.W > sz[0]+1 || a.Y+a.H > sz[1]+1 {
					t.Errorf("%v, %q open: %s at %v", sz, x, l.ids[i], a)
				}
				for j, b := range l.final[:i] {
					if overlap(a, b) > 1 {
						t.Errorf("%v, %q open: %s %v over %s %v", sz, x, l.ids[i], a, l.ids[j], b)
					}
				}
			}
			tt.Close()
		}
	}
}

// TestControlFocus: a press on a group in 分组出口's table shows only it on
// the board, and Escape everything again.
func TestControlFocus(t *testing.T) {
	u := fixtureUI()
	u.home.x.Set("groups")
	tt := boardTester(u, 1280, 800)
	defer tt.Close()
	if err := tt.Click("流媒体"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Key(0, ui.KeyEscape) // folds the cell
	tt.Advance(time.Second)
	if !tt.HasText("流媒体 的出口") || !tt.HasText("新加坡 01") {
		t.Errorf("the hero shows %q", tt.Texts())
	}
	if u.home.focus.Peek() != "media" || u.heroRoute() != "media" {
		t.Fatalf("focus %q, %v", u.home.focus.Peek(), tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if f := u.home.focus.Peek(); f != "" {
		t.Errorf("after Escape, focus %q", f)
	}
}

// TestControlModes: the global mode shows one headline and the fastest
// nodes; the direct mode no node, the map still there.
func TestControlModes(t *testing.T) {
	for mode, want := range map[string]struct{ has, not []string }{
		"rule":   {[]string{"分组出口", "其他流量的出口", "AI 服务", "模式", "接管"}, []string{"全部流量的出口", "延迟最低的节点"}},
		"global": {[]string{"全部流量的出口", "延迟最低的节点", "线路"}, []string{"分组出口", "AI 服务"}},
		"direct": {[]string{"线路", "切换到规则模式", "分组出口", "规则暂停，切换到规则模式后生效"}, []string{"AI 服务", "换节点"}},
	} {
		u := fixtureUI()
		u.editSnap(func(s *Snapshot) { s.Mode = mode })
		tt := boardTester(u, 1280, 800)
		for _, s := range want.has {
			if !tt.HasText(s) {
				t.Errorf("%s: no %q: %q", mode, s, tt.Texts())
			}
		}
		for _, s := range want.not {
			if tt.HasExactText(s) {
				t.Errorf("%s: has %q: %q", mode, s, tt.Texts())
			}
		}
		tt.Close()
	}
}

// TestDrawerStrategies: a strategy takes effect as it is pressed and leaves
// the drawer open; a node closes it and fixes the group on it, out of a
// direct connection too.
func TestDrawerStrategies(t *testing.T) {
	u := fixtureUI()
	tt := boardTester(u, 1280, 800)
	defer tt.Close()
	if err := tt.Click("洛杉矶 VPS"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !u.drawer.open.Peek() || u.drawer.rid.Peek() != "ai" || !tt.HasText("AI 服务 · 节点和策略") {
		t.Fatalf("open %v on %q: %q", u.drawer.open.Peek(), u.drawer.rid.Peek(), tt.Texts())
	}
	for _, c := range [][2]string{{"直接连接", "direct"}, {"跟随默认", "follow"}, {"自动最快", routes.ModeAuto}} {
		a, ok := tt.AccessByRole(ui.RoleRadio, c[0])
		if !ok {
			t.Fatalf("no card %s", c[0])
		}
		tt.ClickAt(ui.Point{X: a.Bounds.X + a.Bounds.W/2, Y: a.Bounds.Y + a.Bounds.H/2})
		tt.Advance(time.Second)
		if got := ui.Untrack(func() string { return u.drawerType("ai") }); got != c[1] || !u.drawer.open.Peek() {
			t.Errorf("%s: strategy %q, open %v", c[0], got, u.drawer.open.Peek())
		}
	}
	u.setDrawerType("ai", "direct")
	name := ""
	for _, n := range u.snap.Peek().Nodes {
		if n.Display == "东京 01" {
			name = n.Name
		}
	}
	u.pickDrawn("ai", name)
	tt.Advance(time.Second)
	q := u.policyNow("ai")
	if q.Direct || q.Follow || q.Mode != routes.ModeFixed || q.Fixed != name || u.drawer.open.Peek() {
		t.Errorf("picked %q: %+v, open %v", name, q, u.drawer.open.Peek())
	}
	noUntracked(t, tt)
}

// TestDrawerSearch: typing finds nodes, Enter takes the first, and no filter
// changes what the group chooses from.
func TestDrawerSearch(t *testing.T) {
	u := fixtureUI()
	tt := boardTester(u, 1280, 800)
	defer tt.Close()
	was := u.policyNow("ai")
	u.openDrawer("ai")
	tt.Advance(time.Second)
	tt.Type("东京")
	tt.Advance(time.Second)
	u.drawer.usable.Set(true)
	tt.Advance(time.Second)
	if rows := ui.Untrack(u.drawList); len(rows) != 1 || rows[0].n.Display != "东京 01" {
		t.Fatalf("found %+v", rows)
	}
	if q := u.policyNow("ai"); q.Mode != was.Mode || len(q.Regions) != len(was.Regions) {
		t.Errorf("the filters changed the strategy: %+v", q)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Advance(time.Second)
	if q := u.policyNow("ai"); q.Mode != routes.ModeFixed || u.drawer.open.Peek() {
		t.Errorf("Enter: %+v, open %v", q, u.drawer.open.Peek())
	}
}

// TestDrawerOrderGoesToRoutes: 顺序选择 with no order yet is made in 路由组.
func TestDrawerOrderGoesToRoutes(t *testing.T) {
	u := fixtureUI()
	tt := boardTester(u, 1280, 800)
	defer tt.Close()
	u.openDrawer("ai")
	tt.Advance(time.Second)
	u.setDrawerType("ai", routes.ModeOrder)
	tt.Advance(time.Second)
	if u.drawer.open.Peek() || u.page.Peek() != "routes" || u.cellSub().Peek() != "ai" {
		t.Errorf("open %v, on %q at %q", u.drawer.open.Peek(), u.page.Peek(), u.cellSub().Peek())
	}
}

// TestDrawerEscapeStepsBack: Escape leaves the test sites for the nodes,
// and then the drawer.
func TestDrawerEscapeStepsBack(t *testing.T) {
	u := fixtureUI()
	tt := boardTester(u, 1280, 800)
	defer tt.Close()
	u.openDrawer("ai")
	tt.Advance(time.Second)
	u.drawer.sub.Set("sites")
	tt.Advance(time.Second)
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if !u.drawer.open.Peek() || u.drawer.sub.Peek() != "" {
		t.Fatalf("first Escape: open %v, step %q", u.drawer.open.Peek(), u.drawer.sub.Peek())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if u.drawer.open.Peek() {
		t.Error("second Escape left it open")
	}
}

// TestDrawerLocked: a locked group can't go direct or follow, and one that
// goes direct can't be locked.
func TestDrawerLocked(t *testing.T) {
	u := fixtureUI()
	u.changeRouting(func(s *settings.Settings) { s.Routing.SetLocked("ai", true) }, nil)
	tt := boardTester(u, 1280, 800)
	defer tt.Close()
	u.openDrawer("ai")
	tt.Advance(time.Second)
	for _, name := range []string{"跟随默认", "直接连接"} {
		if a, ok := tt.AccessByRole(ui.RoleRadio, name); !ok || !a.Disabled {
			t.Errorf("%s: %+v %v", name, a, ok)
		}
	}
	if !tt.HasText("已锁定出口") {
		t.Errorf("no lock: %q", tt.Texts())
	}
}

// TestRoutesPausedAndBack: 路由组 says the rules are paused in the global
// mode, and leads back to 总控 with the group shown.
func TestRoutesPausedAndBack(t *testing.T) {
	u := fixtureUI()
	u.openRoutes("ai", "")
	tt := boardTester(u, 1280, 800)
	defer tt.Close()
	if tt.HasText("切换到规则模式") {
		t.Error("paused in the rules' mode")
	}
	u.editSnap(func(s *Snapshot) { s.Mode = "global" })
	tt.Advance(time.Second)
	if !tt.HasText("切换到规则模式") {
		t.Errorf("nothing says the rules are paused: %q", tt.Texts())
	}
	u.editSnap(func(s *Snapshot) { s.Mode = "rule" })
	tt.Advance(time.Second)
	if err := tt.Click("在总控中查看 →"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if u.page.Peek() != "home" || u.home.focus.Peek() != "ai" {
		t.Errorf("on %q, showing %q", u.page.Peek(), u.home.focus.Peek())
	}
}

// onTablet has the test's windows be a tablet's, beside the rail, whose
// board keeps 分组策略 and its groups' details in a cell, as a computer's
// had before 总控.
func onTablet(t *testing.T) {
	was := railTest
	railTest = true
	t.Cleanup(func() { railTest = was })
}

// TestControlCellsKeepAll: 接管 and 模式 open have between them all that one
// cell had: the ways, sharing, the developer tools and the sources they
// download from; the modes and what always connects directly.
func TestControlCellsKeepAll(t *testing.T) {
	for id, want := range map[string][]string{
		"takeover": {"系统代理", "TUN", "本地端口", "局域网共享", "局域网", "开发工具"},
		"mode":     {"规则", "全局", "直连", "始终直连", "自动放行开发者网络"},
	} {
		u := fixtureUI()
		u.home.x.Set(id)
		tt := boardTester(u, 1280, 3000)
		for _, s := range want {
			if !tt.HasText(s) {
				t.Errorf("%s: no %q: %q", id, s, tt.Texts())
			}
		}
		shot(t, tt, "control-"+id+"-all")
		noUntracked(t, tt)
		tt.Close()
	}
}

// TestControlGroupsRow: a group's row opens the drawer, and the groups that
// choose no node, and 其他流量, which the hero shows, have none.
func TestControlGroupsRow(t *testing.T) {
	u := fixtureUI()
	tt := boardTester(u, 1060, 760)
	defer tt.Close()
	items := ui.Untrack(func() []routeRowItem { return u.exitItems(palOf("paper", false), 280, 9, false) })
	var ids []string
	for _, it := range items {
		ids = append(ids, it.rid)
	}
	if !slices.Equal(ids, []string{"ai", "media", "dev"}) {
		t.Errorf("rows %q", ids)
	}
	if err := tt.Click("新加坡 01"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !u.drawer.open.Peek() || u.drawer.rid.Peek() != "media" {
		t.Errorf("drawer %v on %q", u.drawer.open.Peek(), u.drawer.rid.Peek())
	}
}

// TestControlGroupsDownFirst: with more groups than rows, one that does not
// work is never among those left out.
func TestControlGroupsDownFirst(t *testing.T) {
	u := fixtureUI()
	u.snap.Update(func(s *Snapshot) {
		s.Routes = slices.Clone(s.Routes)
		for i := range 6 {
			r := s.Routes[1]
			r.ID, r.Name = "extra"+itoa(i), "分组 "+itoa(i)
			if i == 5 {
				r.Locked, r.Refused = true, true
			}
			s.Routes = append(s.Routes, r)
		}
	})
	tt := boardTester(u, 1060, 760)
	defer tt.Close()
	if !tt.HasText("分组 5") || !tt.HasText("还有 6 个分组") {
		t.Errorf("%q", tt.Texts())
	}
	if err := tt.Click("还有 6 个分组"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if x := u.home.x.Peek(); x != "groups" {
		t.Errorf("opened %q", x)
	}
}

// TestControlHeroGroup: 当前出口 opens into the groups it can show. A press
// on one shows it, and puts the cell back; the button beside it opens the
// drawer on it, the cell staying open. Where the mode leaves no group to
// choose, a press opens the drawer.
func TestControlHeroGroup(t *testing.T) {
	u := fixtureUI()
	tt := boardTester(u, 1060, 760)
	defer tt.Close()
	u.openCell("hero")
	tt.Advance(time.Second)
	if u.home.x.Peek() != "hero" || u.drawer.open.Peek() {
		t.Fatalf("x %q, drawer %v", u.home.x.Peek(), u.drawer.open.Peek())
	}
	if n, ok := tt.AccessByRole(ui.RoleRadio, "其他流量"); !ok || !n.Checked {
		t.Errorf("其他流量 is not the one shown: %+v", n)
	}
	n, ok := tt.AccessByRole(ui.RoleRadio, "AI 服务")
	if !ok {
		t.Fatalf("no AI 服务 among %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: n.Bounds.X + 20, Y: n.Bounds.Y + n.Bounds.H/2})
	tt.Advance(time.Second)
	if u.home.x.Peek() != "" || u.heroRoute() != "ai" || u.drawer.open.Peek() {
		t.Errorf("x %q, showing %q, drawer %v", u.home.x.Peek(), u.heroRoute(), u.drawer.open.Peek())
	}
	u.openCell("hero")
	tt.Advance(time.Second)
	if err := tt.Click("换节点"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if u.home.x.Peek() != "hero" || !u.drawer.open.Peek() || u.drawer.rid.Peek() != routes.Default || u.heroRoute() != "ai" {
		t.Errorf("x %q, drawer %v on %q, showing %q", u.home.x.Peek(), u.drawer.open.Peek(), u.drawer.rid.Peek(), u.heroRoute())
	}
	u.drawer.open.Set(false)
	u.editSnap(func(s *Snapshot) { s.Mode = "global" })
	tt.Advance(time.Second)
	if x := u.home.x.Peek(); x != "" {
		t.Errorf("%q stays open in the global mode", x)
	}
	u.openCell("hero")
	tt.Advance(time.Second)
	if u.home.x.Peek() != "" || !u.drawer.open.Peek() {
		t.Errorf("global: x %q, drawer %v", u.home.x.Peek(), u.drawer.open.Peek())
	}
}

// TestControlLockedOff: with the takeover off, the board says which locked
// groups are cut off.
func TestControlLockedOff(t *testing.T) {
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Takeover.On, s.State = false, StateOff })
	setRoute(u, "ai", func(r *RouteView) { r.Locked, r.Refused = true, true })
	tt := boardTester(u, 1280, 800)
	defer tt.Close()
	if !hasTextPart(tt, "已锁定出口的「AI 服务」现在断开") {
		t.Errorf("%q", tt.Texts())
	}
	if _, ok := tt.Find(refusedSay()); !ok {
		t.Errorf("no mark on the group: %q", tt.Texts())
	}
}

// TestControlTableNamesNodes: however narrow the window, the open table
// has room for the nodes' names.
func TestControlTableNamesNodes(t *testing.T) {
	for _, w := range []float32{960, 1060, 1280} {
		u := fixtureUI()
		u.home.x.Set("groups")
		tt := boardTester(u, w, 660)
		if r, ok := tt.Find("洛杉矶 VPS"); !ok || r.W < 60 {
			t.Errorf("%v: the node's name is %+v", w, r)
		}
		shot(t, tt, "control-table-"+itoa(int(w)))
		tt.Close()
	}
}

// TestControlMapLegendCounts: with more groups than the map's legend has
// room for, it says how many more there are, and none is cut through.
func TestControlMapLegendCounts(t *testing.T) {
	u := fixtureUI()
	u.snap.Update(func(s *Snapshot) {
		s.Routes = slices.Clone(s.Routes)
		for i := range 12 {
			r := s.Routes[1]
			r.ID, r.Name = "extra"+itoa(i), "分组 "+itoa(i)
			s.Routes = append(s.Routes, r)
		}
	})
	tt := boardTester(u, 1060, 760)
	defer tt.Close()
	shot(t, tt, "control-legend")
	if !regexp.MustCompile(`(^|\n)\+\d+($|\n)`).MatchString(strings.Join(tt.Texts(), "\n")) {
		t.Errorf("the legend does not count the rest: %v", tt.Texts())
	}
}

// TestControlLockedWithoutNodes: a locked group with no node is refused, and
// its row does not say it goes direct.
func TestControlLockedWithoutNodes(t *testing.T) {
	u := fixtureUI()
	u.snap.Update(func(s *Snapshot) {
		s.Nodes = nil
		s.Routes = slices.Clone(s.Routes)
		for i := range s.Routes {
			if r := &s.Routes[i]; r.ID == "ai" {
				r.Locked, r.Node, r.Broken = true, "", "all"
			}
		}
	})
	tt := boardTester(u, 1060, 760)
	defer tt.Close()
	if !tt.HasText("没有可用节点") || !tt.HasText("还没有节点，流量正在直连") {
		t.Errorf("says %v", tt.Texts())
	}
}

// TestControlImportedChoosing: under an imported config the board tells the
// groups chosen in by hand from those the core chooses in.
func TestControlImportedChoosing(t *testing.T) {
	u := importedFixture(t)
	for rid, want := range map[string]string{"g1": "选定", "default": "自动"} {
		if got := u.policyShort(u.route(rid)); got != want {
			t.Errorf("%s is %q, want %q", rid, got, want)
		}
	}
	u.openDrawer("default")
	tt := boardTester(u, 1060, 760)
	defer tt.Close()
	if tt.HasText("导入的配置：只能选择该分组的成员") || !tt.HasText("查看此分组 →") {
		t.Errorf("a group the core chooses in: %v", tt.Texts())
	}
	u.openDrawer("g1")
	tt.Advance(time.Second)
	if !tt.HasText("导入的配置：只能选择该分组的成员") {
		t.Errorf("a group chosen in by hand: %v", tt.Texts())
	}
}

// TestDrawerUndo: a node or a strategy chosen in the drawer can be taken
// back, to what the group had, and what else was set of it stays.
func TestDrawerUndo(t *testing.T) {
	u := fixtureUI()
	tt := boardTester(u, 1280, 800)
	defer tt.Close()
	was := u.policyNow("ai")
	node := u.snap.Peek().Nodes[0].Name
	for what, choose := range map[string]func(){
		"a node":     func() { u.openDrawer("ai"); tt.Advance(time.Second); u.pickDrawn("ai", node) },
		"a strategy": func() { u.setDrawerType("ai", "direct") },
	} {
		choose()
		tt.Advance(time.Second)
		if q := u.policyNow("ai"); q.Mode == was.Mode && q.Direct == was.Direct {
			t.Fatalf("%s was not chosen: %+v", what, q)
		}
		shot(t, tt, "drawer-undo")
		u.changePolicy("ai", func(q *routes.Policy) { q.Regions = []string{"JP"} })
		if err := tt.Click("撤销"); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		tt.Advance(time.Second)
		if q := u.policyNow("ai"); q.Mode != was.Mode || q.Direct != was.Direct || q.Follow != was.Follow || q.Fixed != was.Fixed || len(q.Regions) != 1 {
			t.Errorf("%s taken back: %+v, had %+v", what, q, was)
		}
	}
	noUntracked(t, tt)
}

// 总控's map strip is wide enough to show the world more than once; it still
// names you, and each exit, once.
func TestControlMapStripNamesOnce(t *testing.T) {
	var turns []float32
	turnsTrace = func(s []float32) { turns = slices.Clone(s) }
	defer func() { turnsTrace = nil }()
	for _, on := range []bool{true, false} {
		u := fixtureUI()
		if !on {
			u.editSnap(func(s *Snapshot) { s.Takeover.On, s.State = false, StateOff })
		}
		tt := ui.NewTester(u.view, 1600, 760)
		for _, cell := range []string{"", "groups", "mode", "takeover", "traffic", "apps", "events"} {
			u.home.open(cell, "")
			tt.Advance(2 * time.Second)
			if len(turns) != 1 {
				t.Errorf("taken over %v, %q open: the map names its places %d times", on, cell, len(turns))
			}
		}
		tt.Close()
	}
}
