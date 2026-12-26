package core

import (
	"testing"
	"time"
)

// The log is read closely while the core says things, and seldom once it is
// quiet.
func TestTailWait(t *testing.T) {
	for quiet, want := range map[time.Duration]time.Duration{0: tailEvery, tailQuiet - 1: tailEvery, tailQuiet: tailIdle, time.Hour: tailIdle} {
		if got := tailWait(quiet); got != want {
			t.Errorf("%s after the last line it waits %s, want %s", quiet, got, want)
		}
	}
}
