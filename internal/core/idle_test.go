package core

import (
	"errors"
	"os"
	"testing"
)

// iOS's core runs in the VPN's tunnel: with the VPN off, Spawn says no core
// is to run (ErrIdle), and the manager is Stopped, not Failed; configs are
// checked by Tester, as the app has no core of its own to run `-t`.
func TestIdleSpawn(t *testing.T) {
	m, err := New(os.Args[0], t.TempDir()) // a file that is there: no core is run
	if err != nil {
		t.Fatal(err)
	}
	tested := ""
	m.Tester = func(path string) error { tested = path; return nil }
	spawns := 0
	m.Spawn = func(string) (Process, error) { spawns++; return nil, ErrIdle }
	if err := m.Apply([]byte("mode: rule\n")); err != nil {
		t.Fatalf("Apply with no core to run: %v", err)
	}
	if tested == "" {
		t.Error("Tester was not asked")
	}
	if spawns != 1 {
		t.Errorf("Spawn asked %d times, want 1", spawns)
	}
	if s := m.Status(); s.State != Stopped || s.Error != "" {
		t.Errorf("status %+v, want Stopped with no error", s)
	}
	if _, err := m.Client(); err == nil {
		t.Error("a client with no core")
	}
	if m.Loaded([]byte("mode: rule\n")) {
		t.Error("a config counts as loaded with no core")
	}

	refused := errors.New("refused")
	m.Tester = func(string) error { return refused }
	if err := m.Apply([]byte("mode: global\n")); !errors.Is(err, refused) {
		t.Errorf("Apply of a config Tester refuses: %v, want %v", err, refused)
	}
	if spawns != 1 {
		t.Errorf("a refused config was started (%d spawns)", spawns)
	}
}
