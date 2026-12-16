package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/devtools"
)

// TestPhoneTabsKeepAliveAndViewingIsolation verifies that visited phone tabs
// stay mounted (so switching tabs does not rebuild the page tree) while
// background delay testing stays scoped to the visible tab or pushed page.
func TestPhoneTabsKeepAliveAndViewingIsolation(t *testing.T) {
	u := viewingUI(20)
	tt := ui.NewTester(u.view, 390, 844)
	tt.Advance(2 * time.Second)

	if v := u.seen["window"]; len(v.tests) == 0 {
		t.Fatalf("phone home tab registered no visible delay targets: %+v", v)
	}

	// Switch to 活动: hidden home tab must not keep testing its nodes.
	u.page.Set("activity")
	tt.Frame()
	tt.Advance(time.Second)
	if v := u.seen["window"]; len(v.tests) != 0 || len(v.pings) != 0 {
		t.Errorf("hidden phone home tab kept testing nodes while on 活动: %+v", v)
	}

	// Visit 设置 and return to 主控: both tabs stay alive and home's delay
	// targets become active again.
	u.page.Set("settings")
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText("通用") {
		t.Fatalf("设置 tab did not render: %q", tt.Texts())
	}

	u.page.Set("home")
	tt.Frame()
	tt.Advance(time.Second)
	if v := u.seen["window"]; len(v.tests) == 0 {
		t.Errorf("returning to phone home tab did not restore visible delay targets: %+v", v)
	}
	noUntracked(t, tt)
}

// TestPhoneHeroHidesDesktopDevtoolsAndSources verifies that expanding the
// phone hero controls never shows desktop-only 开发工具 (Git SSH / Terminal) or
// 依赖源 (npm / pip / Go / Cargo), even if snapshot data carries them.
func TestPhoneHeroHidesDesktopDevtoolsAndSources(t *testing.T) {
	u := windowFixture(t)
	u.editSnap(func(s *Snapshot) {
		s.Tools = []devtools.Tool{
			{ID: devtools.Shell, State: devtools.Off, Source: devtools.SourceNone},
			{ID: devtools.GitSSH, State: devtools.Off, Source: devtools.SourceNone},
		}
		s.Sources = sourcesFixture(true)
	})
	u.home.x.Set("hero")
	tt := ui.NewTester(u.view, 390, 844)
	tt.Advance(time.Second)

	for _, forbidden := range []string{"终端环境", "Git SSH", "依赖源", "换源"} {
		if tt.HasText(forbidden) {
			t.Errorf("phone hero expansion rendered desktop-only item %q: %q", forbidden, tt.Texts())
		}
	}
	noUntracked(t, tt)
}
