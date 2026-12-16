package main

import (
	"bytes"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestMapIdleOffHasNoTimer ensures the home map does not keep a perpetual
// animation loop running when takeover is off or the window is inactive, which
// otherwise wakes the display at 20 Hz and toggles VRR/ProMotion refresh rates.
func TestMapIdleOffHasNoTimer(t *testing.T) {
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Takeover.On, s.State = false, StateOff })
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(2 * time.Second)
	if tt.Animating() || tt.FrameRequested() {
		t.Fatalf("off home board still animating/requesting frames after settling (animating=%v frameRequested=%v)", tt.Animating(), tt.FrameRequested())
	}
	s0 := tt.Stats()
	tt.Advance(5 * time.Second)
	if frames := tt.Stats().Frames - s0.Frames; frames != 0 {
		t.Fatalf("off home board drew %d frames over 5 idle seconds, want 0", frames)
	}

	// Live map must draw comet frames while active, and stop when inactive.
	u.editSnap(func(s *Snapshot) { s.Takeover.On, s.State = true, StateOK })
	tt.Advance(2 * time.Second) // let arcDrawFor (1100ms) settle
	sActive := tt.Stats()
	tt.Advance(500 * time.Millisecond)
	if frames := tt.Stats().Frames - sActive.Frames; frames < 5 {
		t.Fatalf("live active home board drew only %d frames in 500ms, want continuous comets", frames)
	}
	tt.SetWindowActive(false)
	tt.Advance(100 * time.Millisecond)
	s1 := tt.Stats()
	tt.Advance(2 * time.Second)
	if frames := tt.Stats().Frames - s1.Frames; frames != 0 {
		t.Fatalf("inactive live home board drew %d frames over 2s, want 0", frames)
	}
}

// TestMapCometsReuseStaticLayer ensures comet frames on the live map repaint
// only the lightweight motion overlay, leaving the land dots and static
// arc/label layer reused across idle frames.
func TestMapCometsReuseStaticLayer(t *testing.T) {
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Takeover.On, s.State = true, StateOK })
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(2 * time.Second)

	s0 := tt.Stats()
	for range 10 {
		tt.Advance(16 * time.Millisecond)
	}
	s1 := tt.Stats()
	if shaped := s1.Shaped - s0.Shaped; shaped != 0 {
		t.Errorf("10 idle comet frames shaped %d texts, want 0", shaped)
	}
	if reused := s1.Reused - s0.Reused; reused == 0 {
		t.Errorf("10 idle comet frames reused 0 nodes, want static map layers reused")
	}
}

// TestDesktopTabsKeepAliveAndProvidersVirtualized verifies that:
// 1. Providers table virtualizes 400 nodes instead of mounting thousands of nodes.
// 2. Switching between visited desktop tabs does not rebuild the page tree.
// 3. The hidden home map pauses its comet loop while another tab is shown.
func TestDesktopTabsKeepAliveAndProvidersVirtualized(t *testing.T) {
	u := viewingUI(400)
	u.editSnap(func(s *Snapshot) { s.Takeover.On, s.State = true, StateOK })
	u.prov.open.Set("a")
	tt := ui.NewTester(u.view, 1280, 800)
	tt.Advance(2 * time.Second)

	// Visit Providers with 400 nodes: virtualized ui.List mounts only visible rows.
	s0 := tt.Stats()
	u.page.Set("providers")
	tt.Frame()
	s1 := tt.Stats()
	if made := s1.Made - s0.Made; made > 1200 {
		t.Fatalf("first visit to 400-node providers page made %d nodes, want virtualized (<1200)", made)
	}

	// Visit Activity, verify home map stops burning comet frames while hidden.
	u.page.Set("activity")
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	sIdle0 := tt.Stats()
	tt.Advance(2 * time.Second)
	if frames := tt.Stats().Frames - sIdle0.Frames; frames != 0 {
		t.Fatalf("hidden home map drew %d frames over 2s while on activity tab, want 0", frames)
	}

	// Revisit home -> providers -> activity: keep-alive tabs rebuild zero nodes.
	sRev0 := tt.Stats()
	for _, pg := range []string{"home", "providers", "activity", "home"} {
		u.page.Set(pg)
		tt.Frame()
	}
	if made := tt.Stats().Made - sRev0.Made; made > 20 {
		t.Fatalf("switching across visited desktop tabs made %d nodes, want near-zero keep-alive", made)
	}
}

// TestHomeCardExpandNoPathSpill ensures expanding and collapsing desktop home
// cards with live map arcs at 2x DPI never overflows the GPU mask atlas into
// CPU path rasterization.
func TestHomeCardExpandNoPathSpill(t *testing.T) {
	var logs bytes.Buffer
	prevOut := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(prevOut)

	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Takeover.On, s.State = true, StateOK })
	tt := ui.NewTester(u.view, 1280, 800)
	tt.SetScale(2)
	tt.Advance(2 * time.Second)

	for _, cell := range []string{"hero", "takeover", "traffic", "apps", "map", ""} {
		u.home.x.Set(cell)
		for range 25 {
			tt.Advance(16 * time.Millisecond)
		}
	}
	if strings.Contains(logs.String(), "drawing paths on the CPU") {
		t.Fatalf("home card expand/collapse spilled paths to CPU:\n%s", logs.String())
	}
}
