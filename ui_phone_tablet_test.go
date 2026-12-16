package main

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestTabletSettingsPage: on an Android tablet, or a phone turned wide,
// the settings are a page of the main window (openSettings sets u.page);
// that page shows the sections and the one chosen, not the home again,
// in landscape and portrait, and a section picked in the sidebar shows.
func TestTabletSettingsPage(t *testing.T) {
	// The whole window, its settings page and 代理 behind it.
	for _, sz := range [][2]float32{{1280, 800}, {800, 1280}} {
		u := fixtureUI()
		tt := ui.NewTester(u.view, sz[0], sz[1])
		tt.Frame()
		u.page.Set("settings")
		tt.Frame()
		tt.Frame()
		name := fmt.Sprintf("tablet-settings-%gx%g", sz[0], sz[1])
		shot(t, tt, name)
		if tt.HasText("模式与接管") {
			t.Errorf("%s: the home is drawn under settings", name)
		}
		if _, ok := tt.AccessByRole(ui.RoleTextField, "搜索设置"); !ok {
			t.Errorf("%s: no 搜索设置", name)
		}
		for _, s := range []string{"通用", "外观"} {
			if !tt.HasText(s) {
				t.Errorf("%s: no %q: %q", name, s, tt.Texts())
			}
		}
		r, ok := tt.Find("内核")
		if !ok {
			continue
		}
		tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
		tt.Frame()
		tt.Frame()
		shot(t, tt, name+"-core")
		if u.settingsSection().id == "general" {
			t.Errorf("%s: 内核 pressed, still %q", name, u.settingsSection().id)
		}
		// Back: to 代理.
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if onAndroid && u.page.Peek() != "home" {
			t.Errorf("%s: back left it on %q", name, u.page.Peek())
		}
		noUntracked(t, tt)
	}
}
