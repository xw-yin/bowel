package main

import (
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// tvFocused is the accessible name of what has the focus, "" for nothing.
func tvFocused(tt *ui.Tester) string {
	for _, a := range tt.AccessAll() {
		if a.Focused {
			return a.Name
		}
	}
	return ""
}

// The first run's page on a TV, with the remote alone: shown, the focus is
// on 添加提供商 (not 设置, alone at the top right), down goes to the
// buttons under it, along them, and back up into the box.
func TestTVSetupRemote(t *testing.T) {
	asTV(t)
	tvRemote.Store(true)
	t.Cleanup(func() { tvRemote.Store(false) })
	u := setupFixture(t)
	tt := ui.NewTester(u.view, 960, 540)
	tt.Advance(2 * time.Second)
	if got := tvFocused(tt); got != "添加提供商" {
		t.Fatalf("shown with the focus on %q, want 添加提供商", got)
	}
	steps := []struct {
		key  ui.Key
		want string
	}{
		{ui.KeyDown, "选择文件…"},
		{ui.KeyLeft, "扫码"},
		{ui.KeyUp, "添加提供商"},
		{ui.KeyDown, "选择文件…"},
		{ui.KeyRight, "添加"},
		{ui.KeyDown, "稍后再添加"},
	}
	for i, s := range steps {
		tt.Key(0, s.key)
		tt.Advance(300 * time.Millisecond)
		if got := tvFocused(tt); got != s.want {
			t.Fatalf("step %d (%v): focus on %q, want %q", i, s.key, got, s.want)
		}
	}
	noUntracked(t, tt)
}

// The TV's home is its own window now (ui_tv_shell.go), walked by
// TestTVShellRemote and TestTVShellPickByRemote.

// TestTVSetupSettings: on a TV's first run, 设置 at the top takes the
// remote's focus as everything else there does, lifted and rimmed, without
// the keyboard's shortcut a TV has no keys for, and left from it goes back
// to 添加, where right from 添加 came to it, not to the text above.
func TestTVSetupSettings(t *testing.T) {
	asTV(t)
	tvRemote.Store(true)
	t.Cleanup(func() { tvRemote.Store(false) })
	u := setupFixture(t)
	tt := ui.NewTester(u.view, 960, 540)
	defer tt.Close()
	tt.Advance(2 * time.Second)
	if got := tvWalk(tt, ui.KeyDown, ui.KeyRight, ui.KeyRight); got[2] != "设置" {
		t.Fatalf("right from 添加 went to %q, want 设置", got)
	}
	tt.Advance(1500 * time.Millisecond) // past a tooltip's wait
	tt.Frame()
	for _, s := range tt.Texts() {
		if strings.Contains(s, shortcutLabel(",")) {
			t.Errorf("设置 on a TV shows the keyboard's shortcut: %q", s)
		}
	}
	_, r := tvFocusedBox(tt)
	img := tt.Image()
	scale := float32(img.Bounds().Dx()) / 960
	at := func(x, y float32) color.NRGBA {
		return color.NRGBAModel.Convert(img.At(int(x*scale), int(y*scale))).(color.NRGBA)
	}
	rim, paper := at(r.X+1, r.Y+r.H/2), at(r.X-24, r.Y+r.H/2)
	if d := max(absDiff(rim.R, paper.R), absDiff(rim.G, paper.G), absDiff(rim.B, paper.B)); d < 100 {
		t.Errorf("设置 at %v is rimmed %v on %v: the focus doesn't show", r, rim, paper)
	}
	if got := tvWalk(tt, ui.KeyLeft); got[0] != "添加" {
		t.Errorf("left from 设置 went to %q, want 添加", got[0])
	}
	noUntracked(t, tt)
}

// TestTVBackToHome: back on a page other than 主页 shows 主页 with the
// focus on its tab, the page shown, not on the tab of the page left.
func TestTVBackToHome(t *testing.T) {
	asTV(t)
	tvRemote.Store(true)
	t.Cleanup(func() { tvRemote.Store(false) })
	u := fixtureUI()
	u.page.Set("settings")
	tt := ui.NewTester(u.view, 960, 540)
	defer tt.Close()
	tt.Advance(time.Second)
	if got := tvFocused(tt); got != "设置" {
		t.Fatalf("shown on 设置 with the focus on %q", got)
	}
	tvWalk(tt, ui.KeyEscape)
	tvSettle(tt)
	if u.page.Peek() != "home" || tvFocused(tt) != "主页" {
		t.Errorf("back: page %q, the focus on %q, want 主页's tab", u.page.Peek(), tvFocused(tt))
	}
	noUntracked(t, tt)
}
