package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestPhoneHeroTimeoutWord: an exit whose test failed says 超时 on the
// phone's controls, in every skin, never a red "0 ms" (ux050 P1-3).
func TestPhoneHeroTimeoutWord(t *testing.T) {
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) {
		for i := range s.Nodes {
			s.Nodes[i].Tested = true
			s.Nodes[i].Delay = 0
		}
	})
	tt := ui.NewTester(u.view, phoneW, phoneH)
	tt.Advance(time.Second)
	shot(t, tt, "phone-hero-timeout")
	if tt.HasText("0 ms") {
		t.Fatalf("phone hero rendered a zero delay: %q", tt.Texts())
	}
	if !tt.HasText("超时") {
		t.Fatalf("phone hero has no timeout label: %q", tt.Texts())
	}
}

// TestPhoneProviderPlaceWhole: on a phone's source page a node's city
// keeps its whole name beside its tag, its protocol and its Ping, not
// 法兰克福 cut to 法兰… (ux050 P1-3).
func TestPhoneProviderPlaceWhole(t *testing.T) {
	clear(phoneSheets)
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) {
		for i := range s.Nodes {
			if s.Nodes[i].Display == "香港 03 IPLC" {
				s.Nodes[i].Where = Located{Place: &Place{Country: "DE", City: "法兰克福"}, Source: "name"}
				s.Nodes[i].Type, s.Nodes[i].Ping = "Shadowsocks", 123
			}
		}
	})
	u.page.Set("providers")
	var window *ui.Context
	tt := ui.NewTester(func() {
		window = ui.Current()
		u.view()
	}, phoneW, phoneH)
	tt.Advance(time.Second)
	if err := tt.Click("服务商 A"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	shot(t, tt, "phone-provider-place")
	r, ok := tt.Find("法兰克福")
	if !ok {
		t.Fatalf("no 法兰克福: %q", tt.Texts())
	}
	if want := window.ShapeText("法兰克福", style.Of(style.FontSize(phoneNodeSmall)), 0).Width; r.W < want-0.5 {
		t.Errorf("法兰克福 is %v wide, its name needs %v: cut short", r.W, want)
	}
	// Nor is the protocol cut: it is said short.
	r, ok = tt.Find("SS")
	if !ok {
		t.Fatalf("no SS: %q", tt.Texts())
	}
	if want := window.ShapeText("SS", style.Of(style.FontSize(phoneNodeSmall)), 0).Width; r.W < want-0.5 {
		t.Errorf("SS is %v wide, it needs %v: cut short", r.W, want)
	}
	if r.X+r.W > phoneW {
		t.Errorf("SS runs off the screen: %v", r)
	}
}
