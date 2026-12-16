package main

import (
	_ "embed"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	mdparser "github.com/egoist/mygo/ui/markdown/parser"

	"github.com/oboo/moho/internal/i18n"
)

// ---- What the update says ----

func updateInstallHint() string {
	if onAndroid {
		return i18n.T("在浏览器里下载安装包，下载完点开安装", "Downloads the installer in the browser; open it to install")
	}
	return i18n.T("在后台下载并装好，期间网络不受影响；装好后再决定什么时候重启", "Downloads and installs in the background without touching the network; you choose when to restart")
}

func updateRestartHint() string {
	return i18n.T("重启时网络会中断几秒；不重启的话，下次打开 Bowel 时生效", "The network drops for a few seconds while Bowel restarts; otherwise the update takes effect the next time Bowel opens")
}

// updateAction is a link beside the update's words.
type updateAction struct {
	key, label, tip string
	click           func()
}

// updateLine is the update as one line, for the title bar's light and
// its popover, and for the panel.
type updateLine struct {
	dot  string // "accent", "signal" or ""
	text string
	// short is what the title bar's light says when the update heads its
	// list; detail, what the popover says under text.
	short, detail string
	// note is which file the action gets and its size, over the actions:
	// on Android, the APK 去下载 opens (updatePackage).
	note    string
	tip     string
	percent int // of the bar, -1 for none
	busy    bool
	// open, when set, makes the text a link to the new version's notes.
	open    func()
	actions []updateAction
}

// updateLine is what there is to say about updating, nil for nothing. Read
// in a binding, it follows the snapshot.
func (u *UI) updateLine() *updateLine {
	snap := u.snap.Get()
	if up := snap.Update; up != nil {
		var open func()
		tip := ""
		if up.Notes != "" {
			open = func() {
				u.panelClose()
				u.openUpdateNotes()
			}
			tip = fmt.Sprintf(i18n.T("查看 %s 的更新内容", "See what's new in %s"), up.Version)
		}
		switch up.Status {
		case updateAvailable:
			if updateHidden(up) {
				return nil
			}
			return &updateLine{dot: "accent", percent: -1, text: fmt.Sprintf(i18n.T("新版本 %s", "Version %s"), up.Version), open: open, tip: tip,
				short: i18n.T("有新版本", "Update available"), detail: updateInstallHint(), note: updatePackage(up),
				actions: append([]updateAction{{"update-start", updateStartLabel(), updateInstallHint(), func() { go u.app.startUpdate() }}}, u.updateExtraActions(up)...)}
		case updateReady:
			return &updateLine{dot: "accent", percent: -1, text: fmt.Sprintf(i18n.T("%s 已就绪 · 重启以完成更新", "%s is ready · restart to finish"), up.Version), open: open, tip: tip,
				short: i18n.T("重启以完成更新", "Restart to update"), detail: updateRestartHint(),
				actions: []updateAction{{"update-restart", i18n.T("立即重启", "Restart now"), updateRestartHint(), func() { go u.app.restartUpdate() }}}}
		case updateDownloading:
			if up.Percent >= 100 {
				return &updateLine{percent: -1, busy: true, text: i18n.T("正在安装…", "Installing…"), short: i18n.T("正在安装…", "Installing…")}
			}
			return &updateLine{percent: up.Percent, text: fmt.Sprintf(i18n.T("下载 %d%%", "Downloading %d%%"), up.Percent), short: fmt.Sprintf(i18n.T("下载 %d%%", "Downloading %d%%"), up.Percent),
				actions: []updateAction{{"update-cancel", i18n.T("取消", "Cancel"), "", func() { go u.app.cancelUpdate() }}}}
		case updateRestarting:
			return &updateLine{percent: -1, busy: true, text: i18n.T("正在重启…", "Restarting…"), short: i18n.T("正在重启…", "Restarting…")}
		case updateFailed:
			return &updateLine{dot: "signal", percent: -1, text: i18n.T("升级失败", "Update failed"), tip: up.Error, short: i18n.T("升级失败", "Update failed"), detail: firstLine(up.Error),
				actions: []updateAction{{"update-retry", i18n.T("重试", "Retry"), updateInstallHint(), func() { go u.app.startUpdate() }}}}
		}
	}
	just := snap.UpdateInfo.Just
	if just == nil {
		return nil
	}
	dismiss := updateAction{"update-dismiss", i18n.T("知道了", "Dismiss"), "", func() { go u.app.dismissUpdated() }}
	if !just.OK {
		return &updateLine{dot: "signal", percent: -1, text: fmt.Sprintf(i18n.T("升级没有完成，现在仍是 %s", "The update did not finish: still on %s"), snap.Version),
			short:   i18n.T("升级没有完成", "Update didn't finish"),
			actions: []updateAction{dismiss}}
	}
	done := fmt.Sprintf(i18n.T("已升级到 %s", "Updated to %s"), just.To)
	return &updateLine{dot: "accent", percent: -1, text: done, short: done,
		actions: []updateAction{{"update-log", i18n.T("查看更新内容", "See what's new"), "", func() {
			u.panelClose()
			u.openChangelog(just.From)
			go u.app.dismissUpdated()
		}}, dismiss}}
}

// key is what the line shows: the same key, the same line.
func (l *updateLine) key() string {
	if l == nil {
		return ""
	}
	k := fmt.Sprint(l.dot, "|", l.text, "|", l.note, "|", l.tip, "|", l.percent, "|", l.busy, "|", l.open != nil)
	for _, a := range l.actions {
		k += "|" + a.key + ":" + a.label
	}
	return k
}

// updateText is the line's words, made by text, and returned to be laid
// out. With notes to read they are a link to them, underlined under the
// pointer only: the actions beside them are underlined always, and two
// links at rest read as one.
func updateText(p *pal, l *updateLine, text func() ui.Element) ui.Element {
	if l.open == nil {
		t := text()
		if l.tip != "" {
			t.Tooltip(l.tip)
		}
		return shimmer(t, l.busy, p)
	}
	b := ui.ButtonBase().Key("update-notes").Group().Style(s.Justify(s.Start)).Label(l.text).Tooltip(l.tip).OnClick(l.open)
	return b.Children(func() { text().Style(s.GroupHover(s.Underline(true))) })
}

func updateBar(p *pal, percent int) {
	meter(p, float32(percent)/100, p.accent, 3).Style(s.Width(56), s.NoShrink(true))
}

func (l *updateLine) dotColor(p *pal) s.Color {
	if l.dot == "signal" {
		return p.signal
	}
	return p.accent
}

// panelUpdate is the update in the menu bar panel, under the issue: made
// anew as what it says changes.
func (u *UI) panelUpdate(p *pal) {
	ui.DynamicOn(func() string { return u.updateLine().key() }, func(string) {
		l := ui.Untrack(u.updateLine)
		if l == nil {
			return
		}
		col := l.dotColor(p)
		ui.Row().Key("update").Style(s.Margin(0, 10, 10, 10), s.Padding(8, 10), s.Radius(p.r(radiusBox)), s.Background(col.Alpha(.11)), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(3), s.Height(14), s.Radius(p.r(radiusMark)), s.Background(col))
			updateText(p, l, func() ui.Element {
				return ui.Text(l.text).Style(s.FontSize(textMeta), s.TextColor(p.ink))
			}).Style(s.Grow(1), s.Basis(0))
			if l.percent >= 0 {
				updateBar(p, l.percent)
			}
			for _, a := range l.actions {
				ui.ButtonBase().Key(a.key).Label(a.label).OnClick(a.click).Children(func() {
					ui.Text(a.label).Style(s.FontSize(textMeta), s.FontWeight(600), s.Underline(true), s.NoWrap(true), s.TextColor(p.ink))
				})
			}
		})
	})
}

// updateRow is 软件更新 on the 关于 page: where the user can look for a new
// version and install it without waiting for the reminder. Its words follow
// the update; its buttons are made anew as what they can do changes.
func (u *UI) updateRow(p *pal) {
	if optTV {
		u.tvUpdateRow(p)
		return
	}
	title := i18n.T("软件更新", "Software update")
	desc := func() string {
		snap := u.snap.Get()
		info, up := snap.UpdateInfo, snap.Update
		switch {
		case !info.Can:
			return i18n.T("这个版本不能自己升级：开发版，或由系统的包管理器负责更新", "This copy cannot update itself: it is a development build, or its package manager updates it")
		case up == nil && info.Checking:
			return i18n.T("正在检查…", "Checking…")
		case up == nil && info.Latest:
			return fmt.Sprintf(i18n.T("已是最新版本 %s", "%s is the latest version"), snap.Version)
		case up == nil:
			return fmt.Sprintf(i18n.T("当前版本 %s", "Version %s"), snap.Version)
		case up.Status == updateAvailable:
			v := fmt.Sprintf(i18n.T("新版本 %s", "Version %s"), up.Version)
			if pkg := updatePackage(up); pkg != "" {
				v += "，" + pkg
			}
			return v + "，" + updateInstallHint()
		case up.Status == updateReady:
			return fmt.Sprintf(i18n.T("新版本 %s 已装好，重启后生效。", "Version %s is installed and takes effect after a restart. "), up.Version) + updateRestartHint()
		case up.Status == updateDownloading && up.Percent < 100:
			return fmt.Sprintf(i18n.T("下载 %d%%", "Downloading %d%%"), up.Percent)
		case up.Status == updateFailed:
			return i18n.T("升级失败", "Update failed") + "：" + firstLine(up.Error)
		case up.Status == updateRestarting:
			return i18n.T("正在重启…", "Restarting…")
		}
		return i18n.T("正在安装…", "Installing…")
	}
	// What the buttons are made from.
	type row struct {
		can, checking          bool
		status, version, notes string
		percent                int
	}
	now := func() row {
		snap := u.snap.Get()
		r := row{can: snap.UpdateInfo.Can, checking: snap.UpdateInfo.Checking, percent: -1}
		if up := snap.Update; up != nil {
			r.status, r.version, r.notes = string(up.Status), up.Version, up.Notes
			if up.Status == updateDownloading && up.Percent < 100 {
				r.percent = up.Percent
			}
		}
		return r
	}
	optRow(p, title, desc, func() {
		ui.DynamicOn(now, func(r row) {
			// 更新内容 is the new version's, once one is found with notes;
			// its window links to the versions before.
			log := func() {
				if r.status != "" && r.notes != "" {
					btn(p, fmt.Sprintf(i18n.T("%s 更新内容", "What's new in %s"), r.version)).Key("update-notes").OnClick(u.openUpdateNotes)
					return
				}
				btn(p, i18n.T("更新内容", "What's new")).Key("changelog").OnClick(func() { u.openChangelog("") })
			}
			start := func(label string) {
				btn(p, label).Key("update-start").OnClick(func() { go u.app.startUpdate() })
			}
			switch {
			case !r.can:
				log()
			case r.status == "":
				log()
				shimmer(btn(p, i18n.T("检查更新", "Check for updates")).Key("update-check").OnClick(func() {
					if u.app != nil {
						go func() {
							if err := u.app.checkUpdateNow(); err != nil {
								u.settingsToast(fmt.Sprintf(i18n.T("检查更新失败：%s", "Could not check for updates: %s"), firstLine(err.Error())))
							}
						}()
					}
				}), r.checking, p)
			case r.status == updateAvailable:
				log()
				start(updateStartLabel())
			case r.status == updateReady:
				log()
				btn(p, i18n.T("立即重启", "Restart now")).Key("update-restart").OnClick(func() { go u.app.restartUpdate() })
			case r.percent >= 0:
				updateBar(p, r.percent)
				btn(p, i18n.T("取消", "Cancel")).Key("update-cancel").OnClick(func() { go u.app.cancelUpdate() })
			case r.status == updateFailed:
				log()
				start(i18n.T("重试", "Retry"))
			}
		})
	})
}

// ---- The changelog ----

//go:embed CHANGELOG.md
var changelogText string

// changelogEntry is one version's section of CHANGELOG.md.
type changelogEntry struct {
	Version, Date string
	// Notes are what the version changed: the Markdown under its heading,
	// as a release's manifest carries it.
	Notes string
	// Next: the new version that was found, from its release's notes.
	Next bool
}

var changelogHeading = regexp.MustCompile(`^## \[?v?(\d+\.\d+\.\d+[^\]\s]*)\]?(?:\s+-\s+(\S+))?`)

// parseChangelog reads the versions, newest first as the file has them,
// each with the Markdown of its section as mygo build takes a release's
// notes from it. Sections that are not a version, as Unreleased, are no
// one's to read yet.
func parseChangelog(text string) []changelogEntry {
	var all []changelogEntry
	var notes []string
	in := false
	end := func() {
		if in {
			all[len(all)-1].Notes = strings.TrimSpace(strings.Join(notes, "\n"))
		}
		notes = nil
	}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "## ") {
			end()
			m := changelogHeading.FindStringSubmatch(line)
			in = m != nil
			if in {
				all = append(all, changelogEntry{Version: m[1], Date: m[2]})
			}
			continue
		}
		if in {
			notes = append(notes, line)
		}
	}
	end()
	return all
}

// changelogSince is the versions down to from, which it includes. Without
// from, or when the file does not know it, it is all of them.
func changelogSince(all []changelogEntry, from string) []changelogEntry {
	for i, e := range all {
		if e.Version == from {
			return all[:i+1]
		}
	}
	return all
}

// nextEntry is the new version that was found, as an entry of the
// changelog, when its release has notes.
func (u *UI) nextEntry() (changelogEntry, bool) {
	up := u.snap.Get().Update
	if up == nil || strings.TrimSpace(up.Notes) == "" {
		return changelogEntry{}, false
	}
	e := changelogEntry{Version: up.Version, Notes: strings.TrimSpace(up.Notes), Next: true}
	if !up.Date.IsZero() {
		e.Date = up.Date.Local().Format(time.DateOnly)
	}
	return e, true
}

// changelogUI is the 更新内容 window.
type changelogUI struct {
	win atomic.Pointer[mygo.Window]
	// from is the version the list goes back to, "" for all of them.
	from *ui.Signal[string]
	// next: the list is the new version that was found, alone.
	next *ui.Signal[bool]
	// md is how the notes show as Markdown, shared by every version's.
	md markdown.Options
}

func newChangelogUI() changelogUI {
	return changelogUI{from: ui.NewSignal(""), next: ui.NewSignal(false)}
}

// openChangelog shows the changes since from, or all of them. On the main
// thread.
func (u *UI) openChangelog(from string) { u.showChangelog(from, false) }

// openUpdateNotes shows what the new version that was found changes,
// before it is installed. On the main thread.
func (u *UI) openUpdateNotes() { u.showChangelog("", true) }

func (u *UI) showChangelog(from string, next bool) {
	u.clog.from.Set(from)
	u.clog.next.Set(next)
	if u.app == nil {
		return
	}
	if w := u.clog.win.Load(); w != nil {
		w.Show()
		w.Focus()
		return
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title: i18n.T("更新内容", "What's new"), Width: 560, Height: 620, MinWidth: 420, MinHeight: 360,
		TitleBarStyle: mygo.TitleBarHidden, StateKey: "changelog",
		TrafficLightPosition: &mygo.Point{X: 18, Y: 18},
		TitleBarHeight:       50, // as the main window: the controls fill the bar on Windows and Linux
		BackgroundColor:      "light-dark(#f6f4ef, #171615)",
		DisableMinimize:      true, DisableFullScreen: true,
		Content: ui.View(u.changelogView),
	})
	u.clog.win.Store(w)
	w.OnClosed(func() {
		u.clog.win.CompareAndSwap(w, nil)
		u.app.syncDock()
	})
	u.app.syncDock()
	w.Focus()
	mygo.App.Focus()
	// A first frame with this much new text can come out with its glyphs
	// missing, and nothing here changes to paint it again.
	time.AfterFunc(100*time.Millisecond, w.Invalidate)
}

func (u *UI) changelogView() {
	c := ui.Current()
	ui.Shortcut(ui.Cmd, ui.KeyW, func() { u.closeWin(&u.clog.win) })
	escAway(func() { u.closeWin(&u.clog.win) })
	ui.DynamicOn(func() setLook { return u.setLookIn(c.Theme) }, func(lk setLook) {
		lk.use()
		applyTheme(lk.large)
		p := windowPal(palette())
		ui.Column().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Background(p.paper)).Children(func() {
			// The list as it is, made anew as it changes.
			type at struct {
				from, next, current, before, up string
				alone                           bool
			}
			now := func() at {
				snap := u.snap.Get()
				k := at{from: u.clog.from.Get(), alone: u.clog.next.Get(), current: snap.Version, before: snap.UpdateInfo.From}
				if up := snap.Update; up != nil {
					k.up = fmt.Sprint(up.Version, up.Status, len(up.Notes), up.Date)
				}
				return k
			}
			ui.DynamicOn(now, func(k at) {
				all := parseChangelog(changelogText)
				// The new version, found and not yet run, heads the list: this
				// one's CHANGELOG.md was written before it.
				var next changelogEntry
				var hasNext bool
				ui.Untrack(func() bool { next, hasNext = u.nextEntry(); return hasNext })
				if hasNext && !slices.ContainsFunc(all, func(e changelogEntry) bool { return e.Version == next.Version }) {
					all = append([]changelogEntry{next}, all...)
				}
				list := changelogSince(all, k.from)
				if k.alone && hasNext && all[0].Next {
					list = all[:1]
				}
				ui.Row().Style(s.Height(func() float32 { return max(c.TitleBar().Get().Height, 50) }), s.NoShrink(true),
					s.PaddingRight(func() float32 { return c.TitleBar().Get().Right + 26 }), s.PaddingLeft(92), s.Gap(12), s.Align(s.Center)).DragWindow().Children(func() {
					disp(ui.Text(i18n.T("更新内容", "What's new")), p).Style(s.FontSize(textSection), s.FontWeight(600), s.TextColor(p.ink), s.Grow(1))
					if len(list) < len(all) {
						ui.ButtonBase().Key("all").Style(s.NoShrink(true)).Label(i18n.T("查看全部版本", "All versions")).OnClick(func() {
							u.clog.from.Set("")
							u.clog.next.Set(false)
						}).Children(func() {
							ui.Text(i18n.T("查看全部版本", "All versions")).Style(s.FontSize(textBody), s.FontWeight(600), s.Underline(true), s.TextColor(p.ink), s.NoWrap(true))
						})
					}
				})
				ui.ScrollView().Key("list").Style(s.Grow(1), s.Padding(6, 26, 24, 26)).Children(func() {
					ui.Column().Style(s.Gap(24)).Children(func() {
						snap := ui.Untrack(u.snap.Get)
						for _, e := range list {
							u.changelogEntry(p, e, snap)
						}
					})
				})
			})
		})
	})
}

func (u *UI) changelogEntry(p *pal, e changelogEntry, snap Snapshot) {
	ui.Column().Key(e.Version).Style(s.Gap(8)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			disp(ui.Text(e.Version), p).Style(s.FontSize(textSection), s.FontWeight(600), s.TextColor(p.ink))
			if e.Version == snap.Version {
				changelogTag(p, i18n.T("当前版本", "Current"), true)
			}
			if e.Version == snap.UpdateInfo.From {
				changelogTag(p, i18n.T("升级前版本", "Before the update"), false)
			}
			if e.Next {
				label := i18n.T("新版本", "New version")
				if up := snap.Update; up != nil && up.Status == updateReady {
					label = i18n.T("已装好，待重启", "Installed, restart to finish")
				}
				changelogTag(p, label, false)
			}
			ui.Spacer()
			ui.Text(e.Date).Style(s.FontSize(textMeta), s.FontFeatures("tnum"), s.TextColor(p.mute))
		})
		markdown.View(e.Notes, u.notesMarkdown(p))
	})
}

// notesMarkdown is how the notes read: GitHub's Markdown, as the release
// page shows them, in the window's colors, with room between the items so
// that each long one stands apart, and #123 a link to its issue.
func (u *UI) notesMarkdown(p *pal) *markdown.Options {
	o := &u.clog.md
	o.Extensions = mdparser.GFM | mdparser.ExtReferences
	o.Theme = &markdown.Theme{
		FontSize: textBody, LineHeight: leadText,
		Text: p.ink2, Muted: p.mute, Link: p.accentLine, LinkWeight: 500, Strong: p.ink,
		Code: p.ink2, CodeBackground: p.hair2,
		BlockSpacing: .9, ItemSpacing: .7,
		Headings: [6]markdown.HeadingStyle{2: {Size: 1, Weight: 600, Color: p.ink, Top: 1.1, Bottom: .3}},
	}
	o.Resolve = issueLink
	return o
}

// issueLink is where a reference to one of bowel's issues or pull
// requests goes, as #123: GitHub sends an issue's address on to the pull
// request when it is one. Another repository's stays text.
func issueLink(in mdparser.Inline) (string, bool) {
	repo, n := in.Ref()
	if in.Kind != mdparser.Reference || n <= 0 || repo != "" && !strings.EqualFold(repo, "21stware/bowel") {
		return "", false
	}
	return fmt.Sprintf("%s/issues/%d", projectURL, n), true
}

func changelogTag(p *pal, label string, now bool) {
	bg, col := p.hair2, p.ink2
	if now {
		bg, col = p.accent, p.onAccent
	}
	ui.Box().Style(s.Padding(2, 8), s.Radius(p.r(radiusPill)), s.Background(bg)).Children(func() {
		ui.Text(label).Style(s.FontSize(textLabel), s.FontWeight(600), s.TextColor(col), s.NoWrap(true))
	})
}
