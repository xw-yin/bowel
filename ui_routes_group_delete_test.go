package main

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// groupDeleteFixture is deleteFixture with a rule of the user's in 流媒体
// too, which deleting AI 服务 must leave alone.
func groupDeleteFixture(t *testing.T) (*UI, string, routes.UserRule) {
	t.Helper()
	u, id := deleteFixture(t)
	other := routes.UserRule{Kind: routes.KindDomain, Value: "media.example.test", Route: "media"}
	u.snap.Update(func(s *Snapshot) { s.Settings.Rules = append(s.Settings.Rules, other) })
	return u, id, other
}

// groupIDs are the route groups' ids, in order.
func groupIDs(s settings.Settings) []string {
	var ids []string
	for _, g := range routes.Build(s.Routing, s.Rules) {
		ids = append(ids, g.ID)
	}
	return ids
}

// serviceGroup is the group service id is in, "" for none.
func serviceGroup(s settings.Settings, id string) string {
	for _, g := range routes.Build(s.Routing, s.Rules) {
		for _, sv := range g.Services {
			if sv.ID == id {
				return g.ID
			}
		}
	}
	return ""
}

// askGroupDelete opens AI 服务's 删除分组 dialog and checks what it says.
func askGroupDelete(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := chooseMore(tt, "删除分组「AI 服务」"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Advance(100 * time.Millisecond)
	for _, want := range []string{"删除「AI 服务」？", "分组的服务和规则会交给另一个分组，流量从那里出去。", "服务交给", "其他流量", "连同我加的 3 条规则、1 个服务一起删除", "取消"} {
		if !tt.HasText(want) {
			t.Errorf("the dialog lacks %q: %q", want, tt.Texts())
		}
	}
}

// TestGroupDeleteCancel: 删除分组 names the group, what of the user's is
// in it and where its services go; 取消 leaves every group, service and
// rule as it was.
func TestGroupDeleteCancel(t *testing.T) {
	u, _, _ := groupDeleteFixture(t)
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	before := u.settingsNow()
	askGroupDelete(t, tt)
	// Ticked and pointed elsewhere, then let go: still nothing changes.
	if err := tt.Click("连同我加的 3 条规则、1 个服务一起删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	after := u.settingsNow()
	if !reflect.DeepEqual(after.Routing, before.Routing) || !slices.Equal(after.Rules, before.Rules) {
		t.Errorf("取消 changed the routing:\n%+v %+v\nwas\n%+v %+v", after.Routing, after.Rules, before.Routing, before.Rules)
	}
	if tt.HasText("删除「AI 服务」？") || u.routes.group.Peek() != "ai" {
		t.Errorf("after 取消: on %q, %q", u.routes.group.Peek(), tt.Texts())
	}
	noUntracked(t, tt)
}

// TestGroupDeleteHandsOver: confirmed, 删除分组 takes the group alone and
// hands what was in it to the group chosen; the other groups and the
// user's rules elsewhere stay.
func TestGroupDeleteHandsOver(t *testing.T) {
	u, id, other := groupDeleteFixture(t)
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	before := u.settingsNow()
	askGroupDelete(t, tt)
	choose(t, tt, "服务交给", "流媒体")
	if err := tt.Click("删除"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	s := u.settingsNow()
	want := slices.DeleteFunc(groupIDs(before), func(g string) bool { return g == "ai" })
	if got := groupIDs(s); !slices.Equal(got, want) {
		t.Errorf("groups %q, want %q", got, want)
	}
	if g := serviceGroup(s, id); g != "media" {
		t.Errorf("合成服务 is in %q, want media", g)
	}
	var routesOf []string
	for _, r := range s.Rules {
		routesOf = append(routesOf, r.Value+"→"+r.Route)
	}
	if wantR := []string{longRule + "→media", keepRule + "→media", "other.example.test→media", other.Value + "→media"}; !slices.Equal(routesOf, wantR) {
		t.Errorf("rules %q, want %q", routesOf, wantR)
	}
	if u.routes.group.Peek() != "media" {
		t.Errorf("left on %q", u.routes.group.Peek())
	}
}

// TestGroupDeleteDrops: with what the user put in it ticked, 删除分组 takes
// that too; built-in services still move, and rules elsewhere stay.
func TestGroupDeleteDrops(t *testing.T) {
	u, id, other := groupDeleteFixture(t)
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	before := u.settingsNow()
	var builtins []string
	for _, g := range routes.Build(before.Routing, before.Rules) {
		if g.ID == "ai" {
			for _, sv := range g.Services {
				if sv.Builtin {
					builtins = append(builtins, sv.ID)
				}
			}
		}
	}
	if len(builtins) == 0 {
		t.Fatal("AI 服务 has no built-in service to hand over")
	}
	askGroupDelete(t, tt)
	if err := tt.Click("连同我加的 3 条规则、1 个服务一起删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("删除"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	s := u.settingsNow()
	if slices.Contains(groupIDs(s), "ai") || len(groupIDs(s)) != len(groupIDs(before))-1 {
		t.Errorf("groups %q, from %q", groupIDs(s), groupIDs(before))
	}
	if g := serviceGroup(s, id); g != "" {
		t.Errorf("合成服务 stayed, in %q", g)
	}
	for _, b := range builtins {
		if g := serviceGroup(s, b); g != routes.Default {
			t.Errorf("built-in %s is in %q, want %s", b, g, routes.Default)
		}
	}
	if !slices.Equal(s.Rules, []routes.UserRule{other}) {
		t.Errorf("rules %+v, want only %+v", s.Rules, other)
	}
}

// TestRuleSetDeleteCount: 删除服务 of a rule set says how many rules it
// has, which are in its file rather than the settings; 取消 keeps it.
func TestRuleSetDeleteCount(t *testing.T) {
	u, id := ruleSetFixture(t)
	u.selectGroup("ai")
	u.pushService(id)
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	before := u.settingsNow()
	if err := chooseServiceMore(tt, "删除服务「global」"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Advance(100 * time.Millisecond)
	for _, want := range []string{"删除服务「global」？", "它的 349 条规则会一起删除，匹配它们的连接改按其他规则走。"} {
		if !tt.HasText(want) {
			t.Errorf("the dialog lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	if after := u.settingsNow(); !reflect.DeepEqual(after.Routing, before.Routing) || !slices.Equal(after.Rules, before.Rules) {
		t.Errorf("取消 changed the routing: %+v", after.Routing)
	}
	if err := chooseServiceMore(tt, "删除服务「global」"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	if err := tt.Click("删除服务"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	if g := serviceGroup(u.settingsNow(), id); g != "" {
		t.Errorf("the rule set stayed, in %q", g)
	}
}
