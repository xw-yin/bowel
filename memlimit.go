package main

import (
	"os"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
)

// memLimit is the Go heap's soft limit for the app and the daemon, and
// defaultGOGC keeps the idle heap tighter than Go's 100% default. The
// refresh every 2 s decodes the core's groups and, now and then, every
// node of every subscription: garbage at once, which with a 256 MB cap and
// GOGC=100 let the desktop client idle at 50+ MB of Go heap for ~14 MB of
// live objects (#407, #490). Near the limit the collector runs sooner and
// gives pages back. It is what a small live heap gets: a larger one raises
// it (followLive).
const (
	memLimit    = 96 << 20
	defaultGOGC = 50
)

// limitMemory sets memLimit and defaultGOGC unless the user's environment
// asks for something else.
func limitMemory() {
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(memLimit)
		followLive(memLimit)
	}
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(defaultGOGC)
	}
}

// followLive keeps the soft limit, set now, above what the app holds, looking
// after each collection. Under a limit below the live heap the collector
// never stops, as none of its work gets there, and the runtime lets it take
// half of every core for that: 9 to 11 cores of a 16-core machine (#566).
func followLive(set int64) {
	// The collector frees the mark in each cycle, and runs this again. It
	// holds a pointer, or it would share its block with other objects.
	type mark struct{ _ *byte }
	runtime.AddCleanup(new(mark), func(set int64) {
		live := []metrics.Sample{{Name: "/gc/heap/live:bytes"}}
		metrics.Read(live)
		limit := limitFor(int64(live[0].Value.Uint64()))
		if limit != set {
			debug.SetMemoryLimit(limit)
		}
		followLive(limit)
	}, set)
}

// limitFor is the soft limit for a live heap: memLimit, or twice what is
// live where that is more. The heap then grows by defaultGOGC between
// collections, as without a limit, with room for what the limit counts
// beside it. It goes by steps, as changing it stops the app for a moment.
func limitFor(live int64) int64 {
	const step = 16 << 20
	return max(memLimit, (2*live+step-1)/step*step)
}

// trimProcessMemory runs a collection, returns unused heap spans to the OS,
// and on Windows trims the process working set (used once the window has
// stayed hidden in the system tray).
func trimProcessMemory() {
	runtime.GC()
	debug.FreeOSMemory()
	trimWorkingSet()
}
