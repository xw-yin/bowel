package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestTVHoldsStill: the home at rest asks a desktop for frames, for the
// map's pulse around you, and a TV for none (ui_tv_plain.go). A drawing
// that moves slower than the display asks for its frames on a timer
// (AnimationFrameRate): one due within a frame of the pulse's is one.
func TestTVHoldsStill(t *testing.T) {
	asks := func(tt *ui.Tester) bool {
		d, ok := tt.NextTimer()
		return tt.FrameRequested() || ok && d <= 50*time.Millisecond
	}
	var n int
	_, tt := perfUI("home", "straight", &n)
	tt.Advance(time.Second)
	if !asks(tt) {
		t.Fatal("desktop: the home at rest asks for no frame; the test finds nothing")
	}

	asTV(t)
	_, tt = perfUI("home", "straight", &n)
	tt.Advance(time.Second)
	if asks(tt) {
		t.Fatal("TV: the home at rest still asks for frames")
	}
}
