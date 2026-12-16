package mihomo

import (
	"context"
	"sync"
	"time"
)

// StreamLevel is the level to ask GET /logs for when the user's log level
// is setting: debug for debug, info for the rest. The core sends a stream
// every entry at the level asked for, whatever its own log-level says, and
// info is the least bowel can take: it reads failed dials (warning) and
// refusals (info) from the log, whatever the user wants to see.
func StreamLevel(setting string) string {
	if setting == "debug" {
		return "debug"
	}
	return "info"
}

// LogStream streams a core's log at the StreamLevel of a log level that
// can change while it runs. The zero value streams at info.
type LogStream struct {
	mu    sync.Mutex
	level string             // a StreamLevel, or "" for info
	again context.CancelFunc // ends the stream open now, for one at level
}

// SetLevel sets the user's log level. A stream open at another
// StreamLevel opens again at the new one.
func (s *LogStream) SetLevel(setting string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if lv := StreamLevel(setting); lv != StreamLevel(s.level) {
		s.level = lv
		if s.again != nil {
			s.again()
		}
	}
}

// Run streams c's log to fn until ctx ends: again a second after the
// stream breaks, and at once at a new level.
func (s *LogStream) Run(ctx context.Context, c *Client, fn func(Log)) {
	for ctx.Err() == nil {
		sctx, cancel := context.WithCancel(ctx)
		s.mu.Lock()
		lv := StreamLevel(s.level)
		s.again = cancel
		s.mu.Unlock()
		_ = c.StreamLogs(sctx, lv, fn)
		relevel := sctx.Err() != nil && ctx.Err() == nil
		cancel()
		if relevel {
			continue
		}
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
}
