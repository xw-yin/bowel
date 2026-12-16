package main

import (
	"bytes"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestSetupTurn: the world is turned so that the places are beside the
// steps, wherever they are, and not at all when there are none.
func TestSetupTurn(t *testing.T) {
	if got := setupTurn(nil, 1000, 1000, .62, .93); got != setupMapLon {
		t.Errorf("no places: turned to %v", got)
	}
	for name, places := range map[string][]Place{
		"East Asia":   {{City: "香港", Lat: 22.3, Lon: 114.2}, {City: "东京", Lat: 35.7, Lon: 139.7}},
		"Europe":      {{City: "伦敦", Lat: 51.5, Lon: -.1}, {City: "法兰克福", Lat: 50.1, Lon: 8.7}},
		"America":     {{City: "洛杉矶", Lat: 34, Lon: -118.2}, {City: "纽约", Lat: 40.7, Lon: -74}},
		"the Pacific": {{City: "奥克兰", Lat: -36.8, Lon: 174.8}, {City: "檀香山", Lat: 21.3, Lon: -157.9}},
	} {
		mid := setupTurn(places, 1000, 1000, .62, .93)
		for _, pl := range places {
			if x := .5 + wrap180(pl.Lon-mid)/360; x < .62 || x > .93 {
				t.Errorf("%s: %s is at %.2f of the width", name, pl.City, x)
			}
		}
	}
}

// TestSetupPlaces: the place with the most nodes first, one unknown left out.
func TestSetupPlaces(t *testing.T) {
	at := func(city string) NodeView {
		return NodeView{Where: Located{Place: &Place{City: city, Lat: 1, Lon: 1}}}
	}
	got := setupPlaces([]NodeView{at("东京"), {}, at("香港"), at("香港")})
	if len(got) != 2 || got[0].City != "香港" || got[1].City != "东京" {
		t.Errorf("places: %v", got)
	}
}

// TestSetupWorld: at every size the world is drawn once the logo has come
// apart, changes as nodes come, rests when nothing happens, and is drawn
// neither on the steps nor, with a phone's keyboard up, at all.
func TestSetupWorld(t *testing.T) {
	for _, sz := range [][2]float32{{1060, 760}, {960, 660}, {1800, 1000}, {744, 1133}, {390, 844}} {
		u := setupFixture(t)
		tt := ui.NewTester(u.view, sz[0], sz[1])
		tt.Advance(5 * time.Second)
		before := bytes.Clone(tt.Image().Pix)
		tt.Advance(3 * time.Second)
		if !bytes.Equal(before, tt.Image().Pix) {
			t.Errorf("%v: it does not come to rest", sz)
		}
		img := tt.Image()
		lede, ok := tt.Find("添加一个节点来源，就可以开始使用。")
		if !ok {
			t.Fatalf("%v: no words: %q", sz, tt.Texts())
		}
		k := float32(img.Bounds().Dx()) / sz[0]
		marks := func(r ui.Rect) int { // pixels unlike the paper
			n := 0
			paper := img.RGBAAt(int(2*k), int(2*k))
			for y := int(r.Y * k); y < int((r.Y+r.H)*k); y++ {
				for x := int(r.X * k); x < int((r.X+r.W)*k); x++ {
					if c := img.RGBAAt(x, y); int(paper.R)-int(c.R) > 12 {
						n++
					}
				}
			}
			return n
		}
		if n := marks(ui.Rect{X: 0, Y: 60, W: sz[0], H: lede.Y - 180}); sz[0] > 400 && n < 500 {
			t.Errorf("%v: no world over the steps: %d", sz, n)
		}
		if n := marks(ui.Rect{X: lede.X, Y: lede.Y + lede.H + 6, W: lede.W, H: 14}); n > 0 {
			t.Errorf("%v: the world runs through the steps: %d", sz, n)
		}
		setupSources(u)
		tt.Frame()
		tt.Advance(3 * time.Second)
		shot(t, tt, "setup-world-"+itoa(int(sz[0])))
		if bytes.Equal(before, tt.Image().Pix) {
			t.Errorf("%v: nothing lit up", sz)
		}
		noUntracked(t, tt)
	}
	// A phone's keyboard leaves the strip no room.
	if _, _, _, ok := setupBox(ui.Rect{W: 390, H: 844}, true, 100); ok {
		t.Errorf("a world in 40 DIPs")
	}
}

// TestSetupSourceDuringTheOpening: a source there before the logo has come
// apart neither breaks the drawing nor loses the places.
func TestSetupSourceDuringTheOpening(t *testing.T) {
	u := setupFixture(t)
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(1100 * time.Millisecond)
	setupSources(u)
	tt.Frame()
	tt.Resize(900, 700)
	tt.Advance(300 * time.Millisecond)
	tt.Resize(390, 844)
	tt.Advance(3 * time.Second)
	if !tt.HasText("来自 服务商 A") {
		t.Errorf("no second step: %q", tt.Texts())
	}
}

// TestSetupLogoDots: the logo's dots are on it, as many at any size, under
// the water at the start and all up at the end.
func TestSetupLogoDots(t *testing.T) {
	small, _ := setupLogoDots(ui.Rect{W: 200, H: 200})
	large, pitch := setupLogoDots(ui.Rect{W: 800, H: 800})
	if len(small) != len(large) || len(large) < 500 || pitch <= 0 {
		t.Fatalf("%d dots small, %d large, %v apart", len(small), len(large), pitch)
	}
	for i, d := range large {
		if d.x < 0 || d.x > 800 || d.y < 0 || d.y > 800 {
			t.Fatalf("dot %d at %v", i, d)
		}
		if up, _, _ := d.rise(0); up > .05 {
			t.Errorf("dot %v is %.2f up at the start", d, up)
		}
		if up, below, _ := d.rise(1); up < .3 || below > 1.6 {
			t.Errorf("dot %v is %.2f up at the end", d, up)
		}
	}
	if none, _ := setupLogoDots(ui.Rect{}); len(none) != 0 {
		t.Errorf("%d dots in no room", len(none))
	}
}

// TestSetupTurnsOn: the second step's one button takes over, and says so
// while it does.
func TestSetupTurnsOn(t *testing.T) {
	u := setupFixture(t)
	setupSources(u)
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(3 * time.Second)
	for _, s := range []string{"系统代理", "TUN"} {
		if tt.HasText(s) {
			t.Errorf("the second step still asks about %s", s)
		}
	}
	if b, ok := tt.AccessNamed("开启 Bowel"); !ok || b.Role != ui.RoleButton {
		t.Fatalf("no button: %q", tt.Texts())
	}
	u.editSnap(func(s *Snapshot) { s.Pending = []string{"entry:sys"} })
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText("正在开启…") {
		t.Errorf("it does not say it is turning on: %q", tt.Texts())
	}
	noUntracked(t, tt)
}
