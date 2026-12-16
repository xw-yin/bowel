package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestNoUnaskedFocus(t *testing.T) {
	unaskedFocus = false
	t.Cleanup(func() { unaskedFocus = !onAndroid })
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Providers = nil })
	u.page.Set("home")
	tt := ui.NewTesterWith(u.view, 960, 640, ui.TesterOptions{})
	tt.Advance(time.Second)
	for _, page := range []string{"providers", "home", "routes", "activity", "settings", "providers"} {
		u.page.Set(page)
		tt.Advance(time.Second)
		if on, _ := tt.TextInputActive(); on {
			t.Errorf("%s: a field has the focus unasked", page)
		}
	}
	noUntracked(t, tt)
}

// As the tablet had it: the first step, 稍后再添加, then 提供商 in the
// rail, each a finger's tap.
func TestNoUnaskedFocusTouch(t *testing.T) {
	unaskedFocus, railTest = false, true
	t.Cleanup(func() { unaskedFocus, railTest = !onAndroid, false })
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Providers = nil })
	u.page.Set("home")
	tt := ui.NewTesterWith(u.view, 960, 640, ui.TesterOptions{})
	tt.Advance(time.Second)
	tap := func(s string) {
		r, ok := tt.Find(s)
		if !ok {
			t.Fatalf("no %q: %q", s, tt.Texts())
		}
		at := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
		tt.FingerDown(at)
		tt.Advance(80 * time.Millisecond)
		tt.FingerUp(at)
		tt.Advance(time.Second)
		if on, _ := tt.TextInputActive(); on {
			t.Errorf("after %s: a field has the focus unasked", s)
		}
	}
	if tt.HasText("稍后再添加") {
		tap("稍后再添加")
	}
	tap("提供商")
	tap("主控")
	tap("提供商")
	noUntracked(t, tt)
}

// A tablet upright (640 wide): the add bar fits, its placeholder the short
// one (the long one broke onto a line the field cut off; providers-upright).
func TestProviderAddBarUpright(t *testing.T) {
	railTest = true
	t.Cleanup(func() { railTest = false })
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Providers = nil })
	u.page.Set("providers")
	tt := ui.NewTesterWith(u.view, 640, 960, ui.TesterOptions{Dark: true})
	tt.Advance(time.Second)
	tt.Advance(time.Second)
	r, ok := tt.Find("添加")
	if !ok || r.X+r.W > 640 {
		t.Errorf("添加 at %v, want inside the page", r)
	}
	shot(t, tt, "providers-upright")
	noUntracked(t, tt)
}

// A tablet upright: 活动's search hint ends on a whole key, and with no
// connection to list, what says so stands in the middle of what is seen.
func TestActivityUpright(t *testing.T) {
	railTest = true
	t.Cleanup(func() { railTest = false })
	u := fixtureUI()
	u.page.Set("activity")
	u.act.q.Set("zzz-no-such-host")
	tt := ui.NewTesterWith(u.view, 640, 960, ui.TesterOptions{Dark: true})
	tt.Advance(time.Second)
	tt.Advance(time.Second)
	if r, ok := tt.Find("没有符合条件的连接"); ok {
		if mid := r.X + r.W/2; mid < 240 || mid > 480 {
			t.Errorf("没有符合条件的连接 centered at %v of 640", mid)
		}
	}
	shot(t, tt, "activity-upright")
	u.act.q.Set("")
	tt.Frame()
	tt.Frame()
	shot(t, tt, "activity-upright-hint")
	noUntracked(t, tt)
}
