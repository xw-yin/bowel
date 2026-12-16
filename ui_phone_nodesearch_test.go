package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The search of a group's nodes on a phone keeps the focus and takes what is
// typed as the keyboard comes up and shortens the page.
func TestPhoneNodeSearchKeepsFocusWithKeyboard(t *testing.T) {
	old := unaskedFocus
	unaskedFocus = false
	t.Cleanup(func() { unaskedFocus = old })
	u, tt := phoneFixture(t)
	u.phoneExpand("routes")
	u.home.sub.Set("media")
	phoneSettle(tt)
	f, ok := tt.AccessByRole(ui.RoleTextField, "搜索节点")
	if !ok {
		t.Fatalf("no search: %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: f.Bounds.X + f.Bounds.W/2, Y: f.Bounds.Y + f.Bounds.H/2})
	tt.Frame()
	if on, _ := tt.TextInputActive(); !on {
		t.Fatal("clicking the search did not focus it")
	}
	// A search made anew takes the focus back a moment later: the phone would
	// have hidden the keyboard by then, so it must hold at every step.
	for bottom := float32(40); bottom <= 300; bottom += 20 {
		tt.SetInsets(32, 0, bottom, 0)
		for _, step := range []func(){func() {}, tt.Frame, func() { tt.Advance(16 * time.Millisecond) }} {
			step()
			if on, _ := tt.TextInputActive(); !on {
				t.Fatalf("the search lost focus with the keyboard %v high", bottom)
			}
		}
	}
	tt.Type("节点 a")
	phoneSettle(tt)
	if got := u.home.query.Peek(); got != "节点 a" {
		t.Errorf("query %q, want %q", got, "节点 a")
	}
	noUntracked(t, tt)
}
