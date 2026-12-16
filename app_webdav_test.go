package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/oboo/moho/internal/backup"
	"github.com/oboo/moho/internal/settings"
)

func TestValidateWebdavURL(t *testing.T) {
	ok := []string{
		"https://dav.jianguoyun.com/dav",
		"https://dav.example.com",
		"http://127.0.0.1:8080/dav", // loopback may be plain
		"http://localhost/dav",
	}
	for _, u := range ok {
		if err := validateWebdavURL(u); err != nil {
			t.Errorf("validateWebdavURL(%q) = %v, want nil", u, err)
		}
	}
	bad := []string{
		"http://dav.example.com/dav", // plain http to a remote host
		"http://127.example.com/dav", // a name starting with 127. is not loopback
		"ftp://dav.example.com",
		"dav.example.com", // no scheme -> no host
		"",
	}
	for _, u := range bad {
		if err := validateWebdavURL(u); err == nil {
			t.Errorf("validateWebdavURL(%q) = nil, want an error", u)
		}
	}
}

// TestWebdavPutGet checks the requests against a tiny in-memory server:
// MKCOL succeeds, a PUT is readable back with GET, and a missing file is an
// error.
func TestWebdavPutGet(t *testing.T) {
	var mu sync.Mutex
	files := map[string][]byte{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.URL.Path, "/")
		switch r.Method {
		case "MKCOL":
			w.WriteHeader(http.StatusCreated)
		case http.MethodPut:
			b, _ := io.ReadAll(r.Body)
			mu.Lock()
			files[key] = b
			mu.Unlock()
			w.WriteHeader(http.StatusCreated)
		case http.MethodGet:
			mu.Lock()
			d, ok := files[key]
			mu.Unlock()
			if !ok {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write(d)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	cl := srv.Client()
	c := webdavConfig{URL: srv.URL, Dir: "bowel"}
	payload := []byte("hello backup")
	if err := webdavPut(cl, c, "x.bowel", payload); err != nil {
		t.Fatalf("put: %v", err)
	}
	got, err := webdavGet(cl, c, "x.bowel")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if string(got) != string(payload) {
		t.Fatalf("roundtrip got %q", got)
	}
	if _, err := webdavGet(cl, c, "missing.bowel"); err == nil {
		t.Fatal("getting a missing file should fail")
	}
}

// TestWebdavRedirectNotFollowed checks the production client policy: a 3xx
// on PUT is not followed, so the redirect target gets no request and the
// upload fails.
func TestWebdavRedirectNotFollowed(t *testing.T) {
	var targetHits int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&targetHits, 1)
		w.WriteHeader(http.StatusCreated)
	}))
	defer target.Close()
	var putHits int32
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "MKCOL" {
			w.WriteHeader(http.StatusCreated)
			return
		}
		if r.Method == http.MethodPut {
			atomic.AddInt32(&putHits, 1)
		}
		w.Header().Set("Location", target.URL+"/elsewhere")
		w.WriteHeader(http.StatusFound) // 302
	}))
	defer redirector.Close()

	app := &App{} // a.http is nil -> DefaultTransport, but the no-redirect policy is ours
	if err := webdavPut(app.davClient(), webdavConfig{URL: redirector.URL, Dir: "bowel"}, "x.bowel", []byte("data")); err == nil {
		t.Fatal("a redirect on PUT should be an error")
	}
	if n := atomic.LoadInt32(&putHits); n != 1 {
		t.Fatalf("redirector received %d PUTs, want 1 (the upload must actually be attempted)", n)
	}
	if n := atomic.LoadInt32(&targetHits); n != 0 {
		t.Fatalf("redirect target received %d requests, want 0", n)
	}
}

// fakeDAV is an in-memory WebDAV folder: MKCOL, PUT, GET, PROPFIND (depth
// 1) and DELETE, with DELETE failing when failDelete is set.
type fakeDAV struct {
	mu         sync.Mutex
	files      map[string][]byte
	deletes    []string
	failDelete bool
}

func (f *fakeDAV) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	name := strings.TrimPrefix(r.URL.Path, "/bowel/")
	switch r.Method {
	case "MKCOL":
		w.WriteHeader(http.StatusCreated)
	case http.MethodPut:
		b, _ := io.ReadAll(r.Body)
		f.files[name] = b
		w.WriteHeader(http.StatusCreated)
	case http.MethodGet:
		d, ok := f.files[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(d)
	case "PROPFIND":
		var b strings.Builder
		b.WriteString(`<?xml version="1.0"?><multistatus xmlns="DAV:">`)
		b.WriteString(`<response><href>/bowel/</href><propstat><prop><resourcetype><collection/></resourcetype></prop></propstat></response>`)
		for n := range f.files {
			b.WriteString(`<response><href>/bowel/` + n + `</href><propstat><prop><resourcetype/></prop></propstat></response>`)
		}
		b.WriteString(`</multistatus>`)
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = io.WriteString(w, b.String())
	case http.MethodDelete:
		f.deletes = append(f.deletes, name)
		if f.failDelete {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		delete(f.files, name)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// TestWebdavBackupKeepsNewest: after a backup, only the newest timestamped
// copies stay, as many as the user chose (20 when they have not, 0 for all);
// latest.bowel and every file not named as ours are left alone, and a server
// that refuses to delete does not fail the backup.
func TestWebdavBackupKeepsNewest(t *testing.T) {
	stamp := func(day int) string { return fmt.Sprintf("bowel-202401%02d-000000.000000000.bowel", day) }
	tests := []struct {
		name       string
		keep       *int
		old        int // timestamped copies already there, oldest first
		failDelete bool
		wantGone   []string
	}{
		{name: "unset keeps 20", keep: nil, old: 21, wantGone: []string{stamp(1), stamp(2)}},
		{name: "keeps what was chosen", keep: intPtr(2), old: 3, wantGone: []string{stamp(1), stamp(2)}},
		{name: "0 keeps all", keep: intPtr(0), old: 21},
		{name: "a refused delete is no failed backup", keep: intPtr(1), old: 2, failDelete: true},
	}
	others := []string{webdavLatest, "notes.txt", "bowel-mine.bowel", "bowel-20240101.bowel"}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, _ := backupApp(t)
			dav := &fakeDAV{files: map[string][]byte{}, failDelete: tt.failDelete}
			for _, n := range others {
				dav.files[n] = []byte("not a backup")
			}
			var before []string
			for d := 1; d <= tt.old; d++ {
				dav.files[stamp(d)] = []byte("old")
				before = append(before, stamp(d))
			}
			srv := httptest.NewServer(dav)
			defer srv.Close()
			if err := a.saveWebDAV(webdavConfig{URL: srv.URL, Dir: "bowel", KeepBackups: tt.keep}); err != nil {
				t.Fatal(err)
			}
			if _, err := a.webdavBackup(); err != nil {
				t.Fatalf("backup: %v", err)
			}
			for _, n := range others {
				if n != webdavLatest && slices.Contains(dav.deletes, n) {
					t.Errorf("deleted %s, which is not one of our timestamped copies", n)
				}
			}
			if slices.Contains(dav.deletes, webdavLatest) {
				t.Error("deleted latest.bowel")
			}
			var gone []string
			for _, n := range before {
				if _, ok := dav.files[n]; !ok {
					gone = append(gone, n)
				}
			}
			if !slices.Equal(gone, tt.wantGone) {
				t.Fatalf("gone %v, want %v", gone, tt.wantGone)
			}
			if tt.failDelete && len(dav.deletes) != 2 {
				t.Fatalf("tried to delete %v, want the 2 oldest", dav.deletes)
			}
		})
	}
}

// TestWebdavKeepBackupsBeforeSetup: a limit set from MCP or the CLI before
// any server is saved is there for the window to show, so saving the server
// does not reset it.
func TestWebdavKeepBackupsBeforeSetup(t *testing.T) {
	a, _ := backupApp(t)
	if err := a.updateSettings(func(st *settings.Settings) { st.WebDAVKeepBackups = intPtr(5) }); err != nil {
		t.Fatal(err)
	}
	if k := a.webdavConfig().KeepBackups; k == nil || *k != 5 {
		t.Fatalf("before a server is saved: %v, want 5", k)
	}
}

func intPtr(n int) *int { return &n }

// TestBackupEncodeDecodeSealed checks that a bundle sealed with a password
// is sealed on disk and reads back with the same password only.
func TestBackupEncodeDecodeSealed(t *testing.T) {
	b := backup.Bundle{
		Manifest: backup.Manifest{Version: "test", OS: "windows", CreatedAt: time.Now().UTC()},
		Settings: []byte(`{"language":"zh"}`),
	}
	data, err := backup.Encode(b, "pw")
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if !backup.Sealed(data) {
		t.Fatal("a password should seal the file")
	}
	if _, err := backup.Decode(data, ""); err != backup.ErrNeedPassword {
		t.Fatalf("decode without password = %v, want ErrNeedPassword", err)
	}
	if _, err := backup.Decode(data, "wrong"); err != backup.ErrWrongPassword {
		t.Fatalf("decode wrong password = %v, want ErrWrongPassword", err)
	}
	rb, err := backup.Decode(data, "pw")
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if string(rb.Settings) != `{"language":"zh"}` {
		t.Fatalf("settings roundtrip = %q", rb.Settings)
	}
}
