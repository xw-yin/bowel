package ui

import (
	"math"
	"time"
)

// How content scrolls under a finger on iOS, as a UIScrollView's: when a pan
// starts, how fast a finger throws, how flicks add up and how content goes
// back from past its end. The numbers are fitted to recordings of one
// (testdata/uiscrollview), which touch_cupertino_test.go holds them to.

// cupertino reports whether content scrolls under a finger as iOS's scroll
// views have it: with their overscroll, tests set it.
func cupertino() bool { return overscrollKind == overscrollBounce }

const (
	// touchSlopCupertino is touchSlop on iOS: a UIScrollView's pan starts
	// 10 points in, a finger that catches content on its way included
	// (shortcatch.log).
	touchSlopCupertino = 10
	// pressDelayCupertino is pressDelay on iOS, how long a UIScrollView
	// delays its content's touches: a finger that sets out to scroll lights
	// up no row.
	pressDelayCupertino = 150 * time.Millisecond
	// flingStopCupertino is flingStop on iOS: a UIScrollView's content stops
	// 5 points short of where its speed would take it, at 10 a second.
	flingStopCupertino = 10
)

// slop is how far a finger moves before it pans here.
func slop() float64 {
	if cupertino() {
		return touchSlopCupertino
	}
	return touchSlop
}

// pressWait is how long a finger on what scrolls waits before it presses.
func pressWait() time.Duration {
	if cupertino() {
		return pressDelayCupertino
	}
	return pressDelay
}

// stopSpeed is the speed under which a fling that decays stops.
func stopSpeed() float64 {
	if cupertino() {
		return flingStopCupertino
	}
	return flingStop
}

// A UIScrollView throws its content further when flicks follow each other:
// from the fourth of the same way, each begun within flickGap of the last
// one's end and faster than flickFast, the speed is the finger's times
// 1 + 0.905·d·k·(k+3), k counting from the fourth and d how far the finger
// panned over the view's length, a quarter of it at most. A flick of 200
// points on a phone goes 1.8, 3, 4.5, 6.5 times as far. Measured on
// iOS 27 (testdata/uiscrollview): the factors are the same for flicks
// from 0.15 to 0.9 seconds apart and for any speed over flickFast.
const (
	flickGap  = time.Second
	flickFast = 600
	// flickMost is the fastest it throws, in DIPs a second: as far as
	// a hundred screens.
	flickMost = 60000
)

// flicks is the run of flings that followed each other.
type flicks struct {
	n      int
	target nodeID
	at     time.Time // when the last one's finger lifted
	vx, vy float32   // the way it went
}

// flickBoost counts the fling a finger lifting at vx, vy starts, and returns
// what its speed is multiplied by.
func (f *fingers) flickBoost(was *touchPan, vx, vy float32) float32 {
	r, now := &f.flicks, f.now()
	speed := float32(math.Hypot(float64(vx), float64(vy)))
	if speed <= flickFast {
		*r = flicks{}
		return 1
	}
	if r.n == 0 || r.target != was.target || was.downAt.Sub(r.at) >= flickGap || vx*r.vx+vy*r.vy <= 0 {
		r.n = 0
	}
	r.n++
	r.target, r.at, r.vx, r.vy = was.target, now, vx, vy
	k := float32(r.n - 3)
	if k < 1 || was.target == 0 {
		return 1
	}
	n := f.e.n(was.target)
	length := n.h
	if abs32(vx) > abs32(vy) {
		length = n.w
	}
	if length <= 0 {
		return 1
	}
	// How far a UIScrollView's pan went: from the slop on.
	went := float32(math.Hypot(float64(was.lx-was.x0), float64(was.ly-was.y0))) - touchSlopCupertino
	d := max(0, min(went/length, 0.25))
	return min(1+0.905*d*k*(k+3), flickMost/speed)
}

// flickMin is the speed, in DIPs a second, under which a finger lifting
// throws nothing, as UIKit's scroll views have it.
const flickMin = 250

// cupertinoVelocity is the speed a finger lifting at now, or at hostTime
// where the host tells, throws content panned along axes at, in DIPs a second
// the content moves, as a UIScrollView takes it: from its last three moves,
// each one's speed since the one before, i1 the last. The speed it lifts at is
// s1 = 0.2·i1 + 0.8·i2, under flickMin nothing; what it throws at is
// 0.25·s1 + 0.75·s2, s2 a move before: a finger slows down as it lifts, and
// its last move tells least. Neither where it lifts nor how long after its
// last move counts, but that a finger at rest for a tenth of a second throws
// nothing, where UIKit hears of one trembling.
func (t *touchPan) cupertinoVelocity(now time.Time, hostTime float64, axes panAxes) (float32, float32) {
	if t.hostTimed {
		now = hostClock(hostTime)
	}
	if t.n == 0 || now.Sub(t.samples[0].t) > 100*time.Millisecond {
		return 0, 0
	}
	var iv [3][2]float32
	n := 0
	last := t.samples[0]
	for i := 1; i < t.n && n < len(iv); i++ {
		p := t.samples[i]
		dt := float32(last.t.Sub(p.t).Seconds())
		if dt <= 0 {
			continue // sampled together: one move
		}
		iv[n] = [2]float32{(p.x - last.x) / dt, (p.y - last.y) / dt}
		last = p
		n++
	}
	if n == 0 {
		return 0, 0
	}
	for ; n < len(iv); n++ {
		iv[n] = iv[n-1]
	}
	var v [2]float32
	var lift [2]float32
	for a := range v {
		if a == 0 && axes&panX == 0 || a == 1 && axes&panY == 0 {
			continue
		}
		lift[a] = 0.2*iv[0][a] + 0.8*iv[1][a]
		v[a] = 0.25*lift[a] + 0.75*(0.2*iv[1][a]+0.8*iv[2][a])
	}
	if math.Hypot(float64(lift[0]), float64(lift[1])) < flickMin {
		return 0, 0
	}
	return v[0], v[1]
}

// bounceBack and bounceSlow are how a UIScrollView's content goes back from
// past its end (cupertino), each second: where it shows goes bounceBack of
// its way back, and the speed it was thrown at, which carries it on
// meanwhile, slows by bounceSlow. Let go at rest it goes straight back,
// 15% of what is left each sixtieth of a second, with no start to gather
// speed from; thrown at the end, it goes past it by its speed over 30 or so
// and back in half a second. Fitted to iOS 27's (testdata/uiscrollview),
// within the third of a point it rounds to.
const (
	bounceBack = 9.9
	bounceSlow = 12.1
)

// bounceOver is how much of its speed content thrown back over its end
// flings on with, as a UIScrollView's: a refresh after the finger lifts it
// still shows where it was, as its speed slows, and it crosses the end
// later and slower than the curve that starts at once. Fitted to iOS 27's
// throws from 900 to 3600 points a second (bouncecatch.log, reverse*.log),
// within a tenth of the way they go.
const bounceOver = 0.86

// cupertinoBack is where content past its end by x, going at v, is dt
// seconds on, and its speed: x' = v - bounceBack·x, v' = -bounceSlow·v.
func cupertinoBack(x, v, dt float32) (float32, float32) {
	ea := float32(math.Exp(float64(-bounceBack * dt)))
	eb := float32(math.Exp(float64(-bounceSlow * dt)))
	return x*ea + v*(ea-eb)/(bounceSlow-bounceBack), v * eb
}

// cupertinoCrossing is when, within dt seconds, content past its end by x
// and thrown back at v comes back over it, which it does once in that time.
func cupertinoCrossing(x, v, dt float32) float32 {
	lo, hi := float32(0), dt
	for range 24 {
		mid := (lo + hi) / 2
		if at, _ := cupertinoBack(x, v, mid); at*x > 0 {
			lo = mid
		} else {
			hi = mid
		}
	}
	return hi
}
