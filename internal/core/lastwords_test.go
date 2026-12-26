package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// endedCore is a core Spawn started that has already ended, on Android's VPN
// with what it printed in a file.
type endedCore struct{ words string }

func (g endedCore) Pid() int               { return os.Getpid() }
func (g endedCore) Wait() error            { return errors.New("exit status 2") }
func (g endedCore) Stop()                  {}
func (g endedCore) LastWords(n int) string { return g.words }

type endedSilent struct{}

func (endedSilent) Pid() int    { return os.Getpid() }
func (endedSilent) Wait() error { return nil }
func (endedSilent) Stop()       {}

// A core Spawn started that ends before its controller answers has told
// the manager nothing: the error must not pass the core before it off as
// this one, whose last line is an ordinary "Mihomo shutting down".
func TestCoreGoneAtOnceIsNotExplainedByTheOneBefore(t *testing.T) {
	for _, tc := range []struct {
		name string
		p    Process
		want string
	}{
		{"nothing known", endedSilent{}, ""},
		{"its own words", endedCore{"panic: no device"}, "exit status 2\npanic: no device"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			bin := filepath.Join(dir, "mihomo")
			if err := os.WriteFile(bin, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			m, err := New(bin, filepath.Join(dir, "core"))
			if err != nil {
				t.Fatal(err)
			}
			m.takeLine(`time="2026-12-25T09:07:16+08:00" level=info msg="[TCP] 127.0.0.1:49492 --> www.cloudflare.com:443 using MOHO-PROBE[DIRECT]"`)
			m.takeLine(`time="2026-12-25T09:07:17+08:00" level=warning msg="Mihomo shutting down"`)
			m.Spawn = func(string) (Process, error) { return tc.p, nil }
			if err := m.start(); err == nil {
				t.Fatal("started")
			}
			got := m.Status().Error
			if strings.Contains(got, "shutting down") || strings.Contains(got, "MOHO-PROBE") {
				t.Errorf("explained by the core before: %q", got)
			}
			if !strings.HasSuffix(got, tc.want) {
				t.Errorf("error %q, want it to end in %q", got, tc.want)
			}
		})
	}
}

func TestLastWords(t *testing.T) {
	path := filepath.Join(t.TempDir(), "core.log")
	if got := LastWords(path, 2); got != "" {
		t.Errorf("no file: %q", got)
	}
	for _, tc := range []struct{ name, log, want string }{
		{"empty", "", ""},
		{"the end", "one\ntwo\nthree\n", "two\nthree"},
		{"blank lines and one not ended", "one\n\ntwo\r\n\nthree", "two\nthree"},
		{"a crash, not its stack", "one\npanic: no device\n\ngoroutine 1 [running]:\nmain.main()\n\t/a.go:1 +0x1\nexit status 2\n", "panic: no device\ngoroutine 1 [running]:"},
		{"the runtime's own", "one\nfatal error: out of memory\nruntime.throw\nx\ny\n", "fatal error: out of memory\nruntime.throw"},
	} {
		if err := os.WriteFile(path, []byte(tc.log), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := LastWords(path, 2); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}
