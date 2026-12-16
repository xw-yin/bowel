package main

// The TV's 活动, 提供商 and 设置 (ui_tv_shell.go): what reads across a room
// and what a remote can do, each ending in the desktop's page for the rest.

import (
	"fmt"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// tvRow is a row of a TV page's list that the remote lands on: large,
// rounded, filled; OK presses it.
func (u *UI) tvRow(key string, p *pal, label string) ui.Element {
	b := ui.ButtonBase().Key(key).Style(s.Direction(s.Horizontal), s.MinHeight(64), s.Padding(tvPadY, 22), s.Gap(16), s.Radius(p.r(tvCardR)), s.Align(s.Center), s.Margin(0, 0, 6+tvAir, 0), s.Background(p.card)).Label(label)
	u.tvRefocus(b, key)
	return tvFocusRoom(b, p)
}

// tvLine is a row that only says something: no focus lands on it.
func tvLine(p *pal) ui.Element {
	return ui.Row().Style(s.MinHeight(46), s.Padding(6, 4), s.Gap(14), s.Align(s.Center), s.BorderColor(p.hair2), s.BorderWidth(0, 0, 1, 0))
}

// tvPage is a TV page's body: a column that scrolls, in from the sides.
func tvPage(key string, body func()) {
	ui.ScrollView().Key(key).Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(4, tvX, tvTop, tvX)).Children(body)
}

// ---- 活动 ----

// tvActivity is 活动: who is online through Bowel and how fast, and what
// just went out, side by side; then the desktop's page with every
// connection.
func (u *UI) tvActivity(p *pal) {
	t := u.tick.Get
	tvPage("tv-activity", func() {
		// The numbers now, set large in a row, a hairline between them.
		ui.Row().Style(s.Margin(10, 0, 4, 0), s.Padding(4, 0, 18, 0), s.BorderColor(p.hair2), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			for i, n := range []struct {
				label string
				value func() string
				col   func() s.Color
			}{
				{i18n.T("下载", "Down"), func() string { return fmtRate(t().Down) }, nil},
				{i18n.T("上传", "Up"), func() string { return fmtRate(t().Up) }, nil},
				{i18n.T("连接", "Connections"), func() string { return fmt.Sprint(t().Active) }, nil},
				{i18n.T("失败", "Failed"), func() string { return fmt.Sprint(t().Failed) }, func() s.Color {
					if t().Failed > 0 {
						return p.signal
					}
					return p.ink
				}},
			} {
				cell := ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(2), s.Padding(0, 0, 0, 20))
				if i > 0 {
					cell.Style(s.BorderWidth(0, 0, 0, 1), s.BorderColor(p.hair2))
				} else {
					cell.Style(s.Padding(0, 0, 0, 2))
				}
				col := n.col
				if col == nil {
					col = func() s.Color { return p.ink }
				}
				cell.Children(func() {
					ui.Text(n.label).Style(s.FontSize(tvSmall), tvInk(p, p.mute), s.NoWrap(true))
					disp(ui.Text(n.value), p).Style(s.FontSize(tvNum), s.FontWeight(700), s.FontFeatures("tnum"), tvInk(p, col), s.NoWrap(true))
				})
			}
		})
		ui.Row().Style(s.Gap(tvGap*2), s.Align(s.Start)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
				tvSection(p, i18n.T("谁在用", "Who's using it"))
				apps := func() []AppRate { a := t().Apps; return a[:min(len(a), 8)] }
				ui.Show(func() bool { return len(t().Apps) == 0 }, func() {
					ui.Text(i18n.T("现在没有经过 Bowel 的连接", "No connections go through Bowel now")).Style(s.FontSize(tvBody), tvInk(p, p.mute))
				})
				top := func() int64 {
					top := int64(1)
					for _, a := range t().Apps {
						top = max(top, a.Down+a.Up)
					}
					return top
				}
				ui.ForStore(apps, func(a AppRate) string { return a.App }, func(a *ui.Store[AppRate]) {
					rc := func() s.Color { return p.routeColor(a.Get().Route) }
					ui.Column().Style(s.Gap(6), s.Padding(10, 4), s.BorderColor(p.hair2), s.BorderWidth(0, 0, 1, 0)).Children(func() {
						ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
							ui.Box().Style(s.Width(10), s.Height(10), s.Radius(radiusMark), s.Background(rc), s.NoShrink(true))
							ui.Text(appName(a.Peek().App)).Style(s.FontSize(tvBody), s.FontWeight(600), tvInk(p, p.ink), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.Basis(0), s.MinWidth(0))
							ui.Text(func() string { return fmtRate(a.Get().Down) }).Style(s.FontSize(tvSmall+1), s.FontWeight(600), s.FontFeatures("tnum"), tvInk(p, p.ink2), s.NoWrap(true), s.NoShrink(true))
						})
						// Its share of what goes through now, in its group's color.
						ui.Box().Style(s.Height(3), s.Radius(radiusMark), s.Background(p.hair2)).Children(func() {
							ui.Box().Style(s.Height(3), s.Radius(radiusMark), s.Background(rc), s.Width(func() s.Length {
								v := a.Get()
								return s.Percent(float32(max(2, 100*(v.Down+v.Up)/top())))
							}))
						})
					})
				})
			})
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
				tvSection(p, i18n.T("刚刚", "Just now"))
				ui.Show(func() bool { return len(t().Events) == 0 }, func() {
					ui.Text(i18n.T("还没有新的连接", "No new connections yet")).Style(s.FontSize(tvBody), tvInk(p, p.mute))
				})
				// Each event as it was: one that is new is a new row.
				ui.For(func() []Event { e := t().Events; return e[:min(len(e), 8)] }, func(e Event) string {
					return e.Time.Format(time.RFC3339Nano) + e.Text
				}, func(e Event) {
					tvLine(p).Children(func() {
						ui.Text(e.Time.Format("15:04")).Style(s.FontSize(tvSmall), s.FontFeatures("tnum"), tvInk(p, p.faint), s.NoWrap(true), s.NoShrink(true))
						col := p.ink
						if e.Failed {
							col = p.signal
						}
						ui.Text(e.Text).Style(s.FontSize(tvSmall+1), tvInk(p, col), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.Basis(0), s.MinWidth(0))
					})
				})
			})
		})
		u.tvFullLink(p, i18n.T("全部连接与日志", "All connections and the log"))
	})
}

// appName is an app's name as a TV shows it: Android's package names are
// long, and their last part says most.
func appName(app string) string {
	if app == "" {
		return i18n.T("未知应用", "Unknown app")
	}
	return app
}

// ---- 提供商 ----

// tvProviders is 提供商: each source of nodes, OK updating it; adding one
// is from a phone, as typing a link with a remote is no way to add it.
func (u *UI) tvProviders(p *pal) {
	ui.Show(func() bool { return len(u.snap.Get().Providers) == 0 }, func() {
		tvPage("tv-providers", func() { u.tvEmpty(p) })
	}, func() {
		tvPage("tv-providers", func() {
			ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.End)).Children(func() {
				tvSection(p, i18n.T("节点来源", "Node sources"))
				u.tvUpdateAll(p)
			})
			ui.ForStore(func() []ProviderView { return u.snap.Get().Providers }, func(pv ProviderView) string { return pv.ID }, func(pv *ui.Store[ProviderView]) {
				u.tvProviderRow(p, pv)
			})
			b := u.tvRow("tv-prov-add", p, i18n.T("从手机发送链接", "Send a link from a phone")).OnClick(func() { u.tvOpenFrom("tv-prov-add", false) })
			b.Children(func() {
				ui.Text("+").Style(s.FontSize(26), s.FontWeight(300), tvInk(p, p.ink2), s.NoShrink(true), s.Width(22))
				ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(2)).Children(func() {
					p.word(i18n.T("从手机发送链接", "Send a link from a phone")).Style(s.FontSize(tvBody+1), s.FontWeight(700), tvInk(p, p.ink))
					ui.Text(i18n.T("手机扫码后粘贴，不用在这里输入", "Paste it on a phone instead of typing it here")).Style(s.FontSize(tvSmall), tvInk(p, p.mute))
				})
			})
			u.tvFullLink(p, i18n.T("管理提供商", "Manage providers"))
		})
	})
}

// tvUpdateAll is 全部更新, at the right of the sources' title while there is
// a subscription to update, as on a phone. It is no taller than the title's
// own room, so the first source stays where it is; down from the pages
// lands on it and down again on that source. It is one element throughout,
// so the focus stays on it while the update runs, and wide enough for
// 正在更新… from the start.
func (u *UI) tvUpdateAll(p *pal) {
	busy := func() bool { return u.pending("providers") }
	ui.Show(func() bool {
		return slices.ContainsFunc(u.snap.Get().Providers, func(pv ProviderView) bool { return pv.Kind == "subscription" && pv.Enabled })
	}, func() {
		label := i18n.T("全部更新", "Update all")
		b := ui.ButtonBase().Key("tv-prov-all").Style(s.Direction(s.Horizontal), s.Height(38), s.MinWidth(56+5*(tvSmall+1)), s.Padding(0, 16), s.Margin(0, 0, 6, 0), s.Gap(8), s.Radius(radiusPill), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Background(p.card)).Label(label).OnClick(func() {
			// Asked of the app: the window hears of an update a moment late.
			if u.app != nil && !u.app.busy("providers") {
				u.do(func() error { return u.app.updateAll(bg()) })
			}
		})
		u.tvRefocus(b, "tv-prov-all")
		tvFocusRoom(b, p).Children(func() {
			ui.Icon(refreshIcon).Style(s.Width(16), s.Height(16), s.NoShrink(true), tvInk(p, p.ink2))
			tvShimmer(ui.Text(func() string {
				if busy() {
					return i18n.T("正在更新…", "Updating…")
				}
				return label
			}).Style(s.FontSize(tvSmall+1), s.FontWeight(600), tvInk(p, p.ink2), s.NoWrap(true)), busy)
		})
	})
}

// tvProviderRow is a provider's row: its name, its nodes and when it was
// updated, or what went wrong; OK updates it, unless it is a file's.
func (u *UI) tvProviderRow(p *pal, pv *ui.Store[ProviderView]) {
	id := pv.Peek().ID
	busy := func() bool { return u.provBusy(pv.Get()) }
	b := u.tvRow("tv-prov:"+id, p, "").Label(func() string { return pv.Get().Name + " · " + i18n.T("更新", "Update") }).OnClick(func() {
		if u.app == nil || pv.Peek().Kind == "file" || ui.Untrack(busy) {
			return
		}
		u.do(func() error { return u.app.updateProvider(bg(), id) })
	})
	say := func() (string, s.Color) {
		v := pv.Get()
		if v.Error != "" {
			return v.Error, p.signal
		}
		say := fmt.Sprintf(i18n.T("%d 个节点", "%d nodes"), v.Nodes)
		if !v.UpdatedAt.IsZero() {
			agoTick.Get() // how long ago goes on counting
			say += " · " + fmt.Sprintf(i18n.T("%s更新", "updated %s"), tvAgo(v.UpdatedAt))
		}
		return say, p.mute
	}
	b.Children(func() {
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(2)).Children(func() {
			p.wordOf(func() string { return pv.Get().Name }).Style(s.FontSize(tvBody+1), s.FontWeight(700), tvInk(p, p.ink), s.SingleLine(true), s.Ellipsis("…"))
			ui.Text(func() string { t, _ := say(); return t }).Style(s.FontSize(tvSmall), s.SingleLine(true), s.Ellipsis("…"),
				tvInk(p, func() s.Color { _, c := say(); return c }))
		})
		ui.Show(func() bool { return pv.Get().Kind != "file" }, func() {
			tvShimmer(ui.Text(i18n.T("更新", "Update")).Style(s.FontSize(tvSmall+1), s.FontWeight(600), tvInk(p, p.ink2), s.NoWrap(true), s.NoShrink(true)), busy)
		})
	})
}

// tvAgo is how long ago t was, in a word: 刚刚, 5 分钟前, 3 小时前, 2 天前.
func tvAgo(t time.Time) string {
	d := uiNow().Sub(t)
	switch {
	case d < time.Minute:
		return i18n.T("刚刚", "just now")
	case d < time.Hour:
		return fmt.Sprintf(i18n.T("%d 分钟前", "%d min ago"), int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf(i18n.T("%d 小时前", "%d h ago"), int(d.Hours()))
	}
	return fmt.Sprintf(i18n.T("%d 天前", "%d days ago"), int(d.Hours()/24))
}

// ---- 设置 ----

// tvSettings is 设置: the phone's settings page first, as everything that
// takes typing is done there; the switches a TV needs; then the desktop's
// settings, every one of them.
func (u *UI) tvSettings(p *pal) {
	tvPage("tv-settings", func() {
		tvSection(p, i18n.T("手机", "Phone"))
		open := i18n.T("打开", "Open")
		b := u.tvRow("tv-set-phone", p, i18n.T("在手机上设置", "Set up from a phone")+" · "+open).OnClick(func() { u.tvOpenFrom("tv-set-phone", true) })
		b.Children(func() {
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(2)).Children(func() {
				p.word(i18n.T("在手机上设置", "Set up from a phone")).Style(s.FontSize(tvBody+1), s.FontWeight(700), tvInk(p, p.ink))
				ui.Text(i18n.T("显示二维码，用手机扫码打开设置页", "Shows a code: scan it with a phone to open the settings page")).Style(s.FontSize(tvSmall), tvInk(p, p.mute))
			})
			ui.Text(open).Style(s.FontSize(tvSmall+1), s.FontWeight(600), tvInk(p, p.ink2), s.NoWrap(true), s.NoShrink(true))
		})
		tvSection(p, i18n.T("网络", "Network"))
		// The takeover, as 主页's card turns it: on a TV it is the VPN alone,
		// so TUN has no switch of its own here, as on a phone (phoneTakeover).
		u.tvSwitchRow(p, "tv-set-vpn", "VPN", func() string { return u.tvVPNSays(p) },
			func() bool { return u.snap.Get().Takeover.On },
			func() bool { return u.pending("takeover") }, func(on bool) error { return u.app.setTakeover(on) })
		lan := i18n.T("同一网络的设备可以把代理设成这台电视", "Devices on the same network may use this TV as their proxy")
		u.tvSwitchRow(p, "tv-set-lan", i18n.T("共享给局域网", "Share with LAN"), func() string { return lan },
			func() bool { return u.snap.Get().Takeover.Lan }, func() bool { return false },
			func(on bool) error { return u.app.setLan(on) })
		u.tvLook(p) // ui_tv_look.go
		u.tvNearby(p)
		// Every other option, in the TV's own pages (ui_tv_settings.go).
		u.tvFullLink(p, i18n.T("全部设置", "All settings"))
		tvSection(p, i18n.T("关于", "About"))
		ui.Row().Style(s.MinHeight(64), s.Padding(10, 22), s.Gap(16), s.Align(s.Center)).Children(func() {
			ui.Text("Bowel").Style(s.FontSize(tvBody+1), s.FontWeight(700), tvInk(p, p.ink), s.Grow(1))
			ui.Text(func() string { return u.snap.Get().Version }).Style(s.FontSize(tvSmall+1), s.FontFeatures("tnum"), tvInk(p, p.mute), s.NoWrap(true))
		})
		u.tvUpdateRow(p)
	})
}

// tvVPNSays is the line under 设置's VPN: how the takeover stands, in
// 主页's word for it, and that it is the same switch; or why the VPN is
// not up.
func (u *UI) tvVPNSays(p *pal) string {
	st, t := u.phoneTakeoverState(p), u.snap.Get().Takeover
	if t.On && !st.moving && t.Tun.Status == "error" && t.Tun.Detail != "" {
		return st.word + " · " + t.Tun.Detail
	}
	return st.word + " · " + i18n.T("和主页的接管是同一个开关", "the same switch as the takeover on Home")
}

// Keep the remote on one button as the download progresses and when Android
// returns from the installer or its permission screen.
func (u *UI) tvUpdateRow(p *pal) {
	ui.Show(func() bool { return u.snap.Get().UpdateInfo.Can }, func() { u.tvUpdateActions(p) })
}

func (u *UI) tvUpdateActions(p *pal) {
	title := i18n.T("软件更新", "Software update")
	words := func() (detail, action string) {
		snap := u.snap.Get()
		if up := snap.Update; up != nil {
			switch up.Status {
			case updateAvailable:
				detail = fmt.Sprintf(i18n.T("新版本 %s", "Version %s"), up.Version)
				if pkg := updatePackage(up); pkg != "" {
					detail += " · " + pkg
				}
				return detail, i18n.T("去下载", "Download")
			case updateDownloading:
				return fmt.Sprintf(i18n.T("下载 %d%%", "Downloading %d%%"), up.Percent), i18n.T("取消", "Cancel")
			case updateFailed:
				return i18n.T("升级失败", "Update failed") + " · " + firstLine(up.Error), i18n.T("重试", "Retry")
			case updateAPKReady:
				detail = fmt.Sprintf(i18n.T("%s 已下载", "%s downloaded"), up.Version)
				if up.Error != "" {
					detail = up.Error
				}
				return detail, i18n.T("安装", "Install")
			}
		}
		if snap.UpdateInfo.Checking {
			return i18n.T("正在检查…", "Checking…"), ""
		}
		if snap.UpdateInfo.Latest {
			detail = fmt.Sprintf(i18n.T("已是最新版本 %s", "%s is the latest version"), snap.Version)
		}
		return detail, i18n.T("检查更新", "Check for updates")
	}
	detail := func() string { text, _ := words(); return text }
	action := func() string { _, text := words(); return text }
	u.tvRow("tv-set-update", p, title).Label(func() string { return title + " · " + action() }).OnClick(func() {
		if u.app == nil {
			return
		}
		snap := u.snap.Peek()
		if up := snap.Update; up != nil {
			switch up.Status {
			case updateAvailable, updateFailed:
				go u.app.startUpdate()
			case updateDownloading:
				u.app.cancelUpdate()
			case updateAPKReady:
				go u.app.confirmAPKUpdate()
			}
		} else if !snap.UpdateInfo.Checking {
			u.do(u.app.checkUpdateNow)
		}
	}).Children(func() {
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(2)).Children(func() {
			p.word(title).Style(s.FontSize(tvBody+1), s.FontWeight(700), tvInk(p, p.ink))
			ui.Show(func() bool { return detail() != "" }, func() {
				ui.Text(detail).Style(s.FontSize(tvSmall), tvInk(p, p.mute))
			})
		})
		ui.Text(action).Style(s.FontSize(tvSmall+1), s.FontWeight(600), tvInk(p, p.ink2), s.NoWrap(true), s.NoShrink(true))
	})
}

// tvSwitchRow is a setting that is on or off: the whole row turns it. Its
// words, whether it is on and whether it is being applied are followed.
func (u *UI) tvSwitchRow(p *pal, key, label string, sub func() string, on, busy func() bool, set func(bool) error) {
	b := u.tvRow(key, p, label).Role(ui.RoleSwitch).Checked(on).OnClick(func() {
		if u.app == nil || ui.Untrack(busy) {
			return
		}
		next := !ui.Untrack(on)
		u.do(func() error { return set(next) })
	})
	b.Children(func() {
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(2)).Children(func() {
			p.word(label).Style(s.FontSize(tvBody+1), s.FontWeight(700), tvInk(p, p.ink))
			tvShimmer(ui.Text(sub).Style(s.FontSize(tvSmall), tvInk(p, p.mute), s.SingleLine(true), s.Ellipsis("…")), busy)
		})
		ui.Text(func() string {
			if on() {
				return i18n.T("开", "On")
			}
			return i18n.T("关", "Off")
		}).Style(s.FontSize(tvSmall+1), s.FontWeight(700), tvInk(p, p.ink2), s.NoWrap(true), s.NoShrink(true))
		// Bowel's switch, as the phone's switch rows draw it.
		knob := ui.AnimateTo(func() float32 {
			if on() {
				return 1
			}
			return 0
		}, ui.Animation{Duration: 160 * time.Millisecond})
		tvSwitchFace(ui.Box().Key("knob").Style(s.Width(54), s.Height(32), s.NoShrink(true)).AccessHidden(true), p, knob.Get)
	})
}
