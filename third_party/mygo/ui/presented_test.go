package ui

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// slowHost is a Tester's host whose frames take d to show.
type slowHost struct {
	*testHost
	d time.Duration
}

func (h *slowHost) present(s *scene.Scene) {
	h.testHost.present(s)
	h.clock = h.clock.Add(h.d)
}

// slowFrame runs a frame of tt that takes d to show: the next comes a
// refresh after it showed.
func slowFrame(tt *Tester, d time.Duration) {
	tt.e.host = &slowHost{tt.h, d}
	tt.Frame()
	tt.e.host = tt.h
	tt.now = tt.h.clock
}

// flightTester shows a tile that flies, over 300 ms along a line, from a
// small box to a large one as detail turns true, with a value animated
// alike. way tells how far the box, the fade from the old tile to the new
// and the value went, from 0 to 1.
func flightTester(before func()) (tt *Tester, detail *Signal[bool], way func() (box, fade, value float64)) {
	a := Animation{Duration: 300 * time.Millisecond, Ease: Linear}
	tr := &Transition{Match: matchTile{1}, Fly: true, Animation: a}
	detail = NewSignal(false)
	var x *Animated
	tt = NewTester(func() {
		if before != nil {
			before()
		}
		x = AnimateTo(func() float32 {
			if detail.Get() {
				return 1
			}
			return 0
		}, a)
		Box().Style(style.Width(400), style.Height(300)).Children(func() {
			Show(detail, func() {
				Box().Style(with(boxAt(200, 100, 200, 200), style.Of(style.Background(style.RGB(0, 0, 255)), Animate(tr))))
			}, func() {
				Box().Style(with(boxAt(0, 0, 50, 50), style.Of(style.Background(style.RGB(255, 0, 0)), Animate(tr))))
			})
		})
	}, 400, 400)
	way = func() (box, fade, value float64) {
		box, fade = math.NaN(), math.NaN()
		mt, _ := tt.e.matches.(*matchTable)
		for _, r := range mt.flying {
			ms := tt.e.flight(r)
			if ms == nil || ms.k == nil {
				continue
			}
			if s := tt.e.ext[r.id].motion.tracks[propSize]; s != nil {
				box, fade = (s.value[0]-50)/150, ms.k.value[0]
			}
		}
		return box, fade, float64(x.Peek())
	}
	return tt, detail, way
}

// What starts in a frame that takes long to show starts as it shows, all
// of it together: a tile flying to its place, the fade from the old tile
// to the new, which goes with its box, and a value animated by the same
// change go on from where that frame showed them, not from 100 ms later.
func TestFlightStartsAsItShows(t *testing.T) {
	const frame = 16.0 / 300
	tt, detail, way := flightTester(nil)
	tt.Frame()
	detail.Set(true)
	slowFrame(tt, 100*time.Millisecond)
	tt.Frame()
	box, fade, value := way()
	if !(box > 0 && box < 4*frame) {
		t.Fatalf("after a frame of 100 ms, the tile is %.2f of its way, want under %.2f", box, 4*frame)
	}
	if math.Abs(fade-box) > 0.01 {
		t.Errorf("the tile is %.2f of its way and the fade to it %.2f: they go together", box, fade)
	}
	// The value is a frame ahead of the box, which starts as it is laid
	// out, as it is when no frame takes long.
	if d := value - box; d < 0 || d > 1.5*frame {
		t.Errorf("the tile is %.2f of its way and the value %.2f: they started together", box, value)
	}

	// A second long frame puts off nothing: they moved already, and go on
	// by the clock.
	slowFrame(tt, 100*time.Millisecond)
	tt.Frame()
	if again, _, _ := way(); again < box+100.0/300 {
		t.Errorf("after a second frame of 100 ms, the tile went from %.2f of its way to %.2f: it was put off twice", box, again)
	}
}

// Two long frames in a row put off what the first showed starting once:
// through the second it goes on by the clock, 116 ms further.
func TestSecondLongFramePutsNothingOff(t *testing.T) {
	tt, detail, way := flightTester(nil)
	tt.Frame()
	detail.Set(true)
	slowFrame(tt, 100*time.Millisecond)
	slowFrame(tt, 100*time.Millisecond)
	tt.Frame()
	if box, _, _ := way(); math.Abs(box-149.0/300) > 0.03 {
		t.Fatalf("after two frames of 100 ms, the tile is %.2f of its way, want %.2f", box, 149.0/300)
	}
}

// What starts at the end of a long frame showed as it started: nothing is
// put off, and nothing brought forward.
func TestStartedLateInAFramePutsNothingOff(t *testing.T) {
	const frame = 16.0 / 300
	var tt *Tester
	late := time.Duration(0)
	tt, detail, way := flightTester(func() {
		// What runs before the layout takes long: the tile starts flying
		// as it is laid out, after it.
		OnFrame(func(Frame) bool {
			if tt != nil {
				tt.h.clock = tt.h.clock.Add(late)
			}
			return true
		})
	})
	tt.Frame()
	detail.Set(true)
	late = 100 * time.Millisecond
	tt.Frame()
	late = 0
	tt.now = tt.h.clock
	tt.Frame()
	if box, _, _ := way(); math.Abs(box-frame) > 0.01 {
		t.Fatalf("a frame after it started, the tile is %.3f of its way, want %.3f", box, frame)
	}
}

// An animated value starts as it shows without any element moving: one
// headed for a target, and one playing keyframes after a delay.
func TestAnimatedStartsAsItShows(t *testing.T) {
	const ms = time.Millisecond
	var to, keys *Animated
	tt := NewTester(func() {
		to = NewAnimated(0, Animation{Duration: 300 * ms, Ease: Linear})
		keys = NewAnimated(0, Animation{})
		// They show, so that their frames do.
		Box().Style(style.Width(100), style.Height(100), style.Background(style.RGB(255, 0, 0))).
			Style(LivePose(AnimatedPose{X: to, Y: keys}))
	}, 400, 400)
	tt.Frame()
	tt.e.handle(func() {
		to.Set(1)
		keys.Play([]Keyframe{{Value: 0}, {At: 300 * ms, Value: 1, Ease: Linear}}, KeyframeOptions{Delay: 32 * ms})
	})
	slowFrame(tt, 100*ms)
	tt.Frame()
	// Three frames in, the first of them the long one; the keyframes two
	// frames later, as their delay says.
	if v := to.Peek(); math.Abs(float64(v)-48.0/300) > 0.03 {
		t.Errorf("after a frame of 100 ms, the value is at %.3f, want %.3f", v, 48.0/300)
	}
	if v := keys.Peek(); math.Abs(float64(v)-16.0/300) > 0.03 {
		t.Errorf("after a frame of 100 ms, the keyframes are at %.3f, want %.3f", v, 16.0/300)
	}
	// A second long frame puts off neither: they go on by the clock, 132 ms
	// further.
	slowFrame(tt, 100*ms)
	tt.Frame()
	if v := to.Peek(); math.Abs(float64(v)-180.0/300) > 0.03 {
		t.Errorf("after a second frame of 100 ms, the value is at %.3f, want %.3f", v, 180.0/300)
	}
	if v := keys.Peek(); math.Abs(float64(v)-148.0/300) > 0.03 {
		t.Errorf("after a second frame of 100 ms, the keyframes are at %.3f, want %.3f", v, 148.0/300)
	}
	tt.Advance(400 * ms)
	if to.Peek() != 1 || keys.Peek() != 1 || !to.Settled() || !keys.Settled() {
		t.Errorf("at rest: %v (%v) and %v (%v)", to.Peek(), to.Settled(), keys.Peek(), keys.Settled())
	}
}

// What a long frame turned elsewhere on its way goes on by the clock,
// whatever holds it: a list of shadows and one of transforms, which mix
// anew from where they were, and an animated color.
func TestTurnedOnItsWayIsNotPutOff(t *testing.T) {
	const ms = time.Millisecond
	a := Animation{Duration: 320 * ms, Ease: Linear}
	tr := &Transition{Animation: a, Pose: true, Shadow: true}
	on := NewSignal(0)
	var el Element
	var c *AnimatedColor
	tt := NewTester(func() {
		c = NewAnimatedColor(style.RGB(0, 0, 0), a)
		el = Box().Style(style.Dynamic(func() style.Attr {
			v := float32(on.Get())
			return style.Of(style.Width(100), style.Height(100),
				style.Shadow(style.BoxShadow{Y: 1, Color: style.RGB(0, 0, 0)}, style.BoxShadow{Y: v * 10, Blur: 10, Color: style.RGB(0, 0, 0)}),
				Transforms([]style.Transform{{X: v * 100}, {Rotate: v * 10}}), Animate(tr))
		}))
	}, 400, 400)
	tt.Frame()
	on.Set(1)
	tt.e.handle(func() { c.Set(style.RGB(255, 0, 0)) })
	tt.Advance(100 * ms)
	on.Set(2)
	tt.e.handle(func() { c.Set(style.RGB(0, 0, 255)) })
	slowFrame(tt, 100*ms)
	tt.Frame()
	// They turned 132 ms before, a frame before the long one.
	m := tt.e.ext[el.id].motion
	for _, l := range []struct {
		name string
		t    *track
	}{{"shadows", m.tracks[propShadows]}, {"transforms", m.tracks[propTransforms]}} {
		if l.t == nil {
			t.Fatalf("the %s do not move", l.name)
		}
		if k := l.t.value[0]; math.Abs(k-132.0/320) > 0.02 {
			t.Errorf("turned on their way in a frame of 100 ms, the %s are %.3f of their way, want %.3f", l.name, k, 132.0/320)
		}
	}
	if k := float64(c.k.Peek()); math.Abs(k-132.0/320) > 0.02 {
		t.Errorf("turned on its way in a frame of 100 ms, the color is %.3f of its way, want %.3f", k, 132.0/320)
	}
}

// And at rest again after they moved, they start as a long frame shows
// them, as what never moved does.
func TestHeadedAgainFromRestStartsAsItShows(t *testing.T) {
	const ms = time.Millisecond
	a := Animation{Duration: 320 * ms, Ease: Linear}
	tr := &Transition{Animation: a, Pose: true, Shadow: true}
	on := NewSignal(0)
	var el Element
	var c *AnimatedColor
	tt := NewTester(func() {
		c = NewAnimatedColor(style.RGB(0, 0, 0), a)
		el = Box().Style(style.Dynamic(func() style.Attr {
			v := float32(on.Get())
			return style.Of(style.Width(100), style.Height(100),
				style.Shadow(style.BoxShadow{Y: 1, Color: style.RGB(0, 0, 0)}, style.BoxShadow{Y: v * 10, Blur: 10, Color: style.RGB(0, 0, 0)}),
				Transforms([]style.Transform{{X: v * 100}, {Rotate: v * 10}}), Animate(tr))
		}))
	}, 400, 400)
	tt.Frame()
	on.Set(1)
	tt.e.handle(func() { c.Set(style.RGB(255, 0, 0)) })
	tt.Advance(500 * ms)
	if tt.e.n(el.id).flags&flagMoving != 0 || !c.k.Settled() {
		t.Fatal("they still move 500 ms on")
	}
	on.Set(2)
	tt.e.handle(func() { c.Set(style.RGB(0, 0, 255)) })
	slowFrame(tt, 100*ms)
	tt.Frame()
	// A refresh before the long frame showed, and the frame after it.
	const want = (32 + 1000.0/60) / 320
	m := tt.e.ext[el.id].motion
	for _, l := range []struct {
		name string
		t    *track
	}{{"shadows", m.tracks[propShadows]}, {"transforms", m.tracks[propTransforms]}} {
		if l.t == nil {
			t.Fatalf("the %s do not move", l.name)
		}
		if k := l.t.value[0]; math.Abs(k-want) > 0.02 {
			t.Errorf("headed again from rest in a frame of 100 ms, the %s are %.3f of their way, want %.3f", l.name, k, want)
		}
	}
	if k := float64(c.k.Peek()); math.Abs(k-want) > 0.02 {
		t.Errorf("headed again from rest in a frame of 100 ms, the color is %.3f of its way, want %.3f", k, want)
	}
}

// An animated value taken over on its way, by keyframes or from them,
// did not start either: 132 ms after it turned in a frame of 100 ms, it
// is 132 ms on.
func TestAnimatedTakenOverIsNotPutOff(t *testing.T) {
	const ms = time.Millisecond
	lin := Animation{Duration: time.Second, Ease: Linear}
	keys := func(to float32) []Keyframe {
		return []Keyframe{{Value: 0}, {At: time.Second, Value: to, Ease: Linear}}
	}
	for _, c := range []struct {
		name        string
		first, then func(x *Animated)
	}{
		{"animated again", func(x *Animated) { x.Animate(1000, lin) }, func(x *Animated) { x.Animate(2000, lin) }},
		{"played", func(x *Animated) { x.Animate(1000, lin) }, func(x *Animated) { x.Play(keys(2000)) }},
		{"playing, played again", func(x *Animated) { x.Play(keys(1000)) }, func(x *Animated) { x.Play(keys(2000)) }},
		{"playing, animated", func(x *Animated) { x.Play(keys(1000)) }, func(x *Animated) { x.Animate(2000, lin) }},
	} {
		var x *Animated
		tt := NewTester(func() {
			x = NewAnimated(0, lin)
			Box().Style(style.Width(100), style.Height(100), style.Background(style.RGB(255, 0, 0))).
				Style(LivePose(AnimatedPose{X: x}))
		}, 400, 400)
		tt.Frame()
		tt.e.handle(func() { c.first(x) })
		tt.Advance(200 * ms)
		tt.e.handle(func() { c.then(x) })
		from := float64(x.Peek())
		slowFrame(tt, 100*ms)
		tt.Frame()
		// Linear over a second, to 2000: how long it went since it turned.
		if went := (float64(x.Peek()) - from) / (2000 - from) * 1000; math.Abs(went-132) > 10 {
			t.Errorf("%s on its way in a frame of 100 ms: 132 ms later it is %.0f ms on", c.name, went)
		}
	}
}

// What starts together in a long frame goes on together, though the frame
// lays one of them out again once time passed: the box of a tile flying
// to a page whose rows take long to make, its place and the fade to it.
func TestFlightLaidOutAgainGoesTogether(t *testing.T) {
	const ms = time.Millisecond
	a := Animation{Duration: 300 * ms, Ease: Linear}
	tr := &Transition{Match: matchTile{1}, Fly: true, Animation: a}
	detail := NewSignal(false)
	var tt *Tester
	tt = NewTester(func() {
		Box().Style(style.Width(400), style.Height(400)).Children(func() {
			Show(detail, func() {
				Box().Style(with(boxAt(200, 100, 200, 250), style.Of(style.Background(style.RGB(0, 0, 255)), Animate(tr)))).Children(func() {
					List(ints(100), self, func(i int, r ListRow) {
						tt.h.clock = tt.h.clock.Add(5 * ms)
						Box().Style(style.Height(25))
					}).Style(style.Height(250))
				})
			}, func() {
				Box().Style(with(boxAt(0, 0, 50, 50), style.Of(style.Background(style.RGB(255, 0, 0)), Animate(tr))))
			})
		})
	}, 400, 400)
	tt.Frame()
	detail.Set(true)
	set := tt.now
	slowFrame(tt, 30*ms)
	flying := tt.e.matches.(*matchTable).flying
	if len(flying) != 1 {
		t.Fatalf("%d tiles fly", len(flying))
	}
	fl := tt.e.flight(flying[0])
	m := tt.e.ext[flying[0].id].motion
	// The box, laid out again, is the furthest on.
	shown := (m.tracks[propSize].value[1] - 50) / 200
	tt.Frame()
	size := (m.tracks[propSize].value[1] - 50) / 200
	place := 1 - m.tracks[propPosition].value[0]/-200
	fade := fl.k.value[0]
	if math.Abs(size-place) > 0.005 || math.Abs(size-fade) > 0.005 {
		t.Errorf("the tile's box is %.3f of its way, its place %.3f and the fade to it %.3f: they go together", size, place, fade)
	}
	if clock := float64(tt.now.Sub(set)) / float64(300*ms); !(size > 0 && size < clock) {
		t.Errorf("the tile is %.3f of its way %.3f of its time after it was sent: it starts as it shows", size, clock)
	}
	// It goes on from where the frame showed it, a frame and a refresh on.
	if want := shown + (16+1000.0/60)/300; !(shown > 0.06) || math.Abs(size-want) > 0.005 {
		t.Errorf("shown %.3f of its way, the tile's box is %.3f of it a frame later, want %.3f", shown, size, want)
	}
}

// A tile sent back on its way did not start: the tile that comes in its
// place takes over where it flew, and goes on by the clock through a long
// frame, as the value beside it does.
func TestFlightTurnedBackIsNotPutOff(t *testing.T) {
	const ms = time.Millisecond
	tt, detail, way := flightTester(nil)
	tt.Frame()
	detail.Set(true)
	tt.Advance(150 * ms)
	there, _, _ := way()
	detail.Set(false)
	slowFrame(tt, 100*ms)
	tt.Frame()
	box, fade, _ := way()
	if math.Abs(fade-116.0/300) > 0.02 {
		t.Errorf("sent back on its way in a frame of 100 ms, the fade to the tile is %.3f of its way a frame later, want %.3f", fade, 116.0/300)
	}
	if back := 1 - box/there; !(there > 0.4) || math.Abs(back-116.0/300) > 0.02 {
		t.Errorf("sent back %.3f of its way there in a frame of 100 ms, its box is %.3f of its way back a frame later, want %.3f", there, back, 116.0/300)
	}
}

// What is on its way holds back nothing that starts beside it: a box
// growing, laid out again well into a long frame, starts to fade as the
// frame shows.
func TestOnItsWayLaidOutHoldsNothingBack(t *testing.T) {
	const ms = time.Millisecond
	tr := &Transition{Size: true, Opacity: true, Animation: Animation{Duration: 300 * ms, Ease: Linear}}
	h, faded := NewSignal(float32(50)), NewSignal(false)
	late := time.Duration(0)
	var tt *Tester
	var el Element
	tt = NewTester(func() {
		// What runs before the layout takes long.
		OnFrame(func(Frame) bool {
			if tt != nil {
				tt.h.clock = tt.h.clock.Add(late)
			}
			return true
		})
		el = Box().Style(style.Dynamic(func() style.Attr {
			o := float32(1)
			if faded.Get() {
				o = 0
			}
			return style.Of(style.Width(100), style.Height(h.Get()), style.Opacity(o), Animate(tr))
		}))
	}, 400, 400)
	tt.Frame()
	h.Set(200)
	tt.Advance(96 * ms)
	h.Set(300)
	faded.Set(true)
	late = 50 * ms
	slowFrame(tt, 100*ms)
	late = 0
	tt.Frame()
	m := tt.e.ext[el.id].motion
	if s := m.tracks[propSize]; s == nil || !s.moving {
		t.Fatal("the box grows no more")
	}
	// Shown 16 ms on, a refresh before the long frame showed and the
	// frame after it.
	const want = (32 + 1000.0/60) / 300
	if o := 1 - m.tracks[propOpacity].value[0]; math.Abs(o-want) > 0.02 {
		t.Errorf("starting to fade in a frame of 150 ms that laid out the box growing, it is %.3f of its way, want %.3f", o, want)
	}
}

// What starts once a long frame showed, as a value following the size it
// tells of an element, starts as that frame shows too.
func TestStartedBySizeStartsAsItShows(t *testing.T) {
	const ms = time.Millisecond
	var x *Animated
	h := NewSignal(float32(50))
	tt := NewTester(func() {
		el := Box().Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Width(100), style.Height(h.Get()), style.Background(style.RGB(255, 0, 0)))
		}))
		size := el.Size()
		x = AnimateTo(func() float32 { return size.Get().Height }, Animation{Duration: 300 * ms, Ease: Linear})
		Box().Style(style.Width(100), style.Height(100), style.Background(style.RGB(255, 0, 0))).
			Style(LivePose(AnimatedPose{X: x}))
	}, 400, 400)
	tt.Advance(time.Second)
	h.Set(150)
	slowFrame(tt, 100*ms)
	tt.Frame()
	if v := float64(x.Peek()-50) / 100; math.Abs(v-33.0/300) > 0.03 {
		t.Errorf("a frame after one of 100 ms told the size, the value is %.3f of its way, want %.3f", v, 33.0/300)
	}
}

// What moved through a frame goes on by the clock, shown or not: a long
// frame puts off neither a value on its way that nothing shows nor one
// waiting out its delay, whatever else the frames between showed.
func TestOnItsWayUnseenIsNotPutOff(t *testing.T) {
	const ms = time.Millisecond
	// after returns where a value going over a second is, and how long
	// after it set off.
	after := func(a Animation, shows bool) (float64, time.Duration) {
		var x *Animated
		n := NewSignal(0)
		tt := NewTester(func() {
			x = NewAnimated(0, a)
			Text(func() string { return fmt.Sprint("n", n.Get()) })
		}, 400, 400)
		tt.Frame()
		tt.e.handle(func() { x.Set(1) })
		set := tt.now
		tt.Advance(96 * ms)
		if shows {
			n.Set(1)
		}
		tt.Advance(96 * ms)
		n.Set(2)
		slowFrame(tt, 100*ms)
		tt.Frame()
		return float64(x.Peek()), tt.now.Sub(set)
	}
	a := Animation{Duration: 1000 * ms, Ease: Linear}
	for _, shows := range []bool{false, true} {
		for _, a.Delay = range []time.Duration{0, 200 * ms} {
			v, d := after(a, shows)
			if want := (d - a.Delay).Seconds(); d < 300*ms || math.Abs(v-want) > 0.005 {
				t.Errorf("%v after it set off with a delay of %v, the last frames one of 100 ms (others showing something: %v), the value is at %.3f, want %.3f", d, a.Delay, shows, v, want)
			}
		}
	}
}

// A value let go where it rests, going as its jumps went, starts as it
// shows as one let go elsewhere does: after a frame of 100 ms it goes on
// as it does a frame later without.
func TestThrownWhereItRestsStartsAsItShows(t *testing.T) {
	const ms = time.Millisecond
	thrown := func(late time.Duration) (at []float64) {
		var x *Animated
		tt := NewTester(func() {
			x = NewAnimated(0, Smooth)
			Box().Style(style.Width(100), style.Height(100), style.Background(style.RGB(255, 0, 0))).
				Style(LivePose(AnimatedPose{X: x}))
		}, 400, 400)
		tt.Frame()
		for i := range 6 {
			tt.e.handle(func() { x.Jump(float32(i*10 - 50)) })
			tt.Frame()
		}
		tt.e.handle(func() { x.Set(0) })
		slowFrame(tt, late)
		for range 14 {
			tt.Frame()
			at = append(at, float64(x.Peek()))
		}
		return at
	}
	want, got := thrown(0), thrown(100*ms)
	// By the clock it would go as it does five frames later.
	if want[8]-want[13] < 3 {
		t.Fatalf("thrown at 625 a second, the value goes %.1f: too little to tell", want)
	}
	for i := range 8 {
		if math.Abs(got[i]-want[i+1]) > 1 {
			t.Fatalf("after a frame of 100 ms the value goes %.1f, want %.1f", got[:8], want[1:9])
		}
	}
}

// An element's transition starts as it shows with nothing else moving in
// the window: no animated value, no loop.
func TestElementAloneStartsAsItShows(t *testing.T) {
	const ms = time.Millisecond
	on := NewSignal(false)
	tr := &Transition{Animation: Animation{Duration: 300 * ms, Ease: Linear}, Pose: true}
	var el Element
	tt := NewTester(func() {
		el = Box().Style(style.Dynamic(func() style.Attr {
			x := float32(0)
			if on.Get() {
				x = 300
			}
			return style.Of(style.Width(50), style.Height(50), style.X(x), Animate(tr))
		}))
	}, 400, 400)
	tt.Frame()
	on.Set(true)
	slowFrame(tt, 100*ms)
	tt.Frame()
	if tt.e.loops != nil {
		t.Fatal("a loop runs")
	}
	if x := tt.e.ext[el.id].motion.tracks[propPose].value[0]; math.Abs(x-(32+1000.0/60)) > 2 {
		t.Errorf("a frame after one of 100 ms, the element is at %.1f, want %.1f", x, 32+1000.0/60)
	}
}

// An element on its way that goes as the frame tells what it showed, as
// a size, has nothing left to tell that the frame ended.
func TestGoneAsItShowsEndsTheFrame(t *testing.T) {
	const ms = time.Millisecond
	on := NewSignal(false)
	h := NewSignal(float32(50))
	gone := NewSignal(false)
	tr := &Transition{Animation: Animation{Duration: 300 * ms, Ease: Linear}, Pose: true}
	tt := NewTester(func() {
		el := Box().Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Width(100), style.Height(h.Get()))
		}))
		size := el.Size()
		Effect(func() {
			if size.Get().Height > 100 {
				gone.Set(true)
			}
		})
		Dynamic(func() {
			if gone.Get() {
				return
			}
			Box().Style(style.Dynamic(func() style.Attr {
				x := float32(0)
				if on.Get() {
					x = 300
				}
				return style.Of(style.Width(50), style.Height(50), style.X(x), Animate(tr))
			}))
		})
	}, 400, 400)
	tt.Frame()
	on.Set(true)
	tt.Frame()
	h.Set(150)
	slowFrame(tt, 100*ms)
	if !gone.Peek() {
		t.Fatal("the frame did not tell the size")
	}
	if len(tt.e.moving) != 1 || tt.e.n(tt.e.moving[0].id).gen == tt.e.moving[0].gen {
		t.Fatalf("the element gone was not among those moving as the frame ended: %v", tt.e.moving)
	}
	tt.Frame()
}

// A frame is long from two refreshes of the display on: a millisecond
// short of them, what starts goes by the clock, as it did.
func TestLongFrameIsTwoRefreshes(t *testing.T) {
	const ms = time.Millisecond
	// after returns how many milliseconds a value is on its way a frame
	// after its first, which took d to show.
	after := func(hz float32, d time.Duration) float64 {
		var x *Animated
		tt := NewTester(func() {
			x = NewAnimated(0, Animation{Duration: 1000 * ms, Ease: Linear})
			Box().Style(style.Width(100), style.Height(100), style.Background(style.RGB(255, 0, 0))).
				Style(LivePose(AnimatedPose{X: x}))
		}, 400, 400)
		tt.h.hz = hz
		tt.Frame()
		tt.e.handle(func() { x.Set(1) })
		slowFrame(tt, d)
		tt.Frame()
		return float64(x.Peek()) * 1000
	}
	for _, c := range []struct {
		hz   float32
		d    time.Duration
		want float64
	}{
		{0, 33 * ms, 65}, {0, 2 * (time.Second / 60), 32 + 1000.0/60}, {0, 34 * ms, 32 + 1000.0/60},
		{60, 33 * ms, 65}, {60, 34 * ms, 32 + 1000.0/60},
		{120, 16 * ms, 48}, {120, 17 * ms, 32 + 1000.0/120},
	} {
		if got := after(c.hz, c.d); math.Abs(got-c.want) > 0.5 {
			t.Errorf("at %v Hz, a frame after one of %v, the value is %.1f ms on its way, want %.1f", c.hz, c.d, got, c.want)
		}
	}
}

// A value waiting at rest, for a delay or for keyframes to play, that is
// sent elsewhere starts as one at rest does, with what starts beside it,
// whatever takes over.
func TestWaitingValueTurnedStartsAsItShows(t *testing.T) {
	const ms = time.Millisecond
	a := Animation{Duration: 300 * ms, Ease: Linear}
	wait := a
	wait.Delay = 400 * ms
	keys := []Keyframe{{Value: 0}, {At: 300 * ms, Value: 2, Ease: Linear}}
	for _, c := range []struct {
		name        string
		wait, there func(x *Animated)
	}{
		{"waiting to move, animated", func(x *Animated) { x.Animate(1, wait) }, func(x *Animated) { x.Animate(2, a) }},
		{"waiting to move, played", func(x *Animated) { x.Animate(1, wait) }, func(x *Animated) { x.Play(keys) }},
		{"waiting to play, animated", func(x *Animated) { x.Play(keys, KeyframeOptions{Delay: 400 * ms}) }, func(x *Animated) { x.Animate(2, a) }},
		{"waiting to play, played", func(x *Animated) { x.Play(keys, KeyframeOptions{Delay: 400 * ms}) }, func(x *Animated) { x.Play(keys) }},
	} {
		var x, y *Animated
		tt := NewTester(func() {
			x, y = NewAnimated(0, a), NewAnimated(0, a)
			Box().Style(style.Width(100), style.Height(100), style.Background(style.RGB(255, 0, 0))).
				Style(LivePose(AnimatedPose{X: x, Y: y}))
		}, 400, 400)
		tt.Frame()
		tt.e.handle(func() { c.wait(x) })
		tt.Advance(96 * ms)
		tt.e.handle(func() { c.there(x); y.Set(2) })
		slowFrame(tt, 100*ms)
		tt.Frame()
		if math.Abs(float64(x.Peek()-y.Peek())) > 0.005 || math.Abs(float64(y.Peek())-2*(32+1000.0/60)/300) > 0.02 {
			t.Errorf("%s: sent together in a frame of 100 ms, the value that waited is at %.3f and the one at rest at %.3f, want %.3f", c.name, x.Peek(), y.Peek(), 2*(32+1000.0/60)/300)
		}
	}
}

// So does one whose wait ran out since the frame before, which showed it
// waiting still: by the clock it is on its way, but no frame showed it
// there, and what it is sent to is seen from its start.
func TestWaitOverUnseenTurnedStartsAsItShows(t *testing.T) {
	const ms = time.Millisecond
	a := Animation{Duration: 300 * ms, Ease: Linear}
	wait := a
	wait.Delay = 20 * ms
	keys := []Keyframe{{Value: 0}, {At: 300 * ms, Value: 2, Ease: Linear}}
	for _, c := range []struct {
		name        string
		wait, there func(x *Animated)
	}{
		{"waiting to move, animated", func(x *Animated) { x.Animate(1, wait) }, func(x *Animated) { x.Animate(2, a) }},
		{"waiting to move, played", func(x *Animated) { x.Animate(1, wait) }, func(x *Animated) { x.Play(keys) }},
		{"waiting to play, animated", func(x *Animated) { x.Play(keys, KeyframeOptions{Delay: 20 * ms}) }, func(x *Animated) { x.Animate(2, a) }},
		{"waiting to play, played", func(x *Animated) { x.Play(keys, KeyframeOptions{Delay: 20 * ms}) }, func(x *Animated) { x.Play(keys) }},
	} {
		var x, y, z *Animated
		tt := NewTester(func() {
			x, y, z = NewAnimated(0, a), NewAnimated(0, a), NewAnimated(1, a)
			Box().Style(style.Width(100), style.Height(100), style.Background(style.RGB(255, 0, 0))).
				Style(LivePose(AnimatedPose{X: x, Y: y, Scale: z}))
		}, 400, 400)
		tt.Frame()
		sent := tt.h.clock
		// z moves, so that the frame draws: it comes 16 ms later, 4 ms
		// before the wait ends, and takes 10 ms to show.
		tt.e.handle(func() { c.wait(x); z.Animate(2, a) })
		slowFrame(tt, 10*ms)
		if x.Peek() != 0 || tt.h.clock.Sub(sent) != 26*ms {
			t.Fatalf("%s: the frame shows the value at %.3f and ends %v after it was sent", c.name, x.Peek(), tt.h.clock.Sub(sent))
		}
		tt.e.handle(func() { c.there(x); y.Set(2) })
		slowFrame(tt, 100*ms)
		tt.Frame()
		if math.Abs(float64(x.Peek()-y.Peek())) > 0.05 || math.Abs(float64(y.Peek())-2*(32+1000.0/60)/300) > 0.02 {
			t.Errorf("%s: sent together in a frame of 100 ms, the value whose wait ran out unseen is at %.3f and the one at rest at %.3f, want %.3f", c.name, x.Peek(), y.Peek(), 2*(32+1000.0/60)/300)
		}
	}
}

// So does a value at rest that the handler sending it sends again at
// once: what takes over had nothing on its way to go on from.
func TestValueSentAgainAtOnceStartsAsItShows(t *testing.T) {
	const ms = time.Millisecond
	a := Animation{Duration: 300 * ms, Ease: Linear}
	keys := []Keyframe{{Value: 0}, {At: 300 * ms, Value: 2, Ease: Linear}}
	elsewhere := func(x *Animated) { x.Animate(1, a) }
	animate := func(x *Animated) { x.Animate(2, a) }
	play := func(x *Animated) { x.Play(keys) }
	for _, c := range []struct {
		name        string
		first, then func(x *Animated)
	}{
		{"played, animated", play, animate},
		{"played, played", play, play},
		{"animated, played", elsewhere, play},
		{"animated, animated", elsewhere, animate},
	} {
		var x, y *Animated
		tt := NewTester(func() {
			x, y = NewAnimated(0, a), NewAnimated(0, a)
			Box().Style(style.Width(100), style.Height(100), style.Background(style.RGB(255, 0, 0))).
				Style(LivePose(AnimatedPose{X: x, Y: y}))
		}, 400, 400)
		tt.Frame()
		tt.e.handle(func() { c.first(x); c.then(x); c.then(y) })
		slowFrame(tt, 100*ms)
		tt.Frame()
		if math.Abs(float64(x.Peek()-y.Peek())) > 0.005 || math.Abs(float64(y.Peek())-2*(32+1000.0/60)/300) > 0.02 {
			t.Errorf("%s: in a frame of 100 ms, the value sent twice is at %.3f and the one sent once at %.3f, want %.3f", c.name, x.Peek(), y.Peek(), 2*(32+1000.0/60)/300)
		}
	}
}

// And so does a value or a color on its way that the handler sending it
// on first stops where it is, or sets at once: it is put at rest, and
// starts from there with what starts beside it.
func TestPutAtRestOnItsWayStartsAsItShows(t *testing.T) {
	const ms = time.Millisecond
	lin := Animation{Duration: time.Second, Ease: Linear}
	keys := []Keyframe{{Value: 0}, {At: time.Second, Value: 2000, Ease: Linear}}
	const want = 32 + 1000.0/60
	type step struct {
		name string
		do   func(x *Animated)
	}
	for _, rest := range []step{{"stopped", func(x *Animated) { x.Stop() }}, {"set at once", func(x *Animated) { x.Jump(x.Peek()) }}} {
		for _, then := range []step{{"animated", func(x *Animated) { x.Animate(2000, lin) }}, {"played", func(x *Animated) { x.Play(keys) }}} {
			var x, y *Animated
			tt := NewTester(func() {
				x, y = NewAnimated(0, lin), NewAnimated(0, lin)
				Box().Style(style.Width(100), style.Height(100), style.Background(style.RGB(255, 0, 0))).
					Style(LivePose(AnimatedPose{X: x, Y: y}))
			}, 400, 400)
			tt.Frame()
			tt.e.handle(func() { x.Animate(1000, lin) })
			tt.Advance(200 * ms)
			tt.e.handle(func() { rest.do(x); then.do(x); y.Animate(2000, lin) })
			from := float64(x.Peek())
			if from <= 0 {
				t.Fatalf("%s: the value did not move", rest.name)
			}
			slowFrame(tt, 100*ms)
			tt.Frame()
			went, beside := (float64(x.Peek())-from)/(2000-from)*1000, float64(y.Peek())/2
			if math.Abs(went-want) > 5 || math.Abs(beside-want) > 5 {
				t.Errorf("%s on its way, then %s in a frame of 100 ms: 132 ms later it is %.0f ms on and the value sent beside it %.0f, want %.0f", rest.name, then.name, went, beside, want)
			}
		}
	}
	for _, rest := range []struct {
		name string
		do   func(c *AnimatedColor)
	}{{"stopped", func(c *AnimatedColor) { c.Stop() }}, {"set at once", func(c *AnimatedColor) { c.Jump(style.RGB(0, 255, 0)) }}} {
		var c *AnimatedColor
		tt := NewTester(func() {
			c = NewAnimatedColor(style.RGB(0, 0, 0), lin)
			Box().Style(style.Width(100), style.Height(100), style.Dynamic(func() style.Attr { return style.Background(c.Get()) }))
		}, 400, 400)
		tt.Frame()
		tt.e.handle(func() { c.Animate(style.RGB(255, 0, 0), lin) })
		tt.Advance(200 * ms)
		if k := c.k.Peek(); k <= 0 || k >= 1 {
			t.Fatalf("%s: the color is %.3f of its way", rest.name, k)
		}
		tt.e.handle(func() { rest.do(c); c.Animate(style.RGB(0, 0, 255), lin) })
		slowFrame(tt, 100*ms)
		tt.Frame()
		if went := float64(c.k.Peek()) * 1000; math.Abs(went-want) > 5 {
			t.Errorf("a color %s on its way, then animated in a frame of 100 ms: 132 ms later it is %.0f ms on, want %.0f", rest.name, went, want)
		}
	}
}

// But one that waits in place of what was on its way, taken over again
// before a frame showed it waiting, did not start: 132 ms after it turned
// in a frame of 100 ms, it is 132 ms on.
func TestWaitingInPlaceOfMovingTakenOverIsNotPutOff(t *testing.T) {
	const ms = time.Millisecond
	lin := Animation{Duration: time.Second, Ease: Linear}
	wait := lin
	wait.Delay = 400 * ms
	keys := func(to float32) []Keyframe {
		return []Keyframe{{Value: 0}, {At: time.Second, Value: to, Ease: Linear}}
	}
	type step struct {
		name string
		do   func(x *Animated)
	}
	for _, first := range []step{{"moving", func(x *Animated) { x.Animate(1000, lin) }}, {"playing", func(x *Animated) { x.Play(keys(1000)) }}} {
		for _, then := range []step{{"waits to move", func(x *Animated) { x.Animate(700, wait) }}, {"waits to play", func(x *Animated) { x.Play(keys(700), KeyframeOptions{Delay: 400 * ms}) }}} {
			for _, last := range []step{{"animated", func(x *Animated) { x.Animate(2000, lin) }}, {"played", func(x *Animated) { x.Play(keys(2000)) }}} {
				var x *Animated
				tt := NewTester(func() {
					x = NewAnimated(0, lin)
					Box().Style(style.Width(100), style.Height(100), style.Background(style.RGB(255, 0, 0))).
						Style(LivePose(AnimatedPose{X: x}))
				}, 400, 400)
				tt.Frame()
				tt.e.handle(func() { first.do(x) })
				tt.Advance(200 * ms)
				tt.e.handle(func() { then.do(x); last.do(x) })
				from := float64(x.Peek())
				slowFrame(tt, 100*ms)
				tt.Frame()
				if went := (float64(x.Peek()) - from) / (2000 - from) * 1000; math.Abs(went-132) > 10 {
					t.Errorf("%s, it %s, then is %s in a frame of 100 ms: 132 ms later it is %.0f ms on", first.name, then.name, last.name, went)
				}
			}
		}
	}
}

// And once a frame showed it waiting there, at rest, it starts when it is
// taken over, as any value waiting does: 132 ms after a frame of 100 ms,
// it is a refresh and two frames on.
func TestShownWaitingInPlaceOfMovingStartsAsItShows(t *testing.T) {
	const ms = time.Millisecond
	lin := Animation{Duration: time.Second, Ease: Linear}
	wait := lin
	wait.Delay = 400 * ms
	keys := func(to float32) []Keyframe {
		return []Keyframe{{Value: 0}, {At: time.Second, Value: to, Ease: Linear}}
	}
	type step struct {
		name string
		do   func(x *Animated)
	}
	for _, first := range []step{{"moving", func(x *Animated) { x.Animate(1000, lin) }}, {"playing", func(x *Animated) { x.Play(keys(1000)) }}} {
		for _, then := range []step{{"waits to move", func(x *Animated) { x.Animate(700, wait) }}, {"waits to play", func(x *Animated) { x.Play(keys(700), KeyframeOptions{Delay: 400 * ms}) }}} {
			for _, last := range []step{{"animated", func(x *Animated) { x.Animate(2000, lin) }}, {"played", func(x *Animated) { x.Play(keys(2000)) }}} {
				if first.name == "moving" && then.name == "waits to move" {
					// It moves on as it waits to turn: it is not at rest.
					continue
				}
				var x *Animated
				tt := NewTester(func() {
					x = NewAnimated(0, lin)
					Box().Style(style.Width(100), style.Height(100), style.Background(style.RGB(255, 0, 0))).
						Style(LivePose(AnimatedPose{X: x}))
				}, 400, 400)
				tt.Frame()
				tt.e.handle(func() { first.do(x) })
				tt.Advance(200 * ms)
				tt.e.handle(func() { then.do(x) })
				tt.Advance(96 * ms)
				tt.e.handle(func() { last.do(x) })
				from := float64(x.Peek())
				slowFrame(tt, 100*ms)
				tt.Frame()
				if went, want := (float64(x.Peek())-from)/(2000-from)*1000, 32+1000.0/60; math.Abs(went-want) > 10 {
					t.Errorf("%s, it %s, a frame shows it, then it is %s in a frame of 100 ms: 132 ms later it is %.0f ms on, want %.0f", first.name, then.name, last.name, went, want)
				}
			}
		}
	}
}

// What the frame before showed on its way goes on by the clock when it
// is sent on, though the clock ended its way since, all of an element
// alike: what keeps its values (its opacity, its colors), what takes new
// ones (its shadows, its transforms), what the layout sends on (its
// size), and a color and a value beside it. An animation of 120 ms ends
// as the first of two frames of 100 ms shows.
func TestSentOnAsItEndedIsNotPutOff(t *testing.T) {
	const ms = time.Millisecond
	a, b := Animation{Duration: 120 * ms, Ease: Linear}, Animation{Duration: 320 * ms, Ease: Linear}
	on := NewSignal(0)
	var el Element
	var c *AnimatedColor
	var x *Animated
	tt := NewTester(func() {
		c, x = NewAnimatedColor(style.RGB(0, 0, 0), a), NewAnimated(0, a)
		el = Box().Style(style.Dynamic(func() style.Attr {
			v, an := float32(on.Get()), a
			if v == 2 {
				an = b
			}
			return style.Of(style.Width(100+50*v), style.Height(100), style.Opacity(1-v/10), style.Background(style.RGB(uint8(v*50), 0, 0)),
				style.Shadow(style.BoxShadow{Y: 1, Color: style.RGB(0, 0, 0)}, style.BoxShadow{Y: v * 10, Blur: 10, Color: style.RGB(0, 0, 0)}),
				Transforms([]style.Transform{{X: v * 100}, {Rotate: v * 10}}),
				Animate(&Transition{Animation: an, Pose: true, Shadow: true, Opacity: true, Colors: true, Size: true}))
		}))
	}, 400, 400)
	tt.Frame()
	on.Set(1)
	tt.e.handle(func() { c.Animate(style.RGB(255, 0, 0), a); x.Animate(1, a) })
	tt.Frame()
	tt.Advance(32 * ms)
	slowFrame(tt, 100*ms)
	on.Set(2)
	tt.e.handle(func() { c.Animate(style.RGB(0, 0, 255), b); x.Animate(2, b) })
	slowFrame(tt, 100*ms)
	tt.Frame()
	m := tt.e.ext[el.id].motion
	for _, p := range []struct {
		name string
		t    *track
		on   float64
	}{
		{"opacity", m.tracks[propOpacity], 132}, {"background", m.tracks[propBackground], 132},
		{"shadows", m.tracks[propShadows], 132}, {"transforms", m.tracks[propTransforms], 132},
		// Sent on as the frame laid it out, a refresh after the others.
		{"size", m.tracks[propSize], 116},
		{"color", &c.k.tr, 132}, {"value", &x.tr, 132},
	} {
		if p.t == nil {
			t.Errorf("its %s does not move", p.name)
		} else if k, want := wayOf(p.t), p.on/320; math.Abs(k-want) > 0.02 {
			t.Errorf("sent on in a frame of 100 ms as its way had ended unseen, its %s is %.3f of its way a frame later, want %.3f", p.name, k, want)
		}
	}
}

// Nor is what the clock brings to rest in the frame that sends it on,
// before the layout does: a box 44 ms from its size and its opacity,
// sent on in a frame that runs 50 ms before it lays out, and takes 100 ms
// to show.
func TestSentOnAsItEndsIsNotPutOff(t *testing.T) {
	const ms = time.Millisecond
	tr := &Transition{Size: true, Opacity: true, Animation: Animation{Duration: 300 * ms, Ease: Linear}}
	on := NewSignal(0)
	late := time.Duration(0)
	var tt *Tester
	var el Element
	tt = NewTester(func() {
		// What runs before the layout takes long.
		OnFrame(func(Frame) bool {
			if tt != nil {
				tt.h.clock = tt.h.clock.Add(late)
			}
			return true
		})
		el = Box().Style(style.Dynamic(func() style.Attr {
			v := float32(on.Get())
			return style.Of(style.Width(100), style.Height(50+100*v), style.Opacity(1-v/4), Animate(tr))
		}))
	}, 400, 400)
	tt.Frame()
	on.Set(1)
	tt.Advance(240 * ms)
	m := tt.e.ext[el.id].motion
	if s, o := m.tracks[propSize], m.tracks[propOpacity]; s == nil || !s.moving || o == nil || !o.moving {
		t.Fatal("the box grows or fades no more")
	}
	on.Set(2)
	late = 50 * ms
	slowFrame(tt, 100*ms)
	late = 0
	tt.Frame()
	// Its opacity was sent on 16 ms before the long frame, its size 50 ms
	// into it: 182 and 116 ms before the frame after.
	for _, p := range []struct {
		name string
		t    *track
		on   float64
	}{{"opacity", m.tracks[propOpacity], 182}, {"size", m.tracks[propSize], 116}} {
		if p.t == nil {
			t.Errorf("its %s does not move", p.name)
		} else if k, want := wayOf(p.t), p.on/300; math.Abs(k-want) > 0.02 {
			t.Errorf("sent on as its way ended, in a frame of 150 ms, its %s is %.3f of its way a frame later, want %.3f", p.name, k, want)
		}
	}
}

// Nor is what waited to turn, on its way, as the clock ended that way,
// turned again before a frame showed it at rest: its opacity, which
// keeps its values, as its transforms, which take new ones.
func TestTurnedAgainAsItEndedWaitingIsNotPutOff(t *testing.T) {
	const ms = time.Millisecond
	on := NewSignal(0)
	var el Element
	tt := NewTester(func() {
		el = Box().Style(style.Dynamic(func() style.Attr {
			v := float32(on.Get())
			a := Animation{Duration: 300 * ms, Ease: Linear}
			if v == 2 {
				a.Delay = 200 * ms
			}
			return style.Of(style.Width(100), style.Height(100), style.Opacity(1-v/10),
				Transforms([]style.Transform{{X: v * 100}, {Rotate: v * 10}}), Animate(&Transition{Animation: a, Pose: true, Opacity: true}))
		}))
	}, 400, 400)
	tt.Frame()
	on.Set(1)
	tt.Advance(256 * ms)
	tt.e.handle(func() { on.Set(2) })
	// The rest of what handles the input takes 60 ms, past the end of
	// their way.
	tt.h.clock = tt.h.clock.Add(60 * ms)
	tt.now = tt.h.clock
	tt.e.handle(func() { on.Set(3) })
	slowFrame(tt, 100*ms)
	tt.Frame()
	m := tt.e.ext[el.id].motion
	for _, p := range []struct {
		name string
		t    *track
	}{{"opacity", m.tracks[propOpacity]}, {"transforms", m.tracks[propTransforms]}} {
		if p.t == nil {
			t.Errorf("its %s does not move", p.name)
		} else if k, want := wayOf(p.t), 132.0/300; math.Abs(k-want) > 0.02 {
			t.Errorf("turned again as it waited, its way ended, in a frame of 100 ms, its %s is %.3f of its way a frame later, want %.3f", p.name, k, want)
		}
	}
}

// A value on its way that waits to turn, sent elsewhere in a long frame,
// goes on as one on its way does: it did not start.
func TestWaitingOnItsWayTurnedIsNotPutOff(t *testing.T) {
	const ms = time.Millisecond
	a := Animation{Duration: time.Second, Ease: Linear}
	wait := a
	wait.Delay = 400 * ms
	var x, y *Animated
	tt := NewTester(func() {
		x, y = NewAnimated(0, a), NewAnimated(0, a)
		Box().Style(style.Width(100), style.Height(100), style.Background(style.RGB(255, 0, 0))).
			Style(LivePose(AnimatedPose{X: x, Y: y}))
	}, 400, 400)
	tt.Frame()
	tt.e.handle(func() { x.Animate(10, a); y.Animate(10, a) })
	tt.Advance(96 * ms)
	tt.e.handle(func() { x.Animate(20, wait) })
	tt.Advance(96 * ms)
	if x.Peek() != y.Peek() || x.Peek() <= 0 {
		t.Fatalf("on their way alike, the values are at %.3f and %.3f", x.Peek(), y.Peek())
	}
	tt.e.handle(func() { x.Animate(30, a); y.Animate(30, a) })
	slowFrame(tt, 100*ms)
	tt.Frame()
	if x.Peek() != y.Peek() {
		t.Errorf("turned together in a frame of 100 ms, the value that waited to turn is at %.3f and the other at %.3f", x.Peek(), y.Peek())
	}
}

// wayOf returns how far the values of t went, from where they started
// along their curve to where they go: from 0 to 1.
func wayOf(t *track) float64 {
	for i := range t.n {
		if t.target[i] != t.from[i] {
			return (t.value[i] - t.from[i]) / (t.target[i] - t.from[i])
		}
	}
	return math.NaN()
}

// tileTurned shows a tile of tr, which has a Match, as first styles it,
// then as second does, and, on of its way there, in a frame of 100 ms, as
// third does: it returns the motion of the third tile, a frame later.
func tileTurned(t *testing.T, tr *Transition, on time.Duration, first, second, third style.Attr) *motionState {
	t.Helper()
	step := NewSignal(0)
	var last Element
	tt := NewTester(func() {
		Box().Style(style.Width(400), style.Height(400)).Children(func() {
			Show(func() bool { return step.Get() == 2 }, func() {
				last = Box().Style(with(third, Animate(tr)))
			}, func() {
				Show(func() bool { return step.Get() == 1 }, func() {
					Box().Style(with(second, Animate(tr)))
				}, func() {
					Box().Style(with(first, Animate(tr)))
				})
			})
		})
	}, 400, 400)
	tt.Frame()
	step.Set(1)
	tt.Advance(on)
	step.Set(2)
	slowFrame(tt, 100*time.Millisecond)
	tt.Frame()
	x := tt.e.ext[last.id]
	if x == nil || x.motion == nil || tt.e.n(last.id).flags&flagMoving == 0 {
		t.Fatal("the tile turned does not move")
	}
	return x.motion
}

// A tile sent back on its way did not start, whatever of it was on its
// way: growing where it is, its place never moved; moved as it is, its
// size never did; flying in its box to one that looks the same, only how
// far it flew did; and staying in its box, only its colors.
func TestTileSentBackIsNotPutOff(t *testing.T) {
	a := Animation{Duration: 300 * time.Millisecond, Ease: Linear}
	red, blue := style.Background(style.RGB(255, 0, 0)), style.Background(style.RGB(0, 0, 255))
	for _, c := range []struct {
		name     string
		fly      bool
		from, to style.Attr
		went     func(m *motionState) float64
	}{
		{"flying, grown in place", true, with(boxAt(0, 0, 50, 50), red), with(boxAt(0, 0, 200, 200), blue), func(m *motionState) float64 { return m.match.(*matchState).k.value[0] }},
		{"flying, grown in place: its size", true, with(boxAt(0, 0, 50, 50), red), with(boxAt(0, 0, 200, 200), blue), func(m *motionState) float64 { return wayOf(m.tracks[propSize]) }},
		{"flying in its box", true, with(boxAt(0, 0, 50, 50), red), with(boxAt(0, 0, 50, 50), red), func(m *motionState) float64 { return m.match.(*matchState).k.value[0] }},
		{"grown in place", false, with(boxAt(0, 0, 50, 50), red), with(boxAt(0, 0, 200, 200), red), func(m *motionState) float64 { return wayOf(m.tracks[propSize]) }},
		{"moved", false, with(boxAt(0, 0, 50, 50), red), with(boxAt(200, 100, 50, 50), red), func(m *motionState) float64 { return wayOf(m.tracks[propPosition]) }},
		{"its colors changed in its box", false, with(boxAt(0, 0, 50, 50), red), with(boxAt(0, 0, 50, 50), blue), func(m *motionState) float64 { return wayOf(m.tracks[propBackground]) }},
	} {
		m := tileTurned(t, &Transition{Match: matchTile{1}, Fly: c.fly, Animation: a}, 150*time.Millisecond, c.from, c.to, c.from)
		if k := c.went(m); math.Abs(k-116.0/300) > 0.02 {
			t.Errorf("%s: sent back on its way in a frame of 100 ms, the tile is %.3f of its way back a frame later, want %.3f", c.name, k, 116.0/300)
		}
	}
}

// Nor did one sent on as the tile it comes from set off, growing where it
// is: that one's place, noted with its size though it never moved, is not
// what it goes on from.
func TestTileSentOnAtOnceIsNotPutOff(t *testing.T) {
	a := Animation{Duration: 300 * time.Millisecond, Ease: Linear}
	red := style.Background(style.RGB(255, 0, 0))
	for _, fly := range []bool{false, true} {
		m := tileTurned(t, &Transition{Match: matchTile{1}, Fly: fly, Animation: a}, 0,
			with(boxAt(0, 0, 50, 50), red), with(boxAt(0, 0, 200, 200), red), with(boxAt(200, 100, 200, 200), red))
		if k := wayOf(m.tracks[propPosition]); math.Abs(k-116.0/300) > 0.02 {
			t.Errorf("fly %v: sent on in a frame of 100 ms as the tile it comes from set off, the tile is %.3f of its way a frame later, want %.3f", fly, k, 116.0/300)
		}
	}
}

// A tile whose colors are on their way, as one pressed, starts when it
// flies elsewhere, moved, grown, or both, at once or after a delay: what
// moved was not its box.
func TestFlightFromColorsOnTheirWayStartsAsItShows(t *testing.T) {
	const ms = time.Millisecond
	for _, delay := range []time.Duration{0, 16 * ms, 60 * ms} {
		a := Animation{Duration: 300 * ms, Ease: Linear, Delay: delay}
		tr := &Transition{Match: matchTile{1}, Fly: true, Animation: a}
		for _, to := range []style.Attr{boxAt(200, 100, 200, 200), boxAt(200, 100, 50, 50), boxAt(0, 0, 200, 200)} {
			detail, pressed := NewSignal(false), NewSignal(false)
			var small, large Element
			tt := NewTester(func() {
				Box().Style(style.Width(400), style.Height(400)).Children(func() {
					Show(detail, func() {
						large = Box().Style(with(to, style.Of(style.Background(style.RGB(0, 0, 255)), Animate(tr))))
					}, func() {
						small = Box().Style(style.Dynamic(func() style.Attr {
							bg := style.RGB(255, 0, 0)
							if pressed.Get() {
								bg = style.RGB(100, 0, 0)
							}
							return with(boxAt(0, 0, 50, 50), style.Of(style.Background(bg), Animate(tr)))
						}))
					})
				})
			}, 400, 400)
			tt.Frame()
			pressed.Set(true)
			tt.Advance(delay + 48*ms)
			if m := tt.e.ext[small.id].motion; m == nil || m.tracks[propBackground] == nil || !m.tracks[propBackground].moving {
				t.Fatal("pressed, the colors of the tile do not move")
			}
			detail.Set(true)
			slowFrame(tt, 100*ms)
			tt.Frame()
			fl, _ := tt.e.ext[large.id].motion.match.(*matchState)
			if fl == nil || fl.k == nil {
				t.Fatal("the tile does not fly")
			}
			// A refresh before the long frame showed, and the frame after
			// it, less its delay.
			on := 16 + 1000.0/60 - float64(delay/ms)
			if k, want := fl.k.value[0], max(on, 0)/300; math.Abs(k-want) > 0.02 {
				t.Errorf("flying off after %v as its colors moved, in a frame of 100 ms, the tile is %.3f of its way a frame later, want %.3f", delay, k, want)
			}
			if left := fl.k.pendingAt.Sub(tt.h.clock); on < 0 && (!fl.k.pending || math.Abs(float64(left)/float64(ms)+on) > 1) {
				t.Errorf("flying off after %v as its colors moved, in a frame of 100 ms, the tile waits %v more a frame later (%v), want %.1f ms", delay, left, fl.k.pending, -on)
			}
		}
	}
}

// So does one that flies off from a tile flying in its box, to one that
// looks the same: how far that one flew is not its box moving either.
func TestFlightFromTileFlyingInItsBoxStartsAsItShows(t *testing.T) {
	const ms = time.Millisecond
	tr := &Transition{Match: matchTile{1}, Fly: true, Animation: Animation{Duration: 300 * ms, Ease: Linear}}
	red := style.Background(style.RGB(255, 0, 0))
	for _, to := range []style.Attr{boxAt(200, 100, 200, 200), boxAt(200, 100, 50, 50), boxAt(0, 0, 200, 200)} {
		m := tileTurned(t, tr, 48*ms, with(boxAt(0, 0, 50, 50), red), with(boxAt(0, 0, 50, 50), red), with(to, red))
		fl, _ := m.match.(*matchState)
		if fl == nil || fl.k == nil {
			t.Fatal("the tile does not fly")
		}
		// A refresh before the long frame showed, and the frame after it.
		if k, want := fl.k.value[0], (16+1000.0/60)/300; math.Abs(k-want) > 0.02 {
			t.Errorf("flying off from a tile flying in its box, in a frame of 100 ms, the tile is %.3f of its way a frame later, want %.3f", k, want)
		}
	}
}

// A text whose content changes again on its way did not start: the
// change goes on by the clock, however the content changes.
func TestContentTurnedOnItsWayIsNotPutOff(t *testing.T) {
	const ms = time.Millisecond
	for _, ct := range []ContentTransition{{}, {Numeric: true}, {Morph: true}} {
		ct.Animation = Animation{Duration: 300 * ms, Ease: Linear}
		n := NewSignal(10)
		var el Element
		tt := NewTester(func() {
			el = Text(func() string { return fmt.Sprint(n.Get()) }).ContentTransition(ct)
		}, 400, 400)
		tt.Frame()
		n.Set(11)
		tt.Advance(100 * ms)
		n.Set(12)
		slowFrame(tt, 100*ms)
		tt.Frame()
		c := tt.e.ext[el.id].motion.tracks[propContent]
		if c == nil {
			t.Fatalf("numeric %v, morph %v: the content does not change", ct.Numeric, ct.Morph)
		}
		// It changed again as the long frame was laid out, or before it.
		if k := c.value[0]; k < 116.0/300-0.02 || k > 132.0/300+0.02 {
			t.Errorf("numeric %v, morph %v: changed again on its way in a frame of 100 ms, the content is %.3f of its way a frame later, want %.3f to %.3f", ct.Numeric, ct.Morph, k, 116.0/300, 132.0/300)
		}
	}
}

// turnedTester shows a box whose shadows, transforms and opacity go where
// on says as a says, and a color beside it.
func turnedTester(a Animation, on *Signal[int]) (tt *Tester, c *AnimatedColor, motion func() *motionState) {
	tr := &Transition{Animation: a, Pose: true, Shadow: true, Opacity: true}
	var el Element
	tt = NewTester(func() {
		c = NewAnimatedColor(style.RGB(0, 0, 0), a)
		el = Box().Style(style.Dynamic(func() style.Attr {
			v := float32(on.Get())
			return style.Of(style.Width(100), style.Height(100), style.Opacity(1-v/10),
				style.Shadow(style.BoxShadow{Y: 1, Color: style.RGB(0, 0, 0)}, style.BoxShadow{Y: v * 10, Blur: 10, Color: style.RGB(0, 0, 0)}),
				Transforms([]style.Transform{{X: v * 100}, {Rotate: v * 10}}), Animate(tr))
		}))
	}, 400, 400)
	return tt, c, func() *motionState { return tt.e.ext[el.id].motion }
}

// What waits to turn in place of what was on its way, turned again
// before a frame showed it waiting, did not start: the shadows, the
// transforms and the color go on by the clock, however often they turn.
func TestTurnedTwiceWaitingIsNotPutOff(t *testing.T) {
	const ms = time.Millisecond
	a := Animation{Duration: 320 * ms, Ease: Linear, Delay: 48 * ms}
	for turns := 1; turns <= 3; turns++ {
		on := NewSignal(0)
		tt, c, motion := turnedTester(a, on)
		tt.Frame()
		on.Set(1)
		tt.e.handle(func() { c.Set(style.RGB(255, 0, 0)) })
		tt.Advance(160 * ms)
		for i := range turns {
			on.Set(2 + i)
			tt.e.handle(func() { c.Set(style.RGB(0, 0, uint8(200+i))) })
		}
		slowFrame(tt, 100*ms)
		tt.Frame()
		// They turned 132 ms before, and waited 48 of them.
		const want = (132.0 - 48) / 320
		m := motion()
		for _, l := range []struct {
			name string
			t    *track
		}{{"shadows", m.tracks[propShadows]}, {"transforms", m.tracks[propTransforms]}} {
			if l.t == nil {
				t.Fatalf("the %s do not move", l.name)
			}
			if k := l.t.value[0]; math.Abs(k-want) > 0.02 {
				t.Errorf("turned %d times on their way in a frame of 100 ms, the %s are %.3f of their way, want %.3f", turns, l.name, k, want)
			}
		}
		if k := float64(c.k.Peek()); math.Abs(k-want) > 0.02 {
			t.Errorf("turned %d times on its way in a frame of 100 ms, the color is %.3f of its way, want %.3f", turns, k, want)
		}
	}
}

// Sent off from rest, then elsewhere before a frame showed them, they
// started in that frame, as what is sent off once does.
func TestSentTwiceFromRestStartsAsItShows(t *testing.T) {
	const ms = time.Millisecond
	for _, delay := range []time.Duration{0, 16 * ms} {
		a := Animation{Duration: 320 * ms, Ease: Linear, Delay: delay}
		on := NewSignal(0)
		tt, c, motion := turnedTester(a, on)
		tt.Frame()
		for i := range 2 {
			on.Set(1 + i)
			tt.e.handle(func() { c.Set(style.RGB(uint8(100+i), 0, 0)) })
		}
		slowFrame(tt, 100*ms)
		tt.Frame()
		// A refresh before the long frame showed, and the frame after it.
		want := (32 + 1000.0/60 - float64(delay/ms)) / 320
		m := motion()
		for _, l := range []struct {
			name string
			t    *track
		}{{"shadows", m.tracks[propShadows]}, {"transforms", m.tracks[propTransforms]}} {
			if l.t == nil {
				t.Fatalf("the %s do not move", l.name)
			}
			if k := l.t.value[0]; math.Abs(k-want) > 0.02 {
				t.Errorf("sent twice from rest, to wait %v, in a frame of 100 ms, the %s are %.3f of their way, want %.3f", delay, l.name, k, want)
			}
		}
		if k := float64(c.k.Peek()); math.Abs(k-want) > 0.02 {
			t.Errorf("sent twice from rest, to wait %v, in a frame of 100 ms, the color is %.3f of its way, want %.3f", delay, k, want)
		}
	}
}

// And what a frame showed waiting, at rest, starts when it is sent
// elsewhere: the shadows, the transforms and the color as the opacity
// beside them, which waits in place.
func TestWaitingAtRestTurnedStartsAsItShows(t *testing.T) {
	const ms = time.Millisecond
	a := Animation{Duration: 320 * ms, Ease: Linear, Delay: 400 * ms}
	for _, moved := range []bool{false, true} {
		on := NewSignal(0)
		tt, c, motion := turnedTester(a, on)
		tt.Frame()
		if moved {
			// On their way first: they wait in place of what moved.
			on.Set(1)
			tt.e.handle(func() { c.Set(style.RGB(255, 0, 0)) })
			tt.Advance(560 * ms)
		}
		on.Set(2)
		tt.e.handle(func() { c.Set(style.RGB(0, 255, 0)) })
		tt.Advance(240 * ms)
		on.Set(3)
		tt.e.handle(func() { c.Set(style.RGB(0, 0, 255)) })
		slowFrame(tt, 500*ms)
		tt.Frame()
		// A refresh before the long frame showed, and the frame after
		// it: they wait still, as the opacity does.
		m := motion()
		for _, l := range []struct {
			name string
			t    *track
		}{{"shadows", m.tracks[propShadows]}, {"transforms", m.tracks[propTransforms]}, {"color", &c.k.tr}, {"opacity", m.tracks[propOpacity]}} {
			if l.t == nil {
				t.Fatalf("moved before %v: the %s do not move", moved, l.name)
			}
			if !l.t.pending || l.t.late != 500*ms-time.Second/60 {
				t.Errorf("moved before %v: sent elsewhere as it waited, in a frame of 500 ms, the %s wait %v, put off %v: want put off %v", moved, l.name, l.t.pending, l.t.late, 500*ms-time.Second/60)
			}
		}
	}
}

// What came to rest in the frame before starts too, though the frame two
// before showed it on its way: an element's transforms, and a value.
func TestCameToRestAFrameBeforeStartsAsItShows(t *testing.T) {
	const ms = time.Millisecond
	a := Animation{Duration: 320 * ms, Ease: Linear}
	tr := &Transition{Animation: a, Pose: true}
	// A refresh before the long frame showed, and the frame after it.
	const want = (32 + 1000.0/60) / 320
	on := NewSignal(0)
	var el Element
	var x *Animated
	tt := NewTester(func() {
		x = NewAnimated(0, a)
		el = Box().Style(style.Dynamic(func() style.Attr {
			v := float32(on.Get())
			return style.Of(style.Width(100), style.Height(100), Transforms([]style.Transform{{X: v * 100}, {Rotate: v * 10}}), Animate(tr))
		}))
		Box().Style(style.Width(100), style.Height(100), style.Background(style.RGB(255, 0, 0))).
			Style(LivePose(AnimatedPose{X: x}))
	}, 400, 400)
	tt.Frame()
	rest := func(moving func() bool) {
		t.Helper()
		tt.Frame()
		for n := 0; moving(); n++ {
			if n > 40 {
				t.Fatal("40 frames on, it moves still")
			}
			tt.Frame()
		}
	}
	on.Set(1)
	rest(func() bool { return tt.e.n(el.id).flags&flagMoving != 0 })
	on.Set(2)
	slowFrame(tt, 100*ms)
	tt.Frame()
	if k := tt.e.ext[el.id].motion.tracks[propTransforms]; k == nil || math.Abs(k.value[0]-want) > 0.02 {
		t.Errorf("sent on in a frame of 100 ms, a frame after they came to rest, the transforms are %v of their way, want %.3f", k, want)
	}
	tt.e.handle(func() { x.Animate(1, a) })
	rest(func() bool { return !x.Settled() })
	tt.e.handle(func() { x.Animate(2, a) })
	slowFrame(tt, 100*ms)
	tt.Frame()
	if k := float64(x.Peek()) - 1; math.Abs(k-want) > 0.02 {
		t.Errorf("sent on in a frame of 100 ms, a frame after it came to rest, the value is %.3f of its way, want %.3f", k, want)
	}
}

// What a frame showed waiting waits by the clock through a long frame: it
// started when it was sent, not as its wait ends.
func TestShownWaitingIsNotPutOffByALongFrame(t *testing.T) {
	const ms = time.Millisecond
	a := Animation{Duration: 300 * ms, Ease: Linear}
	wait := a
	wait.Delay = 200 * ms
	keys := []Keyframe{{Value: 0}, {At: 300 * ms, Value: 1, Ease: Linear}}
	for _, c := range []struct {
		name string
		send func(x *Animated)
	}{
		{"waiting to move", func(x *Animated) { x.Animate(1, wait) }},
		{"waiting to play", func(x *Animated) { x.Play(keys, KeyframeOptions{Delay: 200 * ms}) }},
	} {
		var x, z *Animated
		tt := NewTester(func() {
			x, z = NewAnimated(0, a), NewAnimated(1, a)
			Box().Style(style.Width(100), style.Height(100), style.Background(style.RGB(255, 0, 0))).
				Style(LivePose(AnimatedPose{X: x, Scale: z}))
		}, 400, 400)
		tt.Frame()
		sent := tt.h.clock
		// z moves, so that the frames draw.
		tt.e.handle(func() { c.send(x); z.Animate(2, Animation{Duration: time.Second, Ease: Linear}) })
		tt.Frame()
		slowFrame(tt, 100*ms)
		tt.Advance(160 * ms)
		want := float64(tt.now.Sub(sent)-200*ms) / float64(300*ms)
		if !(want > 0.2) || math.Abs(float64(x.Peek())-want) > 0.02 {
			t.Errorf("%s: %v after it was sent to wait 200 ms, through a frame of 100 ms, the value is at %.3f, want %.3f", c.name, tt.now.Sub(sent), x.Peek(), want)
		}
	}
}

// One whose wait ends as a frame shows it is on its way from that frame,
// moving or playing: sent elsewhere in a frame of 100 ms, it goes on by
// the clock.
func TestWaitOverAsTheFrameShowsIsOnItsWay(t *testing.T) {
	const ms = time.Millisecond
	a := Animation{Duration: 300 * ms, Ease: Linear}
	wait := a
	wait.Delay = refresh
	keys := []Keyframe{{Value: 0}, {At: 300 * ms, Value: 1, Ease: Linear}}
	for _, c := range []struct {
		name string
		send func(x *Animated)
	}{
		{"waiting to move", func(x *Animated) { x.Animate(1, wait) }},
		{"waiting to play", func(x *Animated) { x.Play(keys, KeyframeOptions{Delay: refresh}) }},
	} {
		var x *Animated
		tt := NewTester(func() {
			x = NewAnimated(0, a)
			Box().Style(style.Width(100), style.Height(100), style.Background(style.RGB(255, 0, 0))).
				Style(LivePose(AnimatedPose{X: x}))
		}, 400, 400)
		tt.Frame()
		tt.e.handle(func() { c.send(x) })
		tt.Frame()
		if x.Peek() != 0 {
			t.Fatalf("%s: as its wait ends, the value is at %.3f", c.name, x.Peek())
		}
		tt.e.handle(func() { x.Animate(2, a) })
		slowFrame(tt, 100*ms)
		tt.Frame()
		if went := float64(x.Peek()) / 2 * 300; math.Abs(went-132) > 10 {
			t.Errorf("%s: sent elsewhere in a frame of 100 ms as its wait had ended, 132 ms later the value is %.0f ms on", c.name, went)
		}
	}
}

// Pages sent elsewhere as they slide are placed again, at rest, and start
// from there: going back in a frame of 100 ms, the page shows a frame
// later where its transition has a late frame take it (lateFirst), once.
func TestRouterTurnedOnItsWayStartsAsItShows(t *testing.T) {
	const ms = time.Millisecond
	back := func(slow bool) float32 {
		r := NewRouter("/notes")
		tt := transitionTester(r)
		r.Push("/notes/1")
		tt.Advance(96 * ms)
		r.Back()
		if slow {
			slowFrame(tt, 100*ms)
			tt.Frame()
		} else {
			tt.Frame()
			tt.frameAt(tt.now.Add(lateFirst))
		}
		return shownX(tt, "Note 1")
	}
	if want, x := back(false), back(true); !(want > 0) || x < want-1 || x > want+1 {
		t.Errorf("going back as the page slides in, in a frame of 100 ms, it shows at %v a frame later, want %v", x, want)
	}
}

// A view that scrolls goes on scrolling as its style changes at once: its
// scroll, sent elsewhere then, did not start.
func TestScrollTurnedAsItsStyleChangesIsNotPutOff(t *testing.T) {
	const ms = time.Millisecond
	lin := Animation{Duration: time.Second, Ease: Linear}
	feed := NewScrollState()
	lit := NewSignal(false)
	var view Element
	tt := NewTester(func() {
		view = ScrollView().TrackScroll(feed).Style(style.Dynamic(func() style.Attr {
			bg := style.RGB(255, 0, 0)
			if lit.Get() {
				bg = style.RGB(0, 0, 255)
			}
			return style.Of(style.Width(100), style.Height(100), style.Background(bg))
		})).Children(func() { Box().Style(style.Width(100), style.Height(3000)) })
	}, 400, 400)
	tt.Frame()
	tt.e.handle(func() { feed.ScrollTo(0, 1000, lin) })
	tt.Advance(200 * ms)
	s := tt.e.ext[view.id].motion.tracks[propScroll]
	if s == nil || !s.moving {
		t.Fatal("the view does not scroll")
	}
	from := s.value[1]
	lit.Set(true)
	tt.e.handle(func() { feed.ScrollTo(0, 2000, lin) })
	slowFrame(tt, 100*ms)
	tt.Frame()
	s = tt.e.ext[view.id].motion.tracks[propScroll]
	if s == nil {
		t.Fatal("the view scrolls no more")
	}
	if went := (s.value[1] - from) / (2000 - from) * 1000; math.Abs(went-132) > 10 {
		t.Errorf("sent elsewhere as its view's colors changed, in a frame of 100 ms, the scroll is %.0f ms on 132 ms later", went)
	}
}

// A tile that flies off from one at rest starts, though that one flew
// there, across the window or in its box: it moves no more.
func TestFlightFromTileThatFlewStartsAsItShows(t *testing.T) {
	const ms = time.Millisecond
	tr := &Transition{Match: matchTile{1}, Fly: true, Animation: Animation{Duration: 300 * ms, Ease: Linear}}
	red := style.Background(style.RGB(255, 0, 0))
	small, large := with(boxAt(0, 0, 50, 50), red), with(boxAt(200, 100, 200, 200), red)
	for _, c := range []struct {
		name          string
		second, third style.Attr
	}{
		{"across the window, and back", large, small},
		{"across the window, then in its box", large, large},
		{"in its box, twice", small, small},
		{"in its box, then across the window", small, large},
	} {
		m := tileTurned(t, tr, 500*ms, small, c.second, c.third)
		fl, _ := m.match.(*matchState)
		if fl == nil || fl.k == nil {
			t.Fatalf("%s: the tile does not fly", c.name)
		}
		// A refresh before the long frame showed, and the frame after it.
		if k, want := fl.k.value[0], (16+1000.0/60)/300; math.Abs(k-want) > 0.02 {
			t.Errorf("%s: flying off in a frame of 100 ms from a tile at rest that flew, the tile is %.3f of its way a frame later, want %.3f", c.name, k, want)
		}
	}
}

// So does one that flies off from a tile that waits to fly, which the
// frame before showed where it came from: its own wait starts as the
// frame shows.
func TestFlightFromTileWaitingToFlyStartsAsItShows(t *testing.T) {
	const ms = time.Millisecond
	tr := &Transition{Match: matchTile{1}, Fly: true, Animation: Animation{Duration: 300 * ms, Ease: Linear, Delay: 400 * ms}}
	red := style.Background(style.RGB(255, 0, 0))
	small, large := with(boxAt(0, 0, 50, 50), red), with(boxAt(200, 100, 200, 200), red)
	for _, c := range []struct {
		name          string
		second, third style.Attr
	}{
		{"across the window, and back", large, small},
		{"in its box, twice", small, small},
	} {
		m := tileTurned(t, tr, 96*ms, small, c.second, c.third)
		fl, _ := m.match.(*matchState)
		if fl == nil || fl.k == nil || !fl.k.pending {
			t.Fatalf("%s: the tile does not wait to fly", c.name)
		}
		// A refresh before the frame of 100 ms showed.
		if want := 100*ms - time.Second/60; fl.k.late < want-ms || fl.k.late > want+ms {
			t.Errorf("%s: flying off in a frame of 100 ms from a tile that waited to fly, the tile's wait is put off %v, want %v", c.name, fl.k.late, want)
		}
	}
}

// The first frame of a window starts what its view sent off: taking long
// to show, as the first often does, it puts that off.
func TestFirstFrameStartsAsItShows(t *testing.T) {
	const ms = time.Millisecond
	a := Animation{Duration: 300 * ms, Ease: Linear}
	var host *testHost
	late := 100 * ms
	var x *Animated
	tt := newTesterWith(func(h *testHost) { host = h }, func() {
		x = NewAnimated(0, a)
		x.Animate(1, a)
		// What runs before the layout takes long.
		OnFrame(func(Frame) bool {
			host.clock = host.clock.Add(late)
			return true
		})
		Box().Style(style.Width(100), style.Height(100), style.Background(style.RGB(255, 0, 0))).
			Style(LivePose(AnimatedPose{X: x}))
	}, 400, 400)
	late = 0
	tt.now = tt.h.clock
	tt.Frame()
	// The first frame, a refresh before it showed, and the frame after it.
	if v, want := float64(x.Peek()), (32+1000.0/60)/300; math.Abs(v-want) > 0.02 {
		t.Errorf("sent off as the window was made, whose first frame took 100 ms, the value is at %.3f a frame later, want %.3f", v, want)
	}
}

// An element whose box waits to grow, laid out again well into a long
// frame, holds nothing back either: its colors, sent off then, started as
// the frame shows, however late the layout looked at its box.
func TestWaitingLaidOutHoldsNothingBack(t *testing.T) {
	const ms = time.Millisecond
	tr := &Transition{Size: true, Colors: true, Animation: Animation{Duration: 300 * ms, Ease: Linear, Delay: 500 * ms}}
	h, lit, n := NewSignal(float32(50)), NewSignal(false), NewSignal(1)
	late := time.Duration(0)
	var tt *Tester
	var el Element
	tt = NewTester(func() {
		// What runs before the layout takes long.
		OnFrame(func(Frame) bool {
			if tt != nil {
				tt.h.clock = tt.h.clock.Add(late)
			}
			return true
		})
		el = Box().Style(style.Dynamic(func() style.Attr {
			bg := style.RGB(255, 0, 0)
			if lit.Get() {
				bg = style.RGB(0, 0, 255)
			}
			return style.Of(style.Width(100), style.Height(h.Get()), style.Background(bg), Animate(tr))
		})).Children(func() {
			Dynamic(func() {
				for range n.Get() {
					Box().Style(style.Width(10), style.Height(10))
				}
			})
		})
	}, 400, 400)
	tt.Frame()
	h.Set(200)
	tt.Advance(96 * ms)
	m := tt.e.ext[el.id].motion
	s := m.tracks[propSize]
	if s == nil || !s.pending {
		t.Fatalf("the box does not wait to grow: %v", s)
	}
	at := s.at
	// Its rows change, which lays it out again, as its colors do.
	n.Set(3)
	lit.Set(true)
	late = 50 * ms
	slowFrame(tt, 100*ms)
	late = 0
	if s = m.tracks[propSize]; s == nil || !s.pending || s.fresh || !s.at.After(at.Add(60*ms)) {
		t.Fatalf("the box was not laid out again, waiting, late in the frame: %v", s)
	}
	// A refresh before the frame of 150 ms showed.
	c := m.tracks[propBackground]
	if c == nil || !c.pending {
		t.Fatalf("its colors do not wait to change: %v", c)
	}
	if want := 150*ms - time.Second/60; c.late < want-ms || c.late > want+ms || s.late != 0 {
		t.Errorf("its colors sent off in a frame of 150 ms that laid out the box waiting, they are put off %v and the box %v: %v, want %v and none", c.late, s.late, c, want)
	}
}

// A value that less motion sets at its target at once rests there, as one
// set at once does: what it is sent to next starts.
func TestSetAtOnceForLessMotionStartsAsItShows(t *testing.T) {
	const ms = time.Millisecond
	lin := Animation{Duration: time.Second, Ease: Linear, NonMotion: true}
	for _, c := range []struct {
		name string
		at   func(x *Animated)
	}{
		{"animated", func(x *Animated) { x.Animate(500, Animation{Duration: time.Second}) }},
		{"played", func(x *Animated) { x.Play([]Keyframe{{Value: 0}, {At: time.Second, Value: 500}}) }},
	} {
		var x *Animated
		tt := NewTester(func() {
			x = NewAnimated(0, lin)
			Box().Style(style.Width(100), style.Height(100), style.Background(style.RGB(255, 0, 0))).
				Style(LivePose(AnimatedPose{X: x}))
		}, 400, 400)
		tt.Frame()
		tt.e.handle(func() { x.Animate(1000, lin) })
		tt.Advance(200 * ms)
		tt.SetReduceMotion(true)
		tt.e.handle(func() { c.at(x); x.Animate(1500, lin) })
		slowFrame(tt, 100*ms)
		tt.Frame()
		// Linear over a second, from 500 to 1500.
		if on := float64(x.Peek()) - 500; math.Abs(on-(32+1000.0/60)) > 5 {
			t.Errorf("%s: set at 500 at once for less motion, then sent on in a frame of 100 ms, the value is %.0f ms on a frame later, want %.0f", c.name, on, 32+1000.0/60)
		}
	}
}

// Nor did the content of a text whose style changes at once as it changes
// again: it goes on changing by the clock.
func TestContentTurnedAsItsStyleChangesIsNotPutOff(t *testing.T) {
	const ms = time.Millisecond
	ct := ContentTransition{Animation: Animation{Duration: 300 * ms, Ease: Linear}}
	n, lit := NewSignal(10), NewSignal(false)
	var el Element
	tt := NewTester(func() {
		el = Text(func() string { return fmt.Sprint(n.Get()) }).ContentTransition(ct).Style(style.Dynamic(func() style.Attr {
			bg := style.RGB(255, 0, 0)
			if lit.Get() {
				bg = style.RGB(0, 0, 255)
			}
			return style.Of(style.Background(bg))
		}))
	}, 400, 400)
	tt.Frame()
	n.Set(11)
	tt.Advance(100 * ms)
	lit.Set(true)
	n.Set(12)
	slowFrame(tt, 100*ms)
	tt.Frame()
	c := tt.e.ext[el.id].motion.tracks[propContent]
	if c == nil {
		t.Fatal("the content does not change")
	}
	// It changed again as the long frame was laid out, or before it.
	if k := c.value[0]; k < 116.0/300-0.02 || k > 132.0/300+0.02 {
		t.Errorf("changed again as its colors did, in a frame of 100 ms, the content is %.3f of its way a frame later, want %.3f to %.3f", k, 116.0/300, 132.0/300)
	}
}

// Nor did what a Draggable element glides to, sent elsewhere as the
// element's style changes at once: it glides on by the clock.
func TestDragTurnedAsItsStyleChangesIsNotPutOff(t *testing.T) {
	const ms = time.Millisecond
	lin := Animation{Duration: time.Second, Ease: Linear}
	off, lit := NewSignal(Point{}), NewSignal(false)
	var el Element
	tt := NewTester(func() {
		el = Box().Style(style.Dynamic(func() style.Attr {
			bg := style.RGB(255, 0, 0)
			if lit.Get() {
				bg = style.RGB(0, 0, 255)
			}
			return style.Of(style.Width(20), style.Height(20), style.Background(bg))
		})).Draggable(off, DraggableOptions{Animation: lin})
	}, 400, 400)
	tt.Frame()
	off.Set(Point{X: 100})
	tt.Advance(200 * ms)
	d := tt.e.ext[el.id].motion.tracks[propDrag]
	if d == nil || !d.moving {
		t.Fatal("the element does not glide")
	}
	from := d.value[0]
	lit.Set(true)
	off.Set(Point{X: 300})
	slowFrame(tt, 100*ms)
	tt.Frame()
	d = tt.e.ext[el.id].motion.tracks[propDrag]
	if d == nil {
		t.Fatal("the element glides no more")
	}
	if went := (d.value[0] - from) / (300 - float64(from)) * 1000; math.Abs(went-132) > 10 {
		t.Errorf("sent elsewhere as its colors changed, in a frame of 100 ms, the element is %.0f ms on 132 ms later", went)
	}
}

// What is headed elsewhere at a time ahead of its frame's, as what a
// frame restyles once work in it took a while, or what a tap sends off as
// its frame waits for the display, shows where it was then: a curve, and
// a wait, are put off from that time, not from the frame's, which would
// hold them back. A spring goes on from the frame's time, as it does
// when no frame is long.
func TestHeadedElsewhereAheadOfTheFrameIsNotHeldBack(t *testing.T) {
	const ms = time.Millisecond
	// on tells where an element shows a frame after the one that restyled
	// it before of its time in, and took shows more to show.
	on := func(name string, a Animation, before, shows time.Duration) float64 {
		at := NewSignal(0)
		next := -1
		var el Element
		var tt *Tester
		tt = NewTester(func() {
			OnFrame(func(Frame) bool {
				if next >= 0 {
					tt.h.clock = tt.h.clock.Add(before)
					at.Set(next)
					next = -1
				}
				return true
			})
			el = Box().Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Width(50), style.Height(50), style.X(float32(at.Get())), Animate(&Transition{Animation: a}))
			}))
		}, 400, 400)
		tt.Frame()
		tt.Frame()
		next = 300
		was := tt.now
		slowFrame(tt, shows)
		if took := tt.now.Sub(was); took != refresh+before+shows {
			t.Fatalf("%s: the frame showed %v after the one before, want %v", name, took, refresh+before+shows)
		}
		if x := tt.e.paintStyle(el.id).Pose.X; x != 0 {
			t.Fatalf("%s: the frame shows it at %v, want where it was", name, x)
		}
		tt.Frame()
		return float64(tt.e.paintStyle(el.id).Pose.X)
	}
	lin := Animation{Duration: 300 * ms, Ease: Linear}
	wait := lin
	wait.Delay = 20 * ms
	for _, c := range []struct {
		name          string
		a             Animation
		before, shows time.Duration
		want          float64
	}{
		// Shown as it starts: nothing to put off, it goes by the clock.
		{"a curve, restyled 100 ms into a frame shown at once", lin, 100 * ms, 0, 16},
		// Shown 50 ms after: on from a refresh before it showed.
		{"a curve, restyled 50 ms into a frame shown 50 ms later", lin, 50 * ms, 50 * ms, 32.67},
		{"a curve that waits 20 ms, restyled 50 ms into a frame shown 50 ms later", wait, 50 * ms, 50 * ms, 12.67},
	} {
		if x := on(c.name, c.a, c.before, c.shows); math.Abs(x-c.want) > 1.5 {
			t.Errorf("%s: a frame later it is %.1f ms on, want %.1f", c.name, x, c.want)
		}
	}
	spring := Snappy
	x, want := on("a spring, ahead", spring, 50*ms, 50*ms), on("a spring", spring, 0, 100*ms)
	if !(want > 1) || math.Abs(x-want) > 0.01 {
		t.Errorf("a spring, restyled 50 ms into a frame shown 50 ms later, shows at %v a frame later, want %v as one restyled at the frame's time", x, want)
	}
}

// So is an animated value, and keyframes it plays: sent off by a clock 30
// ms ahead of the frame's time, as by a tap while the frame waits for the
// display, they go on from a refresh before the frame showed.
func TestAnimatedAheadOfTheFrameIsNotHeldBack(t *testing.T) {
	const ms = time.Millisecond
	a := Animation{Duration: 300 * ms, Ease: Linear}
	for _, keys := range []bool{false, true} {
		var x *Animated
		lit := NewSignal(false)
		tt := NewTester(func() {
			x = NewAnimated(0, a)
			Box().Style(style.Dynamic(func() style.Attr {
				bg := style.RGB(255, 0, 0)
				if lit.Get() {
					bg = style.RGB(0, 0, 255)
				}
				return style.Of(style.Width(100), style.Height(100), style.Background(bg))
			})).Style(LivePose(AnimatedPose{X: x}))
		}, 400, 400)
		tt.Frame()
		// The frame is of 16 ms on, its clock at 30 ms on by then. It has
		// something to draw, the box's color, so it shows.
		tt.h.clock = tt.now.Add(30 * ms)
		tt.e.handle(func() {
			lit.Set(true)
			if keys {
				x.Play([]Keyframe{{Value: 0}, {At: 300 * ms, Value: 300, Ease: Linear}}, KeyframeOptions{})
			} else {
				x.Animate(300, a)
			}
		})
		tt.now = tt.now.Add(refresh)
		tt.e.host = &slowHost{tt.h, 100 * ms}
		tt.e.frame(tt.now)
		tt.e.host = tt.h
		if took := tt.h.clock.Sub(tt.now); took != 114*ms {
			t.Fatalf("keyframes %v: the frame showed %v after its time, want 114ms", keys, took)
		}
		tt.now = tt.h.clock
		if v := x.Peek(); v != 0 {
			t.Fatalf("keyframes %v: the frame shows %v, want where it was", keys, v)
		}
		tt.Frame()
		if on := float64(x.Peek()); math.Abs(on-32.67) > 1.5 {
			t.Errorf("keyframes %v: a frame later it is %.1f ms on, want 32.7", keys, on)
		}
	}
}

// What a frame shows further on than its time goes on from there. An
// element on its way, restyled by a clock ahead of the frame's time in
// something that does not move it, is moved to that clock, and so is one
// sent elsewhere by it: put off from the frame's time, it would go back.
func TestRestyledAheadOfTheFrameGoesOnFromThere(t *testing.T) {
	const ms = time.Millisecond
	a := Animation{Duration: 300 * ms, Ease: Linear}
	for _, c := range []struct {
		name        string
		waits       bool
		again       float32
		shows, want float64
	}{
		// Sent off by a tap, then restyled 80 ms into the frame that shows
		// it, which shows 20 ms later: 96 ms on, and 3.3 ms put off.
		{"restyled 80 ms into the frame", false, 300, 96, 128.67},
		// The frame waits for the display: the tap comes 5 ms after its
		// time, the restyle 60 ms after the tap, and it shows 35 ms later.
		{"restyled 60 ms after the tap, as the frame waits", true, 300, 60, 92.67},
		// Sent on to twice as far by then: from 60, at 1.8 a ms.
		{"sent on 60 ms after the tap, as the frame waits", true, 600, 60, 60 + 1.8*32.67},
	} {
		to, wide := NewSignal(float32(0)), NewSignal(false)
		work := false
		var el Element
		var tt *Tester
		tt = NewTester(func() {
			OnFrame(func(Frame) bool {
				if work {
					work = false
					tt.h.clock = tt.h.clock.Add(80 * ms)
					wide.Set(true)
				}
				return true
			})
			el = Box().Style(style.Dynamic(func() style.Attr {
				w := float32(50)
				if wide.Get() {
					w = 60
				}
				return style.Of(style.Width(w), style.Height(50), style.X(to.Get()), Animate(&Transition{Animation: a}))
			}))
		}, 400, 400)
		tt.Frame()
		tt.Frame()
		x := func() float64 { return float64(tt.e.paintStyle(el.id).Pose.X) }
		was := tt.now
		if c.waits {
			at := tt.now.Add(refresh)
			tt.h.clock = at.Add(5 * ms)
			to.Set(300)
			tt.h.clock = tt.h.clock.Add(60 * ms)
			wide.Set(true)
			to.Set(c.again)
			tt.e.host = &slowHost{tt.h, 35 * ms}
			tt.now = at
			tt.e.frame(at)
			tt.e.host = tt.h
			tt.now = tt.h.clock
		} else {
			to.Set(300)
			work = true
			slowFrame(tt, 20*ms)
		}
		if took := tt.now.Sub(was); took != refresh+100*ms {
			t.Fatalf("%s: the frame showed %v after the one before, want %v", c.name, took, refresh+100*ms)
		}
		shows := x()
		if math.Abs(shows-c.shows) > 0.5 {
			t.Fatalf("%s: the frame shows it at %.1f, want %.1f", c.name, shows, c.shows)
		}
		tt.Frame()
		if next := x(); next < shows || math.Abs(next-c.want) > 1.5 {
			t.Errorf("%s: shown at %.1f, a frame later it is at %.1f, want %.1f", c.name, shows, next, c.want)
		}
	}
}

// A value sent off by a clock ahead of the frame's time, then elsewhere in
// the frame, at its time, starts there: it is put off from the frame's
// time, as one sent off in the frame alone. Sent where it goes already,
// it began as it was first sent, and is put off from then.
func TestAnimatedSentAgainInTheFrameStartsAtItsTime(t *testing.T) {
	const ms = time.Millisecond
	a := Animation{Duration: 300 * ms, Ease: Linear}
	for _, c := range []struct {
		name     string
		to, want float64
	}{
		// 32.67 ms on, of 300 to 600.
		{"sent elsewhere", 600, 65.33},
		{"sent where it goes", 300, 32.67},
	} {
		var x *Animated
		lit := NewSignal(false)
		again := false
		tt := NewTester(func() {
			x = NewAnimated(0, a)
			OnFrame(func(Frame) bool {
				if again {
					again = false
					x.Animate(float32(c.to), a)
				}
				return true
			})
			Box().Style(style.Dynamic(func() style.Attr {
				bg := style.RGB(255, 0, 0)
				if lit.Get() {
					bg = style.RGB(0, 0, 255)
				}
				return style.Of(style.Width(100), style.Height(100), style.Background(bg))
			})).Style(LivePose(AnimatedPose{X: x}))
		}, 400, 400)
		tt.Frame()
		// The frame is of 16 ms on, its clock at 30 ms on by then. It has
		// something to draw, the box's color, so it shows.
		tt.h.clock = tt.now.Add(30 * ms)
		tt.e.handle(func() {
			lit.Set(true)
			x.Animate(300, a)
		})
		again = true
		tt.now = tt.now.Add(refresh)
		tt.e.host = &slowHost{tt.h, 100 * ms}
		tt.e.frame(tt.now)
		tt.e.host = tt.h
		if took := tt.h.clock.Sub(tt.now); took != 114*ms {
			t.Fatalf("%s: the frame showed %v after its time, want 114ms", c.name, took)
		}
		tt.now = tt.h.clock
		if v := x.Peek(); v != 0 {
			t.Fatalf("%s: the frame shows %v, want where it was", c.name, v)
		}
		tt.Frame()
		if v := float64(x.Peek()); math.Abs(v-c.want) > 1.5 {
			t.Errorf("%s: a frame later it is at %.1f, want %.1f", c.name, v, c.want)
		}
	}
}

// Keyframes played by a clock ahead of the frame's time are not on their
// way in that frame, which shows their first value: played anew before a
// long frame, they start as it shows.
func TestKeyframesAheadOfTheFrameAreNotOnTheirWay(t *testing.T) {
	const ms = time.Millisecond
	a := Animation{Duration: 300 * ms, Ease: Linear}
	keys := []Keyframe{{Value: 0}, {At: 300 * ms, Value: 300, Ease: Linear}}
	var x *Animated
	tt := NewTester(func() {
		x = NewAnimated(0, a)
		Box().Style(style.Width(100), style.Height(100), style.Background(style.RGB(255, 0, 0))).
			Style(LivePose(AnimatedPose{X: x}))
	}, 400, 400)
	tt.Frame()
	// The frame is of 16 ms on, its clock at 26 ms on by then: it is not
	// long, and the keyframes begin after its time.
	tt.h.clock = tt.now.Add(26 * ms)
	tt.e.handle(func() { x.Play(keys, KeyframeOptions{}) })
	tt.now = tt.now.Add(refresh)
	tt.e.frame(tt.now)
	tt.now = tt.h.clock
	if v := x.Peek(); v != 0 {
		t.Fatalf("the frame shows %v, want the first value", v)
	}
	tt.e.handle(func() { x.Play(keys, KeyframeOptions{}) })
	slowFrame(tt, 100*ms)
	tt.Frame()
	// 16 ms on as the long frame is, put off by 83.33 ms, and 116 ms later.
	if on := float64(x.Peek()); math.Abs(on-48.67) > 1.5 {
		t.Errorf("a frame after the long one they are %.1f ms on, want 48.7", on)
	}
}

// shownHost is a Tester's host whose frames take took to show, and which
// calls shown as they do, before what started in them is put off.
type shownHost struct {
	*testHost
	took  time.Duration
	shown func()
}

func (h *shownHost) present(s *scene.Scene) {
	h.testHost.present(s)
	h.clock = h.clock.Add(h.took)
	h.shown()
}

// trackShot is a track, and what it was as a frame showed.
type trackShot struct {
	t   *track
	was track
}

// shownTracks returns the tracks of the elements of tt that move, by
// element and property, and how far those flying flew, under propCount.
func shownTracks(tt *Tester) map[[3]int]trackShot {
	out := map[[3]int]trackShot{}
	for _, r := range tt.e.moving {
		n := tt.e.n(r.id)
		if n.gen != r.gen || n.flags&(flagMoving|flagRemoved) != flagMoving {
			continue
		}
		m := tt.e.ext[r.id].motion
		for p, t := range m.tracks {
			if t != nil {
				out[[3]int{int(r.id), int(r.gen), p}] = trackShot{t, *t}
			}
		}
		if ms, _ := m.match.(*matchState); ms != nil && ms.k != nil {
			out[[3]int{int(r.id), int(r.gen), int(propCount)}] = trackShot{ms.k, *ms.k}
		}
	}
	return out
}

// Whatever is sent where, and whenever, what started in a frame is never
// brought forward, is put off by a long frame alone, and is then, a
// refresh before the frame showed, no less far than the frame showed it:
// it neither goes back nor stands still for longer. Elements restyled,
// laid out anew and flying, values animated and keyframes played, along
// curves, springs and after a delay; before the frame, as it waits for the
// display with its clock ahead, and in it; with work before it moves
// them, as it lays out and as it shows.
func TestWhatStartedIsNeitherBroughtForwardNorHeldBack(t *testing.T) {
	const ms = time.Millisecond
	const every = time.Second / 60
	checked, against := map[string]int{}, map[string]int{}
	first := map[string]string{}
	for seed := range uint64(400) {
		rnd := rand.New(rand.NewPCG(seed, 23))
		anim := func() Animation {
			a := []Animation{Snappy, {Duration: 200 * ms, Ease: Linear}, {Duration: 500 * ms, Ease: Linear}}[rnd.IntN(3)]
			if rnd.IntN(3) == 0 {
				a.Delay = time.Duration(rnd.IntN(150)) * ms
			}
			return a
		}
		a1, a2, a3 := anim(), anim(), anim()
		on, tint, plain, tall, at, n := NewSignal(0), NewSignal(0), NewSignal(0), NewSignal(0), NewSignal(0), NewSignal(0)
		var values [2]*Animated
		var tt *Tester
		var before, layout time.Duration
		var inFrame func()
		spend := func(d time.Duration) {
			if tt != nil {
				tt.h.clock = tt.h.clock.Add(d)
			}
		}
		tt = NewTester(func() {
			values = [2]*Animated{NewAnimated(0, a2), NewAnimated(0, a2)}
			OnFrame(func(Frame) bool {
				spend(before)
				if f := inFrame; f != nil {
					inFrame = nil
					f()
				}
				return true
			})
			tr := &Transition{Size: true, Position: true, Pose: true, Opacity: true, Colors: true, Animation: a1}
			Column().Style(style.Width(400)).Children(func() {
				// What is below moves as this grows.
				Box().Style(style.Dynamic(func() style.Attr { return style.Of(style.Width(10), style.Height(float32(10+tall.Get()*7))) }))
				Dynamic(func() {
					n.Get()
					List(ints(5), self, func(i int, r ListRow) {
						if i == 0 {
							spend(layout)
						}
						Box().Style(style.Height(10))
					}).Style(style.Height(30), style.Width(50))
				})
				for i := range 2 {
					Box().Style(style.Dynamic(func() style.Attr {
						v := float32(on.Get())
						w := float32(50)
						if i == 0 {
							w += v * 9
						}
						// The gap restyles it, and moves nothing.
						return style.Of(style.Width(w), style.Height(40), style.X(v*10), style.Opacity(1-v/20), style.Background(style.RGB(uint8(tint.Get()*20), 0, 0)), style.Gap(float32(plain.Get())), Animate(tr))
					}))
				}
			})
			Box().Style(style.Width(400), style.Height(400)).Children(func() {
				Dynamic(func() {
					i := at.Get()
					Box().Style(with(boxAt(float32(i*40), float32(i*25), float32(30+i*20), float32(40+i*10)), style.Of(style.Background(style.RGB(uint8(i*20), 0, 0)), Animate(&Transition{Match: "tile", Fly: seed%2 == 0, Animation: a3}))))
				})
			})
		}, 800, 900)
		tt.Frame()
		// What the frame showed, taken as it shows.
		var shot map[[3]int]trackShot
		var shotValues [2]track
		var shotKeys [2]*sequence
		host := &shownHost{testHost: tt.h, shown: func() {
			shot = shownTracks(tt)
			for i, v := range values {
				shotValues[i], shotKeys[i] = v.tr, nil
				if v.seq != nil {
					q := *v.seq
					shotKeys[i] = &q
				}
			}
		}}
		tt.e.host = host
		op := func() {
			switch v := rnd.IntN(9); rnd.IntN(8) {
			case 0, 1:
				on.Set(v)
			case 2:
				tint.Set(v)
			case 3:
				plain.Set(v)
			case 4:
				tall.Set(v)
			case 5:
				at.Set(v)
			case 6:
				a := anim()
				tt.e.handle(func() { values[0].Animate(float32(v*10), a) })
			case 7:
				o := KeyframeOptions{Delay: time.Duration(rnd.IntN(2)*rnd.IntN(90)) * ms}
				tt.e.handle(func() {
					values[1].Play([]Keyframe{{Value: 0}, {At: 100 * ms, Value: float32(v)}, {At: 400 * ms, Value: 9}}, o)
				})
			}
		}
		for step := range 50 {
			now := tt.now.Add(refresh)
			tt.h.clock = now
			if rnd.IntN(2) == 0 {
				// Once the frame was asked for, as it waits.
				for range rnd.IntN(3) + 1 {
					spend(time.Duration(rnd.IntN(30)) * ms)
					op()
				}
			} else {
				tt.h.clock = tt.now
				for range rnd.IntN(3) {
					op()
				}
				tt.h.clock = now
			}
			if rnd.IntN(3) == 0 {
				inFrame = op
			}
			before, layout = time.Duration(rnd.IntN(2)*rnd.IntN(80))*ms, time.Duration(rnd.IntN(2)*rnd.IntN(80))*ms
			host.took = time.Duration(rnd.IntN(2)*rnd.IntN(120)) * ms
			n.Set(n.Peek() + 1)
			shot = nil
			tt.now = now
			tt.e.frame(now)
			end := tt.h.clock
			tt.now = end
			if shot == nil {
				// It showed nothing.
				continue
			}
			from := end.Add(-every)
			long := end.Sub(now) >= 2*every
			where := fmt.Sprintf("seed %d, frame %d", seed, step)
			note := func(what string, by time.Duration) {
				against[what]++
				if first[what] == "" {
					first[what] = fmt.Sprintf("%s, by %v", where, by)
				}
			}
			check := func(what string, was, is *track) {
				// By how long it was put off.
				var d time.Duration
				switch {
				case !was.fresh:
					return
				case was.pending:
					what += " waiting"
					d = is.pendingAt.Sub(was.pendingAt)
				case !was.moving:
					return
				case was.curve:
					what += " along a curve"
					d = is.start.Sub(was.start)
				default:
					what += " on a spring"
					d = is.at.Sub(was.at)
				}
				checked[what]++
				if d < 0 {
					note(what+" brought forward", -d)
				}
				if !long && d != 0 {
					note(what+" put off by a frame that is not long", d)
				}
				if d <= 0 {
					return
				}
				checked[what+", put off"]++
				// By how long it is behind what the frame showed, a
				// refresh before it showed.
				var back time.Duration
				switch {
				case was.pending:
					// It waits no longer than its delay from then on.
					back = is.pendingAt.Sub(from) - was.pendingAt.Sub(was.since)
				case was.curve:
					// The curves are lines: how far it showed is how long
					// it went.
					for i := range was.n {
						if span := was.target[i] - was.from[i]; span != 0 {
							went := time.Duration((was.value[i] - was.from[i]) / span * float64(was.duration))
							back = went - max(from.Sub(is.start), 0)
							if went == 0 {
								back = is.start.Sub(from)
							}
							break
						}
					}
				default:
					back = is.at.Sub(from)
				}
				if back > 100*time.Microsecond {
					note(what+" held back", back)
				}
			}
			for k, s := range shot {
				what := "an element"
				if k[2] == int(propCount) {
					what = "a flight"
				}
				check(what, &s.was, s.t)
			}
			for i, v := range values {
				was := shotKeys[i]
				if was == nil || v.seq == nil {
					if was == nil && v.seq == nil {
						check("a value", &shotValues[i], &v.tr)
					}
					continue
				}
				if !was.fresh {
					continue
				}
				checked["keyframes"]++
				d := v.seq.start.Sub(was.start)
				if d < 0 {
					note("keyframes brought forward", -d)
				}
				if !long && d != 0 {
					note("keyframes put off by a frame that is not long", d)
				}
				if d <= 0 {
					continue
				}
				checked["keyframes, put off"]++
				// The frame showed them as of its time.
				if back := max(now.Sub(was.start), 0) - max(from.Sub(v.seq.start), 0); back > 100*time.Microsecond {
					note("keyframes held back", back)
				}
			}
		}
	}
	for what, n := range against {
		t.Errorf("%s: %d times, first in %s", what, n, first[what])
	}
	// Each kind started in frames enough for the above to tell.
	for _, what := range []string{"an element", "a flight", "a value"} {
		for _, how := range []string{" waiting", " along a curve", " on a spring"} {
			if checked[what+how+", put off"] == 0 {
				t.Errorf("%s%s was never put off: %v", what, how, checked)
			}
		}
	}
	if checked["keyframes, put off"] == 0 {
		t.Errorf("keyframes were never put off: %v", checked)
	}
}

// A frame's end is told once, after what runs once it showed: a value
// sent off before the frame, and elsewhere by a watch of a size the frame
// tells, started in that frame, and goes on from where it showed it.
func TestSentAgainOnceShownStartsAsItShows(t *testing.T) {
	const ms = time.Millisecond
	a := Animation{Duration: 300 * ms, Ease: Linear}
	h := NewSignal(float32(50))
	var x *Animated
	tt := NewTester(func() {
		x = NewAnimated(0, a)
		el := Box().Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Width(100), style.Height(h.Get()), style.Background(style.RGB(255, 0, 0)))
		}))
		size := el.Size()
		Watch(func() float32 { return size.Get().Height }, func(v, _ float32) {
			if v == 150 {
				x.Animate(300, a)
			}
		})
		Box().Style(style.Width(100), style.Height(100), style.Background(style.RGB(255, 0, 0))).
			Style(LivePose(AnimatedPose{X: x}))
	}, 400, 400)
	tt.Frame()
	h.Set(150)
	tt.e.handle(func() { x.Animate(100, a) })
	slowFrame(tt, 100*ms)
	// 16 ms on to 100 as the frame is, and headed for 300 from there.
	at := 100 * 16.0 / 300
	if v := float64(x.Peek()); math.Abs(v-at) > 0.5 {
		t.Fatalf("the frame shows %.1f, want %.1f", v, at)
	}
	tt.Frame()
	if v, want := float64(x.Peek()), at+(300-at)*32.67/300; math.Abs(v-want) > 2 {
		t.Errorf("a frame after one of 100 ms it is at %.1f, want %.1f", v, want)
	}
}

// How long a frame took to show is told as it shows: what runs once it
// showed, as a watch of a size it tells, is not the frame's time, and
// puts off nothing.
func TestWhatRunsOnceShownIsNotTheFramesTime(t *testing.T) {
	const ms = time.Millisecond
	a := Animation{Duration: 300 * ms, Ease: Linear}
	h := NewSignal(float32(50))
	var x *Animated
	var tt *Tester
	tt = NewTester(func() {
		x = NewAnimated(0, a)
		el := Box().Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Width(100), style.Height(h.Get()), style.Background(style.RGB(255, 0, 0)))
		}))
		size := el.Size()
		Watch(func() float32 { return size.Get().Height }, func(v, _ float32) {
			if tt != nil {
				tt.h.clock = tt.h.clock.Add(100 * ms)
			}
		})
		Box().Style(style.Width(100), style.Height(100), style.Background(style.RGB(255, 0, 0))).
			Style(LivePose(AnimatedPose{X: x}))
	}, 400, 400)
	tt.Frame()
	h.Set(150)
	tt.e.handle(func() { x.Animate(1, a) })
	tt.Frame()
	if took := tt.h.clock.Sub(tt.now); took != 100*ms {
		t.Fatalf("what ran once the frame showed took %v", took)
	}
	tt.now = tt.h.clock
	tt.Frame()
	// The frame it started in, what ran after it, and the frame after.
	if on := float64(x.Peek()) * 300; math.Abs(on-132) > 5 {
		t.Errorf("a frame after one that showed at once, then ran a watch for 100 ms, the value is %.0f ms on, want 132", on)
	}
}
