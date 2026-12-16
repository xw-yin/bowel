package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// asTVWindow runs the test on a TV, which shows a tablet's pages by its
// remote.
func asTVWindow(t *testing.T) {
	onTablet(t)
	onTV = true
	t.Cleanup(func() { onTV = false })
}

// TestTVWindow: a TV shows the tablet's pages, 总控 and 路由组 among them.
func TestTVWindow(t *testing.T) {
	asTVWindow(t)
	for _, pg := range []string{"home", "activity", "providers", "routes", "settings"} {
		u := fixtureUI()
		tt := ui.NewTester(u.view, 960, 540)
		tt.Advance(time.Second)
		u.page.Set(pg)
		if pg == "routes" {
			u.openGroup("ai")
		}
		tt.Advance(time.Second)
		if u.shell != "tablet" {
			t.Fatalf("%s: shell %q", pg, u.shell)
		}
		shot(t, tt, "tvw-"+pg)
		noUntracked(t, tt)
		tt.Close()
	}
}
