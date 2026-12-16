package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestTVDrawsNoMap: a TV leaves the map's land, routes and places undrawn
// (tvNoMap), and keeps the numbers over it; a desktop draws the map.
func TestTVDrawsNoMap(t *testing.T) {
	drawn := func() (bool, *ui.Tester) {
		u := fixtureUI()
		tt := ui.NewTester(u.view, 1180, 760)
		tt.Advance(2 * time.Second)
		var you bool
		mapTrace = func(ui.Rect, []mapName) { you = true }
		defer func() { mapTrace = nil }()
		tt.Advance(100 * time.Millisecond) // the map paints again on a timer of its own (AnimationFrameRate)
		return you, tt
	}
	you, tt := drawn()
	if !you {
		t.Fatal("desktop: the home draws no map; the test finds nothing")
	}
	noUntracked(t, tt)
	asTV(t)
	you, tt = drawn()
	if you {
		t.Fatal("TV: the home still draws the map")
	}
	if !tt.HasText("B/s") {
		t.Fatal("TV: the speed over the map is gone with it")
	}
	noUntracked(t, tt)
}
