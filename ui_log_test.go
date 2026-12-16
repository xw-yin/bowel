package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The core's own lines (internal/monitor's tests have them too), taken apart.
func TestParseLog(t *testing.T) {
	for _, c := range []struct {
		text string
		want logFacts
	}{
		{"[TCP] 127.0.0.1:50567(curl) --> x.example:80 match DomainSuffix(example.com) using AI 服务[洛杉矶 VPS]",
			logFacts{Kind: "TCP", App: "curl", Source: "127.0.0.1:50567", To: "x.example", Port: "80", Rule: "DomainSuffix", Payload: "example.com", Group: "AI 服务", Node: "洛杉矶 VPS"}},
		{"[UDP] 127.0.0.1:53631 --> 192.0.2.7:53 match IPCIDR(192.0.2.0/24) using REJECT",
			logFacts{Kind: "UDP", Source: "127.0.0.1:53631", To: "192.0.2.7", Port: "53", Rule: "IPCIDR", Payload: "192.0.2.0/24", Group: "REJECT"}},
		{"[TCP] 127.0.0.1:1(a) --> x.example:80 match Match using DIRECT",
			logFacts{Kind: "TCP", App: "a", Source: "127.0.0.1:1", To: "x.example", Port: "80", Rule: "Match", Group: "DIRECT"}},
		{"[TCP] dial Refused (match Domain/refused.example) 127.0.0.1:62508(curl, uid=501) --> refused.example:80 error: 127.0.0.1:1 connect error: connection refused",
			logFacts{Kind: "TCP", App: "curl", Source: "127.0.0.1:62508", To: "refused.example", Port: "80", Rule: "Domain", Payload: "refused.example", Group: "Refused", Err: "127.0.0.1:1 connect error: connection refused"}},
		{"[TCP] dial GLOBAL [::1]:62616(uid=501) --> [2001:db8::1]:80 error: i/o timeout",
			logFacts{Kind: "TCP", Source: "[::1]:62616", To: "2001:db8::1", Port: "80", Group: "GLOBAL", Err: "i/o timeout"}},
		{"[DNS] cache hit x.example --> [192.0.2.1] A, expire at 2026-12-14 00:00:00",
			logFacts{Kind: "DNS", To: "x.example", Node: "[192.0.2.1] A, expire at 2026-12-14 00:00:00"}},
		{"东京 02 健康检查超时", logFacts{Kind: actLogOther}},
	} {
		got := parseLog(c.text)
		if got.Rest == "" {
			t.Errorf("%q keeps no words", c.text)
		}
		got.Rest = ""
		if got != c.want {
			t.Errorf("%q\n got %+v\nwant %+v", c.text, got, c.want)
		}
	}
}

// Lines in a row that say the same are one row, which keeps its key as
// more come; another client port is still the same.
func TestFoldLogs(t *testing.T) {
	line := func(seq int64, port, host string) LogLine {
		return LogLine{Seq: seq, Level: "warning", Text: "[TCP] dial G (match Match/) 127.0.0.1:" + port + "(curl) --> " + host + ":80 error: i/o timeout"}
	}
	got := foldLogs([]LogLine{line(1, "1", "a.example"), line(2, "2", "a.example"), line(3, "3", "b.example"), line(4, "4", "a.example")})
	if len(got) != 3 || got[0].N != 2 || got[0].First != 1 || got[0].Seq != 2 || got[1].N != 1 || got[2].First != 4 {
		t.Errorf("folded to %+v", got)
	}
}

// A line opens into the core's own words, and Escape or another click
// closes it.
func TestLogRowOpens(t *testing.T) {
	u := actUI(t)
	u.act.showLogs()
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	u.act.logOpen.Set(4)
	tt.Frame()
	tt.Advance(time.Second)
	shot(t, tt, "activity-log-open")
	if !hasTextPart(tt, "dial tcp 104.244.42.1:443: i/o timeout") || !tt.HasText("只看这个目标") {
		t.Fatalf("no detail: %q", tt.Texts())
	}
	if err := tt.Click("只看这个目标"); err != nil {
		t.Fatal(err)
	}
	if n := len(u.act.filteredLogs()); n != 2 {
		t.Errorf("只看这个目标 keeps %d lines", n)
	}
	tt.Key(0, ui.KeyEscape)
	if u.act.logOpen.Peek() != 0 {
		t.Error("Escape leaves the line open")
	}
}

// Groups that leave at one place share a line, in the busiest one's color,
// as thick as all of them; a node has one card.
func TestMapShares(t *testing.T) {
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) {
		for i := range s.Routes {
			if s.Routes[i].ID == "dev" || s.Routes[i].ID == "ai" {
				s.Routes[i].Node = s.Nodes[0].Name
			}
		}
	})
	arcs := u.mapArcs(false)
	led, sum := "", 0.0
	for _, a := range arcs {
		if a.end == "HK/香港" && a.rank == 0 {
			led, sum = a.route, a.sum
		}
	}
	if led != "default" || sum < .42 || sum > .44 {
		t.Errorf("香港's line is %q's, share %v", led, sum)
	}
	exits := mapExits(arcs)
	if len(exits) != 2 || len(exits[0].routes) != 3 {
		t.Errorf("cards: %+v", exits)
	}
	u.home.x.Set("map")
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(2 * time.Second)
	shot(t, tt, "x-map-shared")
}

// ⌥↓ on a provider moves it by one.
func TestProviderRowKeys(t *testing.T) {
	u := providersUIFixture(t)
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	if err := tt.Click("服务商 A"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(ui.Alt, ui.KeyDown)
	tt.Advance(time.Second)
	if ps := u.snap.Peek().Providers; ps[0].Name != "服务商 B" || ps[1].Name != "服务商 A" {
		t.Errorf("order after ⌥↓: %s, %s", ps[0].Name, ps[1].Name)
	}
}
