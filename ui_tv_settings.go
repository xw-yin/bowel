package main

// 全部设置 on a TV: every section of the settings, in the TV's own manner
// rather than the desktop's window with its sidebar and search box. The
// sections are large rows under their groups (settingsGroups); OK opens
// one as a page of large rows, each option a card with its title and what
// it does at the left and its control at the right, where the remote's
// focus lands. A choice opens a list at the right, as a TV's own settings
// do: OK picks, back closes it. Back steps out a level at a time, the
// focus going back to the row it came from. The sections' bodies are the
// desktop's own (generalSection and the rest): their rows, switches and
// choices take the TV's measures while optTV is set.

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// optTV is set while a TV draws a settings section: the settings' rows
// and controls take the TV's measures (optTVScale) and its choices open
// the TV's list. Set and read on the main thread, in one frame.
var optTV bool

// optTVUI is the interface optTV draws for, for the parts that have no u.
var optTVUI *UI

// tvChoice is a choice open in the TV's list at the right: what it is
// called, its labels, the one chosen, and what picking one does.
type tvChoice struct {
	key, title string
	labels     []string
	sel        int
	set        func(int)
}

// tvSettingsAll is 全部设置: the sections' list, or the section open.
func (u *UI) tvSettingsAll(p *pal) {
	s := u.tvs()
	ui.DynamicOn(s.setSec.Get, func(id string) {
		if id != "" && sectionByID(id).id != "" {
			u.tvSettingsSection(p, sectionByID(id))
			return
		}
		u.tvSettingsList(p)
	})
}

// tvSettingsList is 全部设置's sections, under their groups.
func (u *UI) tvSettingsList(p *pal) {
	s := u.tvs()
	tvPage("tv-set-all", func() {
		first := true
		for _, g := range settingsGroups {
			secs := groupSections(g.ids)
			if len(secs) == 0 {
				continue
			}
			if g.zh != "" {
				tvSection(p, i18n.T(g.zh, g.en))
			} else {
				ui.Box().Style(style.Height(tvGap + 12))
			}
			for _, sec := range secs {
				id := sec.id
				key := "tv-sec:" + id
				b := u.tvRow(key, p, sec.name()).OnClick(func() {
					u.set.lit = nil
					s.setSec.Set(id)
				})
				if first && s.refocus == "" {
					// Come in from 设置: the focus on the first section.
					b.AutoFocus()
				}
				first = false
				val := func() string { return u.phoneSectionValue(id) }
				b.Children(func() {
					ui.Icon(sec.icon).Style(style.Width(24), style.Height(24), style.NoShrink(true), tvInk(p, p.ink2))
					p.word(sec.name()).Style(style.FontSize(tvBody+1), style.FontWeight(700), tvInk(p, p.ink), style.Grow(1), style.Basis(0), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
					ui.Show(func() bool { return val() != "" }, func() {
						ui.Text(val).Style(style.FontSize(tvSmall+1), tvInk(p, p.mute), style.NoWrap(true), style.Ellipsis("…"), style.Shrink(1), style.MaxWidth(style.Percent(40)))
					})
					ui.Text("›").Style(style.FontSize(26), style.FontWeight(300), tvInk(p, p.mute), style.NoShrink(true))
				})
			}
		}
	})
}

// tvSettingsSection is one section as a TV page: a way back with its name,
// then its options in the TV's measures.
func (u *UI) tvSettingsSection(p *pal, sec settingsSection) {
	s := u.tvs()
	tvPage("tv-sec-page:"+sec.id, func() {
		ui.Row().Style(style.Gap(16), style.Align(style.Center), style.Margin(10, 0, 6, 0)).Children(func() {
			back := ui.ButtonBase().Key("tv-sec-back").Style(style.Direction(style.Horizontal), style.Height(48), style.Padding(0, 18), style.Gap(8), style.Radius(radiusPill), style.Align(style.Center), style.Background(p.card)).Label(i18n.T("返回全部设置", "Back to all settings")).OnClick(u.tvBack)
			tvFocusRoom(back, p)
			if s.refocus == "" {
				back.AutoFocus()
			}
			back.Children(func() {
				ui.Text("‹").Style(style.FontSize(24), style.FontWeight(300), tvInk(p, p.ink2))
				p.word(i18n.T("全部设置", "All settings")).Style(style.FontSize(tvSmall+1), style.FontWeight(600), tvInk(p, p.ink2), style.NoWrap(true))
			})
			disp(ui.Text(sec.name()), p).Style(style.FontSize(tvHead), style.FontWeight(700), tvInk(p, p.ink), style.Grow(1), style.Basis(0), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
			ui.Show(func() bool { return u.pending("settings") }, func() {
				shimmer(ui.Text(i18n.T("正在应用…", "Applying…")).Style(style.FontSize(tvSmall), style.FontWeight(500), tvInk(p, p.mute)), true, p)
			})
		})
		optTV, optTVUI = true, u
		optLit = u.set.lighting(sec.id)
		defer func() { optTV, optTVUI, optLit = false, nil, nil }()
		ui.Column().Children(func() { sec.body(u, p, ui.Untrack(u.shownSettings)) })
	})
}

// tvOptRow is optRow on a TV: a card, its words at the left, its control
// at the right, where the remote's focus lands.
func tvOptRow(p *pal, title, desc string, control func()) {
	sc := optTVScale
	ui.Row().Style(style.Gap(sc.gap), style.Padding(sc.padY, 22), style.MinHeight(sc.rowH), style.Margin(0, 0, 6+tvAir, 0), style.Radius(p.r(tvCardR)), style.Background(p.card), style.Align(style.Center)).Children(func() {
		optLabel(p, title, desc).Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
		ui.Row().Style(style.NoShrink(true), style.Gap(10), style.Align(style.Center), style.MaxWidth(style.Percent(60))).Children(control)
	})
}

// tvOptWide is optWide on a TV: a card, its words over its control.
func tvOptWide(p *pal, title, desc string, control func()) {
	sc := optTVScale
	ui.Column().Style(style.Gap(10), style.Padding(sc.padY+2, 22), style.Margin(0, 0, 6+tvAir, 0), style.Radius(p.r(tvCardR)), style.Background(p.card)).Children(func() {
		optLabel(p, title, desc)
		ui.Row().Children(control)
	})
}

// tvChoiceBtn is a choice on a TV: the value chosen and a ›, which OK
// opens as a list (tvChoicePanel). sel is the index chosen, a value or a
// binding; set takes the index picked. Given a value, the button shows
// what was picked since.
func (u *UI) tvChoiceBtn[S int | func() int](p *pal, key, title string, labels []string, sel S, set func(int)) ui.Element {
	at, follows := any(sel).(func() int)
	if !follows {
		picked := ui.NewSignal(any(sel).(int))
		at = picked.Get
		was := set
		set = func(i int) {
			picked.Set(i)
			was(i)
		}
	}
	cur := func() string {
		if i := at(); i >= 0 && i < len(labels) {
			return labels[i]
		}
		return ""
	}
	b := ui.ButtonBase().Key("tv-choice:"+key).Style(style.Direction(style.Horizontal), style.Height(48), style.Padding(0, 14, 0, 20), style.Gap(10), style.Radius(radiusPill), style.Align(style.Center), style.BorderWidth(1), style.BorderColor(p.hair), style.Shrink(1), style.MinWidth(0)).
		Label(func() string { return title + ", " + cur() })
	tvFocusRoom(b, p)
	u.tvRefocus(b, "tv-choice:"+key)
	b.OnClick(func() {
		u.tvs().choice.Set(&tvChoice{key: key, title: title, labels: labels, sel: ui.Untrack(at), set: set})
	}).Children(func() {
		p.wordOf(cur).Style(style.FontSize(optTVScale.value), style.FontWeight(600), tvInk(p, p.ink), style.NoWrap(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
		ui.Text("›").Style(style.FontSize(24), style.FontWeight(300), tvInk(p, p.mute), style.NoShrink(true))
	})
	return b
}

// tvChoicePanel is the open choice's list, at the right over the page:
// the one chosen first in the focus, OK picks and closes, back closes.
func (u *UI) tvChoicePanel(p *pal) {
	s := u.tvs()
	tvSheet(p, "tv-choice", 480, func() bool { return s.choice.Get() != nil }, u.tvBack, func() {
		ui.DynamicOn(s.choice.Get, func(ch *tvChoice) {
			if ch == nil {
				return
			}
			disp(ui.Text(ch.title), p).Style(style.FontSize(tvHead), style.FontWeight(700), tvInk(p, p.ink), style.NoShrink(true))
			ui.Text(i18n.T("按确认键选择，按返回键关闭", "OK picks, back closes")).Style(style.FontSize(tvSmall), tvInk(p, p.mute), style.Margin(2, 0, 14, 0), style.NoShrink(true))
			ui.ScrollView().Key("tv-choice-list").Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Margin(0, -12), style.Padding(0, 12)).Children(func() {
				for i, l := range ch.labels {
					on := i == ch.sel
					b := ui.ButtonBase().Key(fmt.Sprintf("tv-opt:%d", i)).Style(style.Direction(style.Horizontal), style.MinHeight(58), style.Padding(8, 18), style.Gap(14), style.Radius(p.r(radiusPanel)), style.Align(style.Center), style.Margin(0, 0, 6, 0)).Label(l).Role(ui.RoleRadio).Checked(on).OnClick(func() {
						s.choice.Set(nil)
						u.tvFocusBack("tv-choice:" + ch.key)
						if !on {
							ch.set(i)
						}
					})
					if on {
						b.Style(style.Background(p.card)).AutoFocus()
					}
					tvFocusRoom(b, p)
					b.Children(func() {
						p.word(l).Style(style.FontSize(tvBody+1), style.FontWeight(tvWeight(on)), tvInk(p, p.ink), style.Grow(1), style.Basis(0), style.MinWidth(0))
						if on {
							ui.Box().Style(style.Width(10), style.Height(10), style.Radius(radiusPill), style.Background(p.accentLine), style.NoShrink(true))
						}
					})
				}
			})
		})
	})
}

// tvEdit is a text or list option open in the TV's panel at the right, for
// typing: OK on the field opens the system's keyboard. draw draws the
// option's own field (optText, optList) while optTVField is set.
type tvEdit struct {
	key, title, desc string
	draw             func(p *pal)
}

// optTVField is set while the TV's panel draws an option's field: optText
// and optList draw the field itself, not the value that opens it.
var optTVField bool

// optSecret are the text options whose value a TV's row does not show.
var optSecret = map[string]bool{"secret": true, "tn-key": true}

// tvEditBtn is a text or list option on a TV's row: its value, a value or
// a binding, and a ›; OK opens it in the panel (tvEditPanel). On the row,
// rather than the field itself, so that back leaves the page in one press
// and the arrows never stop in a field the remote cannot type into.
func (u *UI) tvEditBtn[V string | func() string](p *pal, key, title string, value V, draw func(p *pal)) ui.Element {
	val, follows := any(value).(func() string)
	if !follows {
		v := any(value).(string)
		val = func() string { return v }
	}
	shown := func() string {
		switch v := val(); {
		case optSecret[key] && v != "":
			return "••••••"
		case v == "":
			return i18n.T("未填写", "Not set")
		default:
			return v
		}
	}
	b := ui.ButtonBase().Key("tv-edit:"+key).Style(style.Direction(style.Horizontal), style.Height(48), style.Padding(0, 14, 0, 20), style.Gap(10), style.Radius(radiusPill), style.Align(style.Center), style.BorderWidth(1), style.BorderColor(p.hair), style.Shrink(1), style.MinWidth(0)).
		Label(func() string { return title + ", " + shown() })
	tvFocusRoom(b, p)
	u.tvRefocus(b, "tv-edit:"+key)
	b.OnClick(func() {
		u.tvs().edit.Set(&tvEdit{key: key, title: title, draw: draw})
	}).Children(func() {
		p.wordOf(shown).Style(style.FontSize(optTVScale.value), style.FontWeight(600), style.Font("SF Mono, Menlo"), style.NoWrap(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0),
			tvInk(p, func() style.Color {
				if val() == "" {
					return p.mute
				}
				return p.ink
			}))
		ui.Text("›").Style(style.FontSize(24), style.FontWeight(300), tvInk(p, p.mute), style.NoShrink(true))
	})
	return b
}

// tvEditClose closes the panel, keeping what was typed, as leaving the
// field would.
func (u *UI) tvEditClose() {
	s := u.tvs()
	e := s.edit.Peek()
	if e == nil {
		return
	}
	if f := u.set.fields[e.key]; f != nil && f.keep != nil {
		keep := f.keep
		f.keep = nil
		keep()
	}
	s.edit.Set(nil)
	u.tvFocusBack("tv-edit:" + e.key)
}

// tvEditPanel is the open text or list option, at the right over the
// page: its name, the field, and 完成.
func (u *UI) tvEditPanel(p *pal) {
	s := u.tvs()
	tvSheet(p, "tv-edit", 560, func() bool { return s.edit.Get() != nil }, u.tvBack, func() {
		ui.DynamicOn(s.edit.Get, func(e *tvEdit) {
			if e == nil {
				return
			}
			ui.Column().Style(style.Grow(1), style.Gap(14)).Children(func() {
				disp(ui.Text(e.title), p).Style(style.FontSize(tvHead), style.FontWeight(700), tvInk(p, p.ink), style.NoShrink(true))
				ui.Text(i18n.T("按确认键输入，按返回键关闭；改动在离开输入框时保存", "OK to type, back to close; a change is kept as you leave the field")).
					Style(style.FontSize(tvSmall), style.LineHeight(leadText), tvInk(p, p.mute), style.NoShrink(true))
				ui.Row().Key("tv-edit-field").Style(style.Margin(8, 0, 0, 0)).Children(func() {
					optTV, optTVField, optTVUI = true, true, u
					defer func() { optTV, optTVField, optTVUI = false, false, nil }()
					e.draw(p)
				})
				ui.Spacer()
				ui.Row().Children(func() {
					ui.Spacer()
					b := ui.ButtonBase().Key("tv-edit-done").Style(style.Direction(style.Horizontal), style.Height(48), style.Padding(0, 28), style.Radius(radiusPill), style.Align(style.Center), style.Background(p.card)).Label(i18n.T("完成", "Done")).OnClick(u.tvEditClose)
					tvFocusRoom(b, p)
					b.Children(func() {
						p.word(i18n.T("完成", "Done")).Style(style.FontSize(tvBody-1), style.FontWeight(700), tvInk(p, p.ink), style.NoWrap(true))
					})
				})
			})
		})
	})
}
