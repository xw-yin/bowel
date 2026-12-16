package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/configmerge"
	"github.com/oboo/moho/internal/nearby"
)

// tvNearbyUI is the fixture on 设置 with two Bowels found nearby.
func tvNearbyUI() *UI {
	u := fixtureUI()
	u.page.Set("settings")
	tvNearFake(u, []nearby.Device{
		{ID: "mac", Name: "oboo 的 MacBook", Kind: nearby.KindMac, Addr: "192.168.1.23:7901"},
		{ID: "ph", Name: "Pixel 9", Kind: nearby.KindAndroid, Addr: "192.168.1.31:7901"},
	})
	return u
}

// tvNearFake has u's search over, having found found: the state is
// ui_nearby.go's, written only here (tvNearFound reads it).
func tvNearFake(u *UI, found []nearby.Device) {
	u.near.searched = true
	u.near.found.Set(found)
}

// tvNearOffer has k waiting here, as an offer sent by another Bowel.
func tvNearOffer(u *UI, k nearbyAsk) {
	u.near.ask.Set(&k)
}

// TestTVNearby: 设置 lists the Bowels found, each a row to send to, and
// the code to send here opens and closes by remote, the focus back on
// its row.
func TestTVNearby(t *testing.T) {
	asTV(t)
	tvRemote.Store(true)
	t.Cleanup(func() { tvRemote.Store(false) })
	u := tvNearbyUI()
	tt := ui.NewTester(u.view, 960, 540)
	tt.Advance(time.Second)
	for _, s := range []string{"附近的 Bowel", "oboo 的 MacBook", "Pixel 9", "重新搜索", "扫码发给这台电视", "这台电视的名字"} {
		if !tt.HasText(s) {
			t.Errorf("no %q in %q", s, tt.Texts())
		}
	}
	// Down the page to the code's row.
	got := ""
	for i := 0; i < 20 && !strings.HasPrefix(got, "扫码发给这台电视"); i++ {
		got = tvWalk(tt, ui.KeyDown)[0]
	}
	if !strings.HasPrefix(got, "扫码发给这台电视") {
		t.Fatalf("no row for the code by remote: on %q", got)
	}
	shot(t, tt, "tvn-nearby")
	tt.Key(0, ui.KeyEnter)
	tvSettle(tt)
	if !u.tvs().nearCode.Peek() || tvFocused(tt) != "关闭" {
		t.Fatalf("code not open with the focus on 关闭: open %v, on %q", u.tvs().nearCode.Peek(), tvFocused(tt))
	}
	shot(t, tt, "tvn-nearby-code")
	tt.Key(0, ui.KeyEscape)
	tvSettle(tt)
	if u.tvs().nearCode.Peek() {
		t.Fatal("back left the code open")
	}
	if got := tvFocused(tt); !strings.HasPrefix(got, "扫码发给这台电视") {
		t.Fatalf("closed with the focus on %q, want its row", got)
	}
	noUntracked(t, tt)
}

// TestTVNearbyAsk: an offer sent here asks on the TV's own dialog, with
// the sender's address by its name and the focus on 拒绝, so a stray OK
// takes nothing; the remote reaches 接收, picks overwrite, accepts or
// declines, and back declines.
func TestTVNearbyAsk(t *testing.T) {
	asTV(t)
	tvRemote.Store(true)
	t.Cleanup(func() { tvRemote.Store(false) })
	for _, c := range []struct {
		name string
		keys []ui.Key
		want nearby.Answer
	}{
		{"stray ok", []ui.Key{ui.KeyEnter}, nearby.Reject},
		{"merge", []ui.Key{ui.KeyRight, ui.KeyEnter}, nearby.Merge},
		{"overwrite", []ui.Key{ui.KeyUp, ui.KeyRight, ui.KeyEnter, ui.KeyDown, ui.KeyEnter}, nearby.Overwrite},
		{"decline", []ui.Key{ui.KeyRight, ui.KeyLeft, ui.KeyEnter}, nearby.Reject},
		{"back", []ui.Key{ui.KeyEscape}, nearby.Reject},
	} {
		t.Run(c.name, func(t *testing.T) {
			u := fixtureUI()
			reply := make(chan nearby.Answer, 1)
			tvNearOffer(u, nearbyAsk{
				via: nearby.ViaQR, mode: configmerge.Compatible, reply: reply,
				from: nearby.Device{Name: "oboo 的 iPhone", Kind: nearby.KindIOS, Addr: "192.168.1.31"},
				sum:  nearby.Summary{Providers: []string{"服务商 A", "服务商 B"}, New: 1, Rules: 79, RuleSets: 12},
			})
			tt := ui.NewTester(u.view, 960, 540)
			tt.Advance(time.Second)
			if got := tvFocused(tt); got != "拒绝" {
				t.Fatalf("asked with the focus on %q, want 拒绝", got)
			}
			if !tt.HasText("192.168.1.31") {
				t.Errorf("no sender's address in %q", tt.Texts())
			}
			if c.name == "stray ok" {
				shot(t, tt, "tvn-nearby-ask")
			}
			tvWalk(tt, c.keys...)
			select {
			case got := <-reply:
				if got != c.want {
					t.Fatalf("answered %q, want %q", got, c.want)
				}
			default:
				t.Fatalf("no answer after %v (focus on %q)", c.keys, tvFocused(tt))
			}
			if u.tvNearAsk() != nil {
				t.Error("the dialog stayed")
			}
			noUntracked(t, tt)
		})
	}
}
