package main

// Tests of the board's parts that need none of the other screens.

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestBoardLayout: the board's cells tile it; the open cell grows; in one
// column the open cell covers the page where it was scrolled to.
func TestBoardLayout(t *testing.T) {
	onTablet(t)
	u := snapUI()
	whole := u.layBoard(1060, 700, "", 0)
	if whole.column || whole.short {
		t.Fatalf("1060×700 is a column %v or short %v", whole.column, whole.short)
	}
	var area float32
	for i, b := range whole.final[:len(cells)] {
		if b.W <= 0 || b.H <= 0 || b.X < 0 || b.Y < 0 || b.X+b.W > 1060.5 || b.Y+b.H > 700.5 {
			t.Errorf("cell %s at %v, off the board", cells[i].id, b)
		}
		if b != whole.normal[i] {
			t.Errorf("cell %s at %v with none open, normal %v", cells[i].id, b, whole.normal[i])
		}
		area += b.W * b.H
	}
	if area > 1060*700 {
		t.Errorf("the cells overlap: %v of %v", area, 1060*700)
	}
	i := slices.IndexFunc(cells, func(c cell) bool { return c.id == "routes" })
	open := u.layBoard(1060, 700, "routes", 0)
	if o, n := open.final[i], open.normal[i]; o.W*o.H <= n.W*n.H {
		t.Errorf("open, 路由组 is %v, no larger than %v", o, n)
	}
	col := u.layBoard(600, 900, "map", 340)
	if !col.column || col.contentH < 900 {
		t.Fatalf("600×900: column %v, content %v tall", col.column, col.contentH)
	}
	m := slices.IndexFunc(cells, func(c cell) bool { return c.id == "map" })
	if want := (ui.Rect{Y: 340, W: 600, H: 900}); col.final[m] != want {
		t.Errorf("the open map in the column at %v, want %v", col.final[m], want)
	}
}

// TestEventKeysStay: an event keeps its key as newer ones come, and two
// alike in the same instant have keys of their own.
func TestEventKeysStay(t *testing.T) {
	at := time.Unix(1700000000, 0)
	a := Event{Time: at, Text: "curl → example.com"}
	b := Event{Time: at.Add(time.Second), Text: "Arc → googlevideo.com"}
	before := keyEvents([]Event{b, a, a})
	after := keyEvents([]Event{{Time: at.Add(2 * time.Second), Text: "new"}, b, a, a})
	for i, k := range before {
		if after[i+1].key != k.key {
			t.Errorf("event %d's key went from %q to %q", i, k.key, after[i+1].key)
		}
	}
	if before[1].key == before[2].key {
		t.Errorf("two alike events share the key %q", before[1].key)
	}
}

// TestRoutesCellFollowsSnapshot: 路由组 on the board shows each group's
// exit, and a group moved to another node shows the new one without the
// cell being made again.
func TestRoutesCellFollowsSnapshot(t *testing.T) {
	u := snapUI()
	// 拦截's words are 路由组's own page's (ui_routes.go).
	u.editSnap(func(s *Snapshot) {
		s.Routes = slices.DeleteFunc(s.Routes, func(r RouteView) bool { return r.Reject })
	})
	n, ok := u.node(u.route("ai").Node)
	if !ok {
		t.Fatal("the fixture's AI 服务 has no node")
	}
	tt := ui.NewTesterWith(func() { u.routesNormal(palette(), 360, 320) }, 360, 320, ui.TesterOptions{})
	tt.Advance(time.Second)
	if !tt.HasText("AI 服务") || !tt.HasText(n.Display) {
		t.Fatalf("no AI 服务 on %s: %q", n.Display, tt.Texts())
	}
	shot(t, tt, "home-routes-cell")
	// A node no group is on, so that its name is nowhere on the board yet.
	var other NodeView
	for _, c := range u.snap.Peek().Nodes {
		if !slices.ContainsFunc(u.snap.Peek().Routes, func(r RouteView) bool { return r.Node == c.Name }) && !tt.HasText(c.Display) {
			other = c
			break
		}
	}
	if other.Name == "" {
		t.Fatal("every node of the fixture's is on the board")
	}
	u.editSnap(func(s *Snapshot) {
		for i := range s.Routes {
			if s.Routes[i].ID == "ai" {
				s.Routes[i].Node = other.Name
			}
		}
	})
	tt.Advance(time.Second)
	if !tt.HasText(other.Display) {
		t.Errorf("AI 服务 moved to %s, the board still shows %q", other.Display, tt.Texts())
	}
	shot(t, tt, "home-routes-cell-moved")
	noUntracked(t, tt)
}
