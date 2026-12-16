package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestRecvDialogFits: the receive dialog's words and buttons stay inside
// its panel, in Android's window (a tablet's and a TV's alike), with the
// large text too.
func TestRecvDialogFits(t *testing.T) {
	was := railTest
	railTest = true
	t.Cleanup(func() { railTest = was })
	for _, large := range []bool{false, true} {
		for _, set := range []bool{false, true} {
			u := fixtureUI()
			u.editSnap(func(s *Snapshot) { s.Settings.LargeText = large })
			u.page.Set("providers")
			lan := tvLAN
			tvLAN = func() string { return "127.0.0.1" }
			tt := ui.NewTester(func() { u.tvFrame(palette()) }, 960, 540)
			tt.Frame()
			u.tvOpen(set)
			tt.Frame()
			tt.Advance(400 * time.Millisecond)
			tvLAN = lan
			name := "recv-dialog"
			if set {
				name += "-settings"
			}
			if large {
				name += "-large"
			}
			shot(t, tt, name)
			var in ui.Rect
			for _, a := range tt.AccessAll() {
				if a.Role == ui.RoleDialog {
					in = a.Bounds
				}
			}
			if in.W == 0 {
				t.Fatal("no dialog")
			}
			for _, w := range []string{u.tv().say(), u.tv().r.state().URL, "关闭"} {
				r, ok := tt.Find(w)
				if !ok {
					t.Fatalf("%s: no %q", name, w)
				}
				if r.X < in.X+16 || r.X+r.W > in.X+in.W-16 || r.Y+r.H > in.Y+in.H-16 {
					t.Errorf("%s: %q %+v is out of the panel %+v", name, w, r, in)
				}
			}
			u.tv().drop()
		}
	}
}
