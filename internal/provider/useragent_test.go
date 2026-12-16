package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"testing"
)

// Providers read the core's version from the User-Agent and answer a
// client without one, or below 1.19, with a single node that says to
// upgrade instead of the subscription's nodes (#519).
func TestSubscriptionUsesConfiguredUserAgent(t *testing.T) {
	const want = "FlClash/v0.9.5 clash-verge Platform/android"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.UserAgent(); got != want {
			http.Error(w, "wrong user agent", http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte("proxies:\n  - {name: a, type: ss, server: a.example, port: 1}\n"))
	}))
	defer srv.Close()
	s, _ := Open(t.TempDir())
	s.SetUserAgent(want)
	if _, err := s.Add(context.Background(), srv.Client(), srv.URL); err != nil {
		t.Fatal(err)
	}
}

func TestSubscriptionSaysTheCoreVersion(t *testing.T) {
	version := regexp.MustCompile(`(?i)clash\.meta/v?(\d+)\.(\d+)\.(\d+)`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		major, minor := 0, 0
		if m := version.FindStringSubmatch(r.UserAgent()); m != nil {
			major, _ = strconv.Atoi(m[1])
			minor, _ = strconv.Atoi(m[2])
		}
		if major < 1 || major == 1 && minor < 19 {
			_, _ = w.Write([]byte("proxies:\n  - {name: 客户端版本过低, type: ss, server: old.example, port: 1}\n"))
			return
		}
		_, _ = w.Write([]byte("proxies:\n  - {name: a, type: ss, server: a.example, port: 1}\n"))
	}))
	defer srv.Close()
	s, _ := Open(t.TempDir())
	p, err := s.Add(context.Background(), srv.Client(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Names(p.ID); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("names = %v, want the subscription's nodes", got)
	}
}
