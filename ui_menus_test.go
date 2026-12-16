package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Menus are the system's, not drawn in the window: a test reads one with
// tt.Menu and chooses in it with tt.ChooseMenuItem.

// openMenu clicks button, whose menu then shows.
func openMenu(t *testing.T, tt *ui.Tester, button string) {
	t.Helper()
	if a, ok := tt.AccessByRole(ui.RoleMenuButton, button); ok && a.Bounds.W > 0 {
		tt.ClickAt(ui.Point{X: a.Bounds.X + a.Bounds.W/2, Y: a.Bounds.Y + a.Bounds.H/2})
	} else if err := tt.Click(button); err != nil {
		t.Fatalf("no %q: %v: %q", button, err, tt.Texts())
	}
	tt.Frame()
	if tt.Menu() == nil {
		t.Fatalf("%q opened no menu", button)
	}
}

// menuItems are the items of button's menu, which it opens and shuts.
func menuItems(t *testing.T, tt *ui.Tester, button string) []string {
	t.Helper()
	openMenu(t, tt, button)
	items := tt.Menu()
	tt.CloseMenu()
	tt.Frame()
	return items
}

// choose opens button's menu and chooses path in it, submenus first.
func choose(t *testing.T, tt *ui.Tester, button string, path ...string) {
	t.Helper()
	openMenu(t, tt, button)
	if err := tt.ChooseMenuItem(path...); err != nil {
		t.Fatalf("%q: %v: %q", button, err, tt.Menu())
	}
	tt.Frame()
}
