package main

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A faster download puts more comets on an arc, up to most; none come
// while there is none. A slower node's take longer, within bounds.
func TestFlowDensityAndPeriod(t *testing.T) {
	last := float32(0)
	for _, rate := range []int64{0, flowLeast, 30e3, 300e3, 3e6, 30e6} {
		n := flowDensity(rate, 4)
		if rate == 0 && n != 0 || rate > 0 && n <= last || n > 4 {
			t.Errorf("%d B/s: %v comets, after %v", rate, n, last)
		}
		last = n
	}
	if n := flowDensity(30e6, 2); n != 2 {
		t.Errorf("%v comets, want at most 2", n)
	}
	if a, b := flowPeriod(41), flowPeriod(168); a >= b {
		t.Errorf("a node of 41 ms takes %v, one of 168 ms %v", a, b)
	}
	if a := flowPeriod(9000); a > 6*time.Second {
		t.Errorf("a very slow node takes %v", a)
	}
}

// The comets keep their number at a steady rate, never jump as the rate
// changes or after a pause, and run out once nothing comes.
func TestMapFlowSteps(t *testing.T) {
	const period = 2 * time.Second
	f := newMapFlow(3, .37)
	if n := len(f.along); n != 3 && n != 2 {
		t.Fatalf("starts with %d comets, want about 3", n)
	}
	now := time.Unix(1000, 0)
	f.step(now, 3, period)
	run := func(density float32, d time.Duration) {
		t.Helper()
		for end := now.Add(d); now.Before(end); {
			before := slices.Clone(f.along)
			now = now.Add(16 * time.Millisecond)
			f.step(now, density, period)
			// Those still there moved one frame's way; the first out leave first.
			gone := 0
			for len(before)-gone > len(f.along) || gone < len(before) && before[gone]+.008 >= 1 {
				gone++
			}
			for i, was := range before[gone:] {
				if d := f.along[i] - was; math.Abs(float64(d)-.008) > 1e-4 {
					t.Fatalf("a comet moved %v in a frame", d)
				}
			}
		}
	}
	run(3, 5*time.Second)
	if n := len(f.along); n < 2 || n > 4 {
		t.Errorf("%d comets at a density of 3", n)
	}
	run(1, 5*time.Second)
	if n := len(f.along); n < 1 || n > 2 {
		t.Errorf("%d comets at a density of 1", n)
	}
	was := slices.Clone(f.along)
	now = now.Add(time.Minute)
	if f.step(now, 1, period); !slices.Equal(was, f.along) {
		t.Errorf("a minute unseen moved the comets from %v to %v", was, f.along)
	}
	run(0, period+100*time.Millisecond)
	if len(f.along) != 0 {
		t.Errorf("nothing comes, but %d comets are left", len(f.along))
	}
	run(1, 50*time.Millisecond)
	if len(f.along) != 1 {
		t.Errorf("%d comets as it starts again, want 1 at once", len(f.along))
	}
}

// With nothing coming in, a phone's map draws no frames once its comets
// have arrived, and draws again as something comes.
func TestPhoneMapRestsWithNoTraffic(t *testing.T) {
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Takeover.On, s.State = true, StateOK })
	tt := ui.NewTester(u.view, 390, 844)
	phoneSettle(tt)
	busy := u.tick.Peek()
	frames := func(d time.Duration) int {
		n := tt.Stats().Frames
		tt.Advance(d)
		return int(tt.Stats().Frames - n)
	}
	if n := frames(time.Second); n < 10 {
		t.Errorf("%d frames in a second with traffic, want comets", n)
	}
	u.tick.Set(Tick{})
	tt.Advance(8 * time.Second)
	if n := frames(2 * time.Second); n != 0 {
		t.Errorf("%d frames in 2 s with no traffic, want 0", n)
	}
	u.tick.Set(busy)
	tt.Advance(100 * time.Millisecond)
	if n := frames(time.Second); n < 10 {
		t.Errorf("%d frames in a second once traffic is back, want comets", n)
	}
}

// An exit's mark has its route's color, and the ink's where routes of several
// colors end.
func TestMapMarkShared(t *testing.T) {
	a, b := style.Hex("#112233"), style.Hex("#445566")
	m := &mapMark{col: a}
	if m.share(a); m.shared {
		t.Error("two routes of one color make the mark neutral")
	}
	if m.share(b); !m.shared {
		t.Error("routes of two colors leave the mark one's")
	}
}
