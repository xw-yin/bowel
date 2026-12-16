package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// A header around a list takes what folds it of a finger's pan, and the
// list scrolls the rest; the end is heard once the finger leaves.
func TestOnPan(t *testing.T) {
	head, ends := float32(50), 0
	sc := NewScrollState()
	tt := NewTester(func() {
		Column().Style(style.Width(200), style.Height(300)).OnPan(func(ev PanEvent) float32 {
			if ev.End {
				ends++
				return 0
			}
			was := head
			head = min(max(head-ev.DY, 0), 50)
			return was - head
		}).Children(func() {
			ScrollView().Style(style.Grow(1), style.Basis(0), style.MinHeight(0)).TrackScroll(sc).Children(func() {
				Box().Style(style.Height(2000), style.NoShrink(true))
			})
		})
	}, 200, 300)
	tt.Frame()
	y := func() float32 { return Untrack(sc.Y) }
	tt.FingerDown(Point{X: 100, Y: 250})
	tt.FingerMove(Point{X: 100, Y: 220}) // past the slop
	tt.Advance(16 * time.Millisecond)
	at := head
	tt.FingerMove(Point{X: 100, Y: 200})
	tt.Advance(16 * time.Millisecond)
	if head != at-20 || y() != 0 {
		t.Fatalf("20 down: the header at %v, was %v, the list scrolled %v", head, at, y())
	}
	// What is left of the header, and the rest to the list.
	left := head
	tt.FingerMove(Point{X: 100, Y: 200 - left - 15})
	tt.Advance(16 * time.Millisecond)
	if head != 0 || abs32(y()-15) > .01 {
		t.Fatalf("past the header's end: it is at %v, the list scrolled %v, want 15", head, y())
	}
	tt.Advance(time.Second) // held still: no fling
	tt.FingerUp(Point{X: 100, Y: 200 - left - 15})
	if ends != 1 {
		t.Errorf("%d ends heard", ends)
	}
}
