package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeUpdates replaces what installs updates, and reports each relaunch.
// The system it runs on can take any update: a Linux running the tests
// may have no GTK 4.
func fakeUpdates(t *testing.T) chan struct{} {
	t.Helper()
	saved, settle, blocked := osUpdate, updateSettle, updateBlocked
	t.Cleanup(func() { osUpdate, updateSettle, updateBlocked = saved, settle, blocked })
	updateBlocked = func() string { return "" }
	relaunched := make(chan struct{}, 1)
	osUpdate.relaunch = func() { relaunched <- struct{}{} }
	return relaunched
}

func updateApp(t *testing.T) *App {
	t.Helper()
	return &App{dataDir: t.TempDir(), pending: map[string]bool{}}
}

func offer(a *App, install func(context.Context, func(done, total int64)) error) {
	a.upd.found, a.upd.status = &foundUpdate{Version: "9.9.9", install: install}, updateAvailable
}

func waitDone(t *testing.T, a *App) {
	t.Helper()
	a.upd.mu.Lock()
	done := a.upd.done
	a.upd.mu.Unlock()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the update did not end")
	}
}

func TestCheckUpdateOffersAndWithdraws(t *testing.T) {
	fakeUpdates(t)
	a := updateApp(t)
	osUpdate.check = func(context.Context) (*foundUpdate, error) { return &foundUpdate{Version: "9.9.9"}, nil }
	if err := a.checkUpdate(); err != nil {
		t.Fatal(err)
	}
	if v := a.updateView(); v == nil || v.Status != updateAvailable || v.Version != "9.9.9" {
		t.Fatalf("view = %+v", v)
	}
	osUpdate.check = func(context.Context) (*foundUpdate, error) { return nil, nil }
	if err := a.checkUpdate(); err != nil {
		t.Fatal(err)
	}
	if v := a.updateView(); v != nil {
		t.Fatalf("view = %+v", v)
	}
}

// TestCheckLeavesDownloadAlone: a periodic check cannot take away an update
// that is being installed.
func TestCheckLeavesDownloadAlone(t *testing.T) {
	fakeUpdates(t)
	a := updateApp(t)
	a.upd.found, a.upd.status = &foundUpdate{Version: "9.9.9"}, updateDownloading
	osUpdate.check = func(context.Context) (*foundUpdate, error) { return nil, nil }
	if err := a.checkUpdate(); err != nil {
		t.Fatal(err)
	}
	if v := a.updateView(); v == nil || v.Status != updateDownloading {
		t.Fatalf("view = %+v", v)
	}
}

// TestUpdateInstallsThenWaits: the download and install leave the network
// alone, and the restart that drops it waits for the user to ask.
func TestUpdateInstallsThenWaits(t *testing.T) {
	relaunched := fakeUpdates(t)
	a := updateApp(t)
	offer(a, func(_ context.Context, progress func(int64, int64)) error {
		progress(50, 100)
		if got := a.updateView().Percent; got != 50 {
			t.Errorf("percent = %d", got)
		}
		return nil
	})
	a.startUpdate()
	a.startUpdate() // a second click starts nothing
	waitDone(t, a)
	select {
	case <-relaunched:
		t.Fatal("relaunched before the user asked")
	case <-time.After(50 * time.Millisecond):
	}
	if v := a.updateView(); v.Status != updateReady {
		t.Fatalf("view = %+v", v)
	}
	// Written now: a quit and a later launch run the new version too.
	if !exists(filepath.Join(a.dataDir, updateMarker)) {
		t.Error("no word for the next launch")
	}
	a.startUpdate() // installed: nothing to start again
	a.restartUpdate()
	select {
	case <-relaunched:
	case <-time.After(5 * time.Second):
		t.Fatal("did not relaunch")
	}
	if v := a.updateView(); v.Status != updateRestarting {
		t.Fatalf("view = %+v", v)
	}
	a.restartUpdate() // a second click restarts nothing
	select {
	case <-relaunched:
		t.Fatal("relaunched twice")
	case <-time.After(50 * time.Millisecond):
	}
}

// TestRestartOnlyOnceReady: 立即重启 does nothing before the update is in
// place, or once the app is quitting.
func TestRestartOnlyOnceReady(t *testing.T) {
	relaunched := fakeUpdates(t)
	a := updateApp(t)
	offer(a, nil)
	a.restartUpdate()
	a.upd.status = updateReady
	a.quitting = true
	a.restartUpdate()
	select {
	case <-relaunched:
		t.Fatal("relaunched")
	case <-time.After(50 * time.Millisecond):
	}
	if v := a.updateView(); v.Status != updateReady {
		t.Fatalf("view = %+v", v)
	}
}

// TestCheckLeavesReadyAlone: once installed, a periodic check neither takes
// the update away nor offers it again (macOS still runs the old bundle and
// finds the same version).
func TestCheckLeavesReadyAlone(t *testing.T) {
	fakeUpdates(t)
	a := updateApp(t)
	a.upd.found, a.upd.status = &foundUpdate{Version: "9.9.9"}, updateReady
	for _, found := range []*foundUpdate{nil, {Version: "9.9.9"}, {Version: "10.0.0"}} {
		osUpdate.check = func(context.Context) (*foundUpdate, error) { return found, nil }
		if err := a.checkUpdate(); err != nil {
			t.Fatal(err)
		}
		if v := a.updateView(); v == nil || v.Status != updateReady || v.Version != "9.9.9" {
			t.Fatalf("after %+v: view = %+v", found, v)
		}
	}
}

// TestCheckKeepsNotes: what the new version changes can be read before it
// is installed.
func TestCheckKeepsNotes(t *testing.T) {
	fakeUpdates(t)
	a := updateApp(t)
	date := time.Date(2026, 11, 14, 8, 0, 0, 0, time.UTC)
	osUpdate.check = func(context.Context) (*foundUpdate, error) {
		return &foundUpdate{Version: "9.9.9", Notes: "- one\n- two", Date: date}, nil
	}
	if err := a.checkUpdate(); err != nil {
		t.Fatal(err)
	}
	if v := a.updateView(); v == nil || v.Notes != "- one\n- two" || !v.Date.Equal(date) {
		t.Fatalf("view = %+v", v)
	}
}

func TestUpdateFailureNeverRelaunches(t *testing.T) {
	relaunched := fakeUpdates(t)
	a := updateApp(t)
	offer(a, func(context.Context, func(int64, int64)) error { return errors.New("bad signature") })
	a.startUpdate()
	waitDone(t, a)
	if v := a.updateView(); v.Status != updateFailed || v.Error != "bad signature" {
		t.Fatalf("view = %+v", v)
	}
	select {
	case <-relaunched:
		t.Fatal("relaunched after a failure")
	default:
	}
	if exists(filepath.Join(a.dataDir, updateMarker)) {
		t.Error("marker written after a failure")
	}
}

func TestCancelGoesBackToOffer(t *testing.T) {
	relaunched := fakeUpdates(t)
	a := updateApp(t)
	started := make(chan struct{})
	offer(a, func(ctx context.Context, _ func(int64, int64)) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	})
	a.startUpdate()
	<-started
	a.cancelUpdate()
	waitDone(t, a)
	if v := a.updateView(); v.Status != updateAvailable {
		t.Fatalf("view = %+v", v)
	}
	select {
	case <-relaunched:
		t.Fatal("relaunched after a cancel")
	default:
	}
}

// TestRestartWaitsForChanges: no restart in the middle of a settings change.
func TestRestartWaitsForChanges(t *testing.T) {
	relaunched := fakeUpdates(t)
	a := updateApp(t)
	a.setMu.Lock()
	go a.restartForUpdate(context.Background())
	select {
	case <-relaunched:
		t.Fatal("restarted during a change")
	case <-time.After(100 * time.Millisecond):
	}
	a.setMu.Unlock()
	select {
	case <-relaunched:
	case <-time.After(5 * time.Second):
		t.Fatal("never restarted")
	}
}

// TestRestartNotHeldForever: an action that never ends costs the limit.
func TestRestartNotHeldForever(t *testing.T) {
	relaunched := fakeUpdates(t)
	updateSettle = 50 * time.Millisecond
	a := updateApp(t)
	a.pending["stuck"] = true
	a.restartForUpdate(context.Background())
	select {
	case <-relaunched:
	default:
		t.Fatal("did not restart")
	}
}

func TestNoRestartOnceQuitting(t *testing.T) {
	relaunched := fakeUpdates(t)
	a := updateApp(t)
	a.quitting = true
	a.restartForUpdate(context.Background())
	select {
	case <-relaunched:
		t.Fatal("relaunched while quitting")
	default:
	}
}

func TestQuitEndsDownload(t *testing.T) {
	fakeUpdates(t)
	a := updateApp(t)
	offer(a, func(ctx context.Context, _ func(int64, int64)) error {
		<-ctx.Done()
		return ctx.Err()
	})
	a.startUpdate()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	a.quitUpdate(ctx)
	if ctx.Err() != nil {
		t.Fatal("quit waited out its limit")
	}
}

func TestUpdateOutcome(t *testing.T) {
	a := updateApp(t)
	a.loadUpdateOutcome("1.0.0")
	if i := a.updateInfo(); i.Just != nil || i.From != "" {
		t.Fatalf("no marker: %+v", i)
	}
	if err := a.writeUpdateMarker(updateRestart{From: "1.0.0", To: "2.0.0"}); err != nil {
		t.Fatal(err)
	}
	a.loadUpdateOutcome("2.0.0")
	if i := a.updateInfo(); i.Just == nil || !i.Just.OK || i.Just.From != "1.0.0" || i.From != "1.0.0" {
		t.Fatalf("updated: %+v", i)
	}
	// The next launch says nothing, and still knows the version before.
	a.loadUpdateOutcome("2.0.0")
	if i := a.updateInfo(); i.Just != nil || i.From != "1.0.0" {
		t.Fatalf("relaunched: %+v", i)
	}
	// Installed by hand since: the version before is no longer known.
	a.loadUpdateOutcome("3.0.0")
	if i := a.updateInfo(); i.From != "" {
		t.Fatalf("by hand: %+v", i)
	}
}

func TestUpdateDidNotHappen(t *testing.T) {
	a := updateApp(t)
	if err := a.writeUpdateMarker(updateRestart{From: "1.0.0", To: "2.0.0"}); err != nil {
		t.Fatal(err)
	}
	a.loadUpdateOutcome("1.0.0")
	if i := a.updateInfo(); i.Just == nil || i.Just.OK || i.From != "" {
		t.Fatalf("%+v", i)
	}
	a.dismissUpdated()
	if i := a.updateInfo(); i.Just != nil {
		t.Fatalf("dismissed: %+v", i)
	}
}

func TestUpdateOutcomeSurvivesGarbage(t *testing.T) {
	a := updateApp(t)
	path := filepath.Join(a.dataDir, updateMarker)
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.loadUpdateOutcome("1.0.0")
	if i := a.updateInfo(); i.Just != nil {
		t.Fatalf("%+v", i)
	}
	if exists(path) {
		t.Error("marker left behind")
	}
}

func TestCheckNowSaysLatest(t *testing.T) {
	fakeUpdates(t)
	a := updateApp(t)
	osUpdate.check = func(context.Context) (*foundUpdate, error) { return nil, nil }
	if err := a.checkUpdateNow(); err != nil {
		t.Fatal(err)
	}
	if i := a.updateInfo(); !i.Latest || i.Checking {
		t.Fatalf("%+v", i)
	}
	osUpdate.check = func(context.Context) (*foundUpdate, error) { return nil, errors.New("offline") }
	if err := a.checkUpdateNow(); err == nil {
		t.Fatal("no error")
	}
	if i := a.updateInfo(); i.Latest || i.Checking {
		t.Fatalf("failed check: %+v", i)
	}
}

const testChangelog = `# Title

intro

## Unreleased

- not yet

## [0.3.0] - 2026-12-01

- three

## [0.2.0] - 2026-11-09

- two a
- two b

## 0.1.0

- one
`

// TestParseChangelog: each version keeps the Markdown of its section, as
// mygo build gives a release's notes, from a checkout with CRLF too.
func TestParseChangelog(t *testing.T) {
	all := parseChangelog(testChangelog)
	if len(all) != 3 || all[0].Version != "0.3.0" || all[0].Date != "2026-12-01" || all[1].Notes != "- two a\n- two b" || all[2].Version != "0.1.0" || all[2].Date != "" {
		t.Fatalf("%+v", all)
	}
	if crlf := parseChangelog(strings.ReplaceAll(testChangelog, "\n", "\r\n")); !slices.Equal(crlf, all) {
		t.Errorf("with CRLF: %+v", crlf)
	}
	for _, c := range []struct {
		from string
		want int
	}{{"0.2.0", 2}, {"0.3.0", 1}, {"", 3}, {"9.9.9", 3}} {
		if got := len(changelogSince(all, c.from)); got != c.want {
			t.Errorf("since %q: %d", c.from, got)
		}
	}
}

// TestChangelogHasThisVersion: every version says what it changed, and the
// section is what a signed build takes the update's notes from.
func TestChangelogHasThisVersion(t *testing.T) {
	b, err := os.ReadFile("mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		t.Fatal(err)
	}
	for _, e := range parseChangelog(changelogText) {
		if e.Version == cfg.Version && e.Notes != "" {
			return
		}
	}
	t.Errorf("CHANGELOG.md has no section for %s", cfg.Version)
}

// TestUpdateWaitsForGTK: on a Linux whose GTK is older than the update
// needs, starting the update installs nothing and says why; it installs
// once the system has it.
func TestUpdateWaitsForGTK(t *testing.T) {
	fakeUpdates(t)
	saved := updateBlocked
	t.Cleanup(func() { updateBlocked = saved })
	have := gtkFound{minor: 8, micro: 3, gtk4: true, gtk3: true}
	updateBlocked = func() string { return gtkTooOld(have) }
	a := updateApp(t)
	installed := 0
	offer(a, func(context.Context, func(int64, int64)) error { installed++; return nil })
	a.startUpdate()
	v := a.updateView()
	if installed != 0 || v == nil || v.Status != updateFailed || !strings.Contains(v.Error, "4.14") || !strings.Contains(v.Error, "4.8.3") {
		t.Fatalf("GTK 4.8.3: installed %d times, view %+v", installed, v)
	}
	if a.upd.done != nil {
		t.Fatal("GTK 4.8.3: a download started")
	}
	have = gtkFound{minor: 14, micro: 2, gtk4: true}
	a.startUpdate()
	waitDone(t, a)
	if v := a.updateView(); installed != 1 || v == nil || v.Status != updateReady {
		t.Fatalf("GTK 4.14.2: installed %d times, view %+v", installed, v)
	}
}

// TestGTKInstalled: the version is read off the libraries' names, the
// newest of them, and a system without GTK 4 in the usual places is
// blocked only where GTK 3 is there to show they are the usual places.
func TestGTKInstalled(t *testing.T) {
	lib := func(names ...string) []string {
		dir := t.TempDir()
		for _, n := range names {
			if err := os.WriteFile(filepath.Join(dir, n), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return []string{filepath.Join(dir, "none"), dir}
	}
	for _, c := range []struct {
		files   []string
		want    gtkFound
		blocked bool
	}{
		{[]string{"libgtk-4.so", "libgtk-4.so.1", "libgtk-4.so.1.2400.1", "libgtk-3.so.0.2420.32"}, gtkFound{24, 1, true, true}, false},
		{[]string{"libgtk-4.so.1.1400.2"}, gtkFound{14, 2, true, false}, false},
		{[]string{"libgtk-4.so.1.800.3", "libgtk-3.so.0"}, gtkFound{8, 3, true, true}, true},
		{[]string{"libgtk-4.so.1.600.9", "libgtk-4.so.1.1200.1"}, gtkFound{12, 1, true, false}, true},
		{[]string{"libgtk-3.so.0.2409.32"}, gtkFound{gtk3: true}, true},
		{nil, gtkFound{}, false},
	} {
		got := gtkInstalled(lib(c.files...))
		if got != c.want {
			t.Errorf("%q: %+v, want %+v", c.files, got, c.want)
		}
		if why := gtkTooOld(got); (why != "") != c.blocked {
			t.Errorf("%q: blocked %q, want blocked %v", c.files, why, c.blocked)
		}
	}
}
