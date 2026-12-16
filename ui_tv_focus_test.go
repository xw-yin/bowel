package main

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// railBeside is the product's rail (navRail) beside two rows of content, as
// a TV shows a page beside it, with what it shows on page pg.
func railBeside(t *testing.T, pg string) (*UI, *ui.Tester) {
	t.Helper()
	railTest = true
	t.Cleanup(func() { railTest = false })
	u := snapUI()
	u.page.Set(pg)
	tt := ui.NewTester(func() {
		p := palette()
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(24)).Children(func() {
			u.navRail(p, false)
			ui.Column().Style(s.Gap(8)).Children(func() {
				// Level with the rail's top, as a page starts at the top.
				ui.Button("top content").OnClick(func() {})
				ui.Button("lower content").OnClick(func() {})
			})
		})
	}, 800, 450)
	tt.Frame()
	return u, tt
}

// The app's rail beside a page, as a TV shows it: the left arrow back to
// the rail lands on the page shown (the tab list's checked one), not on
// what is nearest, the right arrow goes into the content, up and down move
// along the rail, and choosing a page on it keeps the focus on it.
func TestTVRailFocus(t *testing.T) {
	tvRemote.Store(true)
	t.Cleanup(func() { tvRemote.Store(false) })
	u, tt := railBeside(t, "settings")
	if err := tt.Focus("设置"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyRight)
	if !tt.Focused("top content") && !tt.Focused("lower content") {
		t.Fatalf("right did not go into the content: the focus is on %q", tvFocused(tt))
	}
	tt.Key(0, ui.KeyUp)
	if !tt.Focused("top content") {
		t.Fatalf("up in the content did not reach the top: the focus is on %q", tvFocused(tt))
	}
	tt.Key(0, ui.KeyLeft) // nearest is the rail's top, level with it
	tt.Frame()
	if !tt.Focused("设置") {
		t.Fatalf("left back to the rail landed on %q, not on the page shown", tvFocused(tt))
	}
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if !tt.Focused("提供商") {
		t.Fatalf("up on the rail went to %q, not along it", tvFocused(tt))
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if u.page.Peek() != "providers" || !tt.Focused("提供商") {
		t.Fatalf("OK chose %q, the focus on %q", u.page.Peek(), tvFocused(tt))
	}
	noUntracked(t, tt)
}

// The page changing while the focus is on the app's rail takes the focus
// with it; without a remote, as on a phone, the rail leaves the focus alone.
func TestTVRailFollowsPage(t *testing.T) {
	t.Cleanup(func() { tvRemote.Store(false) })
	for _, remote := range []bool{true, false} {
		tvRemote.Store(remote)
		u, tt := railBeside(t, "home")
		if err := tt.Focus("主控"); err != nil {
			t.Fatal(err)
		}
		u.page.Set("activity")
		tt.Frame()
		if got := tt.Focused("活动"); got != remote {
			t.Errorf("remote %v: the focus followed the page %v, want %v (it is on %q)", remote, got, remote, tvFocused(tt))
		}
		noUntracked(t, tt)
		tt.Close()
	}
}
