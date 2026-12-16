package mobile

import (
	"testing"

	"github.com/egoist/mygo/internal/mobile/wire"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wait"
)

// ticking is a surface whose host tells of the display's refreshes.
type ticking struct {
	t  *testing.T
	b  *Backend
	h  *fakeHost
	w  *window
	wh *surfaceEvents
}

func newTicking(t *testing.T) *ticking {
	b, h := startBackend(t)
	w, wh := surfaceWindow(t, b, h)
	return &ticking{t: t, b: b, h: h, w: w, wh: wh}
}

// ask asks for a frame, as the content does.
func (k *ticking) ask() { onMain(k.b, func() { k.w.s.RequestFrame() }) }

// tick is a refresh the host watches, and reports whether a frame draws.
func (k *ticking) tick() (drew bool) {
	k.h.onUI(func() { drew = tick(k.w.id) })
	return drew
}

// asked counts the host's calls for a frame, those Go made so far run.
func (k *ticking) asked() int {
	k.h.onUI(func() {})
	k.h.mu.Lock()
	defer k.h.mu.Unlock()
	n := 0
	for _, c := range k.h.calls {
		if c == wire.CallRequestFrame {
			n++
		}
	}
	return n
}

// frames counts the frames drawn, the events sent so far handled: the
// loop handles all there are before it hears of the second of two.
func (k *ticking) frames() int {
	onMain(k.b, func() {})
	onMain(k.b, func() {})
	return k.wh.kinds(platform.SurfaceFrame)
}

func (k *ticking) drawn(n int) {
	k.t.Helper()
	wait.Until(k.t, "the frame to draw", func() bool { return k.wh.kinds(platform.SurfaceFrame) >= n })
	if got := k.frames(); got != n {
		k.t.Fatalf("%d frames drew, not %d", got, n)
	}
}

// Frames that follow each other come at the refreshes the host tells of,
// with a call of the host for the first alone: one for each would reach
// it too late for the refresh after a frame that took most of one.
func TestFramesFollowAtTicks(t *testing.T) {
	k := newTicking(t)
	k.ask()
	if n := k.asked(); n != 1 {
		t.Fatalf("the first frame asked the host %d times", n)
	}
	if n := k.frames(); n != 0 {
		t.Fatalf("%d frames drew before the display's refresh", n)
	}
	if !k.tick() {
		t.Fatal("the refresh drew no frame, with one asked for")
	}
	k.drawn(1)
	for i := 2; i <= 4; i++ {
		k.ask()
		if n := k.frames(); n != i-1 {
			t.Fatalf("frame %d drew before its refresh", i)
		}
		if !k.tick() {
			t.Fatalf("the refresh drew no frame %d", i)
		}
		k.drawn(i)
	}
	if n := k.asked(); n != 1 {
		t.Fatalf("the host was asked %d times for frames that followed each other", n)
	}
	// None asked for: the host stops watching, and is asked again for the next.
	if k.tick() {
		t.Fatal("a refresh drew a frame nothing asked for")
	}
	k.drawn(4)
	// Long after: the frame waits for a refresh, as any does.
	later := clock() + int64(1e9)
	defer func(was func() int64) { clock = was }(clock)
	clock = func() int64 { return later }
	k.ask()
	if n := k.asked(); n != 2 {
		t.Fatalf("the host was asked %d times, with a frame wanted after it stopped watching", n)
	}
	k.drawn(4)
	if !k.tick() {
		t.Fatal("the refresh drew no frame after a pause")
	}
	k.drawn(5)
}

// A frame asked for just after a refresh passed, as the frame before it
// took longer than one, draws at once, rather than a refresh later still;
// the one after it waits for its refresh.
func TestLateFrameDrawsAtOnce(t *testing.T) {
	k := newTicking(t)
	now := int64(1)
	defer func(was func() int64) { clock = was }(clock)
	clock = func() int64 { return now }
	k.ask()
	k.tick()
	k.drawn(1)
	// The frame is still drawing as the display refreshes.
	if k.tick() {
		t.Fatal("a refresh drew a frame nothing asked for")
	}
	now += 1e6 // a millisecond after it, of the 60 Hz display's 16
	k.ask()
	k.drawn(2)
	if n := k.asked(); n != 2 {
		t.Fatalf("the host was asked %d times: it must watch the refreshes again", n)
	}
	// The next is in time for its refresh, and waits for it.
	k.ask()
	k.drawn(2)
	if !k.tick() {
		t.Fatal("the refresh drew no frame")
	}
	k.drawn(3)
	// Most of a refresh late, the next refresh shows a frame as soon.
	if k.tick() {
		t.Fatal("a refresh drew a frame nothing asked for")
	}
	now += 12e6
	k.ask()
	k.drawn(3)
	if !k.tick() {
		t.Fatal("the refresh drew no frame")
	}
	k.drawn(4)
}

// A frame the host sends of itself, as its surface changes, is the frame
// asked for: no second one follows at the next refresh.
func TestHostFrameIsTheFrameAskedFor(t *testing.T) {
	k := newTicking(t)
	k.ask()
	k.h.onUI(func() {
		deliver(encodeEvent(func(wr *wire.Writer) {
			wr.Uvarint(wire.EventFrame)
			wr.Int(k.w.id)
		}), true)
	})
	k.drawn(1)
	if k.tick() {
		t.Fatal("the refresh drew the frame again")
	}
	k.drawn(1)
}

// A host that tells of no refreshes, as Android's, is asked for every frame.
func TestFramesWithoutTicks(t *testing.T) {
	k := newTicking(t)
	for i := 1; i <= 3; i++ {
		k.ask()
		if n := k.asked(); n != i {
			t.Fatalf("frame %d: the host was asked %d times", i, n)
		}
		k.h.onUI(func() {
			deliver(encodeEvent(func(wr *wire.Writer) {
				wr.Uvarint(wire.EventFrame)
				wr.Int(k.w.id)
			}), true)
		})
		k.drawn(i)
	}
}
