package monitor

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/oboo/moho/internal/mihomo"
)

// TestUsageRanges: the polls' bytes add up by group and host over a range
// of time, refused and failed dials are counted, and a range reaches back
// no further than the monitor counted.
func TestUsageRanges(t *testing.T) {
	m := New("")
	t0 := time.Date(2026, 12, 4, 12, 0, 0, 0, time.Local)
	m.ledger = newLedger(t0.Add(-2 * time.Hour))
	poll := func(at time.Time, conns ...mihomo.Connection) { m.apply(mihomo.Snapshot{Connections: conns}, at) }
	video := func(down int64) mihomo.Connection {
		c := fakeConn("v", down, 0, t0, "HK 01", "媒体")
		c.Metadata.Host = "video.example"
		return c
	}
	code := func(down int64) mihomo.Connection {
		c := fakeConn("c", down, 0, t0, "DIRECT")
		c.Metadata.Host = "code.example"
		c.Metadata.ProcessPath = "/usr/bin/git"
		return c
	}
	// Ninety minutes ago, then the last minute.
	old := t0.Add(-90 * time.Minute)
	poll(old, video(0))
	poll(old.Add(time.Second), video(5000))
	poll(t0.Add(-30*time.Second), video(5000), code(0))
	poll(t0.Add(-20*time.Second), video(7000), code(300))
	poll(t0, video(8000), code(400))
	m.addLog(mihomo.Log{Type: "info", Payload: "[TCP] 127.0.0.1:50567(curl) --> ad.example:80 match Domain(ad.example) using REJECT"}, t0)
	m.addLog(mihomo.Log{Type: "warning", Payload: "[TCP] dial 媒体 (match Match/) 127.0.0.1:50002 --> gone.example:443 error: i/o timeout"}, t0)

	u := m.usageAt(t0, time.Minute, 10)
	if u.Groups["媒体"] != 3000 || u.Groups["DIRECT"] != 400 || u.Blocked != 1 || u.Failed != 1 {
		t.Errorf("a minute: %+v", u)
	}
	if len(u.Hosts) != 2 || u.Hosts[0].Host != "video.example" || u.Hosts[0].App != "Safari" || u.Hosts[0].Group != "媒体" ||
		u.Hosts[1].Host != "code.example" || u.Hosts[1].App != "git" || u.Hosts[1].Bytes != 400 {
		t.Errorf("a minute's hosts: %+v", u.Hosts)
	}
	if !u.Since.Equal(t0.Add(-time.Minute)) {
		t.Errorf("a minute since %v", u.Since)
	}
	if u := m.usageAt(t0, time.Hour, 10); u.Groups["媒体"] != 3000 {
		t.Errorf("an hour: %+v", u)
	}
	u = m.usageAt(t0, 24*time.Hour, 10)
	if u.Groups["媒体"] != 8000 {
		t.Errorf("a day: %+v", u)
	}
	if !u.Since.Equal(t0.Add(-2 * time.Hour)) {
		t.Errorf("a day reaches back to %v, before the monitor counted", u.Since)
	}
	if u := m.usageAt(t0, time.Minute, 1); len(u.Hosts) != 1 {
		t.Errorf("n hosts: %+v", u.Hosts)
	}
}

// A day's buckets keep only their busiest hosts, and only a day of them.
func TestLedgerBounds(t *testing.T) {
	t0 := time.Date(2026, 12, 4, 0, 0, 0, 0, time.Local)
	l := newLedger(t0)
	for min := range 2 * coarseKeep {
		at := t0.Add(time.Duration(min) * time.Minute)
		for h := range 100 {
			l.addBytes(at, HostKey{Host: fmt.Sprint(h), Group: "g"}, int64(h+1))
		}
	}
	if len(l.coarse.b) != coarseKeep || len(l.fine.b) != fineKeep {
		t.Fatalf("kept %d minutes, %d fine buckets", len(l.coarse.b), len(l.fine.b))
	}
	for _, b := range l.coarse.b[:len(l.coarse.b)-1] {
		if len(b.hosts) != bucketHosts {
			t.Fatalf("a finished minute keeps %d hosts", len(b.hosts))
		}
		if !slices.ContainsFunc(b.hosts, func(h hostUse) bool { return h.host.Value() == HostKey{Host: "99", Group: "g"} }) {
			t.Fatal("the busiest host went")
		}
	}
}

// What a range adds up to is what was counted in its buckets, whether they
// are under way or over: checked against every single count, over a day and
// a half of traffic with gaps and a clock that steps back.
func TestUsageAddsUpWhatWasCounted(t *testing.T) {
	type count struct {
		at              time.Time
		k               HostKey
		n, missed       int64
		blocked, failed int
	}
	rnd := rand.New(rand.NewPCG(1, 2))
	t0 := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	m := New("")
	m.ledger = newLedger(t0)
	var all []count
	now := t0
	for range 20000 {
		switch rnd.IntN(200) {
		case 0:
			now = now.Add(time.Duration(rnd.IntN(3600)) * time.Second)
		case 1:
			now = now.Add(-2 * time.Second)
		default:
			now = now.Add(time.Duration(rnd.IntN(9000)) * time.Millisecond)
		}
		c := count{at: now}
		switch rnd.IntN(10) {
		case 0:
			m.ledger.addBlocked(now)
			c.blocked = 1
		case 1:
			m.ledger.addFailed(now)
			c.failed = 1
		case 2:
			c.missed = int64(rnd.IntN(1000))
			m.ledger.addMissed(now, c.missed)
		default:
			c.k = HostKey{Host: fmt.Sprint("h", rnd.IntN(20)), App: fmt.Sprint("a", rnd.IntN(2)), Group: fmt.Sprint("g", rnd.IntN(3))}
			c.n = int64(rnd.IntN(5000))
			m.ledger.addBytes(now, c.k, c.n)
		}
		all = append(all, c)
	}
	for _, d := range []time.Duration{time.Second, time.Minute, 10 * time.Minute, 11 * time.Minute, time.Hour, 23 * time.Hour} {
		step := coarseStep
		if d <= 10*time.Minute {
			step = fineStep
		}
		groups, hosts := map[string]int64{}, map[HostKey]int64{}
		var missed int64
		var blocked, failed int
		var bucket time.Time // the one a count went to: never one before the last
		for _, c := range all {
			if b := c.at.Truncate(step); b.After(bucket) {
				bucket = b
			}
			if bucket.Before(now.Add(-d)) {
				continue
			}
			if c.n > 0 {
				groups[c.k.Group] += c.n
				hosts[c.k] += c.n
			}
			missed, blocked, failed = missed+c.missed, blocked+c.blocked, failed+c.failed
		}
		u := m.usageAt(now, d, -1)
		if !maps.Equal(u.Groups, groups) || u.Missed != missed || u.Blocked != blocked || u.Failed != failed {
			t.Errorf("%v: %v, %d missed, %d blocked, %d failed; want %v, %d, %d, %d", d, u.Groups, u.Missed, u.Blocked, u.Failed, groups, missed, blocked, failed)
		}
		got := map[HostKey]int64{}
		for i, h := range u.Hosts {
			got[h.HostKey] = h.Bytes
			if i > 0 && h.Bytes > u.Hosts[i-1].Bytes {
				t.Fatalf("%v: host %d carried more than the one before it", d, i)
			}
		}
		if !maps.Equal(got, hosts) {
			t.Errorf("%v: hosts %v, want %v", d, got, hosts)
		}
		if b, f := m.dialsAt(now, d); b != blocked || f != failed {
			t.Errorf("%v: Dials says %d blocked, %d failed; want %d, %d", d, b, f, blocked, failed)
		}
	}
}

// A day of a busy computer, minutes of 60 hosts out of a thousand, is kept
// in a couple of MB: as maps of names it took seventeen.
func TestLedgerDayIsSmall(t *testing.T) {
	heap := func() uint64 {
		var s runtime.MemStats
		runtime.GC()
		runtime.GC() // the handles of hosts that went are let go of a cycle later
		runtime.ReadMemStats(&s)
		return s.HeapAlloc
	}
	before := heap()
	l := busyDay(time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC))
	size := int64(heap()) - int64(before)
	if len(l.coarse.b) != coarseKeep {
		t.Fatalf("%d minutes", len(l.coarse.b))
	}
	t.Logf("a day of traffic: %d KB", size>>10)
	if size > 3<<20 {
		t.Errorf("a day of traffic takes %d KB, want at most 3 MB", size>>10)
	}
	runtime.KeepAlive(l)
}

func busyDay(t0 time.Time) *ledger {
	l := newLedger(t0)
	rnd := rand.New(rand.NewPCG(3, 4))
	for s := 0; s < 24*3600; s += 10 {
		for range 20 {
			h := rnd.IntN(1000)
			k := HostKey{Host: fmt.Sprintf("cdn-%04d.media.example.com", h), App: fmt.Sprint("App ", h%12), Group: fmt.Sprint("Group ", h%5)}
			l.addBytes(t0.Add(time.Duration(s)*time.Second), k, int64(rnd.IntN(1<<20)))
		}
	}
	return &l
}
