package main

// Helpers the UI tests share.

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/settings"
)

// shot saves the tester's frame when MOHO_SHOTS names a directory.
func shot(t *testing.T, tt *ui.Tester, name string) {
	dir := os.Getenv("MOHO_SHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func hasTextPart(tt *ui.Tester, s string) bool {
	for _, t := range tt.Texts() {
		if strings.Contains(t, s) {
			return true
		}
	}
	return false
}

// chooseMore opens 更多 at the end of the open group's title and chooses
// the item at path in its menu.
func chooseMore(tt *ui.Tester, path ...string) error {
	if err := tt.Click("更多"); err != nil {
		return err
	}
	tt.Frame()
	return tt.ChooseMenuItem(path...)
}

// chooseServiceMore opens 更多 on the open service's header bar and chooses
// the item at path in its menu.
func chooseServiceMore(tt *ui.Tester, path ...string) error {
	if err := tt.Click("服务更多"); err != nil {
		return err
	}
	tt.Frame()
	return tt.ChooseMenuItem(path...)
}

// snapUI is a UI over the fixture's snapshot, with no app behind it and
// none of the home's traffic (fixtureUI's), for a test that makes one part
// of the window rather than all of it.
func snapUI() *UI {
	fontsOnce.Do(registerFonts)
	u := newUI(nil)
	u.snap.Set(fixture())
	u.editSnap(func(s *Snapshot) { s.Settings = settings.Defaults.Clone() })
	return u
}

// noUntracked fails t if tt's view did one of the three things the graph
// reports: read a signal outside a tracked scope (what it showed would not
// follow the signal), made a Watch or an Effect whose first run read none
// (it never runs again), or wrote a signal in a body, an Effect, a memo or
// a binding.
func noUntracked(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if r := tt.Untracked(); len(r) > 0 {
		t.Errorf("untracked reads: %q", r)
	}
	if r := tt.StaticEffects(); len(r) > 0 {
		t.Errorf("effects that follow nothing: %q", r)
	}
	if r := tt.OwnedWrites(); len(r) > 0 {
		t.Errorf("signals written while the view was made: %q", r)
	}
}
