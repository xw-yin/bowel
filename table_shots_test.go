package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// TestTableShots renders every table of the window in a few skins, light
// and dark, when BOWEL_TABLE_SHOTS names a directory, to compare the
// tables before and after a change:
//
//	BOWEL_TABLE_SHOTS=/tmp/tables go test -run TableShots .
func TestTableShots(t *testing.T) {
	dir := os.Getenv("BOWEL_TABLE_SHOTS")
	if dir == "" {
		t.Skip("BOWEL_TABLE_SHOTS not set")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	defer i18n.Set("zh")
	i18n.Set("zh")
	if l := os.Getenv("BOWEL_TABLE_SHOTS_LANG"); l != "" {
		i18n.Set(l)
	}
	tables := []struct {
		name string
		w, h int
		ui   func() *UI
		open func(u *UI, tt *ui.Tester)
	}{
		{"conns", 1060, 760, func() *UI { return actUI(t) }, nil},
		{"conns-narrow", 960, 660, func() *UI { return actUI(t) }, nil},
		{"conns-tablet", 880, 660, func() *UI { return actUI(t) }, nil},
		{"conns-open", 1060, 760, func() *UI { return actUI(t) }, func(u *UI, tt *ui.Tester) {
			b, _ := findPart(tt, "registry-1.docker.io")
			tt.ClickAt(ui.Point{X: b.X, Y: b.Y + b.H/2})
			tt.Advance(time.Second)
			b, _ = findPart(tt, "www.youtube.com")
			tt.MoveTo(ui.Point{X: b.X, Y: b.Y + b.H/2}) // a row under the pointer too
		}},
		{"logs", 1060, 760, func() *UI { return actUI(t) }, func(u *UI, tt *ui.Tester) { u.act.showLogs() }},
		{"devices", 1060, 760, func() *UI {
			u := gatewayFixture(t)
			now := time.Now()
			u.editSnap(func(s *Snapshot) {
				s.Devices = []DeviceView{
					{IP: "192.168.31.101", MAC: "a4:83:e7:01:02:03", Name: "Living-Room-TV", Via: "auto", Online: true, Conns: 3, Down: 6_100_000_000, Up: 41_000_000, Seen: now},
					{IP: "192.168.31.40", Via: "manual", Online: true, Conns: 7, Down: 1_300_000_000, Up: 90_000_000, Seen: now},
					{IP: "192.168.31.102", Name: "MiTV", Via: "auto", Seen: now.Add(-2 * time.Hour)},
				}
			})
			u.page.Set("activity")
			u.act.showDevices()
			return u
		}, nil},
		{"providers", 1060, 760, func() *UI { return providersUIFixture(t) }, nil},
		{"providers-narrow", 960, 660, func() *UI { return providersUIFixture(t) }, nil},
		{"traffic", 1060, 760, func() *UI {
			u := fixtureUI()
			u.hero.ana.spent.Set(fixtureSpent(time.Minute))
			u.home.x.Set("traffic")
			return u
		}, func(u *UI, tt *ui.Tester) {
			tt.Advance(time.Second)
			tt.Scroll(ui.Point{X: 600, Y: 480}, 0, 230)
			tt.Advance(time.Second)
			tt.MoveTo(ui.Point{X: 1, Y: 1})
		}},
		{"route-nodes", 1060, 760, fixtureUI, func(u *UI, tt *ui.Tester) { u.home.open("routes", "ai") }},
		{"route-nodes-scrolled", 1060, 760, fixtureUI, func(u *UI, tt *ui.Tester) {
			u.home.open("routes", "ai")
			tt.Advance(time.Second)
			tt.Scroll(ui.Point{X: 450, Y: 600}, 0, 260)
			tt.Advance(time.Second)
			tt.MoveTo(ui.Point{X: 1, Y: 1})
		}},
		{"route-rules", 1060, 760, fixtureUI, func(u *UI, tt *ui.Tester) { u.home.open("routes", "ai"); u.home.dtab.Set("rules") }},
	}
	looks := []struct {
		skin string
		dark bool
	}{{"paper", false}, {"paper", true}, {"obsidian", true}, {"riso", false}, {"phosphor", true}, {"dunhuang", false}}
	if s := os.Getenv("BOWEL_TABLE_SHOTS_ONLY"); s != "" {
		looks = looks[:2]
	}
	only := os.Getenv("BOWEL_TABLE_SHOTS_TABLE")
	for _, tb := range tables {
		if only != "" && !strings.Contains(only, tb.name) {
			continue
		}
		for _, lk := range looks {
			u := tb.ui()
			u.editSnap(func(s *Snapshot) { s.Settings = settings.Defaults.Clone(); skinPick(&s.Settings, lk.skin) })
			dark := lk.dark
			if f := skinByID(lk.skin).fixed(); f != "" {
				dark = f == "dark"
			}
			tt := ui.NewTesterWith(u.view, float32(tb.w), float32(tb.h), ui.TesterOptions{Dark: dark, ReduceMotion: true})
			tt.Advance(time.Second)
			if tb.open != nil {
				tb.open(u, tt)
				tt.Frame()
				tt.Advance(2 * time.Second)
			}
			name := tb.name + "-" + lk.skin
			if dark {
				name += "-dark"
			}
			f, err := os.Create(filepath.Join(dir, name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
			f.Close()
		}
	}
}
