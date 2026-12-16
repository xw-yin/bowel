package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// tvProvidersPage is the TV's 提供商 with the remote, its sources as edit
// leaves them, the focus on the page's tab.
func tvProvidersPage(t *testing.T, edit func(*Snapshot)) (*UI, *ui.Tester) {
	t.Helper()
	asTV(t)
	tvRemote.Store(true)
	t.Cleanup(func() { tvRemote.Store(false) })
	u := fixtureUI()
	if edit != nil {
		u.editSnap(edit)
	}
	u.page.Set("providers")
	tt := ui.NewTester(u.view, 960, 540)
	t.Cleanup(tt.Close)
	tt.Advance(time.Second)
	if got := tvFocused(tt); got != "提供商" {
		t.Fatalf("shown with the focus on %q, want the page's tab", got)
	}
	return u, tt
}

// TestTVUpdateAllRemote: 全部更新 is the first thing down from the pages,
// and every source, the phone's link and 管理提供商 follow it in order, down
// and back up; it takes no room from the sources.
func TestTVUpdateAllRemote(t *testing.T) {
	_, tt := tvProvidersPage(t, nil)
	shot(t, tt, "tv-update-all")
	order := []string{"提供商", "全部更新", "服务商 A · 更新", "服务商 B · 更新", "自建 · 洛杉矶 VPS · 更新", "朋友分享的专线 · 更新", "从手机发送链接", "管理提供商"}
	for _, want := range order[1:] {
		tvKeys(t, tt, want, ui.KeyDown)
	}
	for i := len(order) - 2; i >= 0; i-- {
		tvKeys(t, tt, order[i], ui.KeyUp)
	}
	noUntracked(t, tt)

	_, first := tvBoxOf(tt, "服务商 A · 更新")
	_, bare := tvProvidersPage(t, func(s *Snapshot) {
		for i := range s.Providers {
			s.Providers[i].Kind = "link"
		}
	})
	if _, was := tvBoxOf(bare, "服务商 A · 更新"); first != was {
		t.Errorf("the first source is at %v with 全部更新 and at %v without", first, was)
	}
}

// TestTVUpdateAllShown: 全部更新 is there while a subscription is on, one
// alone too, as on a phone, and comes and goes with it.
func TestTVUpdateAllShown(t *testing.T) {
	u, tt := tvProvidersPage(t, nil)
	for _, c := range []struct {
		name string
		subs []bool // each subscription, on or off
		want bool
	}{
		{"two on", []bool{true, true}, true},
		{"one on", []bool{true}, true},
		{"one of two on", []bool{false, true}, true},
		{"all off", []bool{false, false}, false},
		{"none", nil, false},
	} {
		u.editSnap(func(s *Snapshot) {
			s.Providers = []ProviderView{{ID: "l", Name: "自建", Kind: "link", Enabled: true, Nodes: 1}, {ID: "f", Name: "文件", Kind: "file", Enabled: true, Nodes: 1}}
			for i, on := range c.subs {
				s.Providers = append(s.Providers, ProviderView{ID: string(rune('a' + i)), Name: "订阅", Kind: "subscription", Enabled: on})
			}
		})
		tvSettle(tt)
		if got := tt.HasText("全部更新"); got != c.want {
			t.Errorf("%s: 全部更新 shown %v, want %v", c.name, got, c.want)
		}
	}
	noUntracked(t, tt)
}

// TestTVUpdateAllRuns presses 全部更新 with the remote over a real app: each
// subscription is downloaded once however often OK is pressed meanwhile, the
// one that fails says why on its own row while the others are updated, and
// the focus stays on the button throughout.
func TestTVUpdateAllRuns(t *testing.T) {
	a, _ := routingApp(t, nil)
	var mu sync.Mutex
	hits, broken := map[string]int{}, false
	gate := make(chan struct{})
	sub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits[r.URL.Path]++
		down := broken
		mu.Unlock()
		if down {
			<-gate
			if r.URL.Path == "/two" {
				http.Error(w, "gone", http.StatusServiceUnavailable)
				return
			}
		}
		_, _ = io.WriteString(w, "proxies:\n  - {name: \"N"+strings.Trim(r.URL.Path, "/")+"\", type: direct}\n")
	}))
	t.Cleanup(sub.Close)
	open := sync.OnceFunc(func() { close(gate) })
	t.Cleanup(open)
	for _, p := range a.providers.List() { // the fixture's own
		if err := a.deleteProvider(p.ID); err != nil {
			t.Fatal(err)
		}
	}
	ids := map[string]string{}
	for i, path := range []string{"/one", "/two", "/three"} {
		pv, err := a.addProvider(context.Background(), sub.URL+path)
		if err != nil {
			t.Fatal(err)
		}
		if err := a.renameProvider(pv.ID, "订阅 "+string(rune('A'+i))); err != nil {
			t.Fatal(err)
		}
		ids[path] = pv.ID
	}
	before := map[string]time.Time{}
	for path, id := range ids {
		p, _ := a.providers.Get(id)
		before[path] = p.UpdatedAt
	}
	mu.Lock()
	clear(hits)
	broken = true
	mu.Unlock()

	u, tt := tvProvidersPage(t, func(s *Snapshot) { s.Providers = a.snapshot().Providers })
	u.app = a
	draw := func() {
		now := a.snapshot()
		u.editSnap(func(s *Snapshot) { s.Providers, s.Pending = now.Providers, now.Pending })
		tvSettle(tt)
	}
	wait := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("timed out: %s", what)
			}
		}
	}
	tvKeys(t, tt, "全部更新", ui.KeyDown)
	_, idle := tvFocusedBox(tt)
	tvKeys(t, tt, "全部更新", ui.KeyEnter)
	wait("the update starts", func() bool { return a.busy("providers") })
	// The window may not have drawn the update yet: OK again is nothing.
	tvKeys(t, tt, "全部更新", ui.KeyEnter)
	draw()
	if !tt.HasText("正在更新…") {
		t.Fatalf("updating: %q", tt.Texts())
	}
	if _, r := tvFocusedBox(tt); r != idle {
		t.Errorf("the button is at %v while it updates, %v before", r, idle)
	}
	shot(t, tt, "tv-update-all-busy")
	tvKeys(t, tt, "全部更新", ui.KeyEnter, ui.KeyEnter)
	// Nor does OK on a source that is being updated with the rest.
	tvKeys(t, tt, "订阅 A · 更新", ui.KeyDown, ui.KeyEnter)
	tvKeys(t, tt, "全部更新", ui.KeyUp)
	open()
	wait("the update ends", func() bool { return !a.busy("providers") })
	draw()
	shot(t, tt, "tv-update-all-failed")
	if got := tvFocused(tt); got != "全部更新" || tt.HasText("正在更新…") {
		t.Fatalf("updated: the focus on %q, %q", got, tt.Texts())
	}
	mu.Lock()
	for path := range ids {
		if hits[path] != 1 {
			t.Errorf("%s was downloaded %d times, want once", path, hits[path])
		}
	}
	mu.Unlock()
	for path, id := range ids {
		p, _ := a.providers.Get(id)
		if failed := path == "/two"; failed != (p.Error != "") || failed == p.UpdatedAt.After(before[path]) {
			t.Errorf("%s: error %q, updated %v, was %v", path, p.Error, p.UpdatedAt, before[path])
		}
		if p.Error != "" && !tt.HasText(p.Error) {
			t.Errorf("why %s failed, %q, is not on its row: %q", path, p.Error, tt.Texts())
		}
	}
	noUntracked(t, tt)
}
