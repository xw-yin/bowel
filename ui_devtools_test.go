package main

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"

	"github.com/oboo/moho/internal/devtools"
)

func toolsFixture() []devtools.Tool {
	return []devtools.Tool{
		{ID: devtools.Dockerd, State: devtools.Off, Source: devtools.SourceNone, Guard: devtools.GuardNeed, Restart: true, File: "~/.colima/default/colima.yaml"},
		{ID: devtools.Containers, State: devtools.Stale, Source: devtools.SourceBowel, Applied: devtools.AppliedProxy, Guard: devtools.GuardNeed, Port: 7890, File: "~/.docker/config.json"},
		{ID: devtools.Shell, State: devtools.On, Source: devtools.SourceOwn, Value: "http://127.0.0.1:7899", File: "~/.zshenv"},
		{ID: devtools.Langs, State: devtools.On, Source: devtools.SourceFollow},
		{ID: devtools.GitHTTPS, State: devtools.On, Source: devtools.SourceFollow, File: "~/.gitconfig"},
		{ID: devtools.GitSSH, State: devtools.Off, Source: devtools.SourceNone, Guard: devtools.GuardAuto, File: "~/.ssh/config"},
	}
}

// toolsShot saves the frame when BOWEL_TOOL_SHOTS names a directory.
func toolsShot(t *testing.T, tt *ui.Tester, name string) {
	dir := os.Getenv("BOWEL_TOOL_SHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// toolsParts is the tools' section of the 模式 cell over tools, with the
// quit dialog, as the window has them: they run while the window's other
// files wait to be ported.
func toolsParts(t *testing.T, tools []devtools.Tool) (*UI, *ui.Tester) {
	t.Helper()
	return toolsPartsOf(t, snapUI(), tools)
}

func TestToolsInHero(t *testing.T) {
	onTablet(t)
	needTools(t)
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Tools = toolsFixture() })
	tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{})
	tt.Advance(time.Second)
	toolsShot(t, tt, "card")
	if !tt.HasText("3 个开发工具未接入") {
		t.Error("开发者配置, folded, doesn't say how many are missing")
	}
	u.home.devOpen.Set(true)
	tt.Advance(time.Second)
	for _, s := range []string{"开发工具", "3 个未接入流量"} {
		if !tt.HasText(s) {
			t.Errorf("unfolded, no %q in 开发工具's row: %q", s, tt.Texts())
		}
	}
	u.home.devOpen.Set(false)
	// In English one tool is one tool.
	i18n.Set("en")
	u.editSnap(func(s *Snapshot) { s.Tools = s.Tools[1:4] }) // only Docker's containers missing
	tt.Advance(time.Second)
	if !tt.HasText("1 dev tool not on the proxy") {
		t.Errorf("one missing tool, in English: %q", tt.Texts())
	}
	i18n.Set("zh")
	u.editSnap(func(s *Snapshot) { s.Tools = toolsFixture() })
	tt.Advance(time.Second)

	u.home.x.Set("takeover")
	u.hero.goSec.Set("tools")
	u.showTools()
	tt.Frame()
	tt.Advance(2 * time.Second)
	toolsShot(t, tt, "list")
	for _, s := range []string{"开发工具", "Docker 拉镜像", "不走", "接入", "更新地址", "跟随终端", "改为直连"} {
		if !tt.HasText(s) {
			t.Errorf("no %q", s)
		}
	}
	for _, s := range []string{"配置位置"} {
		if tt.HasText(s) {
			t.Errorf("%q should be gone", s)
		}
	}
	if tt.HasText("编辑规则…") {
		t.Error("rules are still here")
	}
	noUntracked(t, tt)
}

// The section's head counts what is missing; its rows show under 查看.
func TestToolsSection(t *testing.T) {
	needTools(t)
	u, tt := toolsParts(t, toolsFixture())
	for _, s := range []string{"开发工具", "3 个开发工具未接入流量", "收起", "Docker 拉镜像", "不走", "接入", "更新地址", "跟随终端", "改为直连", "全部撤销 1"} {
		if !tt.HasText(s) {
			t.Errorf("no %q in %q", s, tt.Texts())
		}
	}
	if err := tt.Click("收起"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if u.toolsState().list.Peek() || tt.HasText("Docker 拉镜像") || !tt.HasText("查看") {
		t.Errorf("收起 left the rows: %q", tt.Texts())
	}
	// A tool brought on follows: the head counts one less.
	u.editSnap(func(s *Snapshot) {
		s.Tools = slices.Clone(s.Tools)
		s.Tools[0].State = devtools.On
	})
	tt.Advance(time.Second)
	if !tt.HasText("2 个开发工具未接入流量") {
		t.Errorf("the head didn't follow: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

func TestQuitDialog(t *testing.T) {
	tools := toolsFixture()
	tools[0].State, tools[0].Applied, tools[0].Source = devtools.On, devtools.AppliedProxy, devtools.SourceBowel
	if got := len(toolsAtRisk(tools)); got != 2 {
		t.Fatalf("at risk: %d", got)
	}
	u := snapUI()
	u.editSnap(func(s *Snapshot) { s.Tools = tools })
	tt := ui.NewTester(func() { u.quitDialog(palette()) }, 1060, 760)
	u.quitOpen.Set(true)
	tt.Advance(time.Second)
	toolsShot(t, tt, "quit")
	for _, s := range []string{"退出后，2 个工具会连不上", "撤销 1 项后退出", "仍然退出"} {
		if !tt.HasText(s) {
			t.Errorf("no %q", s)
		}
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if u.quitOpen.Peek() || tt.HasText("仍然退出") {
		t.Errorf("取消 left the dialog: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

func TestPanelCopiesTerminalCommand(t *testing.T) {
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Dev.Exports = "export http_proxy=x" })
	tt := ui.NewTesterWith(u.panelView, 320, 620, ui.TesterOptions{})
	tt.Advance(time.Second)
	toolsShot(t, tt, "panel")
	if err := tt.Click("复制终端代理命令"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("已复制") {
		t.Errorf("no feedback in %q", tt.Texts())
	}
	tt.Advance(3 * time.Second)
	tt.Frame()
	if !tt.HasText("复制终端代理命令") {
		t.Errorf("the label didn't come back: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// A button that restarts Colima asks twice; the others act on the first click.
func TestColimaButtonAsksTwice(t *testing.T) {
	needTools(t)
	u, tt := toolsParts(t, toolsFixture())
	if err := tt.Click("接入"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := u.toolsState().armed.Peek(); got != devtools.Dockerd+devtools.KindApply || !tt.HasText("再点一次，会重启 Colima") {
		t.Errorf("armed %q, texts %q", got, tt.Texts())
	}
	noUntracked(t, tt)
}

func TestShellRowCopies(t *testing.T) {
	needTools(t)
	u := snapUI()
	u.editSnap(func(s *Snapshot) { s.Dev.Exports = "export a=1" })
	_, tt := toolsPartsOf(t, u, toolsFixture())
	if err := tt.Click("复制命令"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != "export a=1" {
		t.Errorf("copied %q", got)
	}
	noUntracked(t, tt)
}

// toolsPartsOf is toolsParts over u.
func toolsPartsOf(t *testing.T, u *UI, tools []devtools.Tool) (*UI, *ui.Tester) {
	t.Helper()
	u.editSnap(func(s *Snapshot) { s.Tools = tools })
	u.showTools()
	tt := ui.NewTester(func() {
		p := palette()
		ui.Column().Children(func() { u.toolsSection(p) })
		u.quitDialog(p)
	}, 1060, 1400)
	tt.Advance(2 * time.Second)
	return u, tt
}

// needTools skips a test of the developer tools' rows on a system where
// bowel does not connect them, which leaves the rows out.
func needTools(t *testing.T) {
	t.Helper()
	if !devtools.Supported() {
		t.Skip("developer tools aren't connected on this system")
	}
}

// fakeTools puts a home for devtools to plan in, and records what is
// written and tested instead of asking the app.
func fakeTools(t *testing.T) (o devtools.Options, wrote *[]devtools.Change, tested *[]string) {
	dir := t.TempDir()
	o = devtools.Options{Home: filepath.Join(dir, "home"), DataDir: filepath.Join(dir, "data"), Port: 7899, Shell: "zsh", Netcat: "openbsd"}
	if err := os.MkdirAll(filepath.Join(o.Home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(o.Home, ".ssh/config"), []byte("Host work\n  User me\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	wrote, tested = &[]devtools.Change{}, &[]string{}
	var mu sync.Mutex
	oldPlan, oldCommit, oldTest := planTool, commitTool, testTool
	planTool = func(_ *UI, id, kind string) (devtools.Change, error) { return devtools.Plan(o, id, kind) }
	commitTool = func(_ *UI, c devtools.Change) error {
		mu.Lock()
		defer mu.Unlock()
		*wrote = append(*wrote, c)
		return nil
	}
	testTool = func(_ *UI, id string) devtools.Check {
		mu.Lock()
		*tested = append(*tested, id)
		mu.Unlock()
		return devtools.Check{Result: devtools.CheckOK, What: "ssh -T git@github.com", Via: "exec nc -X 5 -x 127.0.0.1:7899 github.com 22", Took: 1300 * time.Millisecond}
	}
	t.Cleanup(func() { planTool, commitTool, testTool = oldPlan, oldCommit, oldTest })
	return o, wrote, tested
}

// 接入 shows the file and the lines it will add before anything is
// written; 写入 writes exactly that, 取消 nothing.
func TestToolPreview(t *testing.T) {
	needTools(t)
	o, wrote, _ := fakeTools(t)
	// Git SSH, not connected.
	_, tt := toolsParts(t, append([]devtools.Tool{{ID: devtools.Shell, State: devtools.On, Source: devtools.SourceOwn}}, toolsFixture()[5:]...))
	if err := tt.Click("接入"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	shot(t, tt, "tools-preview")
	for _, s := range []string{"Git SSH：写入前看一下", "~/.ssh/config", "+   ProxyCommand nc -X 5 -x 127.0.0.1:7899 %h %p", "  Host work", "写入", "取消"} {
		if !tt.HasText(s) {
			t.Errorf("no %q in %q", s, tt.Texts())
		}
	}
	if tt.HasText("重启 Colima") {
		t.Error("a tool that doesn't restart Colima says it will")
	}
	if b, _ := os.ReadFile(filepath.Join(o.Home, ".ssh/config")); string(b) != "Host work\n  User me\n" {
		t.Fatalf("written before 写入: %q", b)
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if len(*wrote) != 0 || tt.HasText("写入前看一下") {
		t.Fatalf("取消: wrote %v", *wrote)
	}
	if err := tt.Click("接入"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.Click("写入"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 50 && len(*wrote) == 0; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	want, _ := devtools.Plan(o, devtools.GitSSH, devtools.KindApply)
	if len(*wrote) != 1 || len((*wrote)[0].Files) != 1 || (*wrote)[0].Files[0].After != want.Files[0].After {
		t.Errorf("wrote %+v", *wrote)
	}
	noUntracked(t, tt)
}

// Colima's button still asks twice, and the preview it then shows says
// that writing restarts Colima.
func TestColimaPreviewSaysRestart(t *testing.T) {
	needTools(t)
	o, _, _ := fakeTools(t)
	if err := os.MkdirAll(filepath.Join(o.Home, ".colima/default"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(o.Home, ".colima/default/colima.yaml"), []byte("cpu: 2\ndocker: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	u, tt := toolsParts(t, toolsFixture())
	if err := tt.Click("接入"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if u.toolsState().open.Peek() {
		t.Fatal("the first press opened the preview")
	}
	if err := tt.Click("再点一次，会重启 Colima"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	shot(t, tt, "tools-preview-colima")
	for _, s := range []string{"Docker 拉镜像：写入前看一下", "~/.colima/default/colima.yaml", "- docker: {}", "Colima 会重启，正在运行的容器会停下。", "写入并重启 Colima"} {
		if !tt.HasText(s) {
			t.Errorf("no %q in %q", s, tt.Texts())
		}
	}
	noUntracked(t, tt)
}

// 测试 is offered only on a tool that goes through Bowel and has a check;
// its result takes the place of the reason under the row.
func TestToolTestButton(t *testing.T) {
	needTools(t)
	_, _, tested := fakeTools(t)
	u, tt := toolsParts(t, []devtools.Tool{
		{ID: devtools.Langs, State: devtools.On, Source: devtools.SourceFollow},
		{ID: devtools.GitSSH, State: devtools.On, Source: devtools.SourceBowel, Applied: devtools.AppliedProxy, Port: 7899, Guard: devtools.GuardAuto},
	})
	if n := strings.Count(strings.Join(tt.Texts(), "\n"), "测试\n"); n != 1 && !tt.HasText("测试") {
		t.Fatalf("buttons: %q", tt.Texts())
	}
	if err := tt.Click("测试"); err != nil {
		t.Fatal(err)
	}
	// The result comes back through the window (Context.Post), which the
	// tester runs as it advances. The test runs in a goroutine, which the
	// tester's clock doesn't wait for.
	k := u.toolsState().checks
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		_, done := k.done.Peek()[devtools.GitSSH]
		if done && !k.running.Peek()[devtools.GitSSH] {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the test never came back")
		}
		tt.Advance(10 * time.Millisecond)
	}
	tt.Advance(time.Second)
	shot(t, tt, "tools-tested")
	if len(*tested) != 1 || (*tested)[0] != devtools.GitSSH {
		t.Errorf("tested %q", *tested)
	}
	if !tt.HasText("✓ ssh -T git@github.com 经 Bowel") {
		t.Errorf("no result in %q", tt.Texts())
	}
	// Once its state changes the result says nothing about it.
	u.editSnap(func(s *Snapshot) {
		s.Tools = slices.Clone(s.Tools)
		s.Tools[1].State = devtools.Stale
	})
	tt.Frame()
	if tt.HasText("✓ ssh") {
		t.Error("an old result shows")
	}
	if tt.HasText("测试") {
		t.Error("测试 on a tool that doesn't go through Bowel")
	}
	noUntracked(t, tt)
}

func TestToolsFoot(t *testing.T) {
	needTools(t)
	_, tt := toolsParts(t, []devtools.Tool{
		{ID: devtools.Shell, State: devtools.On, Source: devtools.SourceOwn},
		{ID: devtools.GitSSH, State: devtools.Off, Source: devtools.SourceNone},
	})
	for _, s := range []string{"没装的：Colima · Git · Go · pip · Homebrew", "在终端里撤销全部：", "bowel devtools off", "重新检测"} {
		if !tt.HasText(s) {
			t.Errorf("no %q in %q", s, tt.Texts())
		}
	}
	noUntracked(t, tt)
}

// The two lists on their shared columns, light and dark, for MOHO_SHOTS.
func TestToolsAndSourcesShots(t *testing.T) {
	needTools(t)
	for _, dark := range []bool{false, true} {
		u := fixtureUI()
		u.editSnap(func(s *Snapshot) { s.Tools, s.Sources = toolsFixture(), sourcesFixture(true) })
		u.home.x.Set("takeover")
		u.hero.srcList.Set(true)
		u.hero.srcOpen.Set(devtools.SourcePyPI)
		u.hero.goSec.Set("tools")
		u.showTools()
		tt := ui.NewTesterWith(u.view, 1060, 1000, ui.TesterOptions{Dark: dark})
		tt.Advance(2 * time.Second)
		tt.Scroll(ui.Point{X: 300, Y: 600}, 0, 2000)
		tt.Advance(time.Second)
		shot(t, tt, map[bool]string{false: "tools-sources", true: "tools-sources-dark"}[dark])
		for _, s := range []string{"开发工具", "依赖源", "pip", "镜像 pypi.tuna.tsinghua.edu.cn", "使用中", "bowel devtools off"} {
			if !tt.HasText(s) {
				t.Errorf("no %q", s)
			}
		}
		noUntracked(t, tt)
	}
}
