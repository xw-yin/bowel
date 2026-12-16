package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// tunCard is the open 开发者配置's texts with these settings.
func tunCard(t *testing.T, set func(*settings.Settings)) *ui.Tester {
	t.Helper()
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) {
		s.Settings = settings.Defaults.Clone()
		s.Settings.Tun = true
		set(&s.Settings)
		s.Takeover.Tun = Entry{Wanted: true, Status: "on"}
	})
	u.home.x.Set("takeover")
	tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{})
	tt.Advance(2 * time.Second)
	return tt
}

// TestTunRow: TUN's row says the stack and the DNS in the settings, not
// always mixed (#57).
func TestTunRow(t *testing.T) {
	defer i18n.Set(i18n.Lang())
	i18n.Set("zh-CN")
	for stack, want := range map[string]string{"mixed": "mixed（TCP 用 system，UDP 用 gVisor）", "gvisor": "gVisor（用户态协议栈）", "system": "system（系统协议栈）"} {
		tt := tunCard(t, func(s *settings.Settings) { s.TunStack = stack })
		if !tt.HasText(want) {
			t.Errorf("%s: no %q: %q", stack, want, tt.Texts())
		}
		noUntracked(t, tt)
	}
	tt := tunCard(t, func(s *settings.Settings) { s.DNSMode, s.DNSHijack = "fake-ip", []string{"any:53"} })
	if !tt.HasText("劫持 53 端口 · fake-ip") {
		t.Errorf("no DNS: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// TestStunCard: blocking STUN is a row of its own, under TUN's.
func TestStunCard(t *testing.T) {
	defer i18n.Set(i18n.Lang())
	i18n.Set("zh-CN")
	for _, on := range []bool{false, true} {
		tt := tunCard(t, func(s *settings.Settings) { s.BlockSTUN = on })
		if !tt.HasText("禁用 STUN") {
			t.Errorf("on=%v: no 禁用 STUN: %q", on, tt.Texts())
		}
		texts := tt.Texts()
		tun, stun := -1, -1
		for i, s := range texts {
			if s == "TUN" && tun < 0 {
				tun = i
			}
			if s == "禁用 STUN" && stun < 0 {
				stun = i
			}
		}
		if tun < 0 || stun < tun {
			t.Errorf("on=%v: Block STUN is not under TUN: %q", on, texts)
		}
		shot(t, tt, map[bool]string{false: "stun-card-off", true: "stun-card-on"}[on])
		noUntracked(t, tt)
	}
}

func TestTunCardServiceMode(t *testing.T) {
	defer i18n.Set(i18n.Lang())
	i18n.Set("zh-CN")

	cases := []struct {
		name string
		svc  ServiceView
		want []string
	}{
		{
			name: "not-installed",
			svc:  ServiceView{Supported: true},
			want: []string{"服务模式", "未安装 · 每次启动 TUN 弹 UAC", "安装服务"},
		},
		{
			name: "running",
			svc:  ServiceView{Supported: true, Installed: true, Running: true},
			want: []string{"服务模式", "运行中 · 免 UAC", "卸载服务"},
		},
		{
			name: "stale",
			svc:  ServiceView{Supported: true, Installed: true, Running: true, Stale: true},
			want: []string{"服务模式", "运行中 · 需要更新", "更新服务", "卸载"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			u := fixtureUI()
			u.editSnap(func(s *Snapshot) {
				s.Settings = settings.Defaults.Clone()
				s.Takeover.Service = tc.svc
			})
			u.home.x.Set("takeover")
			tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{})
			tt.Advance(2 * time.Second)
			for _, w := range tc.want {
				if !tt.HasText(w) {
					t.Errorf("%s: missing %q in %q", tc.name, w, tt.Texts())
				}
			}
		})
	}
}
