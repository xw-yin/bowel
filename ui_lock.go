package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// The exit lock: a route group whose traffic leaves by a node or not at
// all. Takeover's switch keeps its meaning; a locked group's traffic is
// refused while it is off, and never goes direct for want of a node.

var lockIcon = icon(`<rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/>`)

// lockSay is what the lock does, in one line.
func lockSay() string {
	return i18n.T("只走节点；走不了就断开，不改走直连", "Only through a node; if none can carry it, it's cut, never sent direct")
}

// refusedSay is why a locked group's connections fail now.
func refusedSay() string {
	return i18n.T("接管已关闭，这个路由组走系统代理的连接被拦下", "Takeover is off, so this group's connections through the system proxy are refused")
}

// proxyOnlySay is what the lock cannot do without TUN.
func proxyOnlySay() string {
	return i18n.T("没开 TUN 时，出口锁定只管得住跟随系统代理的程序；不读系统代理的命令行工具、SDK 和应用仍会直连", "Without TUN the exit lock only holds programs that follow the system proxy; command-line tools, SDKs and apps that ignore it still go direct")
}

// lockNow is how a locked group's lock stands when that is not simply
// "held": a word for its chip, a sentence for its row and tooltip. Both
// are "" while it goes by a node as set.
func lockNow(r RouteView) (word, say string) {
	switch {
	case !r.Locked:
	case r.Unheld:
		return i18n.T("现在没有守住", "Not holding now"), unheldSay()
	case r.Refused:
		return i18n.T("接管已关，正在拦下", "Takeover off, refusing"), refusedSay()
	case r.Broken != "" && !r.Direct:
		return i18n.T("没有可用节点，正在拦下", "No usable node, refusing"), lockedOutSay()
	}
	return "", ""
}

// lockMark is the lock beside a group's name: quiet while the group goes by
// a node, in the signal color while its traffic is refused or the lock
// does not hold. r is the group, followed: a row's store's Get, or a
// function reading the snapshot.
func lockMark(p *pal, r func() RouteView, size float32) ui.Element {
	say := func() string {
		_, say := lockNow(r())
		return say
	}
	col := func() style.Color {
		if say() != "" {
			return p.signal
		}
		return p.mute
	}
	tip := func() string {
		if s := say(); s != "" {
			return s
		}
		return i18n.T("出口锁定：", "Exit lock: ") + lockSay()
	}
	return ui.Icon(lockIcon).Style(style.Width(size), style.Height(size), style.NoShrink(true), style.TextColor(col)).Tooltip(tip).Label(tip)
}

// anyLocked says whether a group shown has the lock.
func (u *UI) anyLocked() bool {
	for _, r := range u.snap.Get().Routes {
		if r.Locked {
			return true
		}
	}
	return false
}

// setLocked turns group rid's lock on or off. The first lock is said
// before it is put on (lockDialog); the ones after it are a click.
func (u *UI) setLocked(rid string, on bool) {
	if on && !u.anyLocked() && u.lockAsk.Peek() == "" {
		u.lockAsk.Set(rid)
		return
	}
	u.lockAsk.Set("")
	u.changeRouting(func(s *settings.Settings) { s.Routing.SetLocked(rid, on) }, func() { u.app.closeRoute(rid) })
}

// lockChip is the lock's choice in a group's detail, after 走节点 and
// 直接连接, as tall as they are: chosen while the group is locked. An
// imported setup has none.
func (u *UI) lockChip(p *pal, rid string) {
	if !routes.Lockable(rid) {
		return
	}
	ui.Show(func() bool { return u.snap.Get().Imported == nil }, func() {
		on := func() bool { return u.shownSettings().Routing.Locked(rid) }
		// word and say are how the lock stands while on, "" while it holds.
		word := func() string {
			w, _ := lockNow(u.route(rid))
			if !on() {
				return ""
			}
			return w
		}
		sub := func() string {
			switch w := word(); {
			case w != "":
				return w
			case on():
				return i18n.T("已锁定 · 走不了就断开", "Locked · cut if no node")
			}
			return i18n.T("只走节点，不改走直连", "Node only, never direct")
		}
		subCol := func() style.Color {
			if word() != "" {
				return p.signal
			}
			return p.mute
		}
		tip := func() string {
			if _, say := lockNow(u.route(rid)); word() != "" {
				return say
			}
			return lockSay()
		}
		b := ui.ButtonBase().Key("lock").Style(style.Direction(style.Vertical), style.Gap(1), style.NoShrink(true), style.Padding(9, 12), style.Radius(p.r(radiusBox)), style.Align(style.Start),
			style.BorderWidth(1), style.BorderColor(p.hair)).
			Label(i18n.T("出口锁定", "Exit lock")).Tooltip(tip)
		// Chosen: in a skin that brackets, the brackets say so; in the
		// others, a fill (chosenBox).
		if p.brackets() {
			picked(b, p, on)
		} else {
			b.Style(style.When(on, chosenBox(p)))
		}
		b.OnClick(func() { u.setLocked(rid, !on()) }).Children(func() {
			ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
				ui.Icon(lockIcon).Style(style.Width(12), style.Height(12), style.NoShrink(true), style.TextColor(p.ink))
				ui.Text(i18n.T("出口锁定", "Exit lock")).Style(style.FontSize(textRow), style.FontWeight(600), style.TextColor(p.ink), style.NoWrap(true))
			})
			ui.Text(sub).Style(style.FontSize(textMeta), style.TextColor(subCol), style.NoWrap(true))
		})
	})
}

// lockDialog says what the first lock does before it is put on: it is open
// while lockAsk names a group, and closing it (Escape, a press outside)
// lets the group be.
func (u *UI) lockDialog(p *pal) {
	open := ui.NewSignal(false)
	ui.Watch(func() bool { return u.lockAsk.Get() != "" }, func(v, _ bool) { open.Set(v) })
	ui.Watch(open.Get, func(v, _ bool) {
		if !v {
			u.lockAsk.Set("")
		}
	})
	ui.Dialog(open, func(panel ui.Element) {
		panel.Key("lock-ask")
		// Made as it opens, for the group it was opened for.
		rid := u.lockAsk.Peek()
		name := u.snap.Peek().route(rid).Name
		dialogBox(panel, p, 420, func() {
			dialogTitle(p, i18n.T("锁定「", "Lock the exit of ")+name+i18n.T("」的出口", ""))
			for _, line := range []string{
				i18n.T("这个路由组的流量只走节点。下面这些时候，它的连接会断开，不会改走本机网络：", "This group's traffic only goes through a node. At these times its connections are cut rather than sent over this machine's network:"),
				i18n.T("· 关闭接管时：其他流量照常直连，只有它被拦下", "· With takeover off: everything else goes direct as usual, only this is refused"),
				i18n.T("· 节点全部连不上时", "· When no node can be reached"),
				i18n.T("· 在全局或直连模式下，它仍走自己的节点", "· In global or direct mode it still goes by its own node"),
				"· " + proxyOnlySay() + i18n.T("。要全部管住，请开着 TUN", ". To hold everything, keep TUN on"),
				i18n.T("关闭接管后，或者只开了 TUN 而 TUN 没有生效时，系统代理会指向 Bowel 来守住它。退出 Bowel 后不再拦截。", "With takeover off, or with only TUN on and TUN not working, the system proxy points at Bowel to hold it. Once Bowel quits, nothing is refused."),
			} {
				ui.Text(line).Style(style.FontSize(textBody), style.TextColor(p.ink2))
			}
			dialogFoot(func() {
				button(p, i18n.T("取消", "Cancel"), ctlPlain, ctlM).Key("lock-no").OnClick(func() { u.lockAsk.Set("") })
				pill(p, i18n.T("锁定", "Lock"), true).Key("lock-yes").AutoFocus().OnClick(func() {
					u.lockAsk.Set("")
					u.changeRouting(func(s *settings.Settings) { s.Routing.SetLocked(rid, true) }, func() { u.app.closeRoute(rid) })
				})
			})
		})
	})
}
