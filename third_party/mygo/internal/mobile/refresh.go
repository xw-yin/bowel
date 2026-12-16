package mobile

import (
	"sync/atomic"
	"time"
)

// refreshes is how a surface's frames follow each other at the display's
// refreshes without a message through the UI thread between them, where
// the host tells Go of the refreshes itself (tick): iOS's, whose display
// link then runs on from frame to frame.
//
// A frame asked for with RequestFrame is a call of the host, which the UI
// thread runs when it next can, and only then starts the display link
// again. A frame that took most of a refresh to draw, or whose call the UI
// thread was slow to run, came a refresh late, though it was done in time,
// and iOS gives a link that stops and starts fewer refreshes. So the
// host keeps asking for the next refresh while frames follow each other,
// and at each asks Go, on the UI thread, whether a frame is wanted, which
// Go's main thread says by setting wanted alone.
type refreshes struct {
	// wanted is set while a frame was asked for and not given.
	wanted atomic.Bool
	// armed is set while the host calls tick at the display's next
	// refresh: a frame wanted by then needs no call of the host.
	armed atomic.Bool
	// missed is when a refresh found no frame wanted, by clock, since
	// the last frame; 0 for none.
	missed atomic.Int64
}

// clock returns the time in nanoseconds since the app started, never 0;
// tests replace it.
var clock = func() int64 { return int64(time.Since(started)) + 1 }

var started = time.Now()

// tick is the display's refresh, told by the host on the UI thread while it
// watches the refreshes for the surface of the window id. It draws the
// frame Go asked for, on Go's main thread, and reports whether it did:
// the host then watches the next refresh too, for the frame after it.
func tick(id int) bool {
	b := current.Load()
	if b == nil {
		return false
	}
	v, ok := b.refreshes.Load(id)
	if !ok {
		return false
	}
	r := v.(*refreshes)
	if !r.wanted.CompareAndSwap(true, false) {
		// None wanted: the host stops watching. A frame asked for as it
		// does saw the host armed and made no call, or sees it is not and
		// calls: looking again after telling so misses neither.
		r.armed.Store(false)
		if !r.wanted.CompareAndSwap(true, false) {
			r.missed.Store(clock())
			return false
		}
	}
	r.armed.Store(true)
	r.missed.Store(0)
	b.postFrame(id)
	return true
}

// postFrame has the event loop draw the frame of the window id's surface.
// Any thread.
func (b *Backend) postFrame(id int) {
	b.mu.Lock()
	b.events = append(b.events, event{frame: id})
	b.mu.Unlock()
	b.wakeLoop()
}

// ask asks for a frame at the display's next refresh, and reports whether
// the host must be called for it (RequestFrame). A frame asked for just
// after a refresh that found none wanted, which the last frame took too
// long for, draws at once rather than at the next refresh, when it would
// be two late: within late of it, in nanoseconds. Main thread.
func (r *refreshes) ask(b *Backend, id int, late int64) (call bool) {
	r.wanted.Store(true)
	if r.armed.Load() {
		return false
	}
	// Once for a refresh missed: the frame after this one waits for the
	// next, so no two frames come within a refresh.
	if at := r.missed.Swap(0); at != 0 && clock()-at < late && r.wanted.CompareAndSwap(true, false) {
		b.postFrame(id)
	}
	return true
}
