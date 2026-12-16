package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// A handle that follows a finger (DragAxis) drags its value (Drag) in a
// list that scrolls, whichever way the finger goes on and however small its
// steps; off one that doesn't, the list scrolls. Lifted or taken away, the
// finger leaves nothing dragged for the next tap to drop.
func TestFingerDragsValue(t *testing.T) {
	type at struct{ dx, dy float32 }
	for _, c := range []struct {
		name   string
		axis   bool // the handle follows a finger down (DragAxis)
		wait   time.Duration
		to     at
		step   float32
		cancel bool
		want   int // where it drops, 0 for nowhere
	}{
		{"down", true, 0, at{0, 80}, 2, false, 3},
		{"down in one go", true, 0, at{0, 80}, 80, false, 3},
		{"held, down", true, 150 * time.Millisecond, at{0, 80}, 2, false, 3},
		{"aside", true, 0, at{40, 0}, 2, false, 1},
		{"aslant", true, 0, at{60, 40}, 2, false, 2},
		{"taken away", true, 0, at{5, 0}, 1, true, 0},
		{"taken away far", true, 0, at{0, 80}, 2, true, 0},
		{"no handle, held, down", false, 150 * time.Millisecond, at{0, 80}, 2, false, 0},
		{"no handle, held, aside", false, 150 * time.Millisecond, at{40, 0}, 2, false, 0},
		{"no handle, held, taken away", false, 150 * time.Millisecond, at{5, 0}, 1, true, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			dropped, clicks, dragging := 0, 0, false
			tt := NewTester(func() {
				ScrollView().Style(style.Width(200), style.Height(300)).Children(func() {
					for i := 1; i <= 20; i++ {
						row := Row().Key(i).Style(style.Height(40), style.NoShrink(true)).OnClick(func() { clicks++ })
						row.OnDrop(func(_ string, _ Point) { dropped = i })
						row.Children(func() {
							g := Box().Style(style.Width(20), style.Height(40)).Drag("v").OnDragging(func(on bool) { dragging = on })
							if c.axis {
								g.OnPointer(func(PointerEvent) {}).DragAxis(style.Vertical)
							}
						})
					}
				})
			}, 200, 300)
			from := Point{10, 20}
			tt.FingerDown(from)
			if c.wait > 0 {
				tt.Advance(c.wait)
			}
			way := max(abs32(c.to.dx), abs32(c.to.dy))
			for d := c.step; d <= way; d += c.step {
				tt.FingerMove(Point{from.X + c.to.dx*d/way, from.Y + c.to.dy*d/way})
			}
			if c.axis && !dragging {
				t.Error("the finger drags nothing")
			}
			if c.cancel {
				tt.FingerCancel()
			} else {
				tt.FingerUp(Point{from.X + c.to.dx, from.Y + c.to.dy})
			}
			if dropped != c.want || dragging || tt.e.pressed != 0 {
				t.Errorf("dropped on %d, want %d; still dragging: %v; still pressed: %v", dropped, c.want, dragging, tt.e.pressed != 0)
			}
			tt.Advance(2 * time.Second) // a fling over
			dropped, clicks = 0, 0
			tt.FingerDown(Point{100, 220})
			tt.FingerUp(Point{100, 220})
			if dropped != 0 || clicks != 1 {
				t.Errorf("the next tap dropped on %d and clicked %d times", dropped, clicks)
			}
		})
	}
}

// A handle at the screen's edge leaves iOS its swipe back: a finger going
// aside from it goes back and drags nothing, and one that went down first
// drags on, whichever way it turns.
func TestFingerDragsValueAtEdge(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	for _, c := range []struct {
		name string
		way  []Point // from 10, 100
		path string
		want int
	}{
		{"aside", []Point{{300, 0}}, "/a", 0},
		{"aslant", []Point{{300, 60}}, "/a", 0},
		{"down", []Point{{0, 80}}, "/a/b", 5},
		{"down, then aside", []Point{{0, 80}, {300, 0}}, "/a/b", 5},
	} {
		t.Run(c.name, func(t *testing.T) {
			dropped, dragging := 0, false
			r := NewRouter("/a")
			tt := phoneTester(nil, func() {
				r.View(func(rt *Route) {
					ScrollView().Style(fillStyle).Children(func() {
						for i := 1; i <= 20; i++ {
							row := Row().Key(i).Style(style.Height(40), style.NoShrink(true)).OnDrop(func(_ string, _ Point) { dropped = i })
							row.Children(func() {
								Box().Style(style.Width(24), style.Height(40)).Drag("v").OnDragging(func(on bool) { dragging = on }).
									OnPointer(func(PointerEvent) {}).DragAxis(style.Vertical)
							})
						}
					})
				})
			}, 400, 400)
			r.Push("/a/b")
			tt.Advance(time.Second)
			p := Point{10, 100}
			tt.FingerDown(p)
			for _, w := range c.way {
				n := max(abs32(w.X), abs32(w.Y)) / 2
				for range int(n) {
					p = Point{p.X + w.X/n, p.Y + w.Y/n}
					tt.FingerMove(p)
				}
			}
			tt.FingerUp(p)
			tt.Advance(time.Second)
			if r.Path() != c.path || dropped != c.want || dragging {
				t.Errorf("at %s, want %s; dropped on %d, want %d; still dragging: %v", r.Path(), c.path, dropped, c.want, dragging)
			}
		})
	}
}
