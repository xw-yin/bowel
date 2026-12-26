package main

// The views of the phone's board that the desktop's do not fit
// (ui_phone_home.go): the strips a squeezed cell shows, and the open
// 路由组, 谁在用 and 刚刚.
//
// 路由组 open is its list; a group chosen, the list goes up into a strip
// of the groups, the chosen one marked, and the group shows under it in
// place, as the desktop's list narrows to a column beside the group: a
// press on another group in the strip shows it there. 谁在用 and 刚刚 open
// a row in its place, its details under it.

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// phoneStrip is cell id squeezed into a strip of the board, v the
// desktop's name for its shape ("strip" across the board, "mini" half of
// it): its title and what it holds, on one line; a press opens it (the
// cell's box, phoneCell).
func (u *UI) phoneStrip(p *pal, id, v string) {
	ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0, phoneX), style.Gap(space2), style.Align(style.Center)).Children(func() {
		value := func(s func() string, col style.Color) {
			ui.Text(s).Style(style.FontSize(phoneTextMeta), style.TextColor(col), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.Basis(0), style.MinWidth(0))
		}
		switch id {
		case "hero":
			// The exit, as the controls show it, and the switch: what the
			// controls are for, at hand.
			ui.Row().Style(style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				ui.Dynamic(func() {
					h := u.phoneHeroNow()
					text := func() {
						disp(ui.Text(h.headline), p).Style(style.FontSize(phoneTextRow), style.FontWeight(600), style.TextColor(phoneHeroColor(p, h)), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
					}
					if h.ok {
						flagged(p, h.ex, 16, text).Style(style.Shrink(1), style.MinWidth(0))
					} else {
						ui.Row().Style(style.Shrink(1), style.MinWidth(0)).Children(text)
					}
				})
			})
			ui.Box().Style(style.Width(8), style.Height(8), style.Radius(p.r(radiusTag)), style.NoShrink(true),
				style.Background(func() style.Color { return u.phoneTakeoverState(p).dot }))
			u.heroSwitch(p)
		case "routes":
			cellKicker(p, "", i18n.T("路由组", "Route groups")).Style(style.NoShrink(true))
			value(func() string { return fmt.Sprintf(i18n.T("%d 组", "%d groups"), u.phoneBoardGroups()) }, p.mute)
		case "apps":
			cellKicker(p, "", usingWord()).Style(style.NoShrink(true))
			value(func() string { return fmt.Sprint(u.tick.Get().Active) }, p.ink)
		case "events":
			cellKicker(p, "", i18n.T("刚刚", "Just now")).Style(style.NoShrink(true))
			if v == "strip" {
				value(func() string {
					if evs := u.events(); len(evs) > 0 {
						return evs[0].Text
					}
					return ""
				}, p.ink2)
			}
		}
	})
}

// phoneCellExpanded is cell id open, w wide: the desktop's open view, or
// the phone's own; along its top, a handle that pulled down folds it.
func (u *UI) phoneCellExpanded(p *pal, id string, w float32) {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		switch id {
		case "routes":
			u.phoneRoutesExpanded(p, w)
		case "apps":
			u.phoneAppsExpanded(p)
		case "events":
			u.phoneEventsExpanded(p)
		default:
			u.heroExpanded(p, w)
		}
	})
	u.phoneCellGrab(p, w)
}

// phoneCellGrab is the open cell's handle: thrown down, the cell folds.
// It gives a little as it is pulled, and springs back.
func (u *UI) phoneCellGrab(p *pal, w float32) {
	at := ui.NewSignal(ui.Point{})
	ui.Box().Key("grab").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(max(0, w-64)), style.Height(14)).AccessHidden(true).
		Draggable(at, ui.DraggableOptions{Axis: style.Vertical, Bounds: &ui.Rect{}, Dragging: u.phone.dragging, OnDragEnd: func(v ui.Point) {
			if v.Y > 300 {
				u.phoneFold()
			}
		}}).
		Children(func() {
			ui.Box().Style(style.Position(style.Absolute), style.Left(w/2-18), style.Top(5), style.Radius(radiusMark), style.Background(p.ink.Alpha(.18)), style.Width(36), style.Height(4))
		})
}

// phoneGroupSel is the group 路由组 open shows, "" for the list: the one
// chosen, while it is still there.
func (u *UI) phoneGroupSel() string {
	sel := u.home.sub.Get()
	if sel != "" && u.route(sel).ID == "" {
		if _, ok := innerGroup(u.innerGroups(), sel); !ok {
			return ""
		}
	}
	return sel
}

// leaveFade is how a leaving view fades: quickly, before the one coming
// is far.
var leaveFade = ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}

// phoneRoutesExpanded is 路由组 open: the groups' list, or, a group
// chosen (phoneGroupSel), the strip of groups over the group, in place.
func (u *UI) phoneRoutesExpanded(p *pal, w float32) {
	u.home.listFrom = 0 // the desktop's list narrowing to its column: not here
	sel := ui.NewMemo(u.phoneGroupSel)
	chosen := func() bool { return sel.Get() != "" }
	// The list goes up into the strip as the group comes in under it, on
	// the desktop's motion; the view going fades out quickly (leaveFade)
	// and the one coming opens a moment after, so that the two never show
	// over each other.
	t := ui.AnimateTo(func() float32 {
		if chosen() {
			return 1
		}
		return 0
	}, motion)
	coming := motion
	coming.Delay = 50 * time.Millisecond
	ui.Box().Key("routes-x").Style(style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Clip)).Children(func() {
		// Gone up and faded, the list is gone, its controls with it.
		ui.Show(func() bool { return t.Get() < .999 }, func() {
			ui.Column().Key("list-view").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill),
				style.Y(func() float32 { return -40 * t.Get() })).
				Style(ui.LiveOpacity(func() float32 { v := 1 - t.Get(); return v * v })).
				IgnoreInput(chosen).AccessHidden(chosen).
				Children(func() {
					u.detailHead(p, "routes", i18n.T("路由组", "Route groups"), func() {
						detailTitle(p, i18n.T("按顺序匹配", "Matched in order"))
					}, nil)
					// The groups' whole management, in place: every group, those
					// only other groups use apart, new and reorder; a group shows
					// here (phoneGroupInPlace). The settings' list.
					u.routesPhoneList(p)
				})
		})
		ui.Show(chosen, func() {
			ui.Column().Key("group-view").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(p.sheet),
				style.Enter(style.Opacity(0), style.Y(12)), style.Exit(style.Opacity(0)),
				ui.Animate(&ui.Transition{Animation: coming, Opacity: true, Pose: true})).Children(func() {
				u.phoneGroupStrip(p, sel.Get)
				ui.Box().Style(style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
					ui.DynamicOn(sel.Get, func(g string) {
						if g == "" { // the group view going: it keeps what it showed
							return
						}
						ui.Column().Key("detail:"+g).Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill),
							style.Enter(style.X(24), style.Opacity(0)), style.Exit(style.X(-24), style.Opacity(0)),
							ui.Animate(&ui.Transition{Animation: motion, Opacity: true, Pose: true})).
							Children(func() { u.routesPhoneDetail(p, g) })
					})
				})
			})
		})
	})
}

// phoneGroupStrip is the list gone up: the cell's title and, in the
// groups' order, one chip each, sel marked; a press shows another, 全部
// the list again.
func (u *UI) phoneGroupStrip(p *pal, sel func() string) {
	// Back, before the title: to the list, or to the controls when 换节点
	// opened the group (as Android's back, phoneEscape). The title sits
	// after it. It is a finger's square, pulled out to keep the title
	// where a smaller one put it.
	const backW, backPull = ctlTouch, 18
	// The chips take a finger's height and show ctlTouchFace of it: the
	// gap and the foot are less by the rest, as their faces stood before.
	const chipRoom = float32(ctlTouch-ctlTouchFace) / 2
	ui.Column().Key("group-strip").Style(style.NoShrink(true), style.Gap(8-chipRoom), style.Padding(16, 0, 10-chipRoom, 0), style.BorderColor(p.hair), style.Background(p.paper), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Row().Style(style.Padding(0, phoneX), style.Align(style.Center), style.Gap(2)).Children(func() {
			label := func() string {
				if u.phone.groupDirect.Get() { // as the group was opened
					return i18n.T("返回主控", "Back to Control")
				}
				return i18n.T("返回分组列表", "Back to the groups")
			}
			ui.ButtonBase().Key("group-back").Style(style.Width(backW), style.Height(backW), style.Margin(-14, 0, -14, -backPull), style.Radius(p.r(backW/2)), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true),
				style.Pressed(style.Background(p.hair2))).Label(label).OnClick(u.phoneEscape).
				Children(func() { phoneChevron(p.ink, true) })
			cellKicker(p, "routes", i18n.T("路由组", "Route groups"))
			ui.Spacer()
			iconBtn(p, "×", 18, i18n.T("收起", "Collapse")).Style(style.Width(ctlTouch), style.Height(ctlTouch), style.Margin(-16, -14, -16, 0)).OnClick(u.phoneFold)
		})
		ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.NoShrink(true)).Key("group-chips").Children(func() {
			ui.Row().Style(style.Gap(6), style.Padding(0, phoneX)).Children(func() {
				chip := func(key, label string, col style.Color, press func()) {
					on := func() bool { return sel() == key }
					b := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.Padding(0, 12), style.Gap(6), style.Align(style.Center), style.NoShrink(true), style.Height(ctlTouch)).
						Label(label).Checked(on).OnClick(press)
					down := ui.NewSignal(false)
					b.OnPress(down.Set)
					// Its face, ctlTouchFace of its height: the one chosen
					// filled (chosenBox), the others a hairline.
					b.Children(func() {
						ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(chipRoom), style.Bottom(chipRoom), style.Radius(ctlTouchFace/2),
							style.BorderWidth(1), style.BorderColor(p.hair), style.When(on, chosenBox(p)),
							style.When(func() bool { return !on() && down.Get() }, style.Background(p.hair2))).IgnoreInput(true)
						if col.IsSet() {
							swatch(col, 8).Style(style.NoShrink(true))
						}
						ui.Text(label).Style(style.FontSize(phoneTextMeta), style.FontWeight(500), style.TextColor(p.ink), style.NoWrap(true), style.When(on, style.FontWeight(600)))
					})
				}
				chip("all", i18n.T("全部", "All"), style.Color{}, func() {
					u.phone.groupDirect.Set(false)
					u.phoneSetGroup("")
				})
				// The groups are those of the settings, made anew as they
				// change.
				ui.Dynamic(func() {
					rest, other, hasOther := u.matchOrder()
					if hasOther {
						rest = append(rest, other)
					}
					for _, r := range rest {
						rid := r.ID
						chip(rid, r.Name, p.routeColor(rid), func() { u.phoneSetGroup(rid) })
					}
					for _, g := range u.innerGroups() {
						rid := "g:" + g.Name
						col := p.hair
						if g.Route != "" {
							col = p.routeColor(g.Route)
						}
						chip(rid, g.Name, col, func() { u.phoneSetGroup(rid) })
					}
				})
			})
		})
	})
}

// phoneAppsExpanded is 谁在用 open: the apps, busiest first; a press opens
// an app's row in its place, with what it moves and where.
func (u *UI) phoneAppsExpanded(p *pal) {
	u.detailHead(p, "apps", usingWord(), func() { detailTitle(p, appsWord()) }, func() {
		btn(p, i18n.T("活动 →", "Activity →")).OnClick(func() { u.act.showAllConns(); u.page.Set("activity") })
	})
	apps := func() []AppRate { return u.tick.Get().Apps }
	scrollShares(ui.ScrollView().Key("apps-x").Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(6, 0, 18, 0)), func() {
		if corePorts() {
			ui.Column().Style(style.Padding(0, phoneX)).Children(func() { u.lanCards(p) })
		}
		ui.For(apps, func(a AppRate) string { return a.App }, func(a AppRate) {
			key := "app:" + a.App
			open := func() bool { return u.phone.row.Get() == key }
			ui.Column().Style(style.Width(style.Fill)).Children(func() {
				phoneRow(p).Style(style.Width(style.Fill)).Label(a.App).Checked(open).OnClick(func() { u.phoneToggleRow(key) }).Children(func() {
					ui.Text(a.App).Style(style.FontSize(phoneTextBody), style.FontWeight(600), style.TextColor(p.ink), style.MaxLines(1), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0), style.MaxWidth(150))
					ui.Text(a.Host).Style(style.FontSize(phoneTextLabel), style.TextColor(p.mute), style.Grow(1), style.Basis(0), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
					ui.Text(fmtRate(a.Down)).Style(style.FontSize(phoneTextMeta), style.FontFeatures("tnum"), style.TextColor(p.ink), style.NoWrap(true), style.NoShrink(true))
					phoneChevronTurn(phoneChevron(p.faint, false), open)
				})
				u.phoneRowDetail(p, open, func() {
					phoneFact(p, i18n.T("下载 / 上传", "Down / up"), func() {
						phoneFactText(p, fmtRate(a.Down)+" ↓  "+fmtRate(a.Up)+" ↑").Style(style.FontFeatures("tnum"))
					})
					phoneFact(p, i18n.T("连接", "Connections"), func() { phoneFactText(p, fmt.Sprint(a.Conns)) })
					if a.Host != "" {
						phoneFact(p, i18n.T("最忙的去处", "Busiest to"), func() { phoneFactText(p, a.Host) })
					}
					u.phoneGroupFact(p, a.Route)
					ui.Row().Style(style.Padding(space2, phoneX, space3, phoneX)).Children(func() {
						phoneBtn(p, i18n.T("在活动中查看它的连接 →", "Its connections in Activity →"), false).OnClick(func() {
							u.act.filterApp(a.App)
							u.page.Set("activity")
						})
					})
				})
			})
		})
		ui.Show(func() bool { return len(apps()) == 0 }, func() {
			ui.Text(i18n.T("现在没有经过 Bowel 的连接", "No connections through Bowel right now")).Style(style.FontSize(phoneTextMeta), style.TextColor(p.mute), style.Padding(20, phoneX))
		})
	})
}

// phoneEvent is an event of 刚刚 with its key, which says which it is
// among those of the same moment.
type phoneEvent struct {
	Event
	key string
}

// phoneEventsExpanded is 刚刚 open: the events, newest first; a press
// opens one's row in its place, with how it went and where.
func (u *UI) phoneEventsExpanded(p *pal) {
	u.detailHead(p, "events", i18n.T("刚刚", "Just now"), func() { detailTitle(p, i18n.T("实时事件", "Live events")) }, func() {
		btn(p, i18n.T("全部连接 →", "All connections →")).OnClick(func() { u.act.showAllConns(); u.page.Set("activity") })
	})
	evs := func() []phoneEvent {
		var out []phoneEvent
		for i, ev := range u.events() {
			out = append(out, phoneEvent{ev, fmt.Sprintf("ev:%d:%d", ev.Time.UnixNano(), i)})
		}
		return out
	}
	scrollShares(ui.ScrollView().Key("events-x").Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(6, 0, 8, 0)), func() {
		ui.For(evs, func(ev phoneEvent) string { return ev.key }, func(ev phoneEvent) {
			key := ev.key
			open := func() bool { return u.phone.row.Get() == key }
			ui.Column().Style(style.Width(style.Fill)).Children(func() {
				phoneRow(p).Style(style.Width(style.Fill), style.MinHeight(44)).Label(ev.Text).Checked(open).OnClick(func() { u.phoneToggleRow(key) }).Children(func() {
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() { u.eventLine(p, ev.Event, ev.key, false) })
					phoneChevronTurn(phoneChevron(p.faint, false), open)
				})
				u.phoneRowDetail(p, open, func() {
					phoneFact(p, i18n.T("时间", "Time"), func() { phoneFactText(p, ev.Time.Format(time.TimeOnly)).Style(style.FontFeatures("tnum")) })
					phoneFact(p, i18n.T("结果", "Result"), func() {
						word, dot := i18n.T("已连上", "Connected"), p.good
						if ev.Failed {
							word, dot = i18n.T("失败", "Failed"), p.signal
						}
						ui.Box().Style(style.Width(8), style.Height(8), style.Radius(p.r(radiusTag)), style.Background(dot), style.NoShrink(true))
						phoneFactText(p, word)
					})
					node := ev.Node
					switch {
					case ev.ExitUnknown:
						node = exitUnknown()
					case node == "":
						node = i18n.T("直接连接", "Direct")
					}
					phoneFact(p, i18n.T("出口", "Exit"), func() { phoneFactText(p, node) })
					u.phoneGroupFact(p, ev.Route)
					ui.Row().Style(style.Padding(space2, phoneX, space3, phoneX)).Children(func() {
						phoneBtn(p, i18n.T("完整日志 →", "Full log →"), false).OnClick(func() {
							u.act.showLogs()
							u.page.Set("activity")
						})
					})
				})
			})
		})
	})
	ui.Column().Style(style.Padding(0, phoneX, 14, phoneX)).Children(func() { u.eventsFoot(p, false) })
}

// phoneToggleRow opens row key in its place, or shuts it if it is open;
// one at a time.
func (u *UI) phoneToggleRow(key string) {
	if u.phone.row.Peek() == key {
		u.phone.row.Set("")
		return
	}
	u.phone.row.Set(key)
}

// phoneChevronTurn turns e, a row's chevron, down while the row is open.
func phoneChevronTurn(e ui.Element, open func() bool) ui.Element {
	return e.Style(style.Rotate(func() float32 {
		if open() {
			return 90
		}
		return 0
	}), ui.Animate(&ui.Transition{Animation: motion, Pose: true}))
}

// phoneRowDetail is a row's details, opening under it as it opens and
// closing as it does.
func (u *UI) phoneRowDetail(p *pal, open func() bool, body func()) {
	ui.Show(open, func() {
		ui.Column().Style(style.Background(p.paper), style.BorderColor(p.hair2), style.BorderWidth(0, 0, 1, 0), style.Overflow(style.Clip),
			style.Enter(style.Collapse(true)), style.Exit(style.Collapse(true)),
			ui.Animate(&ui.Transition{Animation: motion, Height: true})).
			Children(body)
	})
}

// phoneFact is a line of a row's details: what, and its value.
func phoneFact(p *pal, what string, value func()) {
	ui.Row().Style(style.MinHeight(44), style.Padding(space1, phoneX), style.Gap(space3), style.Align(style.Center)).Children(func() {
		ui.Text(what).Style(style.FontSize(phoneTextMeta), style.TextColor(p.mute), style.Width(84), style.NoShrink(true))
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(space2), style.Align(style.Center)).Children(value)
	})
}

func phoneFactText[S string | func() string](p *pal, s S) ui.Element {
	return ui.Text(s).Style(style.FontSize(phoneTextNote), style.TextColor(p.ink), style.MaxLines(2), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
}

// phoneGroupFact is the group a row's traffic goes through, by the name it
// has now, there while the group is: a press opens 路由组 on it, in
// place.
func (u *UI) phoneGroupFact(p *pal, rid string) {
	name := func() string { return u.route(rid).Name }
	ui.Show(func() bool { return u.route(rid).ID != "" }, func() {
		phoneRow(p).Style(style.Width(style.Fill), style.MinHeight(44)).Label(func() string { return i18n.T("路由组", "Route group") + " " + name() }).OnClick(func() { u.phoneOpenCell("routes", rid) }).
			Children(func() {
				ui.Text(i18n.T("路由组", "Route group")).Style(style.FontSize(phoneTextMeta), style.TextColor(p.mute), style.Width(84), style.NoShrink(true))
				swatch(p.routeColor(rid), 9).Style(style.NoShrink(true))
				phoneFactText(p, name).Style(style.Grow(1), style.Basis(0))
				phoneChevron(p.faint, false)
			})
	})
}
