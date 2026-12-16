package main

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The phone's lists keep the tables' rules (ui_table.go) where a touch
// list has use for them: rows hold still under a finger, the order they
// are in shows as a table's head shows it, numbers end at one edge, and
// text cut short shows whole on a long press.

// 连接 on a phone, sorted by rate, holds its rows still under a finger as
// the rates change, and sorts again once it lifts (the pointer leaves).
func TestPhoneConnsHoldUnderFinger(t *testing.T) {
	u := actUI(t)
	tt := ui.NewTester(u.view, phoneW, phoneH)
	phoneSettle(tt)
	if !u.act.phone {
		t.Fatal("390 wide is not a phone's layout")
	}
	first, last := "rr3---sn-i3b7kn", "www.youtube.com"
	if !above(tt, first, last) {
		t.Fatalf("not sorted by rate: %v", ys(tt, first, last))
	}
	bump := func() {
		conns := slices.Clone(u.act.conns.Peek())
		for i := range conns {
			if conns[i].Host == last {
				conns[i].DownRate = 50 << 20
			}
		}
		u.act.apply(conns, nil)
		phoneSettle(tt)
	}
	box, _ := findPart(tt, "registry-1.docker.io")
	tt.MoveTo(ui.Point{X: box.X, Y: box.Y + box.H/2})
	phoneSettle(tt)
	bump()
	if !u.act.hold.Peek() || !above(tt, first, last) {
		t.Errorf("under the finger the rows moved: hold %v, %v", u.act.hold.Peek(), ys(tt, first, last))
	}
	tt.MoveTo(ui.Point{X: 195, Y: 10})
	phoneSettle(tt)
	if u.act.hold.Peek() || !above(tt, last, first) {
		t.Errorf("the finger lifted and the rows were not sorted again: hold %v, %v", u.act.hold.Peek(), ys(tt, last, first))
	}
	// The rates end at one edge, as a table's numbers do.
	a, _ := findPart(tt, "1.05 MB/s")
	b, _ := findPart(tt, "215 KB/s")
	if a.W == 0 || b.W == 0 || math.Abs(float64(a.X+a.W-(b.X+b.W))) > 1 {
		t.Errorf("rates not right-aligned: %v %v", a, b)
	}
	noUntracked(t, tt)
}

// The order the phone's connections are in shows at the end of the
// result's line, the column's name and its arrow, and a tap on it opens
// the sort in the filter sheet.
func TestPhoneConnsSortMark(t *testing.T) {
	u := actUI(t)
	tt := ui.NewTester(u.view, phoneW, phoneH)
	phoneSettle(tt)
	title := actSortTitle("")
	r, ok := tt.Find(title)
	head, _ := findPart(tt, "个活跃连接")
	if !ok || r.Y > head.Y+head.H || r.Y+r.H < head.Y {
		t.Fatalf("no %q on the result's line %v: %v", title, head, r)
	}
	if err := tt.Click("排序：" + actSortLabel("", false)); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	if !u.act.pop.Peek() || u.act.popField.Peek() != actDimSort {
		t.Errorf("the mark opened pop %v field %q", u.act.pop.Peek(), u.act.popField.Peek())
	}
	noUntracked(t, tt)
}

// A source's nodes on a phone, sorted by delay, hold their order under a
// finger as a test comes in, and sort again once it lifts; the sort pill
// marks the order with its arrow.
func TestPhoneProviderNodesHold(t *testing.T) {
	clear(phoneSheets)
	u := providersUIFixture(t)
	tt := ui.NewTester(u.view, phoneW, phoneH)
	phoneSettle(tt)
	if err := tt.Click("服务商 A"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	u.prov.sortCol.Set("delay")
	u.prov.sortDir.Set(1)
	phoneSettle(tt)
	fast, slow := "香港 03 IPLC", "东京 01"
	if !above(tt, fast, slow) {
		t.Fatalf("not sorted by delay: %v", ys(tt, fast, slow))
	}
	if !tt.HasText("延迟") {
		t.Errorf("the sort pill doesn't say 延迟: %q", tt.Texts())
	}
	quicken := func() {
		u.editSnap(func(s *Snapshot) {
			for i, n := range s.Nodes {
				if n.Display == slow {
					s.Nodes[i].Delay = 5
				}
			}
		})
		phoneSettle(tt)
	}
	box, _ := tt.Find(fast)
	tt.MoveTo(ui.Point{X: box.X, Y: box.Y + box.H/2})
	phoneSettle(tt)
	quicken()
	if !u.prov.hold.Peek() || !above(tt, fast, slow) {
		t.Errorf("under the finger the nodes moved: hold %v, %v", u.prov.hold.Peek(), ys(tt, fast, slow))
	}
	tt.MoveTo(ui.Point{X: 195, Y: 5})
	phoneSettle(tt)
	if u.prov.hold.Peek() || !above(tt, slow, fast) {
		t.Errorf("the finger lifted and the nodes were not sorted again: hold %v, %v", u.prov.hold.Peek(), ys(tt, slow, fast))
	}
	noUntracked(t, tt)
}

// A device whose name is cut short shows it whole on a long press.
func TestPhoneDeviceLongPressShowsName(t *testing.T) {
	u := gatewayFixture(t)
	long := "Living-Room-TV-in-the-big-room-downstairs-by-the-window"
	u.editSnap(func(s *Snapshot) {
		s.Devices = []DeviceView{{IP: "192.168.31.101", Name: long, Via: "auto", Online: true, Down: 6_100_000_000, Up: 41_000_000, Seen: time.Now()}}
	})
	u.page.Set("activity")
	u.act.showDevices()
	tt := ui.NewTester(u.view, phoneW, phoneH)
	phoneSettle(tt)
	r, ok := findPart(tt, "Living-Room")
	if !ok {
		t.Fatalf("no device: %q", tt.Texts())
	}
	tt.FingerDown(ui.Point{X: r.X + 10, Y: r.Y + r.H/2})
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	tt.FingerUp(ui.Point{X: r.X + 10, Y: r.Y + r.H/2})
	tt.Frame()
	if !slices.ContainsFunc(tt.Texts(), func(s string) bool { return strings.Contains(s, long) }) {
		t.Errorf("a long press didn't show the whole name: %q", tt.Texts())
	}
	phoneSettle(tt)
	if u.act.devOpen.Peek() != "" {
		t.Errorf("the long press opened the device too")
	}
	noUntracked(t, tt)
}
