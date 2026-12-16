package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// onTailnetPage lists the Tailscale page as Android does.
func onTailnetPage(t *testing.T) {
	t.Helper()
	onTailnet(t)
	secs := slices.Clone(settingsSections)
	groups := slices.Clone(settingsGroups)
	tailnetRegister()
	settingsGroups[1].ids = append(slices.Clone(settingsGroups[1].ids), "tailnet")
	t.Cleanup(func() { settingsSections, settingsGroups = secs, groups })
}

// 设置 › Tailscale on a phone: the switch, then the node's settings, the
// login with its link, the log, and logging out after asking.
func TestPhoneTailnetPage(t *testing.T) {
	onTailnetPage(t)
	u := fixtureUI()
	u.page.Set("settings")
	u.editSnap(func(s *Snapshot) { s.Core.State = "running" })
	tt := ui.NewTester(u.view, phoneW, phoneH)
	tt.Advance(time.Second)
	if err := tt.Click("Tailscale"); err != nil {
		t.Fatalf("no Tailscale in the list: %v: %q", err, tt.Texts())
	}
	tt.Advance(time.Second)
	shot(t, tt, "phone-tailnet-off")
	onScreen(t, tt, "内置 Tailscale")
	for _, s := range []string{"未开启"} {
		if !tt.HasText(s) {
			t.Errorf("off page lacks %q: %q", s, tt.Texts())
		}
	}
	if tt.HasText("设备名") || tt.HasText("退出登录") {
		t.Errorf("the node's settings show while it is off: %q", tt.Texts())
	}
	if err := tt.Click("内置 Tailscale"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !u.shownSettings().Tailnet.On {
		t.Fatal("the switch did not turn the node on")
	}
	for _, s := range []string{"访问 tailnet 时启动", "设备名", "控制服务器", "Auth key", "登录", "退出登录", "自动登录", "日志", "内核还没有说起 Tailscale 节点"} {
		if !tt.HasText(s) {
			t.Errorf("on page lacks %q: %q", s, tt.Texts())
		}
	}
	if tt.HasText("MagicDNS 域名") {
		t.Error("MagicDNS domain shows for Tailscale's own server")
	}
	shot(t, tt, "phone-tailnet-on")

	// The node waits for its login: the link, and the buttons for it.
	tnet.take(`level=info msg="[Tailscale](Tailscale-net) tsnet starting with hostname bowel-android"`)
	tnet.take(`level=info msg="[Tailscale](Tailscale-net) To start this tsnet server, restart with TS_AUTHKEY set, or go to: https://login.tailscale.com/a/abc"`)
	u.set.outside.Update(func(n int) int { return n + 1 }) // as settingsRedraw, after the lines the core says (tailnetApplied)
	tt.Frame()
	tt.Advance(time.Second)
	shot(t, tt, "phone-tailnet-login")
	for _, s := range []string{"需要登录", "https://login.tailscale.com/a/abc", "打开登录链接", "复制链接"} {
		if !tt.HasText(s) {
			t.Errorf("login lacks %q: %q", s, tt.Texts())
		}
	}
	onScreen(t, tt, "打开登录链接")

	// Logging out asks first, then forgets the node's state.
	if err := tt.Click("退出登录"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !u.set.tn.confirm.Peek() || !tt.HasText("退出 Tailscale 登录") {
		t.Fatalf("logging out did not ask: %q", tt.Texts())
	}
	shot(t, tt, "phone-tailnet-logout")
	if err := tt.Click("退出"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if tn := u.shownSettings().Tailnet; tn.StateID == "" || tn.AuthKey != "" {
		t.Errorf("logging out kept the node: %+v", tn)
	}
	noUntracked(t, tt)
}

// A self-hosted control server asks for its MagicDNS domain; the page is
// also /settings/tailnet.
func TestPhoneTailnetHeadscale(t *testing.T) {
	onTailnetPage(t)
	u := fixtureUI()
	u.page.Set("settings")
	u.editSnap(func(s *Snapshot) {
		s.Settings.Tailnet.On = true
		s.Settings.Tailnet.ControlURL = "https://hs.example.com"
		s.Core.State = "stopped"
	})
	tt := ui.NewTester(u.view, phoneW, phoneH)
	tt.Advance(time.Second)
	u.phonePush("/settings/tailnet")
	tt.Advance(time.Second)
	for _, s := range []string{"MagicDNS 域名", "VPN 开启后可用"} {
		if !tt.HasText(s) {
			t.Errorf("Headscale page lacks %q: %q", s, tt.Texts())
		}
	}
	shot(t, tt, "phone-tailnet-headscale")
	noUntracked(t, tt)
}
