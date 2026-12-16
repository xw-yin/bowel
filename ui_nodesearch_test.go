package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/routes"
)

// Searching the nodes until none match keeps the field focused: the empty
// list still holds the header, so the keys that follow land in the field.
func TestNodeSearchKeepsFocusWhenNothingMatches(t *testing.T) {
	onTablet(t)
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 1000)
	u.home.x.Set("routes")
	u.home.sub.Set("media")
	tt.Frame()
	tt.Advance(2 * time.Second)
	f, ok := tt.AccessByRole(ui.RoleTextField, "搜索节点")
	if !ok {
		t.Fatalf("no search: %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: f.Bounds.X + f.Bounds.W/2, Y: f.Bounds.Y + f.Bounds.H/2})
	tt.Frame()
	if on, _ := tt.TextInputActive(); !on {
		t.Fatal("clicking the search did not focus it")
	}
	// A key at a time, as typed: nothing matches from the first z.
	for _, k := range "zzzz" {
		tt.Type(string(k))
		tt.Frame()
	}
	if !tt.HasText("没有符合条件的节点") {
		t.Fatalf("no empty state: %q", tt.Texts())
	}
	if on, _ := tt.TextInputActive(); !on || u.home.query.Peek() != "zzzz" {
		t.Fatalf("query %q, focused %v: the search lost focus once nothing matched", u.home.query.Peek(), on)
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	tt.Type("y")
	tt.Frame()
	if u.home.query.Peek() != "zzzy" {
		t.Fatalf("query %q after backspace and y, want zzzy", u.home.query.Peek())
	}
	noUntracked(t, tt)
}

// The node list's column names order it: by name as people read numbers,
// by ping with the silent ones last, by source without reordering, and back
// by the main target's delay.
func TestNodeSortByColumn(t *testing.T) {
	ns := []NodeView{
		{Display: "香港 10", Delay: 50, Tested: true, Ping: 0},
		{Display: "香港 2", Delay: 300, Tested: true, Ping: 20},
		{Display: "Japan 1", Delay: 120, Tested: true, Ping: 80},
		{Display: "日本 3", Tested: false, Ping: 40},
	}
	order := func(by string) []string {
		l := slices.Clone(ns)
		sortNodes(l, func(n NodeView) NodeView { return n }, by)
		var out []string
		for _, n := range l {
			out = append(out, n.Display)
		}
		return out
	}
	for by, want := range map[string][]string{
		"":       {"香港 10", "Japan 1", "香港 2", "日本 3"},
		"ping":   {"香港 2", "日本 3", "Japan 1", "香港 10"},
		"name":   {"Japan 1", "日本 3", "香港 2", "香港 10"},
		"source": {"香港 10", "香港 2", "Japan 1", "日本 3"},
	} {
		if got := order(by); !slices.Equal(got, want) {
			t.Errorf("sort %q: %q, want %q", by, got, want)
		}
	}
	sortNodes(ns, func(n NodeView) NodeView {
		t.Fatal("source order inspected a node instead of preserving the list")
		return n
	}, "source")
	if naturalCompare("node-2", "Node-10") >= 0 || naturalCompare("a01", "a1") != 0 {
		t.Error("naturalCompare: numbers or case compared as text")
	}
}

// Clicking a column's name in the picker sorts by it.
func TestNodeSortHeaderClick(t *testing.T) {
	onTablet(t)
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 1000)
	u.home.x.Set("routes")
	u.home.sub.Set("media")
	tt.Frame()
	tt.Advance(2 * time.Second)
	for _, tc := range []struct{ label, key string }{
		{"名称", "name"},
		{"来源顺序", "source"},
		{"Ping", "ping"},
	} {
		b, ok := tt.Find(tc.label)
		if !ok {
			t.Fatalf("no %s head: %q", tc.label, tt.Texts())
		}
		tt.ClickAt(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
		tt.Frame()
		if u.home.sortBy.Peek() != tc.key || !tt.HasText(tc.label) {
			t.Fatalf("after clicking %s: sortBy %q, texts %q", tc.label, u.home.sortBy.Peek(), tt.Texts())
		}
	}
	noUntracked(t, tt)
}

// sourceOrderUI has two provider blocks, with the same display name in each.
// Its snapshot order is the source order; delay and name both disagree with it.
func sourceOrderUI(t *testing.T) *UI {
	u := routesFixture(t)
	u.page.Set("home")
	u.home.x.Set("routes")
	u.home.sub.Set("media")
	u.home.dtab.Set("") // the group's strategy
	hk := &Place{Country: "HK", City: "香港", Flag: "🇭🇰"}
	jp := &Place{Country: "JP", City: "东京", Flag: "🇯🇵"}
	sg := &Place{Country: "SG", City: "新加坡", Flag: "🇸🇬"}
	node := func(name, display, provider, typ string, delay int, where *Place) NodeView {
		return NodeView{Name: name, Display: display, Provider: provider, Type: typ, Delay: delay, Tested: true, Where: Located{Place: where}}
	}
	u.editSnap(func(s *Snapshot) {
		s.Nodes = []NodeView{
			node("a-1", "Same", "a", "A1", 300, hk),
			node("a-2", "Alpha", "a", "A2", 100, jp),
			node("b-1", "Same", "b", "B1", 50, hk),
			node("b-2", "Beta", "b", "B2", 200, sg),
		}
	})
	u.editSnap(func(s *Snapshot) {
		s.Providers = []ProviderView{
			{ID: "a", Name: "Provider A", Kind: "subscription", Enabled: true},
			{ID: "b", Name: "Provider B", Kind: "subscription", Enabled: true},
		}
	})
	u.editSnap(func(s *Snapshot) { s.Routes[1].Node = "a-1" })
	u.editSnap(func(s *Snapshot) { s.Exit.Node = "a-1" })
	return u
}

// sourceRows reads the rows by their unique type/provider subtitles, so two
// nodes displaying the same name still have distinct internal identities.
func sourceRows(tt *ui.Tester, u *UI) []string {
	bySub := map[string]string{}
	for _, n := range u.snap.Peek().Nodes {
		bySub["· "+n.Type+" · "+u.providerName(n.Provider)] = n.Name
	}
	var out []string
	for _, text := range tt.Texts() {
		if name, ok := bySub[text]; ok {
			out = append(out, name)
		}
	}
	return out
}

func TestNodeSourceOrder(t *testing.T) {
	u := sourceOrderUI(t)
	u.changePolicy("media", func(q *routes.Policy) { q.Mode, q.Fixed = routes.ModeFixed, "a-1" })
	tt := ui.NewTester(u.view, 1060, 1200)
	tt.Advance(time.Second)
	if got, want := sourceRows(tt, u), []string{"b-1", "a-2", "b-2", "a-1"}; !slices.Equal(got, want) {
		t.Fatalf("default delay order = %q, want %q", got, want)
	}
	if err := tt.Click("名称"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got, want := sourceRows(tt, u), []string{"a-2", "b-2", "a-1", "b-1"}; !slices.Equal(got, want) {
		t.Fatalf("name order = %q, want %q", got, want)
	}
	if err := tt.Click("来源顺序"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	wantSource := []string{"a-1", "a-2", "b-1", "b-2"}
	if got := sourceRows(tt, u); !slices.Equal(got, wantSource) {
		t.Fatalf("source order = %q, want %q", got, wantSource)
	}

	// Region and search keep the source order, including both distinct nodes
	// whose display name is Same.
	u.home.region.Set("HK")
	tt.Frame()
	if got, want := sourceRows(tt, u), []string{"a-1", "b-1"}; !slices.Equal(got, want) {
		t.Fatalf("region order = %q, want %q", got, want)
	}
	u.home.query.Set("same")
	tt.Frame()
	if got, want := sourceRows(tt, u), []string{"a-1", "b-1"}; !slices.Equal(got, want) {
		t.Fatalf("region + search order = %q, want %q", got, want)
	}
	u.home.region.Set("")
	u.home.query.Set("")
	tt.Frame()

	// The next snapshot can move provider blocks and nodes inside a provider;
	// source order follows it without comparing names or delays.
	a1, a2, b1, b2 := u.snap.Peek().Nodes[0], u.snap.Peek().Nodes[1], u.snap.Peek().Nodes[2], u.snap.Peek().Nodes[3]
	u.editSnap(func(s *Snapshot) { s.Nodes = []NodeView{b1, b2, a1, a2} })
	u.editSnap(func(s *Snapshot) { s.Providers[0], s.Providers[1] = s.Providers[1], s.Providers[0] })
	tt.Frame()
	if got, want := sourceRows(tt, u), []string{"b-1", "b-2", "a-1", "a-2"}; !slices.Equal(got, want) {
		t.Fatalf("provider reorder = %q, want %q", got, want)
	}
	u.editSnap(func(s *Snapshot) { s.Nodes = []NodeView{b1, b2, a2, a1} })
	tt.Frame()
	if got, want := sourceRows(tt, u), []string{"b-1", "b-2", "a-2", "a-1"}; !slices.Equal(got, want) {
		t.Fatalf("subscription reorder = %q, want %q", got, want)
	}
	noUntracked(t, tt)
}

func TestNodeSourceOrderPickingFreezesAndRebuilds(t *testing.T) {
	u := sourceOrderUI(t)
	u.changePolicy("media", func(q *routes.Policy) {
		q.Mode, q.Nodes, q.ExceptNodes, q.Regions = routes.ModeAuto, nil, false, nil
	})
	u.home.sortBy.Set("name")
	tt := ui.NewTester(u.view, 1060, 1200)
	tt.Advance(time.Second)
	startPicking(t, tt, "全部")
	tt.Frame()
	nameOrder := []string{"a-2", "b-2", "a-1", "b-1"}
	if got := sourceRows(tt, u); !slices.Equal(got, nameOrder) {
		t.Fatalf("picking did not freeze name order: %q", got)
	}
	if u.home.pickFor != "media" || u.home.pickSortBy != "name" {
		t.Fatalf("picking cache = %q/%q, want media/name", u.home.pickFor, u.home.pickSortBy)
	}

	// New test results and a search do not rebuild the frozen order.
	for i := range u.snap.Peek().Nodes {
		u.editSnap(func(s *Snapshot) { s.Nodes[i].Delay = 100 + 10*(len(s.Nodes)-i) })
	}
	tt.Frame()
	if got := sourceRows(tt, u); !slices.Equal(got, nameOrder) {
		t.Fatalf("test refresh rebuilt picking order: %q", got)
	}
	u.home.query.Set("same")
	tt.Frame()
	if got, want := sourceRows(tt, u), []string{"a-1", "b-1"}; !slices.Equal(got, want) {
		t.Fatalf("search lost frozen order: %q", got)
	}
	u.home.query.Set("")
	tt.Frame()

	// An explicit sort choice does rebuild it.
	if err := tt.Click("来源顺序"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	sourceOrder := []string{"a-1", "a-2", "b-1", "b-2"}
	if got := sourceRows(tt, u); !slices.Equal(got, sourceOrder) {
		t.Fatalf("source choice did not rebuild picking order: %q", got)
	}
	if u.home.pickSortBy != "source" {
		t.Fatalf("picking cache sort = %q, want source", u.home.pickSortBy)
	}
	if err := tt.Click("名称"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := sourceRows(tt, u); !slices.Equal(got, nameOrder) {
		t.Fatalf("name choice did not rebuild picking order: %q", got)
	}
	if err := tt.Click("来源顺序"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	// Provider order changes wait until picking has ended.
	a1, a2, b1, b2 := u.snap.Peek().Nodes[0], u.snap.Peek().Nodes[1], u.snap.Peek().Nodes[2], u.snap.Peek().Nodes[3]
	u.editSnap(func(s *Snapshot) { s.Nodes = []NodeView{b1, b2, a1, a2} })
	u.editSnap(func(s *Snapshot) { s.Providers[0], s.Providers[1] = s.Providers[1], s.Providers[0] })
	tt.Frame()
	if got := sourceRows(tt, u); !slices.Equal(got, sourceOrder) {
		t.Fatalf("provider reorder moved the frozen list: %q", got)
	}
	if err := tt.Click("完成"); err != nil {
		t.Fatal(err)
	}
	u.changePolicy("media", func(q *routes.Policy) { q.Nodes = nil })
	tt.Frame()
	if got, want := sourceRows(tt, u), []string{"b-1", "b-2", "a-1", "a-2"}; !slices.Equal(got, want) {
		t.Fatalf("source order after picking = %q, want %q", got, want)
	}
	if u.home.pickOrder != nil || u.home.pickFor != "" || u.home.pickSortBy != "" {
		t.Fatalf("picking cache not cleared: %q/%q/%q", u.home.pickOrder, u.home.pickFor, u.home.pickSortBy)
	}
	noUntracked(t, tt)
}

func TestNodeSourceOrderModeOrderCandidates(t *testing.T) {
	u := sourceOrderUI(t)
	u.changePolicy("media", func(q *routes.Policy) {
		q.Mode, q.Order = routes.ModeOrder, []string{"b-2", "a-1"}
	})
	u.home.sortBy.Set("source")
	tt := ui.NewTester(u.view, 1060, 1200)
	tt.Advance(time.Second)
	if got, want := sourceRows(tt, u), []string{"b-2", "a-1", "a-2", "b-1"}; !slices.Equal(got, want) {
		t.Fatalf("backup + source candidates = %q, want %q", got, want)
	}
	if !tt.HasText("备用顺序 · 2") || !tt.HasText("点击加入") {
		t.Fatalf("missing backup sections: %q", tt.Texts())
	}
	if got := u.policy("media").Order; !slices.Equal(got, []string{"b-2", "a-1"}) {
		t.Fatalf("source order changed the backup list: %q", got)
	}
	noUntracked(t, tt)
}

func TestNodeSourceHeaderFitsWithDownloads(t *testing.T) {
	u := sourceOrderUI(t)
	u.home.sortBy.Set("source")
	for i := range u.snap.Peek().Nodes {
		u.editSnap(func(s *Snapshot) { s.Nodes[i].Download = &DownloadTest{Mbps: float64(10 + i)} })
	}
	tt := ui.NewTester(u.view, 760, 1200)
	tt.Advance(time.Second)
	for _, label := range []string{"名称", "来源顺序", "Ping", "下载"} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %q header with downloads: %q", label, tt.Texts())
		}
		if r.X < 0 || r.X+r.W > 760 {
			t.Errorf("%q header runs out of a narrow window: %v", label, r)
		}
	}
	source, _ := tt.Find("来源顺序")
	ping, _ := tt.Find("Ping")
	if source.X+source.W > ping.X {
		t.Errorf("source header overlaps Ping: %v and %v", source, ping)
	}
	noUntracked(t, tt)
}
