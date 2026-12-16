package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The pieces shared between views are all made through fly, stay,
// shareMark and shareBox, so that how they move is decided in one place:
// a Match written elsewhere would fly by rules of its own.
func TestSharedPiecesOneWay(t *testing.T) {
	files, err := filepath.Glob("ui_*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if f == "ui_home.go" || strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(b), "\n") {
			if strings.Contains(line, "ui.Transition{") && strings.Contains(line, "Match:") {
				t.Errorf("%s:%d: a Match of its own: use share, stay, shareMark or shareBox", f, i+1)
			}
		}
	}
}

// Between any two of the home's views, at any frame on the way, no shared
// piece shows its text stretched, whatever the boxes of the two views, and
// what flies is there once the cells are.
func TestSharedPiecesNeverStretch(t *testing.T) {
	var ids []string
	for _, c := range cells {
		ids = append(ids, c.id)
	}
	for _, on := range []bool{false, true} {
		u := fixtureUI()
		u.editSnap(func(s *Snapshot) { s.Takeover.On = on })
		tt := ui.NewTester(u.view, 1060, 760)
		tt.Advance(2 * time.Second)
		flown := map[any]bool{}
		move := func(to string) {
			from := u.home.x.Peek()
			u.home.x.Set(to)
			tt.Frame()
			for range 12 {
				for _, f := range tt.Flights() {
					flown[f.Match] = true
					if f.Text && abs32(f.ScaleX-f.ScaleY) > .001 {
						t.Errorf("takeover %v, %q to %q: %#v is scaled by %v across and %v down", on, from, to, f.Match, f.ScaleX, f.ScaleY)
					}
				}
				tt.Advance(40 * time.Millisecond)
			}
			tt.Advance(2 * time.Second)
			if fs := tt.Flights(); len(fs) > 0 {
				t.Errorf("takeover %v, %q to %q: %d pieces never land, %#v first", on, from, to, len(fs), fs[0].Match)
			}
		}
		for i, id := range ids {
			move(id) // from the board
			move(ids[(i+1)%len(ids)])
			move("")
		}
		for _, m := range []any{exitMatch{"default"}, speedMatch{}, kickMatch{"traffic"}} {
			if !flown[m] {
				t.Errorf("takeover %v: %#v never flew", on, m)
			}
		}
	}
}
