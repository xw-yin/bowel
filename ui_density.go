package main

// What a finger presses. A tablet's controls are ctlH tall and a page's
// pills padPill; the smaller ones beside them, the segments of a setting, a
// switch, a ×, keep the size they are drawn at and take the presses around
// them too. A phone's pages are sized for a thumb already, and a TV's
// remote presses none.

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// touchNow is whether a finger presses what is being made.
func touchNow() bool { return onPad() && !remoteUI() }

// touchPad lets e, w×h, take a finger's press around its box, up to
// ctlTouch each way, and leaves the box and the layout alone: what is
// pressed on the pad, a child standing out of e, is pressed on e. w 0 is a
// control wide enough. Under a pointer it does nothing.
func touchPad(e ui.Element, w, h float32) ui.Element {
	if !touchNow() {
		return e
	}
	// 1 more, as the pad is placed inside e's border.
	out := func(size float32) float32 {
		if size <= 0 || size >= ctlTouch {
			return 0
		}
		return (ctlTouch-size)/2 + 1
	}
	x, y := out(w), out(h)
	if x == 0 && y == 0 {
		return e
	}
	return e.Children(func() {
		ui.Box().Key("touch-pad").Style(style.Position(style.Absolute), style.Left(-x), style.Right(-x), style.Top(-y), style.Bottom(-y)).AccessHidden(true)
	})
}

// touchPadField is touchPad for in, a text input h tall. An input clips what
// it holds, which would cut the pad: it clips its text itself, so it need not.
func touchPadField(in ui.Element, h float32) ui.Element {
	if !touchNow() || h >= ctlTouch {
		return in
	}
	return touchPad(in.Style(style.Overflow(style.Visible)), 0, h)
}
