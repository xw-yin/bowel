package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// popClick presses the button named name: in the light's popover, where
// the pill may show the same words as its own.
func popClick(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	a, ok := tt.AccessByRole(ui.RoleButton, name)
	if !ok || a.Bounds.W == 0 {
		t.Fatalf("no button %q: %q", name, tt.Texts())
	}
	tt.ClickAt(ui.Point{X: a.Bounds.X + a.Bounds.W/2, Y: a.Bounds.Y + a.Bounds.H/2})
}

// A partly working light says what is wrong, and opens on a click to the
// issue whole: the pill shortens to fit, the popover does not.
func TestStatePillShowsWhy(t *testing.T) {
	for _, dark := range []bool{false, true} {
		u := fixtureUI()
		u.editSnap(func(s *Snapshot) { s.State = StateDegraded })
		u.editSnap(func(s *Snapshot) {
			s.Issue = &Issue{Level: "warn", Short: "节点不通", Text: "AI 服务：Ohio 测速失败", Detail: "连着两次没测通 api.openai.com。流量可能还能走，换一个节点或者等下一轮测速。", Action: "activity", Label: "查看"}
		})
		tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: dark})
		tt.Advance(time.Second)
		if slices.Contains(tt.Texts(), u.snap.Peek().Issue.Detail) {
			t.Fatal("the detail shows before the light is clicked")
		}
		if r, ok := tt.Find("AI 服务：Ohio 测速失败"); !ok || r.Y > 50 {
			t.Fatalf("the pill doesn't say the issue: %+v %q", r, tt.Texts())
		}
		if err := tt.Click("AI 服务：Ohio 测速失败"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if !u.stateOpen.Peek() || !slices.Contains(tt.Texts(), u.snap.Peek().Issue.Detail) {
			t.Fatalf("the click didn't show the detail: %q", tt.Texts())
		}
		shot(t, tt, "state-why"+map[bool]string{false: "", true: "-dark"}[dark])

		u.editSnap(func(s *Snapshot) { s.State, s.Issue = StateOK, nil })
		tt.Frame()
		if u.stateOpen.Peek() {
			t.Error("the popover stayed open once the issue was gone")
		}
		// With nothing wrong it says how things stand.
		if err := tt.Click("正常"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if !u.stateOpen.Peek() || !tt.HasText("一切正常") || !hasTextPart(tt, "个出口 · 平均") || !hasTextPart(tt, "58 个连接") {
			t.Errorf("the calm popover: %v %q", u.stateOpen.Peek(), tt.Texts())
		}
		shot(t, tt, "state-calm"+map[bool]string{false: "", true: "-dark"}[dark])
		popClick(t, tt, "查看日志")
		tt.Frame()
		if u.page.Peek() != "activity" || u.stateOpen.Peek() {
			t.Errorf("查看日志: page %q, open %v", u.page.Peek(), u.stateOpen.Peek())
		}
	}
}

// Off, the popover says so and how to start.
func TestStatePopoverOff(t *testing.T) {
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Takeover.On, s.State, s.Issue = false, StateOff, nil })
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	if err := tt.Click("未接管"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !hasTextPart(tt, "没设代理的应用直接上网") {
		t.Errorf("off: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// TestStatePopoverListsEveryIssue: the pill says the first issue, its
// first action and how many more; the popover lists each, whole, with
// every action it has, and the update last.
func TestStatePopoverListsEveryIssue(t *testing.T) {
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.UpdateInfo.Can = true })
	u.editSnap(func(s *Snapshot) {
		s.Update = &UpdateView{Status: updateAvailable, Version: "9.9.9", Notes: "- 改动"}
	})
	u.editSnap(func(s *Snapshot) { s.State = StateError })
	u.editSnap(func(s *Snapshot) {
		s.Issue = &Issue{Level: "error", Text: "系统代理被其他程序改掉了", Detail: "网页流量现在没有经过 Bowel。", Action: "retake", Label: "重新接管"}
	})
	u.editSnap(func(s *Snapshot) {
		s.More = []*Issue{
			{Level: "error", Text: "「AI 服务」固定的 洛杉矶 VPS 不通", Detail: "固定节点不会自动切换，这个路由组现在连不上。", Action: "fix:ai", Label: "换节点"},
			{Level: "error", Text: "「流媒体」的节点都不通", Action: "fix:media", Label: "换节点"},
			{Level: "warn", Text: "服务商 A 的订阅 3 天后到期", Detail: "到期后节点会失效。", Action: "site:https://example.com", Label: "去续费"},
			{Level: "warn", Text: "DNS 没有交给 Bowel", Action: "take-dns", Label: "接管 DNS"},
		}
	})
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	for _, s := range []string{"系统代理被其他程序改掉了", "+5", "重新接管"} {
		if r, ok := tt.Find(s); !ok || r.Y > 50 {
			t.Errorf("the pill lacks %q: %q", s, tt.Texts())
		}
	}
	if tt.HasText("服务商 A 的订阅 3 天后到期") {
		t.Error("the rest show before the light is pressed")
	}
	if err := tt.Click("+5"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	for _, s := range []string{
		"网页流量现在没有经过 Bowel。", "「AI 服务」固定的 洛杉矶 VPS 不通", "固定节点不会自动切换，这个路由组现在连不上。",
		"「流媒体」的节点都不通", "服务商 A 的订阅 3 天后到期", "到期后节点会失效。", "去续费", "DNS 没有交给 Bowel", "接管 DNS",
		"新版本 9.9.9", "升级",
	} {
		if !tt.HasText(s) {
			t.Errorf("the popover lacks %q", s)
		}
	}
	// Each broken group has its own way out, and the one to use every node.
	if n := strings.Count(strings.Join(tt.Texts(), "\n"), "改用全部节点自动"); n != 2 {
		t.Errorf("改用全部节点自动 %d times", n)
	}
	shot(t, tt, "state-every-issue")
	// The update is last.
	texts := tt.Texts()
	if slices.Index(texts, "新版本 9.9.9") < slices.Index(texts, "接管 DNS") {
		t.Error("the update comes before an issue")
	}
	// An action goes where it did from the banner, and closes the popover.
	issue, _ := tt.Find("「AI 服务」固定的 洛杉矶 VPS 不通")
	for _, a := range tt.AccessAll() { // the board has one of the name too
		if a.Role == ui.RoleButton && a.Name == "换节点" && a.Bounds.X > issue.X-40 && a.Bounds.Y > issue.Y {
			tt.ClickAt(ui.Point{X: a.Bounds.X + a.Bounds.W/2, Y: a.Bounds.Y + a.Bounds.H/2})
			break
		}
	}
	tt.Frame()
	if u.stateOpen.Peek() || !u.drawer.open.Peek() || u.drawer.rid.Peek() != "ai" {
		t.Errorf("换节点: open %v, the drawer %v on %q", u.stateOpen.Peek(), u.drawer.open.Peek(), u.drawer.rid.Peek())
	}
	noUntracked(t, tt)
}

// TestStatePillUpdate: a found update is the pill's, alone or after the
// issues; pressed to install, its progress runs inside the pill, and
// every state the update goes through stays there and in the popover.
func TestStatePillUpdate(t *testing.T) {
	u := updateFixture(t, updateAvailable)
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	for _, s := range []string{"有新版本", "升级"} {
		if r, ok := tt.Find(s); !ok || r.Y > 50 {
			t.Errorf("the pill lacks %q: %q", s, tt.Texts())
		}
	}
	shot(t, tt, "state-update")

	cases := []struct {
		status    string
		percent   int
		pill, pop string
		action    string
	}{
		{updateDownloading, 40, "正在更新 40%", "下载 40%", "取消"},
		{updateDownloading, 100, "正在安装…", "正在安装…", ""},
		{updateRestarting, 0, "正在重启…", "正在重启…", ""},
		{updateFailed, 0, "升级失败", "升级失败", "重试"},
		{updateReady, 0, "重启以完成更新", "9.9.9 已就绪 · 重启以完成更新", "立即重启"},
	}
	for _, c := range cases {
		u.editSnap(func(s *Snapshot) {
			s.Update.Status, s.Update.Percent, s.Update.Error = c.status, c.percent, "签名不对"
		})
		u.stateOpen.Set(false)
		tt.Frame()
		tt.Advance(time.Second)
		r, ok := tt.Find(c.pill)
		if !ok || r.Y > 50 {
			t.Errorf("%s %d: the pill lacks %q: %q", c.status, c.percent, c.pill, tt.Texts())
			continue
		}
		if c.status == updateDownloading && c.percent < 100 {
			shot(t, tt, "state-update-progress")
		}
		if err := tt.Click(c.pill); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if !u.stateOpen.Peek() || !tt.HasText(c.pop) {
			t.Errorf("%s %d: the popover lacks %q: %q", c.status, c.percent, c.pop, tt.Texts())
		}
		if c.action != "" {
			if _, ok := tt.AccessByRole(ui.RoleButton, c.action); !ok {
				t.Errorf("%s: no %q", c.status, c.action)
			}
		}
		if c.status == updateFailed && !tt.HasText("签名不对") {
			t.Errorf("the failure doesn't say why: %q", tt.Texts())
		}
	}

	// After a restart, what came of it.
	u.editSnap(func(s *Snapshot) { s.Update = nil })
	u.editSnap(func(s *Snapshot) { s.UpdateInfo.Just = &JustUpdated{OK: true, From: "9.9.8", To: "9.9.9"} })
	u.stateOpen.Set(false)
	tt.Frame()
	tt.Advance(time.Second)
	if !tt.HasText("已升级到 9.9.9") {
		t.Errorf("no word of the update: %q", tt.Texts())
	}
	_ = tt.Click("已升级到 9.9.9")
	tt.Advance(time.Second)
	for _, s := range []string{"查看更新内容", "知道了"} {
		if _, ok := tt.AccessByRole(ui.RoleButton, s); !ok {
			t.Errorf("updated: no %q: %q", s, tt.Texts())
		}
	}
	u.editSnap(func(s *Snapshot) { s.UpdateInfo.Just = &JustUpdated{OK: false} })
	u.stateOpen.Set(false)
	tt.Frame()
	tt.Advance(time.Second)
	if !tt.HasText("升级没有完成") {
		t.Errorf("no word of the failed update: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// statePillBounds is the pill's box, found by its tooltip.
func statePillBounds(t *testing.T, tt *ui.Tester) ui.Rect {
	t.Helper()
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Description == "查看状态" {
			return a.Bounds
		}
	}
	t.Fatalf("no pill: %q", tt.Texts())
	return ui.Rect{}
}

// TestStatePillProgressBar: the download's bar runs along the pill's
// bottom as far as the download has come.
func TestStatePillProgressBar(t *testing.T) {
	u := updateFixture(t, updateDownloading)
	u.editSnap(func(s *Snapshot) { s.Update.Percent = 50 })
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	b := statePillBounds(t, tt)
	img := tt.Image()
	y := int(b.Y + b.H - 1)
	at := func(f float32) [3]uint8 {
		c := img.RGBAAt(int(b.X+b.W*f), y)
		return [3]uint8{c.R, c.G, c.B}
	}
	if at(.3) == at(.8) {
		t.Errorf("no bar to half way: %v at 30%%, %v at 80%%", at(.3), at(.8))
	}
	u.editSnap(func(s *Snapshot) { s.Update.Percent = 90 })
	tt.Frame()
	tt.Advance(time.Second)
	img = tt.Image()
	if at(.8) != at(.3) {
		t.Errorf("the bar didn't reach 80%% at 90: %v, %v", at(.8), at(.3))
	}
	noUntracked(t, tt)
}

// TestStateEscapeOrder: Escape closes the light's popover before the
// expanded cell, and the cell before the window; a dialog comes first.
func TestStateEscapeOrder(t *testing.T) {
	u := fixtureUI()
	u.page.Set("home")
	u.editSnap(func(s *Snapshot) { s.State = StateDegraded })
	u.editSnap(func(s *Snapshot) {
		s.Issue = &Issue{Level: "warn", Text: "DNS 没有交给 Bowel", Action: "take-dns", Label: "接管 DNS"}
	})
	tt := ui.NewTester(u.view, 1060, 760)
	u.home.x.Set("traffic")
	tt.Advance(time.Second)
	if err := tt.Click("DNS 没有交给 Bowel"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !u.stateOpen.Peek() {
		t.Fatal("the popover didn't open")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if u.stateOpen.Peek() || u.home.x.Peek() != "traffic" || u.closes != 0 {
		t.Fatalf("first Escape: open %v, cell %q, closes %d", u.stateOpen.Peek(), u.home.x.Peek(), u.closes)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if u.home.x.Peek() != "" || u.closes != 0 {
		t.Fatalf("second Escape: cell %q, closes %d", u.home.x.Peek(), u.closes)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if u.closes != 1 {
		t.Fatalf("third Escape: closes %d", u.closes)
	}

	// A dialog over it takes the popover away: Escape is the dialog's.
	u.stateOpen.Set(true)
	tt.Frame()
	u.quitOpen.Set(true)
	tt.Frame()
	tt.Advance(time.Second)
	if u.stateOpen.Peek() {
		t.Error("the popover stayed under a dialog")
	}
	noUntracked(t, tt)
}
