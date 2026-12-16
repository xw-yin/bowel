package mihomo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Issue 594: a LogStream asks for info whatever the user's level, the
// least the app can take, and for debug at debug; a change of the level
// it asks for opens the stream again at once, and no other change does.
func TestLogStream(t *testing.T) {
	streams := make(chan string, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		streams <- r.URL.Query().Get("level")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer srv.Close()
	next := func() string {
		t.Helper()
		select {
		case lv := <-streams:
			return lv
		case <-time.After(3 * time.Second):
			t.Fatal("no stream")
		}
		return ""
	}
	none := func(why string) {
		t.Helper()
		select {
		case lv := <-streams:
			t.Fatalf("%s: stream at %q", why, lv)
		case <-time.After(200 * time.Millisecond):
		}
	}

	var s LogStream
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx, NewTCP(strings.TrimPrefix(srv.URL, "http://"), ""), func(Log) {}); close(done) }()
	defer func() { cancel(); <-done }()

	if lv := next(); lv != "info" {
		t.Fatalf("the zero LogStream streams %q", lv)
	}
	s.SetLevel("silent")
	none("silent")
	s.SetLevel("debug")
	if lv := next(); lv != "debug" {
		t.Fatalf("debug streams %q", lv)
	}
	s.SetLevel("debug")
	none("debug again")
	s.SetLevel("error")
	if lv := next(); lv != "info" {
		t.Fatalf("error streams %q", lv)
	}
}
