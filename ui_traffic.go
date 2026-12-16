package main

// 流量 is a cell of its own, under the map: how fast traffic moves now,
// the last 90 seconds by route, and, open, what a range carried by route,
// by exit and by site.

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

func trafficWord() string { return i18n.T("流量", "Traffic") }

// trafficNormal is the board's: the speed and today's and this month's
// totals at the left, the bars beside them. box is the cell's, as the
// board built it; the board builds the cell again when it changes.
func (u *UI) trafficNormal(p *pal, box ui.Rect) {
	large := p.largeText
	cellNarrow = box.W < 230 || large && box.W < 290
	defer func() { cellNarrow = false }()
	speed := func() { u.speed(p, textPage, !cellNarrow) }
	if box.W < 480 {
		// Beside 连接, narrow: the speed over the bars, the totals beside it.
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(14, paneX, 18, paneX), s.Gap(6)).Children(func() {
			boardKicker(p, "traffic", trafficWord(), false)
			speed()
			caption := i18n.T("最近 90 秒 · 颜色 = 路由", "Last 90 seconds · Color = route")
			if large && box.W < 360 {
				caption = i18n.T("最近 90 秒", "Last 90 seconds")
			}
			// The bars take what the lines leave, whatever the font's line
			// height, so that the foot ends on the cell's padding.
			u.sharedBars(p, 8).Style(s.Grow(1))
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Text(func() string {
					return fmt.Sprintf(i18n.T("今日 %s", "Today %s"), fmtBytes(u.tick.Get().TodayDown))
				}).Style(s.FontSize(textLabel), s.TextColor(p.mute), s.NoWrap(true), s.NoShrink(true))
				ui.Spacer()
				ui.Text(caption).Style(s.FontSize(textLabel), s.TextColor(p.mute), s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1), s.MinWidth(0))
			})
		})
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(14, paneX, 18, paneX), s.Gap(24), s.Align(s.Stretch)).Children(func() {
		ui.Column().Style(s.Gap(6), s.NoShrink(true)).Children(func() {
			boardKicker(p, "traffic", trafficWord(), false)
			speed()
			ui.Spacer()
			ui.Text(func() string {
				t := u.tick.Get()
				return fmt.Sprintf(i18n.T("今日 %s · 本月 %s", "Today %s · This month %s"), fmtBytes(t.TodayDown), fmtBytes(t.MonthDown))
			}).Style(s.FontSize(textLabel), s.TextColor(p.mute), s.NoWrap(true))
		})
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0), s.Gap(5)).Children(func() {
			u.sharedBars(p, 20).Style(s.Grow(1))
			ui.Text(i18n.T("最近 90 秒 · 颜色 = 路由", "Last 90 seconds · Color = route")).Style(s.FontSize(textLabel), s.TextColor(p.mute), s.NoWrap(true), s.AlignSelf(s.End))
		})
	})
}

// trafficExpanded is the cell open: the speed and the bars, taller, then
// 明细, which fades in a little after the cell starts to open.
func (u *UI) trafficExpanded(p *pal, w float32) {
	u.detailHead(p, "traffic", trafficWord(), func() { detailTitle(p, i18n.T("流量分析", "Traffic analysis")) }, nil)
	open := motion
	open.Delay = 110 * time.Millisecond
	q := animateIn(0, 1, open)
	in := ui.ScrollView().Key("ana-detail").Style(s.Grow(1), s.Padding(14, paneX, 22, paneX), ui.LiveOpacity(q))
	scrollShares(in, func() {
		u.speedDetail(p)
		u.anaDetail(p, w-2*paneX)
	})
}

// trafficCompact is the cell squeezed: the speed, and where there is
// room, the bars.
func (u *UI) trafficCompact(p *pal, v string) {
	sub := func() string {
		return fmt.Sprintf(i18n.T("今日 %s", "Today %s"), fmtBytes(u.tick.Get().TodayDown))
	}
	var list func()
	if v != "strip" && v != "mini" {
		list = func() { u.sharedBars(p, 40) }
	}
	u.compactWith(p, v, "traffic", trafficWord(), nil, func(size float32) {
		u.speed(p, size, false)
	}, nil, sub, list)
}
