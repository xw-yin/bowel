package main

// The demo state: the interface over a realistic snapshot with no core
// behind it. The tests draw it, the website's screenshots are of it, and
// bowel skin render --surface app shows a pack wearing it (skin_cli.go).

import (
	"fmt"
	"sync"
	"time"

	"github.com/oboo/moho/internal/routes"
)

// fixture is a realistic state for rendering the interface without a core.
func fixture() Snapshot {
	place := func(cc, city, flag string, lat, lon float64) *Place {
		return &Place{Country: cc, City: city, Flag: flag, Lat: lat, Lon: lon}
	}
	hk := place("HK", "香港", "🇭🇰", 22.3, 114.2)
	jp := place("JP", "东京", "🇯🇵", 35.7, 139.7)
	sg := place("SG", "新加坡", "🇸🇬", 1.3, 103.8)
	us := place("US", "洛杉矶", "🇺🇸", 34.05, -118.24)
	node := func(name, prov, typ string, delay int, pl *Place, src string) NodeView {
		h := []int{delay, delay + 8, delay - 5, delay + 3, delay, delay + 12, delay - 2, delay, delay + 4, delay - 6}
		if delay == 0 {
			h = []int{0, 0, 120, 0, 0}
		}
		return NodeView{Name: name + "​‹" + prov, Display: name, Provider: prov, Type: typ, UDP: true, Delay: delay, Tested: true, History: h,
			Where: Located{Place: pl, Source: src}}
	}
	nodes := []NodeView{
		node("香港 03 IPLC", "a", "Shadowsocks", 41, hk, "probe"),
		node("香港 02", "a", "Trojan", 64, hk, "probe"),
		node("香港 01", "b", "Trojan", 72, hk, "name"),
		node("东京 01", "a", "VMess", 118, jp, "probe"),
		node("东京 02", "a", "VMess", 0, jp, "name"),
		node("新加坡 01", "a", "Shadowsocks", 143, sg, "probe"),
		node("洛杉矶 VPS", "c", "Hysteria2", 168, us, "probe"),
		node("Relay-7 专线", "d", "VLESS", 212, nil, "unknown"),
	}
	return Snapshot{
		State: StateOK, Core: Core{State: "running", Version: "v1.19.33"}, Mode: "rule", RuleCount: 79,
		Takeover: Takeover{On: true, Port: 7899, System: Entry{Wanted: true, Status: "on"}, Tun: Entry{Status: "install"},
			Bypass: []string{"localhost", "127.0.0.1", "*.local", "192.168.0.0/16"}},
		Routes: []RouteView{
			{ID: "default", Name: "其他流量", Summary: "没命中任何规则的流量", Rules: 1, Auto: true, Node: nodes[0].Name, Share: .31},
			{ID: "ai", Name: "AI 服务", Summary: "OpenAI · Claude · Gemini · Perplexity 等", Rules: 26, Node: nodes[6].Name, Share: .08},
			{ID: "media", Name: "流媒体", Summary: "YouTube · Netflix · Spotify · Disney+ 等", Rules: 10, Node: nodes[5].Name, Share: .52},
			{ID: "dev", Name: "开发", Summary: "GitHub · npm · Docker · PyPI · Go 等", Rules: 24, Auto: true, Node: nodes[3].Name, Share: .04},
			{ID: "direct", Name: "直连", Summary: "国内网站 · 局域网", Rules: 4, Direct: true, Share: .05},
			{ID: "reject", Name: "拦截", Summary: "命中规则的连接会被拒绝", Direct: true, Reject: true},
		},
		Nodes: nodes,
		Exit:  &Exit{Node: nodes[0].Name, Where: nodes[0].Where},
		You:   &Located{Place: place("CN", "上海", "🇨🇳", 31.2, 121.5), Source: "probe"},
		Providers: []ProviderView{
			{ID: "a", Name: "服务商 A", Kind: "subscription", Source: "https://sub.example-a.com/…", Enabled: true, AutoUpdate: 12, AutoUpdateMinutes: 720, UpdatedAt: demoNow().Add(-10 * time.Minute), Usage: &Usage{Download: 31 << 30, Total: 100 << 30}, Nodes: 42},
			{ID: "b", Name: "服务商 B", Kind: "subscription", Source: "https://b.example.net/…", Enabled: true, UpdatedAt: demoNow().Add(-72 * time.Hour), Usage: &Usage{Download: 188 << 30, Total: 200 << 30}, Nodes: 18, Warn: "quota"},
			{ID: "c", Name: "自建 · 洛杉矶 VPS", Kind: "link", Enabled: true, Nodes: 1},
			{ID: "d", Name: "朋友分享的专线", Kind: "link", Enabled: true, Nodes: 1},
		},
	}
}

func fixtureTick(i int) Tick {
	w := func(base float64, p float64) int64 { return int64(base * (1 + .5*sinf(float64(i)/p))) }
	t := Tick{ByRoute: map[string]int64{"default": w(4e5, 9), "ai": w(1e5, 4), "media": w(7.2e5, 13), "dev": w(6e4, 3), "direct": w(7e4, 6)}, Up: w(6e4, 5),
		Active: 58, TodayDown: 2310 << 20, TodayUp: 186 << 20, MonthDown: 48 << 30,
		Apps: []AppRate{{App: "Arc", Host: "youtube.com", Route: "media", Down: 1210000, Conns: 18}, {App: "Docker", Host: "docker.io", Route: "dev", Down: 210000, Conns: 6},
			{App: "Claude", Host: "api.anthropic.com", Route: "ai", Down: 84000, Conns: 4}, {App: "Slack", Host: "slack.com", Route: "default", Down: 12000, Conns: 3}},
		Events: []Event{{Time: demoNow(), Text: "Arc → googlevideo.com", Route: "media", Node: "新加坡 01"}, {Time: demoNow(), Text: "Claude → api.anthropic.com", Route: "ai", Node: "洛杉矶 VPS"},
			{Time: demoNow(), Text: "git → github.com:22", Route: "dev", Node: "东京 01"}, {Time: demoNow(), Text: "Arc → x.com", Route: "default", Failed: true}}}
	for _, v := range t.ByRoute {
		t.Down += v
	}
	t.Failed, t.Blocked = 1, 1284
	t.Routes = map[string]RouteTick{
		"media": {Conns: 21, Up: t.Up / 3, Apps: t.Apps[:1]}, "dev": {Conns: 6, Up: t.Up / 6, Apps: t.Apps[1:2]},
		"ai": {Conns: 9, Up: t.Up / 6, Apps: t.Apps[2:3]}, "default": {Conns: 14, Up: t.Up / 6, Failed: 1, Apps: t.Apps[3:4]},
		"direct": {Conns: 8, Up: t.Up / 6},
	}
	ago := func(d time.Duration) time.Time { return demoNow().Add(-d) }
	t.Notes = []Note{
		{Time: ago(20 * time.Second), Kind: noteFail, Route: "default", Name: "x.com", From: "Arc", Bad: true},
		{Time: ago(2 * time.Minute), Kind: noteSwitch, Route: "media", Name: "新加坡 01", From: "香港 03"},
		{Time: ago(6 * time.Minute), Kind: noteSwitch, Route: "dev", Name: "东京 01", From: "东京 02", Bad: true},
		{Time: ago(11 * time.Minute), Kind: noteProvider, Name: "服务商 A", Added: 2, Removed: 1},
		{Time: ago(14 * time.Minute), Kind: noteTakeover, Name: "sys", On: true},
	}
	return t
}

// demoNow is the moment the demo's times are relative to: the wall clock,
// or a fixed instant while bowel skin render draws a cover, so the same
// pack gives the same bytes.
var demoNow = time.Now

var fontsOnce sync.Once

func sinf(x float64) float64 { return float64(float32(x) - float32(int(x/6.283))*6.283) } // cheap wobble

// fixtureUI is a UI over the fixture, with no app behind it, in the
// app's own fonts.
func fixtureUI() *UI {
	fontsOnce.Do(registerFonts)
	u := newUI(nil)
	u.snap.Set(fixture())
	for i := 0; i < 90; i++ {
		t := fixtureTick(i)
		u.tick.Set(t)
		u.home.pushTick(t)
	}
	return u
}

// demoConns are the demo's connections at now, their rates changing as real
// ones' do, for 活动 under load (debug.go's demo).
func demoConns(now time.Time) []Conn {
	apps := []string{"Arc", "Docker", "Claude", "git", "Slack"}
	hosts := []string{"rr4.googlevideo.com", "registry-1.docker.io", "api.anthropic.com", "github.com", "wss-primary.slack.com"}
	groups := []string{"media", "dev", "ai", "dev", "default"}
	nodes := []string{"新加坡 01", "东京 01", "洛杉矶 VPS", "东京 01", "香港 03 IPLC"}
	out := make([]Conn, 58)
	for i := range out {
		k := i % len(apps)
		rate := int64((i*7919+now.Second()*(i+3)*131)%900) << 10
		out[i] = Conn{ID: fmt.Sprint("demo", i), App: apps[k], Host: hosts[k], Port: 443, Network: "tcp", Rule: "DomainSuffix", Payload: hosts[k],
			Route: groups[k], Node: nodes[k], Chain: []string{nodes[k]}, Down: rate * int64(i+2), Up: rate, DownRate: rate, UpRate: rate / 9,
			Start: now.Truncate(time.Hour).Add(-time.Duration(i) * time.Minute), Status: "active"}
	}
	return out
}

// webKitPath is where the core says the WebKit networking process is, on
// macOS 27.2: under the system's cryptex, outside every app's bundle.
const webKitPath = "/System/Volumes/Preboot/Cryptexes/OS/System/Library/Frameworks/WebKit.framework/Versions/A/XPCServices/com.apple.WebKit.Networking.xpc/Contents/MacOS/com.apple.WebKit.Networking"

// actFixtureConns is a realistic set of connections for the activity page.
func actFixtureConns() []Conn {
	now := time.Now()
	type spec struct {
		app, proc, host, ip string
		port                int
		net, rule, payload  string
		route, node         string
		chain               []string
		down, up            int64
		rate                int64
		age                 time.Duration
		status, err         string
	}
	specs := []spec{
		{"Arc", "/Applications/Arc.app/Contents/MacOS/Arc", "rr3---sn-i3b7kn.googlevideo.com", "142.250.66.78", 443, "tcp", "GEOSITE", "youtube", "media", "新加坡 01", []string{"流媒体", "新加坡 01"}, 117e6, 1.1e6, 1.05e6, 61 * time.Second, "active", ""},
		{"Arc", "/Applications/Arc.app/Contents/MacOS/Arc", "www.youtube.com", "142.250.66.46", 443, "tcp", "GEOSITE", "youtube", "media", "新加坡 01", []string{"流媒体", "新加坡 01"}, 50.6e6, 630e3, 160e3, 3 * time.Minute, "active", ""},
		{"Docker", "/Applications/Docker.app/Contents/MacOS/com.docker.backend", "registry-1.docker.io", "54.227.20.253", 443, "tcp", "DOMAIN-SUFFIX", "docker.io", "dev", "东京 01", []string{"开发", "东京 01"}, 398e6, 1.2e6, 210e3, 40 * time.Second, "active", ""},
		{"Claude", "/Applications/Claude.app/Contents/MacOS/Claude", "api.anthropic.com", "160.79.104.10", 443, "tcp", "DOMAIN-SUFFIX", "anthropic.com", "ai", "洛杉矶 VPS", []string{"AI 服务", "洛杉矶 VPS"}, 2.2e6, 860e3, 84e3, 12 * time.Second, "active", ""},
		{"Spotify", "/Applications/Spotify.app/Contents/MacOS/Spotify", "audio-ak.spotifycdn.com", "23.45.12.9", 443, "tcp", "GEOSITE", "spotify", "media", "新加坡 01", []string{"流媒体", "新加坡 01"}, 19e6, 120e3, 41e3, 7 * time.Minute, "active", ""},
		{"Slack", "/Applications/Slack.app/Contents/MacOS/Slack", "wss-primary.slack.com", "3.120.44.8", 443, "tcp", "MATCH", "", "default", "香港 03 IPLC", []string{"默认", "香港 03 IPLC"}, 430e3, 59e3, 12e3, 2 * time.Hour, "active", ""},
		{"Arc", "/Applications/Arc.app/Contents/MacOS/Arc", "x.com", "104.244.42.1", 443, "tcp", "MATCH", "", "default", "东京 02", []string{"默认", "东京 02"}, 0, 0, 0, 5 * time.Second, "failed", "dial tcp 104.244.42.1:443: i/o timeout"},
		{"WeChat", "/Applications/WeChat.app/Contents/MacOS/WeChat", "szshort.weixin.qq.com", "183.3.234.107", 443, "tcp", "GEOSITE", "cn", "direct", "", []string{"DIRECT"}, 88e3, 21e3, 900, 25 * time.Minute, "active", ""},
		{"git", "/usr/bin/git", "github.com", "20.205.243.166", 22, "tcp", "DOMAIN-SUFFIX", "github.com", "dev", "东京 01", []string{"开发", "东京 01"}, 6.4e6, 210e3, 0, 50 * time.Second, "closed", ""},
		{"Cursor", "/Applications/Cursor.app/Contents/MacOS/Cursor", "api2.cursor.sh", "35.190.27.112", 443, "tcp", "DOMAIN-SUFFIX", "cursor.sh", "ai", "洛杉矶 VPS", []string{"AI 服务", "洛杉矶 VPS"}, 1.4e6, 380e3, 9e3, 4 * time.Minute, "active", ""},
		{"Arc", "/Applications/Arc.app/Contents/MacOS/Arc", "www.google.com", "142.250.66.36", 443, "udp", "MATCH", "", "default", "香港 03 IPLC", []string{"默认", "香港 03 IPLC"}, 920e3, 48e3, 3e3, 90 * time.Second, "active", ""},
		{"mDNSResponder", "/usr/sbin/mDNSResponder", "", "8.8.8.8", 53, "udp", "IP-CIDR", "8.8.8.0/24", "default", "香港 03 IPLC", []string{"默认", "香港 03 IPLC"}, 1200, 400, 0, 2 * time.Second, "closed", ""},
		{"Telegram", "/Applications/Telegram.app/Contents/MacOS/Telegram", "149.154.167.51", "149.154.167.51", 443, "tcp", "IP-CIDR", "149.154.160.0/20", "default", "香港 02", []string{"默认", "香港 02"}, 3.1e6, 640e3, 2.2e3, 38 * time.Minute, "active", ""},
		{"Notion", "/Applications/Notion.app/Contents/MacOS/Notion", "www.notion.so", "104.18.23.110", 443, "tcp", "MATCH", "", "default", "香港 03 IPLC", []string{"默认", "香港 03 IPLC"}, 2.6e6, 190e3, 0, 3 * time.Minute, "closed", ""},
		{"Docker", "/Applications/Docker.app/Contents/MacOS/com.docker.backend", "production.cloudflare.docker.com", "104.16.98.215", 443, "tcp", "DOMAIN-SUFFIX", "docker.com", "dev", "东京 01", []string{"开发", "东京 01"}, 212e6, 400e3, 0, 2 * time.Minute, "closed", ""},
		{"Netflix", "/Applications/Netflix.app/Contents/MacOS/Netflix", "ipv4-c001-hkg001.1.oca.nflxvideo.net", "45.57.90.1", 443, "tcp", "GEOSITE", "netflix", "media", "新加坡 01", []string{"流媒体", "新加坡 01"}, 0, 0, 0, 3 * time.Second, "failed", "connect failed: connection refused"},
		{"Zoom", "/Applications/zoom.us.app/Contents/MacOS/zoom.us", "zoom.us", "170.114.52.2", 8801, "udp", "GEOSITE", "zoom", "default", "香港 02", []string{"默认", "香港 02"}, 14e6, 11e6, 180e3, 22 * time.Minute, "active", ""},
		// A page in Safari, as the core reports it: the WebKit process, not Safari.
		{routes.WebKitProcess, webKitPath, "www.bilibili.com", "119.3.70.188", 443, "tcp", "GEOSITE", "cn", "direct", "", []string{"DIRECT"}, 5.8e6, 92e3, 64e3, 6 * time.Minute, "active", ""},
		{"npm", "/opt/homebrew/bin/node", "registry.npmjs.org", "104.16.2.35", 443, "tcp", "DOMAIN-SUFFIX", "npmjs.org", "dev", "东京 01", []string{"开发", "东京 01"}, 31e6, 820e3, 0, 15 * time.Second, "closed", ""},
		{"ChatGPT", "/Applications/ChatGPT.app/Contents/MacOS/ChatGPT", "chatgpt.com", "104.18.32.47", 443, "tcp", "DOMAIN-SUFFIX", "chatgpt.com", "ai", "洛杉矶 VPS", []string{"AI 服务", "洛杉矶 VPS"}, 620e3, 140e3, 22e3, 9 * time.Minute, "active", ""},
	}
	out := make([]Conn, len(specs))
	for i, s := range specs {
		c := Conn{
			ID: fmt.Sprintf("c%02d", i+1), App: s.app, Process: s.proc, Host: s.host, IP: s.ip, Port: s.port, Network: s.net,
			Rule: s.rule, Payload: s.payload, Route: s.route, Node: s.node, Chain: s.chain,
			Down: s.down, Up: s.up, DownRate: s.rate, UpRate: s.rate / 20, Start: now.Add(-s.age), Status: s.status, Error: s.err,
		}
		if s.status != "active" {
			c.End = now.Add(-s.age / 3)
			c.DownRate, c.UpRate = 0, 0
		}
		out[i] = c
	}
	return out
}

// actFixtureLogs are lines of the log, as the core writes them.
func actFixtureLogs() []LogLine {
	base := time.Date(2026, 11, 7, 19, 24, 10, 0, time.Local)
	texts := []struct{ lv, text string }{
		{"info", "[TCP] 127.0.0.1:50567(Arc) --> rr3---sn-i3b7kn.googlevideo.com:443 match GeoSite(youtube) using 流媒体[新加坡 01]"},
		{"info", "[TCP] 127.0.0.1:50570(Claude, uid=501) --> api.anthropic.com:443 match DomainSuffix(anthropic.com) using AI 服务[洛杉矶 VPS]"},
		{"warning", "东京 02 健康检查超时（连续第 3 次）"},
		{"error", "[TCP] dial 默认 (match Match/) 127.0.0.1:50571(Arc) --> x.com:443 error: dial tcp 104.244.42.1:443: i/o timeout"},
		{"info", "默认 自动切换：东京 02 → 香港 03 IPLC（41 ms）"},
		{"debug", "[DNS] x.com --> [104.244.42.1] A from https://doh.pub/dns-query"},
		{"info", "[TCP] 127.0.0.1:50572(Docker) --> registry-1.docker.io:443 match DomainSuffix(docker.io) using 开发[东京 01]"},
		{"info", "[UDP] 127.0.0.1:50573(Zoom) --> zoom.us:8801 match GeoSite(zoom) using 默认[香港 02]"},
		{"debug", "[DNS] chatgpt.com --> [104.18.32.47] A from https://doh.pub/dns-query"},
		{"warning", "服务商 B 流量已用 94%"},
		{"info", "[TCP] 127.0.0.1:50574(com.apple.WebKit.Networking) --> www.bilibili.com:443 match GeoSite(cn) using DIRECT"},
		{"error", "[TCP] dial 流媒体 (match GeoSite/netflix) 127.0.0.1:50575(Netflix) --> ipv4-c001-hkg001.1.oca.nflxvideo.net:443 error: connect: connection refused"},
	}
	out := make([]LogLine, len(texts))
	for i, t := range texts {
		out[i] = LogLine{Seq: int64(i + 1), Time: base.Add(time.Duration(i) * 700 * time.Millisecond), Level: t.lv, Text: t.text}
	}
	return out
}
