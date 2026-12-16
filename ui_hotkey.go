package main

// 全局快捷键 in 设置: a field that, clicked, records the next keys pressed
// as the shortcut that shows and hides the main window (#338, app_hotkey.go).
// Esc gives up, Backspace or Delete takes the shortcut away.

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// hotkeyRec is a recording under way in the settings window: whether
// one is, and why the last keys were not taken. The modifiers held so far
// are the window's (Context.Modifiers), shown while nothing else is.
type hotkeyRec struct {
	on   *ui.Signal[bool]
	hint *ui.Signal[string]
	// field is the field recording, while it shows: the recording gives it
	// the keyboard, and a click elsewhere, taking it away, ends it.
	field ui.Element
}

// hotkeyKeys names the keys an accelerator can end with.
var hotkeyKeys = map[ui.Key]string{
	ui.KeyA: "A", ui.KeyB: "B", ui.KeyC: "C", ui.KeyD: "D", ui.KeyE: "E", ui.KeyF: "F", ui.KeyG: "G",
	ui.KeyH: "H", ui.KeyI: "I", ui.KeyJ: "J", ui.KeyK: "K", ui.KeyL: "L", ui.KeyM: "M", ui.KeyN: "N",
	ui.KeyO: "O", ui.KeyP: "P", ui.KeyQ: "Q", ui.KeyR: "R", ui.KeyS: "S", ui.KeyT: "T", ui.KeyU: "U",
	ui.KeyV: "V", ui.KeyW: "W", ui.KeyX: "X", ui.KeyY: "Y", ui.KeyZ: "Z",
	ui.Key0: "0", ui.Key1: "1", ui.Key2: "2", ui.Key3: "3", ui.Key4: "4",
	ui.Key5: "5", ui.Key6: "6", ui.Key7: "7", ui.Key8: "8", ui.Key9: "9",
	ui.KeyF1: "F1", ui.KeyF2: "F2", ui.KeyF3: "F3", ui.KeyF4: "F4", ui.KeyF5: "F5", ui.KeyF6: "F6",
	ui.KeyF7: "F7", ui.KeyF8: "F8", ui.KeyF9: "F9", ui.KeyF10: "F10", ui.KeyF11: "F11", ui.KeyF12: "F12",
	ui.KeySpace: "Space", ui.KeyEnter: "Enter", ui.KeyTab: "Tab", ui.KeyBackspace: "Backspace",
	ui.KeyDelete: "Delete", ui.KeyInsert: "Insert", ui.KeyHome: "Home", ui.KeyEnd: "End",
	ui.KeyPageUp: "PageUp", ui.KeyPageDown: "PageDown",
	ui.KeyUp: "Up", ui.KeyDown: "Down", ui.KeyLeft: "Left", ui.KeyRight: "Right",
	ui.KeyMinus: "-", ui.KeyEqual: "=", ui.KeyComma: ",", ui.KeyPeriod: ".", ui.KeySlash: "/",
	ui.KeySemicolon: ";", ui.KeyQuote: "'", ui.KeyBracketLeft: "[", ui.KeyBracketRight: "]",
	ui.KeyBackslash: "\\", ui.KeyBackquote: "`",
}

// hotkeyOf is the accelerator of key pressed with mods, as
// "Ctrl+Alt+Shift+Super+K"; "" for a key it can't name. ok says whether
// it makes a shortcut: one with Ctrl, Alt or Super, or a function key on
// its own, as anything else is what typing uses.
func hotkeyOf(mods ui.Modifiers, key ui.Key) (acc string, ok bool) {
	name := hotkeyKeys[key]
	if name == "" {
		return "", false
	}
	var parts []string
	for _, m := range []struct {
		m    ui.Modifiers
		name string
	}{{ui.Ctrl, "Ctrl"}, {ui.Alt, "Alt"}, {ui.Shift, "Shift"}, {ui.Super, "Super"}} {
		if mods&m.m != 0 {
			parts = append(parts, m.name)
		}
	}
	acc = strings.Join(append(parts, name), "+")
	fn := len(name) >= 2 && name[0] == 'F' && name[1] >= '0' && name[1] <= '9'
	return acc, fn || mods&(ui.Ctrl|ui.Alt|ui.Super) != 0
}

// hotkeyLabel is an accelerator as the system writes shortcuts.
func hotkeyLabel(acc string) string { return hotkeyLabelOn(runtime.GOOS, acc) }

func hotkeyLabelOn(goos, acc string) string {
	if acc == "" {
		return ""
	}
	parts := strings.Split(acc, "+")
	if strings.HasSuffix(acc, "++") { // "Ctrl++": the key is +
		parts = append(parts[:len(parts)-2], "+")
	}
	key, mods := parts[len(parts)-1], parts[:len(parts)-1]
	if goos == "darwin" {
		// The Mac's own order, ⌃⌥⇧⌘, run together.
		var b strings.Builder
		for _, m := range []struct{ name, glyph string }{{"ctrl", "⌃"}, {"alt", "⌥"}, {"shift", "⇧"}, {"super", "⌘"}} {
			for _, h := range mods {
				if hotkeyMod(h) == m.name {
					b.WriteString(m.glyph)
					break
				}
			}
		}
		switch key {
		case "Enter":
			key = "↩"
		case "Tab":
			key = "⇥"
		case "Backspace":
			key = "⌫"
		case "Delete":
			key = "⌦"
		case "Up":
			key = "↑"
		case "Down":
			key = "↓"
		case "Left":
			key = "←"
		case "Right":
			key = "→"
		}
		return b.String() + key
	}
	var out []string
	for _, m := range []struct{ name, word string }{{"ctrl", "Ctrl"}, {"alt", "Alt"}, {"shift", "Shift"}, {"super", superWord(goos)}} {
		for _, h := range mods {
			if hotkeyMod(h) == m.name {
				out = append(out, m.word)
				break
			}
		}
	}
	return strings.Join(append(out, key), "+")
}

// hotkeyMod is a modifier's name as an accelerator may write it, in one
// spelling.
func hotkeyMod(s string) string {
	switch strings.ToLower(s) {
	case "ctrl", "control":
		return "ctrl"
	case "alt", "option":
		return "alt"
	case "shift":
		return "shift"
	case "super", "cmd", "command", "meta", "win":
		return "super"
	}
	return ""
}

func superWord(goos string) string {
	if goos == "windows" {
		return "Win"
	}
	return "Super"
}

// modsLabel is the modifiers held while recording, as hotkeyLabel would
// write them before a key.
func modsLabel(goos string, mods ui.Modifiers) string {
	acc, _ := hotkeyOf(mods, ui.KeyA)
	l := hotkeyLabelOn(goos, acc)
	return strings.TrimSuffix(l, "A")
}

// hotkeyKey is a key pressed while recording, which it takes: none goes
// on to type or to the window's shortcuts. On the main thread.
func (u *UI) hotkeyKey(ev ui.KeyEvent) bool {
	r := &u.set.rec
	if !r.on.Peek() {
		return false
	}
	if ev.Key == ui.KeyEscape && ev.Mods == 0 { // a key it can't name
		u.endHotkeyRec()
		return true
	}
	if ev.Repeat || hotkeyKeys[ev.Key] == "" {
		return true // a modifier on its own
	}
	saved := u.shownSettings().ToggleShortcut
	switch {
	case (ev.Key == ui.KeyBackspace || ev.Key == ui.KeyDelete) && ev.Mods == 0:
		u.endHotkeyRec()
		if saved != "" {
			u.setOpt(func(s *settings.Settings) { s.ToggleShortcut = "" })
		}
	default:
		acc, ok := hotkeyOf(ev.Mods, ev.Key)
		if !ok {
			r.hint.Set(hotkeyHint())
			return true
		}
		u.endHotkeyRec()
		if acc != saved {
			u.setOpt(func(s *settings.Settings) { s.ToggleShortcut = acc })
		}
	}
	return true
}

func hotkeyHint() string {
	if runtime.GOOS == "darwin" {
		return i18n.T("要带上 ⌘、⌃ 或 ⌥", "Hold ⌘, ⌃ or ⌥ with it")
	}
	return fmt.Sprintf(i18n.T("要带上 Ctrl、Alt 或 %s", "Hold Ctrl, Alt or %s with it"), superWord(runtime.GOOS))
}

// startHotkeyRec starts recording, letting go of the keys there are so
// that they can be recorded again, and gives the field the keyboard.
func (u *UI) startHotkeyRec() {
	r := &u.set.rec
	r.hint.Set("")
	r.on.Set(true)
	if r.field.Valid() {
		r.field.Focus()
	}
	if u.app != nil {
		u.app.pauseHotkey()
	}
}

// endHotkeyRec ends a recording, and takes the saved keys back.
func (u *UI) endHotkeyRec() {
	r := &u.set.rec
	if !r.on.Peek() {
		return
	}
	r.on.Set(false)
	r.hint.Set("")
	if u.app != nil {
		u.app.resumeHotkey()
	}
}

// hotkeyOption is the option's row in 通用; not on Android, which has no
// global shortcut (generalSection).
func (u *UI) hotkeyOption(p *pal) {
	title := i18n.T("全局快捷键", "Global shortcut")
	desc := i18n.T("在任何地方按下它，显示或隐藏 Bowel 的窗口", "Press it anywhere to show or hide Bowel's window")
	optRow(p, title, desc, func() {
		c := ui.Current()
		r := &u.set.rec
		saved := func() string { return u.shownSettings().ToggleShortcut }
		b := ui.ButtonBase().Key("hotkey").Label(title).Ref(&r.field)
		ctlFrame(b, p, ctlPlain, ctlM)
		// Recording: the accent, as a field taking keys.
		b.Style(style.MinWidth(132), style.When(r.on.Get, style.BorderColor(p.accentLine)))
		b.OnKey(u.hotkeyKey).OnFocusLeave(u.endHotkeyRec)
		b.OnClick(func() {
			if !r.on.Peek() {
				u.startHotkeyRec()
			}
		})
		mods := func() ui.Modifiers { return c.Modifiers() & (ui.Ctrl | ui.Alt | ui.Shift | ui.Super) }
		word := func() string {
			switch {
			case r.on.Get() && mods() != 0:
				return modsLabel(runtime.GOOS, mods()) + "…"
			case r.on.Get():
				return i18n.T("按下快捷键…", "Press the keys…")
			case saved() == "":
				return i18n.T("点击录制", "Click to record")
			}
			return hotkeyLabel(saved())
		}
		col := func() style.Color {
			if (r.on.Get() && mods() == 0) || (!r.on.Get() && saved() == "") {
				return p.mute
			}
			return p.ink
		}
		b.Children(func() {
			p.wordOf(word).Style(style.FontSize(textBody), style.FontWeight(500), style.TextColor(col), style.NoWrap(true))
		})
		ui.Show(r.on.Get, func() {
			ui.Text(func() string {
				if h := r.hint.Get(); h != "" {
					return h
				}
				return i18n.T("Esc 取消", "Esc to cancel")
			}).Style(style.FontSize(textMeta), style.TextColor(p.mute))
		}, func() {
			ui.Show(func() bool { return saved() != "" }, func() {
				iconBtn(p, "×", 15, i18n.T("清除快捷键", "Clear the shortcut")).Key("hotkey-clear").
					Tooltip(i18n.T("清除快捷键", "Clear the shortcut")).
					OnClick(func() { u.setOpt(func(s *settings.Settings) { s.ToggleShortcut = "" }) })
			})
		})
	})
}
