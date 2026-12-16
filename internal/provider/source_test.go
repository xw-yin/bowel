package provider

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// TestSetSource: a subscription pointed at a new address keeps its id,
// name, hidden nodes, auto-update and whether it is enabled, so what
// refers to it by id still does; its content and usage come from the new
// address. An address that doesn't download, isn't nodes or isn't vetted
// leaves the subscription as it was, old address and file included.
func TestSetSource(t *testing.T) {
	const oldBody = "proxies:\n  - {name: a, type: direct}\n  - {name: b, type: direct}\n"
	const newBody = "proxies:\n  - {name: a, type: direct}\n  - {name: c, type: direct}\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/old":
			w.Header().Set("Subscription-Userinfo", "upload=1; download=2; total=10; expire=1798732800")
			_, _ = w.Write([]byte(oldBody))
		case "/new", "/vetted":
			w.Header().Set("Subscription-Userinfo", "upload=0; download=5; total=100")
			_, _ = w.Write([]byte(newBody))
		case "/html":
			_, _ = w.Write([]byte("<html>error</html>"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx, client := context.Background(), srv.Client()
	p, err := s.Add(ctx, client, srv.URL+"/old?token=a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Rename(p.ID, "我的机场"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Hide(p.ID, "b", true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetAutoUpdateMinutes(p.ID, 30); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetEnabled(p.ID, false); err != nil {
		t.Fatal(err)
	}
	before, _ := s.Get(p.ID)
	s.Vet = func(id string, data []byte) error {
		if id != p.ID {
			t.Errorf("vetted as %q", id)
		}
		if strings.Contains(string(data), "name: c") && vetFails {
			return errors.New("the core refuses it")
		}
		return nil
	}

	// Addresses that won't do: the subscription stays as it was.
	for _, bad := range []struct{ name, src string }{
		{"not found", srv.URL + "/missing"},
		{"not nodes", srv.URL + "/html"},
		{"not a link", "vmess://eyJhZGQiOiIxLjIuMy40In0="},
		{"empty", "  "},
		{"vet", srv.URL + "/vetted"},
	} {
		vetFails = bad.name == "vet"
		if _, err := s.SetSource(ctx, client, p.ID, bad.src); err == nil {
			t.Errorf("%s: no error", bad.name)
		}
		got, _ := s.Get(p.ID)
		if !samePlace(got, before) || got.Source != before.Source || got.Error != "" || got.Usage.Total != 10 {
			t.Errorf("%s: changed to %+v", bad.name, got)
		}
		if b, _ := s.Content(p.ID); string(b) != oldBody {
			t.Errorf("%s: content %q", bad.name, b)
		}
	}
	vetFails = false

	got, err := s.SetSource(ctx, client, p.ID, "  "+srv.URL+"/new?token=b ")
	if err != nil {
		t.Fatal(err)
	}
	if !samePlace(got, before) || got.Source != srv.URL+"/new?token=b" || got.Usage == nil || got.Usage.Total != 100 || got.Error != "" {
		t.Fatalf("set to %+v", got)
	}
	if b, _ := s.Content(p.ID); string(b) != newBody {
		t.Fatalf("content %q", b)
	}
	if n := len(s.List()); n != 1 {
		t.Fatalf("%d providers, want the one", n)
	}
	s2, _ := Open(dir)
	if again, ok := s2.Get(p.ID); !ok || again.Source != got.Source || !samePlace(again, before) {
		t.Fatalf("not saved: %+v", again)
	}

	// Only a subscription has an address to change.
	l, err := s.Add(ctx, client, "trojan://pw@h:443#a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetSource(ctx, client, l.ID, srv.URL+"/new"); err == nil {
		t.Errorf("a node link took an address")
	}
	if _, err := s.SetSource(ctx, client, "nope", srv.URL+"/new"); err == nil {
		t.Errorf("no error for a provider that isn't there")
	}
}

// vetFails makes TestSetSource's Vet refuse the new content.
var vetFails bool

// samePlace is whether a and b are the same provider to everything that
// refers to it or that the user set: its id, name, hidden nodes,
// auto-update and whether it is on.
func samePlace(a, b Provider) bool {
	return a.ID == b.ID && a.Name == b.Name && slices.Equal(a.Hidden, b.Hidden) &&
		a.AutoUpdateMinutes == b.AutoUpdateMinutes && a.AutoUpdate == b.AutoUpdate && a.Enabled == b.Enabled && a.Kind == b.Kind
}
