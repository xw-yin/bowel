package main

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestHoldOrder(t *testing.T) {
	type row struct {
		id   string
		rate int
	}
	id := func(r row) string { return r.id }
	prev := []row{{"a", 3}, {"b", 2}, {"c", 1}}
	// Sorted again, c leads, b is gone and d came: a and c keep their
	// places, with their new numbers, and d follows them.
	sorted := []row{{"c", 9}, {"d", 5}, {"a", 1}}
	got := holdOrder(sorted, prev, id)
	want := []row{{"a", 1}, {"c", 9}, {"d", 5}}
	if !slices.Equal(got, want) {
		t.Errorf("holdOrder = %v, want %v", got, want)
	}
	if got := holdOrder(sorted, nil, id); !slices.Equal(got, sorted) {
		t.Errorf("with nothing held: %v", got)
	}
}

// 连接, sorted by rate, holds its rows still under the pointer as the
// rates change, and sorts again once the pointer leaves.
func TestActivityHoldsOrderUnderPointer(t *testing.T) {
	u := actUI(t)
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	first, last := "rr3---sn-i3b7kn.googlevideo.com", "www.youtube.com"
	if !above(tt, first, last) {
		t.Fatalf("not sorted by rate: %v", ys(tt, first, last))
	}
	// youtube's rate jumps past googlevideo's.
	bump := func() {
		conns := slices.Clone(u.act.conns.Peek())
		for i := range conns {
			if conns[i].Host == last {
				conns[i].DownRate = 50 << 20
			}
		}
		u.act.apply(conns, nil)
		tt.Advance(time.Second)
	}
	box, _ := findPart(tt, "registry-1.docker.io")
	tt.MoveTo(ui.Point{X: box.X, Y: box.Y + box.H/2})
	tt.Advance(time.Second)
	bump()
	if !u.act.hold.Peek() || !above(tt, first, last) {
		t.Errorf("under the pointer the rows moved: hold %v, %v", u.act.hold, ys(tt, first, last))
	}
	tt.MoveTo(ui.Point{X: 500, Y: 40})
	tt.Advance(time.Second)
	tt.Advance(time.Second)
	if u.act.hold.Peek() || !above(tt, last, first) {
		t.Errorf("the pointer left and the rows were not sorted again: hold %v, %v", u.act.hold, ys(tt, last, first))
	}
	// Under the pointer, a click on a column still sorts by it.
	tt.MoveTo(ui.Point{X: box.X, Y: box.Y + box.H/2})
	tt.Advance(time.Second)
	if err := clickHead(tt, "时长"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if rows := u.actFiltered(); u.act.sort.Peek() != "dur" || rows[0].App != "Slack" {
		t.Errorf("时长 under the pointer: sort %q, %s first", u.act.sort, rows[0].App)
	}
	noUntracked(t, tt)
}

// A table's numbers end where their column's name ends, and a cell cut
// short shows whole in a tooltip.
func TestActivityTableAlignsAndShowsWhatItCuts(t *testing.T) {
	u := actUI(t)
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	headEnd := func(name string) float32 {
		for _, a := range tt.AccessAll() {
			if a.Role == ui.RoleButton && a.Name == name {
				return a.Bounds.X + a.Bounds.W
			}
		}
		t.Fatalf("no head %q", name)
		return 0
	}
	for _, c := range []struct{ head, cell string }{{"下载", "380 MB"}, {"速率", "215 KB/s"}, {"时长", "40s"}} {
		box, ok := tt.Find(c.cell)
		if !ok {
			t.Fatalf("no %q", c.cell)
		}
		if d := headEnd(c.head) - (box.X + box.W); d < -1 || d > 1 {
			t.Errorf("%s ends %v from its head %s", c.cell, d, c.head)
		}
	}
	count := func(s string) (n int) {
		for _, x := range tt.Texts() {
			if x == s {
				n++
			}
		}
		return n
	}
	for _, c := range []struct {
		name string
		tip  bool
	}{{"com.apple.WebKit.Networking", true}, {"Docker", false}} {
		name, tip := c.name, c.tip
		box, ok := tt.Find(name)
		if !ok {
			t.Fatalf("no %q", name)
		}
		tt.MoveTo(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2})
		tt.Advance(2 * time.Second)
		if got := count(name) == 2; got != tip {
			t.Errorf("hovering %q: tooltip %v, want %v", name, got, tip)
		}
		tt.MoveTo(ui.Point{X: 500, Y: 40})
		tt.Advance(2 * time.Second)
	}
	noUntracked(t, tt)
}

// 设备's head stays where it is as the devices scroll under it.
func TestActivityDevicesHeadStays(t *testing.T) {
	u := gatewayFixture(t)
	now := time.Now()
	for i := range 40 {
		u.editSnap(func(s *Snapshot) {
			s.Devices = append(s.Devices, DeviceView{IP: fmt.Sprintf("192.168.31.%d", 100+i), Name: fmt.Sprintf("Device-%02d", i), Via: "auto", Online: true, Seen: now, Down: int64(i) << 20})
		})
	}
	u.page.Set("activity")
	u.act.showDevices()
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	head, ok := tt.Find("地址")
	if !ok {
		t.Fatalf("no head: %q", tt.Texts())
	}
	row, _ := tt.Find("Device-05")
	tt.MoveTo(ui.Point{X: 500, Y: 500})
	tt.Scroll(ui.Point{X: 500, Y: 500}, 0, 200)
	tt.Advance(time.Second)
	if h, _ := tt.Find("地址"); h != head {
		t.Errorf("the head moved from %v to %v", head, h)
	}
	if r, _ := tt.Find("Device-05"); r.Y >= row.Y {
		t.Errorf("the rows did not scroll: %v then %v", row, r)
	}
	noUntracked(t, tt)
}

// A route group's nodes keep the columns' names at the top as they scroll.
func TestNodeColumnsPin(t *testing.T) {
	u := fixtureUI()
	base := u.snap.Peek().Nodes[0]
	for i := range 40 {
		n := base
		n.Name, n.Display = fmt.Sprintf("extra-%02d", i), fmt.Sprintf("Extra %02d", i)
		u.editSnap(func(s *Snapshot) { s.Nodes = append(s.Nodes, n) })
	}
	u.home.x.Set("routes")
	u.home.sub.Set("ai")
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	if _, ok := tt.Find("Ping"); !ok {
		t.Fatalf("no column names: %q", tt.Texts())
	}
	tt.MoveTo(ui.Point{X: 450, Y: 600})
	for range 6 {
		tt.Scroll(ui.Point{X: 450, Y: 600}, 0, 300)
		tt.Advance(time.Second)
	}
	if _, ok := tt.Find("Extra 30"); !ok {
		t.Fatalf("the nodes did not scroll: %q", tt.Texts())
	}
	if _, ok := tt.Find("Ping"); !ok {
		t.Errorf("the column names scrolled away: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// Beside a tablet's rail (a 960 dp screen leaves about 880), 连接's
// columns all fit, 时长 whole, with the page's margin at the right: the
// table doesn't scroll sideways there.
func TestActivityTableFitsATablet(t *testing.T) {
	if w := actRowWidth(); w > 880-2*26 {
		t.Errorf("the rows need %v, more than the %v a tablet leaves", w, 880-2*26)
	}
	u := actUI(t)
	tt := ui.NewTester(u.view, 880, 700)
	tt.Advance(time.Second)
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Name == "时长" {
			if a.Bounds.W < actCols[9].w-1 || a.Bounds.X+a.Bounds.W > 880-26-actGap-actCols[10].w {
				t.Errorf("时长's head is at %v, cut or past the margin", a.Bounds)
			}
			return
		}
	}
	t.Fatal("no 时长 head")
	noUntracked(t, tt)
}
