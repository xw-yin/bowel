package main

import (
	"testing"
	"time"

	"github.com/oboo/moho/internal/monitor"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// What changed in the settings is told whoever changed it, once per thing.
func TestSettingsNotes(t *testing.T) {
	old := settings.Defaults.Clone()
	old.Mode, old.SystemProxy, old.Tun, old.Paused = "rule", true, false, false
	is := func(what string, want Note, change func(s *settings.Settings)) {
		t.Helper()
		now := old.Clone()
		change(&now)
		got := settingsNotes(old, now)
		if len(got) != 1 || got[0] != want {
			t.Errorf("%s: %+v, want %+v", what, got, want)
		}
	}
	is("the mode", Note{Kind: noteMode, Name: "global"}, func(s *settings.Settings) { s.Mode = "global" })
	is("TUN too", Note{Kind: noteTakeover, Name: "both", From: "sys", On: true}, func(s *settings.Settings) { s.Tun = true })
	is("off", Note{Kind: noteTakeover, From: "sys"}, func(s *settings.Settings) { s.Paused = true })
	is("a node", Note{Kind: noteNode, Route: "ai", Name: "x"}, func(s *settings.Settings) { s.Routing.PickNode("ai", "x") })
	is("direct", Note{Kind: notePolicy, Route: "ai", Name: "direct"}, func(s *settings.Settings) {
		s.Routing.ChangePolicy("ai", func(q *routes.Policy) { q.Direct = true })
	})
	is("a lock", Note{Kind: noteLock, Route: "ai", On: true}, func(s *settings.Settings) { s.Routing.SetLocked("ai", true) })
	if got := settingsNotes(old, old.Clone()); len(got) != 0 {
		t.Errorf("nothing changed: %+v", got)
	}
}

// Trying out nodes is one line; a switch right after a choice by hand is
// that choice's, one later is told.
func TestNotesKept(t *testing.T) {
	a := &App{provNodes: map[string][]string{}}
	now := time.Now()
	a.addNote(Note{Time: now.Add(-30 * time.Second), Kind: noteNode, Route: "ai", Name: "a"})
	a.addNote(Note{Time: now, Kind: noteNode, Route: "ai", Name: "b"})
	if n := a.journal.notes; len(n) != 1 || n[0].Name != "b" {
		t.Fatalf("two tries: %+v", n)
	}
	a.noteSwitched("ai", "b", "c", false)
	if n := len(a.journal.notes); n != 1 {
		t.Errorf("the choice's own move was told: %d notes", n)
	}
	a.noteSwitched("media", "b", "c", true)
	if n := a.journal.notes; len(n) != 2 || n[0].Kind != noteSwitch || !n[0].Bad {
		t.Errorf("a switch of its own: %+v", n)
	}

	// The failed dials are among them, each app and host once.
	ev := func(ago time.Duration, host string, failed bool) monitor.Event {
		return monitor.Event{Time: now.Add(-ago), App: "Arc", Host: host, Failed: failed}
	}
	got := a.notes([]monitor.Event{ev(-time.Second, "x.com", true), ev(time.Minute, "x.com", true), ev(time.Minute, "ok.com", false)},
		func(string, string) string { return "default" })
	if len(got) != 3 || got[0].Kind != noteFail || got[0].Name != "x.com" || got[0].Route != "default" {
		t.Errorf("with the failed dials: %+v", got)
	}
}

func TestNodesDiff(t *testing.T) {
	if a, r := nodesDiff([]string{"a", "b", "c"}, []string{"b", "c", "d", "e"}); a != 2 || r != 1 {
		t.Errorf("added %d, removed %d", a, r)
	}
}
