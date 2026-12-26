package monitor

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/oboo/moho/internal/mihomo"
)

// A monitor whose poll skips what it knows of a connection ends up with
// what one that reads every answer in full does: over polls in which
// connections come, go, carry bytes and change groups.
func TestPollOfWhatIsKnown(t *testing.T) {
	var answer []byte
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(answer) }))
	defer s.Close()
	c := mihomo.NewTCP(strings.TrimPrefix(s.URL, "http://"), "")

	skips, reads := New(""), New("")
	for _, m := range []*Monitor{skips, reads} {
		m.SkipGroup = "PROBE"
		m.ledger = newLedger(time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC))
	}
	r := mihomo.ConnectionReader{Known: skips.known}
	rnd := rand.New(rand.NewPCG(5, 6))
	groups := []string{"媒体", "默认", "DIRECT", Reject, "PROBE"}
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	var live []mihomo.Connection
	var snap mihomo.Snapshot
	for n := range 200 {
		now = now.Add(time.Second)
		for range rnd.IntN(4) {
			mc := fakeConn(fmt.Sprintf("c%d-%d", n, len(live)), int64(rnd.IntN(500)), 1, now, "HK 01", groups[rnd.IntN(len(groups))])
			mc.Metadata.Host = fmt.Sprintf("<%d>.example", rnd.IntN(9)) // written with escapes
			live = append(live, mc)
		}
		for i := range live {
			d := int64(rnd.IntN(3) * 1000)
			live[i].Download += d
			live[i].Upload += d / 10
			snap.DownloadTotal += d + int64(rnd.IntN(50))
			if rnd.IntN(40) == 0 {
				live[i].Chains = []string{"US 02", "备用", live[i].Chains[len(live[i].Chains)-1]}
			}
		}
		if len(live) > 0 && rnd.IntN(3) == 0 {
			live = append(live[:0], live[1:]...)
		}
		snap.Connections = live
		var err error
		if answer, err = json.Marshal(snap); err != nil {
			t.Fatal(err)
		}
		full, err := c.Connections(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		reads.apply(full, now)
		part, err := r.Read(context.Background(), c)
		if err != nil {
			t.Fatal(err)
		}
		skips.apply(part, now)
		if got, want := skips.Conns(), reads.Conns(); !reflect.DeepEqual(got, want) {
			t.Fatalf("poll %d: connections\n%+v\nwant\n%+v", n, got, want)
		}
		if got, want := skips.Now(), reads.Now(); !reflect.DeepEqual(got, want) {
			t.Fatalf("poll %d: %+v, want %+v", n, got, want)
		}
	}
	if got, want := skips.Events(0), reads.Events(0); !reflect.DeepEqual(got, want) || len(got) == 0 {
		t.Errorf("events\n%+v\nwant\n%+v", got, want)
	}
	if got, want := skips.usageAt(now, time.Hour, 10), reads.usageAt(now, time.Hour, 10); !reflect.DeepEqual(got, want) || len(got.Hosts) == 0 {
		t.Errorf("usage\n%+v\nwant\n%+v", got, want)
	}
}
