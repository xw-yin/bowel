package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The exit's name keeps one line in every view of the hero, so that it
// travels between them as one shape: a name that wrapped in a narrow view
// would change its shape on the way.
func TestHeroExitOneLine(t *testing.T) {
	onTablet(t)
	u := fixtureUI()
	const short, long = "香港 03 IPLC", "香港 03 IPLC 专线 · 低延迟"
	name := func(to string) {
		u.editSnap(func(s *Snapshot) {
			for i, n := range s.Nodes {
				if n.Display == short || n.Display == long {
					s.Nodes[i].Display = to
				}
			}
		})
	}
	tt := ui.NewTester(u.view, 1060, 760)
	for _, x := range []string{"", "hero", "takeover", "routes", "map", "apps", "traffic"} {
		name(short)
		u.home.x.Set(x)
		tt.Frame()
		tt.Advance(2 * time.Second)
		line, ok := tt.Find(short) // the hero is built first
		if !ok || line.X > 300 || line.Y > 200 {
			t.Errorf("%q: no exit name in the hero: %v", x, line)
			continue
		}
		name(long)
		tt.Frame()
		tt.Advance(2 * time.Second)
		r, ok := tt.Find(long)
		if !ok || r.X > 300 || r.Y > 200 {
			t.Errorf("%q: no long exit name in the hero: %v", x, r)
			continue
		}
		// A short name is a line: the long one is as tall.
		if r.H > line.H+1 {
			t.Errorf("%q: the exit's name is %.0f DIPs tall, a line is %.0f", x, r.H, line.H)
		}
	}
	noUntracked(t, tt)
}
