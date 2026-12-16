package provider

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDetect(t *testing.T) {
	for in, want := range map[string]Kind{
		"https://sub.example.com/api/v1/client/subscribe?token=x": Subscription,
		"  http://a.example/s  ":                                  Subscription,
		"vmess://eyJhZGQiOiIxLjIuMy40In0=":                        Link,
		"trojan://pw@h:443#a\nss://YWVz@h:1#b":                    Link,
		"hysteria2://pw@h:443?sni=x#LA":                           Link,
		"proxies:\n  - {name: a, type: direct}":                   File,
		"proxy-providers:\n  a: {type: inline, payload: []}":      File,
	} {
		got, err := Detect(in)
		if err != nil || got != want {
			t.Errorf("Detect(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "hello", "ftp://x"} {
		if _, err := Detect(in); err == nil {
			t.Errorf("Detect(%q) should fail", in)
		}
	}
}

func TestLooksLikeNodes(t *testing.T) {
	b64 := base64.StdEncoding.EncodeToString([]byte("trojan://pw@h:443#a\nss://x@h:1#b"))
	for _, ok := range []string{"proxies:\n - {name: a, type: direct}", "proxy-providers:\n  a: {type: inline, payload: [{name: a, type: direct}]}\nproxy-groups:\n  - {name: G, type: select, use: [a]}", "vmess://abc", b64} {
		if err := looksLikeNodes([]byte(ok)); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "<!DOCTYPE html><html>", "just text"} {
		if err := looksLikeNodes([]byte(bad)); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

func TestSubscriptionLifecycle(t *testing.T) {
	body := "proxies:\n  - {name: a, type: direct}\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("no User-Agent")
		}
		w.Header().Set("Subscription-Userinfo", "upload=1; download=2; total=10; expire=1798732800")
		w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''%E6%9C%8D%E5%8A%A1%E5%95%86%20A")
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.Add(context.Background(), srv.Client(), srv.URL+"/sub?token=secret")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "服务商 A" || p.Kind != Subscription || p.Usage == nil || p.Usage.Total != 10 || !p.Enabled || p.AutoUpdate != 12 {
		t.Fatalf("added %+v", p)
	}
	if b, _ := os.ReadFile(s.Path(p.ID)); string(b) != body {
		t.Fatalf("content %q", b)
	}
	body = "<html>error</html>"
	if _, err := s.Update(context.Background(), srv.Client(), p.ID); err == nil {
		t.Fatal("update with an error page should fail")
	}
	if got, _ := s.Get(p.ID); got.Error == "" {
		t.Fatal("error not recorded")
	}
	// The old content survives a failed update.
	if b, _ := os.ReadFile(s.Path(p.ID)); string(b) == body {
		t.Fatal("content replaced by the error page")
	}
	s2, _ := Open(dir)
	if len(s2.List()) != 1 {
		t.Fatal("index not persisted")
	}
	if err := s.Delete(p.ID); err != nil || len(s.List()) != 0 {
		t.Fatal("delete")
	}
}

// TestUpdateReplacesTheFile: an update writes the new content beside the
// old file and swaps it in, so the old file is never truncated or written
// over in place. A reader that has the old file, or a crash halfway
// through the write, still finds all of the old content.
func TestUpdateReplacesTheFile(t *testing.T) {
	old, body := "proxies:\n  - {name: a, type: direct}\n", "proxies:\n  - {name: a, type: direct}\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.Add(context.Background(), srv.Client(), srv.URL+"/sub")
	if err != nil {
		t.Fatal(err)
	}
	// A second name for the old file stands for a reader that has it.
	held := filepath.Join(t.TempDir(), "held")
	if err := os.Link(s.Path(p.ID), held); err != nil {
		t.Fatal(err)
	}
	body = "proxies:\n  - {name: b, type: direct}\n"
	if _, err := s.Update(context.Background(), srv.Client(), p.ID); err != nil {
		t.Fatal(err)
	}
	if b, _ := s.Content(p.ID); string(b) != body {
		t.Fatalf("content %q", b)
	}
	if b, _ := os.ReadFile(held); string(b) != old {
		t.Fatalf("the old file was written over in place: %q", b)
	}
	if _, err := os.Stat(s.Path(p.ID) + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("the temporary file stayed: %v", err)
	}
}

func TestLinkName(t *testing.T) {
	if got := linkName("trojan://pw@h:443#%E6%B4%9B%E6%9D%89%E7%9F%B6"); got != "洛杉矶" {
		t.Errorf("got %q", got)
	}
	if got := linkName("vless://x@h:1\nss://y@h:2"); got != "vless 节点 等 2 个节点" {
		t.Errorf("got %q", got)
	}
}

func TestFromQR(t *testing.T) {
	sub := "https://sub.example.com/s?token=x"
	for _, c := range []struct {
		in   []string
		want string
	}{
		{[]string{sub}, sub},
		{[]string{"clash://install-config?url=" + url.QueryEscape(sub) + "&name=x"}, sub},
		{[]string{"sub://" + base64.StdEncoding.EncodeToString([]byte(sub)) + "#name"}, sub},
		{[]string{"trojan://a@h:1#A", "ss://b@h:2#B", "trojan://a@h:1#A"}, "trojan://a@h:1#A\nss://b@h:2#B"},
		{[]string{sub, "vmess://abc"}, "vmess://abc"},
	} {
		got, err := FromQR(c.in)
		if err != nil || got != c.want {
			t.Errorf("FromQR(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
	if _, err := FromQR([]string{"WIFI:S:home;T:WPA;P:pw;;"}); err == nil {
		t.Error("a Wi-Fi code should not be taken")
	}
}

func TestShare(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	links := "trojan://a@h:1#A\nss://b@h:2#B"
	p, err := s.Add(context.Background(), http.DefaultClient, links)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.Share(p.ID); err != nil || got != links {
		t.Errorf("Share = %q, %v", got, err)
	}
	f, _ := s.Add(context.Background(), http.DefaultClient, "proxies:\n  - {name: a, type: direct}")
	if _, err := s.Share(f.ID); err == nil {
		t.Error("a file has nothing to share")
	}
}

func TestReloadLocalFile(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "store"))
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "nodes.yaml")
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	content := func(id string) string {
		t.Helper()
		b, err := s.Content(id)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	write(src, "proxies:\n  - {name: A, type: direct}\n")
	p, err := s.AddFile(src)
	if err != nil {
		t.Fatal(err)
	}
	const two = "proxies:\n  - {name: A, type: direct}\n  - {name: B, type: direct}\n"
	write(src, two)
	if p, err = s.Reload(p.ID, ""); err != nil || content(p.ID) != two || p.Error != "" {
		t.Fatalf("reload: %v, %+v", err, p)
	}

	write(src, "<html>not nodes</html>")
	if p, err = s.Reload(p.ID, ""); err == nil || p.Error == "" || content(p.ID) != two {
		t.Errorf("bad content: %v, %+v", err, p)
	}
	write(src, "proxies:\n  - {name: C, type: direct}\n")
	s.Vet = func(string, []byte) error { return errors.New("no") }
	if _, err = s.Reload(p.ID, ""); err == nil || content(p.ID) != two {
		t.Errorf("vetoed: %v", err)
	}
	s.Vet = nil

	// Another file, chosen again: it is the one remembered from then on.
	other := filepath.Join(dir, "other.yaml")
	write(other, "proxies:\n  - {name: D, type: direct}\n")
	if p, err = s.Reload(p.ID, other); err != nil || p.Source != other || !strings.Contains(content(p.ID), "name: D") {
		t.Errorf("another file: %v, %+v", err, p)
	}

	// Without a file to go back to there is nothing to read.
	if _, err := s.update(p.ID, func(p *Provider) { p.Source = "" }); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Reload(p.ID, ""); err == nil {
		t.Error("read a file nobody named")
	}
	link, err := s.Add(context.Background(), nil, "trojan://x@h:1#n")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Reload(link.ID, src); err != nil || strings.Contains(content(link.ID), "proxies") {
		t.Errorf("links were replaced: %v", err)
	}
}

// A config with nothing to give nodes is refused in so many words (issue
// #101: a template added with its subscriptions still commented out); one
// whose nodes are its own subscriptions' is a config, but not a node file.
func TestConfigWithoutNodes(t *testing.T) {
	template, err := os.ReadFile(filepath.Join("..", "..", "testdata", "issue101.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{string(template), "proxies:\n", "proxies: []\nproxy-groups:\n  - {name: G, type: select, proxies: [DIRECT]}\n", "proxy-groups:\n  - {name: G, type: select, include-all: true}\nrules: [\"MATCH,G\"]\n"} {
		if err := looksLikeNodes([]byte(bad)); err == nil || !strings.Contains(err.Error(), "一个节点都没有") {
			t.Errorf("%.40q: %v", bad, err)
		}
	}
	filled := strings.Replace(string(template), "# Primary:", "Primary:", 1)
	if err := looksLikeNodes([]byte(filled)); err != nil {
		t.Errorf("with a subscription: %v", err)
	}
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Add(context.Background(), nil, string(template)); err == nil || !strings.Contains(err.Error(), "一个节点都没有") {
		t.Errorf("pasted: %v", err)
	}
	if len(s.List()) != 0 {
		t.Error("it was kept")
	}
	p, err := s.Add(context.Background(), nil, filled)
	if err != nil {
		t.Fatal(err)
	}
	if s.OwnNodes(p.ID) {
		t.Error("a config with subscriptions only is said to have nodes of its own")
	}
	for _, own := range []string{"proxies:\n  - {name: a, type: direct}\n", "vmess://abc"} {
		q, err := s.Add(context.Background(), nil, own)
		if err != nil {
			t.Fatal(err)
		}
		if !s.OwnNodes(q.ID) {
			t.Errorf("%q is said to have no nodes", own)
		}
	}
}

// A pasted config has no name of its own, so each gets the same words. The
// second and later ones are numbered, or two rows would read alike and
// what names a config's routing would not say which one it means. A number
// freed by a rename or a removal is used again.
func TestPastedConfigNames(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	paste := func() Provider {
		t.Helper()
		p, err := s.Add(context.Background(), nil, "proxies:\n  - {name: a, type: direct}\n")
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	first, second, third := paste(), paste(), paste()
	if first.Name != "粘贴的配置" || second.Name != "粘贴的配置 2" || third.Name != "粘贴的配置 3" {
		t.Errorf("names = %q, %q, %q", first.Name, second.Name, third.Name)
	}
	if _, err := s.Rename(second.ID, "家里"); err != nil {
		t.Fatal(err)
	}
	if p := paste(); p.Name != "粘贴的配置 2" {
		t.Errorf("after a rename: %q", p.Name)
	}
	if err := s.Delete(first.ID); err != nil {
		t.Fatal(err)
	}
	if p := paste(); p.Name != "粘贴的配置" {
		t.Errorf("after the first is removed: %q", p.Name)
	}
}

// refusing fails every request the way a transport that cannot connect does.
type refusing struct{}

func (refusing) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("dial tcp 127.0.0.1:7890: connect: connection refused")
}

// A subscription's link holds its token, and what fails is shown in the
// window and the terminal, where it ends up in screenshots.
func TestDownloadErrorLeavesTheLinkOut(t *testing.T) {
	const link = "https://sub.example/api/v1/sub?access_token=FAKETOKEN123"
	client := &http.Client{Transport: refusing{}}
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	clean := func(what, msg string) {
		t.Helper()
		if strings.Contains(msg, "FAKETOKEN123") || strings.Contains(msg, "/api/v1/sub") {
			t.Errorf("%s shows the link: %s", what, msg)
		}
		if !strings.Contains(msg, "connection refused") {
			t.Errorf("%s doesn't say what went wrong: %s", what, msg)
		}
	}
	if _, err := s.Add(context.Background(), client, link); err == nil {
		t.Fatal("add: no error")
	} else {
		clean("add", err.Error())
	}
	p, err := s.create(Provider{Kind: Subscription, Source: link, Enabled: true}, []byte("proxies: []\n"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update(context.Background(), client, p.ID); err == nil {
		t.Fatal("update: no error")
	} else {
		clean("update", err.Error())
	}
	got, _ := s.Get(p.ID)
	clean("the error kept for the provider's row", got.Error)

	// A link that cannot be read at all is quoted by the error too.
	bad := "https://sub.example/api/v1/sub?access_token=FAKETOKEN123\x7f"
	if _, err := fetch(context.Background(), client, bad, DefaultUserAgent); err == nil {
		t.Fatal("unreadable link: no error")
	} else if strings.Contains(err.Error(), "FAKETOKEN123") {
		t.Errorf("unreadable link shows the link: %s", err)
	}
}

// TestMove (#272): a provider takes another's place, the ones between
// shifting, and the order outlives a reopen.
func TestMove(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, n := range []string{"a", "b", "c"} {
		p, err := s.create(Provider{Name: n, Kind: Link, Enabled: true}, []byte("ss://x@1.2.3.4:1#"+n))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	order := func(s *Store) (out []string) {
		for _, p := range s.List() {
			out = append(out, p.Name)
		}
		return out
	}
	if moved, err := s.Move(ids[2], ids[0]); !moved || err != nil {
		t.Fatalf("Move = %v, %v", moved, err)
	}
	if got := order(s); !slices.Equal(got, []string{"c", "a", "b"}) {
		t.Errorf("after c onto a: %v", got)
	}
	if moved, _ := s.Move(ids[2], ids[1]); !moved {
		t.Fatal("c onto b didn't move")
	}
	if got := order(s); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("after c onto b: %v", got)
	}
	if moved, _ := s.Move(ids[0], "nope"); moved {
		t.Error("moved onto a provider that isn't there")
	}
	if moved, _ := s.Move(ids[0], ids[0]); moved {
		t.Error("moved onto itself")
	}
	s.Move(ids[1], ids[0])
	again, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := order(again); !slices.Equal(got, []string{"b", "a", "c"}) {
		t.Errorf("after a reopen: %v", got)
	}
}
