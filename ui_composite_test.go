package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/mihomo"
	"github.com/oboo/moho/internal/provider"
)

// compositeFixture is the providers page with a composite node: a home
// line reached through the fastest of 服务商 A.
func compositeFixture(t *testing.T) *UI {
	u := providersUIFixture(t)
	compositeSnap(u)
	return u
}

// compositeSnap adds the composite node to u's snapshot.
func compositeSnap(u *UI) {
	u.editSnap(func(s *Snapshot) {
		s.Providers = append(s.Providers, ProviderView{ID: "c1", Name: "家宽", Kind: "composite", Enabled: true, Nodes: 1,
			Chain: &ChainView{Landing: "家宽", LandingKind: "ss", EntryFrom: "a", EntryName: "服务商 A"}})
		for i := range s.Nodes {
			if s.Nodes[i].Provider == "a" {
				s.Nodes[i].UDP = false // the first of 服务商 A carries no UDP
				break
			}
		}
		s.Nodes = append(s.Nodes, NodeView{Name: "家宽" + "‹c1", Display: "家宽", Provider: "c1", Type: "Shadowsocks", UDP: true,
			Delay: 182, Tested: true, Composite: true, Entry: "香港 03 IPLC", History: []int{}})
	})
}

// compositeParts is the button that makes a composite node and its dialog,
// over the snapshot with one.
func compositeParts(t *testing.T, w, h float32, more func(u *UI)) (*UI, *ui.Tester) {
	t.Helper()
	u := snapUI()
	provFixture(u)
	compositeSnap(u)
	if more != nil {
		more(u)
	}
	return u, provPartsOf(u, w, h, func(u *UI, p *pal) {
		u.provChainBtn(p, barCtl(palette()))
		u.provChainDialog(p)
	})
}

// A composite node's row says what it is made of and the entry it goes
// out through now; open, it has no ping and no 移除, and changes its
// segments in the dialog.
func TestCompositeRow(t *testing.T) {
	u := compositeFixture(t)
	tt := ui.NewTesterWith(u.view, 1060, 900, ui.TesterOptions{})
	tt.Advance(time.Second)
	if !tt.HasText("创建复合节点…") || !tt.HasText("家宽") {
		t.Errorf("list lacks the composite node: %q", tt.Texts())
	}
	if err := tt.Click("家宽"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	for _, s := range []string{"复合节点 · 入口 服务商 A · 自动最快 → 落地 家宽", "当前入口", "香港 03 IPLC"} {
		if !tt.HasText(s) {
			t.Errorf("head lacks %q: %q", s, tt.Texts())
		}
	}
	shot(t, tt, "providers-composite")
	if !tt.HasText("修改入口和落地") || !tt.HasText("182 ms") {
		t.Errorf("open row: %q", tt.Texts())
	}
	if err := tt.Click("修改入口和落地"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	f := &u.prov.chain
	if !f.open.Peek() || f.id != "c1" || f.entryFrom.Peek() != "a" || f.entry.Peek() != "" || !f.hadLink {
		t.Fatalf("form: open=%v id=%q entryFrom=%q entry=%q hadLink=%v", f.open.Peek(), f.id, f.entryFrom.Peek(), f.entry.Peek(), f.hadLink)
	}
	for _, s := range []string{"修改复合节点", "粘贴一条节点链接", "服务商 A", "自动选最快的节点（推荐）", "保存"} {
		if !tt.HasText(s) {
			t.Errorf("dialog lacks %q: %q", s, tt.Texts())
		}
	}
	shot(t, tt, "providers-composite-edit")
}

// Changing a composite node whose landing is a link it keeps (the field
// left empty) still says how a hysteria2 landing's entry is picked.
func TestCompositeEditKeepsLinkKind(t *testing.T) {
	u, tt := compositeParts(t, 1060, 900, nil)
	ps := u.snap.Peek().Providers
	pv := ps[len(ps)-1]
	ch := *pv.Chain
	ch.LandingKind = "hysteria2"
	pv.Chain = &ch
	u.provChainOpen(&pv)
	tt.Frame()
	tt.Advance(time.Second)
	if u.prov.chain.link.Peek() != "" || !tt.HasText("hysteria2 落地只走 UDP：只在支持 UDP 的节点里选最快的") {
		t.Errorf("no UDP note for the link it keeps: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// A new composite node starts from a link pasted in and the fastest of
// the first subscription; a landing that goes by UDP alone says how its
// entry is picked, and a fixed entry without UDP warns.
func TestCompositeDialog(t *testing.T) {
	u, tt := compositeParts(t, 1060, 760, nil)
	if err := tt.Click("创建复合节点…"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	f := &u.prov.chain
	if !f.open.Peek() || f.id != "" || f.from.Peek() != "" || f.entryFrom.Peek() != "a" || f.entry.Peek() != "" {
		t.Fatalf("form: open=%v id=%q from=%q entryFrom=%q entry=%q", f.open.Peek(), f.id, f.from.Peek(), f.entryFrom.Peek(), f.entry.Peek())
	}
	if !tt.HasText("新建复合节点") || !tt.HasText("创建") {
		t.Errorf("dialog: %q", tt.Texts())
	}
	f.link.Set("hysteria2://pw@5.6.7.8:443#vps")
	tt.Frame()
	tt.Advance(time.Second)
	if !tt.HasText("hysteria2 落地只走 UDP：只在支持 UDP 的节点里选最快的") {
		t.Errorf("no UDP note: %q", tt.Texts())
	}
	shot(t, tt, "providers-composite-new")
	for _, n := range u.snap.Peek().Nodes {
		if n.Provider == "a" && !n.UDP {
			f.entry.Set(display(n.Name))
			break
		}
	}
	if f.entry.Peek() == "" {
		t.Skip("the fixture has no entry without UDP")
	}
	tt.Frame()
	tt.Advance(time.Second)
	if !tt.HasText("这个入口不支持 UDP，而 hysteria2 落地只走 UDP：这样什么都连不上") {
		t.Errorf("no warning: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// The app gives the core a composite node made in Provider, entry group and
// all: the node is there with its dialer, the entry holds the entry's
// nodes, and the views say what it is. Deleting its entry's provider leaves
// it out of the config and says why, rather than breaking the config.
func TestCompositeInCore(t *testing.T) {
	a, _ := routingApp(t, nil)
	air, err := a.addProvider(context.Background(), "proxies:\n  - {name: HK, type: socks5, server: 127.0.0.1, port: 1, udp: true}\n  - {name: JP, type: socks5, server: 127.0.0.1, port: 2}\n")
	if err != nil {
		t.Fatal(err)
	}
	v, err := a.addComposite(provider.Chain{EntryFrom: air.ID}, "hysteria2://pw@127.0.0.1:3#家宽")
	if err != nil {
		t.Fatal(err)
	}
	node := "家宽" + core.NodeSep + v.ID
	if got := providerNode(t, a, v.ID, node); got.DialerProxy != core.EntryGroup(v.ID) {
		t.Errorf("the node = %+v", got)
	}
	if got := coreProxies(t, a)[core.EntryGroup(v.ID)].All; !slices.Equal(got, []string{"HK" + core.NodeSep + air.ID}) {
		t.Errorf("the entry holds %v: a hysteria2 landing takes only entries that carry UDP", got)
	}
	if v.Chain == nil || v.Chain.EntryName == "" || v.Error != "" || v.Chain.LandingKind != "hysteria2" {
		t.Errorf("view = %+v %+v", v, v.Chain)
	}
	if err := a.editComposite(v.ID, provider.Chain{EntryFrom: air.ID, Entry: "JP"}, ""); err != nil {
		t.Fatal(err)
	}
	if got := coreProxies(t, a)[core.EntryGroup(v.ID)].All; !slices.Equal(got, []string{"JP" + core.NodeSep + air.ID}) {
		t.Errorf("a fixed entry holds %v", got)
	}
	if got := mustProvider(t, a, v.ID).Chain; got.Landing != "家宽" {
		t.Errorf("the link did not stay: %+v", got)
	}
	if err := a.deleteProvider(air.ID); err != nil {
		t.Fatal(err)
	}
	if _, there := coreProxies(t, a)[core.EntryGroup(v.ID)]; there {
		t.Error("a composite node without its entry is still in the config")
	}
	if got := a.providerView(mustProvider(t, a, v.ID)).Error; !strings.Contains(got, "入口") {
		t.Errorf("problem = %q", got)
	}
}

// providerNode is node as the core lists it among provider id's.
func providerNode(t *testing.T, a *App, id, node string) mihomo.Proxy {
	t.Helper()
	var pp map[string]mihomo.ProxyProvider
	if err := a.coreCall(5*time.Second, func(ctx context.Context, c *mihomo.Client) (err error) {
		pp, err = c.ProxyProviders(ctx)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for _, p := range pp["p-"+id].Proxies {
		if p.Name == node {
			return p
		}
	}
	t.Fatalf("no %q in p-%s: %+v", node, id, pp["p-"+id].Proxies)
	return mihomo.Proxy{}
}

// An entry select with more nodes than fit offers every one of them (the
// system's menu scrolls them), and the last can be chosen.
func TestCompositeEntryManyNodes(t *testing.T) {
	u, tt := compositeParts(t, 1060, 760, func(u *UI) {
		u.editSnap(func(s *Snapshot) {
			for i := 1; i <= 40; i++ {
				name := fmt.Sprintf("东京 · 家宽 · %02d · AnyTLS", i)
				s.Nodes = append(s.Nodes, NodeView{Name: name, Display: name, Provider: "a", Type: "AnyTLS", UDP: true, History: []int{}})
			}
		})
	})
	if err := tt.Click("创建复合节点…"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.Click("自动选最快的节点（推荐）"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	shot(t, tt, "providers-composite-entry-many")
	// The system's menu scrolls them itself: every node is in it.
	last := "东京 · 家宽 · 40 · AnyTLS"
	if m := tt.Menu(); !slices.Contains(m, "东京 · 家宽 · 01 · AnyTLS") || !slices.Contains(m, last) {
		t.Fatalf("the entry menu lacks the nodes: %q", m)
	}
	if err := tt.ChooseMenuItem(last); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(time.Second)
	if got := u.prov.chain.entry.Peek(); got != last {
		t.Errorf("entry = %q, want %q", got, last)
	}
	noUntracked(t, tt)
}
