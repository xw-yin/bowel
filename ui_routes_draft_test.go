package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// draftFixture is the 路由组 page on AI 服务's strategy. applies counts the
// changes the page has sent to the settings, each of which the app saves
// and, for these, reloads the core's config for (changeRouting, applyDraft);
// saved is the group's policy in the settings, a draft aside.
func draftFixture(t *testing.T, h float32) (u *UI, tt *ui.Tester, applies func() int, saved func() routes.Policy) {
	t.Helper()
	u = routesFixture(t)
	u.selectGroup("ai")
	u.cellTab().Set("") // the group's strategy
	tt = ui.NewTester(u.view, 1060, h)
	tt.Advance(time.Second)
	start := u.overSeq
	return u, tt, func() int { return u.overSeq - start }, func() routes.Policy { return u.shownSettings().Routing.Policy("ai") }
}

// orderFixture is draftFixture with AI 服务 in 顺序选择 already, on the
// nodes at, in that order: saved, so that nothing is unapplied yet.
func orderFixture(t *testing.T, at ...int) (u *UI, tt *ui.Tester, applies func() int, names []string) {
	t.Helper()
	u = routesFixture(t)
	for _, i := range at {
		names = append(names, u.snap.Peek().Nodes[i].Name)
	}
	u.snap.Update(func(s *Snapshot) {
		s.Settings.Routing.ChangePolicy("ai", func(q *routes.Policy) { q.Mode, q.Order = routes.ModeOrder, slices.Clone(names) })
	})
	u.selectGroup("ai")
	u.cellTab().Set("")
	tt = ui.NewTester(u.view, 1060, 1100)
	tt.Advance(time.Second)
	start := u.overSeq
	return u, tt, func() int { return u.overSeq - start }, names
}

func clickText(t *testing.T, tt *ui.Tester, s string) {
	t.Helper()
	if err := tt.Click(s); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Advance(200 * time.Millisecond)
}

// pickPolicy chooses strategy s from the open group's menu of them.
func pickPolicy(t *testing.T, tt *ui.Tester, s string) {
	t.Helper()
	for _, now := range policyTypes("ai") {
		if b, ok := tt.AccessByRole(ui.RoleMenuButton, now[1]); ok {
			tt.ClickAt(ui.Point{X: b.Bounds.X + b.Bounds.W/2, Y: b.Bounds.Y + b.Bounds.H/2})
			tt.Advance(200 * time.Millisecond)
			if err := tt.ChooseMenuItem(s); err != nil {
				t.Fatalf("%s: %v: %q", s, err, tt.Menu())
			}
			tt.Advance(time.Second)
			return
		}
	}
	t.Fatalf("no menu of strategies: %q", tt.Texts())
}

// TestRouteDraftAppliesOnce (#460): the first switch to 顺序选择 and every
// change of its list are the group's draft. Nothing reaches the settings,
// so the core's config is not reloaded, until 应用更改, which is one change.
func TestRouteDraftAppliesOnce(t *testing.T) {
	u, tt, applies, saved := draftFixture(t, 1100)
	if tt.HasText("应用更改") || tt.HasText("未应用") {
		t.Fatalf("a bar with nothing changed: %q", tt.Texts())
	}
	pickPolicy(t, tt, "顺序选择")
	if q := u.policy("ai"); q.Mode != routes.ModeOrder || len(q.Order) != 1 {
		t.Fatalf("the page after 顺序选择: %+v", q)
	}
	if q := saved(); q.Mode == routes.ModeOrder || len(q.Order) != 0 || applies() != 0 {
		t.Fatalf("顺序选择 was applied at once: %+v, %d changes", q, applies())
	}
	if !tt.HasText("应用更改") || !tt.HasText("放弃更改") || !hasTextPart(tt, "连接会断开一次") || !tt.HasText("未应用") {
		t.Fatalf("no bar saying what applying does, or no mark in the list: %q", tt.Texts())
	}
	// Two more nodes, the first moved down, one removed: four changes.
	first := u.policy("ai").Order[0]
	var add []NodeView
	for _, n := range u.snap.Peek().Nodes {
		if n.Name != first && len(add) < 2 {
			add = append(add, n)
		}
	}
	for _, n := range add {
		clickInGroup(t, tt, n.Display)
		tt.Advance(200 * time.Millisecond)
	}
	if got, want := u.policy("ai").Order, []string{first, add[0].Name, add[1].Name}; !slices.Equal(got, want) {
		t.Fatalf("added: %q, want %q", got, want)
	}
	clickText(t, tt, "下移") // the first row's
	if got, want := u.policy("ai").Order, []string{add[0].Name, first, add[1].Name}; !slices.Equal(got, want) {
		t.Fatalf("moved down: %q, want %q", got, want)
	}
	clickText(t, tt, "移除") // the first row's
	want := []string{first, add[1].Name}
	if got := u.policy("ai").Order; !slices.Equal(got, want) {
		t.Fatalf("removed: %q, want %q", got, want)
	}
	if q := saved(); applies() != 0 || q.Mode == routes.ModeOrder || len(q.Order) != 0 {
		t.Fatalf("before 应用更改: %d changes, saved %+v", applies(), q)
	}
	shot(t, tt, "routes-draft-bar")
	clickText(t, tt, "应用更改")
	if q := saved(); applies() != 1 || q.Mode != routes.ModeOrder || !slices.Equal(q.Order, want) {
		t.Fatalf("after 应用更改: %d changes, saved %+v", applies(), q)
	}
	if tt.HasText("应用更改") || tt.HasText("未应用") || len(u.routes.drafts.Peek()) != 0 {
		t.Fatalf("the bar stays after applying: %q", tt.Texts())
	}
	// Applied, the list changes as a draft again.
	clickText(t, tt, "移除")
	if applies() != 1 || !tt.HasText("应用更改") || len(u.policy("ai").Order) != 1 || len(saved().Order) != 2 {
		t.Fatalf("a change after applying: %d changes, page %+v, saved %+v", applies(), u.policy("ai"), saved())
	}
}

// TestRouteDraftDiscard: 自动最快's range is the draft's too. 放弃更改 puts
// back what is in effect, and a draft changed back to that is no draft.
func TestRouteDraftDiscard(t *testing.T) {
	u, regions := scopeFixture(t)
	tt := ui.NewTester(u.view, 1060, 900)
	tt.Advance(time.Second)
	start := u.overSeq
	saved := func() routes.Policy { return u.shownSettings().Routing.Policy("ai") }
	chooseScope(t, tt, "地区", regionMenuLabel(regions[0]))
	var pv ProviderView
	for _, p := range u.snap.Peek().Providers {
		if p.Enabled {
			pv = p
			break
		}
	}
	chooseScope(t, tt, "来源", pv.Name)
	if q := u.policy("ai"); !slices.Equal(q.Regions, regions[:1]) || !slices.Equal(q.Providers, []string{pv.ID}) {
		t.Fatalf("the page: %+v", q)
	}
	if q := saved(); u.overSeq != start || q.Scoped() || !tt.HasText("应用更改") {
		t.Fatalf("the range was applied at once: %+v", q)
	}
	clickText(t, tt, "放弃更改")
	if q := u.policy("ai"); u.overSeq != start || q.Scoped() || tt.HasText("应用更改") || len(u.routes.drafts.Peek()) != 0 {
		t.Fatalf("after 放弃更改: %+v, %q", q, tt.Texts())
	}
	// A region chosen and taken back: nothing left to apply.
	chooseScope(t, tt, "地区", regionMenuLabel(regions[0]))
	if !tt.HasText("应用更改") {
		t.Fatal("no bar for a region")
	}
	chooseIn(t, tt, "地区 "+regions[0], regionMenuLabel(regions[0]))
	if tt.HasText("应用更改") || u.drafted("ai") || u.overSeq != start {
		t.Fatalf("a draft that changes nothing still shows: %q", tt.Texts())
	}
	// Picked nodes: ticked and unticked in another order is the same range.
	a, b := u.snap.Peek().Nodes[0].Name, u.snap.Peek().Nodes[1].Name
	u.snap.Update(func(s *Snapshot) {
		s.Settings.Routing.ChangePolicy("ai", func(q *routes.Policy) { q.Nodes = []string{a, b} })
	})
	u.draftPolicy("ai", func(q *routes.Policy) { q.Nodes = toggled(q.Nodes, a) })
	if !u.drafted("ai") {
		t.Fatal("unticking a node is no draft")
	}
	u.draftPolicy("ai", func(q *routes.Policy) { q.Nodes = toggled(q.Nodes, a) })
	if u.drafted("ai") {
		t.Fatalf("ticked again, still a draft: %+v", u.policy("ai"))
	}
}

// TestRouteDraftInstantEdits: what reloads nothing is still done at once,
// with a draft pending or not, and neither applies the draft nor loses it.
func TestRouteDraftInstantEdits(t *testing.T) {
	u, tt, applies, saved := draftFixture(t, 900)
	pickPolicy(t, tt, "选定节点")
	if q := saved(); applies() != 1 || q.Mode != routes.ModeFixed || tt.HasText("应用更改") {
		t.Fatalf("选定节点 with no draft: %d changes, %+v", applies(), q)
	}
	pickPolicy(t, tt, "自动最快")
	if q := saved(); applies() != 2 || q.Mode != routes.ModeAuto || tt.HasText("应用更改") {
		t.Fatalf("自动最快 with no draft: %d changes, %+v", applies(), q)
	}
	// A draft: 顺序选择 for the first time, and a second node.
	pickPolicy(t, tt, "顺序选择")
	first := u.policy("ai").Order[0]
	other := u.snap.Peek().Nodes[slices.IndexFunc(u.snap.Peek().Nodes, func(n NodeView) bool { return n.Name != first })]
	clickInGroup(t, tt, other.Display)
	tt.Advance(200 * time.Millisecond)
	order := []string{first, other.Name}
	if applies() != 2 || !slices.Equal(u.policy("ai").Order, order) {
		t.Fatalf("the draft: %d changes, %+v", applies(), u.policy("ai"))
	}
	// Another strategy is chosen at once. The switch to 顺序选择 is no
	// longer the draft's; its list of two is, and stays to be applied.
	pickPolicy(t, tt, "选定节点")
	if q := saved(); applies() != 3 || q.Mode != routes.ModeFixed || len(q.Order) != 0 {
		t.Fatalf("选定节点 over a draft: %d changes, saved %+v", applies(), q)
	}
	if q := u.policy("ai"); q.Mode != routes.ModeFixed || !slices.Equal(q.Order, order) || !tt.HasText("应用更改") {
		t.Fatalf("the draft after 选定节点: %+v, %q", q, tt.Texts())
	}
	// Choosing by download speed is at once too.
	u.changePolicy("ai", func(q *routes.Policy) { q.DownloadEvery = 6 })
	if q := saved(); applies() != 4 || q.DownloadEvery != 6 || len(q.Order) != 0 || !u.drafted("ai") {
		t.Fatalf("download over a draft: %d changes, saved %+v", applies(), q)
	}
	tt.Frame()
	clickText(t, tt, "应用更改")
	if q := saved(); applies() != 5 || q.Mode != routes.ModeFixed || q.DownloadEvery != 6 || !slices.Equal(q.Order, order) || u.drafted("ai") {
		t.Fatalf("applied: %d changes, saved %+v", applies(), q)
	}

	// 顺序选择 and back, with only the node it was seeded with: no draft.
	u, tt, applies, saved = draftFixture(t, 900)
	pickPolicy(t, tt, "顺序选择")
	pickPolicy(t, tt, "自动最快")
	if q := saved(); applies() != 0 || q.Mode == routes.ModeOrder || u.drafted("ai") || tt.HasText("应用更改") {
		t.Fatalf("顺序选择 and back: %d changes, saved %+v, page %+v", applies(), q, u.policy("ai"))
	}
	// Once the group has a list, the strategy is a selector's position.
	u.snap.Update(func(s *Snapshot) {
		s.Settings.Routing.ChangePolicy("ai", func(q *routes.Policy) { q.Order = []string{first} })
	})
	tt.Frame()
	pickPolicy(t, tt, "顺序选择")
	if q := saved(); applies() != 1 || q.Mode != routes.ModeOrder || u.drafted("ai") {
		t.Fatalf("顺序选择 with a list: %d changes, saved %+v", applies(), q)
	}
}

// TestRouteDraftKeepsOtherChanges: a draft is only of what it changed.
// What the settings got meanwhile, from the CLI or MCP or another edit,
// is there after 应用更改; a draft the settings caught up with, or whose
// group is gone, is forgotten.
func TestRouteDraftKeepsOtherChanges(t *testing.T) {
	u, tt, applies, saved := draftFixture(t, 900)
	a, b := u.snap.Peek().Nodes[0].Name, u.snap.Peek().Nodes[1].Name
	u.draftPolicy("ai", func(q *routes.Policy) { q.Regions = []string{"JP"} })
	// From elsewhere: this group's own strategy, its picked nodes and
	// direct, another group's range, and a group renamed.
	elsewhere := func(fn func(*settings.Settings)) {
		next := u.shownSettings().Clone()
		fn(&next)
		u.snap.Update(func(s *Snapshot) { s.Settings = next })
		u.over.Set(nil) // as the app's next snapshot has them
		tt.Frame()
	}
	elsewhere(func(s *settings.Settings) {
		s.Routing.ChangePolicy("ai", func(q *routes.Policy) {
			q.Mode, q.Fixed, q.DownloadEvery, q.Nodes = routes.ModeFixed, a, 12, []string{a, b}
		})
		s.Routing.ChangePolicy("media", func(q *routes.Policy) { q.Regions = []string{"US"} })
		s.Routing.RenameGroup("ai", "机器人")
		s.MixedPort = 7999
	})
	if q := u.policy("ai"); q.Mode != routes.ModeFixed || q.Fixed != a || !slices.Equal(q.Regions, []string{"JP"}) || !slices.Equal(q.Nodes, []string{a, b}) {
		t.Fatalf("the page with both: %+v", q)
	}
	if !u.drafted("ai") || applies() != 0 {
		t.Fatalf("the draft after a change from elsewhere: %v, %d changes", u.drafted("ai"), applies())
	}
	clickText(t, tt, "应用更改")
	s := u.shownSettings()
	if q := saved(); applies() != 1 || !slices.Equal(q.Regions, []string{"JP"}) || q.Mode != routes.ModeFixed || q.Fixed != a || q.DownloadEvery != 12 || !slices.Equal(q.Nodes, []string{a, b}) {
		t.Fatalf("applied over the change from elsewhere: %+v", q)
	}
	if q := s.Routing.Policy("media"); !slices.Equal(q.Regions, []string{"US"}) || s.MixedPort != 7999 || u.route("ai").ID == "" {
		t.Fatalf("other settings: media %+v, port %d", q, s.MixedPort)
	}

	// The same field changed in both: the draft's, as the page showed it.
	u.draftPolicy("ai", func(q *routes.Policy) { q.Regions = []string{"JP", "SG"} })
	elsewhere(func(s *settings.Settings) {
		s.Routing.ChangePolicy("ai", func(q *routes.Policy) { q.Regions = []string{"HK"} })
	})
	if q := u.policy("ai"); !slices.Equal(q.Regions, []string{"JP", "SG"}) || !tt.HasText("应用更改") {
		t.Fatalf("the page: %+v", q)
	}
	// The settings come to what the draft says: nothing left to apply.
	elsewhere(func(s *settings.Settings) {
		s.Routing.ChangePolicy("ai", func(q *routes.Policy) { q.Regions = []string{"SG", "JP"} })
	})
	if u.drafted("ai") || tt.HasText("应用更改") {
		t.Fatalf("a draft the settings already have: %q", tt.Texts())
	}

	// A group deleted under its draft takes the draft with it.
	u.snap.Update(func(s *Snapshot) { s.Settings.Routing.AddGroup(nil, "临时") })
	order := u.snap.Peek().Settings.Routing.GroupOrder()
	id := order[slices.IndexFunc(order, func(id string) bool { return !slices.Contains(settings.Defaults.Routing.GroupOrder(), id) })]
	u.draftPolicy(id, func(q *routes.Policy) { q.Regions = []string{"JP"} })
	if !u.drafted(id) {
		t.Fatal("no draft for the new group")
	}
	before := u.overSeq
	elsewhere(func(s *settings.Settings) { s.Routing.DeleteGroup(s.Rules, id, routes.Default) })
	u.applyDraft(id)
	if u.drafted(id) || len(u.routes.drafts.Peek()) != 0 || u.overSeq != before {
		t.Fatalf("a deleted group's draft: %v, %d changes", u.routes.drafts.Peek(), u.overSeq-before)
	}
}

// TestDraftOnto: only the fields a draft changed go on the policy there is.
func TestDraftOnto(t *testing.T) {
	base := routes.Policy{Mode: routes.ModeAuto, Regions: []string{"JP"}, Order: []string{"a"}}
	cur := clonePolicy(base)
	cur.Order = []string{"b", "a"}
	now := routes.Policy{Mode: routes.ModeFixed, Fixed: "x", Regions: []string{"US"}, Nodes: []string{"n"}, ExceptNodes: true, Order: []string{"a", "c"}, Direct: true, DownloadEvery: 6}
	got := draftOnto(now, base, cur)
	want := clonePolicy(now)
	want.Order = []string{"b", "a"}
	if !draftSame(got, want) || got.Fixed != "x" || !got.Direct || got.DownloadEvery != 6 || got.Mode != routes.ModeFixed {
		t.Errorf("order only: %+v", got)
	}
	// The first switch to 顺序选择 is the draft's; any other strategy is not.
	cur.Mode = routes.ModeOrder
	if got := draftOnto(now, base, cur); got.Mode != routes.ModeOrder {
		t.Errorf("mode: %+v", got)
	}
	base.Mode, cur.Mode = routes.ModeOrder, routes.ModeAuto
	if got := draftOnto(now, base, cur); got.Mode != routes.ModeFixed {
		t.Errorf("a draft never leaves 顺序选择: %+v", got)
	}
	// The policy given is not written through.
	got.Order[0] = "z"
	if now.Order[0] != "a" || cur.Order[0] != "b" {
		t.Error("draftOnto shares a list")
	}
}

// TestRouteDraftSurvivesLeaving: another group opened, or the detail shut,
// neither applies a draft nor loses it. The list marks the group, and the
// bar is there when it is opened again.
func TestRouteDraftSurvivesLeaving(t *testing.T) {
	u, tt, applies, saved := draftFixture(t, 900)
	pickPolicy(t, tt, "顺序选择")
	u.openGroup("media")
	tt.Frame()
	tt.Advance(time.Second)
	if applies() != 0 || !u.drafted("ai") || saved().Mode == routes.ModeOrder {
		t.Fatalf("leaving the group: %d changes, draft %v", applies(), u.drafted("ai"))
	}
	if tt.HasText("应用更改") || !tt.HasText("未应用") {
		t.Fatalf("another group shows the bar, or the list has no mark: %q", tt.Texts())
	}
	u.cellSub().Set("")
	u.cellX().Set("") // the detail shut, the board as it was
	tt.Frame()
	tt.Advance(time.Second)
	if applies() != 0 || !u.drafted("ai") {
		t.Fatalf("closing the detail: %d changes, draft %v", applies(), u.drafted("ai"))
	}
	u.openRoutes("ai", "")
	u.cellTab().Set("")
	tt.Frame()
	tt.Advance(time.Second)
	if q := u.policy("ai"); q.Mode != routes.ModeOrder || !tt.HasText("应用更改") || applies() != 0 {
		t.Fatalf("back in the group: %+v, %q", q, tt.Texts())
	}
}

// TestOrderDragAndKeys: a row of 顺序选择's list is dragged by its grip
// onto another's place, and moved from the keyboard by ↑ and ↓, the focus
// staying on the row; 应用更改 is pressed from the keyboard too. All of it
// is the draft's.
func TestOrderDragAndKeys(t *testing.T) {
	u, tt, applies, names := orderFixture(t, 1, 2, 3)
	order := func() []string { return u.policy("ai").Order }
	row := func(i int) ui.Rect {
		t.Helper()
		// A row of the order is read with its place before its name.
		n, _ := u.node(names[i])
		for _, a := range tt.AccessAll() {
			if a.Bounds.X >= routeListW && a.Bounds.W > 0 && strings.Contains(a.Name, " "+n.Display+" ") && a.Name[0] >= '1' && a.Name[0] <= '9' {
				return a.Bounds
			}
		}
		t.Fatalf("no row for %s: %q", n.Display, tt.Texts())
		return ui.Rect{}
	}
	drag := func(x float32, from, to ui.Rect) {
		y0, y1 := from.Y+from.H/2, to.Y+to.H/2
		tt.Press(ui.Point{X: x, Y: y0}, 0)
		for i := 1; i <= 8; i++ {
			tt.MoveTo(ui.Point{X: x, Y: y0 + float32(i)*(y1-y0)/8})
			tt.Advance(16 * time.Millisecond)
		}
		tt.Release(ui.Point{X: x, Y: y1})
		tt.Advance(300 * time.Millisecond)
	}
	// The grip is at the row's left edge; the list's own left edge is the
	// tabs' above it.
	tab, ok := tt.Find("出口")
	if !ok {
		t.Fatal("no tabs")
	}
	left := tab.X - paneX
	a, c := row(0), row(2)
	drag(a.X+a.W/2, c, a) // the row's middle is no handle
	if !slices.Equal(order(), names) {
		t.Fatalf("dragging a row's middle reordered: %q", order())
	}
	drag(left+10, c, a)
	if want := []string{names[2], names[0], names[1]}; !slices.Equal(order(), want) {
		t.Fatalf("the last dragged onto the first: %q, want %q", order(), want)
	}
	drag(left+10, row(2), row(0)) // names[2] is first now, down onto the second, names[0]
	if want := []string{names[0], names[2], names[1]}; !slices.Equal(order(), want) {
		t.Fatalf("the first dragged onto the second: %q, want %q", order(), want)
	}
	if applies() != 0 || !tt.HasText("应用更改") || !slices.Equal(u.shownSettings().Routing.Policy("ai").Order, names) {
		t.Fatalf("a drag was applied at once: %d changes", applies())
	}
	shot(t, tt, "routes-draft-dragged")
	u.discardDraft("ai")
	tt.Frame()

	// From the keyboard: the focus on the first row's ↓, pressed twice.
	// The row goes to the end, where it has no ↓ and the focus is on its ↑.
	u.focusOrder("ai", names[0], "down")
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	if !tt.Focused("下移") {
		t.Fatal("the first row's ↓ doesn't take the focus")
	}
	y := func() float32 {
		t.Helper()
		r, ok := focusedRect(tt)
		if !ok {
			t.Fatal("nothing has the focus")
		}
		return r.Y
	}
	y0 := y()
	tt.Key(0, ui.KeyEnter)
	tt.Advance(300 * time.Millisecond)
	if want := []string{names[1], names[0], names[2]}; !slices.Equal(order(), want) {
		t.Fatalf("↓ once: %q, want %q", order(), want)
	}
	y1 := y()
	if !tt.Focused("下移") || y1 <= y0 {
		t.Fatalf("the focus didn't follow the row down: at %v, was %v", y1, y0)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Advance(300 * time.Millisecond)
	if want := []string{names[1], names[2], names[0]}; !slices.Equal(order(), want) {
		t.Fatalf("↓ twice: %q, want %q", order(), want)
	}
	if !tt.Focused("上移") || y() <= y1 {
		t.Fatalf("at the end the focus isn't on the row's ↑: at %v, was %v", y(), y1)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Advance(300 * time.Millisecond)
	if want := []string{names[1], names[0], names[2]}; !slices.Equal(order(), want) || !tt.Focused("上移") {
		t.Fatalf("↑ once: %q, want %q", order(), want)
	}
	if applies() != 0 {
		t.Fatalf("moving from the keyboard applied: %d changes", applies())
	}
	// Tab goes on to the bar; 应用更改 is pressed with Enter.
	for i := 0; i < 400 && !tt.Focused("应用更改"); i++ {
		tt.Key(0, ui.KeyTab)
		tt.Advance(20 * time.Millisecond)
	}
	if !tt.Focused("应用更改") {
		t.Fatal("Tab never reaches 应用更改")
	}
	tt.Key(ui.Shift, ui.KeyTab)
	tt.Advance(20 * time.Millisecond)
	if !tt.Focused("放弃更改") {
		t.Fatal("放弃更改 isn't before 应用更改 for the keyboard")
	}
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyEnter)
	tt.Advance(300 * time.Millisecond)
	if want := []string{names[1], names[0], names[2]}; applies() != 1 || !slices.Equal(u.shownSettings().Routing.Policy("ai").Order, want) || tt.HasText("应用更改") {
		t.Fatalf("应用更改 from the keyboard: %d changes, %q", applies(), u.shownSettings().Routing.Policy("ai").Order)
	}
}

// TestTVStrategyAppliesAtOnce: a TV's list of a group's nodes has no draft
// to apply, so 顺序选择 there is set at once, as it was.
func TestTVStrategyAppliesAtOnce(t *testing.T) {
	asTV(t)
	u := windowFixture(t)
	u.snap.Update(func(s *Snapshot) { s.Settings = settings.Defaults.Clone() })
	tt := tvShot(t, u, "tvn-draft")
	var r RouteView
	for _, g := range u.phoneGroupsShown() {
		if u.tvCanPick(g) && !g.Direct {
			r = g
			break
		}
	}
	u.tvs().pick.Set(r.ID)
	tt.Frame()
	tvSettle(tt)
	start := u.overSeq
	clickText(t, tt, "顺序选择")
	tvSettle(tt)
	if q := u.shownSettings().Routing.Policy(r.ID); q.Mode != routes.ModeOrder || u.overSeq != start+1 || u.drafted(r.ID) {
		t.Fatalf("顺序选择 on a TV: saved %+v, %d changes, draft %v", q, u.overSeq-start, u.drafted(r.ID))
	}
}

// focusedRect is where the element with the keyboard focus shows.
func focusedRect(tt *ui.Tester) (ui.Rect, bool) {
	for _, a := range tt.AccessAll() {
		if a.Focused {
			return a.Bounds, true
		}
	}
	return ui.Rect{}, false
}
