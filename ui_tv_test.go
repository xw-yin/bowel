package main

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// asTV draws the window as a TV's, listening on loopback, once the files
// it goes through are ported.
func asTV(t *testing.T) {
	tvLoopback(t)
}

// tvLoopback makes this a TV, listening on loopback, for the tests of its
// parts.
func tvLoopback(t *testing.T) {
	onTV, tvOwn = true, true
	lan, sections := tvLAN, settingsSections
	tvLAN = func() string { return "127.0.0.1" }
	t.Cleanup(func() {
		onTV, tvOwn, tvLAN, settingsSections = false, false, lan, sections
	})
}

// tvShot is the window at a TV's 960x540 dp.
func tvShot(t *testing.T, u *UI, name string) *ui.Tester {
	tt := ui.NewTester(u.view, 960, 540)
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	shot(t, tt, name)
	return tt
}

// TestTVEmptyProviders: a TV with no Provider shows its address for a
// phone on the page from the start, and the address takes a link; the
// desktop's empty page stays as it was.
func TestTVEmptyProviders(t *testing.T) {
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Providers = nil })
	u.page.Set("providers")
	tt := tvShot(t, u, "desktop-providers-empty")
	if !tt.HasText("还没有节点来源") || tt.HasText("从手机添加第一个 Provider") {
		t.Fatalf("desktop: %q", tt.Texts())
	}

	asTV(t)
	u = fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Providers = nil })
	u.page.Set("providers")
	tt = tvShot(t, u, "tv-providers-empty")
	for _, s := range []string{"从手机添加第一个 Provider", "等待发送"} {
		if !tt.HasText(s) {
			t.Fatalf("no %q: %q", s, tt.Texts())
		}
	}
	r := u.tv().r
	if r == nil || !r.state().Listening || !tt.HasText(r.state().URL) {
		t.Fatalf("no address shown: %+v", r)
	}
	res, err := http.Get(r.state().URL)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if !strings.Contains(string(b), `name="link"`) {
		t.Fatalf("%s", b)
	}
	// Away from the page, it stops.
	u.page.Set("home")
	tt.Frame()
	if r.state().Listening {
		t.Error("still listening off the page")
	}
	u.tv().drop()
}

// TestTVSendButton: with providers, a TV's add bar has 从手机发送链接,
// which opens the dialog; closing it stops the address. The desktop has
// no such button.
func TestTVSendButton(t *testing.T) {
	u := fixtureUI()
	u.page.Set("providers")
	if tt := tvShot(t, u, "desktop-providers"); tt.HasText("从手机发送链接") {
		t.Fatal("the desktop has 从手机发送链接")
	}
	asTV(t)
	u = fixtureUI()
	u.page.Set("providers")
	tt := tvShot(t, u, "tv-providers")
	r, ok := tt.Find("从手机发送链接")
	if !ok {
		t.Fatalf("no button: %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	shot(t, tt, "tv-send-dialog")
	rv := u.tv().r
	if !u.tv().open.Peek() || rv == nil || !rv.state().Listening || !tt.HasText(rv.state().URL) {
		t.Fatalf("dialog: %q", tt.Texts())
	}
	c, ok := tt.Find("关闭")
	if !ok {
		t.Fatal("no 关闭")
	}
	tt.ClickAt(ui.Point{X: c.X + c.W/2, Y: c.Y + c.H/2})
	tt.Frame()
	tt.Frame()
	if u.tv().open.Peek() || rv.state().Listening {
		t.Fatal("closed, still listening")
	}
}

// TestTVSettings: a TV's settings start with 手机 › 在手机上设置, whose
// address serves the settings page.
func TestTVSettings(t *testing.T) {
	asTV(t)
	u := fixtureUI()
	u.page.Set("settings")
	tt := tvShot(t, u, "tv-settings")
	r, ok := tt.Find("打开")
	if !tt.HasText("在手机上设置") || !ok {
		t.Fatalf("%q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	shot(t, tt, "tv-settings-dialog")
	tr := u.tv()
	if !tr.open.Peek() || !tr.settings || tr.r == nil || !tt.HasText("内没有操作就停止") {
		t.Fatalf("%q", tt.Texts())
	}
	if tr.r.timeout != tvSettingsTimeout || tvSettingsTimeout != 10*time.Minute || tvReceiveTimeout != 5*time.Minute {
		t.Error("timeouts")
	}
	tr.open.Set(false)
	tt.Frame()
	if tr.r != nil {
		t.Error("closed, still serving")
	}
}

// TestTVNoNetwork: without a LAN address it says so, and offers 重新开始.
func TestTVNoNetwork(t *testing.T) {
	asTV(t)
	tvLAN = func() string { return "" }
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Providers = nil })
	u.page.Set("providers")
	tt := tvShot(t, u, "tv-no-network")
	if !tt.HasText("这台设备没有连上 Wi-Fi 或有线网络") || !tt.HasText("重新开始") {
		t.Fatalf("%q", tt.Texts())
	}
}

// The parts of the receive panel, each on its own: they run while the
// window's other files wait to be ported.

// tvGet is what the receiver's address serves.
func tvGet(t *testing.T, url string) string {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return string(b)
}

// The empty Provider page on a TV listens from when it shows, its address
// taking a link, and stops once it goes.
func TestTVEmptyListensWhileShown(t *testing.T) {
	tvLoopback(t)
	u := snapUI()
	shown := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		p := palette()
		ui.Show(shown.Get, func() { u.tvEmpty(p) })
	}, 960, 540)
	tt.Advance(500 * time.Millisecond)
	r := u.tv().r
	if r == nil || !r.state().Listening {
		t.Fatalf("not listening while shown: %q", tt.Texts())
	}
	for _, s := range []string{"从手机添加第一个 Provider", r.state().URL} {
		if !tt.HasText(s) {
			t.Errorf("no %q in %q", s, tt.Texts())
		}
	}
	if !hasTextPart(tt, "等待发送") {
		t.Errorf("no countdown in %q", tt.Texts())
	}
	if b := tvGet(t, r.state().URL); !strings.Contains(b, `name="link"`) {
		t.Fatalf("the address serves no link field: %s", b)
	}
	shown.Set(false)
	tt.Advance(100 * time.Millisecond)
	if r.state().Listening {
		t.Error("still listening off the page")
	}
	noUntracked(t, tt)
}

// 在手机上设置 on a TV opens its code with the focus on 关闭, serving the
// settings page and counting down; 关闭 stops it.
func TestTVRecvDialog(t *testing.T) {
	tvLoopback(t)
	u := snapUI()
	tt := ui.NewTester(func() {
		u.tvs().c = ui.Current()
		u.tvFrame(palette())
	}, 960, 540)
	tt.Advance(100 * time.Millisecond)
	if hasTextPart(tt, "在手机上设置") {
		t.Fatalf("open before it was asked: %q", tt.Texts())
	}
	u.tvOpen(true)
	tt.Advance(500 * time.Millisecond)
	tr := u.tv()
	if !tr.open.Peek() || tr.r == nil || !tr.r.state().Listening {
		t.Fatalf("not open and listening: %q", tt.Texts())
	}
	if !hasTextPart(tt, "在手机上设置") || !hasTextPart(tt, "内没有操作就停止") || !tt.HasText(tr.r.state().URL) {
		t.Errorf("the dialog doesn't show the code's words, address and countdown: %q", tt.Texts())
	}
	if tr.r.timeout != tvSettingsTimeout || tvSettingsTimeout != 10*time.Minute || tvReceiveTimeout != 5*time.Minute {
		t.Error("timeouts")
	}
	if got := tvFocused(tt); got != "关闭" {
		t.Errorf("opened with the focus on %q, want 关闭", got)
	}
	// The countdown is read again each second (it counts by the wall
	// clock, which the tester's doesn't move).
	rev := tr.rev.Peek()
	tt.Advance(2 * time.Second)
	if tr.rev.Peek() < rev+2 {
		t.Errorf("the countdown was read %d times in 2s", tr.rev.Peek()-rev)
	}
	r := tr.r
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if tr.open.Peek() || r.state().Listening || hasTextPart(tt, "内没有操作就停止") {
		t.Errorf("closed, still open %v or listening %v", tr.open.Peek(), r.state().Listening)
	}
	noUntracked(t, tt)
}
