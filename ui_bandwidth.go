package main

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/speed"
)

// fmtMbps is a download rate as the node list shows it.
func fmtMbps(t *DownloadTest) string {
	switch {
	case t == nil:
		return "—"
	case t.Failed:
		return i18n.T("失败", "Failed")
	case t.Mbps >= 1000:
		return fmt.Sprintf("%.1f Gbps", t.Mbps/1000)
	case t.Mbps < 10:
		return fmt.Sprintf("%.1f Mbps", t.Mbps)
	}
	return fmt.Sprintf("%.0f Mbps", t.Mbps)
}

// downloadCell is a node row's download column: faint while a test runs
// and has nothing yet (testing, a value or a binding).
func downloadCell[V bool | func() bool](p *pal, t *DownloadTest, testing V) {
	col := p.ink2
	if t == nil || t.Failed {
		col = p.mute
	}
	waiting := boolOf(testing)
	cell := ui.Text(fmtMbps(t)).Style(s.FontSize(textMeta), s.FontFeatures("tnum"), s.Width(nodeColW), s.NoShrink(true), s.NoWrap(true), s.TextAlign(s.End), s.TextColor(col),
		s.When(func() bool { return t == nil && waiting() }, s.TextColor(p.mute.Alpha(.5))))
	if t != nil {
		cell.Tooltip(func() string { return fmt.Sprintf(i18n.T("%s测的", "Tested %s"), agoNow(t.At)) })
	}
}

// downloadsAlike says whether the recent download tests came out within a
// fifth of each other: when every node runs about as fast, what holds them
// back is likely the user's own line, not the nodes.
func downloadsAlike(nodes []NodeView) bool {
	var lo, hi float64
	n := 0
	for _, v := range nodes {
		t := v.Download
		if t == nil || t.Failed || t.Mbps <= 0 || uiNow().Sub(t.At) > time.Hour {
			continue
		}
		if n == 0 || t.Mbps < lo {
			lo = t.Mbps
		}
		if t.Mbps > hi {
			hi = t.Mbps
		}
		n++
	}
	return n >= 3 && hi <= lo*1.2
}

// bandwidthDialog asks before a download test of route group rid: which
// nodes, and how much traffic it may use. Nothing is chosen when it ends,
// but by a round of a group that chooses by download speed
// (bandwidthPlan.Round). It is open while h.bwOpen is, for the plan in
// h.bwPlan as it opens.
func (u *UI) bandwidthDialog(p *pal, rid string) {
	h := &u.home
	ui.Dialog(h.bwOpen, func(panel ui.Element) {
		panel.Key("bandwidth-dialog")
		dialogBox(panel, p, 440, func() { u.bandwidthBody(p, rid, h.bwPlan, func() { h.bwOpen.Set(false) }) })
	})
}

// bandwidthBody is what bandwidthDialog has for plan; done ends it.
func (u *UI) bandwidthBody(p *pal, rid string, plan bandwidthPlan, done func()) {
	r := u.snap.Peek().route(rid)
	dialogTitle(p, fmt.Sprintf(i18n.T("测%s的下载速度", "Test downloads on %s"), r.Name))
	if len(plan.Nodes) == 0 {
		ui.Text(i18n.T("列表里的节点还没有测得通延迟的。先点「全部测速」，再来测下载。", "None of the nodes listed has answered a delay test yet. Click Test all first, then test downloads.")).Style(s.FontSize(textMeta), s.TextColor(p.mute))
		dialogFoot(func() {
			button(p, i18n.T("关闭", "Close"), ctlPlain, ctlM).Key("bw-close").OnClick(done)
		})
		return
	}
	say := fmt.Sprintf(i18n.T("经下面 %d 个节点依次下载测速文件，每个最多 %d 秒，比较真实的下载速度。测完不会自动换节点，由你来选。", "The test file is downloaded through each of these %d nodes in turn, for up to %d seconds each, to compare real download speeds. No node is switched to afterwards: you choose."), len(plan.Nodes), int(speed.DownloadTime/time.Second))
	if plan.Round {
		say = fmt.Sprintf(i18n.T("现在就测一轮：经下面 %d 个节点依次下载测速文件，每个最多 %d 秒。测完换到下载最快的节点（正在用的慢不到五分之一就不换），下一轮从测完时算起。", "A round, now: the test file is downloaded through each of these %d nodes in turn, for up to %d seconds each. The fastest download is then used (the node in use stays if it came within a fifth of it), and the next round is counted from then."), len(plan.Nodes), int(speed.DownloadTime/time.Second))
	}
	ui.Text(say).Style(s.FontSize(textMeta), s.TextColor(p.mute))
	ui.Column().Children(func() {
		for _, name := range plan.Nodes {
			ui.Row().Key(name).Style(s.Gap(10), s.Padding(6, 0), s.Align(s.Center), s.BorderColor(p.hair2), s.BorderWidth(0, 0, 1, 0)).Children(func() {
				n := ui.Untrack(func() NodeView { n, _ := u.node(name); return n })
				shown := ui.Untrack(func() string { return u.nodeDisplay(name) })
				ui.Box().Style(s.Width(22), s.NoShrink(true)).Children(func() { flagBadge(p, nodeFlag(n), 12) })
				ui.Text(shown).Style(s.FontSize(textBody), s.FontWeight(600), s.TextColor(p.ink), s.MaxLines(1), s.Ellipsis("…"), s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0))
				// The group's node now: it may move while the dialog is open.
				ui.Show(func() bool { return u.route(rid).Node == name }, func() {
					ui.Text(i18n.T("当前", "Current")).Style(s.FontSize(textLabel), s.FontWeight(600), s.TextColor(p.ink2), s.NoWrap(true), s.NoShrink(true))
				})
			})
		}
	})
	ui.Textf(i18n.T("最多会用掉约 %s 流量（每个节点最多 %s）。订阅按流量计费的话请留意；有的服务商不允许测速。", "This uses up to about %s of traffic (%s at most per node). Mind it if your subscription is metered; some providers don't allow speed tests."), fmtBytes(plan.MaxBytes), fmtBytes(plan.Cap)).Style(s.FontSize(textMeta), s.TextColor(p.ink2))
	ui.Textf(i18n.T("测速文件：%s（可以在设置里换）", "Test file: %s (you can change it in Settings)"), plan.URL).Style(s.FontSize(textLabel), s.TextColor(p.mute), s.MaxLines(2), s.Ellipsis("…")).Tooltip(plan.URL)
	dialogFoot(func() {
		button(p, i18n.T("取消", "Cancel"), ctlPlain, ctlM).Key("bw-cancel").OnClick(done)
		button(p, i18n.T("开始测试", "Start"), ctlPrimary, ctlM).Key("bw-start").OnClick(func() {
			done()
			u.do(func() error { return u.app.testBandwidth(bg(), rid, plan) })
		})
	})
}

// defaultDownloadEvery is the hours between scheduled download tests when
// a group is first set to choose by download speed.
const defaultDownloadEvery = 12

// downloadSay is the note under a group that chooses by download speed:
// what its last test chose, when the next runs, and what the tests cost.
func (u *UI) downloadSay(r RouteView, q routes.Policy) string {
	runs := 24 / max(1, q.DownloadEvery)
	round := int64(bandwidthNodes+1) * scheduledCap
	cost := fmt.Sprintf(i18n.T("每轮测延迟最低的 %d 个节点（加上正在用的），每个最多 %d MB，每天 %d 轮，最多约 %s/月。", "Each round tests the %d nodes with the lowest delay (and the one in use), %d MB at most each, %d rounds a day: about %s a month at most."),
		bandwidthNodes, scheduledCap>>20, runs, fmtBytes(round*int64(runs)*30))
	var state string
	d := r.Download
	switch {
	case u.pending(bandwidthKey(r.ID)):
		state = i18n.T("正在测这一轮…", "This round is being tested…")
	case d == nil || d.At.IsZero():
		state = i18n.T("马上测第一轮；测完前先用延迟最低的。", "The first round runs now; until it's done, the lowest delay is used.")
	case d.Node == "":
		state = fmt.Sprintf(i18n.T("%s测的那轮没选出节点（下载都失败了，或者选中的节点后来不通），先用延迟最低的，下一轮 %s。", "The round %s chose no node (every download failed, or the node chosen stopped answering since): the lowest delay is used, next round %s."),
			agoNow(d.At), d.Next.Local().Format("15:04"))
	default:
		state = fmt.Sprintf(i18n.T("%s测的：%s 下载最快（%s），一直用它；不通了先换回延迟最低的，下一轮 %s。", "Tested %s: %s downloaded fastest (%s) and is used; if it stops answering, the lowest delay is used. Next round %s."),
			agoNow(d.At), u.nodeDisplay(d.Node), fmtMbps(&DownloadTest{Mbps: d.Mbps}), d.Next.Local().Format("15:04"))
	}
	return state + cost + i18n.T("按流量计费或不允许测速的服务商请留意。", " Mind it if your subscription is metered or forbids speed tests.")
}
