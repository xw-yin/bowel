package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestPinchFoldsCell: pinching in over an expanded cell folds it up, as ×
// does, once per pinch and not for a little zoom; pinching out over a cell
// opens it; the expanded map zooms with pinches instead of folding.
func TestPinchFoldsCell(t *testing.T) {
	onTablet(t)
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	at := func(s string) (float32, float32) {
		t.Helper()
		r, ok := tt.Find(s)
		if !ok {
			t.Fatalf("no %q: %q", s, tt.Texts())
		}
		return r.X + r.W/2, r.Y + r.H/2
	}
	settle := func() {
		tt.Frame()
		tt.Advance(2 * time.Second)
	}

	u.home.x.Set("hero")
	settle()
	x, y := at("模式")
	tt.Pinch(ui.Point{X: x, Y: y}, .95)
	tt.Frame()
	if u.home.x.Peek() != "hero" {
		t.Fatalf("a little pinch folded the cell: x %q", u.home.x.Peek())
	}
	tt.Pinch(ui.Point{X: x, Y: y}, .85) // .95 × .85, the same pinch going on
	tt.Frame()
	if u.home.x.Peek() != "" || u.home.sub.Peek() != "" {
		t.Fatalf("after pinching in: x %q sub %q, want the board", u.home.x.Peek(), u.home.sub.Peek())
	}

	// Pinching out over a cell opens it; the rest of that pinch, either
	// way, does no more.
	settle()
	x, y = at("香港 03 IPLC")
	tt.Pinch(ui.Point{X: x, Y: y}, 1.1)
	tt.Frame()
	if u.home.x.Peek() != "" {
		t.Fatalf("a little pinch out opened %q", u.home.x.Peek())
	}
	tt.Pinch(ui.Point{X: x, Y: y}, 1.15)
	tt.Frame()
	if u.home.x.Peek() != "hero" {
		t.Fatalf("after pinching out over the hero: x %q", u.home.x.Peek())
	}
	tt.Pinch(ui.Point{X: x, Y: y}, .5)
	tt.Frame()
	if u.home.x.Peek() != "hero" {
		t.Fatal("the pinch that opened the cell folded it again")
	}
	// A pause ends the pinch: the next one folds it.
	settle()
	x, y = at("模式")
	tt.Pinch(ui.Point{X: x, Y: y}, .8)
	tt.Frame()
	if u.home.x.Peek() != "" {
		t.Fatalf("a new pinch in left x %q", u.home.x.Peek())
	}

	// The expanded map zooms out as the fingers pinch in over it, and stays.
	settle()
	u.home.x.Set("map")
	settle()
	// On the map: the top of the cell, which is one row of the board.
	tt.Pinch(ui.Point{X: 530, Y: 250}, 2)
	tt.Frame()
	z := u.hero.mapView.Peek().zoom
	tt.Pinch(ui.Point{X: 530, Y: 250}, .6)
	tt.Frame()
	if u.home.x.Peek() != "map" {
		t.Fatalf("pinching the map folded it: x %q", u.home.x.Peek())
	}
	if u.hero.mapView.Peek().zoom >= z {
		t.Errorf("pinching in left the map's zoom at %v, was %v", u.hero.mapView.Peek().zoom, z)
	}
	noUntracked(t, tt)
}
