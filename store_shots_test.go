package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// TestStoreShots renders the app's screens for the App Store, as an iPhone
// and an iPad draw them, in each of the interface's languages, when
// BOWEL_STORE_SHOTS names a directory:
//
//	BOWEL_STORE_SHOTS=/tmp/store CGO_ENABLED=0 go test -run StoreShots .
//
// BOWEL_STORE_SHOTS_LANG renders one language alone.
func TestStoreShots(t *testing.T) {
	dir := os.Getenv("BOWEL_STORE_SHOTS")
	if dir == "" {
		t.Skip("BOWEL_STORE_SHOTS not set")
	}
	asIOS(t)
	defer func(on bool) { tabletTest = on }(tabletTest)
	tabletTest = true
	defer i18n.Set("zh")
	for _, lang := range i18n.Languages {
		if only := os.Getenv("BOWEL_STORE_SHOTS_LANG"); only != "" && only != lang {
			continue
		}
		i18n.Set(lang)
		for _, dev := range storeDevices {
			out := filepath.Join(dir, lang, dev.name)
			if err := os.MkdirAll(out, 0o755); err != nil {
				t.Fatal(err)
			}
			for _, sc := range storeScenes {
				saveShot(t, filepath.Join(out, sc.name+".png"), storeScreen(dev, sc))
			}
		}
	}
}

// storeDevices are the screens App Store Connect asks for, in points.
var storeDevices = []storeDevice{
	{"iphone", 402, 874, 3, 20, 20}, // 1206×2622, a Dynamic Island's medium display
	{"ipad", 1032, 1376, 2, 20, 16}, // 2064×2752, 13 inches
}

type storeDevice struct {
	name        string
	w, h, scale float32
	top, bottom float32 // what the system covers, kept small: the picture has no status bar
}

type storeScene struct {
	name string
	skin string
	dark bool
	open func(u *UI, tt *ui.Tester, phone bool)
}

var storeScenes = []storeScene{
	{"1-home", "paper", false, nil},
	{"2-groups", "paper", false, func(u *UI, _ *ui.Tester, phone bool) {
		if phone {
			u.phoneOpenCell("routes", "media")
		} else {
			u.openRoutes("media", "")
		}
	}},
	{"3-activity", "paper", false, func(u *UI, _ *ui.Tester, _ bool) { u.page.Set("activity") }},
	{"4-providers", "paper", false, func(u *UI, _ *ui.Tester, _ bool) { u.page.Set("providers") }},
	{"5-dark", "obsidian", true, nil},
}

// storeScreen draws one screen of the demo.
func storeScreen(dev storeDevice, sc storeScene) image.Image {
	clear(phoneSheets)
	u := siteUI()
	short := strings.NewReplacer(" IPLC", "")
	u.editSnap(func(s *Snapshot) {
		s.Settings = settings.Defaults.Clone()
		skinPick(&s.Settings, sc.skin)
		s.You = &Located{Place: &Place{Country: "KR", City: "首尔", Flag: "🇰🇷", Lat: 37.57, Lon: 126.98}, Source: "probe"}
		s.Providers = s.Providers[:3]
		s.Providers[0].Usage.Expire = time.Now().Add(48 * 24 * time.Hour).Unix()
		b := &s.Providers[1]
		b.Usage, b.Warn, b.UpdatedAt = &Usage{Download: 62 << 30, Total: 200 << 30}, "", time.Now().Add(-3*time.Hour)
		s.Nodes = slices.Clone(s.Nodes[:7])
		slow := &s.Nodes[4] // the demo's one that times out
		slow.Delay, slow.History = 96, []int{96, 101, 94, 99, 96, 104, 95, 96, 98, 93}
		s.Settings.Routing.SetStrategy("ai", routes.ModeFixed, s.Nodes[6].Name)
		s.Settings.Routing.SetStrategy("media", routes.ModeFixed, s.Nodes[5].Name)
		replaceWords(s, short)
	})
	conns := storeConns()
	shotWords(&conns)
	replaceWords(&conns, short)
	u.act.apply(conns, nil)
	for i := range 90 {
		t := storeTick(i)
		shotWords(&t)
		replaceWords(&t, short)
		u.tick.Set(t)
		u.home.pushTick(t)
	}
	tt := ui.NewTesterWith(u.view, dev.w, dev.h, ui.TesterOptions{Dark: sc.dark, ReduceMotion: true})
	tt.SetScale(dev.scale)
	tt.SetInsets(dev.top, 0, dev.bottom, 0)
	phoneSettle(tt)
	if sc.open != nil {
		sc.open(u, tt, dev.name == "iphone")
		phoneSettle(tt)
	}
	return tt.Image()
}

// storeConns are connections as an iPhone knows them, of no app, to names
// kept for examples: a store's pictures show no one else's.
func storeConns() []Conn {
	out := make([]Conn, 0, len(storeSites))
	for i, s := range storeSites {
		c := Conn{ID: fmt.Sprintf("s%02d", i+1), Host: s.host, IP: fmt.Sprintf("203.0.113.%d", 10+i), Port: 443, Network: s.net,
			Rule: "DOMAIN-SUFFIX", Payload: routes.Site(s.host), Route: s.route, Node: s.node,
			Down: s.down, Up: s.down / 40, DownRate: s.rate, UpRate: s.rate / 20, Start: time.Now().Add(-s.age), Status: "active"}
		if s.route == routes.Default {
			c.Rule, c.Payload = "MATCH", ""
		}
		if c.Node == "" {
			c.Chain = []string{"DIRECT"}
		} else {
			c.Chain = []string{c.Node}
		}
		out = append(out, c)
	}
	return out
}

var storeSites = []struct {
	host, net, route, node string
	down, rate             int64
	age                    time.Duration
}{
	{"cdn.video.example", "tcp", "media", "新加坡 01", 117e6, 1.1e6, 61 * time.Second},
	{"registry.packages.example", "tcp", "dev", "东京 01", 398e6, 220e3, 40 * time.Second},
	{"meet.calls.example", "udp", "default", "香港 02", 14e6, 180e3, 22 * time.Minute},
	{"www.video.example", "tcp", "media", "新加坡 01", 50.6e6, 160e3, 3 * time.Minute},
	{"api.assistant.example", "tcp", "ai", "洛杉矶 VPS", 2.2e6, 84e3, 12 * time.Second},
	{"nas.home.example", "tcp", "direct", "", 5.8e6, 64e3, 6 * time.Minute},
	{"audio.music.example", "tcp", "media", "新加坡 01", 19e6, 41e3, 7 * time.Minute},
	{"chat.assistant.example", "tcp", "ai", "洛杉矶 VPS", 620e3, 22e3, 9 * time.Minute},
	{"push.team.example", "tcp", "default", "香港 03 IPLC", 430e3, 12e3, 2 * time.Hour},
	{"git.code.example", "tcp", "dev", "东京 01", 1.4e6, 9e3, 4 * time.Minute},
	{"www.news.example", "udp", "default", "香港 03 IPLC", 920e3, 3e3, 90 * time.Second},
	{"photos.cloud.example", "tcp", "default", "香港 02", 3.1e6, 2.2e3, 38 * time.Minute},
	{"printer.home.example", "tcp", "direct", "", 88e3, 900, 25 * time.Minute},
}

// storeTick is the demo's traffic at second i as an iPhone counts it: by
// site (tickApp, eventWords), to the same names as storeConns.
func storeTick(i int) Tick {
	// Two waves of their own for each group, so that it looks like use.
	w := func(base, p, q float64) int64 {
		x := float64(i)
		return int64(base * (1 + .45*math.Sin(x/p) + .22*math.Sin(x/q+p)))
	}
	t := fixtureTick(i)
	t.ByRoute = map[string]int64{"default": w(3.6e5, 9, 3.1), "ai": w(1.2e5, 5, 2.3), "media": w(1.2e6, 13, 4.7), "dev": w(2.2e5, 7, 2.9), "direct": w(7e4, 6, 2.1)}
	t.Down, t.Up, t.Failed, t.Active = 0, w(9e4, 5, 2.7), 0, len(storeSites)
	for _, v := range t.ByRoute {
		t.Down += v
	}
	sites := map[string]*AppRate{}
	t.Apps, t.Routes, t.Events = nil, map[string]RouteTick{}, nil
	for _, s := range storeSites {
		site := tickApp("", s.host)
		a := sites[site]
		if a == nil {
			a = &AppRate{App: site, Host: s.host, Route: s.route}
			sites[site] = a
		}
		a.Down, a.Up, a.Conns = a.Down+s.rate, a.Up+s.rate/20, a.Conns+1
		rt := t.Routes[s.route]
		rt.Conns++
		rt.Up += s.rate / 20
		t.Routes[s.route] = rt
		t.Events = append(t.Events, Event{Time: demoNow().Add(-time.Duration(3*len(t.Events)) * time.Second), Text: eventWords("", s.host), Route: s.route, Node: s.node})
	}
	for _, a := range sites {
		t.Apps = append(t.Apps, *a)
	}
	t.Apps = topApps(t.Apps)
	for id, rt := range t.Routes {
		for _, a := range t.Apps {
			if a.Route == id {
				rt.Apps = append(rt.Apps, a)
			}
		}
		t.Routes[id] = rt
	}
	t.Notes = slices.DeleteFunc(slices.Clone(t.Notes), func(n Note) bool { return n.Kind == noteFail || n.Bad })
	for i, n := range t.Notes {
		if n.Kind == noteTakeover {
			t.Notes[i].Name = "tun"
		}
	}
	return t
}

func saveShot(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// TestStoreListing holds the App Store's texts (mobile/ios/store) to what
// App Store Connect takes, and to what App Review refuses: a price, another
// system's name, another app's.
func TestStoreListing(t *testing.T) {
	files, _ := filepath.Glob("mobile/ios/store/listing.*.md")
	if len(files) != len(i18n.Languages) {
		t.Fatalf("%d listings, want one for each of the interface's %d languages", len(files), len(i18n.Languages))
	}
	limits := map[string]int{"Name": 30, "Subtitle": 30, "Promotional text": 170, "Keywords": 100, "Description": 4000}
	refused := regexp.MustCompile(`(?i)[$¥€£]\s?\d|\bfree\b|免费|免費|無料|android|windows|macos|shadowrocket|surge|quantumult|stash|loon`)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for _, part := range strings.Split(string(b), "\n## ")[1:] {
			head, text, _ := strings.Cut(part, "\n")
			text = strings.TrimSpace(text)
			n := utf8.RuneCountInString(text)
			if head == "Keywords" {
				n = len(text) // counted in bytes
			}
			if limit, ok := limits[head]; !ok || n == 0 || n > limit {
				t.Errorf("%s: %s is %d long, of %d", f, head, n, limit)
			}
			if bad := refused.FindString(text); bad != "" {
				t.Errorf("%s: %s says %q", f, head, bad)
			}
			got[head] = true
		}
		if len(got) != len(limits) {
			t.Errorf("%s has %v", f, got)
		}
	}
}

// TestIOSPermissionTexts holds what iOS says when it asks for the camera or
// the local network to the interface's languages: a text in resources/ios for
// each, the English one also mygo.json's, for a system in any other language.
func TestIOSPermissionTexts(t *testing.T) {
	b, err := os.ReadFile("mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		IOS struct {
			InfoPlist map[string]any `json:"infoPlist"`
		} `json:"ios"`
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		t.Fatal(err)
	}
	asked := map[string]string{}
	for k, v := range cfg.IOS.InfoPlist {
		if text, ok := v.(string); ok && strings.HasSuffix(k, "UsageDescription") {
			asked[k] = text
		}
	}
	if len(asked) == 0 {
		t.Fatal("mygo.json asks for nothing on iOS")
	}
	folders := map[string]string{"zh": "zh-Hans", "zh-Hant": "zh-Hant", "en": "en", "ja": "ja"}
	line := regexp.MustCompile(`(?m)^"(\w+)" = "([^"]+)";$`)
	for _, lang := range i18n.Languages {
		f := filepath.Join("resources/ios", folders[lang]+".lproj", "InfoPlist.strings")
		b, err := os.ReadFile(f)
		if err != nil {
			t.Errorf("%s: %v", lang, err)
			continue
		}
		got := map[string]string{}
		for _, m := range line.FindAllStringSubmatch(string(b), -1) {
			got[m[1]] = m[2]
		}
		for k, text := range asked {
			if got[k] == "" || lang == "en" && got[k] != text {
				t.Errorf("%s says %q for %s, mygo.json %q", f, got[k], k, text)
			}
		}
		if len(got) != len(asked) {
			t.Errorf("%s has %d texts, mygo.json asks for %d", f, len(got), len(asked))
		}
	}
}
