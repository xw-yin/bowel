package ui

import (
	"fmt"
	"testing"
)

// What a window's view binds reads its own window through Current, even
// when a handler of another window wakes it: the flush runs as that
// handler returns, with the other window's context current.
func TestBindingsRunInTheirWindow(t *testing.T) {
	width := func() string { return fmt.Sprint(Current().Size().Get().Width) }
	wake := NewSignal(0)
	tt := NewTester(func() {
		Text(func() string { wake.Get(); return "text " + width() })
		Text(NewMemo(func() string { wake.Get(); return "memo " + width() }))
		DynamicOn(func() string { wake.Get(); return width() }, func(w string) { Text("dynamic " + w) })
		Dynamic(func() { wake.Get(); Text("inline " + width()) })
		Show(func() bool { wake.Get(); return Current().Size().Get().Width < 600 },
			func() { Text("narrow") }, func() { Text("wide") })
		For(func() []string { wake.Get(); return []string{width()} }, func(w string) string { return w },
			func(w string) { Text("row " + w) })
	}, 900, 600)
	check := func(when, w, shape string) {
		t.Helper()
		tt.Frame()
		for _, s := range []string{"text " + w, "memo " + w, "dynamic " + w, "inline " + w, "row " + w, shape} {
			if !tt.HasExactText(s) {
				t.Errorf("%s: no %q in %q", when, s, tt.Texts())
			}
		}
	}
	check("made", "900", "wide")

	var do func()
	other := NewTester(func() { Button("go").OnClick(func() { do() }) }, 320, 400)
	from := func(fn func()) {
		t.Helper()
		do = fn
		if err := other.Click("go"); err != nil {
			t.Fatal(err)
		}
	}
	from(func() { wake.Set(1) })
	check("woken by another window", "900", "wide")
	from(func() { tt.Resize(800, 600) })
	check("resized by another window", "800", "wide")
	tt.Resize(500, 600)
	check("resized by itself after", "500", "narrow")

	// Woken by no window at all, as by a function run on the main thread.
	wake.Set(2)
	check("woken outside any window", "500", "narrow")

	// And the handler's own window is current again after.
	from(func() {
		wake.Set(3)
		Flush()
		if w := Current().Size().Peek().Width; w != 320 {
			t.Errorf("after a flush in its handler the other window is %v wide, not 320", w)
		}
	})
}
