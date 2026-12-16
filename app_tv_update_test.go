package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestTVDownloadNeverInstallsPartialAPK(t *testing.T) {
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); _, _ = w.Write([]byte("apk")) }))
	defer s.Close()
	path := filepath.Join(t.TempDir(), "update.apk")
	up := apkUpdate{URL: s.URL, Size: 4}
	run := func() error { return downloadTVAPK(context.Background(), s.Client(), up, path, func(int64, int64) {}) }
	if run() == nil {
		t.Fatal("short APK accepted")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("partial published", err)
	}
	up.Size = 3
	if err := run(); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "apk" {
		t.Fatal(string(b), err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := downloadTVAPK(ctx, s.Client(), up, path, func(int64, int64) {}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatal(calls.Load())
	}
}

func TestTVUpdateRemoteReplay(t *testing.T) {
	fakeUpdates(t)
	a := updateApp(t)
	var requests atomic.Int32
	var confirms int
	started, release := make(chan struct{}), make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			close(started)
			<-release
		}
		_, _ = w.Write([]byte("fixture"))
	}))
	defer s.Close()
	up := apkUpdate{Version: "9.9.9", Arch: "armv7", Size: 7, URL: s.URL}
	original := installTVAPK
	defer func() { installTVAPK = original }()
	installTVAPK = func(path string) error {
		if b, err := os.ReadFile(path); err != nil || string(b) != "fixture" {
			t.Fatalf("archive %q err %v", b, err)
		}
		confirms++
		return errors.New("permission required")
	}
	a.upd.found, a.upd.status = a.tvAPKUpdate(up), updateAvailable
	a.startUpdate()
	<-started
	a.startUpdate()
	close(release)
	waitDone(t, a)
	if v := a.updateView(); v.Status != updateAPKReady || confirms != 0 || exists(filepath.Join(a.dataDir, updateMarker)) {
		t.Fatal(v, confirms)
	}
	a.confirmAPKUpdate()
	if v := a.updateView(); v.Status != updateAPKReady || v.Error != "permission required" {
		t.Fatal(v)
	}
	// Simulate a restart while Android shows permission settings. A new check
	// discovers the same release; OK must not fetch the complete file again.
	b := updateApp(t)
	b.dataDir = a.dataDir
	b.upd.found, b.upd.status = b.tvAPKUpdate(up), updateAvailable
	b.startUpdate()
	waitDone(t, b)
	if requests.Load() != 1 || b.updateView().Status != updateAPKReady {
		t.Fatal(requests.Load(), b.updateView())
	}
	// Opening the installer is no proof of an install: after Back, a periodic
	// check and a second OK open the same APK, with no new download.
	var opened []string
	installTVAPK = func(path string) error { opened = append(opened, path); return nil }
	b.confirmAPKUpdate()
	osUpdate.check = func(context.Context) (*foundUpdate, error) { return nil, nil }
	if err := b.checkUpdate(); err != nil {
		t.Fatal(err)
	}
	b.confirmAPKUpdate()
	if len(opened) != 2 || opened[0] != opened[1] || !exists(opened[0]) || requests.Load() != 1 || exists(filepath.Join(b.dataDir, updateMarker)) {
		t.Fatalf("installer opened %v, downloads %d", opened, requests.Load())
	}
	installTVAPK = func(string) error { return errInvalidAPK }
	b.confirmAPKUpdate()
	if b.updateView().Status != updateFailed {
		t.Fatal(b.updateView())
	}
	b.startUpdate()
	waitDone(t, b)
	if requests.Load() != 2 || b.updateView().Status != updateAPKReady {
		t.Fatal(requests.Load(), b.updateView())
	}
}

// Cancel after bytes reach disk; neither permission UI nor a process restart
// may see that partial download as ready to install.
func TestCancelTVDownload(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("first chunk"))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer s.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	path := filepath.Join(t.TempDir(), "update.apk")
	err := downloadTVAPK(ctx, s.Client(), apkUpdate{URL: s.URL}, path, func(done, total int64) {
		if done > 0 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || exists(path) || exists(path+".part") {
		t.Fatal("cancel left a file or wrong status", err)
	}
}
