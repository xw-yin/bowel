package main

import (
	"sync/atomic"

	"github.com/egoist/mygo/ui"
)

// tvRemote is set once the device is known to be a TV, driven by a remote
// (ui_tv_focus_android.go): its arrows then move the focus by where things
// are, in the TV's own window (tvView) and on the navigation rail.
var tvRemote atomic.Bool

// tvRailFocus keeps the remote's focus sensible on the navigation rail
// (railFocus, called as the rail's items are made and each time the page
// shown changes): the page changing while the focus is on the rail takes
// the focus with it. The arrows go between the rail and the page by where
// things are (SetSpatialFocus). It does nothing without a remote.
func tvRailFocus(u *UI, items map[string]ui.Element, page string) {
	if !tvRemote.Load() {
		return
	}
	ui.Current().SetSpatialFocus(true)
	cur, ok := items[page]
	if !ok {
		return
	}
	for _, e := range items {
		if ui.Untrack(e.Focused) {
			if e != cur {
				cur.Focus()
			}
			return
		}
	}
}
