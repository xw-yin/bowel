package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// TestListRowMadeAnewKeepsFocus: a row made anew as its item changes hands
// the focus to the same place in the new one, though the rows change places
// at once, and a key before the next frame is already the new row's.
func TestListRowMadeAnewKeepsFocus(t *testing.T) {
	type item struct{ id, n int }
	items := NewSignalFunc([]item{{1, 0}, {2, 0}, {3, 0}}, nil)
	pressed := 0
	tt := NewTester(func() {
		List(items, func(i item) int { return i.id }, func(i item, _ ListRow) {
			Row().Children(func() {
				Textf("%d", i.n)
				Button([]string{"", "one", "two", "three"}[i.id]).OnClick(func() { pressed = i.id*100 + i.n })
			})
		}).Style(style.Height(200))
	}, 300, 300)
	tt.Focus("two")
	for n := 1; n < 4; n++ {
		items.Set([]item{{3, n}, {1, n}, {2, n}})
		tt.Frame()
		tt.Key(0, KeyEnter)
		if pressed != 200+n {
			t.Fatalf("change %d: Enter pressed %d, want two's", n, pressed)
		}
		tt.Frame()
		if !tt.Focused("two") {
			t.Fatalf("change %d: two lost the focus", n)
		}
	}
}
