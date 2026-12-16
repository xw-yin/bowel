package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/settings"
)

// tvSwitches are the switches drawn now, by name.
func tvSwitches(tt *ui.Tester) map[string]ui.AccessInfo {
	out := map[string]ui.AccessInfo{}
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleSwitch {
			out[a.Name] = a
		}
	}
	return out
}

// A TV takes over by its VPN alone, which TUN carries: 设置's switch is the
// takeover's on 主页, named VPN as on a phone, and says so. As "TUN" it read
// as one that goes off by itself, and took the takeover with it (TG 1309).
func TestTVVPNSwitchIsTheHomesTakeover(t *testing.T) {
	u, tt := tvSetFixture(t)
	defer tt.Close()
	for _, on := range []bool{true, false} {
		// TUN stays picked while the takeover is off.
		u.editSnap(func(s *Snapshot) { s.Takeover.On, s.Takeover.Tun.Wanted = on, true })
		u.page.Set("home")
		tt.Advance(time.Second)
		var home ui.AccessInfo
		for name, a := range tvSwitches(tt) {
			if strings.Contains(name, "接管 · ") {
				home = a
			}
		}
		_, word, ok := strings.Cut(home.Name, " · ")
		if !ok {
			t.Fatalf("no takeover on 主页: %q", tt.Texts())
		}
		u.page.Set("settings")
		tt.Advance(time.Second)
		sw := tvSwitches(tt)
		if _, ok := sw["TUN"]; ok {
			t.Error("设置 has a switch of TUN's own")
		}
		vpn, ok := sw["VPN"]
		if !ok {
			t.Fatalf("设置 has no VPN switch: %q", tt.Texts())
		}
		if vpn.Checked != on || home.Checked != on {
			t.Errorf("takeover %v: 主页 says %v, 设置 %v", on, home.Checked, vpn.Checked)
		}
		if want := word + " · 和主页的接管是同一个开关"; !tt.HasText(want) {
			t.Errorf("takeover %v: no %q under the switch: %q", on, want, tt.Texts())
		}
	}
	// What went wrong is said in its place.
	u.editSnap(func(s *Snapshot) {
		s.Takeover.On = true
		s.Takeover.Tun = Entry{Wanted: true, Status: "error", Detail: "内核没有运行"}
	})
	tt.Advance(time.Second)
	if !hasTextPart(tt, "内核没有运行") {
		t.Errorf("a VPN that failed doesn't say why: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// OK on 设置's VPN does what OK on 主页's takeover does: the takeover goes
// off and on and TUN stays picked, the focus staying on the row.
func TestTVVPNSwitchTurnsTheTakeover(t *testing.T) {
	a, checking, release := takeoverApp(t)
	u, tt := tvSetFixture(t)
	defer tt.Close()
	u.app = a
	for i := 0; i < 5 && tvFocused(tt) != "VPN"; i++ {
		tvPress(tt, ui.KeyDown)
	}
	if got := tvFocused(tt); got != "VPN" {
		t.Fatalf("down through 设置 never reached VPN: on %q", got)
	}
	for _, on := range []bool{false, true} {
		u.editSnap(func(s *Snapshot) { s.Takeover.On, s.Takeover.Tun.Wanted = !on, true })
		tt.Advance(time.Second)
		tvPress(tt, ui.KeyEnter)
		select {
		case <-checking:
		case <-time.After(10 * time.Second):
			t.Fatal("OK on VPN did nothing")
		}
		busy := a.busy("takeover")
		got := a.settings.Get()
		release <- struct{}{}
		if got.Paused == on || !got.Tun {
			t.Errorf("turned %v: paused %v, TUN picked %v", on, got.Paused, got.Tun)
		}
		if !busy {
			t.Errorf("turned %v: 主页's takeover doesn't say it is being applied", on)
		}
		for a.busy("takeover") || a.busy("entry:tun") {
			time.Sleep(time.Millisecond)
		}
		if f := tvFocused(tt); f != "VPN" {
			t.Errorf("turned %v: the focus went to %q", on, f)
		}
	}
}

// The remote's way down 设置 is the one it was.
func TestTVSettingsFocusOrder(t *testing.T) {
	_, tt := tvSetFixture(t)
	defer tt.Close()
	want := []string{"在手机上设置 · 打开", "VPN", "共享给局域网"}
	for i := 0; i < 5 && tvFocused(tt) != want[0]; i++ {
		tvPress(tt, ui.KeyDown)
	}
	for i, w := range want {
		if got := tvFocused(tt); got != w {
			t.Fatalf("step %d down 设置: on %q, want %q", i, got, w)
		}
		tvPress(tt, ui.KeyDown)
	}
	tvPress(tt, ui.KeyUp)
	tvPress(tt, ui.KeyUp)
	if got := tvFocused(tt); got != "VPN" {
		t.Errorf("back up: on %q, want VPN", got)
	}
}

// On a phone's system no page has a switch of TUN's own: it would turn the
// takeover off under another name.
func TestPhoneControlsHaveNoTunSwitch(t *testing.T) {
	was := onMobile
	onMobile = true
	t.Cleanup(func() { onMobile = was })
	u, tt := phoneFixture(t)
	defer tt.Close()
	u.phoneExpand("hero")
	phoneSettle(tt)
	sw := tvSwitches(tt)
	if _, ok := sw["接管"]; !ok {
		t.Fatalf("模式与接管 open has no takeover: %q", tt.Texts())
	}
	if _, ok := sw["使用 TUN"]; ok {
		t.Error("模式与接管 open has a switch of TUN's own beside the takeover's")
	}
	if !tt.HasText("TUN") {
		t.Errorf("TUN's options went with its switch: %q", tt.Texts())
	}
}

// The TUN section of a TV's 全部设置 has TUN's options and says what TUN is
// there; it sends nobody to pick it, as there is no other way to pick.
func TestTVTunSectionPicksNothing(t *testing.T) {
	was := onMobile
	onMobile = true
	t.Cleanup(func() { onMobile = was })
	tt := ui.NewTester(func() {
		u := snapUI()
		ui.Column().Children(func() { u.tunSection(palette(), settings.Defaults.Clone()) })
	}, 960, 540)
	defer tt.Close()
	tt.Advance(time.Second)
	if hasTextPart(tt, "选用") || !tt.HasText("VPN 靠它承载所有应用的流量") {
		t.Errorf("%q", tt.Texts())
	}
}
