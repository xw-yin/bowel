package main

import (
	"maps"
	"reflect"
	"testing"
	"time"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/speed"
)

// The nodes of a snapshot are the last one's while nothing they are made of
// changed, and after each thing that does change them they are what they
// would be made from nothing.
func TestNodeViewsFollowWhatTheyAreMadeOf(t *testing.T) {
	a, _ := routingApp(t, nil)
	defer i18n.Set(i18n.Lang())
	if x, y := a.snapshot().Nodes, a.snapshot().Nodes; len(x) != 3 || !sameSlice(x, y) {
		t.Fatalf("%d nodes, the same list %v: want 3, true", len(x), sameSlice(x, y))
	}
	name := a.snapshot().Nodes[0].Name
	set := func(change func(*settings.Settings)) {
		t.Helper()
		if _, err := a.settings.Update(change); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		what   string
		change func()
		moves  bool // the nodes read differently
	}{
		{"a ping", func() {
			a.mu.Lock()
			defer a.mu.Unlock()
			a.pings = maps.Clone(a.pings)
			if a.pings == nil {
				a.pings = map[string]pingResult{}
			}
			a.pings[name] = pingResult{ms: 42, at: time.Now()}
		}, true},
		{"a node being located", func() {
			a.mu.Lock()
			defer a.mu.Unlock()
			if a.locating == nil {
				a.locating = map[string]bool{}
			}
			a.locating[name] = true
		}, true},
		{"a route's site", func() {
			set(func(s *settings.Settings) {
				s.RouteTargets = map[string][]routes.Target{routes.Default: {{Name: "Local", URL: "http://127.0.0.1:1/"}}}
			})
		}, false},
		{"a test of a node", func() {
			a.testTarget(speed.Target{Node: name, URL: "http://127.0.0.1:1/"})
			a.readTests()
		}, true},
		{"the language", func() { i18n.Set("en") }, false},
		{"a provider's name", func() {
			p := a.providers.List()[0]
			if err := a.renameProvider(p.ID, "Another"); err != nil {
				t.Fatal(err)
			}
		}, false},
		{"a provider turned off", func() {
			if err := a.setProviderEnabled(a.providers.List()[0].ID, false); err != nil {
				t.Fatal(err)
			}
		}, true},
	} {
		before := a.snapshot().Nodes
		c.change()
		got := a.snapshot().Nodes
		a.views.mu.Lock()
		a.views.from, a.views.nodes = nodeInputs{}, nil
		a.views.mu.Unlock()
		if want := a.snapshot().Nodes; !reflect.DeepEqual(got, want) {
			t.Errorf("after %s the nodes are\n%+v, made from nothing\n%+v", c.what, got, want)
		}
		if c.moves && reflect.DeepEqual(got, before) {
			t.Errorf("%s changes nothing", c.what)
		}
	}
}

// What the core says again is not taken in again: the maps made of it are
// the same ones, so that what was made of those stands too.
func TestRefreshKeepsWhatStands(t *testing.T) {
	a, _ := routingApp(t, nil)
	read := func() (all, known any) {
		a.mu.Lock()
		a.nodesAt = time.Time{} // the providers' lists too
		a.mu.Unlock()
		a.refresh()
		a.mu.Lock()
		defer a.mu.Unlock()
		return reflect.ValueOf(a.proxies).Pointer(), reflect.ValueOf(a.nodeProxies).Pointer()
	}
	// The core tests nodes on its own as it starts: it settles first.
	deadline := time.Now().Add(20 * time.Second)
	for {
		all, known := read()
		again, knownAgain := read()
		if all == again && known == knownAgain {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("each refresh makes the nodes anew")
		}
		time.Sleep(100 * time.Millisecond)
	}
	// Another choice is seen at once.
	node := a.snapshot().Nodes[1].Name
	if err := a.selectNode(routes.Default, node); err != nil {
		t.Fatal(err)
	}
	a.refresh()
	for _, r := range a.snapshot().Routes {
		if r.ID == routes.Default && r.Node != node {
			t.Errorf("the default route is on %q, want %q", r.Node, node)
		}
	}
}

// Without a window or a tray no one is told of a change: no snapshot is
// made for them, and what a tool had made goes once it is not asked for.
func TestNoSnapshotForNoOne(t *testing.T) {
	a, _ := routingApp(t, nil)
	views := func() []NodeView {
		a.views.mu.Lock()
		defer a.views.mu.Unlock()
		return a.views.nodes
	}
	emitted := func() {
		a.emit()
		time.Sleep(200 * time.Millisecond) // emit waits 100 ms for more
	}
	a.views.mu.Lock()
	a.views.nodes = nil
	a.views.mu.Unlock()
	emitted()
	if views() != nil {
		t.Error("a snapshot was made with nothing to show it")
	}
	a.snapshot()
	emitted()
	if views() == nil {
		t.Error("a tool's nodes went at once")
	}
	a.views.mu.Lock()
	a.views.used = time.Now().Add(-3 * viewsStand)
	a.views.mu.Unlock()
	emitted()
	if views() != nil {
		t.Error("the nodes stay when nothing asks for them")
	}
}
