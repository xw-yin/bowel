package monitor

import (
	"cmp"
	"slices"
	"time"
	"unique"
)

// The ledger adds up what the polls and the log saw, by time: the bytes
// downloaded by group and by host, and the dials refused or failed. It
// keeps 10-second buckets for the last 10 minutes and minute buckets for
// the last 24 hours, in memory: a range reaches back no further than the
// monitor was made (Usage.Since says how far).
const (
	fineStep    = 10 * time.Second
	fineKeep    = 60 // 10 minutes
	coarseStep  = time.Minute
	coarseKeep  = 24 * 60
	bucketHosts = 60 // the busiest hosts a bucket keeps once it is full
)

// HostKey is a destination as the ledger counts it: the host, the program
// that went there, and the group it went through.
type HostKey struct{ Host, App, Group string }

// bucket is what one step of time carried. While it is under way its groups
// and hosts are counted in its ring's maps; once it is over they are lists
// of just their size, the hosts by handles: a day has 1440 of them, most
// with the same hosts, and as maps of strings they came to several MB.
type bucket struct {
	start   time.Time
	groups  []groupUse
	hosts   []hostUse
	missed  int64 // bytes of connections too short for a poll to see
	blocked int
	failed  int
}

type groupUse struct {
	group string
	bytes int64
}

type hostUse struct {
	host  unique.Handle[HostKey]
	bytes int64
}

type ring struct {
	step time.Duration
	keep int
	b    []bucket // oldest first
	// The last bucket's, which is under way.
	groups map[string]int64
	hosts  map[HostKey]int64
}

// at is the bucket now falls in, a new one when it is past the last.
func (r *ring) at(now time.Time) *bucket {
	start := now.Truncate(r.step)
	if n := len(r.b); n > 0 {
		if last := &r.b[n-1]; !start.After(last.start) {
			return last // a clock that went back counts in the last one
		}
		r.finish(&r.b[n-1])
	}
	if len(r.b) >= r.keep {
		// In place: the lists of the ones that go are let go of too.
		r.b = slices.Delete(r.b, 0, len(r.b)-r.keep+1)
	}
	r.b = append(r.b, bucket{start: start})
	return &r.b[len(r.b)-1]
}

// finish lists what the bucket under way counted: its busiest hosts, as a
// minute of many connections should not keep every host it saw for a day.
func (r *ring) finish(b *bucket) {
	if len(r.groups) > 0 {
		b.groups = make([]groupUse, 0, len(r.groups))
		for g, n := range r.groups {
			b.groups = append(b.groups, groupUse{g, n})
		}
	}
	if len(r.hosts) > 0 {
		all := make([]HostUse, 0, len(r.hosts))
		for k, n := range r.hosts {
			all = append(all, HostUse{k, n})
		}
		if len(all) > bucketHosts {
			slices.SortFunc(all, func(x, y HostUse) int { return cmp.Compare(y.Bytes, x.Bytes) })
			all = all[:bucketHosts]
		}
		b.hosts = make([]hostUse, len(all))
		for i, h := range all {
			b.hosts[i] = hostUse{unique.Make(h.HostKey), h.Bytes}
		}
	}
	// A map keeps the room of the most it held.
	if len(r.hosts) > 8*bucketHosts {
		r.hosts = nil
	}
	clear(r.groups)
	clear(r.hosts)
}

func (r *ring) add(now time.Time, k HostKey, n int64) {
	r.at(now)
	if r.groups == nil {
		r.groups = map[string]int64{}
	}
	if r.hosts == nil {
		r.hosts = map[HostKey]int64{}
	}
	r.groups[k.Group] += n
	r.hosts[k] += n
}

// since are the buckets that start at from or later.
func (r *ring) since(from time.Time) []bucket {
	i := len(r.b)
	for i > 0 && !r.b[i-1].start.Before(from) {
		i--
	}
	return r.b[i:]
}

type ledger struct {
	since        time.Time // when it started counting
	fine, coarse ring
}

func newLedger(now time.Time) ledger {
	return ledger{since: now, fine: ring{step: fineStep, keep: fineKeep}, coarse: ring{step: coarseStep, keep: coarseKeep}}
}

func (l *ledger) addBytes(now time.Time, k HostKey, n int64) {
	if n <= 0 {
		return
	}
	l.fine.add(now, k, n)
	l.coarse.add(now, k, n)
}

// addMissed counts bytes whose connection no poll saw: no group, host or
// program is known for them.
func (l *ledger) addMissed(now time.Time, n int64) {
	if n <= 0 {
		return
	}
	l.fine.at(now).missed += n
	l.coarse.at(now).missed += n
}

func (l *ledger) addBlocked(now time.Time) {
	l.fine.at(now).blocked++
	l.coarse.at(now).blocked++
}

func (l *ledger) addFailed(now time.Time) {
	l.fine.at(now).failed++
	l.coarse.at(now).failed++
}

// Usage is what a range of time carried.
type Usage struct {
	// Since is where the range starts: d before now, or when the monitor
	// started counting if that is later.
	Since   time.Time
	Groups  map[string]int64 // bytes downloaded, by group (chains[len-1])
	Hosts   []HostUse        // busiest first, at most the n asked for
	Missed  int64            // bytes downloaded that no group or host is known for
	Blocked int              // dials a rule refused
	Failed  int              // dials that failed
}

// HostUse is a destination's bytes in a range.
type HostUse struct {
	HostKey
	Bytes int64
}

// Usage adds up the last d (at most 24 hours), with its n busiest hosts
// (all of them for n < 0).
// Up to 10 minutes it counts 10-second buckets, beyond that minutes.
func (m *Monitor) Usage(d time.Duration, n int) Usage {
	return m.usageAt(time.Now(), d, n)
}

func (m *Monitor) usageAt(now time.Time, d time.Duration, n int) Usage {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.ledger.ring(d)
	from := now.Add(-d)
	u := Usage{Since: from, Groups: map[string]int64{}}
	if m.ledger.since.After(from) {
		u.Since = m.ledger.since
	}
	// A bucket counts if it starts in the range: a minute is the last six
	// 10-second buckets, the one under way among them.
	hosts := map[unique.Handle[HostKey]]int64{}
	in := r.since(from)
	for i := range in {
		b := &in[i]
		for _, g := range b.groups {
			u.Groups[g.group] += g.bytes
		}
		if n != 0 {
			for _, h := range b.hosts {
				hosts[h.host] += h.bytes
			}
		}
		u.Missed += b.missed
		u.Blocked += b.blocked
		u.Failed += b.failed
	}
	if len(in) > 0 { // the one under way
		for g, v := range r.groups {
			u.Groups[g] += v
		}
		if n != 0 {
			for k, v := range r.hosts {
				hosts[unique.Make(k)] += v
			}
		}
	}
	for k, v := range hosts {
		u.Hosts = append(u.Hosts, HostUse{k.Value(), v})
	}
	slices.SortFunc(u.Hosts, func(x, y HostUse) int {
		return cmp.Or(cmp.Compare(y.Bytes, x.Bytes), cmp.Compare(x.Host, y.Host))
	})
	if n >= 0 && len(u.Hosts) > n {
		u.Hosts = u.Hosts[:n]
	}
	return u
}

// Dials are the dials of the last d that a rule refused and that failed, as
// Usage counts them, for what is asked every second.
func (m *Monitor) Dials(d time.Duration) (blocked, failed int) {
	return m.dialsAt(time.Now(), d)
}

func (m *Monitor) dialsAt(now time.Time, d time.Duration) (blocked, failed int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	in := m.ledger.ring(d).since(now.Add(-d))
	for i := range in {
		blocked += in[i].blocked
		failed += in[i].failed
	}
	return blocked, failed
}

// ring is the one that counts a range of d.
func (l *ledger) ring(d time.Duration) *ring {
	if d <= fineStep*fineKeep {
		return &l.fine
	}
	return &l.coarse
}
