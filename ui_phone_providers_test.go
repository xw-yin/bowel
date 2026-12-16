package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestPhoneNodesMakeOnlyTheRowsInView: a source of 500 nodes, opened on a
// phone, made every row (about 15,000 elements on Android) and stalled the
// push. Only the rows in view are made: opening 500 makes about what 20 do.
func TestPhoneNodesMakeOnlyTheRowsInView(t *testing.T) {
	open := func(nodes int) (int, *ui.Tester) {
		u := viewingUI(nodes)
		u.page.Set("providers")
		tt := ui.NewTester(u.view, phoneW, phoneH)
		tt.Advance(time.Second)
		s0 := tt.Stats()
		if err := tt.Click("服务商 A"); err != nil {
			t.Fatalf("no source to open: %v: %q", err, tt.Texts())
		}
		tt.Advance(time.Second)
		return tt.Stats().Made - s0.Made, tt
	}
	few, _ := open(20)
	many, tt := open(500)
	if !tt.HasText("node 000") {
		t.Fatalf("no first node on the page: %q", tt.Texts())
	}
	if tt.HasText("node 499") {
		t.Errorf("the last of 500 nodes was made, far out of view")
	}
	t.Logf("opening 20 nodes made %d elements, 500 made %d", few, many)
	if many > few+200 {
		t.Errorf("opening 500 nodes made %d elements, 20 made %d: rows out of view are made", many, few)
	}
	shot(t, tt, "phone-nodes-500-top")

	// Scrolled down, the rows further on are made, to the last on screen.
	onScreen := func(s string) bool {
		r, ok := tt.Find(s)
		return ok && r.Y >= 0 && r.Y+r.H <= phoneH
	}
	mid := ui.Point{X: phoneW / 2, Y: phoneH / 2}
	for range 200 {
		if onScreen("node 499") {
			break
		}
		tt.Scroll(mid, 0, phoneH/2)
		tt.Advance(50 * time.Millisecond)
	}
	if !onScreen("node 499") {
		t.Errorf("scrolled to the end, the last node is not on screen: %q", tt.Texts())
	}
	shot(t, tt, "phone-nodes-500-end")
}

// TestPhoneNodesSayWhatTheListLacks: in the list, what it says around the
// nodes stays: how many the snapshot leaves out and the note under them,
// and in place of nodes that none matches.
func TestPhoneNodesSayWhatTheListLacks(t *testing.T) {
	for _, dark := range []bool{false, true} {
		suffix := map[bool]string{false: "", true: "-dark"}[dark]
		var u *UI
		open := func(name string) *ui.Tester {
			u = providersUIFixture(t)
			tt := ui.NewTesterWith(u.view, phoneW, phoneH, ui.TesterOptions{Dark: dark})
			phoneSettle(tt)
			if err := tt.Click(name); err != nil {
				t.Fatalf("no %s: %v: %q", name, err, tt.Texts())
			}
			phoneSettle(tt)
			return tt
		}
		tt := open("服务商 A")
		for range 20 {
			tt.Scroll(ui.Point{X: phoneW / 2, Y: phoneH / 2}, 0, phoneH/2)
			tt.Advance(50 * time.Millisecond)
		}
		phoneSettle(tt)
		if !tt.HasText("还有 37 个节点…") || !hasTextPart(tt, "慢或不稳") {
			t.Errorf("dark %v: no count of the nodes left out or no note: %q", dark, tt.Texts())
		}
		shot(t, tt, "phone-nodes-foot"+suffix)

		tt = open("服务商 B")
		u.prov.q.Set("zzz")
		phoneSettle(tt)
		if !tt.HasText("没有符合条件的节点。") || hasTextPart(tt, "还有 ") {
			t.Errorf("dark %v: with no node matching, the list doesn't say so: %q", dark, tt.Texts())
		}
		shot(t, tt, "phone-nodes-none"+suffix)
	}
}
