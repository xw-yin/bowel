package main

// The main window's title bar on a desktop: the tabs, the state light
// and its popover of issues, and the settings button.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
)

// pages are the window's tabs, named in each language.
var pages = []struct{ id, zh, en string }{
	{"home", "总控", "Control"},
	{"activity", "活动", "Activity"},
	{"providers", "提供商", "Provider"},
	{"routes", "路由组", "Routes"},
}

// titleBar: the window's controls, the tabs, what needs attention, and the
// state on the right. No line under it. Its 50 is what app.go's
// TrafficLightPosition gives, so the controls center with the tabs.
func (u *UI) titleBar(p *pal) {
	bar := ui.Current().TitleBar()
	height := func() float32 { return max(bar.Get().Height, 50) }
	pad := func() style.Edges { b := bar.Get(); return style.Pad(0, b.Right+16, 0, b.Left+14) }
	// Over the pages: the map goes on behind it (mapHeadView).
	ui.Row().Style(style.Height(height), style.Padding(pad), style.Gap(16), style.Align(style.Center), style.ZIndex(1)).DragWindow().Children(func() {
		track := ui.Row().Style(style.Gap(2), style.Padding(3), style.Radius(p.r(radiusCard)), style.NoShrink(true))
		if !p.brackets() {
			track.Style(style.Background(p.hair2))
		}
		track.Children(func() {
			adorn(p, "tab-track", p.r(10))
			for _, pg := range pages {
				id := pg.id
				on := func() bool { return u.page.Get() == id }
				b := ui.ButtonBase().Key(id).Style(style.Padding(4, 16), style.Radius(p.r(ctlR)))
				if !p.brackets() {
					b.Style(style.When(on, chosenFill(p))) // a segment, as any other
				}
				picked(b, p, on).OnClick(func() { u.page.Set(id) }).Children(func() {
					ui.Row().Style(style.Gap(6)).Children(func() {
						col := func() style.Color {
							if on() {
								return p.ink
							}
							return p.ink2
						}
						p.word(i18n.T(pg.zh, pg.en)).Style(style.FontSize(textBody), style.FontWeight(600), style.TextColor(col))
						if id == "providers" {
							ui.Show(u.providerWarn, func() {
								ui.Box().Style(style.Width(5), style.Height(5), style.Radius(p.r(radiusPill)), style.Background(p.warn))
							})
						}
					})
				})
			}
		})
		ui.Spacer()
		pill := u.statePill(p)
		// An Android tablet's settings are a page (settingsPage): the
		// button shows it is the one open.
		settings := ui.Box().Key("settings-on").Style(style.Radius(p.r(ctlR)), style.NoShrink(true),
			style.When(func() bool { return u.page.Get() == "settings" }, style.Background(p.hair2))).
			Children(func() { u.settingsButton(p) })
		// The map, which goes on behind the title bar, keeps clear of them.
		head := &u.hero.head
		head.bar = []ui.Element{track, pill, settings}
		ui.Watch(pill.Size().Get, func(_, _ ui.Size) { head.repaint() })
	})
}

// pillFace is what the state's pill shows: its colors and words. The pill
// is made again only as it changes.
type pillFace struct {
	progress, busy  bool
	word, act       string
	more            int
	quiet           bool // the word is the state's, in ink2
	bg, dot, strong style.Color
}

// pillFace is the pill as the snapshot has it.
func (u *UI) pillFace(p *pal) pillFace {
	items := u.stateItems()
	l, progress := u.updating()
	snap := u.snap.Get()
	f := pillFace{progress: progress, bg: p.hair2, dot: u.stateColor(p), strong: p.ink}
	switch {
	case progress:
		f.bg, f.dot = p.accent.Alpha(.2), p.accent
	case len(items) > 0 && items[0].up != nil:
		f.bg, f.dot = p.accent.Alpha(.2), items[0].up.dotColor(p)
		if items[0].level == "error" {
			f.bg, f.strong = p.signal.Alpha(.14), p.signal
		}
	case snap.State == StateError:
		f.bg, f.strong = p.signal.Alpha(.14), p.signal
	case snap.State == StateDegraded:
		f.bg, f.strong = p.warn.Alpha(.16), p.warn
	}
	switch {
	case progress:
		f.word, f.busy = pillProgress(snap.Update), l != nil && l.busy
	case len(items) > 0:
		f.word, f.more, f.act = items[0].short, len(items)-1, items[0].firstAction()
	default:
		f.word, f.quiet = stateName(snap.State), true
	}
	return f
}

// statePill is the one light and its word, as the prototype's .state: the
// most important issue and how many more, the update, or the update's
// progress; with none of them, the state. Pressed, it lists every issue,
// each with its actions, or says how things stand.
func (u *UI) statePill(p *pal) ui.Element {
	// The last issue gone, the list that showed it goes too; a dialog
	// opened from it takes Escape and the window.
	ui.Watch(func() bool { return len(u.stateItems()) > 0 }, func(has, had bool) {
		if had && !has {
			u.stateOpen.Set(false)
		}
	})
	ui.Watch(func() bool {
		return u.quitOpen.Get() || u.lockAsk.Get() != "" || u.drop.open.Get() || u.link.open.Get()
	}, func(v, _ bool) {
		if v {
			u.stateOpen.Set(false)
		}
	})
	face := ui.NewMemo(func() pillFace { return u.pillFace(p) })
	bg := func() style.Color { return face.Get().bg }
	lifted := func() style.Color { return face.Get().bg.Mix(p.hover, .5) }
	colors := colorsFade()
	pillHot := ui.NewSignal(false)
	pill := ui.ButtonBase().Key("state").OnHover(pillHot.Set).Style(style.Padding(4, 11), style.Radius(p.r(radiusPill)), style.Shrink(1), style.MinWidth(0), style.MaxWidth(460), style.Overflow(style.Clip), colors,
		// Lifted while hovered or open; the face follows the state, so its
		// colors can't go in Hover or When.
		style.Background(func() style.Color {
			if p.draws("pill") {
				return style.Color{} // the skin's own face, below
			}
			if u.stateOpen.Get() || pillHot.Get() {
				return lifted()
			}
			return bg()
		})).
		Tooltip(i18n.T("查看状态", "See how things stand")).OnClick(func() { u.stateOpen.Set(!u.stateOpen.Peek()) })
	if p.draws("pill") {
		needs := func() bool { f := face.Get(); return f.progress || f.act != "" || f.strong != p.ink }
		pill.Style(style.Radius(0))
		pill.Draw(func(pt *ui.Painter, r ui.Rect) { drawFace(pt, r, p, "pill", ui.Untrack(needs), "") })
		repaintOn(pill, needs)
	}
	pill.Children(func() {
		adorn(p, "status-pill", 999)
		ui.Row().Style(style.Gap(6), style.Align(style.Center), style.MinWidth(0)).Children(func() {
			ui.Box().Style(style.Width(7), style.Height(7), style.Radius(p.r(radiusTag)), style.Background(func() style.Color { return face.Get().dot }), style.NoShrink(true), colors)
			ui.DynamicOn(func() pillFace { f := face.Get(); f.bg, f.dot = style.Color{}, style.Color{}; return f }, func(f pillFace) {
				switch {
				case f.progress:
					shimmer(p.word(f.word).Style(style.FontSize(textMeta), style.FontWeight(600), style.TextColor(p.ink), style.FontFeatures("tnum"), style.NoWrap(true)), f.busy, p)
				case f.quiet:
					p.word(f.word).Style(style.FontSize(textMeta), style.FontWeight(600), style.TextColor(p.ink2), style.NoWrap(true))
				default:
					p.word(f.word).Style(style.FontSize(textMeta), style.FontWeight(600), style.TextColor(p.ink), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
					if f.more > 0 {
						ui.Textf("+%d", f.more).Style(style.FontSize(textLabel), style.FontWeight(600), style.TextColor(p.mute), style.NoWrap(true), style.NoShrink(true))
					}
					if f.act != "" {
						ui.Text("·").Style(style.FontSize(textMeta), style.TextColor(p.mute), style.NoShrink(true))
						ui.Text(f.act).Style(style.FontSize(textMeta), style.FontWeight(600), style.TextColor(f.strong), style.NoWrap(true), style.NoShrink(true))
					}
				}
			})
		})
		percent := func() int {
			if !face.Get().progress {
				return 0
			}
			return min(100, u.snap.Get().Update.Percent)
		}
		ui.Show(func() bool { return percent() > 0 }, func() {
			ui.Box().Key("state-bar").Style(style.Position(style.Absolute), style.Left(0), style.Bottom(0), style.Height(2),
				style.Width(func() style.Length { return style.Percent(float32(percent())) }), style.Background(p.accent))
		})
	})
	ui.PopoverBase(pill, u.stateOpen, func(panel ui.Element) {
		panel.Key("state-why").Style(style.Margin(6, 0, 0, 0))
		u.stateList(p, panel)
	}, ui.Placement{Side: ui.SideBottom, Align: style.End})
	return pill
}

// stateList fills the state's popover panel: the items, or the calm line,
// as they change. The title bar's pill opens it, and the navigation
// rail's light.
func (u *UI) stateList(p *pal, panel ui.Element) {
	popFrame(panel, p)
	panel.Style(style.Padding(5), style.Width(340))
	// An entry is kept while it says the same, whatever else a snapshot
	// brings: an action in it keeps the focus it has.
	said := ui.NewMemoFunc(u.stateSaid, slices.Equal)
	ui.Column().Children(func() {
		ui.DynamicOn(func() int {
			switch {
			case len(said.Get()) > 0:
				return 0
			case u.snap.Get().State == StateOff:
				return 1
			}
			return 2
		}, func(calm int) {
			if calm != 0 {
				u.stateCalmOf(p, calm == 1)
			}
		})
		ui.For(said, func(e stateSaid) string { return e.key }, func(e stateSaid) {
			for _, it := range ui.Untrack(u.stateItems) {
				if it.key == e.key {
					u.stateEntry(p, it, e.rule)
				}
			}
		})
	})
}

// stateSaid is an item of the light's list as its entry says it, all of
// it in said: the entry is made again when that changes.
type stateSaid struct {
	key, said string
	rule      bool
}

// stateSaid is the list's items as their entries say them.
func (u *UI) stateSaid() []stateSaid {
	var out []stateSaid
	for i, it := range u.stateItems() {
		said := []any{it.level, it.text, it.detail}
		if is := it.issue; is != nil {
			said = append(said, *is, u.issueWord(is))
		}
		if l := it.up; l != nil {
			said = append(said, l.note, l.tip, l.percent, l.busy, l.open != nil)
			for _, a := range l.actions {
				said = append(said, a.key, a.label, a.tip)
			}
		}
		out = append(out, stateSaid{it.key, fmt.Sprintf("%q", said), i > 0})
	}
	return out
}

// stateEntry is one item of the popover: its dot, what it is, more about
// it, and its actions. The list makes it again as the item changes.
func (u *UI) stateEntry(p *pal, it stateItem, rule bool) {
	ui.Column().Key(it.key).Children(func() {
		if rule {
			ui.Box().Style(style.Height(1), style.Background(p.hair2), style.Margin(0, 12))
		}
		ui.Row().Style(style.Gap(11), style.Padding(11, 12, 12, 12), style.Align(style.Start)).Children(func() {
			ui.Box().Style(style.Width(8), style.Height(8), style.Radius(p.r(radiusTag)), style.Background(it.dotColor(p)), style.Margin(5, 0, 0, 0), style.NoShrink(true))
			ui.Column().Style(style.Gap(3), style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				if it.up != nil {
					updateText(p, it.up, func() ui.Element {
						return ui.Text(it.text).Style(style.FontSize(textBody), style.FontWeight(600), style.TextColor(p.ink))
					})
				} else {
					ui.Text(it.text).Style(style.FontSize(textBody), style.FontWeight(600), style.LineHeight(leadText), style.TextColor(p.ink))
				}
				if it.detail != "" {
					ui.Text(it.detail).Style(style.FontSize(textMeta), style.LineHeight(leadText), style.TextColor(p.ink2))
				}
				if it.up != nil && it.up.note != "" {
					ui.Text(it.up.note).Style(style.FontSize(textMeta), style.FontFeatures("tnum"), style.TextColor(p.mute))
				}
				ui.Row().Style(style.Gap(14), style.Align(style.Center), style.Margin(6, 0, 0, 0)).Children(func() {
					if it.issue != nil {
						u.issueButtons(p, it.issue)
						return
					}
					if it.up.percent >= 0 {
						updateBar(p, it.up.percent)
					}
					for _, a := range it.up.actions {
						ui.ButtonBase().Key(a.key).Style(style.NoShrink(true), style.Padding(5, 6), style.Margin(-5, -6)).OnClick(func() {
							u.stateOpen.Set(false)
							a.click()
						}).Children(func() {
							t := ui.Text(a.label).Style(style.FontSize(textBody), style.FontWeight(600), style.Underline(true), style.TextColor(p.ink), style.NoWrap(true))
							if a.tip != "" {
								t.Tooltip(a.tip)
							}
						})
					}
				})
			})
		})
	})
}

// stateCalm is the popover with nothing to fix: how things stand.
func (u *UI) stateCalm(p *pal) { u.stateCalmOf(p, u.snap.Get().State == StateOff) }

// stateCalmOf is stateCalm for Bowel off, or on.
func (u *UI) stateCalmOf(p *pal, off bool) {
	ui.Row().Key("calm").Style(style.Gap(11), style.Padding(11, 12, 12, 12), style.Align(style.Start)).Children(func() {
		col := p.good
		if off {
			col = p.faint
		}
		ui.Box().Style(style.Width(8), style.Height(8), style.Radius(p.r(radiusTag)), style.Background(col), style.Margin(5, 0, 0, 0), style.NoShrink(true))
		ui.Column().Style(style.Gap(3), style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
			// The line counts the connections: a binding, as they come and go.
			title, line := i18n.T("一切正常", "All good"), u.calmLine
			if off {
				title, line = stateName(StateOff), func() string {
					return i18n.T("没设代理的应用直接上网。打开主区域的总开关开始接管。", "Apps without a proxy go online directly. Turn on the main switch to take over.")
				}
			}
			ui.Text(title).Style(style.FontSize(textBody), style.FontWeight(600), style.TextColor(p.ink))
			ui.Text(line).Style(style.FontSize(textMeta), style.LineHeight(leadText), style.FontFeatures("tnum"), style.TextColor(p.ink2))
			ui.Row().Style(style.Margin(6, 0, 0, 0)).Children(func() {
				ui.ButtonBase().Key("state-log").Style(style.NoShrink(true), style.Padding(5, 6), style.Margin(-5, -6)).OnClick(func() {
					u.stateOpen.Set(false)
					u.page.Set("activity")
				}).Children(func() {
					ui.Text(i18n.T("查看日志", "View log")).Style(style.FontSize(textBody), style.FontWeight(600), style.Underline(true), style.TextColor(p.ink), style.NoWrap(true))
				})
			})
		})
	})
}

// issueWord is what an issue's action says: its label, or that it is
// under way.
type issueWord struct {
	label string
	busy  bool
}

func (u *UI) issueWord(is *Issue) issueWord {
	busy := (is.Action == "retake" || is.Action == "tun-update" || is.Action == authorizeNet) && u.pending(is.Action) ||
		is.Action == "tun-service-update" && u.pending("tun-service")
	snap := u.snap.Get()
	label := is.Label
	if busy && is.Action == "retake" {
		label = i18n.T("正在重新接管…", "Retaking…")
	} else if busy && is.Action == authorizeNet {
		label = i18n.T("正在授权…", "Authorizing…")
	} else if busy && snap.Settings.Tun && snap.Takeover.Tun.Detail != "" { // the missing rule, not a stale core
		label = i18n.T("正在授权…", "Authorizing…")
	} else if busy {
		label = i18n.T("正在更新…", "Updating…")
	}
	return issueWord{label, busy}
}

// issueButtons are an issue's actions, in the popover the light opens.
// The list makes them again as the issue or what is pending changes.
func (u *UI) issueButtons(p *pal, is *Issue) {
	if is.Action != "" {
		w := ui.Untrack(func() issueWord { return u.issueWord(is) }) // the entry is made again as it changes (stateSaid)
		label, busy := w.label, w.busy
		ui.ButtonBase().Key("act").Style(style.NoShrink(true), style.Padding(5, 6), style.Margin(-5, -6)).OnClick(func() { u.issueAction(is.Action) }).Children(func() {
			shimmer(ui.Text(label).Style(style.FontSize(textBody), style.FontWeight(600), style.Underline(true), style.TextColor(p.ink), style.NoWrap(true)), busy, p)
		})
	}
	if id, ok := strings.CutPrefix(is.Action, "fix:"); ok {
		ui.ButtonBase().Key("all-auto").Style(style.NoShrink(true), style.Padding(5, 6), style.Margin(-5, -6)).OnClick(func() {
			u.undraftScope(id) // the range is set here, at once: not the draft's any more
			u.changePolicy(id, func(q *routes.Policy) {
				q.Mode, q.Regions = routes.ModeAuto, nil
				q.Providers, q.ExceptProviders = nil, false
				q.Nodes, q.ExceptNodes = nil, false
			})
		}).Children(func() {
			ui.Text(i18n.T("改用全部节点自动", "Use all nodes")).Style(style.FontSize(textBody), style.FontWeight(600), style.Underline(true), style.TextColor(p.ink), style.NoWrap(true))
		})
	}
}
