package main

import (
	"slices"
	"testing"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"
	"github.com/oboo/moho/internal/i18n"
)

// TestActivityLivesThroughALanguage: the activity page open, with rows and
// with or without words in its filter, goes on through a language chosen
// while it shows (the window is made anew): new traffic and typing after
// it neither crash the app, as they did (N16), nor show the old language.
func TestActivityLivesThroughALanguage(t *testing.T) {
	defer i18n.Set("zh")
	for _, q := range []string{"", "docker"} {
		t.Run("filter="+q, func(t *testing.T) {
			i18n.Set("zh")
			u := actUI(t)
			tt := ui.NewTester(u.view, 1060, 760)
			tt.Advance(time.Second)
			u.act.q.Set(q)
			tt.Advance(time.Second)
			if !tt.HasText("❙❙ 暂停") {
				t.Fatalf("the page in Chinese lacks ❙❙ 暂停: %q", tt.Texts())
			}
			i18n.Set("en")
			u.editSnap(func(s *Snapshot) { s.Settings.Language = "en" })
			tt.Advance(time.Second)
			// Traffic and typing after the change, as the crash needed.
			u.act.apply(actFixtureConns()[:5], actFixtureLogs())
			tt.Advance(time.Second)
			u.act.q.Set(q + "x")
			tt.Advance(time.Second)
			u.act.q.Set(q)
			u.act.apply(actFixtureConns(), actFixtureLogs())
			tt.Advance(time.Second)
			if tt.HasText("❙❙ 暂停") || !tt.HasText("❙❙ Pause") {
				t.Errorf("the page after English shows %q", tt.Texts())
			}
		})
	}
}

// TestPagesLiveThroughALanguage: each page and window, open as a language
// is chosen, goes on through it as the activity page must (N16): a new
// snapshot and traffic after it crash nothing, it shows no more Chinese
// than one opened in English, and what its old tree let go of on the way
// out (the window's place among those shown, the map's legend's width) is
// the new tree's still.
func TestPagesLiveThroughALanguage(t *testing.T) {
	defer i18n.Set("zh")
	han := func(texts []string) []string {
		var out []string
		for _, s := range texts {
			if slices.ContainsFunc([]rune(s), func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
				out = append(out, s)
			}
		}
		return out
	}
	for _, w := range []struct {
		name          string
		view          func(u *UI) func()
		page, cell    string
		width, height float32
	}{
		{"home", func(u *UI) func() { return u.view }, "home", "", 1060, 760},
		{"routes", func(u *UI) func() { return u.view }, "home", "routes", 1060, 760},
		{"activity", func(u *UI) func() { return u.view }, "activity", "", 1060, 760},
		{"providers", func(u *UI) func() { return u.view }, "providers", "", 1060, 760},
		{"settings window", func(u *UI) func() { return u.settingsView }, "", "", 760, 640},
		{"panel", func(u *UI) func() { return u.panelView }, "", "", panelWidth, 600},
		{"phone home", func(u *UI) func() { return u.view }, "home", "", 390, 844},
		{"phone activity", func(u *UI) func() { return u.view }, "activity", "", 390, 844},
		{"phone providers", func(u *UI) func() { return u.view }, "providers", "", 390, 844},
		{"phone settings", func(u *UI) func() { return u.view }, "settings", "", 390, 844},
	} {
		t.Run(w.name, func(t *testing.T) {
			open := func(lang string) (*UI, *ui.Tester) {
				i18n.Set(lang)
				u := fixtureUI()
				u.act.apply(actFixtureConns(), actFixtureLogs())
				u.editSnap(func(s *Snapshot) { s.Settings.Language = lang })
				if w.page != "" {
					u.page.Set(w.page)
				}
				if w.cell != "" {
					u.home.open(w.cell, "")
				}
				tt := ui.NewTesterWith(w.view(u), w.width, w.height, ui.TesterOptions{})
				tt.Advance(time.Second)
				return u, tt
			}
			_, fresh := open("en")
			names := han(fresh.Texts())

			u, tt := open("zh")
			views, legend := len(u.views), u.hero.legendW.Peek()
			i18n.Set("en")
			u.editSnap(func(s *Snapshot) { s.Settings.Language = "en" })
			tt.Advance(time.Second)
			// Life after it: the snapshot and the traffic change.
			u.editSnap(func(s *Snapshot) { s.Takeover.Port++ })
			u.act.apply(actFixtureConns()[:5], actFixtureLogs())
			tt.Advance(time.Second)
			u.act.apply(actFixtureConns(), actFixtureLogs())
			tt.Advance(time.Second)
			var left []string
			for _, s := range han(tt.Texts()) {
				if !slices.Contains(names, s) {
					left = append(left, s)
				}
			}
			if len(left) > 0 {
				t.Errorf("in English the %s still shows %q", w.name, left)
			}
			if len(u.views) != views {
				t.Errorf("the windows shown were %d, after the language %d", views, len(u.views))
			}
			if legend > 0 && u.hero.legendW.Peek() == 0 {
				t.Errorf("the map's legend was %v wide, after the language 0", legend)
			}
		})
	}
}

// TestWindowsFollowTheLanguage: a language chosen while the app runs (in
// the settings, or `bowel settings set language`) shows in the main window
// and the tray's panel at once, the words made once with them (the tabs,
// 设置, 路由组, 暂停…) as well as those bound to the state, as on main.
// What is still Chinese after the change is what a window opened in
// English shows in Chinese too: the data's own names.
func TestWindowsFollowTheLanguage(t *testing.T) {
	defer i18n.Set("zh")
	han := func(texts []string) []string {
		var out []string
		for _, s := range texts {
			if slices.ContainsFunc([]rune(s), func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
				out = append(out, s)
			}
		}
		return out
	}
	for _, w := range []struct {
		name          string
		view          func(u *UI) func()
		page          string
		width, height float32
	}{
		{"home", func(u *UI) func() { return u.view }, "home", 1060, 760},
		{"activity", func(u *UI) func() { return u.view }, "activity", 1060, 760},
		{"panel", func(u *UI) func() { return u.panelView }, "", panelWidth, 600},
	} {
		t.Run(w.name, func(t *testing.T) {
			open := func(lang string) (*UI, *ui.Tester) {
				i18n.Set(lang)
				u := snapUI()
				u.editSnap(func(s *Snapshot) { s.Settings.Language = lang })
				if w.page != "" {
					u.page.Set(w.page)
				}
				tt := ui.NewTesterWith(w.view(u), w.width, w.height, ui.TesterOptions{})
				tt.Advance(time.Second)
				return u, tt
			}
			_, fresh := open("en")
			names := han(fresh.Texts())

			u, tt := open("zh")
			if !slices.Contains(tt.Texts(), "设置") && w.name != "panel" {
				t.Fatalf("the %s in Chinese has no 设置: %q", w.name, tt.Texts())
			}
			// As the app does: i18n.Set, then the snapshot with the settings
			// saved comes to the window.
			i18n.Set("en")
			u.editSnap(func(s *Snapshot) { s.Settings.Language = "en" })
			tt.Advance(time.Second)
			var left []string
			for _, s := range han(tt.Texts()) {
				if !slices.Contains(names, s) {
					left = append(left, s)
				}
			}
			if len(left) > 0 {
				t.Errorf("in English the %s still shows %q", w.name, left)
			}
		})
	}
}
