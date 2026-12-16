package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/gpu"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

func transitionTester(r *Router) *Tester { return transitionTesterWith(r, func() {}) }

// transitionTesterWith is transitionTester, with what before makes
// before the view.
func transitionTesterWith(r *Router, before func()) *Tester {
	var match *Transition
	if r.Transition == PageMatch {
		match = &Transition{Match: "photo"}
	}
	return NewTester(func() {
		before()
		r.View(func(rt *Route) {
			switch {
			case rt.Match("/notes"):
				Text("All notes")
				Box().Label("thumb").Style(style.Width(40), style.Height(40), Animate(match))
			case rt.Match("/notes/{id}"):
				Text("Note " + rt.Param("id"))
				Box().Label("photo").Style(style.Width(200), style.Height(200), Animate(match))
			case rt.Match("/settings"):
				Text("Settings")
			}
		})
	}, 400, 300)
}

// shownX is where the element labeled s shows, after poses.
func shownX(tt *Tester, s string) float32 { return tt.e.shownBox(tt.find(s)).X }

// TestRouterSlides slides a page in going deeper and out going back, the
// page under it moving less, then shows only the page: nothing is laid out
// while they slide, and no frame is asked for once they rest.
func TestRouterSlides(t *testing.T) {
	r := NewRouter("/notes")
	tt := transitionTester(r)
	r.Push("/notes/1")
	tt.Frame()
	if !tt.HasText("All notes") || !tt.HasText("Note 1") {
		t.Fatalf("as it slides, both pages show: %q", tt.Texts())
	}
	x0 := shownX(tt, "Note 1")
	before := tt.Stats()
	tt.Advance(100 * time.Millisecond)
	x1 := shownX(tt, "Note 1")
	if !(x0 > x1 && x1 > 0) || shownX(tt, "All notes") >= 0 {
		t.Errorf("the page comes from the right (%v, then %v), the one under goes left (%v)", x0, x1, shownX(tt, "All notes"))
	}
	if d := tt.Stats(); d.Measured != before.Measured || d.Bindings != before.Bindings {
		t.Errorf("sliding measured %d nodes and ran %d bindings", d.Measured-before.Measured, d.Bindings-before.Bindings)
	}
	// The page going away takes neither the pointer nor the keyboard.
	if tt.e.hit(Point{10, 10}) != 0 && tt.e.within(tt.e.hit(Point{10, 10}), tt.find("All notes")) {
		t.Error("the page going away takes the pointer")
	}
	tt.Advance(slideTime)
	if tt.HasText("All notes") || shownX(tt, "Note 1") != 0 {
		t.Fatalf("at rest: %q, the page at %v", tt.Texts(), shownX(tt, "Note 1"))
	}
	tt.Frame()
	if tt.Animating() || tt.FrameRequested() {
		t.Error("frames are asked for at rest")
	}
	// Back: the page goes out to the right, over the one before.
	r.Back()
	tt.Advance(100 * time.Millisecond)
	if !tt.HasText("Note 1") || shownX(tt, "Note 1") <= 0 || shownX(tt, "All notes") >= 0 {
		t.Errorf("going back: %q, at %v and %v", tt.Texts(), shownX(tt, "Note 1"), shownX(tt, "All notes"))
	}
	tt.Advance(slideTime)
	if tt.HasText("Note 1") || shownX(tt, "All notes") != 0 {
		t.Errorf("back at rest: %q", tt.Texts())
	}
}

// TestRouterSlideStartsAsItShows slides a page in from where it starts
// though the frame that shows it first takes long, as one laying out and
// painting a page for the first time does: the time that frame took is
// not cut from the slide, which would show the page most of the way in at
// once, and the slide lasts as long as it does.
func TestRouterSlideStartsAsItShows(t *testing.T) {
	// Where the page shows once the slide went on by lateFirst after the
	// frame that showed it start: the most a late frame takes, and no
	// less, as were the engine (engine.presented) to put it off as well.
	r := NewRouter("/notes")
	tt := transitionTester(r)
	r.Push("/notes/1")
	tt.Frame()
	tt.frameAt(tt.now.Add(lateFirst))
	want := shownX(tt, "Note 1")

	// The first frame takes late to show, on the window's clock.
	r = NewRouter("/notes")
	late := time.Duration(0)
	tt = nil
	fn := func() {
		OnFrame(func(Frame) bool {
			if tt != nil {
				tt.h.clock = tt.h.clock.Add(late)
			}
			return true
		})
	}
	tt = transitionTesterWith(r, fn)
	r.Push("/notes/1")
	late = 100 * time.Millisecond
	tt.Frame()
	late = 0
	tt.now = tt.h.clock
	// The next frame shows it lateFirst later, not 100 ms later.
	tt.Frame()
	if x := shownX(tt, "Note 1"); x < want-1 || x > want+1 {
		t.Fatalf("after a first frame of 100 ms, the page shows at %v, want %v", x, want)
	}
	// It slides on past the time it would have ended at.
	tt.Advance(slideTime - 130*time.Millisecond)
	if !tt.HasText("All notes") || shownX(tt, "Note 1") <= 0 {
		t.Fatalf("the slide was cut short: %q, the page at %v", tt.Texts(), shownX(tt, "Note 1"))
	}
	tt.Advance(slideTime)
	if tt.HasText("All notes") || shownX(tt, "Note 1") != 0 {
		t.Fatalf("at rest: %q, the page at %v", tt.Texts(), shownX(tt, "Note 1"))
	}
}

// TestRouterAnimationsStartAsTheyShow has a page come in on a spring, or
// after a delay, as it would though the frame that shows it first takes
// long: the transition ends when the page is there, not before, and the
// delay still waits.
func TestRouterAnimationsStartAsTheyShow(t *testing.T) {
	const ms = time.Millisecond
	// run pushes a page with anim, whose first frame takes late to show,
	// and returns where the page showed each frame
	// until the page under it was gone.
	run := func(anim *Animation, late time.Duration) []float32 {
		r := NewRouter("/notes")
		r.Animation = anim
		tt := transitionTester(r)
		r.Push("/notes/1")
		slowFrame(tt, late)
		xs := []float32{shownX(tt, "Note 1")}
		for range 200 {
			tt.Frame()
			if !tt.HasText("All notes") {
				return xs
			}
			xs = append(xs, shownX(tt, "Note 1"))
		}
		t.Fatalf("the page never came to rest: %v", xs)
		return nil
	}
	last := func(xs []float32) float32 { return xs[len(xs)-1] }

	// A spring: the page is where it rests, within the hair it is without
	// a long frame, when the transition ends.
	rest, slow := run(&Smooth, 0), run(&Smooth, 200*ms)
	if d := last(slow) - last(rest); d > 0.25 || d < -0.25 {
		t.Errorf("on a spring, the page was %v from its place as the transition ended, %v without a long frame", last(slow), last(rest))
	}

	// A delay: the page waits it out from when it showed, then slides.
	delayed := &Animation{Duration: 100 * ms, Delay: 200 * ms, Ease: EaseOut}
	rest, slow = run(delayed, 0), run(delayed, 200*ms)
	if slow[1] != slow[0] {
		t.Errorf("after a delay, the page moved from %v to %v a frame after it showed: the delay was cut", slow[0], slow[1])
	}
	if len(slow) < len(rest)-1 {
		t.Errorf("after a delay, the transition took %d frames once the page showed, %d without a long frame", len(slow), len(rest))
	}
	on := 0
	for _, x := range slow {
		if x > 0 && x < slow[0] {
			on++
		}
	}
	if on < 4 {
		t.Errorf("after a delay, the page showed %d times on its way: %v", on, slow)
	}
}

// TestRouterTakenOverEndsAsItsAnimation goes back while a page slides in
// that a long frame put off: the way back ends when its own slide does.
// What the way in was put off by is not added to it, and the timer the
// way in waits on again, past the time it would have ended at, does not
// end it.
func TestRouterTakenOverEndsAsItsAnimation(t *testing.T) {
	const ms = time.Millisecond
	// run returns how many frames going back takes, after into a slide
	// whose first frame took late to show.
	run := func(late, after time.Duration) int {
		r := NewRouter("/notes")
		tt := transitionTester(r)
		r.Push("/notes/1")
		slowFrame(tt, late)
		tt.Advance(after)
		if !tt.HasText("All notes") {
			t.Fatalf("%v after a first frame of %v, the slide is over", after, late)
		}
		r.Back()
		for n := 1; n <= 200; n++ {
			tt.Frame()
			if !tt.HasText("Note 1") {
				return n
			}
		}
		t.Fatal("the page never left")
		return 0
	}
	rest := run(0, 100*ms)
	if rest < int(slideTime/refresh)-1 {
		t.Fatalf("going back took %d frames of a slide of %v", rest, slideTime)
	}
	if slow := run(200*ms, 100*ms); slow > rest+1 || slow < rest-1 {
		t.Errorf("going back took %d frames after a long frame, %d without", slow, rest)
	}
	if slow := run(150*ms, slideTime-150*ms+10*ms); slow > rest+1 || slow < rest-1 {
		t.Errorf("going back as the way in waited again took %d frames, %d without a long frame", slow, rest)
	}
}

// TestRouterLateIsTheMost has a transition wait for the track put off the
// longest among those of its two pages.
func TestRouterLateIsTheMost(t *testing.T) {
	const ms = time.Millisecond
	r := NewRouter("/notes")
	tt := transitionTester(r)
	r.Push("/notes/1")
	tt.Frame()
	v := r.views[0]
	var tracks []*track
	for _, pg := range v.moving {
		for _, tr := range tt.e.ext[pg.frame.id].motion.tracks {
			if tr != nil {
				tracks = append(tracks, tr)
			}
		}
	}
	if len(tracks) < 2 {
		t.Fatalf("the two pages move with %d tracks", len(tracks))
	}
	for i := range tracks {
		for j, tr := range tracks {
			tr.late = 20 * ms
			if i == j {
				tr.late = 50 * ms
			}
		}
		if got := v.putOffBy(v.moving); got != 50*ms {
			t.Errorf("track %d of %d put off by 50 ms, the others by 20: the transition is %v late", i, len(tracks), got)
		}
	}
}

// TestRouterFades fades pages across in, the other gone at once, and all
// pages where the desktop asks for less motion; PageNone shows them at once.
func TestRouterFades(t *testing.T) {
	r := NewRouter("/notes")
	tt := transitionTester(r)
	r.Push("/settings")
	tt.Frame()
	if tt.HasText("All notes") || !tt.HasText("Settings") {
		t.Fatalf("across: %q", tt.Texts())
	}
	page := tt.e.n(tt.find("Settings")).parent // the page, in its frame
	frame := tt.e.n(page).parent
	if o, ok := tt.e.ext[frame].motion.style.Opacity.Value(); o >= 1 || !ok {
		t.Errorf("the page does not fade in: %v", o)
	}
	tt.Advance(fadeTime)
	tt.Frame()
	if tt.Animating() {
		t.Error("still fading")
	}

	tt.SetReduceMotion(true)
	r.Push("/notes/2")
	tt.Frame()
	if tt.HasText("Settings") || shownX(tt, "Note 2") != 0 {
		t.Errorf("with less motion, the page fades in place: %q at %v", tt.Texts(), shownX(tt, "Note 2"))
	}
	tt.Advance(time.Second)

	r.Transition = PageNone
	r.Back()
	tt.Frame()
	if tt.Animating() || !slices.Equal(tt.Texts(), []string{"Settings"}) {
		t.Errorf("PageNone: %q, animating %v", tt.Texts(), tt.Animating())
	}
}

// TestRouterTransitionStopsMidFlight settles a slide when its transition is
// turned off, animations are disabled, or the desktop asks for less motion.
// A fade is not motion and keeps going.
func TestRouterTransitionStopsMidFlight(t *testing.T) {
	for _, mode := range []string{"none", "disabled", "reduced motion"} {
		t.Run(mode, func(t *testing.T) {
			r := NewRouter("/notes")
			var c *Context
			tt := NewTester(func() {
				c = Current()
				r.View(func(rt *Route) {
					switch {
					case rt.Match("/notes"):
						Text("All notes")
					case rt.Match("/notes/{id}"):
						Text("Note " + rt.Param("id"))
					}
				})
			}, 400, 300)
			r.Push("/notes/1")
			tt.Frame()
			tt.Advance(50 * time.Millisecond)
			if !tt.HasText("All notes") || !tt.HasText("Note 1") || !tt.Animating() {
				t.Fatalf("transition did not start: %q, animating %v", tt.Texts(), tt.Animating())
			}
			switch mode {
			case "none":
				r.Transition = PageNone
			case "disabled":
				tt.e.handle(func() { c.DisableAnimations() })
			default:
				tt.SetReduceMotion(true)
			}
			tt.Frame()
			if tt.HasText("All notes") || shownX(tt, "Note 1") != 0 || tt.Animating() || tt.FrameRequested() {
				t.Errorf("transition did not settle: %q, page at %v, animating %v, frame requested %v", tt.Texts(), shownX(tt, "Note 1"), tt.Animating(), tt.FrameRequested())
			}
		})
	}

	for _, mode := range []string{"none", "disabled"} {
		t.Run(mode+" fade", func(t *testing.T) {
			r := NewRouter("/notes")
			var c *Context
			tt := NewTester(func() {
				c = Current()
				r.View(func(rt *Route) {
					switch {
					case rt.Match("/notes"):
						Text("All notes")
					case rt.Match("/settings"):
						Text("Settings")
					}
				})
			}, 400, 300)
			r.Push("/settings")
			tt.Frame()
			tt.Advance(50 * time.Millisecond)
			if !tt.Animating() {
				t.Fatal("fade did not start")
			}
			if mode == "none" {
				r.Transition = PageNone
			} else {
				tt.e.handle(func() { c.DisableAnimations() })
			}
			tt.Frame()
			if tt.HasText("All notes") || !tt.HasText("Settings") || tt.Animating() || tt.FrameRequested() {
				t.Errorf("fade did not settle: %q, animating %v, frame requested %v", tt.Texts(), tt.Animating(), tt.FrameRequested())
			}
		})
	}

	t.Run("reduced motion fade", func(t *testing.T) {
		r := NewRouter("/notes")
		tt := NewTester(func() {
			r.View(func(rt *Route) {
				switch {
				case rt.Match("/notes"):
					Text("All notes")
				case rt.Match("/settings"):
					Text("Settings")
				}
			})
		}, 400, 300)
		r.Push("/settings")
		tt.Frame()
		tt.Advance(50 * time.Millisecond)
		tt.SetReduceMotion(true)
		tt.Frame()
		if tt.HasText("All notes") || !tt.HasText("Settings") || !tt.Animating() || !tt.FrameRequested() {
			t.Errorf("reduced motion stopped the fade: %q, animating %v, frame requested %v", tt.Texts(), tt.Animating(), tt.FrameRequested())
		}
	})
}

// TestRouterMatch fades the pages into each other, the element of a Match
// growing from its place in the page going away.
func TestRouterMatch(t *testing.T) {
	r := NewRouter("/notes")
	r.Transition = PageMatch
	tt := transitionTester(r)
	r.Push("/notes/3")
	tt.Frame()
	if !tt.HasText("All notes") || !tt.HasText("Note 3") {
		t.Fatalf("both pages show as they fade: %q", tt.Texts())
	}
	tt.Advance(50 * time.Millisecond)
	if b := tt.e.shownRect(tt.find("photo")); b.W >= 200 || b.W <= 40 {
		t.Errorf("the photo grows from the thumbnail: %v", b)
	}
	tt.Advance(2 * time.Second) // the photo's own transition, a spring
	if tt.HasText("All notes") || tt.e.shownRect(tt.find("photo")).W != 200 || tt.Animating() {
		t.Errorf("at rest: %q, %v, animating %v", tt.Texts(), tt.e.shownRect(tt.find("photo")), tt.Animating())
	}
}

// TestRouterAnnouncesTitle reads a page's title out as it shows while the
// focus stays outside the router, as on a sidebar's button; with the
// focus going into the page, the page says itself.
func TestRouterAnnouncesTitle(t *testing.T) {
	r := NewRouter("/")
	tt := NewTester(func() {
		Row().Children(func() {
			Button("Open settings").OnClick(func() { r.Push("/settings") })
			r.View(func(rt *Route) {
				switch {
				case rt.Match("/"):
					rt.Title("Home")
					Link("Profile", "/profile")
				case rt.Match("/settings"):
					rt.Title("Settings")
					Text("Reset")
				case rt.Match("/profile"):
					rt.Title("Profile")
				}
			})
		})
	}, 400, 300)
	if a := tt.Access().Announcements; len(a) != 0 {
		t.Errorf("the first page is announced: %q", a)
	}
	tt.Key(0, KeyTab) // to the button
	tt.Key(0, KeyEnter)
	if a := tt.Access().Announcements; !slices.Equal(a, []string{"Settings"}) {
		t.Errorf("announced %q", a)
	}
	tt.Frame()
	if a := tt.Access().Announcements; len(a) != 0 {
		t.Errorf("announced again: %q", a)
	}
	r.Back()
	tt.Advance(time.Second)
	tt.Click("Profile")
	if a := tt.Access().Announcements; len(a) != 0 {
		t.Errorf("the focus went into the page, which was announced: %q", a)
	}
}

// TestRouterSlideWaits: a frame that comes late, as the one painting a new
// page's text for the first time, holds the pages up instead of having them
// jump on, and the slide still goes all the way and ends.
func TestRouterSlideWaits(t *testing.T) {
	r := NewRouter("/notes")
	tt := transitionTester(r)
	r.Push("/notes/1")
	tt.Frame()
	x0 := shownX(tt, "Note 1")
	tt.frameAt(tt.now.Add(120 * time.Millisecond))
	x1 := shownX(tt, "Note 1")
	if went := x0 - x1; went <= 0 || went > 400*.25 {
		t.Errorf("after a frame 120 ms late the page went %v of 400, want some, at most a quarter", went)
	}
	if !tt.HasText("All notes") {
		t.Error("the slide ended before its time")
	}
	tt.Advance(slideTime + 50*time.Millisecond)
	if x := shownX(tt, "Note 1"); x != 0 {
		t.Errorf("the page rests at %v, want 0", x)
	}
	if tt.HasText("All notes") {
		t.Error("the page gone still shows")
	}
}

// The pages of a slide only move, so the GPU draws what covers the window,
// their backgrounds and the shadow between them, with the shaders of their
// classes, not the general one, which took a phone 40 to 70 ms a frame.
func TestRouterSlideDrawsWithSmallShaders(t *testing.T) {
	r := NewRouter("/")
	tt := NewTester(func() { r.View(func(rt *Route) { Text(rt.Path()) }).Style(style.Size(style.Fill)) }, 400, 300)
	r.Push("/a")
	tt.Frame()
	tt.Advance(60 * time.Millisecond)
	b := &gpu.Builder{Opaque: true, Classes: true}
	b.Build(tt.scene(), func(*scene.Image) uintptr { return 0 })
	large := 0
	for _, bt := range b.Batches {
		for _, in := range b.Instances[bt.Start : bt.Start+bt.Count] {
			if in.Rect[2]*in.Rect[3] < 400*300 {
				continue
			}
			large++
			if bt.Class == gpu.ClassGeneral {
				t.Errorf("%v of kind %v draws with the general shader", in.Rect, in.Params[0])
			}
		}
	}
	if large < 2 {
		t.Fatalf("%d fills cover the window: the test saw no page moving", large)
	}
}

// A page slides as tall as the window, over the page beneath darkened, and
// both hide what makes it so once they rest.
func TestRouterSlideLayers(t *testing.T) {
	r := NewRouter("/")
	tt := NewTester(func() { r.View(func(rt *Route) { Text(rt.Path()) }).Style(style.Size(style.Fill)) }, 400, 800)
	tt.SetInsets(60, 0, 30, 0)
	r.Push("/a")
	tt.Frame()
	tt.Advance(60 * time.Millisecond)
	v := r.views[0]
	e := tt.e
	if s := e.absRect(v.sheet.id); s.Y != 0 || s.H != 800 {
		t.Errorf("the sheet is at %v, not as tall as the window", s)
	}
	if e.n(v.dim.id).flags&flagHidden != 0 {
		t.Error("no dim over the page beneath")
	}
	px := tt.Image()
	if c := px.RGBAAt(2, 30); c.R > 250 {
		t.Errorf("under the status bar the page beneath is not darker: %v", c)
	}
	tt.Advance(time.Second)
	for _, el := range []Element{v.sheet, v.dim} {
		if e.n(el.id).flags&flagHidden == 0 {
			t.Error("at rest a layer still shows")
		}
	}
	if c := tt.Image().RGBAAt(2, 30); c.R < 250 {
		t.Errorf("at rest the page is dark: %v", c)
	}
}
