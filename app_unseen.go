package main

import (
	"context"
	"encoding/json"
	"time"

	"github.com/oboo/moho/internal/mcp"
)

// What the core says of its groups and nodes is read every 2 s while
// someone looks (loop). With a big subscription each answer costs the core
// far more than it costs the app: 9 ms of a processor for the groups of
// 1000 nodes, 48 ms for the nodes. While nobody looks and nothing moves it
// is read less often.
const (
	// unseenEvery is how often the groups are read then: about as often as
	// the monitor reads the connections (pollEvery).
	unseenEvery = 6 * time.Second
	// unseenAfter is how long nothing has moved before that: a core that
	// loads a config, a test that runs, a setting just changed are followed
	// at the usual pace.
	unseenAfter = 30 * time.Second
	// askedFor is how long a tool's question counts as looking: what asks
	// once often asks again.
	askedFor = 10
)

// coreReads is when the core was read. App.mu holds it.
type coreReads struct {
	at      time.Time // last read
	moved   time.Time // last said something new, or was read for a reason
	skipped bool      // the loop has let a turn go by since
}

// shown says whether the window or the menu bar's panel is open.
func (a *App) shown() bool {
	if a.winShown.Load() {
		return true
	}
	u := a.uiRef()
	return u != nil && u.panel.win.Load() != nil
}

// looked says whether someone looks at what the core says: at a window, or
// through a command or an agent's tool.
func (a *App) looked() bool {
	now := time.Now().Unix()
	return a.shown() || now-a.watchedAt.Load() < askedFor || now-a.askedAt.Load() < askedFor
}

// coreDue says whether the loop's turn at now reads the core.
func (a *App) coreDue(now time.Time) bool {
	if a.looked() {
		return true
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	r := &a.reads
	// The loop's turns are 2 s apart, give or take: half of one is close enough.
	if now.Sub(r.moved) < unseenAfter || now.Sub(r.at) >= unseenEvery-time.Second {
		return true
	}
	r.skipped = true
	return false
}

// catchUp reads the core now if the loop let a turn go by, for one who
// comes to look.
func (a *App) catchUp() {
	a.mu.Lock()
	behind := a.reads.skipped
	a.mu.Unlock()
	if behind {
		a.refresh()
	}
}

// answered has srv's tools count as looking, and answer with what the core
// says now.
func (a *App) answered(srv *mcp.Server) *mcp.Server {
	for i := range srv.Tools {
		run := srv.Tools[i].Run
		srv.Tools[i].Run = func(ctx context.Context, s *mcp.Session, raw json.RawMessage) (any, error) {
			a.askedAt.Store(time.Now().Unix())
			a.catchUp()
			return run(ctx, s, raw)
		}
	}
	return srv
}
