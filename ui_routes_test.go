package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// routesFixture is the routes cell open on its first group's rules.
func routesFixture(t *testing.T) *UI {
	u := fixtureUI()
	u.snap.Update(func(s *Snapshot) { s.Settings = settings.Defaults.Clone() })
	u.openRoutes("", "")     // where 路由组, the tab, was
	u.cellTab().Set("rules") // its services and rules, which the tab showed first
	return u
}

// inGroup finds what shows text in the open group's detail, past the
// routes cell's list and short of the map: a node's name is also in the
// hero and in the list. It reads what assistive technology does, which
// has every element, where Find has the first.
func inGroup(tt *ui.Tester, text string) (ui.Rect, bool) {
	end := float32(1e9) // where the map begins: its traffic line's caption
	for _, a := range tt.AccessAll() {
		if strings.HasPrefix(a.Name, "今日 ") && strings.Contains(a.Name, "本月") {
			end = min(end, a.Bounds.X)
		}
	}
	// The head says the node the group leaves by: the nodes are under it.
	top := float32(0)
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Name == "出口" {
			top = a.Bounds.Y
		}
	}
	for _, a := range tt.AccessAll() {
		if a.Bounds.Y >= top && a.Bounds.X >= routeListW && a.Bounds.X < end && a.Bounds.W > 0 &&
			(a.Name == text || strings.HasPrefix(a.Name, text+" ")) {
			return a.Bounds, true
		}
	}
	return ui.Rect{}, false
}

// clickInGroup clicks text in the open group's detail.
func clickInGroup(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	r, ok := inGroup(tt, text)
	if !ok {
		t.Fatalf("no %q in the group: %q", text, tt.Texts())
	}
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
}

func typeInto(t *testing.T, tt *ui.Tester, label, text string) {
	t.Helper()
	f, ok := tt.AccessByRole(ui.RoleTextField, label)
	if !ok {
		t.Fatalf("no field %q: %q", label, tt.Texts())
	}
	tt.ClickAt(ui.Point{X: f.Bounds.X + f.Bounds.W/2, Y: f.Bounds.Y + f.Bounds.H/2})
	tt.Frame()
	tt.Type(text)
	tt.Frame()
}

// moreItems are the items of 更多's menu, which it opens and shuts.
func moreItems(t *testing.T, tt *ui.Tester) []string {
	t.Helper()
	if err := tt.Click("更多"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Frame()
	items := tt.Menu()
	tt.CloseMenu()
	tt.Frame()
	return items
}

// serviceMoreItems are the items of the open service's 更多 menu.
func serviceMoreItems(t *testing.T, tt *ui.Tester) []string {
	t.Helper()
	if err := tt.Click("服务更多"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Frame()
	items := tt.Menu()
	tt.CloseMenu()
	tt.Frame()
	return items
}

// TestRoutesTab: the tab lists the groups, shows one's services, and opens
// a service's rules.
func TestRoutesTab(t *testing.T) {
	for _, dark := range []bool{false, true} {
		u := routesFixture(t)
		tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: dark})
		tt.Advance(time.Second)
		if err := tt.Click("AI 服务"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		for _, want := range []string{"出口", "Claude", "OpenAI", "＋ 新建路由组", "＋ 新建服务", "更多"} {
			if !hasTextPart(tt, want) {
				t.Errorf("tab lacks %q: %q", want, tt.Texts())
			}
		}
		shot(t, tt, map[bool]string{false: "routes-group", true: "routes-group-dark"}[dark])
		if err := tt.Click("Claude"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if !hasTextPart(tt, "claude.ai") {
			t.Errorf("open service: %q", tt.Texts())
		}
		shot(t, tt, map[bool]string{false: "routes-service", true: "routes-service-dark"}[dark])
		noUntracked(t, tt)
	}
}

// TestRoutesRejectGroup: the group that refuses says so, takes services and
// rules, and has no node strategy and no way to delete it.
func TestRoutesRejectGroup(t *testing.T) {
	u := routesFixture(t)
	tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{})
	tt.Advance(time.Second)
	if err := tt.Click("拦截"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	for _, want := range []string{"拒绝连接", "＋ 新建服务"} {
		if !hasTextPart(tt, want) {
			t.Errorf("group lacks %q: %q", want, tt.Texts())
		}
	}
	for _, not := range []string{"删除分组"} {
		if hasTextPart(tt, not) {
			t.Errorf("group has %q: %q", not, tt.Texts())
		}
	}
	if err := tt.Click("出口"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !hasTextPart(tt, "命中这里规则的连接会被拒绝") {
		t.Errorf("no word on refusing: %q", tt.Texts())
	}
	shot(t, tt, "routes-reject")
	noUntracked(t, tt)
}

// TestRoutesAddRule: a typed rule says what it will do, joins the open
// service, and one that's in another service asks first.
func TestRoutesAddRule(t *testing.T) {
	u := routesFixture(t)
	u.selectGroup("ai")
	u.routes.svc.Set("claude")
	tt := ui.NewTester(u.view, 1060, 1500) // room for the exit choice above the services, in any system's fonts
	tt.Advance(time.Second)

	typeInto(t, tt, "新规则", "https://chat.example.com/x")
	if !hasTextPart(tt, "添加后") {
		t.Errorf("no preview: %q", tt.Texts())
	}
	shot(t, tt, "routes-typing")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Frame()
	got := u.shownSettings().Rules
	want := routes.UserRule{Kind: routes.KindSuffix, Value: "chat.example.com", Route: "ai", Service: "claude"}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("rules after Enter: %+v", got)
	}

	tt.Type("netflix.com")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Advance(100 * time.Millisecond)
	if !hasTextPart(tt, "一条规则只能属于一个服务") {
		t.Fatalf("no conflict: %q", tt.Texts())
	}
	shot(t, tt, "routes-conflict")
	if err := tt.Click("移过来"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	s := u.shownSettings()
	sv, ok := routes.FindRule(routes.Build(s.Routing, s.Rules), "DOMAIN-SUFFIX,netflix.com")
	if !ok || sv.ID != "claude" {
		t.Errorf("after moving: %+v %v", sv, ok)
	}
	noUntracked(t, tt)
}

// TestRoutesAddGeoRule: a rule pasted as mihomo writes it adds its GeoSite
// list, which YouTube ships with, so it asks to move it first; and the
// GeoSite kind says what to type.
func TestRoutesAddGeoRule(t *testing.T) {
	u := routesFixture(t)
	u.selectGroup("ai")
	u.routes.svc.Set("claude")
	tt := ui.NewTester(u.view, 1060, 1500)
	tt.Advance(time.Second)

	typeInto(t, tt, "新规则", "GEOSITE,youtube,Proxy")
	if !hasTextPart(tt, "添加后：youtube · GeoSite 域名库") {
		t.Errorf("no preview: %q", tt.Texts())
	}
	shot(t, tt, "routes-geosite")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(100 * time.Millisecond)
	if !hasTextPart(tt, "一条规则只能属于一个服务") {
		t.Fatalf("no conflict with YouTube: %q", tt.Texts())
	}
	if err := tt.Click("移过来"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	s := u.shownSettings()
	if sv, ok := routes.FindRule(routes.Build(s.Routing, s.Rules), "GEOSITE,youtube"); !ok || sv.ID != "claude" {
		t.Errorf("after moving: %+v %v", sv, ok)
	}

	openMenu(t, tt, "匹配方式")
	if kinds := tt.Menu(); !slices.Contains(kinds, "GeoIP 地址库") || !slices.Contains(kinds, "GeoSite 域名库") {
		t.Fatalf("kinds offered: %q", kinds)
	}
	if err := tt.ChooseMenuItem("GeoIP 地址库"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	if !hasTextPart(tt, "写 GeoIP 列表的名字") {
		t.Errorf("no word on GeoIP lists: %q", tt.Texts())
	}
	shot(t, tt, "routes-geoip-kind")
}

// TestRoutesEditRule: a rule of the user's is edited in its row: its value
// and kind keep it in its service and place, another route group puts it in
// that group's own rules, a rule another service has is refused, and
// Escape leaves it as it was.
func TestRoutesEditRule(t *testing.T) {
	u := routesFixture(t)
	mine := routes.UserRule{Kind: routes.KindSuffix, Value: "chat.example.com", Route: "ai", Service: "claude"}
	other := routes.UserRule{Kind: routes.KindDomain, Value: "x.example.com", Route: "ai", Service: "claude"}
	u.snap.Update(func(s *Snapshot) { s.Settings.Rules = []routes.UserRule{mine, other} })
	u.selectGroup("ai")
	u.routes.svc.Set("claude")
	tt := ui.NewTester(u.view, 1060, 1500)
	tt.Advance(time.Second)

	edit := func(value string) {
		t.Helper()
		if err := tt.Click("编辑"); err != nil {
			t.Fatalf("%v: %q", err, tt.Texts())
		}
		tt.Frame()
		f, ok := tt.AccessByRole(ui.RoleTextField, "编辑规则")
		if !ok || f.Value != value {
			t.Fatalf("no field holding the rule: %+v %v", f, ok)
		}
	}
	rules := func() []routes.UserRule { return u.shownSettings().Rules }

	edit("chat.example.com")
	if !hasTextPart(tt, "保存后") {
		t.Errorf("no preview: %q", tt.Texts())
	}
	u.routes.editVal.Set("")
	u.routes.editKind.Set(routes.KindKeyword)
	typeInto(t, tt, "编辑规则", "chat")
	shot(t, tt, "routes-edit-rule")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(100 * time.Millisecond)
	want := routes.UserRule{Kind: routes.KindKeyword, Value: "chat", Route: "ai", Service: "claude"}
	if got := rules(); len(got) != 2 || got[0] != want || got[1] != other {
		t.Fatalf("after Enter: %+v", got)
	}
	if _, ok := tt.AccessByRole(ui.RoleTextField, "编辑规则"); ok {
		t.Error("the row is still being edited")
	}

	edit("chat")
	u.routes.editRoute.Set("dev")
	tt.Frame()
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	want = routes.UserRule{Kind: routes.KindKeyword, Value: "chat", Route: "dev"}
	if got := rules(); len(got) != 2 || got[0] != want {
		t.Fatalf("to another group: %+v", got)
	}

	// x.example.com is left in Claude; netflix.com is Netflix's.
	edit("x.example.com")
	u.routes.editVal.Set("netflix.com")
	u.routes.editKind.Set(routes.KindSuffix)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Advance(100 * time.Millisecond)
	if !hasTextPart(tt, "一条规则只能属于一个服务") || hasTextPart(tt, "移过来") {
		t.Fatalf("no refusal, or one offering to move: %q", tt.Texts())
	}
	shot(t, tt, "routes-edit-conflict")
	if got := rules(); !slices.Equal(got, []routes.UserRule{want, other}) {
		t.Fatalf("a refused edit changed the rules: %+v", got)
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleTextField, "编辑规则"); ok || u.routes.editing.Peek() != "" {
		t.Error("Escape did not end editing")
	}
	if got := rules(); !slices.Equal(got, []routes.UserRule{want, other}) {
		t.Fatalf("after Escape: %+v", got)
	}

	// The groups to pick from are in the sidebar's order, without 其他流量:
	// a rule there would change nothing.
	edit("x.example.com")
	if names, want := menuItems(t, tt, "路由组"), []string{"拦截", "AI 服务", "流媒体", "开发", "直连"}; !slices.Equal(names, want) {
		t.Errorf("route options %q, want %q", names, want)
	}

	u.selectGroup("ai")
	if u.routes.editing.Peek() != "" {
		t.Error("another group kept the edit")
	}
}

// TestPhoneRoutesEditRule: at a phone's width a rule being edited has room
// for what it matches, and its kind, route group, Save and Cancel are all
// on the screen, whatever the language.
func TestPhoneRoutesEditRule(t *testing.T) {
	prev := i18n.Lang()
	t.Cleanup(func() { i18n.Set(prev) })
	for _, lang := range []string{"zh", "en", "ja"} {
		for _, w := range []float32{360, 390} {
			i18n.Set(lang)
			u := fixtureUI()
			r := routes.UserRule{Kind: routes.KindSuffix, Value: "polymarket.com", Route: "dev"}
			u.snap.Update(func(s *Snapshot) { s.Settings.Rules = []routes.UserRule{r} })
			tt := ui.NewTester(u.view, w, 800)
			tt.SetInsets(32, 0, 16, 0)
			phoneSettle(tt)
			u.page.Set("settings")
			u.routesPhoneOpen("dev")
			u.cellTab().Set("rules")
			u.routes.svc.Set(routes.MineID("dev"))
			phoneSettle(tt)
			if err := tt.Click(i18n.T("编辑", "Edit")); err != nil {
				t.Fatalf("%s %v: %v: %q", lang, w, err, tt.Texts())
			}
			phoneSettle(tt)
			shot(t, tt, fmt.Sprintf("phone-routes-edit-rule-%s-%v", lang, w))
			f, ok := tt.AccessByRole(ui.RoleTextField, i18n.T("编辑规则", "Edit rule"))
			if !ok || f.Bounds.W < 180 {
				t.Errorf("%s %v: the field is %v wide", lang, w, f.Bounds.W)
			}
			for _, name := range []string{i18n.T("保存", "Save"), i18n.T("取消", "Cancel")} {
				b, ok := tt.AccessByRole(ui.RoleButton, name)
				if !ok || b.Bounds.W < 30 || b.Bounds.X < 0 || b.Bounds.X+b.Bounds.W > w {
					t.Errorf("%s %v: %s is off the screen: %v %v", lang, w, name, b.Bounds, ok)
				}
			}
		}
	}
}

// TestRoutesNewAndDelete: a new group opens ready to be named, and deleting
// one asks, then hands its services over.
func TestRoutesNewAndDelete(t *testing.T) {
	u := routesFixture(t)
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	if err := tt.Click("＋ 新建路由组"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	if u.routes.group.Peek() != "g1" {
		t.Fatalf("selected %q", u.routes.group.Peek())
	}
	shot(t, tt, "routes-new-group")
	g, _ := groupOf(u.builtNow(), "g1")
	if err := chooseMore(tt, "删除分组「"+routes.Title(g)+"」"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	if !hasTextPart(tt, "删除「") || !tt.HasText("取消") {
		t.Errorf("delete doesn't ask: %q", tt.Texts())
	}
	shot(t, tt, "routes-delete-dialog")
	if err := tt.Click("删除"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	if s := u.shownSettings(); slices.ContainsFunc(s.Routing.Groups, func(g routes.GroupConf) bool { return g.ID == "g1" }) {
		t.Errorf("still there: %+v", s.Routing.Groups)
	}
	if u.routes.group.Peek() != routes.Default {
		t.Errorf("left on %q", u.routes.group.Peek())
	}
	noUntracked(t, tt)
}

// TestRoutesTester: an address shows group, service and rule.
func TestRoutesTester(t *testing.T) {
	u := routesFixture(t)
	u.page.Set("activity") // where testing an address is, beside what matched
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	typeInto(t, tt, "测试地址", "api.anthropic.com")
	// The node it leaves by, at the right of the filter, in one row with it.
	node := u.exitWord(u.route("ai"))
	see, ok := tt.AccessByRole(ui.RoleButton, "查看 AI 服务："+node)
	if !ok {
		t.Fatalf("no node to view: %q", tt.Texts())
	}
	field, _ := tt.AccessByRole(ui.RoleTextField, "测试地址")
	filter, ok := tt.AccessByRole(ui.RoleComboBox, "筛选连接")
	if !ok {
		t.Errorf("no filter: %q", tt.Texts())
	} else if abs32(field.Bounds.Y-filter.Bounds.Y) > 4 || field.Bounds.X < filter.Bounds.X {
		t.Errorf("the tester %+v is not at the right of the filter %+v", field.Bounds, filter.Bounds)
	}
	shot(t, tt, "routes-tester")
	tt.ClickAt(ui.Point{X: see.Bounds.X + see.Bounds.W/2, Y: see.Bounds.Y + see.Bounds.H/2})
	tt.Frame()
	if u.page.Peek() != "routes" || u.cellSub().Peek() != "ai" || u.routes.svc.Peek() != "claude" {
		t.Errorf("查看 went to %q %q/%q, service %q", u.page.Peek(), u.cellX().Peek(), u.cellSub().Peek(), u.routes.svc.Peek())
	}
}

// TestTesterMainlandException: an address the data's cn list and its gfw
// list both hold leaves by 其他流量's node, and 查看 opens 国内网站, whose
// exception it is: the service says so under its rules, for as long as its
// cn rule is on. With no gfw list in the data it says nothing of it, and the
// address goes out direct as it did.
func TestTesterMainlandException(t *testing.T) {
	const note = "例外：同时在 GeoSite 列表 cn 和 gfw 里的域名不走这里，交给「其他流量」"
	for _, c := range []struct {
		name  string
		lists []string
		route string
		noted bool
	}{
		{"cn and gfw", []string{"cn", "gfw"}, routes.Default, true},
		{"no gfw list", []string{"cn"}, "direct", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			old, oldHolds := routes.GeoLists, routes.GeoHolds
			t.Cleanup(func() { routes.GeoLists, routes.GeoHolds = old, oldHolds })
			routes.GeoLists = func(kind string) ([]string, bool) { return c.lists, kind == routes.KindGeo }
			routes.GeoHolds = func(kind, list, host, ip string) (bool, bool) {
				return kind == routes.KindGeo && slices.Contains(c.lists, list) && host == "www.blocked.bowel-test.dev", true
			}
			u := routesFixture(t)
			u.page.Set("activity")
			tt := ui.NewTester(u.view, 1060, 1500)
			tt.Advance(time.Second)
			typeInto(t, tt, "测试地址", "www.blocked.bowel-test.dev")
			v := u.route(c.route)
			see, ok := tt.AccessByRole(ui.RoleButton, "查看 "+v.Name+"："+u.exitWord(v))
			if !ok {
				t.Fatalf("the address doesn't leave by %s: %q", v.Name, tt.Texts())
			}
			tt.ClickAt(ui.Point{X: see.Bounds.X + see.Bounds.W/2, Y: see.Bounds.Y + see.Bounds.H/2})
			tt.Advance(time.Second)
			if u.page.Peek() != "routes" || u.cellSub().Peek() != "direct" || u.routes.svc.Peek() != "cn" {
				t.Errorf("查看 went to %q %q/%q, service %q", u.page.Peek(), u.cellX().Peek(), u.cellSub().Peek(), u.routes.svc.Peek())
			}
			if !hasTextPart(tt, "例外：*.googleapis.cn") || hasTextPart(tt, note) != c.noted {
				t.Errorf("国内网站's exceptions: %q", tt.Texts())
			}
			if !c.noted {
				return
			}
			shot(t, tt, "routes-mainland-blocked")
			// The cn rule turned off on this page: nothing of the list goes
			// here now, so there is no exception to speak of until it is back.
			for _, off := range []bool{true, false} {
				u.changeRouting(func(st *settings.Settings) { st.Routing.ToggleRule("cn", "GEOSITE,cn") }, nil)
				tt.Advance(time.Second)
				if !hasTextPart(tt, "例外：*.googleapis.cn") || hasTextPart(tt, note) == off {
					t.Errorf("with the cn rule off %v, 国内网站's exceptions: %q", off, tt.Texts())
				}
			}
		})
	}
}

// TestStrategyPicker: each strategy shows its own controls, in the card and
// in 代理's expansion.
func TestStrategyPicker(t *testing.T) {
	u := routesFixture(t)
	u.selectGroup("ai")
	u.cellTab().Set("") // the group's strategy
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	// 自动最快's range is in ＋ 筛选 until something is set.
	if m := menuOf(t, tt, "＋ 筛选"); !slices.Equal(m, []string{"地区", "来源", "节点", "选法"}) {
		t.Errorf("auto: ＋ 筛选 %q", m)
	}
	shot(t, tt, "routes-auto")
	pickPolicy(t, tt, "顺序选择")
	tt.Advance(100 * time.Millisecond)
	if !hasTextPart(tt, "备用顺序 · 1") || !hasTextPart(tt, "点击加入") {
		t.Errorf("order: %q", tt.Texts())
	}
	// The first switch to 顺序选择 is a draft, whose bar under the list
	// takes the room of a row: a short scroll brings the node back in view.
	if !tt.HasText("应用更改") {
		t.Errorf("no bar for the unapplied switch: %q", tt.Texts())
	}
	tt.Wheel(ui.Point{X: 600, Y: 500}, 0, 100, false, 0)
	tt.Advance(time.Second) // a notch glides for 150 ms
	// Not the node the hero shows, whose name is in its headline too.
	if err := tt.Click(u.snap.Peek().Nodes[1].Display); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	if q := u.policy("ai"); q.Mode != routes.ModeOrder || len(q.Order) != 2 {
		t.Errorf("after adding: %+v", q)
	}
	shot(t, tt, "routes-order")
	tt.Wheel(ui.Point{X: 600, Y: 500}, 0, -100, false, 0)
	tt.Advance(time.Second) // a notch glides for 150 ms
	pickPolicy(t, tt, "选定节点")
	tt.Advance(100 * time.Millisecond)
	shot(t, tt, "routes-fixed")
	if q := u.policy("ai"); q.Mode != routes.ModeFixed || len(q.Order) != 2 {
		t.Errorf("after fixed: %+v", q)
	}
}

// TestStrategyRegionBar: the region filter inside the Routes tab's Node
// strategy card is a chip in one filter box with the search, then 测速,
// all on one line within the card, across window sizes.
func TestStrategyRegionStripWidth(t *testing.T) {
	checkBar := func(t *testing.T, tt *ui.Tester, label string, w int) {
		t.Helper()
		var bar []ui.Rect
		for _, name := range []string{"＋ 筛选", "测速"} {
			r, ok := tt.Find(name)
			if !ok {
				t.Fatalf("%s: no %s: %q", label, name, tt.Texts())
			}
			bar = append(bar, r)
		}
		cy := bar[0].Y + bar[0].H/2
		var field ui.Rect
		for _, a := range tt.AccessAll() {
			if a.Role == ui.RoleTextField && a.Bounds.Y <= cy && cy <= a.Bounds.Y+a.Bounds.H && a.Bounds.X < bar[0].X {
				field = a.Bounds
			}
		}
		if field.W == 0 {
			t.Fatalf("%s: no search field on the region filter's line", label)
		}
		row := []ui.Rect{field, bar[0], bar[1]}
		for i, r := range row {
			if m := r.Y + r.H/2; m < cy-3 || m > cy+3 {
				t.Errorf("%s: item %d off the line: %+v", label, i, r)
			}
			if r.X+r.W > float32(w) {
				t.Errorf("%s: item %d past the window: %+v", label, i, r)
			}
			if i > 0 && row[i-1].X+row[i-1].W > r.X {
				t.Errorf("%s: item %d overlaps the one before: %+v, %+v", label, i, row[i-1], r)
			}
		}
	}

	for _, mode := range []string{routes.ModeOrder, routes.ModeFixed} {
		u, _ := scopeFixture(t)
		u.cellTab().Set("rules")
		u.changePolicy("ai", func(q *routes.Policy) { q.Mode = mode })
		tt := ui.NewTester(u.view, 1060, 760)
		tt.Advance(time.Second)
		if err := tt.Click("出口"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(200 * time.Millisecond)
		checkBar(t, tt, mode+"-open-1060", 1060)

		tt.Resize(1920, 760)
		tt.Advance(time.Second) // the board's cells ease to the new size
		checkBar(t, tt, mode+"-resize-1920", 1920)

		tt.Resize(960, 760)
		tt.Advance(time.Second)
		checkBar(t, tt, mode+"-resize-960", 960)
	}

	// Starting already open on frame 1 converges to the real width and stays idle.
	u, _ := scopeFixture(t)
	u.changePolicy("ai", func(q *routes.Policy) { q.Mode = routes.ModeOrder })
	var builds int
	tt := ui.NewTester(func() { builds++; u.view() }, 1920, 760)
	tt.Advance(time.Second) // past the routes cell's opening
	checkBar(t, tt, "already-open-1920", 1920)
	builds = 0
	tt.Advance(time.Second)
	if builds > 0 {
		t.Errorf("already-open-1920: %d builds in an idle second, want 0", builds)
	}
}

// scopeFixture is a group on 自动最快, among more regions than fit a line.
func scopeFixture(t *testing.T) (*UI, []string) {
	u := routesFixture(t)
	u.selectGroup("ai")
	u.cellTab().Set("") // the group's strategy
	proto := u.snap.Peek().Nodes[0]
	var regions []string
	for _, cc := range []string{"AE", "AR", "AU", "BR", "CA", "CH", "DE", "ES", "FR", "GB", "ID", "IN", "IT", "KR", "MO", "MX", "MY", "NL", "PH", "RU", "SE", "TH", "TR", "TW", "UA", "VN", "ZA"} {
		n := proto
		pl := *proto.Where.Place
		pl.Country = cc
		n.Name, n.Display, n.Where.Place = cc+"-1", cc+"-1", &pl
		u.snap.Update(func(s *Snapshot) { s.Nodes = append(s.Nodes, n) })
		regions = append(regions, cc)
	}
	return u, regions
}

// TestScopeMenus: 自动最快's 地区 and 来源 are dropdowns listing every
// region and source, a choice ticked and said on the button, at any window
// width.
func TestScopeMenus(t *testing.T) {
	for _, width := range []int{1060, 760} {
		u, regions := scopeFixture(t)
		tt := ui.NewTester(u.view, float32(width), 760)
		tt.Advance(time.Second)
		chooseScope(t, tt, "地区", "AE · 阿联酋")
		m := menuOf(t, tt, "地区 AE")
		for _, r := range regions {
			if !slices.Contains(m, regionMenuLabel(r)) {
				t.Errorf("width %d: no %s in %q", width, r, m)
			}
		}
		if q := u.policy("ai"); !slices.Equal(q.Regions, []string{"AE"}) {
			t.Errorf("width %d: regions %v", width, q.Regions)
		}
		regionsBtn, ok := tt.Find("AE")
		if !ok || regionsBtn.X+regionsBtn.W > float32(width) {
			t.Errorf("width %d: the 地区 button: %+v %v", width, regionsBtn, ok)
		}

		var pv ProviderView
		for _, p := range u.snap.Peek().Providers {
			if p.Enabled {
				pv = p
				break
			}
		}
		chooseScope(t, tt, "来源", pv.Name)
		if q := u.policy("ai"); !slices.Equal(q.Providers, []string{pv.ID}) {
			t.Errorf("width %d: providers %v", width, q.Providers)
		}
		// The same row, after it, or wrapped under it: never on top of it.
		provBtn, ok := tt.Find(pv.Name)
		if !ok || provBtn.X < regionsBtn.X+regionsBtn.W && provBtn.Y < regionsBtn.Y+regionsBtn.H || provBtn.X+provBtn.W > float32(width) {
			t.Errorf("width %d: 来源 %+v overlaps 地区 %+v", width, provBtn, regionsBtn)
		}
		shot(t, tt, fmt.Sprintf("routes-auto-many-%d", width))
	}
}

// TestRoutesFixAction: a broken group's notice opens its strategy, in
// place on this tab and in the node drawer elsewhere.
func TestRoutesFixAction(t *testing.T) {
	u := routesFixture(t)
	u.issueAction("fix:ai")
	if u.page.Peek() != "routes" || u.cellSub().Peek() != "ai" || u.cellTab().Peek() != "" {
		t.Errorf("not on the group's strategy: %q/%q/%q", u.page.Peek(), u.cellSub().Peek(), u.cellTab().Peek())
	}
	u.page.Set("home")
	u.issueAction("fix:media")
	if !u.drawer.open.Peek() || u.drawer.rid.Peek() != "media" {
		t.Errorf("elsewhere: the drawer on %q", u.drawer.rid.Peek())
	}
	u.issueAction("fix:default")
	if u.drawer.rid.Peek() != "default" {
		t.Errorf("default: the drawer on %q", u.drawer.rid.Peek())
	}
}

func ruleSetFixture(t *testing.T) (*UI, string) {
	u := routesFixture(t)
	var id string
	u.snap.Update(func(s *Snapshot) { s.Settings.Routing = routes.Plan{} })
	u.snap.Update(func(s *Snapshot) {
		id = s.Settings.Routing.AddRuleSet(nil, "ai", "global", "https://raw.example/rules/global.yaml")
	})
	u.snap.Update(func(s *Snapshot) {
		s.RuleSets = map[string]RuleSetView{id: {Count: 349, Skipped: 2, UpdatedAt: time.Now().Add(-2 * time.Hour),
			Preview: []routes.Rule{{Text: "DOMAIN-SUFFIX,anthropic.com", Kind: routes.KindSuffix, Value: "anthropic.com"}}}}
	})
	return u, id
}

// TestRuleSetRow: a rule set reads as a service, says how it stands, and
// has none of the controls for rules one writes by hand.
func TestRuleSetRow(t *testing.T) {
	u, id := ruleSetFixture(t)
	u.selectGroup("ai")
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	for _, want := range []string{"global", "349 条规则", "2 小时前更新", "raw.example", "规则集"} {
		if !hasTextPart(tt, want) {
			t.Errorf("row lacks %q: %q", want, tt.Texts())
		}
	}
	shot(t, tt, "ruleset-row")

	if err := tt.Click("global"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	for _, want := range []string{"https://raw.example/rules/global.yaml", "349 条规则，跳过 2 条不支持的", "每天自动更新", "*.anthropic.com", "还有 348 条", "更新", "停用"} {
		if !hasTextPart(tt, want) {
			t.Errorf("editor lacks %q: %q", want, tt.Texts())
		}
	}
	if items := serviceMoreItems(t, tt); !slices.Contains(items, "移动到") || !slices.Contains(items, "删除服务「global」") {
		t.Errorf("服务更多 lacks moving or deleting the rule set: %q", items)
	}
	if _, ok := tt.AccessByRole(ui.RoleTextField, "新规则"); ok {
		t.Error("a list someone else keeps has an input for new rules")
	}
	shot(t, tt, "ruleset-open")

	v := u.snap.Peek().RuleSets[id]
	v.Error = "HTTP 404"
	u.snap.Update(func(s *Snapshot) { s.RuleSets[id] = v })
	tt = ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	if !hasTextPart(tt, "更新失败，继续使用上次的 349 条规则：HTTP 404") {
		t.Errorf("no failure: %q", tt.Texts())
	}
	delete(u.snap.Peek().RuleSets, id)
	tt = ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	if !hasTextPart(tt, "本地副本不见了") {
		t.Errorf("no word on the lost file: %q", tt.Texts())
	}
}

// TestRuleSetImportPanel: the panel opens from the group, knows a source it
// already has, and goes away.
func TestRuleSetImportPanel(t *testing.T) {
	u, _ := ruleSetFixture(t)
	u.selectGroup("ai")
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	if err := tt.Click("＋ 导入规则集"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	if !hasTextPart(tt, "粘贴规则集链接") {
		t.Fatalf("no panel: %q", tt.Texts())
	}
	shot(t, tt, "ruleset-import")
	typeInto(t, tt, "规则集来源", "https://raw.example/rules/global.yaml")
	if !hasTextPart(tt, "已经导入到") {
		t.Errorf("no word on the duplicate: %q", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	if hasTextPart(tt, "已经导入到") || u.routes.rs.open.Peek() {
		t.Error("the panel stayed")
	}
	noUntracked(t, tt)
}

// TestDefaultExitChoice: 其他流量 comes last, chooses its exit before its
// node strategy, and has no strategy while it goes direct.
func TestDefaultExitChoice(t *testing.T) {
	for _, direct := range []bool{false, true} {
		u := routesFixture(t)
		for i := range u.snap.Peek().Routes {
			if u.snap.Peek().Routes[i].ID == routes.Default {
				u.snap.Update(func(s *Snapshot) { s.Routes[i].Direct = direct })
			}
		}
		u.snap.Update(func(s *Snapshot) {
			s.Settings.Routing.ChangePolicy(routes.Default, func(q *routes.Policy) { q.Direct = direct })
		})
		u.cellTab().Set("")
		tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{})
		tt.Advance(time.Second)
		u.openGroup(routes.Default)
		tt.Frame()
		tt.Advance(time.Second)
		for _, want := range []string{"以上规则都没命中"} {
			if !hasTextPart(tt, want) {
				t.Errorf("direct=%v lacks %q: %q", direct, want, tt.Texts())
			}
		}
		now := map[bool]string{false: "自动最快", true: "直接连接"}[direct]
		b, ok := tt.AccessByRole(ui.RoleMenuButton, now)
		if !ok {
			t.Fatalf("direct=%v: no menu of strategies: %q", direct, tt.Texts())
		}
		tt.ClickAt(ui.Point{X: b.Bounds.X + b.Bounds.W/2, Y: b.Bounds.Y + b.Bounds.H/2})
		tt.Advance(200 * time.Millisecond)
		for _, s := range []string{"自动最快", "直接连接"} {
			if !slices.Contains(tt.Menu(), s) {
				t.Errorf("direct=%v: no %q to choose: %q", direct, s, tt.Menu())
			}
		}
		tt.CloseMenu()
		if got := tt.HasText("测速"); got == direct {
			t.Errorf("direct=%v: node strategy shown is %v", direct, got)
		}
		if got := hasTextPart(tt, "当前网络打不开的网站"); got != direct {
			t.Errorf("direct=%v: warning shown is %v", direct, got)
		}
		shot(t, tt, map[bool]string{false: "routes-other", true: "routes-other-direct"}[direct])

		u = windowFixture(t)
		for i := range u.snap.Peek().Routes {
			if u.snap.Peek().Routes[i].ID == routes.Default {
				u.snap.Update(func(s *Snapshot) { s.Routes[i].Direct = direct })
			}
		}
		u.cellX().Set("routes")
		tt = ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{})
		tt.Advance(2 * time.Second)
		if !hasTextPart(tt, "以上规则都没命中") || !hasTextPart(tt, "其他流量") {
			t.Errorf("home list: %q", tt.Texts())
		}
		shot(t, tt, map[bool]string{false: "home-routes", true: "home-routes-direct"}[direct])
	}
}

// TestGroupExitChoice: a route group other than 直连 and 拦截 chooses its
// exit as 其他流量 does. Going direct hides its node strategy and keeps it;
// it stays a group that can be renamed and deleted.
func TestGroupExitChoice(t *testing.T) {
	u := routesFixture(t)
	u.snap.Update(func(s *Snapshot) { s.Settings.Routing.SetStrategy("ai", routes.ModeFixed, "hk") })
	u.cellTab().Set("")
	tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{})
	tt.Advance(time.Second)
	if err := tt.Click("AI 服务"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	press := func(label string) { t.Helper(); pickPolicy(t, tt, label) }
	press("直接连接")
	if q := u.shownSettings().Routing.Policy("ai"); !q.Direct || q.Mode != routes.ModeFixed || q.Fixed != "hk" {
		t.Errorf("the policy after going direct: %+v", q)
	}
	if !hasTextPart(tt, "节点策略会保留") || hasTextPart(tt, "当前网络打不开的网站") {
		t.Errorf("direct: %q", tt.Texts())
	}
	shot(t, tt, "routes-group-direct")
	if err := tt.Click("规则"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if _, ok := tt.AccessByRole(ui.RoleTextField, "路由组名字"); !ok {
		t.Error("a group that goes direct can't be renamed")
	}
	if items := moreItems(t, tt); !slices.Contains(items, "删除分组「AI 服务」") {
		t.Errorf("a group that goes direct can't be deleted: %q", items)
	}
	if err := tt.Click("出口"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	press("选定节点")
	if q := u.shownSettings().Routing.Policy("ai"); q.Direct || q.Fixed != "hk" {
		t.Errorf("the policy back on a node: %+v", q)
	}
	for _, id := range []string{"direct", "reject"} {
		u.openGroup(id)
		tt.Frame()
		tt.Advance(time.Second)
		if _, ok := tt.AccessByRole(ui.RoleMenuButton, "自动最快"); ok {
			t.Errorf("%s chooses an exit: %q", id, tt.Texts())
		}
	}
}

// dragOnto drags the row showing from onto the row showing to.
func dragOnto(t *testing.T, tt *ui.Tester, from, to string) {
	t.Helper()
	a, ok := tt.Find(from)
	if !ok {
		t.Fatalf("no %q: %q", from, tt.Texts())
	}
	b, ok := tt.Find(to)
	if !ok {
		t.Fatalf("no %q: %q", to, tt.Texts())
	}
	ax, ay := a.X+a.W/2, a.Y+a.H/2
	bx, by := b.X+b.W/2, b.Y+b.H/2
	tt.Press(ui.Point{X: ax, Y: ay}, 0)
	tt.Frame()
	for i := 1; i <= 4; i++ {
		tt.MoveTo(ui.Point{X: ax + (bx-ax)*float32(i)/4, Y: ay + (by-ay)*float32(i)/4})
		tt.Frame()
	}
	tt.Release(ui.Point{X: bx, Y: by})
	tt.Advance(200 * time.Millisecond)
}

// dragByGrip drags the row from by its grip, its left edge (groupGrip,
// provHandle), onto the row to.
func dragByGrip(t *testing.T, tt *ui.Tester, from, to string) {
	t.Helper()
	a, ok := tt.Find(from)
	if !ok {
		t.Fatalf("no %q: %q", from, tt.Texts())
	}
	b, ok := tt.Find(to)
	if !ok {
		t.Fatalf("no %q: %q", to, tt.Texts())
	}
	ax, ay := a.X+8, a.Y+a.H/2
	bx, by := b.X+b.W/2, b.Y+b.H/2
	tt.Press(ui.Point{X: ax, Y: ay}, 0)
	tt.Frame()
	for i := 1; i <= 4; i++ {
		tt.MoveTo(ui.Point{X: ax + (bx-ax)*float32(i)/4, Y: ay + (by-ay)*float32(i)/4})
		tt.Frame()
	}
	tt.Release(ui.Point{X: bx, Y: by})
	tt.Advance(200 * time.Millisecond)
}

// TestDragToReorder: a route group dragged onto another takes its place,
// and so does a rule set within its group; 直连 and 拦截 move too, only
// 其他流量 neither moves nor takes a place. The list says what the order
// means.
func TestDragToReorder(t *testing.T) {
	u := routesFixture(t)
	var g, first, second string
	u.snap.Update(func(s *Snapshot) {
		plan := &s.Settings.Routing
		g = plan.AddGroup(nil, "OpenAI")
		first = plan.AddRuleSet(nil, "ai", "宽的规则集", "https://x.example/a.yaml")
		second = plan.AddRuleSet(nil, "ai", "窄的规则集", "https://x.example/b.yaml")
	})
	tt := ui.NewTesterWith(u.view, 1060, 860, ui.TesterOptions{})
	tt.Advance(time.Second)
	if _, ok := tt.AccessByRole(ui.RoleButton, "从上到下匹配：第一个有规则能认出这个连接的路由组决定它走哪里，规则写得多具体都不改变这个顺序。拖动可以调整顺序。"); !ok {
		t.Errorf("no word on what the order means: %q", tt.Texts())
	}
	order := func() []string {
		var out []string
		for _, c := range u.shownSettings().Routing.Groups {
			out = append(out, c.ID)
		}
		return out
	}
	dragByGrip(t, tt, "OpenAI", "AI 服务")
	if got, want := order(), []string{routes.Default, routes.Reject, g, "ai", "media", "dev", "direct"}; !slices.Equal(got, want) {
		t.Errorf("after dragging up: %v, want %v", got, want)
	}
	shot(t, tt, "routes-reordered")
	dragByGrip(t, tt, "OpenAI", "开发")
	if got, want := order(), []string{routes.Default, routes.Reject, "ai", "media", "dev", g, "direct"}; !slices.Equal(got, want) {
		t.Errorf("after dragging down: %v, want %v", got, want)
	}
	dragByGrip(t, tt, "拦截", "开发")
	if got, want := order(), []string{routes.Default, "ai", "media", "dev", routes.Reject, g, "direct"}; !slices.Equal(got, want) {
		t.Errorf("after dragging 拦截 down: %v, want %v", got, want)
	}
	dragByGrip(t, tt, "拦截", "AI 服务")
	if got, want := order(), []string{routes.Default, routes.Reject, "ai", "media", "dev", g, "direct"}; !slices.Equal(got, want) {
		t.Errorf("after dragging 拦截 back to the top: %v, want %v", got, want)
	}
	dragByGrip(t, tt, "OpenAI", "直连")
	if got, want := order(), []string{routes.Default, routes.Reject, "ai", "media", "dev", "direct", g}; !slices.Equal(got, want) {
		t.Errorf("after dragging past 直连: %v, want %v", got, want)
	}
	shot(t, tt, "routes-reordered-fixed")
	before := order()
	dragByGrip(t, tt, "其他流量", "流媒体")
	dragByGrip(t, tt, "流媒体", "其他流量")
	if got := order(); !slices.Equal(got, before) {
		t.Errorf("the default route moved or gave up its place: %v", got)
	}
	dragByGrip(t, tt, "OpenAI", "直连") // back where the rest of the test has it
	dragByGrip(t, tt, "拦截", "直连")
	if got, want := order(), []string{routes.Default, "ai", "media", "dev", g, "direct", routes.Reject}; !slices.Equal(got, want) {
		t.Fatalf("back again: %v, want %v", got, want)
	}

	if err := tt.Click("AI 服务"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	sets := func() []string {
		var out []string
		for _, l := range routes.Lines(routes.Build(u.shownSettings().Routing, nil), nil) {
			if l.Set != "" {
				out = append(out, l.Set)
			}
		}
		return out
	}
	if got := sets(); !slices.Equal(got, []string{first, second}) {
		t.Fatalf("sets before: %v", got)
	}
	dragOnto(t, tt, "窄的规则集", "宽的规则集")
	if got := sets(); !slices.Equal(got, []string{second, first}) {
		t.Errorf("sets after dragging the second onto the first: %v", got)
	}
	a, _ := tt.Find("窄的规则集")
	b, _ := tt.Find("宽的规则集")
	if a.Y >= b.Y {
		t.Errorf("the list still shows the old order: %v %v", a, b)
	}
	dragOnto(t, tt, "窄的规则集", "Claude") // a service and a set are not one another's place
	if got := sets(); !slices.Equal(got, []string{second, first}) {
		t.Errorf("sets after a drag onto a service: %v", got)
	}
}

// TestHomeRoutesDrag: on 今日's route board the groups are dragged to
// reorder them as in the tab, 直连 and 拦截 too, and shown in the new
// order at once; a press that doesn't move still opens a group.
func TestHomeRoutesDrag(t *testing.T) {
	u := routesFixture(t)
	u.page.Set("")
	u.cellX().Set("routes")
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(2 * time.Second)
	above := func(a, b string) bool {
		t.Helper()
		ra, ok := tt.Find(a)
		rb, ok2 := tt.Find(b)
		if !ok || !ok2 {
			t.Fatalf("no %q or %q: %q", a, b, tt.Texts())
		}
		return ra.Y < rb.Y
	}
	order := func() []string { return u.shownSettings().Routing.GroupOrder() }
	dragByGrip(t, tt, "拦截", "流媒体")
	tt.Advance(time.Second) // the names glide to their rows
	if got, want := order(), []string{routes.Default, "ai", "media", routes.Reject, "dev", "direct"}; !slices.Equal(got, want) {
		t.Errorf("after dragging 拦截 onto 流媒体: %v, want %v", got, want)
	}
	if !above("AI 服务", "拦截") {
		t.Error("拦截 isn't shown below AI 服务")
	}
	dragByGrip(t, tt, "直连", "流媒体")
	tt.Advance(time.Second)
	if got, want := order(), []string{routes.Default, "ai", "direct", "media", routes.Reject, "dev"}; !slices.Equal(got, want) {
		t.Errorf("after dragging 直连 onto 流媒体: %v, want %v", got, want)
	}
	shot(t, tt, "home-routes-dragged")
	if u.cellSub().Peek() != "" {
		t.Errorf("a drag opened group %q", u.cellSub().Peek())
	}
	dragByGrip(t, tt, "AI 服务", "其他流量")
	if got, want := order(), []string{routes.Default, "ai", "direct", "media", routes.Reject, "dev"}; !slices.Equal(got, want) {
		t.Errorf("after a drop on 其他流量: %v", got)
	}
	r, _ := tt.Find("AI 服务")
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	if u.cellSub().Peek() != "ai" {
		t.Errorf("a click no longer opens the group: sub %q", u.cellSub().Peek())
	}
}

// inView tells whether the box is wholly inside a window h tall.
func inView(r ui.Rect, h float32) bool { return r.H > 0 && r.Y >= 0 && r.Y+r.H <= h }

// TestRoutesServicePage: a service of 分组规则 opens on a page of its own,
// in place of the list; 返回 and Escape go back to the list, and pressing
// the 分组规则 tab again does too.
func TestRoutesServicePage(t *testing.T) {
	u := routesFixture(t)
	u.selectGroup("ai")
	u.routes.svc.Set("openai")
	tt := ui.NewTester(u.view, 1060, 900)
	tt.Advance(time.Second)
	if !tt.HasText("*.openai.com") || tt.HasText("Gemini") || !tt.HasText("返回规则") {
		t.Fatalf("OpenAI's page: %q", tt.Texts())
	}
	if err := tt.Click("返回规则"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if u.routes.svc.Peek() != "" || !tt.HasText("Gemini") || tt.HasText("返回规则") {
		t.Fatalf("back: svc %q %q", u.routes.svc.Peek(), tt.Texts())
	}
	if err := tt.Click("Claude"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if u.routes.svc.Peek() != "claude" || tt.HasText("Gemini") || !tt.HasText("*.anthropic.com") {
		t.Fatalf("Claude's page: svc %q %q", u.routes.svc.Peek(), tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if u.routes.svc.Peek() != "" || u.page.Peek() != "routes" || !tt.HasText("Gemini") {
		t.Fatalf("Escape: svc %q page %q", u.routes.svc.Peek(), u.page.Peek())
	}
	if err := tt.Click("Claude"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.Click("规则"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if u.routes.svc.Peek() != "" {
		t.Errorf("the tab again: svc %q", u.routes.svc.Peek())
	}
	noUntracked(t, tt)
}

// TestRoutesMineStaysPut: 我添加的 opened from elsewhere comes into view,
// and its first rule doesn't move it to the top while the group shows.
// Shown again, the group lists it first.
func TestRoutesMineStaysPut(t *testing.T) {
	u := routesFixture(t)
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	u.openRoutes("ai", routes.MineID("ai"))
	tt.Frame()
	tt.Advance(time.Second)
	before, ok := tt.Find("我添加的")
	if !ok || !inView(before, 760) {
		t.Fatalf("我添加的 not in view: %v %v", before, ok)
	}
	typeInto(t, tt, "新规则", "example.org")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(time.Second)
	if got := u.shownSettings().Rules; len(got) != 1 || got[0].Service != "" || got[0].Route != "ai" {
		t.Fatalf("rules: %+v", got)
	}
	if after, _ := tt.Find("我添加的"); after.Y < before.Y-1 || after.Y > before.Y+1 {
		t.Errorf("我添加的 moved from y %.0f to %.0f", before.Y, after.Y)
	}
	if !inView(must(tt.Find("*.example.org")), 760) {
		t.Errorf("the new rule is out of view: %q", tt.Texts())
	}

	u.selectGroup(routes.Default)
	tt.Frame()
	u.selectGroup("ai")
	tt.Frame()
	tt.Frame()
	mine, _ := tt.Find("我添加的")
	openai, _ := tt.Find("OpenAI")
	if mine.Y >= openai.Y {
		t.Errorf("shown again, 我添加的 (y %.0f) is not above OpenAI (y %.0f)", mine.Y, openai.Y)
	}
	noUntracked(t, tt)
}

// TestRoutesNewServiceInView: a new service, listed last, comes into view.
func TestRoutesNewServiceInView(t *testing.T) {
	u := routesFixture(t)
	u.selectGroup("ai")
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	if err := tt.Click("＋ 新建服务"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if r, ok := tt.Find("新服务"); !ok || !inView(r, 760) {
		t.Errorf("新服务 not in view: %v %v", r, ok)
	}
}

func must(r ui.Rect, ok bool) ui.Rect { return r }

// TestPickNodes: 自动最快's range can be nodes ticked by hand. 挑选 lists
// every node, a click ticks one instead of fixing on it, and once done
// the list has only the ticked ones (#129).
func TestPickNodes(t *testing.T) {
	u := routesFixture(t)
	u.selectGroup("ai")
	u.cellTab().Set("") // the group's strategy
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	startPicking(t, tt, "全部")
	if !hasTextPart(tt, "勾选的节点就是范围") {
		t.Errorf("picking: %q", tt.Texts())
	}
	// On macOS PingFang pushes the second node past 760px: tick the
	// first, scroll the list to tick the second (the first is then under
	// the pinned column names), then scroll back up to click 完成.
	a, b := u.snap.Peek().Nodes[0], u.snap.Peek().Nodes[1]
	clickInGroup(t, tt, a.Display)
	tt.Advance(100 * time.Millisecond)
	tt.Wheel(ui.Point{X: 600, Y: 500}, 0, 200, false, 0)
	tt.Advance(time.Second) // a notch glides for 150 ms
	clickInGroup(t, tt, b.Display)
	tt.Advance(100 * time.Millisecond)
	q := u.policy("ai")
	if q.Mode != routes.ModeAuto || !slices.Equal(q.Nodes, []string{a.Name, b.Name}) {
		t.Fatalf("picked: %+v", q)
	}
	shot(t, tt, "routes-auto-picking")
	if !hasTextPart(tt, "已选 2") {
		t.Errorf("chip: %q", tt.Texts())
	}
	tt.Wheel(ui.Point{X: 600, Y: 500}, 0, -200, false, 0)
	tt.Advance(time.Second) // a notch glides for 150 ms
	if err := tt.Click("完成"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	shot(t, tt, "routes-auto-picked")
	// The list's rows, in the open group: the board has the nodes' names
	// in the hero and in the groups' list too.
	for _, n := range u.snap.Peek().Nodes {
		if want := n.Name == a.Name || n.Name == b.Name; func() bool { _, ok := inGroup(tt, n.Display); return ok }() != want {
			t.Errorf("%s shown: %v", n.Display, !want)
		}
	}
	// A pick that is gone is said.
	u.draftPolicy("ai", func(q *routes.Policy) { q.Nodes = append(q.Nodes, "gone‹x") })
	tt = ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	if !hasTextPart(tt, "有 1 个已不在订阅里") {
		t.Errorf("gone: %q", tt.Texts())
	}
	if w := u.policyWord(u.route("ai")); !strings.Contains(w, "3 个节点") {
		t.Errorf("in words: %q", w)
	}
}

// TestPickTestsWhatShows (#282): a click on a node of a ranged 自动最快
// fixes the group on it, and the list then holds the nodes out of the range
// too, which were never tested on the group's main target. The rows that
// show are tested (keepMeasured), and that is all: here every one of them
// fails, as nodes out of an AI group's range do on its API, and a failure
// still stays above the untested rows instead of bringing one more into
// view. It did bring one, and the list tested all its nodes, a screenful
// at a time, never standing still.
func TestPickTestsWhatShows(t *testing.T) {
	u, _ := scopeFixture(t)
	cc := u.snap.Peek().Nodes[0].Where.Place.Country
	inRange := 0
	for i := range u.snap.Peek().Nodes {
		n := &u.snap.Peek().Nodes[i]
		// Every route's main target has its entry, as the snapshot gives
		// them; the fixture's copies of a node share one map.
		n.Routes = map[string]NodeTest{"ai": {}}
		if n.Where.Place != nil && n.Where.Place.Country == cc {
			n.Routes["ai"] = NodeTest{Delay: 150 + 10*i, Tested: true}
			inRange++
		}
	}
	u.changePolicy("ai", func(q *routes.Policy) { q.Mode, q.Regions = routes.ModeAuto, []string{cc} })
	tt := ui.NewTester(u.view, 1060, 900)
	tt.Advance(time.Second)
	tt.Frame()
	if got := len(u.seen["window"].pings); got != inRange {
		t.Fatalf("自动最快 drew %d rows, want the %d in its range", got, inRange)
	}
	pick := u.seen["window"].pings[0]
	// What selectNode does to the plan, without the core it needs.
	u.changePolicy("ai", func(q *routes.Policy) { q.Mode, q.Fixed = routes.ModeFixed, pick })
	var rounds []int
	for range len(u.snap.Peek().Nodes) {
		tt.Frame()
		tt.Frame() // a list's rows are in the frame after the one that built them
		shown, n := u.seen["window"].pings, 0
		for i := range u.snap.Peek().Nodes {
			v := &u.snap.Peek().Nodes[i]
			if slices.Contains(shown, v.Name) && !v.Routes["ai"].Tested {
				v.Routes["ai"] = NodeTest{Tested: true} // a failure
				n++
			}
		}
		if n == 0 {
			break
		}
		rounds = append(rounds, n)
	}
	if len(rounds) != 1 || rounds[0] == 0 {
		t.Errorf("tests after the pick, frame by frame: %v; want the rows in view once (%d nodes, %d in range)", rounds, len(u.snap.Peek().Nodes), inRange)
	}
}

func TestPickNodesExcept(t *testing.T) {
	u := routesFixture(t)
	u.selectGroup("ai")
	u.cellTab().Set("") // the group's strategy
	tt := ui.NewTester(u.view, 1060, 900)
	tt.Advance(time.Second)
	click := func(text string) {
		t.Helper()
		if err := tt.Click(text); err != nil {
			t.Fatalf("%v: %q", err, tt.Texts())
		}
		tt.Advance(100 * time.Millisecond)
	}
	startPicking(t, tt, "全部")
	chooseIn(t, tt, "节点 挑选中", "排除所选")
	a, b := u.snap.Peek().Nodes[0], u.snap.Peek().Nodes[1]
	clickInGroup(t, tt, a.Display)
	tt.Advance(100 * time.Millisecond)
	if q := u.policy("ai"); !q.ExceptNodes || !slices.Equal(q.Nodes, []string{a.Name}) {
		t.Fatalf("node exclusion: %+v", q)
	}
	shot(t, tt, "routes-auto-excluding")
	if _, ok := tt.Find("已排除 1"); !ok {
		t.Fatalf("the count should say the picks are left out: %q", tt.Texts())
	}
	click("完成")
	_, hasA := inGroup(tt, a.Display)
	_, hasB := inGroup(tt, b.Display)
	if hasA || !hasB {
		t.Fatalf("nodes outside exclusion should be listed: %q", tt.Texts())
	}
	u.draftPolicy("ai", func(q *routes.Policy) { q.Nodes = append(q.Nodes, "gone‹x") })
	tt.Frame()
	if !hasTextPart(tt, "有 1 个排除项已不在订阅里") {
		t.Fatalf("missing exclusion: %q", tt.Texts())
	}
	if _, ok := tt.Find("已排除 2"); !ok {
		t.Fatalf("the count should say both are left out: %q", tt.Texts())
	}
	chooseIn(t, tt, "节点 已排除 2", "全部节点")
	if q := u.policy("ai"); q.ExceptNodes || len(q.Nodes) > 0 {
		t.Fatalf("all nodes should reset picks and exclusion: %+v", q)
	}
}

// TestScopeExceptProviders (#272): picked sources can be the ones left out.
// 排除所选 shows once one is picked, crosses the picked ones out and counts
// the others' nodes; 全部来源 starts over at 只用.
func TestScopeExceptProviders(t *testing.T) {
	u, _ := scopeFixture(t)
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	if tt.HasText("排除所选") {
		t.Error("排除所选 shows with no source picked")
	}
	pv := u.snap.Peek().Providers[slices.IndexFunc(u.snap.Peek().Providers, func(pv ProviderView) bool { return pv.Enabled })]
	u.changePolicy("ai", func(q *routes.Policy) { q.Providers = []string{pv.ID} })
	tt.Frame()
	tt.Advance(50 * time.Millisecond)
	chooseIn(t, tt, "来源 "+pv.Name, "排除所选")
	tt.Frame()
	q := u.policy("ai")
	if !q.ExceptProviders || !slices.Equal(q.Providers, []string{pv.ID}) {
		t.Fatalf("after 排除所选: %+v", q)
	}
	for _, n := range u.snap.Peek().Nodes {
		if q.FromProvider(n.Provider) == (n.Provider == pv.ID) {
			t.Errorf("node %s of %s: in range %v", n.Name, n.Provider, q.FromProvider(n.Provider))
		}
	}
	shot(t, tt, "routes-scope-except")
	// 全部来源 in the 来源 menu, which says what is left out.
	chooseIn(t, tt, "除了 "+pv.Name, "全部来源")
	if q := u.policy("ai"); q.ExceptProviders || len(q.Providers) > 0 {
		t.Errorf("after 全部: %+v", q)
	}
}

// TestRoutesSayWhatNeverMatches: the list is the order, so a rule a group
// above takes all of never matches; the page says so over the list, under
// the rule and right as one is added, and stops once the group is dragged
// above. 其他流量 takes no rules, its rules changing nothing.
func TestRoutesSayWhatNeverMatches(t *testing.T) {
	u := routesFixture(t)
	u.snap.Update(func(s *Snapshot) {
		s.Settings.Rules = []routes.UserRule{{Kind: routes.KindSuffix, Value: "api.openai.com", Route: "dev"}}
	})
	u.selectGroup("dev")
	u.routes.svc.Set(routes.MineID("dev"))
	tt := ui.NewTester(u.view, 1060, 1500)
	tt.Advance(time.Second)
	if !hasTextPart(tt, "你加的 1 条规则不会生效") {
		t.Fatalf("no word over the list: %q", tt.Texts())
	}
	if !hasTextPart(tt, "不会生效：上面「AI 服务 / OpenAI」的 *.openai.com 先匹配") {
		t.Errorf("no word under the rule: %q", tt.Texts())
	}
	shot(t, tt, "routes-never-matches")

	typeInto(t, tt, "新规则", "files.openai.com")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !hasTextPart(tt, "上面「AI 服务 / OpenAI」的 *.openai.com 先匹配。要它生效，把这个路由组拖到上面去。") || !hasTextPart(tt, "你加的 2 条规则不会生效") {
		t.Errorf("no word on the rule just added: %q", tt.Texts())
	}

	dragByGrip(t, tt, "开发", "AI 服务")
	tt.Advance(time.Second)
	if hasTextPart(tt, "不会生效") {
		t.Errorf("with 开发 above AI 服务: %q", tt.Texts())
	}

	// 国内网站 shows the hosts it leaves to 其他流量.
	for _, name := range []string{"直连", "国内网站"} {
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
	}
	if !hasTextPart(tt, "例外：*.googleapis.cn、*.xn--ngstr-lra8j.com 不走这里，交给「其他流量」") {
		t.Errorf("no word on 国内网站's exception: %q", tt.Texts())
	}
	shot(t, tt, "routes-mainland-exception")

	u.openGroup(routes.Default) // the hero names it too, in its line on the group it shows
	tt.Frame()
	tt.Advance(time.Second)
	if !hasTextPart(tt, "不能在这里加规则或服务") || hasTextPart(tt, "＋ 新建服务") {
		t.Errorf("其他流量 takes rules: %q", tt.Texts())
	}
	shot(t, tt, "routes-other-traffic")
}

// TestPickingKeepsOrder (#376): while a range is picked by hand, the list
// keeps the order it had when the picking began, however the results that
// come back rank the nodes; 完成 ranks them again.
func TestPickingKeepsOrder(t *testing.T) {
	u := routesFixture(t)
	u.selectGroup("ai")
	u.cellTab().Set("") // the group's strategy
	timed := func(delay func(i int) int) {
		for i := range u.snap.Peek().Nodes {
			u.snap.Update(func(s *Snapshot) { s.Nodes[i].Routes = map[string]NodeTest{"ai": {Delay: delay(i), Tested: true}} })
		}
	}
	rows := func(tt *ui.Tester) []string {
		type at struct {
			name string
			y    float32
		}
		var found []at
		for _, n := range u.snap.Peek().Nodes {
			if r, ok := inGroup(tt, n.Display); ok {
				found = append(found, at{n.Display, r.Y})
			}
		}
		slices.SortStableFunc(found, func(a, b at) int { return cmp.Compare(a.y, b.y) })
		var out []string
		for _, f := range found {
			out = append(out, f.name)
		}
		return out
	}
	n := len(u.snap.Peek().Nodes)
	timed(func(i int) int { return 100 + 10*i })
	tt := ui.NewTester(u.view, 1060, 1400)
	tt.Advance(time.Second)
	startPicking(t, tt, "全部")
	began := rows(tt)
	if len(began) < 2 || began[0] != u.snap.Peek().Nodes[0].Display {
		t.Fatalf("picking began with %q", began)
	}
	clickInGroup(t, tt, began[1])
	tt.Advance(100 * time.Millisecond)
	timed(func(i int) int { return 100 + 10*(n-i) }) // the results come back the other way round
	tt.Frame()
	if got := rows(tt); !slices.Equal(got, began) {
		t.Errorf("rows moved while picking:\n%q\nwas\n%q", got, began)
	}
	if err := tt.Click("完成"); err != nil {
		t.Fatal(err)
	}
	u.draftPolicy("ai", func(q *routes.Policy) { q.Nodes = nil }) // the whole range, to see its order
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if got := rows(tt); len(got) == 0 || got[0] != u.snap.Peek().Nodes[n-1].Display {
		t.Errorf("after 完成 the list ranks again, got %q", got)
	}
}

// TestOutOfRangeSaid (#377): a ranged 自动最快 says how many nodes its range
// leaves out and by which filter, the first that does, without listing them;
// a search that finds a node out of the range says why it isn't listed.
func TestOutOfRangeSaid(t *testing.T) {
	u := routesFixture(t)
	u.selectGroup("ai")
	u.cellTab().Set("") // the group's strategy
	cc := u.snap.Peek().Nodes[0].Where.Place.Country
	var in, out []NodeView
	for _, n := range u.snap.Peek().Nodes {
		if n.Where.Place != nil && n.Where.Place.Country == cc {
			in = append(in, n)
		} else {
			out = append(out, n)
		}
	}
	if len(in) < 2 || len(out) == 0 {
		t.Fatalf("fixture: %d in %s, %d out", len(in), cc, len(out))
	}
	// One node of the region picked by hand: the region's others are out
	// by the picks, the rest by the region, though they aren't picked either.
	u.changePolicy("ai", func(q *routes.Policy) {
		q.Mode, q.Regions, q.Nodes = routes.ModeAuto, []string{cc}, []string{in[0].Name}
	})
	tt := ui.NewTester(u.view, 1060, 1400)
	tt.Advance(time.Second)
	shot(t, tt, "routes-auto-out-of-range")
	want := fmt.Sprintf("范围外还有 %d 个节点：地区 %d · 未勾选 %d", len(out)+len(in)-1, len(out), len(in)-1)
	if !hasTextPart(tt, want) {
		t.Errorf("want %q: %q", want, tt.Texts())
	}
	for _, n := range out {
		if _, ok := inGroup(tt, n.Display); ok {
			t.Errorf("%s is listed", n.Display)
		}
	}
	// The picks left out instead (#370): the one picked is what's out.
	u.changePolicy("ai", func(q *routes.Policy) { q.ExceptNodes = true })
	tt.Frame()
	if want := fmt.Sprintf("范围外还有 %d 个节点：地区 %d · 已排除 1", len(out)+1, len(out)); !hasTextPart(tt, want) {
		t.Errorf("want %q: %q", want, tt.Texts())
	}
	u.cellQuery().Set(in[0].Display)
	tt.Frame()
	if want := fmt.Sprintf("「%s」不在范围内：已排除", in[0].Display); !hasTextPart(tt, want) {
		t.Errorf("want %q: %q", want, tt.Texts())
	}
	u.cellQuery().Set("")
	u.changePolicy("ai", func(q *routes.Policy) { q.ExceptNodes = false })
	tt.Frame()
	// A search that finds one node out of the range.
	var lone NodeView
	for _, n := range out {
		hits := 0
		for _, m := range u.snap.Peek().Nodes {
			if strings.Contains(strings.ToLower(m.Display), strings.ToLower(n.Display)) {
				hits++
			}
		}
		if hits == 1 {
			lone = n
			break
		}
	}
	if lone.Name == "" {
		t.Fatal("fixture: no node found alone by its name")
	}
	u.cellQuery().Set(lone.Display)
	tt.Frame()
	shot(t, tt, "routes-auto-found-out")
	if want := fmt.Sprintf("「%s」不在范围内：地区", lone.Display); !hasTextPart(tt, want) {
		t.Errorf("want %q: %q", want, tt.Texts())
	}
	if hasTextPart(tt, "范围外还有") {
		t.Errorf("the count is said while searching: %q", tt.Texts())
	}
	// Found and in the range: nothing to say.
	u.cellQuery().Set(in[0].Display)
	tt.Frame()
	if hasTextPart(tt, "不在范围内") {
		t.Errorf("an in-range hit is said to be out: %q", tt.Texts())
	}
}

// TestGroupGripDrags: in 路由组 open, a group is dragged to another's
// place by its grip, the row's left edge; the rest of the row is not a
// handle: a finger on it scrolls the list, and the mouse dragging it moves
// nothing.
func TestGroupGripDrags(t *testing.T) {
	onTablet(t)
	u := windowFixture(t)
	u.cellX().Set("routes")
	tt := ui.NewTesterWith(u.view, 1060, 520, ui.TesterOptions{})
	tt.Advance(2 * time.Second)
	rest, _, _ := u.matchOrder()
	order := func() string { return strings.Join(u.shownSettings().Routing.GroupOrder(), " ") }
	before := order()
	first, ok := tt.Find(rest[0].Name)
	if !ok {
		t.Fatalf("no %q in the list", rest[0].Name)
	}

	// A finger on the row's middle scrolls the list (short as it is here).
	// A row scrolled out above is laid out empty where it was, so the
	// scroll is read off a row that stays in view.
	probe, _ := tt.Find(rest[3].Name)
	tt.Wheel(ui.Point{X: first.X + 120, Y: first.Y + first.H/2}, 0, 300, false, 0)
	tt.Advance(time.Second)
	scrolled, _ := tt.Find(rest[3].Name)
	if scrolled.Y >= probe.Y {
		t.Fatalf("the list doesn't scroll at 520 tall: %v then %v", probe, scrolled)
	}
	x, y := scrolled.X+120, scrolled.Y+scrolled.H/2
	tt.FingerDown(ui.Point{X: x, Y: y})
	for i := 1; i <= 10; i++ {
		tt.FingerMove(ui.Point{X: x, Y: y + float32(i)*20})
		tt.Advance(16 * time.Millisecond)
	}
	tt.FingerUp(ui.Point{X: x, Y: y + 200})
	tt.Advance(time.Second)
	if back, _ := tt.Find(rest[0].Name); back != first || order() != before {
		t.Fatalf("a finger on the row didn't scroll the list back: %v (was %v), order %q", back, first, order())
	}

	a, _ := tt.Find(rest[0].Name)
	b, _ := tt.Find(rest[2].Name)
	drag := func(x float32) {
		tt.Press(ui.Point{X: x, Y: a.Y + a.H/2}, 0)
		for i := 1; i <= 12; i++ {
			tt.MoveTo(ui.Point{X: x, Y: a.Y + a.H/2 + float32(i)*(b.Y+b.H-4-a.Y-a.H/2)/12})
			tt.Advance(16 * time.Millisecond)
		}
		tt.Release(ui.Point{X: x, Y: b.Y + b.H - 4})
		tt.Advance(time.Second)
	}
	// The row's middle is no handle.
	drag(a.X + 120)
	if order() != before {
		t.Fatalf("dragging the row's middle reordered: %q", order())
	}
	// Its grip is.
	drag(a.X + 8)
	if order() == before {
		t.Fatal("dragging the grip didn't reorder")
	}
}

func TestRuleNamesTellKindsApart(t *testing.T) {
	got := ruleNames([]routes.Rule{{Kind: routes.KindGeo, Value: "private"}, {Kind: routes.KindGeoIP, Value: "private"}})
	if got[0] == got[1] || got[0] == "private" || got[1] == "private" {
		t.Errorf("two lists of one name read %q", got)
	}
	got = ruleNames([]routes.Rule{{Kind: routes.KindGeo, Value: "cn"}, {Kind: routes.KindGeoIP, Value: "CN"}})
	if got[0] == "cn" || got[1] == "CN" {
		t.Errorf("cn and CN read alike: %q", got)
	}
	got = ruleNames([]routes.Rule{{Kind: routes.KindSuffix, Value: "a.com"}, {Kind: routes.KindDomain, Value: "b.com"}})
	if got[0] != "*.a.com" || got[1] != "b.com" {
		t.Errorf("rules that read apart changed: %q", got)
	}
}

func TestServicesListedCountsMineWithRules(t *testing.T) {
	r := routes.Route{Services: []routes.Service{{ID: "a"}, {ID: "b"}, {Mine: true}}}
	if n := servicesListed(r); n != 2 {
		t.Errorf("empty 我添加的 counted: %d", n)
	}
	r.Services[2].Rules = []routes.Rule{{Kind: routes.KindDomain, Value: "x.com"}}
	if n := servicesListed(r); n != 3 {
		t.Errorf("我添加的 with a rule is a row, counted %d", n)
	}
}
