package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// TestPhoneRoutesFullHeight: expanding 路由组 on a phone fills the entire
// board (from the top under the status bar down to the tab bar) with no
// blank strip above or squeezed strips below, both on the list and inside
// a group; folding puts the board back.
func TestPhoneRoutesFullHeight(t *testing.T) {
	u, tt := phoneFixture(t)
	m, okM := tt.Find(phoneCellName("map"))
	hero, okH := tt.Find(phoneCellName("hero"))
	if !okM || !okH {
		t.Fatalf("board cells missing: map=%v hero=%v", okM, okH)
	}
	boardTop := m.Y
	boardBottom := hero.Y + hero.H
	boardH := boardBottom - boardTop

	// Expand 路由组 from the home board.
	u.phoneExpand("routes")
	phoneSettle(tt)
	shot(t, tt, "phone-routes-full-list")

	rc, ok := tt.Find(phoneCellName("routes"))
	if !ok {
		t.Fatalf("routes cell not found: %q", tt.Texts())
	}
	if rc.Y > boardTop+1 || rc.H < boardH-1 {
		t.Errorf("routes cell = %v, want full board top=%.1f height=%.1f", rc, boardTop, boardH)
	}
	// Collapsed cells have zero height and are hidden from accessibility while routes fills the board.
	for _, hidden := range []string{"谁在用", "刚刚"} {
		if _, ok := tt.AccessNamed(hidden); ok {
			t.Errorf("collapsed cell %q still in accessibility tree with routes full-screen", hidden)
		}
		if r, ok := tt.Find(hidden); ok && r.H > 0.5 {
			t.Errorf("collapsed cell %q still has height %v with routes full-screen", hidden, r.H)
		}
	}
	// Head sits near the top of the board, not pushed down under a blank strip.
	head, ok := tt.Find("按顺序匹配")
	if !ok {
		t.Fatalf("no list header: %q", tt.Texts())
	}
	if head.Y-boardTop > 60 {
		t.Errorf("list header at Y=%.1f (boardTop=%.1f): blank gap above routes", head.Y, boardTop)
	}

	// Opening a group keeps the full board height too.
	u.phoneOpenCell("routes", "ai")
	phoneSettle(tt)
	shot(t, tt, "phone-routes-full-group")
	rc2, ok := tt.Find(phoneCellName("routes"))
	if !ok || rc2.Y > boardTop+1 || rc2.H < boardH-1 {
		t.Errorf("group view cell = %v, want full board top=%.1f height=%.1f", rc2, boardTop, boardH)
	}

	// Folding restores the normal board.
	u.phoneEscape()
	phoneSettle(tt)
	if u.home.x.Peek() != "" {
		t.Fatalf("after escape: x = %q, want empty", u.home.x.Peek())
	}
	if !tt.HasText("谁在用") || !tt.HasText("刚刚") {
		t.Errorf("board cells did not return after folding: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// TestPhoneRoutesRowPickNode: in the phone's 路由组 list, each group that
// chooses an exit has a 44+ DIP exit button on its row that opens a quick
// node picker sheet without entering the group. Picking a node pins it and
// closes the sheet; picking 自动最快 switches back; groups on Direct can
// switch straight to a node; non-exit groups (拦截, 直连) show no picker.
func TestPhoneRoutesRowPickNode(t *testing.T) {
	u, tt := phoneFixture(t)
	u.phoneExpand("routes")
	phoneSettle(tt)

	// Non-exit groups have no exit picker button.
	for _, name := range []string{"拦截", "直连"} {
		if _, ok := tt.Find("换「" + name + "」的节点"); ok {
			t.Errorf("non-exit group %q should not offer a node picker button", name)
		}
	}

	// Switchable group's exit button takes a finger (>= ctlTouch tall).
	aiBtn, ok := tt.Find("换「AI 服务」的节点")
	if !ok {
		t.Fatalf("no exit picker button on AI 服务 row: %q", tt.Texts())
	}
	if aiBtn.H < ctlTouch-0.5 {
		t.Errorf("AI 服务 exit button height = %.1f, want >= %d", aiBtn.H, ctlTouch)
	}
	if aiBtn.X+aiBtn.W > 390+0.5 {
		t.Errorf("AI 服务 exit button overflows phone width: %v", aiBtn)
	}

	// Tapping the exit button opens the quick node picker without entering the group.
	if err := tt.Click("换「AI 服务」的节点"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	shot(t, tt, "phone-routes-quick-node-sheet")

	if !u.phone.nodePickOpen.Peek() || u.phone.nodePickGroup.Peek() != "ai" {
		t.Fatalf("quick sheet state: open=%v group=%q", u.phone.nodePickOpen.Peek(), u.phone.nodePickGroup.Peek())
	}
	if u.home.sub.Peek() != "" {
		t.Fatalf("tapping row exit button entered group detail %q", u.home.sub.Peek())
	}
	if !tt.HasText("自动最快") || !tt.HasText("东京 01") {
		t.Fatalf("quick sheet missing expected options: %q", tt.Texts())
	}

	// Pick a specific node directly from the sheet.
	if err := tt.Click("东京 01"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	shot(t, tt, "phone-routes-after-pick")

	if u.phone.nodePickOpen.Peek() {
		t.Errorf("sheet stayed open after picking a node")
	}
	if u.home.x.Peek() != "routes" || u.home.sub.Peek() != "" {
		t.Errorf("after pick: x=%q sub=%q, want routes list", u.home.x.Peek(), u.home.sub.Peek())
	}
	q := u.shownSettings().Routing.Policy("ai")
	if q.Mode != routes.ModeFixed || !strings.Contains(q.Fixed, "东京 01") {
		t.Errorf("ai policy after pick = %+v, want fixed on 东京 01", q)
	}
	// Row updates immediately to show 东京 01 and 固定节点.
	if !hasTextPart(tt, "固定节点") {
		t.Errorf("row did not update strategy to 固定节点: %q", tt.Texts())
	}

	// Reopen and switch back to 自动最快.
	if err := tt.Click("换「AI 服务」的节点"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	if err := tt.Click("自动最快"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	q = u.shownSettings().Routing.Policy("ai")
	if q.Mode != routes.ModeAuto || q.Follow {
		t.Errorf("ai policy after 自动最快 = %+v, want ModeAuto", q)
	}

	// Escape closes only the quick node sheet, keeping 路由组 open.
	if err := tt.Click("换「AI 服务」的节点"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	tt.Key(0, ui.KeyEscape)
	phoneSettle(tt)
	if u.phone.nodePickOpen.Peek() {
		t.Errorf("Escape did not close quick node sheet")
	}
	if u.home.x.Peek() != "routes" {
		t.Errorf("Escape folded routes cell instead of only closing quick sheet: x=%q", u.home.x.Peek())
	}

	// A group currently set to Direct can still switch straight to a node.
	u.changeRouting(func(s *settings.Settings) {
		s.Routing.ChangePolicy("ai", func(p *routes.Policy) { p.Direct = true })
	}, nil)
	phoneSettle(tt)
	if err := tt.Click("换「AI 服务」的节点"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	if err := tt.Click("新加坡 01"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	q = u.shownSettings().Routing.Policy("ai")
	if q.Direct || q.Mode != routes.ModeFixed || !strings.Contains(q.Fixed, "新加坡 01") {
		t.Errorf("direct group after pick = %+v, want Direct=false ModeFixed 新加坡 01", q)
	}

	// 策略与规则 in the sheet header navigates into the group's detail.
	if err := tt.Click("换「流媒体」的节点"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	if err := tt.Click("策略与规则"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	if u.phone.nodePickOpen.Peek() || u.home.sub.Peek() != "media" {
		t.Errorf("策略与规则: open=%v sub=%q, want false/media", u.phone.nodePickOpen.Peek(), u.home.sub.Peek())
	}
	noUntracked(t, tt)
}

// TestPhoneRoutesQuickSheetSearch: with more than 6 nodes, the quick node
// picker shows a search box that filters by node name and shows an empty
// message when nothing matches.
func TestPhoneRoutesQuickSheetSearch(t *testing.T) {
	u := fixtureUI()
	// Add extra nodes so the list exceeds the search threshold (>6 choices).
	u.editSnap(func(s *Snapshot) {
		for i := 1; i <= 8; i++ {
			name := fmt.Sprintf("日本 大阪 %02d::p1", i)
			s.Nodes = append(s.Nodes, NodeView{
				Name: name, Display: fmt.Sprintf("日本 大阪 %02d", i),
				Type: "vmess", Provider: "p1", Tested: true, Delay: 70 + i*5,
			})
		}
	})
	tt := ui.NewTester(u.view, 390, 800)
	tt.SetInsets(32, 0, 16, 0)
	phoneSettle(tt)
	u.phoneExpand("routes")
	phoneSettle(tt)

	if err := tt.Click("换「AI 服务」的节点"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	if !tt.HasText("搜索节点") {
		t.Fatalf("search box missing for >6 nodes: %q", tt.Texts())
	}
	if err := tt.Click("搜索节点"); err != nil {
		t.Fatal(err)
	}
	tt.Type("大阪 03")
	phoneSettle(tt)
	if !tt.HasText("日本 大阪 03") || tt.HasText("日本 大阪 01") {
		t.Errorf("search did not filter list: %q", tt.Texts())
	}
	tt.Type("xyz-none")
	phoneSettle(tt)
	if !tt.HasText("没有符合条件的节点") {
		t.Errorf("unmatched search missing empty state: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// TestPhoneRoutesRowPickImported: under an imported config, selectable
// groups get the row exit button and open their members in the quick sheet;
// non-selectable groups (url-test) do not.
func TestPhoneRoutesRowPickImported(t *testing.T) {
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) {
		s.Imported = &ImportedView{
			Provider: "p1", Name: "SubConfig", Rules: 120,
			Groups: []GroupView{
				{
					Name: "Proxy", Kind: "select", Selectable: true, Now: "HK-01", Rules: 40,
					Members: []MemberView{
						{Name: "HK-01", Tested: true, Delay: 42},
						{Name: "JP-02", Tested: true, Delay: 88},
					},
				},
				{
					Name: "Auto", Kind: "url-test", Selectable: false, Now: "HK-01", Rules: 10,
					Members: []MemberView{{Name: "HK-01", Tested: true, Delay: 42}},
				},
			},
		}
		s.Routes = []RouteView{
			{ID: "r1", Name: "Proxy", Group: "Proxy", Rules: 40},
			{ID: "r2", Name: "Auto", Group: "Auto", Rules: 10},
		}
	})
	tt := ui.NewTester(u.view, 390, 800)
	tt.SetInsets(32, 0, 16, 0)
	phoneSettle(tt)
	u.phoneExpand("routes")
	phoneSettle(tt)

	if _, ok := tt.Find("换「Auto」的节点"); ok {
		t.Errorf("non-selectable imported group Auto should not show exit picker")
	}
	if err := tt.Click("换「Proxy」的节点"); err != nil {
		t.Fatalf("selectable imported group Proxy missing exit picker: %v", err)
	}
	phoneSettle(tt)
	if !tt.HasText("HK-01") || !tt.HasText("JP-02") {
		t.Errorf("imported quick sheet missing members: %q", tt.Texts())
	}
	if err := tt.Click("JP-02"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	if u.phone.nodePickOpen.Peek() {
		t.Errorf("imported quick sheet stayed open after click")
	}
	noUntracked(t, tt)
}

// TestPhoneRoutesRowWorstCaseLayout: long group name and long node name on
// a narrow 360dp phone keep both the group button and exit button inside
// the viewport without overlapping.
func TestPhoneRoutesRowWorstCaseLayout(t *testing.T) {
	u := fixtureUI()
	longNode := "美国 洛杉矶 01 IEPL 超长专线节点名称测试"
	u.editSnap(func(s *Snapshot) {
		s.Nodes = append(s.Nodes, NodeView{
			Name: longNode + "::p1", Display: longNode, Type: "trojan", Provider: "p1", Tested: true, Delay: 195,
		})
		for i := range s.Routes {
			if s.Routes[i].ID == "ai" {
				s.Routes[i].Name = "非常长的自定义路由组名称测试"
				s.Routes[i].Node = longNode + "::p1"
			}
		}
	})
	tt := ui.NewTester(u.view, 360, 800)
	tt.SetInsets(32, 0, 16, 0)
	phoneSettle(tt)
	u.phoneExpand("routes")
	phoneSettle(tt)
	shot(t, tt, "phone-routes-worst-case")

	left, okL := tt.Find("非常长的自定义路由组名称测试")
	right, okR := tt.Find("换「非常长的自定义路由组名称测试」的节点")
	if !okL || !okR {
		t.Fatalf("worst-case row buttons missing: left=%v right=%v texts=%q", okL, okR, tt.Texts())
	}
	if right.X+right.W > 360+0.5 {
		t.Errorf("exit button overflows 360dp width: %v", right)
	}
	if left.X+left.W > right.X+1 {
		t.Errorf("group button %v overlaps exit button %v", left, right)
	}
	if left.W < 100 {
		t.Errorf("group button squeezed too narrow: %v", left)
	}
	noUntracked(t, tt)
}
