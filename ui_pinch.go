package main

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// homePinch is one touchpad pinch over the home board: how far it has
// zoomed so far, when its last step came, and whether it has already
// folded or opened a cell. A pinch comes as steps with no start or end,
// so a pause between steps ends one.
type homePinch struct {
	scale float32
	last  time.Time
	done  bool
}

const (
	pinchPause = 300 * time.Millisecond
	pinchFold  = .85 // a pinch in to this folds the expanded cell up
	pinchOpen  = 1.2 // a pinch out to this opens the cell under it
)

// pinchCell has a cell of the home board take touchpad pinches (on
// Windows, a touchpad's scrolling with Ctrl held): pinching in folds the
// expanded cell up, as × does, and pinching out over another cell opens
// it, as clicking it does. One pinch does it once, and a little zoom
// either way does nothing. The expanded map takes the pinches over it
// itself, to zoom; scrolling and everything else go on as before.
func (u *UI) pinchCell(e ui.Element, id string) {
	c := ui.Current()
	e.OnPinch(func(ev ui.Pinch) {
		h := &u.home
		pp := &h.pinch
		now := c.Now()
		if pp.last.IsZero() || now.Sub(pp.last) > pinchPause {
			*pp = homePinch{scale: 1}
		}
		pp.last = now
		pp.scale *= ev.Scale
		x := h.x.Peek()
		switch {
		case pp.done:
		case pp.scale <= pinchFold && x != "":
			h.fold()
			pp.done = true
		case pp.scale >= pinchOpen && x != id:
			u.openCell(id)
			pp.done = true
		}
	})
}
