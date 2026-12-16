package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// Items set anew between two samples of a finger, as a status update does,
// leave the list where it is: the finger goes on panning it, stretches
// nothing in its middle, and flings it as it lifts.
func TestTouchRefreshDuringPan(t *testing.T) {
	items := func(from int) []int {
		var all []int
		for i := from; i < 200; i++ {
			all = append(all, i)
		}
		return all
	}
	for _, tc := range []struct {
		name string
		next []int
	}{
		{"same items", items(0)},
		{"rows came above", items(-5)},
		{"rows went above", items(1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withOverscroll(t, overscrollStretch)
			var list *ListElement[int, int]
			tt := NewTester(func() {
				list = List(items(0), func(i int) int { return i }, func(i int, _ ListRow) {
					Box().Style(style.Height(72))
				})
				list.Style(style.Height(style.Fill), style.Width(style.Fill))
			}, 200, 400)
			tt.FingerDown(Point{100, 380})
			tt.FingerMove(Point{100, 360})
			tt.FingerMove(Point{100, 180})
			tt.Advance(16 * time.Millisecond)
			list.setItems(tc.next)
			tt.FingerMove(Point{100, 140})
			if o := tt.e.touch.(*fingers).overOf(list.id); o != nil && o.over[1] != 0 {
				t.Errorf("stretched %v in the middle of the list", o.over[1])
			}
			tt.Advance(16 * time.Millisecond)
			tt.FingerUp(Point{100, 100})
			if !flinging(tt) {
				t.Error("release bounced instead of flinging")
			}
		})
	}
}

// Items set anew while a notch of the wheel glides leave it to end where it
// would have, but for the row it passes by its estimated height.
func TestWheelRefreshDuringGlide(t *testing.T) {
	glide := func(refresh bool) (int, float64) {
		items := make([]int, 200)
		for i := range items {
			items[i] = i
		}
		var list *ListElement[int, int]
		tt := NewTester(func() {
			list = List(items, func(i int) int { return i }, func(i int, _ ListRow) {
				Box().Style(style.Height(float32(40 + i%7*20)))
			})
			list.Style(style.Height(style.Fill), style.Width(style.Fill))
		}, 200, 400)
		for range 12 {
			tt.Wheel(Point{100, 200}, 0, 120, false, 0)
			tt.Advance(200 * time.Millisecond)
		}
		tt.Wheel(Point{100, 200}, 0, 120, false, 0)
		for i := range 12 {
			if refresh && i == 1 {
				list.setItems(items)
			}
			tt.Advance(16 * time.Millisecond)
		}
		return tt.e.x(list.id).virt.(rowPlacer).rowPlace()
	}
	row, off := glide(false)
	if row == 0 {
		t.Fatal("the wheel did not scroll")
	}
	if r, o := glide(true); max(r-row, row-r) > 1 {
		t.Errorf("a refresh ended the glide at row %d+%.1f, not %d+%.1f", r, o, row, off)
	}
}
