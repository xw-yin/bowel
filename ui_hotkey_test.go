package main

import (
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/settings"
)

func TestHotkeyOf(t *testing.T) {
	for _, c := range []struct {
		mods ui.Modifiers
		key  ui.Key
		acc  string
		ok   bool
	}{
		{ui.Ctrl | ui.Alt, ui.KeyB, "Ctrl+Alt+B", true},
		{ui.Super | ui.Shift, ui.KeySpace, "Shift+Super+Space", true},
		{0, ui.KeyF9, "F9", true},
		{ui.Shift, ui.KeyF12, "Shift+F12", true},
		{ui.Alt, ui.KeyComma, "Alt+,", true},
		{0, ui.KeyB, "B", false},              // typing
		{ui.Shift, ui.KeyB, "Shift+B", false}, // typing a capital
		{ui.Ctrl, ui.KeyUnknown, "", false},
	} {
		acc, ok := hotkeyOf(c.mods, c.key)
		if acc != c.acc || ok != c.ok {
			t.Errorf("hotkeyOf(%v, %v) = %q, %v; want %q, %v", c.mods, c.key, acc, ok, c.acc, c.ok)
		}
	}
}

func TestHotkeyLabel(t *testing.T) {
	for _, c := range []struct{ goos, acc, want string }{
		{"darwin", "Shift+Super+Space", "⇧⌘Space"},
		{"darwin", "Ctrl+Alt+Shift+Super+K", "⌃⌥⇧⌘K"},
		{"darwin", "Super+Up", "⌘↑"},
		{"windows", "Ctrl+Alt+B", "Ctrl+Alt+B"},
		{"windows", "Super+Shift+B", "Shift+Win+B"},
		{"linux", "Super+F1", "Super+F1"},
		{"linux", "CmdOrCtrl++", "+"}, // not what bowel writes; at least no panic
		{"linux", "", ""},
	} {
		if got := hotkeyLabelOn(c.goos, c.acc); got != c.want {
			t.Errorf("hotkeyLabelOn(%s, %q) = %q, want %q", c.goos, c.acc, got, c.want)
		}
	}
	if got := modsLabel("darwin", ui.Super|ui.Shift); got != "⇧⌘" {
		t.Errorf("modsLabel = %q", got)
	}
}

// TestHotkeyRecord: 全局快捷键 is ⌘⇧B on the Mac by default; empty, a click records the next keys,
// keys typing uses are not taken, Escape gives up without closing the
// window, and Backspace takes the shortcut away.
func TestHotkeyRecord(t *testing.T) {
	u := snapUI()
	if got, want := u.snap.Peek().Settings.ToggleShortcut, settings.DefaultToggleShortcut(runtime.GOOS); got != want {
		t.Fatalf("the shortcut by default: %q, want %q", got, want)
	}
	u.editSnap(func(s *Snapshot) { s.Settings.ToggleShortcut = "" }) // as after Backspace: from empty
	tt := ui.NewTester(u.settingsView, 760, 1600)
	tt.Advance(time.Second)
	if !tt.HasText("全局快捷键") || !tt.HasText("点击录制") {
		t.Fatalf("no shortcut option: %q", tt.Texts())
	}
	if err := tt.Click("点击录制"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !u.set.rec.on.Peek() || !tt.HasText("按下快捷键…") {
		t.Fatalf("not recording: %q", tt.Texts())
	}
	tt.Key(ui.Shift, ui.KeyB)
	tt.Frame()
	if !u.set.rec.on.Peek() || u.set.rec.hint.Peek() == "" || u.shownSettings().ToggleShortcut != "" {
		t.Fatalf("Shift+B taken: on %v, hint %q, %q", u.set.rec.on.Peek(), u.set.rec.hint.Peek(), u.shownSettings().ToggleShortcut)
	}
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyB)
	tt.Frame()
	if u.set.rec.on.Peek() || u.shownSettings().ToggleShortcut != "Ctrl+Alt+B" {
		t.Fatalf("after Ctrl+Alt+B: on %v, %q", u.set.rec.on.Peek(), u.shownSettings().ToggleShortcut)
	}
	if !tt.HasText(hotkeyLabel("Ctrl+Alt+B")) {
		t.Errorf("the shortcut isn't shown: %q", tt.Texts())
	}

	// Escape ends a recording, and leaves the window and the keys be.
	closes := u.closes
	if err := tt.Click(hotkeyLabel("Ctrl+Alt+B")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if u.set.rec.on.Peek() || u.closes != closes || u.shownSettings().ToggleShortcut != "Ctrl+Alt+B" {
		t.Fatalf("after Escape: on %v, closes %d→%d, %q", u.set.rec.on.Peek(), closes, u.closes, u.shownSettings().ToggleShortcut)
	}

	// Backspace while recording clears it.
	if err := tt.Click(hotkeyLabel("Ctrl+Alt+B")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if u.set.rec.on.Peek() || u.shownSettings().ToggleShortcut != "" || !tt.HasText("点击录制") {
		t.Fatalf("after Backspace: on %v, %q", u.set.rec.on.Peek(), u.shownSettings().ToggleShortcut)
	}
	noUntracked(t, tt)
}

// TestSetHotkey: new keys replace the old ones; keys the system refuses
// leave the old ones, and the setting unsaved; a pause lets go of them.
func TestSetHotkey(t *testing.T) {
	held := map[string]bool{}
	taken := "Ctrl+Alt+X"
	oldReg, oldUnreg := registerHotkey, unregisterHotkey
	t.Cleanup(func() { registerHotkey, unregisterHotkey = oldReg, oldUnreg })
	registerHotkey = func(acc string, _ func()) error {
		if acc == taken || held[acc] {
			return errors.New("taken")
		}
		held[acc] = true
		return nil
	}
	unregisterHotkey = func(acc string) { delete(held, acc) }

	st, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := &App{settings: st}
	if err := a.setHotkey("Ctrl+Alt+B"); err != nil || !held["Ctrl+Alt+B"] {
		t.Fatalf("set: %v %v", err, held)
	}
	if err := a.setHotkey(taken); err == nil || !held["Ctrl+Alt+B"] || len(held) != 1 {
		t.Fatalf("taken keys: %v %v", err, held)
	}
	if err := a.setHotkey("Super+F1"); err != nil || held["Ctrl+Alt+B"] || !held["Super+F1"] {
		t.Fatalf("replace: %v %v", err, held)
	}
	if err := a.setHotkey(""); err != nil || len(held) != 0 {
		t.Fatalf("clear: %v %v", err, held)
	}
	// While 设置 records, nothing is taken: the recording ends first.
	a.hk.paused = true
	if err := a.setHotkey("Ctrl+Alt+C"); err != nil || len(held) != 0 {
		t.Fatalf("paused: %v %v", err, held)
	}
}
