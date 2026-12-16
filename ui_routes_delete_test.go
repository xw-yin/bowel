package main

import (
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

const (
	longRule = "a-long-synthetic-rule-name-for-a-narrow-window.example.test"
	keepRule = "keep.example.test"
)

// deleteFixture is AI 服务 with a service of the user's, 合成服务, of two
// rules, beside a rule in the group's 我添加的; the service's page is open.
func deleteFixture(t *testing.T) (*UI, string) {
	t.Helper()
	u := routesFixture(t)
	var id string
	u.snap.Update(func(s *Snapshot) {
		id = s.Settings.Routing.AddService(s.Settings.Rules, "ai", "合成服务")
		s.Settings.Rules = append(s.Settings.Rules,
			routes.UserRule{Kind: routes.KindDomain, Value: longRule, Route: "ai", Service: id},
			routes.UserRule{Kind: routes.KindDomain, Value: keepRule, Route: "ai", Service: id},
			routes.UserRule{Kind: routes.KindDomain, Value: "other.example.test", Route: "ai"},
		)
	})
	u.selectGroup("ai")
	u.pushService(id)
	return u, id
}

// routingOf is what deleting may change: the plan and the user's rules.
func routingOf(s settings.Settings) (routes.Plan, []routes.UserRule) {
	return s.Routing, s.Rules
}

// rowButton is the button label on the row that shows text.
func rowButton(t *testing.T, tt *ui.Tester, text, label string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(text)
	if !ok {
		t.Fatalf("no %q: %q", text, tt.Texts())
	}
	mid := r.Y + r.H/2
	for _, a := range tt.AccessAll() {
		b := a.Bounds
		if a.Role == ui.RoleButton && a.Name == label && b.W > 0 && b.Y <= mid && mid <= b.Y+b.H+8 && b.Y+b.H/2 >= r.Y-8 {
			return b
		}
	}
	t.Fatalf("no %q on the row of %q", label, text)
	return ui.Rect{}
}

func clickRect(tt *ui.Tester, r ui.Rect) {
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Advance(100 * time.Millisecond)
}

// TestDeleteMenuNamesWhat: the service's 更多 on its own header names the
// service and stays separate from the group's 更多.
func TestDeleteMenuNamesWhat(t *testing.T) {
	u, _ := deleteFixture(t)
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	groupItems := moreItems(t, tt)
	if !slices.Contains(groupItems, "删除分组「AI 服务」") {
		t.Errorf("group 更多 lacks 删除分组「AI 服务」: %q", groupItems)
	}
	if slices.Contains(groupItems, "删除服务「合成服务」") || slices.Contains(groupItems, "删除分组") {
		t.Errorf("group 更多 mixed service or bare delete: %q", groupItems)
	}
	svcItems := serviceMoreItems(t, tt)
	if !slices.Contains(svcItems, "删除服务「合成服务」") {
		t.Errorf("service 更多 lacks 删除服务「合成服务」: %q", svcItems)
	}
	if slices.Contains(svcItems, "删除分组「AI 服务」") || slices.Contains(svcItems, "删除服务") {
		t.Errorf("service 更多 mixed group or bare delete: %q", svcItems)
	}
}

// TestServiceDeleteAsks: 删除服务 asks first, naming the service and its
// rules; 取消 keeps everything, and the delete takes the service and its
// rules alone.
func TestServiceDeleteAsks(t *testing.T) {
	u, id := deleteFixture(t)
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	plan, rules := routingOf(u.settingsNow())
	if err := chooseServiceMore(tt, "删除服务「合成服务」"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Advance(100 * time.Millisecond)
	for _, want := range []string{"删除服务「合成服务」？", "它的 2 条规则会一起删除", "取消", "删除服务"} {
		if !tt.HasText(want) && !hasTextPart(tt, want) {
			t.Errorf("the dialog lacks %q: %q", want, tt.Texts())
		}
	}
	if p, r := routingOf(u.settingsNow()); !reflect.DeepEqual(p, plan) || !slices.Equal(r, rules) {
		t.Fatalf("deleted before it was confirmed: %+v %+v", p, r)
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	if p, r := routingOf(u.settingsNow()); !reflect.DeepEqual(p, plan) || !slices.Equal(r, rules) {
		t.Errorf("取消 changed the routing: %+v %+v", p, r)
	}
	if hasTextPart(tt, "删除服务「合成服务」？") || u.routes.svc.Peek() != id {
		t.Errorf("after 取消: open %q, %q", u.routes.svc.Peek(), tt.Texts())
	}

	if err := chooseServiceMore(tt, "删除服务「合成服务」"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	if err := tt.Click("删除服务"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	s := u.settingsNow()
	if slices.ContainsFunc(s.Routing.Services, func(c routes.ServiceConf) bool { return c.ID == id }) {
		t.Errorf("the service stayed: %+v", s.Routing.Services)
	}
	if want := rules[len(rules)-1:]; !slices.Equal(s.Rules, want) {
		t.Errorf("rules %+v, want %+v", s.Rules, want)
	}
	if u.routes.svc.Peek() != "" {
		t.Errorf("still on the gone service's page")
	}
	noUntracked(t, tt)
}

// TestRuleDeleteAsks: a rule's 删除 asks first, showing the whole rule and
// its service; 取消 keeps it, and the delete takes that rule alone.
func TestRuleDeleteAsks(t *testing.T) {
	u, _ := deleteFixture(t)
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	_, rules := routingOf(u.settingsNow())
	clickRect(tt, rowButton(t, tt, keepRule, "删除"))
	for _, want := range []string{"删除「合成服务」里的这条规则？", "取消", "删除规则"} {
		if !tt.HasText(want) {
			t.Errorf("the dialog lacks %q: %q", want, tt.Texts())
		}
	}
	if r := u.settingsNow().Rules; !slices.Equal(r, rules) {
		t.Fatalf("deleted before it was confirmed: %+v", r)
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	if r := u.settingsNow().Rules; !slices.Equal(r, rules) || tt.HasText("删除规则") {
		t.Errorf("取消: rules %+v, %q", r, tt.Texts())
	}

	clickRect(tt, rowButton(t, tt, longRule, "删除"))
	if !tt.HasText(longRule) || !tt.HasText("删除规则") {
		t.Fatalf("the dialog doesn't show the rule: %q", tt.Texts())
	}
	if err := tt.Click("删除规则"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	if want := []routes.UserRule{rules[1], rules[2]}; !slices.Equal(u.settingsNow().Rules, want) {
		t.Errorf("rules %+v, want %+v", u.settingsNow().Rules, want)
	}
	noUntracked(t, tt)
}

// TestRuleActionsBesideName: a rule's 编辑 and 删除 come right after what
// it matches, on the desktop and on a phone, and a long rule wraps with them
// still in the window.
func TestRuleActionsBesideName(t *testing.T) {
	for _, w := range []float32{1060, phoneW} {
		u, _ := deleteFixture(t)
		tt := ui.NewTester(u.view, w, 760)
		tt.Advance(time.Second)
		text, _ := tt.Find(keepRule)
		edit := rowButton(t, tt, keepRule, "编辑")
		// keepRule is 17 letters of a 12.5 px monospace face: about 130 px.
		if gap := edit.X - text.X; gap > 160 {
			t.Errorf("width %v: 编辑 is %v px after the rule's start", w, gap)
		}
		del := rowButton(t, tt, longRule, "删除")
		if del.X+del.W > w {
			t.Errorf("width %v: 删除 of the long rule out of the window at %v", w, del)
		}
	}
}

// TestRuleDeleteShots renders the service page, a rule's 删除 and 删除服务
// at a desktop's and a phone's width, light and dark, into MOHO_SHOTS: the
// same steps on main show what changed.
func TestRuleDeleteShots(t *testing.T) {
	if os.Getenv("MOHO_SHOTS") == "" {
		t.Skip("MOHO_SHOTS not set")
	}
	for _, dark := range []bool{false, true} {
		for _, size := range []struct {
			name string
			w, h float32
		}{{"desktop", 1060, 760}, {"phone", phoneW, phoneH}} {
			name := size.name + map[bool]string{false: "-light", true: "-dark"}[dark]
			u, _ := deleteFixture(t)
			tt := ui.NewTesterWith(u.view, size.w, size.h, ui.TesterOptions{Dark: dark})
			tt.Advance(time.Second)
			shot(t, tt, "rule-delete-"+name+"-1-rules")
			clickRect(tt, rowButton(t, tt, longRule, "删除"))
			shot(t, tt, "rule-delete-"+name+"-2-rule")
			if tt.Click("取消") == nil { // main deleted it at once, with no dialog
				tt.Advance(100 * time.Millisecond)
			}
			// The menu is the system's, not in the image: what it lists is
			// TestDeleteMenuNamesWhat's.
			if chooseServiceMore(tt, "删除服务「合成服务」") == nil {
				tt.Advance(100 * time.Millisecond)
				shot(t, tt, "rule-delete-"+name+"-3-service")
			}
		}
	}
}
