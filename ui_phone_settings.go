package main

// 手机上的设置 tab：首页是分组列表和搜索，一行推进一个二级页（外壳的
// phonePage / phonePush，ui_phone_shell.go）。各页的正文就是桌面设置
// 窗口的那几节（generalSection 等），它们的 optRow / optSwitch / optSeg
// 在手机宽度下自己换成 52 高的行和底部面板（ui_settings.go）。只在
// onPhone() 时画；桌面宽度下这里的东西都用不到。设计稿：
// prototype/mobile-v2.html 的 settings()。

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

func init() {
	phoneSettingsTab = (*UI).phoneSettingsHome
	phonePage("/settings/sec/{id}", func(u *UI, p *pal, r *ui.Route) {
		u.phoneSettingsPage(p, r, r.Param("id"))
	})
}

// phoneListRow 是设置首页上的一行：图标、标题和说明、右边的值（跟着
// 它变）、›。
func phoneListRow(p *pal, key string, icon *ui.SVG, title, sub string, value func() string) ui.Element {
	return phoneRow(p).Key(key).Style(style.Width(style.Fill)).Label(title).Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(style.Width(20), style.Height(20), style.NoShrink(true), style.TextColor(p.ink2))
		}
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
			p.word(title).Style(style.FontSize(phoneTextRow), style.FontWeight(500), style.TextColor(p.ink))
			if sub != "" {
				ui.Text(sub).Style(style.FontSize(phoneTextMeta), style.TextColor(p.mute), style.MaxLines(2), style.Ellipsis("…"))
			}
		})
		if value != nil {
			ui.Text(value).Style(style.FontSize(phoneTextBody), style.TextColor(p.mute), style.NoWrap(true), style.Ellipsis("…"), style.Shrink(1), style.MaxWidth(style.Percent(45)))
		}
		phoneChevron(p.faint, false)
	})
}

// phoneBtn 是 44 高的按钮；primary 填主题色。
func phoneBtn(p *pal, label string, primary bool) ui.Element {
	rad := p.r(12)
	b := ui.ButtonBase().Style(style.Direction(style.Horizontal), style.Height(phoneTap), style.Padding(0, 16), style.Align(style.Center), style.Justify(style.Center), style.Radius(rad), style.NoShrink(true)).Label(label)
	col := p.ink
	if primary {
		lit(b.Style(style.Background(p.accent), style.Pressed(style.Opacity(.8))), p)
		col = p.onAccent
	} else {
		b.Style(style.BorderWidth(1), style.BorderColor(p.hair), style.Pressed(style.Background(p.hair2)))
	}
	// As the desktop's pill: the skin's adornments, and capitals or a
	// monospace a size smaller so a label stays one line.
	size := float32(phoneTextBody)
	if (p.caps || p.mono()) && latin(label) {
		size = phoneTextNote
	}
	return b.Children(func() {
		adorn(p, "round-button", rad)
		if primary {
			adorn(p, "primary-button", rad)
		}
		p.word(label).Style(style.FontSize(size), style.FontWeight(600), style.TextColor(col), style.NoWrap(true))
	})
}

// phoneBtnSmall 是放在一行里的次要按钮：34 高、描边，不和这一行的主角
// 抢眼（首页出口那一行上的「换节点」）。按下时面变深。
func phoneBtnSmall(p *pal, label string) ui.Element {
	rad := p.r(10)
	b := ui.ButtonBase().Style(style.Direction(style.Horizontal), style.Padding(0, 12), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Label(label)
	// touchFace's face, with the press in its fill: the face is drawn, so
	// the press is followed by hand.
	down := ui.NewSignal(false)
	b.OnPress(down.Set)
	b.Style(style.Height(ctlTouch)).Draw(func(pt *ui.Painter, r ui.Rect) {
		h := float32(ctlTouchFace)
		f := ui.Rect{X: r.X, Y: r.Y + (r.H-h)/2, W: r.W, H: h}
		rr := min(rad, h/2)
		if down.Peek() {
			pt.Fill(f, p.hair2, rr)
		}
		pt.Border(f, p.hair, 1, rr)
	})
	repaintOn(b, down.Get)
	size := float32(phoneTextMeta)
	if (p.caps || p.mono()) && latin(label) {
		size = phoneTextLabel
	}
	return b.Children(func() {
		adorn(p, "round-button", rad)
		p.word(label).Style(style.FontSize(size), style.FontWeight(600), style.TextColor(p.ink), style.NoWrap(true))
	})
}

// phoneSheets 是各个面板开着没有，按 key 记；只在主线程读写。
var phoneSheets = map[string]*ui.Signal[bool]{}

// phoneSheetOpen 是 key 那个面板开着没有：同一个 key 同一个信号。
func phoneSheetOpen(key string) *ui.Signal[bool] {
	s := phoneSheets[key]
	if s == nil {
		s = ui.NewSignal(false)
		phoneSheets[key] = s
	}
	return s
}

// phoneChoice 是手机上的单选：一个显示当前值和 › 的按钮，点了从底部拉出
// 外壳的 phonePick，当前项打勾，点一项就关。sel 是选中的序号（跟着它
// 变），set 收到新选中的序号。
func phoneChoice(p *pal, key, title string, labels []string, sel func() int, set func(int)) ui.Element {
	open := phoneSheetOpen("pick:" + key)
	cur := func() string {
		if i := sel(); i >= 0 && i < len(labels) {
			return labels[i]
		}
		return ""
	}
	b := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.MinHeight(phoneTap), style.Padding(0, 4, 0, 10), style.Gap(4), style.Align(style.Center), style.Radius(p.r(radiusBox)), style.Shrink(1), style.MinWidth(0),
		style.Pressed(style.Background(p.hair2))).
		Label(func() string { return title + ", " + cur() })
	b.OnClick(func() { open.Set(true) }).Children(func() {
		p.wordOf(cur).Style(style.FontSize(phoneTextBody), style.TextColor(p.mute), style.NoWrap(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
		phoneChevron(p.faint, false)
	})
	opts := make([]phoneOpt, len(labels))
	for i, l := range labels {
		opts[i] = phoneOpt{ID: fmt.Sprint(i), Label: l}
	}
	phonePick(p, open, title, func() []phoneOpt { return opts }, func() string { return fmt.Sprint(sel()) }, func(id string) {
		var i int
		fmt.Sscan(id, &i)
		set(i)
	})
	return b
}

// phoneAction 是操作菜单里的一项。
type phoneAction struct {
	label  string
	sub    string
	danger bool
	off    bool
	run    func()
}

// phoneActions 是操作菜单：外壳的 phoneSheet 里一行一项，危险的红字、
// 放最后、前面隔一条 8 高的色带。点一项就关并执行。acts 开着时跟着变。
func phoneActions(p *pal, open *ui.Signal[bool], title, sub string, acts func() []phoneAction) {
	need := func(w float32) float32 {
		var rows []phoneLine
		band := float32(0)
		for i, a := range acts() {
			rows = append(rows, phoneLine{a.label, phoneTextRow, a.sub})
			if a.danger && i > 0 && band == 0 {
				band = 8
			}
		}
		return phoneRowsNeed(p, w, 0, rows) + band
	}
	phoneSheetFit(p, open, title, sub, need, func() {
		ui.Dynamic(func() {
			band := false
			for i, a := range acts() {
				if a.danger && !band && i > 0 {
					band = true
					ui.Box().Style(style.Height(8), style.Width(style.Fill), style.Background(p.paper2))
				} else if i > 0 {
					phoneRule(p)
				}
				col := p.ink
				switch {
				case a.off:
					col = p.faint
				case a.danger:
					col = p.signal
				}
				phoneRow(p).Key(i).Style(style.Width(style.Fill)).Label(a.label).Disabled(a.off).OnClick(func() {
					if a.off {
						return
					}
					open.Set(false)
					if a.run != nil {
						a.run()
					}
				}).Children(func() {
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
						p.word(a.label).Style(style.FontSize(phoneTextRow), style.TextColor(col))
						if a.sub != "" {
							ui.Text(a.sub).Style(style.FontSize(phoneTextMeta), style.TextColor(p.mute), style.MaxLines(2), style.Ellipsis("…"))
						}
					})
				})
			}
		})
	})
}

// optSeg 是设置里的单选，sel 选中的序号（跟着它变），set 收到用户选的：
// 桌面是一排分段（actSeg），手机和电视是一个点开的列表（phoneChoice、
// tvChoiceBtn）。
func optSeg(p *pal, key, title string, sel func() int, labels []string, set func(int)) {
	switch {
	case optTV: // the TV's list, at the right (ui_tv_settings.go)
		optTVUI.tvChoiceBtn(p, key, title, labels, sel, set)
	case ui.Untrack(onPhone):
		phoneChoice(p, key, title, labels, sel, set)
	default:
		cur := ui.NewSignal(ui.Untrack(sel))
		ui.Watch(sel, func(i, _ int) { cur.Set(i) })
		actSeg(p, cur, labels).Key(key).OnChange(func() { set(cur.Peek()) })
	}
}

// phoneSwitch 是手机上的开关行：整行都能点，至少 52 高，右边一个 51×31
// 的开关。desc、val 和 off 跟着变；off 时不能点。
func (u *UI) phoneSwitch(p *pal, key, title string, desc func() string, val, off func() bool, set func(bool)) {
	if !optMatch(title, ui.Untrack(desc)) {
		return
	}
	b := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.Width(style.Fill), style.MinHeight(phoneRowH), style.Padding(10, 0), style.Gap(12), style.Align(style.Center), style.BorderColor(p.hair2), style.BorderWidth(0, 0, 1, 0),
		style.When(func() bool { return !off() }, style.Pressed(style.Background(p.hair2)))).
		Role(ui.RoleSwitch).Label(title).Checked(val).Disabled(off)
	pos := ui.AnimateTo(func() float32 {
		if val() {
			return 1
		}
		return 0
	}, motionShort)
	b.OnClick(func() {
		if !ui.Untrack(off) {
			set(!ui.Untrack(val))
		}
	}).Children(func() {
		optLabel(p, title, desc).Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
		ui.DynamicOn(off, func(dim bool) { phoneSwitchMark(p, pos.Get, dim) })
	})
}

// phoneSwitchMark 画开关本身（不接点击，点击归它所在的行）；pos 0 关 1 开。
// 样子与桌面的 switchOf 相同（switchFace），只是大到手指好认。
func phoneSwitchMark(p *pal, pos func() float32, off bool) ui.Element {
	return switchFace(ui.Box().Style(style.Width(phoneSwitchW), style.Height(phoneSwitchH), style.NoShrink(true)).AccessHidden(true), p, pos, off)
}

// ---- 设置 tab ----

// phoneSays and startHiddenDesc are in ui_phone.go: the settings call them.

// phoneSectionValue 是设置首页上一页的那一行右边显示的值；在绑定里读，
// 跟着设置和快照变。
func (u *UI) phoneSectionValue(id string) string {
	s := u.shownSettings()
	snap := u.snap.Get()
	switch id {
	case "general":
		return i18n.Names[s.Language]
	case "look":
		return skinByID(s.Skin).name()
	case "inbound":
		return fmt.Sprint(s.MixedPort)
	case "dns":
		if !s.DNS && snap.Takeover.Tun.Status != "on" {
			return i18n.T("系统", "System")
		}
		return s.DNSMode
	case "tun":
		// What the TUN setting does, said beside 接管: on while taking over,
		// else used the next time it does — not "on" under a switched-off VPN.
		if !s.Tun {
			return i18n.T("已关闭", "Off")
		}
		if snap.Takeover.On {
			return i18n.T("生效中", "In use")
		}
		return i18n.T("接管时使用", "Used when on")
	case "core":
		cs := snap.Core
		if cs.Version != "" {
			return cs.Version
		}
		return coreStateWord(cs.State)
	case "about":
		return snap.Version
	case "tailnet":
		return tailnetStateWord(u.tailnetNow(s.Tailnet), snap.Core.State == "running")
	}
	return ""
}

// phoneSettingsHome 是设置 tab：大标题、分组列表，搜索在最下面（单手够得
// 到）；搜索时列出相符的选项，像桌面一样能直接改。
func (u *UI) phoneSettingsHome(p *pal) {
	u.showSetToasts() // no settings window says them on a phone
	u.phoneSettingsList(p, u.phoneOpenSection, true)
}

// phoneSettingsList 是设置首页的正文；open 打开一页，main 说它在主窗口
// 的 tab 里（有接管、路由与规则；首次引导时的设置窗口里没有）。
func (u *UI) phoneSettingsList(p *pal, open func(id string), main bool) {
	query := u.set.query
	busy := func() bool { return u.pending("settings") }
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.paper)).Children(func() {
		ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Padding(0, phoneX, 0, 0)).Children(func() {
			phoneTitle(p, i18n.T("设置", "Settings")).Style(style.Grow(1))
			ui.Show(busy, func() {
				shimmer(ui.Text(i18n.T("正在应用…", "Applying…")).Style(style.FontSize(phoneTextMeta), style.FontWeight(500), style.TextColor(p.mute)), true, p)
			})
		})
		at := ui.NewScrollState()
		phoneTitleEdge(p, at)
		ui.ScrollView().Key("phone-set").TrackScroll(at).Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(0, 0, space5, 0)).Children(func() {
			// What the search finds, made anew as it changes; the list
			// without one.
			ui.DynamicOn(func() string { return strings.Join(searchWords(query.Get()), " ") }, func(q string) {
				if q != "" {
					ui.Column().Style(style.Padding(0, phoneX)).Children(func() { u.searchResults(p, strings.Fields(q)) })
					return
				}
				u.phoneSettingsGroups(p, open, main)
			})
		})
		// The search at the bottom, within a thumb's reach: on the tab bar,
		// and on the keyboard while it is up (the root keeps above it, and
		// the tab bar hides). What it finds lists in the page above it.
		ui.Row().Style(style.NoShrink(true), style.Padding(space2, phoneX, space2, phoneX), style.Background(p.paper), style.BorderColor(p.hair2), style.BorderWidth(1, 0, 0, 0)).Children(func() {
			ui.SearchField(query).
				Placeholder(i18n.T("搜索设置", "Search settings")).Key("find").Style(style.Height(phoneTap), style.FontSize(phoneTextBody), style.Grow(1), style.Basis(0), style.MinWidth(0)).Label(i18n.T("搜索设置", "Search settings"))
		})
	})
}

// phoneSettingsGroups 是设置首页的分组列表，和内核的状态。
func (u *UI) phoneSettingsGroups(p *pal, open func(id string), main bool) {
	if main {
		// 路由组 and 提供商 are not settings: the board's 路由组 and the
		// 提供商 tab have them.
		u.phoneTakeover(p)
	}
	for gi, g := range settingsGroups { // fixed at init
		if g.zh != "" {
			phoneSec(p, i18n.T(g.zh, g.en))
		} else {
			ui.Box().Style(style.Height(space4))
		}
		ui.Column().Key(gi).Children(func() {
			for i, s := range groupSections(g.ids) {
				if i > 0 {
					phoneRule(p)
				}
				id := s.id
				phoneListRow(p, "sec:"+id, s.icon, s.name(), "", func() string { return u.phoneSectionValue(id) }).OnClick(func() { open(id) })
			}
		})
	}
	core := func() Core { return u.snap.Get().Core }
	ui.Row().Style(style.Gap(space2), style.Padding(space5, phoneX, 0, phoneX), style.Align(style.Center)).Children(func() {
		ui.Box().Style(style.Width(7), style.Height(7), style.Radius(p.r(radiusTag)), style.NoShrink(true), style.Background(func() style.Color {
			switch core().State {
			case "running":
				return p.good
			case "error":
				return p.signal
			case "starting":
				return p.warn
			}
			return p.faint
		}))
		ui.Text(func() string {
			cs := core()
			ver := "mihomo"
			if cs.Version != "" {
				ver += " " + cs.Version
			}
			return ver + " · " + coreStateWord(cs.State)
		}).Style(style.FontSize(phoneTextMeta), style.TextColor(p.mute))
	})
}

// phoneTakeover 是设置首页最上面的「接管」：VPN（TUN）的总开关，和代理
// 页上的那个是同一个。
func (u *UI) phoneTakeover(p *pal) {
	phoneSec(p, i18n.T("接管", "Takeover"))
	on := func() bool { return u.snap.Get().Takeover.On }
	sub := func() string {
		if on() {
			return i18n.T("生效中", "On")
		}
		return i18n.T("已关闭", "Off")
	}
	title := "VPN"
	if !onMobile {
		title = i18n.T("接管流量", "Take over traffic")
	}
	ui.Column().Style(style.Padding(0, phoneX)).Children(func() {
		u.phoneSwitch(p, "takeover", title, sub, on, func() bool { return u.pending("takeover") }, func(v bool) {
			if u.app != nil {
				u.do(func() error { return u.app.setTakeover(v) })
			}
		})
	})
}

// phoneShowSection 是从搜索结果跳到一页：在设置窗口里（首次引导时）换到
// 那一页，在设置 tab 里推进它。
func (u *UI) phoneShowSection(id string) {
	if u.set.win.Load() != nil {
		u.set.winSec.Set(id)
		return
	}
	u.phonePush("/settings/sec/" + id)
}

// phoneOpenSection 推进设置的一页。
func (u *UI) phoneOpenSection(id string) {
	u.phoneSetSection(id)
	u.phonePush("/settings/sec/" + id)
}

// phoneSettingsPage 是设置的一页：桌面设置窗口那一节的正文，在一个滚动里。
func (u *UI) phoneSettingsPage(p *pal, r *ui.Route, id string) {
	sec := sectionByID(id)
	r.Title(sec.name())
	u.phoneSecBody(p, "phone-sec:"+id, sec, style.Padding(0, phoneX, space5, phoneX))
}

// phoneSecBody 是一节的正文，在一个滚动里，正在应用时上面说一声。
func (u *UI) phoneSecBody(p *pal, key string, sec settingsSection, pad style.Attr) {
	ui.ScrollView().Key(key).Style(style.Grow(1), style.Basis(0), style.MinHeight(0), pad).Children(func() {
		ui.Show(func() bool { return u.pending("settings") }, func() {
			shimmer(ui.Text(i18n.T("正在应用…", "Applying…")).Style(style.FontSize(phoneTextMeta), style.FontWeight(500), style.TextColor(p.mute)), true, p).Style(style.Padding(0, 0, space2, 0))
		})
		optLit = u.set.lighting(sec.id)
		defer func() { optLit = nil }()
		ui.Column().Children(func() { sec.body(u, p, ui.Untrack(u.shownSettings)) })
	})
}

// ---- 设置窗口（首次引导时） ----

// phoneSettingsWindow 是手机上单独打开的设置窗口：首次引导的「设置」开的
// 就是它（那时还没有底部 tab）。首页和各页同设置 tab，自己管推进和返回：
// 设置的 winSec 是打开的那一页，"" 是首页。
func (u *UI) phoneSettingsWindow(p *pal) {
	u.showSetToasts()
	safe := ui.Current().SafeArea()
	ui.Column().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(p.paper),
		style.Padding(func() style.Edges { return style.Edges{Top: safe.Get().Top} })).Children(func() {
		ui.DynamicOn(u.set.winSec.Get, func(id string) {
			ui.Row().Style(style.Height(52), style.NoShrink(true), style.Padding(0, phoneX, 0, 4), style.Gap(4), style.Align(style.Center)).Children(func() {
				ui.ButtonBase().Key("back").Style(style.Width(phoneTap), style.Height(phoneTap), style.Radius(p.r(radiusPill)), style.Align(style.Center), style.Justify(style.Center),
					style.Pressed(style.Background(p.hair2))).
					Label(i18n.T("返回", "Back")).OnClick(func() {
					if id != "" {
						u.set.winSec.Set("")
					} else {
						u.closeWin(&u.set.win)
					}
				}).Children(func() { phoneChevron(p.ink, true) })
				title := ""
				if id != "" {
					title = sectionByID(id).name()
				}
				p.word(title).Style(style.FontSize(phoneTextHead), style.FontWeight(600), style.TextColor(p.ink), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.Shrink(1), style.MinWidth(0))
			})
			if id == "" {
				ui.Column().Style(style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
					u.phoneSettingsList(p, func(id string) { u.phoneSetSection(id); u.set.winSec.Set(id) }, false)
				})
				return
			}
			sec := sectionByID(id)
			u.phoneSecBody(p, "win-sec:"+sec.id, sec, style.Padding(func() style.Edges {
				return style.Edges{Right: phoneX, Bottom: space5 + safe.Get().Bottom, Left: phoneX}
			}))
		})
	})
}

// phoneSetSection 记下打开的一页，清掉搜索点亮的那一项。
func (u *UI) phoneSetSection(id string) {
	u.set.section.Set(id)
	u.set.lit = nil
}
