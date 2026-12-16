package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
)

// TestHeroShowsChosenRoute: with a route group chosen for it, the hero is
// that group's: its name, its node in use, its share; and 换节点 opens
// 主控 at the group's own nodes and strategy.
func TestHeroShowsChosenRoute(t *testing.T) {
	onTablet(t)
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Settings.HeroRoute = "ai" })
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	shot(t, tt, "hero-route-ai")
	if got := u.heroRoute(); got != "ai" {
		t.Fatalf("hero shows %q", got)
	}
	for _, want := range []string{"正在接管 ·", "AI 服务", "从这里出去", "洛杉矶 VPS", "来自 自建"} {
		if !hasTextPart(tt, want) {
			t.Errorf("hero lacks %q: %q", want, tt.Texts())
		}
	}

	// 换节点 opens 主控 itself, at the group's nodes and strategy.
	if err := tt.Click("换节点"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(2 * time.Second)
	shot(t, tt, "hero-route-ai-expanded")
	if u.home.x.Peek() != "hero" {
		t.Fatalf("换节点 opened %q %q", u.home.x.Peek(), u.home.sub.Peek())
	}
	for _, want := range []string{"洛杉矶 VPS", "约占今日 8% 的流量", "AI 服务", "自动最快", "用延迟最低的节点"} {
		if !hasTextPart(tt, want) {
			t.Errorf("expanded hero lacks %q: %q", want, tt.Texts())
		}
	}
	if _, ok := tt.AccessByRole(ui.RoleTextField, "搜索节点"); !ok { // its placeholder is no text of the window's
		t.Errorf("expanded hero lacks 搜索节点: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// TestHeroStrategyMenu: the board's 主控 has the buttons that change the
// exit: another node, the fastest, or none.
func TestHeroStrategyMenu(t *testing.T) {
	onTablet(t)
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	for _, w := range []string{"换节点", "自动选最快", "直接连接"} {
		if !tt.HasText(w) {
			t.Errorf("no %q among %q", w, tt.Texts())
		}
	}
	noUntracked(t, tt)
}

// TestHeroDirectRoute: a group chosen for the hero that goes without a
// node says so, and offers to go by a node again.
func TestHeroDirectRoute(t *testing.T) {
	onTablet(t)
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) {
		i := slices.IndexFunc(s.Routes, func(r RouteView) bool { return r.ID == "media" })
		s.Routes[i].Direct, s.Routes[i].Node = true, ""
		s.Settings.HeroRoute = "media"
	})
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	for _, want := range []string{"流媒体", "直接连接", "流媒体 的流量不经过节点，约占 52%。"} {
		if !hasTextPart(tt, want) {
			t.Errorf("hero lacks %q: %q", want, tt.Texts())
		}
	}
	u.home.x.Set("hero")
	tt.Frame()
	tt.Advance(2 * time.Second)
	if !hasTextPart(tt, "改为走节点") {
		t.Errorf("expanded hero lacks 改为走节点: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// TestHeroRouteFallsBack: a group chosen for the hero that is gone, or
// that has no exit to choose, leaves the hero the default route's.
func TestHeroRouteFallsBack(t *testing.T) {
	for _, chosen := range []string{"", "g9", "direct", "reject"} {
		u := fixtureUI()
		u.editSnap(func(s *Snapshot) { s.Settings.HeroRoute = chosen })
		tt := ui.NewTester(u.view, 1060, 760)
		tt.Advance(time.Second)
		if got := u.heroRoute(); got != routes.Default {
			t.Errorf("%q: hero shows %q", chosen, got)
		}
		if !hasTextPart(tt, "其他流量") || !hasTextPart(tt, "香港 03 IPLC") {
			t.Errorf("%q: not the default route's hero: %q", chosen, tt.Texts())
		}
		noUntracked(t, tt)
	}
}

// TestHeroRoutePicker: the hero's title lists the groups it can show, and
// choosing one shows it from then on; choosing the default route clears
// the choice.
func TestHeroRoutePicker(t *testing.T) {
	onTablet(t)
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	if err := tt.Click("换一个路由组显示"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	shot(t, tt, "hero-route-menu")
	menu := tt.Menu()
	for _, want := range []string{"其他流量", "AI 服务", "流媒体", "开发"} {
		if !slices.Contains(menu, want) {
			t.Errorf("menu lacks %q: %q", want, menu)
		}
	}
	for _, not := range []string{"直连", "拦截"} {
		if slices.Contains(menu, not) {
			t.Errorf("menu offers %q: %q", not, menu)
		}
	}
	if err := tt.ChooseMenuItem("AI 服务"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if got := u.shownSettings().HeroRoute; got != "ai" {
		t.Fatalf("chose %q", got)
	}
	if !hasTextPart(tt, "洛杉矶 VPS") {
		t.Errorf("hero after choosing: %q", tt.Texts())
	}

	if err := tt.Click("换一个路由组显示"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if err := tt.ChooseMenuItem("其他流量"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if got := u.shownSettings().HeroRoute; got != "" {
		t.Errorf("default route chosen as %q, want none", got)
	}
	noUntracked(t, tt)
}

// TestFixOpensTheGroup: a broken group's notice opens that group, the
// one the hero shows or another.
func TestFixOpensTheGroup(t *testing.T) {
	u := fixtureUI()
	u.page.Set("home")
	u.editSnap(func(s *Snapshot) { s.Settings.HeroRoute = "ai" })
	u.issueAction("fix:ai")
	if !u.drawer.open.Peek() || u.drawer.rid.Peek() != "ai" {
		t.Errorf("fix:ai: the drawer on %q", u.drawer.rid.Peek())
	}
	u.issueAction("fix:default")
	if u.drawer.rid.Peek() != routes.Default {
		t.Errorf("fix:default: the drawer on %q", u.drawer.rid.Peek())
	}
}

// TestPhoneVPNFollowsTakeover: the phone's VPN line says whether it is up
// as taking over turns.
func TestPhoneVPNFollowsTakeover(t *testing.T) {
	defer i18n.Set(i18n.Lang())
	i18n.Set("zh-CN")
	u := snapUI()
	u.editSnap(func(s *Snapshot) { s.Takeover.On = false })
	tt := ui.NewTester(func() { u.phoneVPNSection(palette()) }, 400, 200)
	tt.Advance(time.Second)
	if !tt.HasText("未连接") {
		t.Fatalf("off: %q", tt.Texts())
	}
	u.editSnap(func(s *Snapshot) { s.Takeover.On = true })
	tt.Advance(time.Second)
	if !tt.HasText("已连接") || tt.HasText("未连接") {
		t.Errorf("on: %q", tt.Texts())
	}
	noUntracked(t, tt)
}
