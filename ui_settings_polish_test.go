package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/settings"
)

// The sections come in the groups' order, every one listed by a group,
// most used first and 关于 last.
func TestSettingsOrder(t *testing.T) {
	var ids []string
	for _, sec := range settingsSections {
		ids = append(ids, sec.id)
	}
	want := []string{"general", "look", "tun", "inbound", "dns", "nearby", "devnet", "backup", "core", "sniffer", "geo", "controller", "mcp", "about"}
	if !slices.Equal(ids, want) {
		t.Errorf("sections %v, want %v", ids, want)
	}
	for _, id := range ids {
		listed := false
		for _, g := range settingsGroups {
			listed = listed || slices.Contains(g.ids, id)
		}
		if !listed {
			t.Errorf("%s is in no group", id)
		}
	}
}

// What depends on another option shows only while it applies, and a
// search finds it all the same.
func TestSettingsDependentRows(t *testing.T) {
	u := snapUI()
	u.editSnap(func(s *Snapshot) { s.Settings.AllowLan = false })
	u.set.section.Set("inbound")
	tt := ui.NewTesterWith(u.settingsView, 760, 1200, ui.TesterOptions{})
	tt.Advance(time.Second)
	for _, s := range []string{"允许的地址", "认证"} {
		if tt.HasText(s) {
			t.Errorf("%q shows with the LAN off", s)
		}
	}
	u.editSnap(func(s *Snapshot) { s.Settings.AllowLan = true })
	tt.Advance(time.Second)
	for _, s := range []string{"允许的地址", "认证"} {
		if !tt.HasText(s) {
			t.Errorf("%q missing with the LAN on", s)
		}
	}
	u.editSnap(func(s *Snapshot) { s.Settings.AllowLan = false })
	u.set.section.Set("general")
	tt.Advance(time.Second)
	if tt.HasText("静默启动") {
		t.Error("静默启动 shows without 开机启动")
	}
	u.editSnap(func(s *Snapshot) { s.OpenAtLogin = true })
	tt.Advance(time.Second)
	if !tt.HasText("静默启动") {
		t.Error("静默启动 missing under 开机启动")
	}
	u.editSnap(func(s *Snapshot) { s.OpenAtLogin = false })
	for q, want := range map[string]string{"认证": "认证", "静默": "静默启动", "允许的地址": "允许的地址"} {
		u.set.query.Set(q)
		tt.Advance(time.Second)
		if !tt.HasText(want) {
			t.Errorf("searching %q does not find %q: %q", q, want, tt.Texts())
		}
	}
	noUntracked(t, tt)
}

// Restoring the defaults asks for a second press, and stops asking after
// a while without one.
func TestSettingsRestoreAsks(t *testing.T) {
	u := snapUI()
	u.editSnap(func(s *Snapshot) { s.Settings.LogLevel = "debug" })
	u.set.section.Set("about")
	tt := ui.NewTesterWith(u.settingsView, 760, 900, ui.TesterOptions{})
	tt.Advance(time.Second)
	if !tt.HasText("重置") {
		t.Error("restoring is not set apart under 重置")
	}
	b, ok := tt.AccessByRole(ui.RoleButton, "恢复默认")
	if !ok {
		t.Fatal("no restore button")
	}
	tt.ClickAt(ui.Point{X: b.Bounds.X + b.Bounds.W/2, Y: b.Bounds.Y + b.Bounds.H/2})
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "再按一次确认"); !ok {
		t.Fatal("one press did not ask for another")
	}
	tt.Advance(optDangerFor + time.Second)
	if _, ok := tt.AccessByRole(ui.RoleButton, "恢复默认"); !ok {
		t.Fatal("the button still asks after the wait")
	}
	if u.shownSettings().LogLevel != "debug" {
		t.Error("the options were reset with no second press")
	}
	noUntracked(t, tt)
}

// The phone's list reaches every section, 附近的 Bowel and 外观 too.
func TestPhoneSettingsListsEverySection(t *testing.T) {
	u := fixtureUI()
	u.page.Set("settings")
	tt := ui.NewTester(u.view, phoneW, 2000)
	tt.Advance(time.Second)
	for _, sec := range settingsSections {
		if !tt.HasText(sec.name()) {
			t.Errorf("the phone's list lacks %s: %q", sec.name(), tt.Texts())
		}
	}
	noUntracked(t, tt)
}

// Not taken over, the activity's note names the VPN on Android and the
// port elsewhere.
func TestActIdleNoteByPlatform(t *testing.T) {
	if got := actIdleNoteOn("android"); !strings.Contains(got, "VPN") || strings.Contains(got, "端口") {
		t.Errorf("android: %q", got)
	}
	for _, goos := range []string{"darwin", "windows", "linux"} {
		if got := actIdleNoteOn(goos); !strings.Contains(got, "端口") {
			t.Errorf("%s: %q", goos, got)
		}
	}
}

// On a wide window the skin cards grow to fill the row, leaving no column
// of empty room at the right, and every row's cards are one width.
func TestSkinCardsFillTheRow(t *testing.T) {
	for _, w := range []float32{760, 1100, 1400} {
		u := snapUI()
		u.set.section.Set("look")
		tt := ui.NewTesterWith(u.settingsView, w, 2400, ui.TesterOptions{})
		tt.Advance(time.Second)
		tt.Frame()
		var cards []ui.Rect
		for _, k := range skins {
			b, ok := tt.AccessByRole(ui.RoleButton, k.name())
			if !ok {
				t.Fatalf("%v: no card for %s", w, k.name())
			}
			cards = append(cards, b.Bounds)
		}
		right := float32(0)
		for _, r := range cards {
			right = max(right, r.X+r.W)
			if d := r.W - cards[0].W; d > 3 || d < -3 { // within a couple of pixels
				t.Errorf("%v: card widths %v and %v differ", w, r.W, cards[0].W)
			}
		}
		// The row's right edge is within a card of the content's.
		if right < w-26-skinCardW-10 {
			t.Errorf("%v: cards end at %v, leaving room for another", w, right)
		}
		noUntracked(t, tt)
	}
}

// A control too wide to leave the words room goes under them instead of
// squeezing them a character a line (语言 on a narrow tablet).
func TestOptRowKeepsWordsReadable(t *testing.T) {
	u := snapUI()
	u.set.section.Set("general")
	tt := ui.NewTesterWith(u.settingsView, 660, 900, ui.TesterOptions{})
	tt.Advance(time.Second)
	n, ok := tt.AccessByRole(ui.RoleText, "界面使用的语言")
	if !ok {
		t.Fatal("no description to measure")
	}
	if n.Bounds.W < 100 {
		t.Errorf("the language's words are %v wide", n.Bounds.W)
	}
	noUntracked(t, tt)
}

// On a phone the search sits at the bottom, under the list and just above
// the tab bar, and what it finds lists above it.
func TestPhoneSettingsSearchAtBottom(t *testing.T) {
	u := fixtureUI()
	u.page.Set("settings")
	tt := ui.NewTester(u.view, phoneW, phoneH)
	tt.Advance(time.Second)
	f, ok := tt.AccessByRole(ui.RoleTextField, "搜索设置")
	if !ok {
		t.Fatalf("no search: %q", tt.Texts())
	}
	bar, ok := tt.AccessByRole(ui.RoleTabList, "")
	if !ok {
		t.Fatal("no tab bar")
	}
	if gap := bar.Bounds.Y - (f.Bounds.Y + f.Bounds.H); gap < 0 || gap > 24 {
		t.Errorf("the search ends %v above the tab bar (search %v, bar %v)", gap, f.Bounds, bar.Bounds)
	}
	first, ok := tt.AccessByRole(ui.RoleButton, settingsSections[0].name())
	if !ok || first.Bounds.Y > f.Bounds.Y {
		t.Errorf("the list is not above the search: %v, %v", first.Bounds, f.Bounds)
	}
	u.set.query.Set("认证")
	tt.Advance(time.Second)
	if !tt.HasText("认证") {
		t.Fatalf("searching finds nothing: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// On a tablet held upright (640 wide, with the rail) the skins stand two
// a row and the section list's longest name is not cut off.
func TestSettingsUprightTablet(t *testing.T) {
	defer func(was bool) { railTest = was }(railTest)
	railTest = true
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Settings = settings.Defaults.Clone() })
	u.page.Set("settings")
	u.set.section.Set("look")
	tt := ui.NewTesterWith(u.view, 640, 960, ui.TesterOptions{})
	tt.Advance(time.Second)
	tt.Frame() // the grid takes its columns from its width the frame before
	a, ok1 := tt.AccessByRole(ui.RoleButton, skins[0].name())
	b, ok2 := tt.AccessByRole(ui.RoleButton, skins[1].name())
	if !ok1 || !ok2 || a.Bounds.Y != b.Bounds.Y {
		t.Errorf("the first two skins are not side by side: %v %v", a.Bounds, b.Bounds)
	}
	if a.Bounds.W < skinCardW-1 {
		t.Errorf("a skin card is %v wide, under %v", a.Bounds.W, skinCardW)
	}
	if !tt.HasText("开发者网络") {
		t.Errorf("开发者网络 is cut off: %q", tt.Texts())
	}
	noUntracked(t, tt)
}
