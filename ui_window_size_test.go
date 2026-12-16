package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// fromPanel runs fn in a handler of another window, as wide as the tray's
// panel: what fn does to the other windows happens before it returns.
func fromPanel(t *testing.T, fn func()) {
	t.Helper()
	panel := ui.NewTester(func() { ui.Button("go").OnClick(fn) }, panelWidth, 400)
	panel.Advance(time.Second)
	if err := panel.Click("go"); err != nil {
		t.Fatal(err)
	}
	panel.Advance(time.Second)
}

// The line only a phone's list of providers has.
const phoneProvidersMark = "节点按这里的顺序排列"

// The main window resized while a handler of the panel runs, as Windows
// does restoring it from minimized, keeps the desktop's providers page,
// where a disabled source can be turned on again.
func TestMainWindowResizedFromPanel(t *testing.T) {
	u := providersUIFixture(t)
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	desk := func(when string) {
		t.Helper()
		tt.Advance(time.Second)
		if hasTextPart(tt, phoneProvidersMark) {
			t.Errorf("%s: the providers page is a phone's in a %s window", when, u.shell)
		}
	}
	fromPanel(t, func() { tt.Resize(0, 0) })
	fromPanel(t, func() { tt.Resize(1060, 760) })
	desk("restored")

	off := u.snap.Peek().Providers[3]
	if off.Enabled {
		t.Fatal("the fixture's fourth source is on")
	}
	if err := tt.Click(off.Name); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if got := u.prov.open.Peek(); got != off.ID {
		t.Errorf("a click on %s opened %q", off.Name, got)
	}
	if !tt.HasExactText("启用") {
		t.Errorf("no way to turn %s on: %q", off.Name, tt.Texts())
	}

	fromPanel(t, func() { tt.Resize(960, 660) })
	desk("narrowed")

	// A phone's width is a phone's, and back.
	fromPanel(t, func() { tt.Resize(390, 800) })
	tt.Advance(time.Second)
	if !hasTextPart(tt, phoneProvidersMark) || u.shell != "phone" {
		t.Errorf("390 wide: shell %s, not a phone's providers page", u.shell)
	}
	fromPanel(t, func() { tt.Resize(1060, 760) })
	desk("widened from a phone's")
}

// The settings window follows its own width too, whichever window's
// handler resizes it.
func TestSettingsWindowResizedFromPanel(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.settingsView, 760, 660)
	for _, c := range []struct {
		w     float32
		phone bool
	}{{700, false}, {390, true}, {760, false}} {
		fromPanel(t, func() { tt.Resize(c.w, 660) })
		tt.Advance(time.Second)
		// Only a phone's settings have a bar with a way back.
		if got := tt.HasExactText("返回"); got != c.phone {
			t.Errorf("%v wide: a phone's settings %v, want %v: %q", c.w, got, c.phone, tt.Texts())
		}
	}
}
