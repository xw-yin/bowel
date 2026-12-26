package main

import (
	"maps"
	"reflect"
	"slices"
	"sync"
	"time"
	"unsafe"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/mihomo"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/speed"
)

// The nodes of a snapshot. They are nearly all of it, a thousand with a
// history for each route, and nearly always what they were in the last one:
// they are made anew only when something they are made of changed.

// viewsStand is how long the views stand by themselves. Time alone changes
// a few things in them: a failed test grows too old to count, a failed
// node's server is due to be looked up again. Those are told in minutes,
// and come at most this much later.
const viewsStand = 30 * time.Second

// nodeViews are the views as last made. The list is shared with every
// snapshot that has it, and not to be written to.
type nodeViews struct {
	mu    sync.Mutex
	from  nodeInputs
	nodes []NodeView // nil before the first
	used  time.Time
}

// nodeInputs are what the nodes' views are made of. The maps the app
// replaces and never writes to are told apart by which they are; the
// stores by how often they changed.
type nodeInputs struct {
	px        map[string]mihomo.Proxy
	provNodes map[string][]string
	pings     map[string]pingResult
	bandwidth map[string]bandwidthResult

	locating    map[string]bool   // a copy
	mains, own  map[string]string // each route's main target, and those of an imported group's own
	source      string            // routingSource
	stale       time.Duration
	lang        string
	providers   uint64 // provider.Store.Gen
	exits       uint64 // locate.Locator.Gen
	nameLookups uint64 // nameChecks.changes
	at          time.Time
}

func (in *nodeInputs) same(w *nodeInputs) bool {
	return sameMap(in.px, w.px) && sameMap(in.provNodes, w.provNodes) && sameMap(in.pings, w.pings) && sameMap(in.bandwidth, w.bandwidth) &&
		maps.Equal(in.locating, w.locating) && maps.Equal(in.mains, w.mains) && maps.Equal(in.own, w.own) &&
		in.source == w.source && in.stale == w.stale && in.lang == w.lang &&
		in.providers == w.providers && in.exits == w.exits && in.nameLookups == w.nameLookups
}

// sameMap says whether a and b are one map, not whether they hold the same.
// It means that nothing changed only of maps that are never written to, and
// while one of the two is held, as another may come to be where it was.
func sameMap[K comparable, V any](a, b map[K]V) bool {
	return reflect.ValueOf(a).UnsafePointer() == reflect.ValueOf(b).UnsafePointer()
}

// sameSlice is sameMap for slices.
func sameSlice[T any](a, b []T) bool {
	return len(a) == len(b) && unsafe.SliceData(a) == unsafe.SliceData(b)
}

// nodeInputs gathers what the views are made of now, with in's maps of the
// app's. What counts changes is read first: a change that comes while the
// views are made is seen by the next snapshot.
func (a *App) nodeInputs(in nodeInputs, s settings.Settings) nodeInputs {
	in.providers, in.exits, in.nameLookups = a.providers.Gen(), a.loc.Gen(), a.names.changes()
	in.mains, in.own = mainURLs(s), a.routeURLs(s) // own: of imported groups the user gave one
	maps.Copy(in.mains, in.own)
	in.source, in.lang = routingSource(s), i18n.Lang()
	in.stale, in.at = speed.StaleAfter(s.HealthInterval, s.URLTestInterval), time.Now()
	return in
}

// nodesNow are the enabled providers' nodes, in their providers' order.
func (a *App) nodesNow(in nodeInputs) []NodeView {
	c := &a.views
	c.mu.Lock()
	from, was := c.from, c.nodes
	c.used = in.at
	c.mu.Unlock()
	if age := in.at.Sub(from.at); was != nil && age >= 0 && age < viewsStand && from.same(&in) {
		return was
	}
	nodes := []NodeView{}
	composite := map[string]bool{}
	list := a.providers.List()
	for _, p := range list {
		composite[p.ID] = p.Chain != nil
	}
	for _, p := range list {
		if !p.Enabled {
			continue
		}
		nodes = slices.Grow(nodes, len(in.provNodes[p.ID]))
		for _, n := range in.provNodes[p.ID] {
			nodes = append(nodes, a.nodeView(&in, n, p.ID, composite[p.ID]))
		}
	}
	if was != nil && reflect.DeepEqual(was, nodes) {
		nodes = was // the same list for who has it already
	}
	c.mu.Lock()
	c.from, c.nodes = in, nodes
	c.mu.Unlock()
	return nodes
}

// rest lets the views go once nothing has asked for them for a while: in
// `bowel daemon` only a tool that watches it does.
func (c *nodeViews) rest() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.nodes != nil && time.Since(c.used) > 2*viewsStand {
		c.from, c.nodes = nodeInputs{}, nil
	}
}

// nodeView is a node of provider. It is told, not read from the name: the
// nodes of a config's own proxy-providers are its source's, and carry no
// marker that says so.
func (a *App) nodeView(in *nodeInputs, name, provider string, composite bool) NodeView {
	p := in.px[name]
	v := NodeView{Name: name, Display: a.label(in.provNodes, name), Provider: provider, FromConfig: providerOf(name) == "", Type: p.Type, UDP: p.UDP, History: []int{}}
	v.Routes = make(map[string]NodeTest, len(in.mains))
	var check nameCheck
	checked, known := false, false
	for id, u := range in.mains {
		tested, tp := name, p
		if in.own[id] != "" {
			tested = memberName(in.px, in.source, name)
			tp = in.px[tested]
		}
		t := nodeTest(&a.refused, tested, u, tp, in.stale, in.at)
		if failureKind(t, nameCheck{}, true) != "" {
			if !checked {
				check, known = a.nameCheckOf(name, true)
				checked = true
			}
			t.Error = failureKind(t, check, known)
		}
		v.Routes[id] = t
	}
	t := v.Routes[routes.Default]
	v.Delay, v.Tested, v.Refused, v.Error = t.Delay, t.Tested, t.Refused, t.Error
	if t.History != nil {
		v.History = t.History
	}
	v.Ping = in.pings[name].ms
	bw, tested := in.bandwidth[name]
	v.Download = downloadView(bw, tested)
	// A `dialer-proxy` names a proxy or group at the top level of the
	// running config. A config's own nodes and groups are there only
	// while its routing is in use; its nodes are listed either way.
	if via := p.DialerProxy; via != "" {
		if _, there := in.px[via]; !there {
			v.MissingDialer = via
		}
	}
	if composite {
		v.Composite, v.MissingDialer = true, "" // its entry is bowel's own, and there whenever the node is
		if now := in.px[core.EntryGroup(v.Provider)].Now; now != "" {
			v.Entry = a.label(in.provNodes, now)
		}
	}
	v.Where = a.whereIs(in, name)
	return v
}

// whereIs is where a node exits, as far as is known.
func (a *App) whereIs(in *nodeInputs, name string) Located {
	l := located(a.loc.Guess(name, display(name)))
	if in.locating[name] {
		l.Source = "locating"
	}
	return l
}
