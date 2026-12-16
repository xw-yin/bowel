package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// chooseIn opens the dropdown showing button and chooses its item.
func chooseIn(t *testing.T, tt *ui.Tester, button, item string) {
	t.Helper()
	if err := tt.Click(button); err != nil {
		t.Fatalf("no dropdown %q: %v: %q", button, err, tt.Texts())
	}
	tt.Advance(300 * time.Millisecond)
	if err := tt.ChooseMenuItem(item); err != nil {
		t.Fatalf("%q: %v: %q", button, err, tt.Menu())
	}
	tt.Advance(time.Second)
}

// startPicking opens 自动最快's 节点 dropdown, showing value, and starts
// picking nodes in the list. With no node picked it isn't a chip yet,
// and ＋ 筛选 has it.
func startPicking(t *testing.T, tt *ui.Tester, value string) {
	t.Helper()
	if value == "全部" {
		chooseScope(t, tt, "节点", "在列表里挑选…")
		return
	}
	chooseIn(t, tt, "节点 "+value, "在列表里挑选…")
}

// chooseScope chooses item in the node list's filter field, through
// ＋ 筛选, where a filter that isn't set is.
func chooseScope(t *testing.T, tt *ui.Tester, field, item string) {
	t.Helper()
	if err := tt.Click("＋ 筛选"); err != nil {
		t.Fatalf("no ＋ 筛选: %v: %q", err, tt.Texts())
	}
	tt.Advance(300 * time.Millisecond)
	if err := tt.ChooseMenuItem(field, item); err != nil {
		t.Fatalf("%s › %s: %v: %q", field, item, err, tt.Menu())
	}
	tt.Advance(time.Second)
}

// routesXFixture is the board with the routes cell expanded on group sub.
func routesXFixture(t *testing.T, sub string) (*UI, *ui.Tester) {
	u := windowFixture(t)
	u.snap.Update(func(s *Snapshot) { s.Settings = settings.Defaults.Clone() })
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	u.cellX().Set("routes")
	u.cellSub().Set(sub)
	tt.Frame()
	tt.Advance(2 * time.Second)
	return u, tt
}

func TestRoutesXShots(t *testing.T) {
	for _, sub := range []string{"", "ai", "media", "direct", "default"} {
		_, tt := routesXFixture(t, sub)
		shot(t, tt, "routesx-"+sub)
	}
}

func TestRoutesXShotsMore(t *testing.T) {
	onTablet(t)
	u, tt := routesXFixture(t, "ai")
	if err := tt.Click("规则"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Advance(time.Second)
	shot(t, tt, "routesx-ai-rules")
	u.cellTab().Set("")
	tt.Frame()
	if err := tt.Click("＋ 筛选"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Advance(time.Second)
	t.Logf("menu %q", tt.Menu())
	shot(t, tt, "routesx-ai-regions")
}

// TestRoutesXOpensFirst: the cell opened on no group shows the first in
// the order beside the list, so the detail is never empty; choosing one
// in the list opens it there.
func TestRoutesXOpensFirst(t *testing.T) {
	onTablet(t)
	u, tt := routesXFixture(t, "")
	first := u.shownSettings().Routing.GroupOrder()[0]
	// The first the list shows is 拦截 (其他流量, listed last, comes first in
	// the order), which says it has no node.
	if !hasTextPart(tt, "命中这里规则的连接会被拒绝") || !tt.HasText("出口") {
		t.Fatalf("no group open: %q", tt.Texts())
	}
	if u.cellSub().Peek() != "" {
		t.Errorf("opening chose %q for the user", u.cellSub().Peek())
	}
	if first == "" {
		t.Fatal("no groups")
	}
	for _, want := range []string{"以上规则都没命中", "＋ 新建路由组"} {
		if !hasTextPart(tt, want) {
			t.Errorf("the list lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click(u.route("media").Name); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if u.cellSub().Peek() != "media" || !hasTextPart(tt, "约占今日 52%") {
		t.Errorf("clicking 流媒体 opened %q: %q", u.cellSub().Peek(), tt.Texts())
	}
}

// TestRoutesXHead: the detail's header is the group's title, with × at
// its end after 更多 (no place in the order above it); scrolled down,
// the title folds away and × goes to the tabs' end, and scrolled up again
// it comes back.
func TestRoutesXHead(t *testing.T) {
	onTablet(t)
	u, tt := routesXFixture(t, "ai")
	tt.Resize(1060, 600) // short enough for its nodes to scroll
	tt.Advance(time.Second)
	if hasTextPart(tt, "个匹配") || tt.HasText("提前匹配") || tt.HasText("推后匹配") {
		t.Errorf("the place in the order still shows: %q", tt.Texts())
	}
	del, ok := tt.AccessByRole(ui.RoleMenuButton, "更多")
	if !ok {
		t.Fatalf("no 更多: %q", tt.Texts())
	}
	x, ok := tt.AccessByRole(ui.RoleButton, "收起")
	if !ok {
		t.Fatalf("no ×: %q", tt.Texts())
	}
	if x.Bounds.X < del.Bounds.X+del.Bounds.W || abs32(x.Bounds.Y+x.Bounds.H/2-(del.Bounds.Y+del.Bounds.H/2)) > 2 {
		t.Errorf("× %v isn't after 更多 %v", x.Bounds, del.Bounds)
	}
	tab, _ := tt.AccessByRole(ui.RoleButton, "规则")
	topWas := tab.Bounds.Y
	shot(t, tt, "routesx-head")

	// Down: the title folds, the tabs move up, × is at their end.
	row, ok := tt.Find("香港 02")
	if !ok {
		t.Fatalf("no nodes: %q", tt.Texts())
	}
	body := ui.Point{X: row.X, Y: row.Y}
	// The title goes first, as far as it is scrolled: the node under the
	// tabs moves with them, and the body isn't scrolled.
	gap := func() float32 {
		r, ok := tt.Find("香港 02")
		if !ok {
			t.Fatalf("no nodes: %q", tt.Texts())
		}
		tab, _ := tt.AccessByRole(ui.RoleButton, "规则")
		return r.Y - tab.Bounds.Y
	}
	was := gap()
	for i := 0; i < 40 && topWas-func() float32 { b, _ := tt.AccessByRole(ui.RoleButton, "规则"); return b.Bounds.Y }() < 1; i++ {
		tt.Scroll(body, 0, 4)
	}
	if y := u.routes.dsc.Peek().Y(); y != 0 {
		t.Fatalf("the body scrolled by %v as the title began to fold", y)
	}
	tt.Scroll(body, 0, 12)
	tt.Advance(time.Second) // it goes on by itself
	if y, g := u.routes.dsc.Peek().Y(), gap(); y != 0 || abs32(g-was) > 1 {
		t.Fatalf("the body moved under the tabs while the title folded: scrolled %v, gap %v, was %v", y, g, was)
	}
	tt.Scroll(body, 0, 80)
	tt.Advance(time.Second)
	if u.routes.dsc.Peek().Y() <= 0 {
		t.Fatalf("the body didn't scroll: %+v", u.routes.dsc.Peek())
	}
	tab, _ = tt.AccessByRole(ui.RoleButton, "规则")
	if tab.Bounds.Y > topWas-20 {
		t.Errorf("the title didn't fold: tabs at %v, were at %v", tab.Bounds.Y, topWas)
	}
	if _, ok := tt.AccessByRole(ui.RoleMenuButton, "更多"); ok {
		t.Error("更多 still reachable with the title folded")
	}
	x, ok = tt.AccessByRole(ui.RoleButton, "收起")
	if !ok || abs32(x.Bounds.Y+x.Bounds.H/2-(tab.Bounds.Y+tab.Bounds.H/2)) > 4 {
		t.Errorf("× isn't at the tabs' end: %v, tabs %v", x.Bounds, tab.Bounds)
	}
	shot(t, tt, "routesx-head-folded")

	// Up a little: it comes back, though the body isn't at its top.
	at := u.routes.dsc.Peek().Y()
	tt.Scroll(body, 0, -20)
	tt.Advance(time.Second)
	if y := u.routes.dsc.Peek().Y(); abs32(y-at) > 1 {
		t.Errorf("the body scrolled to %v, from %v, as the title came back", y, at)
	}
	tab, _ = tt.AccessByRole(ui.RoleButton, "规则")
	if abs32(tab.Bounds.Y-topWas) > 1 {
		t.Errorf("the title didn't come back: tabs at %v, were at %v", tab.Bounds.Y, topWas)
	}
	if _, ok := tt.AccessByRole(ui.RoleMenuButton, "更多"); !ok {
		t.Error("更多 didn't come back")
	}
}

// TestRoutesXHeadFinger: a finger folds the title first too, and the nodes
// go on from under it once it is gone.
func TestRoutesXHeadFinger(t *testing.T) {
	onTablet(t)
	u, tt := routesXFixture(t, "ai")
	tt.Resize(1060, 600)
	tt.Advance(time.Second)
	row, ok := tt.Find("香港 02")
	if !ok {
		t.Fatalf("no nodes: %q", tt.Texts())
	}
	tabY := func() float32 { b, _ := tt.AccessByRole(ui.RoleButton, "规则"); return b.Bounds.Y }
	was := tabY()
	p := ui.Point{X: row.X + 60, Y: row.Y}
	tt.FingerDown(p)
	for range 6 {
		p.Y -= 6
		tt.FingerMove(p)
		tt.Advance(16 * time.Millisecond)
	}
	if y := u.routes.dsc.Peek().Y(); y != 0 || was-tabY() < 10 {
		t.Fatalf("the finger scrolled the nodes by %v, and the title by %v", y, was-tabY())
	}
	for range 25 {
		p.Y -= 6
		tt.FingerMove(p)
		tt.Advance(16 * time.Millisecond)
	}
	if y := u.routes.dsc.Peek().Y(); y <= 0 {
		t.Fatal("the nodes didn't go on once the title was gone")
	}
	tt.Advance(time.Second)
	tt.FingerUp(p)
	tt.Advance(time.Second)
	if was-tabY() < 20 {
		t.Errorf("the title came back as the finger left: tabs at %v, were at %v", tabY(), was)
	}
}

// TestRoutesXHeadShortBody: a body with little to scroll keeps its title.
func TestRoutesXHeadShortBody(t *testing.T) {
	onTablet(t)
	_, tt := routesXFixture(t, "direct")
	tab, _ := tt.AccessByRole(ui.RoleButton, "规则")
	was := tab.Bounds.Y
	tt.Scroll(ui.Point{X: 700, Y: 600}, 0, 80)
	tt.Advance(time.Second)
	tab, _ = tt.AccessByRole(ui.RoleButton, "规则")
	if abs32(tab.Bounds.Y-was) > 1 {
		t.Errorf("a short body folded the title: tabs at %v, were at %v", tab.Bounds.Y, was)
	}
}

// TestRoutesXTabs: the detail's two tabs, its strategy and its rules; the
// rules are 路由组's services, to open and edit.
func TestRoutesXTabs(t *testing.T) {
	onTablet(t)
	u, tt := routesXFixture(t, "ai")
	if !tt.HasText("自动最快") || !tt.HasText("测速") || tt.HasText("＋ 新建服务") {
		t.Fatalf("the strategy tab: %q", tt.Texts())
	}
	if err := tt.Click("规则"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if u.cellTab().Peek() != "rules" {
		t.Errorf("dtab %q", u.cellTab().Peek())
	}
	for _, want := range []string{"OpenAI", "＋ 新建服务", "＋ 导入规则集"} {
		if !hasTextPart(tt, want) {
			t.Errorf("the rules tab lacks %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("测速") {
		t.Error("the rules tab still shows the nodes")
	}
	if err := tt.Click("OpenAI"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if u.routes.svc.Peek() == "" || !hasTextPart(tt, "openai.com") {
		t.Errorf("OpenAI didn't open its rules: svc %q %q", u.routes.svc.Peek(), tt.Texts())
	}
	shot(t, tt, "routesx-rules-open")
	// Another group: its own services, none of this one's left open.
	if err := tt.Click(u.route("media").Name); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if u.routes.svc.Peek() != "" || !hasTextPart(tt, "YouTube") {
		t.Errorf("流媒体's rules: svc %q %q", u.routes.svc.Peek(), tt.Texts())
	}
	tab, ok := tt.AccessByRole(ui.RoleButton, "出口") // the map says 出口 too
	if !ok {
		t.Fatalf("no 出口 tab: %q", tt.Texts())
	}
	clickRect(tt, tab.Bounds)
	tt.Advance(time.Second)
	if u.cellTab().Peek() != "" || !tt.HasText("测速") {
		t.Errorf("back on the strategy: dtab %q", u.cellTab().Peek())
	}
}

// TestRoutesXStrategies: the strategies are one choice, 跟随默认 and 直接连接
// among them, which keep the node strategy to come back to; a locked group
// can't go direct or follow.
func TestRoutesXStrategies(t *testing.T) {
	onTablet(t)
	u, tt := routesXFixture(t, "ai")
	pol := func() routes.Policy { return u.policy("ai") } // the first 顺序选择 is its draft's
	click := func(s string) { t.Helper(); pickPolicy(t, tt, s) }
	click("顺序选择")
	if q := pol(); q.Mode != routes.ModeOrder || q.Direct {
		t.Errorf("顺序选择: %+v", q)
	}
	if !hasTextPart(tt, "备用顺序") {
		t.Errorf("no order list: %q", tt.Texts())
	}
	click("直接连接")
	if q := pol(); !q.Direct || q.Mode != routes.ModeOrder {
		t.Errorf("直接连接: %+v", q)
	}
	if tt.HasText("测速") || !hasTextPart(tt, "不经过节点") || tt.HasText("出口锁定") {
		t.Errorf("a direct group still shows its nodes or lock: %q", tt.Texts())
	}
	shot(t, tt, "routesx-direct-choice")
	click("顺序选择") // back to the strategy it kept
	if q := pol(); q.Direct || q.Mode != routes.ModeOrder {
		t.Errorf("back from direct: %+v", q)
	}
	click("直接连接")
	click("选定节点") // from direct to another strategy
	if q := pol(); q.Direct || q.Mode != routes.ModeFixed {
		t.Errorf("选定节点 from direct: %+v", q)
	}
	click("自动最快")
	if q := pol(); q.Direct || q.Mode != routes.ModeAuto {
		t.Errorf("自动最快: %+v", q)
	}
	if tt.HasText("拒绝连接") {
		t.Error("a strategy the backend lacks is offered")
	}
	click("跟随默认")
	if q := pol(); !q.Follow || q.Direct || q.Mode != routes.ModeAuto {
		t.Errorf("跟随默认: %+v", q)
	}
	if tt.HasText("测速") || !hasTextPart(tt, "走同一个出口") {
		t.Errorf("a following group still shows its nodes: %q", tt.Texts())
	}
	shot(t, tt, "routesx-follow-choice")
	click("直接连接")
	if q := pol(); q.Follow || !q.Direct {
		t.Errorf("直接连接 from 跟随默认: %+v", q)
	}
	click("跟随默认")
	click("自动最快") // back to its own node
	if q := pol(); q.Follow || q.Direct || q.Mode != routes.ModeAuto {
		t.Errorf("自动最快 from 跟随默认: %+v", q)
	}

	u.changeRouting(func(s *settings.Settings) { s.Routing.SetLocked("ai", true) }, nil)
	tt.Frame()
	tt.Advance(time.Second)
	b, _ := tt.AccessByRole(ui.RoleMenuButton, "自动最快")
	tt.ClickAt(ui.Point{X: b.Bounds.X + b.Bounds.W/2, Y: b.Bounds.Y + b.Bounds.H/2})
	tt.Advance(200 * time.Millisecond)
	for _, s := range []string{"直接连接", "跟随默认"} {
		if err := tt.ChooseMenuItem(s); err == nil {
			t.Errorf("a locked group is offered %s", s)
		}
	}
	tt.CloseMenu()
	tt.Frame()
	if q := pol(); q.Direct || q.Follow {
		t.Errorf("a locked group went direct or followed: %+v", q)
	}
	if !tt.HasText("已锁定出口") {
		t.Errorf("the lock isn't said: %q", tt.Texts())
	}
}

// TestRoutesXRename: a group's name is its title, edited in place as in
// 路由组; the fixed groups' are not.
func TestRoutesXRename(t *testing.T) {
	onTablet(t)
	u, tt := routesXFixture(t, "ai")
	// The name is the title, right before what the group covers.
	k, ok := tt.Find("约占今日 8%")
	if !ok {
		t.Fatalf("no title: %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: k.X - 30, Y: k.Y + k.H/2})
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("AI 工具")
	tt.Advance(time.Second)
	if got := routes.Title(shownRoute(u, "ai")); got != "AI 工具" {
		t.Errorf("renamed to %q", got)
	}
	u.openGroup("direct")
	tt.Frame()
	tt.Advance(time.Second)
	if tt.HasText("路由组名字") {
		t.Error("直连 can be renamed")
	}
}

// shownRoute is group id as the settings shown build it.
func shownRoute(u *UI, id string) routes.Route {
	s := u.shownSettings()
	for _, r := range routes.Build(s.Routing, s.Rules) {
		if r.ID == id {
			return r
		}
	}
	return routes.Route{}
}

// TestRoutesXImported: with an imported config's routing the strategy is
// the config's, its members can be changed, its rules are read-only and
// nothing moves the order.
func TestRoutesXImported(t *testing.T) {
	onTablet(t)
	u := importedFixture(t)
	u.snap.Update(func(s *Snapshot) {
		s.Routes = []RouteView{
			{ID: "g1", Name: "Streaming", Group: "Streaming", Node: s.Nodes[0].Name},
			{ID: routes.Default, Name: "其他流量", Group: "Japan", Node: s.Nodes[0].Name},
		}
	})
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	u.cellX().Set("routes")
	u.cellSub().Set("g1")
	tt.Frame()
	tt.Advance(2 * time.Second)
	for _, want := range []string{"来自导入的配置「Full config」", "DIRECT"} {
		if !hasTextPart(tt, want) {
			t.Errorf("lacks %q: %q", want, tt.Texts())
		}
	}
	for _, not := range []string{"自动最快", "出口锁定", "＋ 新建路由组"} {
		if tt.HasText(not) {
			t.Errorf("offers %q with the config's routing", not)
		}
	}
	if tt.HasText("路由组名字") {
		t.Error("an imported group can be renamed")
	}
	shot(t, tt, "routesx-imported")
	if err := tt.Click("规则"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	for _, want := range []string{"共 12 条 · 只读", "其中 9 条规则指向「Streaming」"} {
		if !hasTextPart(tt, want) {
			t.Errorf("rules lack %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("＋ 新建服务") {
		t.Error("an imported config's rules can be edited")
	}
}

// TestOpenCellsCloseOnBlank: a press on the blank part of an open 连接,
// 流量 or the routes list puts the board back; a press on what answers in
// it does what it does.
func TestOpenCellsCloseOnBlank(t *testing.T) {
	onTablet(t)
	for _, tc := range []struct{ cell, title string }{{"apps", "应用与实时事件"}, {"traffic", "流量分析"}, {"routes", "路由组"}} {
		u := windowFixture(t)
		u.cellX().Set(tc.cell)
		tt := ui.NewTester(u.view, 1060, 760)
		tt.Advance(2 * time.Second)
		title, ok := tt.Find(tc.title)
		if !ok {
			t.Fatalf("%s: no %q: %q", tc.cell, tc.title, tt.Texts())
		}
		// Under what the cell lists; 流量 is a row of the board, with
		// 路由组 under it, so its blank part is its head's, right of its
		// title.
		x, y := title.X+4, float32(745)
		if tc.cell == "routes" { // its rows end above 流量 and 连接
			y = 640
		}
		if tc.cell == "traffic" {
			x, y = title.X+300, title.Y+title.H/2
		}
		tt.ClickAt(ui.Point{X: x, Y: y})
		tt.Advance(time.Second)
		if u.cellX().Peek() != "" {
			t.Errorf("%s: a press on its blank part (%v, %v; title %+v) left it %q", tc.cell, x, y, title, u.cellX().Peek())
		}
	}
	u := windowFixture(t)
	u.cellX().Set("apps")
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(2 * time.Second)
	if err := tt.Click("Docker"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if u.page.Peek() != "activity" {
		t.Errorf("a press on an app went to %q, %q", u.page.Peek(), u.cellX().Peek())
	}
}
