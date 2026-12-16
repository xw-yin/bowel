package ui

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// What iOS's own scroll view does under a finger is recorded in
// testdata/uiscrollview (its README says how): these tests give a scroll
// container the same touches and hold what it shows to it.

// refLine is a line of a UIScrollView's log: a touch (T) or a refresh (F).
type refLine struct {
	kind  byte
	at    float64
	phase int
	y     float64 // the finger's, or the content offset
}

func readScrollLog(t testing.TB, name string) (lines []refLine, start float64) {
	f, err := os.Open(filepath.Join("testdata", "uiscrollview", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		s := sc.Text()
		var l refLine
		switch {
		case strings.HasPrefix(s, "S "):
			if i := strings.Index(s, "start="); i >= 0 {
				fmt.Sscanf(s[i:], "start=%f", &start)
			}
		case strings.HasPrefix(s, "T "):
			var x float64
			fmt.Sscanf(s, "T %f %d %f %f", &l.at, &l.phase, &x, &l.y)
			l.kind = 'T'
			lines = append(lines, l)
		case strings.HasPrefix(s, "F "):
			fmt.Sscanf(s, "F %f %f", &l.at, &l.y)
			l.kind = 'F'
			lines = append(lines, l)
		}
	}
	return lines, start
}

// replayScrollLog gives a scroll container as large as the UIScrollView of
// a log its touches, at their times, and returns what it shows at each of
// the log's refreshes (got), what the UIScrollView showed (want), and when
// (at, in seconds).
func replayScrollLog(t testing.TB, name string) (got, want, at []float64) {
	lines, start := readScrollLog(t, name)
	var sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Height(60000), style.NoShrink(true))
		})
	}, 402, 874)
	tt.e.scrollBy(sv.id, 0, float32(start))
	tt.e.enableTouch()
	tt.Frame()
	var t0 float64
	base := tt.now
	seen := false
	for _, l := range lines {
		if l.kind == 'T' && !seen {
			seen, t0 = true, l.at-0.05
		}
		if !seen {
			continue
		}
		// Each touch and refresh at its own time: the Tester's fingers
		// and frames move its clock on by a refresh.
		tt.now = base.Add(time.Duration((l.at - t0) * float64(time.Second)))
		tt.h.clock = tt.now
		p := platform.SurfaceEvent{X: 200, Y: l.y, Clicks: 1, Touch: true}
		switch l.kind {
		case 'T':
			switch l.phase {
			case 0:
				p.Kind = platform.PointerDown
			case 1:
				p.Kind = platform.PointerMove
			case 3:
				p.Kind = platform.PointerUp
			}
			tt.e.event(p)
		case 'F':
			tt.frameAt(tt.now)
			y, over := scrollOf(tt, sv)
			got = append(got, float64(y+over))
			want = append(want, l.y)
			at = append(at, l.at-t0)
		}
	}
	return got, want, at
}

// Content under a finger goes as a UIScrollView's does, refresh by
// refresh: as it drags, as it flings and slows down, as it is pulled past
// its end and let go, as a fling reaches the end, and as flicks follow each
// other, as a finger stops a fling and the next flick goes no further for
// it, and as content thrown back over its end flings on into it. Within 8
// points of where the UIScrollView was at that refresh or one next to it:
// the UIScrollView moves its content as the finger lifts, a refresh sooner
// than a fling here.
func TestScrollsAsUIScrollView(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	files, _ := filepath.Glob("testdata/uiscrollview/*.log")
	if len(files) < 10 {
		t.Fatalf("%d logs", len(files))
	}
	for _, f := range files {
		name := filepath.Base(f)
		t.Run(strings.TrimSuffix(name, ".log"), func(t *testing.T) {
			got, want, at := replayScrollLog(t, name)
			// A fling that reaches the end goes past it a part of a
			// refresh later than the UIScrollView's, which shows for some
			// refreshes as far as that part took it; flicks add up the 2.
			tol := 8.0
			switch {
			case strings.HasPrefix(name, "edge"):
				// by its speed, below
			case strings.HasPrefix(name, "flicks"), name == "repeat.log", name == "tapstop.log":
				tol = 30
			case strings.HasPrefix(name, "reverse"), name == "bouncecatch.log":
				// Thrown back over the end, it flings on within a tenth
				// of the way the UIScrollView's goes (bounceOver).
				tol = max(tol, 0.1*math.Abs(want[len(want)-1]))
			}
			worst, wi := 0.0, 0
			for i := range got {
				lo, hi := want[i], want[i]
				for _, j := range []int{i - 1, i + 1} {
					if j >= 0 && j < len(want) {
						lo, hi = min(lo, want[j]), max(hi, want[j])
					}
				}
				tl := tol
				if strings.HasPrefix(name, "edge") {
					// As far as it goes in a refresh at that speed.
					tl = 8 + (hi - lo)
				}
				d := max(lo-got[i], got[i]-hi) - tl
				if d > worst {
					worst, wi = d, i
				}
			}
			n := len(got) - 1
			if worst > 0 {
				t.Errorf("at %.3fs it shows %.1f, the UIScrollView %.1f (%.1f past what is allowed)", at[wi], got[wi], want[wi], worst)
			}
			if d := math.Abs(got[n] - want[n]); d > tol+1 && !strings.HasPrefix(name, "edge") || strings.HasPrefix(name, "edge") && d > 1 {
				t.Errorf("it rests at %.1f, the UIScrollView at %.1f", got[n], want[n])
			}
		})
	}
}

// The speed a finger lifting throws content at is the UIScrollView's, for
// fingers that speed up, slow down, stop for a refresh, are sampled 120,
// 60 and 30 times a second, and lift elsewhere than they last were: within
// a point a second. Under 250 a second as they lift, nothing.
func TestFlickSpeedAsUIScrollView(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	f, err := os.Open("testdata/uiscrollview/velocity.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "#") || line == "" {
			continue
		}
		fields := strings.Fields(line)
		var want float64
		fmt.Sscanf(fields[1], "%f", &want)
		var tp touchPan
		base := time.Unix(1000, 0)
		var lift time.Time
		for _, p := range fields[2:] {
			var phase int
			var ms, y float64
			fmt.Sscanf(strings.ReplaceAll(p, ":", " "), "%d %f %f", &phase, &ms, &y)
			at := base.Add(time.Duration(ms * float64(time.Millisecond)))
			if phase == 3 {
				lift = at
				continue
			}
			tp.sample(at, 0, 200, float32(y))
		}
		_, vy := tp.cupertinoVelocity(lift, 0, panY)
		if math.Abs(float64(vy)-want) > 1 {
			t.Errorf("%s: thrown at %.1f, the UIScrollView at %.1f", fields[0], vy, want)
		}
		n++
	}
	if n < 50 {
		t.Fatalf("%d fingers", n)
	}
}

// A finger that scrolls lights up nothing: what it lands on neither hovers
// nor is pressed before UIKit's delay, and one that stops content on its way
// back from past the end taps nothing.
func TestTouchScrollLightsNothing(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	clicks := 0
	var row, sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			row = Box().Style(tall, style.Hover(style.Background(style.Palette.Accent))).OnClick(func() { clicks++ })
		})
	}, 200, 200)
	lit := func() bool { return tt.e.n(row.id).state&stateHover != 0 || tt.e.pressed != 0 }
	tt.FingerDown(Point{100, 100})
	if lit() {
		t.Error("lit as the finger landed")
	}
	tt.Advance(110 * time.Millisecond)
	if lit() {
		t.Error("lit 130 ms in")
	}
	tt.FingerMove(Point{100, 120})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 190})
	if lit() {
		t.Error("lit as it scrolls")
	}
	tt.FingerUp(Point{100, 190})
	tt.Advance(50 * time.Millisecond)
	if _, over := scrollOf(tt, sv); over >= 0 {
		t.Fatalf("not past its end: %v", over)
	}
	tt.FingerDown(Point{100, 100})
	tt.FingerUp(Point{100, 100})
	tt.Advance(time.Second)
	if _, over := scrollOf(tt, sv); clicks != 0 || over != 0 {
		t.Errorf("a finger stopping the bounce: %d clicks, rests %v past the end", clicks, over)
	}
	// Held it presses, and a tap clicks.
	tt.FingerDown(Point{100, 100})
	tt.Advance(200 * time.Millisecond)
	if !lit() {
		t.Error("not lit by a finger that stays")
	}
	tt.FingerUp(Point{100, 100})
	if clicks != 1 || lit() {
		t.Errorf("a tap: %d clicks, lit %v", clicks, lit())
	}
}
