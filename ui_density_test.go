package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// densityControls is each shared control, alone in the room of a bar, and
// how often it was pressed.
func densityControls(pressed func()) map[string]func() {
	p := windowPal(palette())
	on, at, text := ui.NewSignal(false), ui.NewSignal(1), ui.NewSignal("")
	return map[string]func(){
		"button":  func() { btn(p, "x").Label("it").OnClick(pressed) },
		"pill":    func() { pill(p, "x", true).Label("it").OnClick(pressed) },
		"select":  func() { selectBtn(p, "x", ctlM, false).Label("it").OnClick(pressed) },
		"quiet":   func() { button(p, "x", ctlQuiet, ctlChipH).Label("it").OnClick(pressed) },
		"icon":    func() { iconBtn(p, "×", 15, "x").Label("it").OnClick(pressed) },
		"switch":  func() { toggle(p, on).Label("it").OnChange(pressed) },
		"segment": func() { actSeg(p, at, []string{"it", "other"}).OnChange(func() { pressed(); at.Set(1) }) },
		"field": func() {
			ctlField(ui.TextInput(text).Label("it").OnFocus(func(in bool) { count(in, pressed) }), p, ctlM)
		},
	}
}

func count(in bool, pressed func()) {
	if in {
		pressed()
	}
}

// controlSize makes the shared control named name in a window
// returns its box, and the presses it took at dy above and below its middle.
func controlSize(t *testing.T, name string, dy float32) (box ui.Rect, presses int) {
	t.Helper()
	tt := ui.NewTester(func() {
		c := densityControls(func() { presses++ })[name]
		ui.Column().Style(style.Padding(100), style.Align(style.Start)).Children(c)
	}, 700, 900)
	defer tt.Close()
	tt.Advance(time.Second)
	for _, a := range tt.AccessAll() {
		if a.Name == "it" && a.Bounds.H > 0 {
			box = a.Bounds
		}
	}
	for _, y := range []float32{-dy, dy} {
		tt.ClickAt(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2 + y})
		tt.Advance(time.Second)
		tt.ClickAt(ui.Point{X: 600, Y: 280})
		tt.Advance(time.Second)
	}
	return box, presses
}

// controlHeights are the shared controls' boxes as the desktop draws them.
var controlHeights = map[string]float32{
	"button": ctlS, "pill": ctlM, "select": ctlM, "quiet": ctlChipH, "icon": ctlM, "switch": 20, "segment": ctlS - 2*ctlSegPad, "field": ctlM,
}

// TestDensityControls: beside a page's bar a control keeps its box, so the
// bar holds, and on a tablet takes a press a finger's height across.
func TestDensityControls(t *testing.T) {
	for name, h := range controlHeights {
		if box, n := controlSize(t, name, ctlTouch/2-.5); box.H != h || n != 0 {
			t.Errorf("under a pointer %s is %v high, pressed %d times from outside it", name, box.H, n)
		}
	}
	asTablet(t)
	for name, h := range controlHeights {
		if box, n := controlSize(t, name, ctlTouch/2-.5); box.H < h || n != 2 {
			t.Errorf("on a tablet %s is %v high, pressed %d times of 2", name, box.H, n)
		}
	}
}
