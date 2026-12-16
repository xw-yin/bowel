package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
	"time"
)

// TestLiveHeapPastLimitKeepsGCQuiet checks that the collector does not run
// without end once what the app holds outgrows memLimit: no collection can
// get below the limit then, and each starts the next, which took 9 to 11
// cores of a 16-core machine (#566). What is held freed, the limit is
// memLimit again (#407, #490). It runs in a process of its own, as the
// limit is the process's.
func TestLiveHeapPastLimitKeepsGCQuiet(t *testing.T) {
	if os.Getenv("BOWEL_TEST_MEMLIMIT") == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestLiveHeapPastLimitKeepsGCQuiet$", "-test.v")
		for _, v := range os.Environ() {
			if !strings.HasPrefix(v, "GOMEMLIMIT=") && !strings.HasPrefix(v, "GOGC=") {
				cmd.Env = append(cmd.Env, v)
			}
		}
		cmd.Env = append(cmd.Env, "BOWEL_TEST_MEMLIMIT=1")
		out, err := cmd.CombinedOutput()
		t.Logf("%s", out)
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	limitMemory()
	type cell struct {
		next *cell
		_    [7]uintptr
	}
	var held *cell
	for range 2 * memLimit / 64 {
		held = &cell{next: held}
	}
	// Settled: what follows is the app going on as before, at 10 MB/s.
	runtime.GC()
	time.Sleep(100 * time.Millisecond)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for range 80 {
		for range 64 {
			garbage = make([]byte, 4096)
		}
		time.Sleep(25 * time.Millisecond)
	}
	runtime.ReadMemStats(&after)
	n := after.NumGC - before.NumGC
	fmt.Printf("%d collections in 2 s with %d MiB held\n", n, after.HeapAlloc>>20)
	if n > 5 {
		t.Errorf("%d collections in 2 s of 10 MB/s, want a few at most", n)
	}
	runtime.KeepAlive(held)
	held = nil
	for deadline := time.Now().Add(5 * time.Second); debug.SetMemoryLimit(-1) != memLimit; {
		if time.Now().After(deadline) {
			t.Fatalf("the limit is %d MiB with nothing held, want %d", debug.SetMemoryLimit(-1)>>20, memLimit>>20)
		}
		runtime.GC()
		time.Sleep(10 * time.Millisecond)
	}
}

var garbage []byte

func TestClearBakes(t *testing.T) {
	bakes["test-clear"] = &baked{}
	defer delete(bakes, "test-clear")
	clearBakes()
	if len(bakes) != 0 {
		t.Fatalf("clearBakes left %d entries, want 0", len(bakes))
	}
}

func TestTrayTrimCancelsOnShow(t *testing.T) {
	prev := trayTrimAfter
	trayTrimAfter = 15 * time.Millisecond
	defer func() { trayTrimAfter = prev }()

	a := &App{}
	a.winShown.Store(false)
	a.armTrayTrim()
	a.winShown.Store(true)
	a.cancelTrayTrim()
	a.mu.Lock()
	timer := a.trayTrim
	a.mu.Unlock()
	if timer != nil {
		t.Fatal("cancelTrayTrim did not clear pending timer")
	}
}
