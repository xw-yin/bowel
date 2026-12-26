package mihomo

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"unsafe"
)

// server is a core that answers every address with what answer says, and
// counts how often it was asked.
func server(t testing.TB, answer func() string) (*Client, *atomic.Int32) {
	t.Helper()
	var asked atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		io.WriteString(w, answer())
	}))
	t.Cleanup(s.Close)
	c := NewTCP(strings.TrimPrefix(s.URL, "http://"), "")
	t.Cleanup(c.http.CloseIdleConnections)
	return c, &asked
}

func pointer(m any) uintptr { return reflect.ValueOf(m).Pointer() }

// groupsAnswer is GET /proxies with a group of n nodes, on now.
func groupsAnswer(n int, now string) string {
	all := make([]string, n)
	for i := range all {
		all[i] = fmt.Sprintf("香港 %04d IEPL\u200b‹p", i)
	}
	b, _ := json.Marshal(proxiesAnswer{map[string]Proxy{"默认": {Name: "默认", Type: "Selector", Now: now, All: all}}})
	return string(b)
}

// Groups that did not change are the same map again; ones that did are read
// anew, at once and in full.
func TestProxiesKeepsWhatDidNotChange(t *testing.T) {
	now := "a"
	c, asked := server(t, func() string { return groupsAnswer(3, now) })
	read := func() map[string]Proxy {
		t.Helper()
		px, err := c.Proxies(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if g := px["默认"]; g.Now != now || len(g.All) != 3 {
			t.Fatalf("read %+v, want it on %q", g, now)
		}
		return px
	}
	first := read()
	for range 3 {
		if again := read(); pointer(again) != pointer(first) {
			t.Fatal("the same answer gave another map")
		}
	}
	if n := asked.Load(); n != 4 {
		t.Errorf("asked %d times for 4 reads", n)
	}
	now = "b"
	moved := read()
	if pointer(moved) == pointer(first) || first["默认"].Now != "a" {
		t.Error("a change was written into the map given before")
	}
	// On the move: read as it comes, asked for once each time.
	asked.Store(0)
	for i := range 5 {
		now = fmt.Sprint(i)
		read()
	}
	if n := asked.Load(); n != 5 {
		t.Errorf("asked %d times for 5 reads that all differ", n)
	}
}

// An answer that failed changes nothing of what is kept.
func TestProxiesKeptThroughFailures(t *testing.T) {
	answer := groupsAnswer(1, "a")
	c, _ := server(t, func() string { return answer })
	first, err := c.Proxies(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	good := answer
	answer = `{"proxies":`
	if px, err := c.Proxies(context.Background()); err == nil || px != nil {
		t.Errorf("half an answer read as %v, %v", px, err)
	}
	answer = good
	if px, err := c.Proxies(context.Background()); err != nil || pointer(px) != pointer(first) {
		t.Errorf("after a failure: %v, %v", px, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if px, err := c.Proxies(ctx); err == nil || px != nil {
		t.Errorf("a canceled read gave %v, %v", px, err)
	}
}

// Reading groups that did not change allocates the same few KB whether they
// have ten nodes or thousands.
func TestProxiesUnchangedCostsNoNodes(t *testing.T) {
	size := func(nodes int) uint64 {
		answer := groupsAnswer(nodes, "a")
		c, _ := server(t, func() string { return answer })
		read := func() {
			if _, err := c.Proxies(context.Background()); err != nil {
				t.Fatal(err)
			}
		}
		read()
		read()
		return bytesPer(20, read)
	}
	small, big := size(10), size(5000)
	if big > small+64<<10 {
		t.Errorf("an unchanged list of 5000 nodes allocates %d bytes a read, one of 10 nodes %d", big, small)
	}
}

// bytesPer is what a call of fn allocates, on average of n.
func bytesPer(n int, fn func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for range n {
		fn()
	}
	runtime.ReadMemStats(&after)
	return (after.TotalAlloc - before.TotalAlloc) / uint64(n)
}

// connAnswer is GET /connections with n connections, as mihomo writes it.
func connAnswer(n int, bytes int64) string {
	var b strings.Builder
	fmt.Fprintf(&b, `{"downloadTotal":%d,"uploadTotal":7,"connections":[`, bytes*int64(n))
	for i := range n {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"id":"id-%04d","metadata":{"network":"tcp","type":"HTTPS","sourceIP":"127.0.0.1","destinationIP":"","sourceGeoIP":null,"sourcePort":"40818","destinationPort":"443","inboundName":"DEFAULT-MIXED","host":"h%d.example","uid":0,"process":"git","processPath":"/usr/bin/git","sniffHost":""},"upload":4,"download":%d,"start":"2026-12-23T08:43:03.670689458Z","chains":["\u003c香港\u003e %d","默认"],"providerChains":["p",""],"rule":"DomainSuffix","rulePayload":"example"}`, i, i, bytes, i%2)
	}
	b.WriteString("],\"memory\":9}\n")
	return b.String()
}

// The reader says of connections what Connections says; of those the caller
// has, the parts that change, over the chain the caller has.
func TestConnectionReader(t *testing.T) {
	answer := connAnswer(3, 100)
	c, _ := server(t, func() string { return answer })
	want, err := c.Connections(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]Seen{}
	r := &ConnectionReader{Known: func(id []byte) (Seen, bool) { s, ok := seen[string(id)]; return s, ok }}
	read := func() Snapshot {
		t.Helper()
		s, err := r.Read(context.Background(), c)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if got := read(); !reflect.DeepEqual(got, want) {
		t.Fatalf("read\n%+v\nwant\n%+v", got, want)
	}
	for _, mc := range want.Connections[:2] {
		seen[mc.ID] = Seen{mc.ID, mc.Chains}
	}
	was := want.Connections[0].Chains
	answer = strings.Replace(connAnswer(3, 250), `"chains":["\u003c香港\u003e 1","默认"]`, `"chains":["\u003c香港\u003e 1","默认·自动","默认"]`, 1)
	got := read()
	if len(got.Connections) != 3 || got.DownloadTotal != 750 || got.UploadTotal != 7 || got.Memory != 9 {
		t.Fatalf("totals %+v", got)
	}
	k := got.Connections[0]
	if k.ID != "id-0000" || k.Download != 250 || k.Upload != 4 || &k.Chains[0] != &was[0] {
		t.Errorf("a known connection: %+v", k)
	}
	if k = got.Connections[1]; !reflect.DeepEqual(k.Chains, []string{"<香港> 1", "默认·自动", "默认"}) {
		t.Errorf("a known connection whose group moved: %v", k.Chains)
	}
	if want.Connections[1].Chains[1] != "默认" {
		t.Error("the move was written into the chain the caller has")
	}
	if k = got.Connections[2]; k.Metadata.Host != "h2.example" || k.Rule != "DomainSuffix" || k.Start.IsZero() {
		t.Errorf("a new connection: %+v", k)
	}
	// A chain that got shorter, and one that went.
	answer = strings.Replace(connAnswer(2, 1), `"chains":["\u003c香港\u003e 0","默认"]`, `"chains":["\u003c香港\u003e 0"]`, 1)
	answer = strings.Replace(answer, `"chains":["\u003c香港\u003e 1","默认"]`, `"chains":null`, 1)
	if got = read(); len(got.Connections[0].Chains) != 1 || len(got.Connections[1].Chains) != 0 || len(was) != 2 {
		t.Errorf("shorter chains: %v, %v; the caller's %v", got.Connections[0].Chains, got.Connections[1].Chains, was)
	}
	for _, none := range []string{`{"connections":null,"downloadTotal":5}`, `{"connections":[]}`} {
		answer = none
		if got = read(); len(got.Connections) != 0 {
			t.Errorf("%s read as %+v", none, got)
		}
	}
	for _, bad := range []string{"", `{"connections":[{"id":"x"`, `[]`, `{"connections":{}}`, `{"downloadTotal":"many"}`} {
		answer = bad
		if s, err := r.Read(context.Background(), c); err == nil {
			t.Errorf("%q read as %+v", bad, s)
		}
	}
	answer = connAnswer(3, 9)
	if got = read(); len(got.Connections) != 3 || got.Connections[0].Download != 9 {
		t.Errorf("after bad answers: %+v", got)
	}
}

// A poll of connections that were all there before allocates the same
// whether they are ten or a thousand.
func TestConnectionReaderKnownCostNothing(t *testing.T) {
	size := func(n int) uint64 {
		answer := connAnswer(n, 100)
		c, _ := server(t, func() string { return answer })
		first, err := c.Connections(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]Seen{}
		for _, mc := range first.Connections {
			seen[mc.ID] = Seen{mc.ID, mc.Chains}
		}
		r := &ConnectionReader{Known: func(id []byte) (Seen, bool) { s, ok := seen[string(id)]; return s, ok }}
		read := func() {
			if _, err := r.Read(context.Background(), c); err != nil {
				t.Fatal(err)
			}
		}
		read() // makes room for them
		return bytesPer(20, read)
	}
	if small, big := size(10), size(1000); big > small+16<<10 {
		t.Errorf("a poll of 1000 known connections allocates %d bytes, one of 10 %d", big, small)
	}
}

func BenchmarkProxiesUnchanged(b *testing.B) {
	answer := groupsAnswer(10000, "a") // 440 KB, as the groups of 1000 nodes
	c, _ := server(b, func() string { return answer })
	b.ReportAllocs()
	b.SetBytes(int64(len(answer)))
	for b.Loop() {
		if _, err := c.Proxies(context.Background()); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkConnections(b *testing.B) {
	answer := connAnswer(300, 100)
	c, _ := server(b, func() string { return answer })
	first, err := c.Connections(context.Background())
	if err != nil {
		b.Fatal(err)
	}
	seen := map[string]Seen{}
	for _, mc := range first.Connections {
		seen[mc.ID] = Seen{mc.ID, mc.Chains}
	}
	r := &ConnectionReader{Known: func(id []byte) (Seen, bool) { s, ok := seen[string(id)]; return s, ok }}
	b.Run("all", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_, _ = c.Connections(context.Background())
		}
	})
	b.Run("known", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_, _ = r.Read(context.Background(), c)
		}
	})
}

// A kept answer has each string once and no spare room, and says the same.
func TestKeptAnswersAreTidy(t *testing.T) {
	const url = "https://www.example.com/a/path/longer/than/a/short/string/generate_204"
	node := func(name string) string {
		return `{"name":"` + name + `","type":"Socks5","udp":true,"alive":true,"history":[{"time":"2026-12-23T08:42:52Z","delay":56}],` +
			`"extra":{"` + url + `":{"alive":true,"history":[{"time":"2026-12-23T08:42:52Z","delay":56}]}}}`
	}
	const one, two = "a node with a name longer than thirty-two bytes, 1", "a node with a name longer than thirty-two bytes, 2"
	providers := `{"providers":{"p-a":{"name":"p-a","proxies":[` + node(one) + `,` + node(two) + `,` + node(one) + `]}}}`
	proxies := `{"proxies":{"G":{"name":"G","type":"Selector","all":["` + one + `","` + two + `","` + one + `"],"now":"` + two + `","history":[]}}}`

	var plain, tidy providersAnswer
	for _, v := range []*providersAnswer{&plain, &tidy} {
		if err := json.Unmarshal([]byte(providers), v); err != nil {
			t.Fatal(err)
		}
	}
	tidy.tidy()
	if !reflect.DeepEqual(plain, tidy) {
		t.Errorf("tidied, the providers say %+v, not %+v", tidy, plain)
	}
	ps := tidy.Providers["p-a"].Proxies
	key := func(p Proxy) string {
		for u := range p.Extra {
			return u
		}
		return ""
	}
	if unsafe.StringData(ps[0].Name) != unsafe.StringData(ps[2].Name) || unsafe.StringData(key(ps[0])) != unsafe.StringData(key(ps[1])) {
		t.Error("a string is held more than once")
	}
	if cap(ps) != 3 || cap(ps[0].History) != 1 || cap(ps[0].Extra[url].History) != 1 {
		t.Errorf("room for %d nodes and %d and %d tests, want 3, 1 and 1", cap(ps), cap(ps[0].History), cap(ps[0].Extra[url].History))
	}

	var a, b proxiesAnswer
	for _, v := range []*proxiesAnswer{&a, &b} {
		if err := json.Unmarshal([]byte(proxies), v); err != nil {
			t.Fatal(err)
		}
	}
	b.tidy()
	if !reflect.DeepEqual(a, b) {
		t.Errorf("tidied, the groups say %+v, not %+v", b, a)
	}
	g := b.Proxies["G"]
	if unsafe.StringData(g.All[0]) != unsafe.StringData(g.All[2]) || unsafe.StringData(g.All[1]) != unsafe.StringData(g.Now) || cap(g.All) != 3 {
		t.Error("a group holds a node's name more than once, or room for more nodes")
	}
}
