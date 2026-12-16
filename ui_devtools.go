package main

// 开发工具, inside the 模式 cell: which tools reach the proxy, a switch for
// each, and what quitting will break.

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/devtools"
	"github.com/oboo/moho/internal/i18n"
)

func toolName(id string) string {
	switch id {
	case devtools.Dockerd:
		return i18n.T("Docker 拉镜像", "Docker pulls")
	case devtools.Containers:
		return i18n.T("容器和 docker build", "Containers and docker build")
	case devtools.Shell:
		return i18n.T("终端环境", "Terminal")
	case devtools.Langs:
		return "Go · pip · Homebrew"
	case devtools.GitHTTPS:
		return "Git HTTPS"
	case devtools.GitSSH:
		return "Git SSH"
	}
	return id
}

func toolSub(id string) string {
	switch id {
	case devtools.Dockerd:
		return "Colima · dockerd"
	case devtools.Containers:
		return i18n.T("含里面的 apt、pip、npm", "With the apt, pip and npm inside")
	case devtools.Shell:
		return "zsh"
	case devtools.Langs:
		return i18n.T("读环境变量的工具", "Tools that read the environment")
	case devtools.GitHTTPS:
		return "github.com"
	case devtools.GitSSH:
		return "git@github.com"
	}
	return ""
}

func toolStateWord(s string) string {
	switch s {
	case devtools.On:
		return i18n.T("走 Bowel", "Via Bowel")
	case devtools.Off:
		return i18n.T("不走", "Not via Bowel")
	case devtools.Other:
		return i18n.T("走别的代理", "Another proxy")
	case devtools.Stale:
		return i18n.T("地址过期", "Out of date")
	}
	return i18n.T("未知", "Unknown")
}

func (p *pal) toolStateColor(s string) style.Color {
	switch s {
	case devtools.On:
		return p.good
	case devtools.Off:
		return p.signal
	case devtools.Other, devtools.Stale:
		return p.warn
	}
	return p.mute
}

func (u *UI) toolWhy(t devtools.Tool) string {
	switch {
	case t.State == devtools.Unknown:
		return i18n.T("读不到有效配置，展开后实测确认", "Couldn't be read. Open it and test")
	case t.Pending:
		return i18n.T("配置已写入，重启 Colima 后生效", "Written. Takes effect when Colima restarts")
	case t.State == devtools.Stale:
		return fmt.Sprintf(i18n.T("指向 %d，Bowel 现在用 %d，工具连不上代理", "Points at %d, but Bowel now uses %d, so it can't reach the proxy"), t.Port, u.snap.Get().Settings.MixedPort)
	case t.Applied == devtools.AppliedProxy:
		return i18n.T("已写入代理，指向 Bowel 当前端口", "Proxy written, pointing at Bowel's current port")
	case t.Applied == devtools.AppliedDirect:
		return i18n.T("已单独关闭这个工具的代理，直接连接", "Its proxy is turned off; it connects directly")
	case t.Source == devtools.SourceFollow:
		return i18n.T("继承终端的环境变量，没有单独配置", "Follows the terminal's environment, with no setting of its own")
	case t.State == devtools.Other:
		return fmt.Sprintf(i18n.T("指向 %s，不是 Bowel 的端口", "Points at %s, which isn't Bowel's port"), t.Value)
	case t.Source == devtools.SourceOwn && t.State == devtools.On:
		return fmt.Sprintf(i18n.T("你自己配的，指向 %s", "Your own setting, pointing at %s"), t.Value)
	case t.Source == devtools.SourceOwn:
		return i18n.T("你自己关掉了代理", "You turned its proxy off yourself")
	}
	return i18n.T("没有配置代理", "No proxy is set")
}

func toolQuitSay(id string) string {
	if id == devtools.Dockerd {
		return i18n.T("docker pull 会失败", "docker pull will fail")
	}
	return i18n.T("新建的容器和 docker build 会失败", "New containers and docker build will fail")
}

func toolsMissing(list []devtools.Tool) []devtools.Tool {
	var out []devtools.Tool
	for _, t := range list {
		if t.State != devtools.On {
			out = append(out, t)
		}
	}
	return out
}

// toolsAtRisk are those that fail without bowel running.
func toolsAtRisk(list []devtools.Tool) []devtools.Tool {
	var out []devtools.Tool
	for _, t := range list {
		if t.Guard == devtools.GuardNeed && t.Applied == devtools.AppliedProxy {
			out = append(out, t)
		}
	}
	return out
}

// The columns that the tools' rows and the sources' rows share, so that
// the two lists line up: name and why, the state, the buttons.
const (
	colState = 76
	colActs  = 206
	colGap   = 14
)

// toolsUI is the tools' section's state: the list shown, the change
// waiting for its second click, the change being looked at before it is
// written, and what the tests found.
type toolsUI struct {
	list *ui.Signal[bool]
	// armed is the tool and kind (t.ID+kind) whose button asks for its
	// second click; allArmed, 全部撤销's.
	armed    *ui.Signal[string]
	allArmed *ui.Signal[bool]
	// at is when the tools were last read again.
	at time.Time
	// open: the preview of preview is up.
	open    *ui.Signal[bool]
	preview *ui.Signal[toolPreview]
	checks  toolChecks
}

func newToolsUI() toolsUI {
	return toolsUI{
		list:     ui.NewSignal(false),
		armed:    ui.NewSignal(""),
		allArmed: ui.NewSignal(false),
		open:     ui.NewSignal(false),
		preview:  ui.NewSignalFunc(toolPreview{}, nil),
		checks: toolChecks{
			running: ui.NewSignalFunc(map[string]bool{}, nil),
			done:    ui.NewSignalFunc(map[string]toolCheck{}, nil),
		},
	}
}

// toolsState is the home's toolsUI, made the first time it is asked for.
func (u *UI) toolsState() *toolsUI {
	if u.home.tools.list == nil {
		u.home.tools = newToolsUI()
	}
	return &u.home.tools
}

// showTools opens the 模式 cell's list of tools.
func (u *UI) showTools() { u.toolsState().list.Set(true) }

type toolPreview struct {
	tool   devtools.Tool
	change devtools.Change
	err    string
}

// toolChecks are the tests running and done. A test runs on another
// goroutine and posts its result to the window's (testToolNow), so both
// change only there.
type toolChecks struct {
	running *ui.Signal[map[string]bool]
	done    *ui.Signal[map[string]toolCheck]
}

// toolCheck is a test's result, and the state the tool was in: when that
// changes, the result no longer says anything about it.
type toolCheck struct {
	state string
	check devtools.Check
}

// get is id's test: whether it runs, and its last result if it has one.
// Read in a binding, it follows them.
func (k *toolChecks) get(id string) (running bool, done toolCheck, ok bool) {
	done, ok = k.done.Get()[id]
	return k.running.Get()[id], done, ok
}

func (k *toolChecks) clear() { k.done.Set(map[string]toolCheck{}) }

// The app's side of a preview, a write and a test; tests put their own.
var (
	planTool   = func(u *UI, id, kind string) (devtools.Change, error) { return u.app.planTool(id, kind) }
	commitTool = func(u *UI, c devtools.Change) error { return u.app.commitTool(c) }
	testTool   = func(u *UI, id string) devtools.Check { return u.app.testTool(id) }
)

// toolsSection is the section of the expanded 模式 cell: a head with what
// is missing and what can be done to all, then a tool to a row.
func (u *UI) toolsSection(p *pal) {
	if !devtools.Supported() || onMobile {
		return
	}
	ts := u.toolsState()
	u.keepToolsFresh(ts)
	tools := ui.NewMemoFunc(func() []devtools.Tool { return u.snap.Get().Tools }, slices.Equal[[]devtools.Tool])
	missing := func() int { return len(toolsMissing(tools.Get())) }
	line := func() string {
		if n := missing(); n > 0 {
			return fmt.Sprintf(i18n.T("%d 个开发工具未接入流量", "%d developer tools aren't on the proxy"), n)
		}
		return i18n.T("开发工具都已接入流量", "All developer tools are on the proxy")
	}
	col := func() style.Color {
		if missing() > 0 {
			return p.warn
		}
		return p.ink2
	}
	label := func() string {
		if ts.list.Get() {
			return i18n.T("收起", "Hide")
		}
		return i18n.T("查看", "Show")
	}
	u.toolPreviewDialog(p, ts)
	toggle := func() { ts.list.Set(!ts.list.Peek()) }
	secHead(p, i18n.T("开发工具", "Developer tools"), line, col, toggle, func() {
		ui.Show(func() bool { return u.pending("tools-detect") }, func() {
			shimmer(ui.Text(i18n.T("正在检测…", "Detecting…")).Style(style.FontSize(textMeta), style.FontWeight(600), style.NoWrap(true)), true, p)
		}, func() {
			secLink(p, i18n.T("重新检测", "Detect again")).Key("tools-detect").OnClick(func() { u.redetectTools() })
		})
		u.toolsUndoAll(p, ts, tools)
		selectBtn(p, label, ctlS, ts.list.Get).Key("tools-list").OnClick(toggle)
	}).Key("tools-head")
	ui.Show(ts.list, func() {
		rowsCard(p, func() {
			ui.For(tools, func(t devtools.Tool) string { return t.ID }, func(t devtools.Tool) {
				first := func() bool {
					all := tools.Get()
					return len(all) > 0 && all[0].ID == t.ID
				}
				u.toolRow(p, ts, t, first)
			})
		})
		absent := func() []string { return devtools.Absent(tools.Get()) }
		ui.Row().Key("tools-foot").Style(style.Gap(4), style.Margin(8, 0, 0, 0), style.Align(style.Baseline), style.Wrap(true)).Children(func() {
			ui.Show(func() bool { return len(absent()) > 0 }, func() {
				ui.Text(func() string {
					return i18n.T("没装的：", "Not installed: ") + strings.Join(absent(), " · ") + "　·　"
				}).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.NoWrap(true))
			})
			ui.Text(i18n.T("在终端里撤销全部：", "To undo all in a terminal: ")).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.NoWrap(true))
			ui.Text("bowel devtools off").Style(style.Font(actMono), style.FontSize(textMeta), style.TextColor(p.ink2), style.NoWrap(true)).Selectable()
		})
	})
}

// keepToolsFresh reads the tools again while the section shows, at most
// once a minute.
func (u *UI) keepToolsFresh(ts *toolsUI) {
	c := ui.Current()
	if u.app == nil {
		return
	}
	var stop func()
	var tick func()
	tick = func() {
		if now := c.Now(); now.Sub(ts.at) > time.Minute {
			ts.at = now
			go u.app.refreshTools()
		}
		stop = c.After(time.Minute, tick)
	}
	tick()
	ui.OnCleanup(func() { stop() })
}

// redetectTools reads the tools again; what the tests found goes, as it
// may no longer hold.
func (u *UI) redetectTools() {
	u.toolsState().checks.clear()
	if u.app == nil {
		return
	}
	go func() {
		u.app.redetectTools()
		u.toast(fmt.Sprintf(i18n.T("已重新检测 %d 个开发工具", "Detected %d developer tools again"), len(u.app.toolsView())))
	}()
}

// secHead is the head of a section of the expanded 模式 cell: its kicker,
// a sentence, and its controls on the right.
// A press anywhere on it but its controls does toggle, showing or hiding
// its rows, rather than going through to the cell, which would close.
func secHead[L string | func() string, C style.ColorValue](p *pal, title string, line L, col C, toggle func(), controls func()) ui.Element {
	b := ui.ButtonBase().Style(style.Direction(style.Horizontal), style.Gap(10), style.Margin(22, 0, 8, 0), style.Align(style.Center), style.Justify(style.Start), style.Cursor(style.CursorPointer)).Role(ui.RoleGroup).OnClick(toggle)
	return b.Children(func() {
		kicker(p, title).Style(style.NoWrap(true))
		ui.Text(line).Style(style.FontSize(textMeta), style.FontWeight(600), style.TextColor(col), style.Grow(1), style.Basis(0), style.MinWidth(0), style.MaxLines(1), style.Ellipsis("…"))
		ui.Row().Style(style.Gap(12), style.Align(style.Center), style.NoShrink(true)).Children(controls)
	})
}

// secLink is a word to press in a section's head.
func secLink[L string | func() string](p *pal, label L) ui.Element {
	b := ui.ButtonBase().Group().Style(style.Padding(4, 0))
	return b.Children(func() {
		var w ui.Element
		if get, ok := any(label).(func() string); ok {
			w = p.wordOf(get)
		} else {
			w = p.word(any(label).(string))
		}
		w.Style(style.FontSize(textMeta), style.FontWeight(600), style.TextColor(p.ink), style.NoWrap(true))
	})
}

// rowsCard is the card that a section's rows sit in.
func rowsCard(p *pal, rows func()) ui.Element {
	return cardFrame(ui.Column(), p).Style(style.Overflow(style.Clip)).Children(rows)
}

// gridRow is one row on the shared columns: name and what it is, state,
// buttons, then a line under all three and whatever opens under it.
// A press on it where nothing answers does click, if there is one, and
// never goes through to the cell, which would close. All rows but the
// first have a line over them.
func gridRow[F bool | func() bool](p *pal, first F, name, sub string, state func(), acts func(), under func(), click func()) ui.Element {
	r := ui.ButtonBase().Key("row").Style(style.Direction(style.Vertical), style.Align(style.Stretch), style.Justify(style.Start), style.Padding(9, 14), style.Cursor(style.CursorDefault)).Role(ui.RoleGroup)
	if click != nil {
		r.Style(style.Cursor(style.CursorPointer)).OnClick(click)
	} else {
		r.OnClick(func() {})
	}
	isFirst := boolOf(first)
	r.Style(style.When(func() bool { return !isFirst() }, ruleT(p), style.BorderColor(p.hair2)))
	return r.Children(func() {
		ui.Row().Style(style.Gap(colGap), style.Align(style.Center), style.MinHeight(26)).Children(func() {
			ui.Row().Style(style.Gap(7), style.Align(style.Baseline), style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				disp(ui.Text(name), p).Style(style.FontSize(textBody), style.FontWeight(600), style.TextColor(p.ink), style.NoWrap(true))
				if sub != "" {
					ui.Text(sub).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.SingleLine(true), style.MinWidth(0), style.Shrink(1))
				}
			})
			ui.Column().Style(style.Width(colState), style.NoShrink(true)).Children(state)
			ui.Row().Style(style.MinWidth(colActs), style.NoShrink(true), style.Gap(6), style.Justify(style.End), style.Align(style.Center)).Children(acts)
		})
		if under != nil {
			under()
		}
	})
}

// tb is a row's small round button; primary is the one to press.
func tb(p *pal, label string, primary bool) ui.Element {
	return tbIn(p, label, primary, false)
}

// tbIn is tb, or with warn the warning's fill: the button asking for its
// second click.
func tbIn(p *pal, label string, primary, warn bool) ui.Element {
	b := ui.ButtonBase().Label(label)
	k := ctlPlain
	if primary {
		k = ctlPrimary
	}
	col := ctlFrame(b, p, k, ctlS)
	if warn {
		black := style.RGB(0, 0, 0)
		b.Style(style.Background(p.warn), style.BorderWidth(1), style.BorderColor(p.warn),
			style.Pressed(style.Background(p.warn.Mix(black, .15)), style.BorderColor(p.warn.Mix(black, .15))))
		col = fixedColor(style.RGB(255, 255, 255))
	}
	return b.Children(func() { ctlWord(p, label, col, 600) })
}

// toolsMine counts the tools whose setting bowel wrote, and says whether
// undoing them restarts Colima.
func toolsMine(list []devtools.Tool) (n int, restarts bool) {
	for _, t := range list {
		if t.Source == devtools.SourceBowel {
			n++
			restarts = restarts || t.Restart
		}
	}
	return n, restarts
}

// toolsUndoAll is 全部撤销 in the head, while bowel has written any tool's
// setting; with one that restarts Colima among them it asks twice.
func (u *UI) toolsUndoAll(p *pal, ts *toolsUI, tools *ui.Memo[[]devtools.Tool]) {
	ui.Show(func() bool { n, _ := toolsMine(tools.Get()); return n > 0 }, func() {
		label := func() string {
			if ts.allArmed.Get() {
				return i18n.T("再点一次，会重启 Colima", "Press again; Colima will restart")
			}
			n, _ := toolsMine(tools.Get())
			return fmt.Sprintf(i18n.T("全部撤销 %d", "Undo all %d"), n)
		}
		ui.DynamicOn(func() bool { return u.pending("tools") }, func(busy bool) {
			shimmer(secLink(p, label).Key("tools-undo").OnClick(func() {
				if _, restarts := toolsMine(tools.Peek()); restarts && !ts.allArmed.Peek() {
					ts.allArmed.Set(true)
					return
				}
				ts.allArmed.Set(false)
				u.do(u.app.undoAllTools)
			}), busy, p)
		})
	})
}

// toolRow is t's row. The list makes it again when t changes; what runs
// and what a test found change in it.
func (u *UI) toolRow(p *pal, ts *toolsUI, t devtools.Tool, first func() bool) {
	running := func() bool { r, _, _ := ts.checks.get(t.ID); return r }
	ui.Column().Key(t.ID).Children(func() {
		gridRow(p, first, toolName(t.ID), toolSubOf(t), func() {
			ui.Text(toolStateWord(t.State)).Style(style.FontSize(textMeta), style.FontWeight(600), style.TextColor(p.toolStateColor(t.State)), style.MaxLines(2))
		}, func() {
			u.toolActions(p, ts, t, running)
		}, func() {
			// The reason, or what a test of the tool in this state found;
			// nothing while one runs.
			why := func() (string, style.Color) {
				run, done, tested := ts.checks.get(t.ID)
				switch {
				case run:
					return "", p.mute
				case tested && done.state == t.State:
					return checkWord(done.check), p.checkColor(done.check)
				}
				return u.toolWhy(t), p.mute
			}
			text := func() string { s, _ := why(); return s }
			ui.Show(func() bool { return text() != "" }, func() {
				ui.Text(text).Style(style.FontSize(textMeta), style.TextColor(func() style.Color { _, col := why(); return col }), style.Margin(2, 0, 0, 0), style.MaxLines(2), style.Ellipsis("…")).Tooltip(text)
			})
		}, nil)
	})
}

func (p *pal) checkColor(k devtools.Check) style.Color {
	if k.OK() {
		return p.good
	}
	return p.warn
}

// checkWord is what a test found, in a sentence.
func checkWord(k devtools.Check) string {
	took := fmt.Sprintf("%.1f s", k.Took.Seconds())
	switch k.Result {
	case devtools.CheckOK:
		return fmt.Sprintf(i18n.T("✓ %s 经 Bowel（%s）成功 · %s", "✓ %s went through Bowel (%s) · %s"), k.What, k.Via, took)
	case devtools.CheckDirect:
		return fmt.Sprintf(i18n.T("✗ %s 没有经过 Bowel，直接连了出去", "✗ %s didn't go through Bowel; it connected directly"), k.What)
	case devtools.CheckElsewhere:
		return fmt.Sprintf(i18n.T("✗ %s 连到了 %s，不是 Bowel 的端口", "✗ %s connected to %s, which isn't Bowel's port"), k.What, k.Via)
	case devtools.CheckFailed:
		return fmt.Sprintf(i18n.T("✗ %s 到了 Bowel，但没有成功：%s", "✗ %s reached Bowel but failed: %s"), k.What, k.Detail)
	}
	return fmt.Sprintf(i18n.T("✗ 没测成：%s", "✗ Couldn't test: %s"), k.Detail)
}

// testToolNow runs a tool's test in the background; the window it is
// called in takes its result back.
func (u *UI) testToolNow(t devtools.Tool) {
	c := ui.Current()
	k := u.toolsState().checks
	if k.running.Peek()[t.ID] {
		return
	}
	k.running.Set(withKey(k.running.Peek(), t.ID, true))
	go func() {
		r := testTool(u, t.ID)
		c.Post(func() {
			k.running.Set(withoutKey(k.running.Peek(), t.ID))
			k.done.Set(withKey(k.done.Peek(), t.ID, toolCheck{state: t.State, check: r}))
		})
	}()
}

// withKey is m and k at v, a new map: m, a signal's, stays as it was.
func withKey[V any](m map[string]V, k string, v V) map[string]V {
	m = maps.Clone(m)
	if m == nil {
		m = map[string]V{}
	}
	m[k] = v
	return m
}

// withoutKey is m without k, a new map.
func withoutKey[V any](m map[string]V, k string) map[string]V {
	m = maps.Clone(m)
	delete(m, k)
	return m
}

// toolActions are the row's buttons, or why there are none: while its
// change is written or its test runs, a word saying so.
func (u *UI) toolActions(p *pal, ts *toolsUI, t devtools.Tool, testing func() bool) {
	c := ui.Current()
	busy := func() string {
		switch {
		case u.pending("tool:" + t.ID):
			return "writing"
		case testing():
			return "testing"
		}
		return ""
	}
	ui.DynamicOn(busy, func(b string) {
		switch b {
		case "writing":
			word := i18n.T("正在写入…", "Writing…")
			if t.Restart {
				word = i18n.T("正在重启 Colima…", "Restarting Colima…")
			}
			shimmer(ui.Text(word).Style(style.FontSize(textMeta), style.TextColor(p.ink2), style.NoWrap(true)), true, p)
			return
		case "testing":
			shimmer(ui.Text(i18n.T("正在测试…", "Testing…")).Style(style.FontSize(textMeta), style.TextColor(p.ink2), style.NoWrap(true)), true, p)
			return
		}
		if t.ID == devtools.Shell {
			tb(p, i18n.T("复制命令", "Copy command"), false).Key("copy").Tooltip(i18n.T("只影响贴入的那个终端窗口", "Only the terminal window you paste it into")).OnClick(func() {
				c.WriteClipboard(u.snap.Peek().Dev.Exports)
				u.toast(i18n.T("已复制代理命令", "Proxy command copied"))
			})
		}
		if t.State == devtools.On && devtools.Testable(t.ID) {
			tb(p, i18n.T("测试", "Test"), false).Key("test").Tooltip(i18n.T("真的发一次请求，看它是不是经过 Bowel", "Send a real request and see whether it goes through Bowel")).OnClick(func() { u.testToolNow(t) })
		}
		var acted bool
		action := func(kind, label string, preview bool) {
			if kind == "" {
				return
			}
			acted = true
			u.toolButton(p, ts, t, kind, label, preview)
		}
		action(t.ProxyAction(), map[string]string{
			devtools.KindApply:  i18n.T("接入", "Connect"),
			devtools.KindUpdate: i18n.T("更新地址", "Update address"),
			devtools.KindUndo:   i18n.T("恢复代理", "Restore proxy"),
		}[t.ProxyAction()], true)
		action(t.DirectAction(), map[string]string{
			devtools.KindUndo:   i18n.T("撤销", "Undo"),
			devtools.KindDirect: i18n.T("改为直连", "Make direct"),
		}[t.DirectAction()], t.DirectAction() == devtools.KindDirect)
		if acted || t.ID == devtools.Shell {
			return
		}
		switch t.Source {
		case devtools.SourceOwn:
			ui.Text(i18n.T("你自己配的", "Your own setting")).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.NoWrap(true))
		case devtools.SourceFollow:
			ui.Text(i18n.T("跟随终端", "Follows the terminal")).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.NoWrap(true))
		}
	})
}

// toolButton does its change. One that writes a tool's config first shows
// what it will write; one that restarts Colima, and so stops the
// containers, first asks for a second click.
func (u *UI) toolButton(p *pal, ts *toolsUI, t devtools.Tool, kind, label string, preview bool) {
	armed := func() bool { return t.Restart && ts.armed.Get() == t.ID+kind }
	ui.DynamicOn(armed, func(on bool) {
		word := label
		if on {
			word = i18n.T("再点一次，会重启 Colima", "Press again; Colima will restart")
		}
		b := tbIn(p, word, kind == devtools.KindApply || kind == devtools.KindUpdate, on).Key(kind).OnClick(func() {
			if t.Restart && !on {
				ts.armed.Set(t.ID + kind)
				return
			}
			ts.armed.Set("")
			if preview {
				u.previewTool(t, kind)
				return
			}
			u.do(func() error { return u.app.changeTool(t.ID, kind) })
		})
		switch {
		case kind != devtools.KindApply:
		case t.Guard == devtools.GuardNeed:
			b.Tooltip(i18n.T("Bowel 不运行时，这个工具会连不上代理", "When Bowel isn't running, this tool can't reach the proxy"))
		case t.Guard == devtools.GuardAuto:
			b.Tooltip(i18n.T("Bowel 不运行时自动直连，不受影响", "When Bowel isn't running, it connects directly"))
		}
	})
}

// previewTool works out what a change will write and shows it; nothing is
// written until 写入.
func (u *UI) previewTool(t devtools.Tool, kind string) {
	ch, err := planTool(u, t.ID, kind)
	pv := toolPreview{tool: t, change: ch}
	if err != nil {
		pv.err = err.Error()
	}
	ts := u.toolsState()
	ts.preview.Set(pv)
	ts.open.Set(true)
}

// diffContext is how many unchanged lines show around a change.
const diffContext = 2

// toolPreviewDialog is the change previewTool worked out, up while ts.open
// holds, made as it opens.
func (u *UI) toolPreviewDialog(p *pal, ts *toolsUI) {
	ui.Dialog(ts.open, func(panel ui.Element) {
		panel.Key("tool-preview")
		pv := ts.preview.Peek()
		t := pv.tool
		closeIt := func() { ts.open.Set(false) }
		dialogBox(panel, p, 520, func() {
			dialogTitle(p, fmt.Sprintf(i18n.T("%s：写入前看一下", "%s: look before it's written"), toolName(t.ID)))
			switch {
			case pv.err != "":
				ui.Text(pv.err).Style(style.FontSize(textBody), style.TextColor(p.warn))
			case len(pv.change.Files) == 0:
				ui.Text(i18n.T("文件里已经是这样了，不用改。", "The file already says this; there's nothing to change.")).Style(style.FontSize(textBody), style.TextColor(p.ink2))
			}
			ui.ScrollView().Key("diffs").Style(style.MaxHeight(340)).Children(func() {
				for _, f := range pv.change.Files {
					ui.Column().Key(f.File).Style(style.Gap(6), style.Margin(0, 0, 8, 0)).Children(func() {
						ui.Row().Style(style.Gap(4), style.Align(style.Baseline)).Children(func() {
							ui.Text(i18n.T("会改 ", "Changes ")).Style(style.FontSize(textBody), style.TextColor(p.ink2), style.NoWrap(true))
							ui.Text(f.File).Style(style.Font(actMono), style.FontSize(textMeta), style.TextColor(p.ink), style.NoWrap(true))
						})
						diffBox(p, f.Diff(diffContext))
					})
				}
			})
			if t.Restart && len(pv.change.Files) > 0 {
				ui.Text(i18n.T("Colima 会重启，正在运行的容器会停下。", "Colima will restart, and the running containers will stop.")).Style(style.FontSize(textBody), style.FontWeight(600), style.TextColor(p.warn))
			}
			dialogFoot(func() {
				if pv.err != "" || len(pv.change.Files) == 0 {
					button(p, i18n.T("关闭", "Close"), ctlPlain, ctlM).Key("close").OnClick(closeIt)
					return
				}
				button(p, i18n.T("取消", "Cancel"), ctlPlain, ctlM).Key("cancel").OnClick(closeIt)
				ok := i18n.T("写入", "Write")
				if t.Restart {
					ok = i18n.T("写入并重启 Colima", "Write and restart Colima")
				}
				pill(p, ok, true).Key("write").OnClick(func() {
					closeIt()
					ts.checks.clear()
					u.do(func() error { return commitTool(u, pv.change) })
				})
			})
		})
	})
}

// diffBox is a file's change, a line to a row: removed lines red, added
// green, a … where unchanged lines are left out.
func diffBox(p *pal, lines []devtools.DiffLine) {
	// A line is never broken: long ones scroll sideways, as in a terminal.
	ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Padding(8, 0), style.Radius(p.r(radiusBox)), style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.hair)).Children(func() {
		ui.Column().Style(style.MinWidth(0)).Children(func() { diffLinesOf(p, lines) })
	})
}

func diffLinesOf(p *pal, lines []devtools.DiffLine) {
	for i, l := range lines {
		text, col := string(l.Op)+" "+l.Text, p.ink2
		row := ui.Row().Key(fmt.Sprint(i)).Style(style.Padding(0, 12))
		switch l.Op {
		case '+':
			col = p.good
			row.Style(style.Background(p.good.Alpha(.09)))
		case '-':
			col = p.signal
			row.Style(style.Background(p.signal.Alpha(.08)))
		case '…':
			text, col = "…", p.mute
		}
		row.Children(func() {
			ui.Text(text).Style(style.Font(actMono), style.FontSize(textMeta), style.LineHeight(leadCode), style.TextColor(col), style.NoWrap(true)).Selectable()
		})
	}
}

// askQuit quits, first saying what will stop working if anything will.
// Only bowel's own quit commands come here: the system's, which a logout
// also uses, must not be held up.
func (u *UI) askQuit() {
	if len(toolsAtRisk(u.snap.Peek().Tools)) == 0 {
		mygo.App.Quit()
		return
	}
	u.panelShow(func() { u.quitOpen.Set(true) })
}

// quitDialog says what quitting will break, while u.quitOpen holds; it is
// made as it opens, for the tools at risk then.
func (u *UI) quitDialog(p *pal) {
	ui.Dialog(u.quitOpen, func(panel ui.Element) {
		panel.Key("quit-tools")
		risk := toolsAtRisk(u.snap.Peek().Tools)
		var can []devtools.Tool
		for _, t := range risk {
			if !t.Restart {
				can = append(can, t)
			}
		}
		closeIt := func() { u.quitOpen.Set(false) }
		dialogBox(panel, p, 420, func() {
			dialogTitle(p, fmt.Sprintf(i18n.T("退出后，%d 个工具会连不上", "After quitting, %d tools won't connect"), len(risk)))
			for _, t := range risk {
				say := toolQuitSay(t.ID)
				if t.Restart {
					say += i18n.T("。撤销要重启 Colima，不在退出时处理", ". Undoing restarts Colima, so it isn't done on the way out")
				}
				ui.Column().Key(t.ID).Style(style.Gap(1)).Children(func() {
					ui.Text(toolName(t.ID)).Style(style.FontSize(textBody), style.FontWeight(600), style.TextColor(p.ink))
					ui.Text(say).Style(style.FontSize(textBody), style.TextColor(p.mute))
				})
			}
			dialogFoot(func() {
				button(p, i18n.T("取消", "Cancel"), ctlPlain, ctlM).Key("cancel").OnClick(closeIt)
				quit := button(p, i18n.T("仍然退出", "Quit anyway"), ctlPlain, ctlM).Key("quit").OnClick(func() { closeIt(); mygo.App.Quit() })
				if len(can) == 0 {
					quit.AutoFocus()
				}
				if len(can) > 0 {
					pill(p, fmt.Sprintf(i18n.T("撤销 %d 项后退出", "Undo %d and quit"), len(can)), true).Key("undo-quit").AutoFocus().OnClick(func() {
						closeIt()
						u.do(func() error {
							defer mygo.App.Quit()
							for _, t := range can {
								if err := u.app.changeTool(t.ID, devtools.KindUndo); err != nil {
									return err
								}
							}
							return nil
						})
					})
				}
			})
		})
	})
}
