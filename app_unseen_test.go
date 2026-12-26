package main

import (
	"context"
	"testing"
	"time"

	"github.com/oboo/moho/internal/mcp"
)

// The loop reads the core at each turn while someone looks or something
// moves, and every unseenEvery otherwise.
func TestUnseenCoreIsReadLess(t *testing.T) {
	now := time.Now()
	for _, c := range []struct {
		what         string
		shown        bool
		asked        time.Duration // since a tool asked; 0 for never
		read, moved  time.Duration // since
		due, skipped bool
	}{
		{"nothing read yet", false, 0, now.Sub(time.Time{}), now.Sub(time.Time{}), true, false},
		{"unseen and still", false, 0, 2 * time.Second, time.Minute, false, true},
		{"unseen, its turn", false, 0, unseenEvery, time.Minute, true, false},
		{"unseen, its turn a little early", false, 0, unseenEvery - 100*time.Millisecond, time.Minute, true, false},
		{"unseen while something moves", false, 0, 2 * time.Second, 5 * time.Second, true, false},
		{"the window is open", true, 0, 2 * time.Second, time.Minute, true, false},
		{"a tool asks", false, time.Second, 2 * time.Second, time.Minute, true, false},
		{"a tool asked a while ago", false, time.Minute, 2 * time.Second, time.Minute, false, true},
	} {
		a := &App{}
		a.winShown.Store(c.shown)
		if c.asked > 0 {
			a.askedAt.Store(now.Add(-c.asked).Unix())
		}
		a.reads = coreReads{at: now.Add(-c.read), moved: now.Add(-c.moved)}
		if due := a.coreDue(now); due != c.due || a.reads.skipped != c.skipped {
			t.Errorf("%s: due %v, skipped %v; want %v, %v", c.what, due, a.reads.skipped, c.due, c.skipped)
		}
	}
}

// A turn that is let go by leaves what the core said last, and whoever
// comes to look has it read first.
func TestLookingReadsTheCore(t *testing.T) {
	a, _ := routingApp(t, nil)
	still := func() {
		a.mu.Lock()
		a.reads.at, a.reads.moved = time.Now().Add(-2*time.Second), time.Now().Add(-time.Minute)
		a.mu.Unlock()
		a.askedAt.Store(0)
	}
	reads := func() coreReads {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.reads
	}
	still()
	was := reads().at
	a.look(a.coreDue(time.Now()))
	if r := reads(); !r.at.Equal(was) || !r.skipped {
		t.Fatalf("unseen, the loop read the core: %+v", r)
	}
	if n := len(a.snapshot().Nodes); n != 3 {
		t.Errorf("%d nodes after a turn that was let go by, want 3", n)
	}

	a.catchUp() // as the window does when it is shown
	if r := reads(); r.at.Equal(was) || r.skipped {
		t.Errorf("shown, the window was not brought up to date: %+v", r)
	}

	still()
	was = reads().at
	a.look(a.coreDue(time.Now()))
	for _, tool := range a.mcpServer().Tools {
		if tool.Name != "get_status" {
			continue
		}
		if _, err := tool.Run(context.Background(), &mcp.Session{}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if r := reads(); r.at.Equal(was) || r.skipped {
		t.Errorf("a tool answered with what the core said before: %+v", r)
	}
	if !a.coreDue(time.Now()) {
		t.Error("a tool that asked does not count as looking")
	}
	was = reads().at
	a.catchUp()
	if !reads().at.Equal(was) {
		t.Error("read again with no turn let go by")
	}
}

// The command line's own tools read the core first too, but for the health
// check: a container asks it all day, and that is not looking.
func TestCommandsReadTheCore(t *testing.T) {
	a, _ := routingApp(t, nil)
	reads := func() coreReads {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.reads
	}
	for _, c := range []struct {
		tool  string
		looks bool
	}{{"list_nodes", true}, {"get_status", true}, {"health", false}} {
		a.mu.Lock()
		a.reads.at, a.reads.moved = time.Now().Add(-2*time.Second), time.Now().Add(-time.Minute)
		a.mu.Unlock()
		a.askedAt.Store(0)
		a.look(a.coreDue(time.Now()))
		was := reads()
		if !was.skipped {
			t.Fatalf("before %s, the loop read the core unseen: %+v", c.tool, was)
		}
		if _, err := callTool(t, a.cliServer(), &mcp.Session{}, c.tool, nil); err != nil {
			t.Fatalf("%s: %v", c.tool, err)
		}
		if read := !reads().at.Equal(was.at); read != c.looks || a.looked() != c.looks {
			t.Errorf("%s read the core first: %v, counts as looking: %v; want %v", c.tool, read, a.looked(), c.looks)
		}
	}
}
