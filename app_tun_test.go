package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/monitor"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/tun"
)

func TestTunNeedsInstall(t *testing.T) {
	saved := osTun
	defer func() { osTun = saved }()
	installed := true
	osTun.installed = func(string) bool { return installed }
	osTun.needsRule = func(string) bool { return false } // not the polkit rule on this machine
	a := &App{}
	if a.tunNeedsInstall() {
		t.Error("current copy: no authorization needed")
	}
	a.tunStale.Store(true)
	if !a.tunNeedsInstall() {
		t.Error("stale copy: needs one")
	}
	a.tunStale.Store(false)
	installed = false
	if !a.tunNeedsInstall() {
		t.Error("no copy: needs one")
	}
	// Linux, issue 71: a copy from before the polkit rule is asked for
	// once more, and not again once the rule is there.
	installed = true
	ruled, asked := false, 0
	osTun.needsRule = func(string) bool { return !ruled }
	osTun.install = func(string, string) error { asked++; ruled = true; return nil }
	m, err := core.New("/old", filepath.Join(t.TempDir(), "core"))
	if err != nil {
		t.Fatal(err)
	}
	a = &App{core: m, tunBin: "/tun"}
	for i := 0; i < 2; i++ {
		if a.tunNeedsInstall() {
			if err := a.installTun(); err != nil {
				t.Fatal(err)
			}
		}
	}
	if asked != 1 {
		t.Errorf("asked %d times for the rule, want 1", asked)
	}
}

// TestRefusedTunUpdateKeepsCore: refusing leaves the warning and the core.
func TestRefusedTunUpdateKeepsCore(t *testing.T) {
	saved := osTun
	defer func() { osTun = saved }()
	osTun.install = func(string, string) error { return errors.New("refused") }
	m, err := core.New("/old", filepath.Join(t.TempDir(), "core"))
	if err != nil {
		t.Fatal(err)
	}
	a := &App{core: m, tunBin: "/tun"}
	a.tunStale.Store(true)
	if err := a.installTun(); err == nil {
		t.Fatal("no error")
	}
	if !a.tunStale.Load() || m.Bin != "/old" {
		t.Errorf("stale %v, bin %s", a.tunStale.Load(), m.Bin)
	}
	osTun.install = func(string, string) error { return nil }
	if err := a.installTun(); err != nil {
		t.Fatal(err)
	}
	if a.tunStale.Load() || m.Bin != "/tun" {
		t.Errorf("stale %v, bin %s", a.tunStale.Load(), m.Bin)
	}
}

// TestStaleTunIsANoticeNotAFault: the light stays green, and it only shows
// to those who use TUN.
func TestStaleTunIsANoticeNotAFault(t *testing.T) {
	a := &App{}
	a.tunStale.Store(true)
	snap := Snapshot{Nodes: []NodeView{{Name: "n"}}}
	st, is := a.judge(true, settings.Settings{Tun: true}, core.Status{State: core.Running}, Takeover{}, snap, nil)
	if st != StateOK || is == nil || is.Action != "tun-update" {
		t.Fatalf("state %v, issue %+v", st, is)
	}
	if _, is := a.judge(true, settings.Settings{}, core.Status{State: core.Running}, Takeover{}, snap, nil); is != nil {
		t.Errorf("TUN off: %+v", is)
	}
}

// TestPortTakenIsAFault: the core runs and its controller answers, but
// nothing listens on the proxy port, so the light must not stay green.
func TestPortTakenIsAFault(t *testing.T) {
	a := &App{}
	snap := Snapshot{Nodes: []NodeView{{Name: "n"}}}
	st, is := a.judge(true, settings.Settings{}, core.Status{State: core.Running, Error: "端口 7899 被占用"}, Takeover{}, snap, nil)
	if st != StateError || is == nil || is.Detail != "端口 7899 被占用" {
		t.Fatalf("state %v, issue %+v", st, is)
	}
}

// On Windows the files the config names live inside the core's directory,
// where the task's core reads them with no SAFE_PATHS, and what an earlier
// version kept beside it is moved in with everything in it. Elsewhere
// nothing moves.
func TestStoreDir(t *testing.T) {
	data := t.TempDir()
	old := filepath.Join(data, "providers")
	if err := os.MkdirAll(old, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"index.json", "p-1.txt"} {
		if err := os.WriteFile(filepath.Join(old, f), []byte(f), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, goos := range []string{"darwin", "linux"} {
		if got := storeDir(data, "providers", goos); got != old {
			t.Fatalf("%s: %s", goos, got)
		}
	}
	if _, err := os.Stat(filepath.Join(old, "p-1.txt")); err != nil {
		t.Fatal("the files moved on a system that needs no move")
	}

	in := filepath.Join(data, "core", "providers")
	for i := range 2 { // the second start finds them moved
		if got := storeDir(data, "providers", "windows"); got != in {
			t.Fatalf("start %d: %s", i, got)
		}
		for _, f := range []string{"index.json", "p-1.txt"} {
			if b, err := os.ReadFile(filepath.Join(in, f)); err != nil || string(b) != f {
				t.Fatalf("start %d: %s: %q, %v", i, f, b, err)
			}
		}
	}
	if _, err := os.Lstat(old); err == nil {
		t.Error("the old directory is still there")
	}
	// The core's own check: inside its -d, as mihomo's IsSafePath asks.
	if rel, err := filepath.Rel(filepath.Join(data, "core"), filepath.Join(in, "p-1.txt")); err != nil || !filepath.IsLocal(rel) {
		t.Errorf("not inside the core's directory: %s", rel)
	}
	// A new installation has nothing to move.
	if got := storeDir(data, "rulesets", "windows"); got != filepath.Join(data, "core", "rulesets") {
		t.Errorf("new: %s", got)
	}
}

// A move that fails leaves the files where they are, in use.
func TestStoreDirKeepsWhatItCannotMove(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a directory that refuses a rename")
	}
	data := t.TempDir()
	old := filepath.Join(data, "providers")
	core := filepath.Join(data, "core")
	if err := os.MkdirAll(old, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(core, 0o500); err != nil { // nothing can be put in it
		t.Fatal(err)
	}
	defer os.Chmod(core, 0o700)
	if got := storeDir(data, "providers", "windows"); got != old {
		t.Fatalf("got %s", got)
	}
	_ = os.Chmod(core, 0o700)
	if got := storeDir(data, "providers", "windows"); got != filepath.Join(core, "providers") {
		t.Fatalf("the next start did not move it: %s", got)
	}
}

func TestTunEntry(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		wanted, on, installed bool
		fault                 string
		state                 core.State
		status, detail        string
	}{
		{"off", false, true, true, "", core.Running, "off", ""},
		{"paused", true, false, true, "", core.Running, "off", ""},
		{"on", true, true, true, "", core.Running, "on", ""},
		{"needs authorization", true, true, false, "", core.Running, "install", ""},
		{"core down", true, true, true, "", core.Failed, "error", "内核没有运行"},
		// The bundled core runs in its place: TUN is still not on, and
		// says why its own did not start.
		{"its core did not start", true, true, true, "内核刚启动就退出了（退出码 1）", core.Running, "error", "内核刚启动就退出了（退出码 1）"},
		{"its core did not start, unwanted", false, true, true, "x", core.Running, "off", ""},
	} {
		e := tunEntry(tc.wanted, tc.on, tc.installed, tc.fault, tc.state)
		if e.Wanted != tc.wanted || e.Status != tc.status || !strings.Contains(e.Detail, tc.detail) || (tc.detail == "") != (e.Detail == "") {
			t.Errorf("%s: %+v", tc.name, e)
		}
	}
}

// Only a core that did not come up, and only the copy TUN runs on, is
// left for the bundled one, and installing clears that; a prompt the user
// dismissed at the start is such a start.
func TestLeaveTunCore(t *testing.T) {
	saved := osTun
	defer func() { osTun = saved }()
	osTun.installed = func(string) bool { return true }
	osTun.needsRule = func(string) bool { return false } // not the polkit rule on this machine
	osTun.install = func(string, string) error { return nil }
	newA := func(bin string) *App {
		m, err := core.New(bin, filepath.Join(t.TempDir(), "core"))
		if err != nil {
			t.Fatal(err)
		}
		return &App{core: m, coreBin: "/bundle", tunBin: "/tun"}
	}
	start := &core.StartError{Err: errors.New("the task didn't start the core")}

	a := newA("/tun")
	if a.leaveTunCore(nil) || a.leaveTunCore(errors.New("the config was refused")) {
		t.Fatal("left for an error that is not a start's")
	}
	if b := newA("/bundle"); b.leaveTunCore(start) || b.tunFault.Load() != nil {
		t.Fatal("the bundled core has nothing to fall back to")
	}
	if !a.leaveTunCore(start) || a.core.Bin != "/bundle" || a.tunFault.Load() == nil || *a.tunFault.Load() != start.Error() {
		t.Fatalf("bin %s, fault %v", a.core.Bin, a.tunFault.Load())
	}
	if a.tunNeedsInstall() {
		t.Error("an installation whose core did not start needs no new authorization")
	}
	if a.leaveTunCore(start) {
		t.Error("left twice: the bundled core's own failure is final")
	}
	a.retryTunCore()
	if a.core.Bin != "/tun" || a.tunFault.Load() != nil {
		t.Fatalf("retry: bin %s, fault %v", a.core.Bin, a.tunFault.Load())
	}

	// Windows' prompt, dismissed at a start.
	if !a.leaveTunCore(&core.StartError{Err: fmt.Errorf("spawn: %w", tun.ErrCanceled)}) || a.core.Bin != "/bundle" || a.tunNeedsInstall() {
		t.Fatal("a dismissed prompt did not leave for the bundled core, or asks for an installation")
	}
	if err := a.installTun(); err != nil {
		t.Fatal(err)
	}
	if a.tunFault.Load() != nil || a.tunNeedsInstall() || a.core.Bin != "/tun" {
		t.Errorf("after installing: fault %v, bin %s", a.tunFault.Load(), a.core.Bin)
	}
}

// TestTunCoreFailureKeepsACore is the report in issue 59, end to end with
// a real core: the copy TUN runs on passes the config check and then dies
// (as Windows' task core did), and the app must still have a core, say
// that TUN failed and why, and try again when TUN is asked for again.
func TestTunCoreFailureKeepsACore(t *testing.T) {
	if testing.Short() {
		t.Skip("starts the core")
	}
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for the failing core is a shell script")
	}
	a, _, run := cliApp(t)
	if !exists(bundledCore()) {
		t.Skip("no core; run scripts/fetch-core.sh")
	}
	saved := osTun
	defer func() { osTun = saved }()
	osTun.installed = func(string) bool { return true }
	osTun.needsRule = func(string) bool { return false } // not the polkit rule on this machine
	osTun.install = func(string, string) error { t.Error("asked for an authorization"); return nil }

	// A core that checks a config as the real one does and never runs.
	runs := filepath.Join(a.dataDir, "tun-runs")
	bad := filepath.Join(a.dataDir, "tun-core")
	script := fmt.Sprintf("#!/bin/sh\nfor x in \"$@\"; do [ \"$x\" = -t ] && exec %q \"$@\"; done\necho run >> %q\necho 'level=fatal msg=\"Parse config error\"'\nexit 1\n", bundledCore(), runs)
	if err := os.WriteFile(bad, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	attempts := func() int {
		b, _ := os.ReadFile(runs)
		return strings.Count(string(b), "run")
	}
	a.tunBin = bad
	a.core.SetBin(bad)

	port, err := core.FreePort()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.settings.Update(func(s *settings.Settings) {
		s.MixedPort, s.Language, s.Tun, s.Paused, s.SystemProxy = port, "en", true, false, false
	}); err != nil {
		t.Fatal(err)
	}
	i18n.Set("en")
	a.copyGeo()
	if err := a.applyConfig(); err != nil {
		t.Fatalf("no core at all: %v", err)
	}
	defer a.shutdown()

	check := func(when string, want int) {
		t.Helper()
		if cs := a.core.Status(); cs.State != core.Running || a.core.Bin != a.coreBin {
			t.Fatalf("%s: core %+v, running %s", when, cs, a.core.Bin)
		}
		tk := a.snapshot().Takeover.Tun
		if tk.Status != "error" || !strings.Contains(tk.Detail, "quit unexpectedly") {
			t.Fatalf("%s: TUN entry %+v", when, tk)
		}
		if n := attempts(); n != want {
			t.Fatalf("%s: TUN's core was started %d times, want %d", when, n, want)
		}
		cfg, err := os.ReadFile(a.core.ConfigPath())
		if err != nil || strings.Contains(string(cfg), "auto-route") {
			t.Fatalf("%s: the bundled core was given TUN: %v", when, err)
		}
	}
	check("first start", 1)

	// "tun on" in the error state is a retry, not "already on".
	code, out, errOut := run("", "tun", "on")
	// It fails as the retry did (internal/cli says so since #428), and says why.
	if code != 1 || strings.Contains(out, "already") {
		t.Fatalf("tun on: %d %q %q", code, out, errOut)
	}
	if !strings.Contains(errOut+out, "quit unexpectedly") {
		t.Errorf("tun on does not say why TUN is not on: %q %q", out, errOut)
	}
	check("after tun on", 2)

	// And off is off: nothing is tried, and nothing is wrong.
	if code, _, errOut := run("", "tun", "off"); code != 0 {
		t.Fatalf("tun off: %d %q", code, errOut)
	}
	if tk := a.snapshot().Takeover.Tun; tk.Status != "off" || attempts() != 2 || a.core.Status().State != core.Running {
		t.Fatalf("after tun off: %+v, %d attempts, core %+v", tk, attempts(), a.core.Status())
	}
}

// Issue 117: an installation that stopped half way says where in the
// logs, one that was made says nothing, and so does a prompt the user
// dismissed.
func TestTunInstallIsNoted(t *testing.T) {
	saved := osTun
	defer func() { osTun = saved }()
	m, err := core.New("/old", filepath.Join(t.TempDir(), "core"))
	if err != nil {
		t.Fatal(err)
	}
	a := &App{core: m, tunBin: "/tun", mon: monitor.New(filepath.Join(t.TempDir(), "stats.json"))}
	last := func() string {
		logs := a.mon.Logs(0)
		if len(logs) == 0 {
			return ""
		}
		return logs[len(logs)-1].Text
	}
	osTun.install = func(string, string) error { return tun.ErrCanceled }
	if err := a.installTun(); !errors.Is(err, tun.ErrCanceled) || last() != "" {
		t.Errorf("dismissed: %v, logged %q", err, last())
	}
	osTun.install = func(string, string) error { return errors.New("stopped at the task: ERROR: Unspecified error") }
	if err := a.installTun(); err == nil || last() != "bowel: tun: stopped at the task: ERROR: Unspecified error" {
		t.Errorf("failed: %v, logged %q", err, last())
	}
	before := len(a.mon.Logs(0))
	osTun.install = func(string, string) error { return nil }
	if err := a.installTun(); err != nil || len(a.mon.Logs(0)) != before {
		t.Errorf("made: %v, logged %q", err, last())
	}
}

// The core the app starts with. Where the copy has its rights by itself
// it runs once installed, and a stale one only while TUN needs it; where
// each start of it asks (Windows), it runs only with TUN in effect, and is
// never stale, its start bringing it up to date.
func TestStartBin(t *testing.T) {
	installed := func(string) bool { return true }
	notInstalled := func(string) bool { return false }
	stale := func(string, string) bool { return true }
	fresh := func(string, string) bool { return false }
	never := func(string, string) bool { t.Error("the version was asked"); return false }
	on, off, paused := settings.Settings{Tun: true}, settings.Settings{SystemProxy: true}, settings.Settings{Tun: true, Paused: true}
	for _, c := range []struct {
		name      string
		s         settings.Settings
		tunBin    string
		asks      bool
		installed func(string) bool
		stale     func(string, string) bool
		run       string
		isStale   bool
	}{
		{"root's own core", on, "/b", false, installed, never, "/b", false},
		{"installed, TUN off", off, "/t", false, installed, fresh, "/t", false},
		{"not installed", on, "/t", false, notInstalled, never, "/b", false},
		{"stale, TUN on", on, "/t", false, installed, stale, "/t", true},
		{"stale, TUN off", off, "/t", false, installed, stale, "/b", true},
		{"Windows, TUN on", on, "/t", true, notInstalled, never, "/t", false},
		{"Windows, TUN off", off, "/t", true, installed, never, "/b", false},
		{"Windows, takeover paused", paused, "/t", true, installed, never, "/b", false},
	} {
		run, isStale := startBin(c.s, "/b", c.tunBin, c.asks, c.installed, c.stale)
		if run != c.run || isStale != c.isStale {
			t.Errorf("%s: %s, stale %v; want %s, %v", c.name, run, isStale, c.run, c.isStale)
		}
	}
}

// Issue 117: with TUN in the config, the core that runs is the copy the
// installation made. An app that started before the installation was
// valid runs the bundled core, which has no right to make the device.
func TestTurningTunOnMovesToTheInstalledCore(t *testing.T) {
	saved := osTun
	defer func() { osTun = saved }()
	installed := true
	osTun.installed = func(string) bool { return installed }
	osTun.needsRule = func(string) bool { return false } // not the polkit rule on this machine
	dir := t.TempDir()
	st, err := settings.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	m, err := core.New("/bundle/mihomo", filepath.Join(dir, "core"))
	if err != nil {
		t.Fatal(err)
	}
	a := &App{core: m, coreBin: "/bundle/mihomo", tunBin: "/tun/mihomo", settings: st}
	on := settings.Settings{Tun: true}
	for _, tc := range []struct {
		name string
		s    settings.Settings
		prep func()
		want string
	}{
		{name: "TUN is not wanted", s: settings.Settings{SystemProxy: true}, want: "/bundle/mihomo"},
		{name: "takeover is paused", s: settings.Settings{Tun: true, Paused: true}, want: "/bundle/mihomo"},
		{name: "not installed", s: on, prep: func() { installed = false }, want: "/bundle/mihomo"},
		{name: "its core was given up on", s: on, prep: func() { why := "no"; a.tunFault.Store(&why) }, want: "/bundle/mihomo"},
		{name: "installed and wanted", s: on, want: "/tun/mihomo"},
	} {
		installed = true
		a.tunFault.Store(nil)
		m.SetBin("/bundle/mihomo")
		if tc.prep != nil {
			tc.prep()
		}
		a.useTunCore(tc.s)
		if got := m.BinPath(); got != tc.want {
			t.Errorf("%s: the core is %s, want %s", tc.name, got, tc.want)
		}
	}
}

// Issue 117: TUN is on when the core says its device is up, not when the
// settings say it should be.
func TestTunDownIsToldByTheCore(t *testing.T) {
	a := &App{}
	started := time.Now()
	cs := core.Status{State: core.Running, StartedAt: started}
	if why := a.tunDown(cs); why != "" {
		t.Errorf("nothing known: %q", why)
	}
	// The core's own line is believed before anything was asked.
	said := cs
	said.TunError = "configure tun interface: Access is denied."
	if why := a.tunDown(said); !strings.Contains(why, "TUN 设备") || !strings.Contains(why, "Access is denied.") {
		t.Errorf("the core's line: %q", why)
	}
	// One answer is not enough (the device is taken down and up when the
	// config changes), two in a row are.
	a.tunUp = tunUpProbe{started: started, since: started}
	p := a.tunUp
	if a.noteTunUp(p, false, true) || a.tunDown(cs) != "" {
		t.Error("one answer was believed")
	}
	if !a.noteTunUp(p, false, true) || a.tunDown(cs) == "" {
		t.Error("two answers in a row were not")
	}
	if why := a.tunDown(said); !strings.Contains(why, "Access is denied.") {
		t.Errorf("down, with the reason heard: %q", why)
	}
	// No answer changes nothing, and an answer about another run is dropped.
	if a.noteTunUp(p, true, false) || a.tunDown(cs) == "" {
		t.Error("no answer was taken for one")
	}
	other := cs
	other.StartedAt = started.Add(time.Minute)
	if a.tunDown(other) != "" {
		t.Error("an answer about another run of the core was believed")
	}
	if a.noteTunUp(tunUpProbe{started: other.StartedAt, since: started}, true, true) || a.tunDown(cs) == "" {
		t.Error("an answer to a question about another run was taken")
	}
	// Up again: and a line from before does not outlast the core's answer.
	if !a.noteTunUp(p, true, true) || a.tunDown(cs) != "" || a.tunDown(said) != "" {
		t.Error("the device is up and is said to be down")
	}
	// A core that is not running has its own way of being told of.
	a.noteTunUp(p, false, true)
	a.noteTunUp(p, false, true)
	if a.tunDown(core.Status{State: core.Failed, StartedAt: started}) != "" {
		t.Error("a core that is not running was said to have TUN down")
	}
}

// TestTunWithoutDNSRuleIsANotice: issue 117. TUN on with an installation
// from before the polkit rule looked fine and was not: the system's DNS
// was never pointed at TUN. It is told of as a stale core is, with the
// one authorization as its action, and the light stays green.
func TestTunWithoutDNSRuleIsANotice(t *testing.T) {
	saved := osTun
	defer func() { osTun = saved }()
	ruled := false
	osTun.needsRule = func(string) bool { return !ruled }
	started := time.Now().Add(-time.Minute)
	cs := core.Status{State: core.Running, StartedAt: started}
	snap := Snapshot{Nodes: []NodeView{{Name: "n"}}}
	on := Takeover{Tun: Entry{Wanted: true, Status: "on"}}
	tunOn := settings.Settings{Tun: true}
	a := &App{}

	st, is := a.judge(true, tunOn, cs, on, snap, nil)
	if st != StateOK || is == nil || is.Action != "tun-update" || is.Detail == "" {
		t.Fatalf("no rule: state %v, issue %+v", st, is)
	}
	if d := tunDNSDetail(a.tunDNSState(cs)); d == "" {
		t.Error("no rule: the TUN entry says nothing")
	}
	// Not for a TUN that is not on: turning it on asks, as before.
	for _, tk := range []Takeover{{}, {Tun: Entry{Wanted: true, Status: "install"}}, {Tun: Entry{Wanted: true, Status: "error"}}} {
		if _, is := a.judge(true, tunOn, cs, tk, snap, nil); is != nil {
			t.Errorf("TUN %q: %+v", tk.Tun.Status, is)
		}
	}
	if _, is := a.judge(true, settings.Settings{}, cs, Takeover{}, snap, nil); is != nil {
		t.Errorf("TUN not wanted: %+v", is)
	}
	// A stale core is replaced under the same authorization, and says so first.
	a.tunStale.Store(true)
	if _, is := a.judge(true, tunOn, cs, on, snap, nil); is == nil || !strings.Contains(is.Text, i18n.T("内核", "core")) {
		t.Errorf("stale and no rule: %+v", is)
	}
	a.tunStale.Store(false)

	// resolved seen without servers for the device: said outright.
	a.tunDNS = tunDNSProbe{started: started, since: started}
	a.tunDNS.note(time.Now(), false, true)
	if _, unpointed := a.tunDNSState(cs); unpointed {
		t.Error("one look is believed: a device being replaced has no servers for a moment")
	}
	a.tunDNS.note(time.Now(), false, true)
	_, both := a.judge(true, tunOn, cs, on, snap, nil)
	if both == nil || both.Action != "tun-update" || both.Text == is.Text {
		t.Errorf("no rule and no servers: %+v", both)
	}
	// The same with the rule there (refused by polkit, or of no use): told
	// of, and no authorization offered, since it would change nothing.
	ruled = true
	if _, is := a.judge(true, tunOn, cs, on, snap, nil); is == nil || is.Action != "" || is.Text != both.Text {
		t.Errorf("rule and no servers: %+v", is)
	}
	if d := tunDNSDetail(a.tunDNSState(cs)); d == "" {
		t.Error("no servers: the TUN entry says nothing")
	}
	// What was seen belongs to one run of the core.
	if _, unpointed := a.tunDNSState(core.Status{State: core.Running, StartedAt: time.Now()}); unpointed {
		t.Error("another run of the core is judged by the last one's look")
	}

	// Servers seen there: nothing to tell, even without the rule (the user
	// answered the system's own dialogs).
	ruled = false
	a.tunDNS.note(time.Now(), true, true)
	if _, is := a.judge(true, tunOn, cs, on, snap, nil); is != nil {
		t.Errorf("pointed: %+v", is)
	}
	if d := tunDNSDetail(a.tunDNSState(cs)); d != "" {
		t.Errorf("pointed: the entry says %q", d)
	}
	// resolved not answering says nothing either way.
	a.tunDNS.note(time.Now(), false, false)
	if noRule, unpointed := a.tunDNSState(cs); !noRule || unpointed {
		t.Errorf("unknown: noRule %v, unpointed %v", noRule, unpointed)
	}
}

// TestTunDNSRuleNotAskedWhereRefused: where polkit's directory refused
// the rule the installation says it needs none (tun.NeedsRule), and bowel
// does not ask at every start.
func TestTunDNSRuleNotAskedWhereRefused(t *testing.T) {
	saved := osTun
	defer func() { osTun = saved }()
	osTun.needsRule = func(string) bool { return false }
	a := &App{}
	cs := core.Status{State: core.Running, StartedAt: time.Now()}
	if _, is := a.judge(true, settings.Settings{Tun: true}, cs, Takeover{Tun: Entry{Wanted: true, Status: "on"}}, Snapshot{Nodes: []NodeView{{Name: "n"}}}, nil); is != nil {
		t.Errorf("%+v", is)
	}
}

// TestTunStackFirewallNote: issue 117's later finding. With ufw's default
// on, the system and mixed stacks lose the TCP that doesn't use the proxy
// port; gVisor and mips keep it in the core and don't (#210, the four
// stacks behind such a firewall). The TUN entry says so, naming the stack in
// use and the way to gVisor; the title bar doesn't, since a firewall that
// lets the device in is fine and can't be read without root.
func TestTunStackFirewallNote(t *testing.T) {
	for _, stack := range []string{"mixed", "system"} {
		if d := tunStackDetail(stack, true); !strings.Contains(d, stack) || !strings.Contains(d, "tunStack gvisor") {
			t.Errorf("%s behind a firewall: %q", stack, d)
		}
		if d := tunStackDetail(stack, false); d != "" {
			t.Errorf("%s, no firewall: %q", stack, d)
		}
	}
	for _, stack := range []string{"gvisor", "mips"} {
		if d := tunStackDetail(stack, true); d != "" {
			t.Errorf("%s behind a firewall: %q", stack, d)
		}
	}
	saved := osTun
	defer func() { osTun = saved }()
	osTun.needsRule = func(string) bool { return false }
	a := &App{}
	a.tunFirewall.Store(true)
	cs := core.Status{State: core.Running, StartedAt: time.Now().Add(-time.Minute)}
	on := Takeover{Tun: Entry{Wanted: true, Status: "on"}}
	if st, is := a.judge(true, settings.Settings{Tun: true, TunStack: "mixed"}, cs, on, Snapshot{Nodes: []NodeView{{Name: "n"}}}, nil); st != StateOK || is != nil {
		t.Errorf("title bar: state %v, issue %+v", st, is)
	}
}

// While Windows' prompt for TUN's elevated start waits, the TUN entry says
// so, and stops saying so once it is answered; an app with no window
// (bowel daemon) gives the prompt no owner.
func TestTunPromptIsShown(t *testing.T) {
	a, _, _ := mcpApp(t)
	if a.snapshot().Takeover.Tun.Asking {
		t.Fatal("asking before any prompt")
	}
	owner, answered := a.tunPrompt()
	if owner != 0 {
		t.Errorf("a window owns the prompt of an app with none: %#x", owner)
	}
	if !a.snapshot().Takeover.Tun.Asking {
		t.Error("the entry does not say the prompt waits")
	}
	answered()
	if a.snapshot().Takeover.Tun.Asking {
		t.Error("still asking once answered")
	}
}

func TestTunServiceLifecycleAndJudge(t *testing.T) {
	saved := osTunService
	defer func() { osTunService = saved }()

	installed, running, stale := false, false, false
	osTunService.state = func(string, string) tun.ServiceStatus {
		return tun.ServiceStatus{Supported: true, Installed: installed, Running: running, Stale: stale}
	}
	osTunService.install = func(string, string) error {
		installed, running, stale = true, true, false
		return nil
	}
	osTunService.uninstall = func(string) error {
		installed, running, stale = false, false, false
		return nil
	}

	m, err := core.New("/bundled", filepath.Join(t.TempDir(), "core"))
	if err != nil {
		t.Fatal(err)
	}
	a, _, _ := mcpApp(t)
	a.core = m
	a.coreBin = "/bundled"
	a.tunBin = "/tun"

	st := a.refreshTunService()
	if !st.Supported || st.Installed || st.Running {
		t.Fatalf("initial status: %+v", st)
	}
	if err := a.installTunService(); err != nil {
		t.Fatalf("installTunService: %v", err)
	}
	if v := a.snapshot().Takeover.Service; !v.Installed || !v.Running || v.Stale {
		t.Fatalf("after install: %+v", v)
	}

	// A running stale service raises a non-blocking update notice.
	snap := Snapshot{Nodes: []NodeView{{Name: "n"}}}
	tk := Takeover{Service: ServiceView{Supported: true, Installed: true, Running: true, Stale: true}}
	jState, is := a.judge(true, settings.Settings{}, core.Status{State: core.Running}, tk, snap, nil)
	if jState != StateOK || is == nil || is.Action != "tun-service-update" {
		t.Fatalf("judge(stale service): state=%v issue=%+v", jState, is)
	}

	if err := a.uninstallTunService(); err != nil {
		t.Fatalf("uninstallTunService: %v", err)
	}
	if v := a.snapshot().Takeover.Service; v.Installed || v.Running {
		t.Fatalf("after uninstall: %+v", v)
	}
}

type fakePromptWindow struct {
	visible, minimized  bool
	shows, hides        int
	focuses, appFocuses int
	flashes             []bool
	handle              uintptr
}

func (w *fakePromptWindow) Show()             { w.shows++; w.visible = true }
func (w *fakePromptWindow) Focus()            { w.focuses++ }
func (w *fakePromptWindow) Hide()             { w.hides++; w.visible = false }
func (w *fakePromptWindow) IsVisible() bool   { return w.visible }
func (w *fakePromptWindow) IsMinimized() bool { return w.minimized }
func (w *fakePromptWindow) FlashFrame(on bool) {
	w.flashes = append(w.flashes, on)
}
func (w *fakePromptWindow) NativeHandle() uintptr { return w.handle }

// fakeTunPrompt runs the main-thread transition inline: no native window,
// focus or MyGo event loop is needed to observe the prompt's lifecycle.
func fakeTunPrompt(a *App, win *fakePromptWindow, sameWindow bool) (uintptr, func()) {
	return a.tunPromptWindow(win, func(fn func()) { fn() }, func() { win.appFocuses++ }, func() bool { return sameWindow })
}

// Issue 470: the window is shown only to own Windows' UAC prompt. A window
// hidden at login goes back to the tray when the prompt is answered.
func TestTunPromptRestoresHiddenWindow(t *testing.T) {
	a := &App{emitQueued: true} // no snapshot to send from this bare App
	win := &fakePromptWindow{handle: 42}
	owner, answered := fakeTunPrompt(a, win, true)
	if owner != win.handle || !win.visible || win.shows != 1 || win.focuses != 1 || win.appFocuses != 1 {
		t.Fatalf("prompt: owner %#x, visible %v, shows %d, focuses %d, app focuses %d", owner, win.visible, win.shows, win.focuses, win.appFocuses)
	}
	if !a.tunAsking.Load() {
		t.Fatal("the entry does not say the prompt waits")
	}
	answered()
	if win.visible || win.hides != 1 {
		t.Errorf("answered: visible %v, hides %d", win.visible, win.hides)
	}
	if len(win.flashes) != 2 || !win.flashes[0] || win.flashes[1] {
		t.Errorf("flashes: %v", win.flashes)
	}
	if a.tunAsking.Load() {
		t.Error("still asking once answered")
	}
}

// A visible window behind another app must still be focused and asked to
// come to the foreground so UAC keeps its owner instead of the taskbar.
func TestTunPromptFocusesVisibleBackgroundWindow(t *testing.T) {
	a := &App{emitQueued: true} // no snapshot to send from this bare App
	win := &fakePromptWindow{visible: true, handle: 42}
	owner, answered := fakeTunPrompt(a, win, true)
	if owner != win.handle {
		t.Errorf("owner: %#x", owner)
	}
	answered()
	if !win.visible || win.shows != 0 || win.focuses != 1 || win.appFocuses != 1 || win.hides != 0 {
		t.Errorf("answered: %+v", win)
	}
	if len(win.flashes) != 2 || !win.flashes[0] || win.flashes[1] {
		t.Errorf("flashes: %v", win.flashes)
	}
}

// A minimized window stays minimized: flashing asks for attention without
// restoring it, and cleanup leaves it visible in the taskbar.
func TestTunPromptKeepsVisibleMinimizedWindow(t *testing.T) {
	a := &App{emitQueued: true} // no snapshot to send from this bare App
	win := &fakePromptWindow{visible: true, minimized: true, handle: 42}
	owner, answered := fakeTunPrompt(a, win, true)
	if owner != win.handle {
		t.Errorf("owner: %#x", owner)
	}
	answered()
	if !win.visible || !win.minimized || win.shows != 0 || win.focuses != 0 || win.appFocuses != 0 || win.hides != 0 {
		t.Errorf("answered: %+v", win)
	}
	if len(win.flashes) != 2 || !win.flashes[0] || win.flashes[1] {
		t.Errorf("flashes: %v", win.flashes)
	}
}

// A tray or shortcut reopen while UAC waits is the user's decision: the
// prompt must not hide that window when Windows answers.
func TestTunPromptKeepsUserReopenedWindow(t *testing.T) {
	a := &App{emitQueued: true} // no snapshot to send from this bare App
	win := &fakePromptWindow{handle: 42}
	_, answered := fakeTunPrompt(a, win, true)
	a.showMainWindow(win, func() {}, func() {})
	answered()
	if !win.visible || win.shows != 2 || win.hides != 0 {
		t.Errorf("user's window hidden: %+v", win)
	}
}

// Cancellation and timeout can both answer the prompt; the callback is
// idempotent so neither path can flash or hide twice.
func TestTunPromptAnsweredTwice(t *testing.T) {
	a := &App{emitQueued: true} // no snapshot to send from this bare App
	win := &fakePromptWindow{handle: 42}
	_, answered := fakeTunPrompt(a, win, true)
	answered()
	answered()
	if win.visible || win.hides != 1 {
		t.Errorf("answered twice: %+v", win)
	}
	if len(win.flashes) != 2 || !win.flashes[0] || win.flashes[1] {
		t.Errorf("flashes after two answers: %v", win.flashes)
	}
	if a.tunAsking.Load() {
		t.Error("still asking after two answers")
	}
}

// beforeQuit hides the windows before shutdown marks the app quitting.
// Neither state may let a prompt bring a window back.
func TestTunPromptDoesNotShowWhileQuitting(t *testing.T) {
	for _, state := range []string{"quitting", "leaving"} {
		t.Run(state, func(t *testing.T) {
			a, _, _ := mcpApp(t)
			if state == "quitting" {
				a.quitting = true
			} else {
				a.leaving = true
			}
			win := &fakePromptWindow{handle: 42}
			owner, answered := fakeTunPrompt(a, win, true)
			if owner != 0 {
				t.Errorf("owner while %s: %#x", state, owner)
			}
			answered()
			if win.visible || win.shows != 0 || win.focuses != 0 || win.hides != 0 || len(win.flashes) != 0 {
				t.Errorf("window touched while %s: %+v", state, win)
			}
			if a.tunAsking.Load() {
				t.Error("still asking once answered")
			}
		})
	}
}

// Headless apps still report that they are asking, but must not wait for
// a main loop that will never run.
func TestTunPromptNoWindowDoesNotUseMainLoop(t *testing.T) {
	a := &App{emitQueued: true} // no snapshot to send from this bare App
	owner, answered := a.tunPromptWindow(nil, func(func()) { t.Fatal("main loop used without a window") }, func() {}, func() bool { return false })
	if owner != 0 {
		t.Errorf("owner without a window: %#x", owner)
	}
	answered()
	answered()
	if a.tunAsking.Load() {
		t.Error("still asking once answered")
	}
}

// Once the app replaces its main window, the old window's prompt cleanup
// must leave it alone.
func TestTunPromptDoesNotHideFormerWindow(t *testing.T) {
	a := &App{emitQueued: true} // no snapshot to send from this bare App
	win := &fakePromptWindow{handle: 42}
	_, answered := fakeTunPrompt(a, win, false)
	answered()
	if !win.visible || win.hides != 0 {
		t.Errorf("previous window's answer hid it after replacement: %+v", win)
	}
}
