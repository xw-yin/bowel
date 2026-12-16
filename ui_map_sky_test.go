package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The night is where it is: at noon and midnight in London, by season at
// the poles, and with a twilight between.
func TestMapNight(t *testing.T) {
	noon := sunAt(time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC))
	for _, c := range []struct {
		name     string
		lat, lon float64
		lo, hi   float32
	}{
		{"London at noon", 51.5, 0, 0, .1},
		{"Fiji at midnight", -17, 179, .99, 1},
		{"the north pole in December", 90, 0, .8, 1},
		{"the south pole in December", -90, 0, 0, .01},
		{"the equator at dusk", 0, 92, .2, .6},
		{"a turn further east is the same place", 51.5, 360, 0, .1},
	} {
		if n := noon.night(c.lat, c.lon); n < c.lo || n > c.hi {
			t.Errorf("%s: night %.2f, want %.2f to %.2f", c.name, n, c.lo, c.hi)
		}
	}
}

// The map's ground runs out where it meets another cell, and up behind the
// title bar, but not at the window's right.
func TestMapFrameFades(t *testing.T) {
	f := mapFrame{Rect: ui.Rect{X: 400, Y: 50, W: 600, H: 400}, above: 50}
	for _, c := range []struct {
		name string
		x, y float32
		want float32
	}{
		{"left", 400, 200, 0}, {"bottom", 700, 450, 0}, {"the window's top", 700, 0, 0},
		{"the title bar's bottom", 700, 50, 1}, {"right", 1000, 200, 1}, {"middle", 700, 250, 1},
	} {
		if got := f.fade(c.x, c.y, nightReach); abs32(got-c.want) > .01 {
			t.Errorf("%s: %.2f shows, want %.0f", c.name, got, c.want)
		}
	}
	f.above, f.left = 0, true
	if got := f.fade(700, 50, nightReach); got != 0 {
		t.Errorf("not under a title bar, %.2f shows at the top", got)
	}
	if got := f.fade(400, 250, nightReach); got != 1 {
		t.Errorf("at the window's left, %.2f shows", got)
	}
}

// The map paints behind the title bar on the home page only, and what is
// on the bar still takes the pointer.
func TestMapGoesOnBehindTitleBar(t *testing.T) {
	defer func(f func() time.Time) { uiNow = f }(uiNow)
	uiNow = func() time.Time { return time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC) }
	u := fixtureUI()
	tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: true})
	tt.Advance(2 * time.Second)
	varied := func() bool {
		img := tt.Image()
		first := img.RGBAAt(420, 40)
		for x := 420; x < 800; x++ {
			if img.RGBAAt(x, 40) != first {
				return true
			}
		}
		return false
	}
	if !varied() {
		t.Error("nothing of the map behind the title bar")
	}
	tt.Click("活动")
	tt.Advance(time.Second)
	if u.page.Peek() != "activity" {
		t.Fatalf("the tab did not take the click: on %q", u.page.Peek())
	}
	if varied() {
		t.Error("the map still shows behind the title bar on another page")
	}
	noUntracked(t, tt)
}
