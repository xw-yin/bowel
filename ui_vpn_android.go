package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oboo/moho/internal/droidvpn"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// 设置 › 后台与 VPN, on Android: what the Flutter app's settings had for the
// phone itself (后台保活, 不走 Bowel 的 App, 开机后恢复 VPN, 在最近任务中
// 隐藏). The file's name sorts after ui_settings.go and ui_phone_settings.go,
// whose inits make the lists this one adds to.

// The phone's side, set on Android (app_android_system.go); nil elsewhere.
var (
	androidKeepAlive func() droidvpn.KeepAlive
	androidOpen      func(screen string) bool
)

const androidSection = "android"

func init() {
	if !onAndroid {
		return
	}
	settingsSections = append(settingsSections, settingsSection{androidSection, "后台与 VPN", "Background & VPN",
		icon(`<rect x="7" y="2" width="10" height="20" rx="2"/><path d="M11 18h2"/><path d="M10 7.5 12 6l2 1.5v2.2c0 1.4-.9 2.6-2 3-1.1-.4-2-1.6-2-3z"/>`),
		(*UI).androidSettings})
	for i := range settingsGroups {
		if settingsGroups[i].zh == "常用" {
			settingsGroups[i].ids = append(slices.Clone(settingsGroups[i].ids), androidSection)
		}
	}
	phonePage("/settings/vpn-apps", func(u *UI, p *pal, r *ui.Route) {
		r.Title(i18n.T("不走 Bowel 的 App", "Apps that skip Bowel"))
		u.vpnAppsPage(p)
	})
}

// droidState is what the section reads from the phone, read again now and
// then: the system's answers change while the app is away in its screens.
var droidState struct {
	keep   droidvpn.KeepAlive
	keptAt time.Time
	apps   []droidvpn.App
	appsAt time.Time
}

func droidKeep() droidvpn.KeepAlive {
	if androidKeepAlive != nil && time.Since(droidState.keptAt) > 2*time.Second {
		droidState.keep, droidState.keptAt = androidKeepAlive(), time.Now()
	}
	return droidState.keep
}

func droidAppList() []droidvpn.App {
	if androidApps != nil && time.Since(droidState.appsAt) > 30*time.Second {
		droidState.apps, droidState.appsAt = androidApps(), time.Now()
	}
	return droidState.apps
}

// droidKeepSignal is what droidKeep says, read again every two seconds
// while the component making it is up.
func droidKeepSignal() *ui.Signal[droidvpn.KeepAlive] {
	c := ui.Current()
	keep := ui.NewSignal(droidKeep())
	stop := func() {}
	var again func()
	again = func() {
		keep.Set(droidKeep())
		stop = c.After(2*time.Second, again)
	}
	stop = c.After(2*time.Second, again)
	ui.OnCleanup(func() { stop() })
	return keep
}

// androidSettings is the section's body. Its rows follow what the phone
// says (droidKeepSignal) and the settings.
func (u *UI) androidSettings(p *pal, _ settings.Settings) {
	keep := droidKeepSignal()
	pickOpen := ui.NewSignal(false)
	open := func(key, screen string) {
		u.provBtn(p, i18n.T("去设置", "Open"), false).Key(key).OnClick(func() {
			if androidOpen != nil {
				androidOpen(screen)
			}
			droidState.keptAt = time.Time{}
		})
	}

	sectionNote(p, i18n.T("有的手机会在后台停掉 App，VPN 也就断了。下面几项让 Bowel 留在后台。",
		"Some phones stop apps in the background, and the VPN with them. These keep Bowel running."))
	optGroup(p, "", func() {
		// What the phone says, made anew as it changes, which is seldom.
		ui.DynamicOn(keep.Get, func(k droidvpn.KeepAlive) {
			batt := i18n.T("还在省电限制里：后台可能被停掉", "Battery optimization applies: it may be stopped in the background")
			if k.BatteryExempt {
				batt = i18n.T("已不受省电限制", "Not optimized")
			}
			optRow(p, i18n.T("不受省电限制", "Unrestricted battery use"), batt, func() {
				if !k.BatteryExempt {
					open("battery", "battery")
				}
			})
			if k.Autostart {
				optRow(p, i18n.T("允许后台启动", "Allow starting in the background"),
					i18n.T("在手机管家里允许 Bowel 自启动和后台运行", "Let Bowel start and run in the background in the phone's manager"), func() { open("autostart", "autostart") })
			}
			always := i18n.T("在系统的 VPN 设置里打开 Bowel 的「始终开启的 VPN」，断了系统会把它拉起", "Turn on Bowel's Always-on VPN in the system's VPN settings: the system brings it back")
			if k.AlwaysOn {
				always = i18n.T("已是始终开启的 VPN", "Bowel is the always-on VPN")
			}
			optRow(p, i18n.T("始终开启的 VPN", "Always-on VPN"), always, func() { open("vpn", "vpn") })
		})
		bootOn := func() bool { return !u.shownSettings().NoBootStart }
		hidden := func() bool { return u.shownSettings().HideFromRecents }
		u.optSwitch(p, "bootvpn", i18n.T("开机后恢复 VPN", "Restore the VPN after a restart"),
			i18n.T("关机前开着，开机后自动连上", "On before the phone turned off: on again after it starts"), bootOn,
			func(s *settings.Settings, on bool) { s.NoBootStart = !on })
		u.optSwitch(p, "recents", i18n.T("在最近任务中隐藏", "Hide from recent apps"),
			i18n.T("切换 App 时看不到 Bowel", "Bowel doesn't show when switching apps"), hidden,
			func(s *settings.Settings, on bool) { s.HideFromRecents = on })
	})

	optGroup(p, "", func() {
		desc := i18n.T("这些 App 的流量不经过 Bowel 的 VPN，直接上网", "These apps go online directly, outside Bowel's VPN")
		optRow(p, i18n.T("不走 Bowel 的 App", "Apps that skip Bowel"), desc, func() {
			ui.Text(func() string {
				if n := len(u.shownSettings().VPNExcluded); n > 0 {
					return strconv.Itoa(n)
				}
				return i18n.T("没有", "None")
			}).Style(style.FontSize(textRow), style.TextColor(p.mute))
			u.provBtn(p, i18n.T("选择", "Choose"), false).Key("choose").OnClick(func() {
				droidState.appsAt = time.Time{}
				if ui.Untrack(onPhone) {
					u.phonePush("/settings/vpn-apps")
				} else {
					pickOpen.Set(!pickOpen.Peek())
				}
			})
		})
		// As wide as a tablet, the list opens in place.
		ui.Show(func() bool { return pickOpen.Get() && !onPhone() }, func() {
			ui.Column().Style(style.Height(360)).Children(func() { u.vpnAppsPage(p) })
		})
	})
}

// vpnAppsPage is the list of the phone's apps to leave out of the VPN: the
// ones left out first, then by name, with a search over names and packages.
// The apps are read as it is made.
func (u *UI) vpnAppsPage(p *pal) {
	apps := droidAppList()
	query := ui.NewSignal("")
	excluded := func() []string { return u.shownSettings().VPNExcluded }
	list := func() []droidvpn.App {
		ex := excluded()
		out := map[string]bool{}
		for _, pkg := range ex {
			out[pkg] = true
		}
		words := strings.Fields(strings.ToLower(query.Get()))
		var list []droidvpn.App
		for _, a := range apps {
			hay := strings.ToLower(a.Name + " " + a.Package)
			if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(hay, w) }) {
				list = append(list, a)
			}
		}
		// Left out but not on the launcher (or not visible): still listed,
		// to be put back.
		for _, pkg := range ex {
			if !slices.ContainsFunc(apps, func(a droidvpn.App) bool { return a.Package == pkg }) && len(words) == 0 {
				list = append(list, droidvpn.App{Package: pkg, Name: pkg})
			}
		}
		slices.SortStableFunc(list, func(a, b droidvpn.App) int {
			if out[a.Package] != out[b.Package] {
				if out[a.Package] {
					return -1
				}
				return 1
			}
			return 0
		})
		return list
	}
	set := func(a droidvpn.App, on bool) {
		pkg := a.Package
		u.setOpt(func(s *settings.Settings) {
			s.VPNExcluded = slices.DeleteFunc(slices.Clone(s.VPNExcluded), func(p string) bool { return p == pkg })
			if on {
				s.VPNExcluded = append(s.VPNExcluded, pkg)
			}
		})
		// Its rule sees none of its traffic once it skips Bowel (vpn_rules.go).
		if route, ok := appRuleRoute(ui.Untrack(u.shownSettings).Rules, pkg); ok && on {
			u.toast(fmt.Sprintf(i18n.T("%s 有一条走「%s」的规则。重新连接 VPN 后它不经过 Bowel，这条规则不再生效。", "%s has a rule to %s. Once the VPN reconnects it skips Bowel and that rule stops matching."), a.Name, u.routeName(route)))
		}
	}
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.paper)).Children(func() {
		ui.Row().Style(style.NoShrink(true), style.Padding(space1, phoneX)).Children(func() {
			ui.SearchField(query).
				Placeholder(i18n.T("搜索 App", "Search apps")).Key("vpn-find").Style(style.Height(phoneTap), style.FontSize(phoneTextBody), style.Grow(1), style.Basis(0), style.MinWidth(0)).Label(i18n.T("搜索 App", "Search apps"))
		})
		ui.Text(i18n.T("改动在下次连上 VPN 时生效；开着时会马上重连。", "Changes apply when the VPN connects; while it is on, it reconnects now.")).
			Style(style.FontSize(textBody), style.TextColor(p.mute), style.Padding(0, phoneX, space2, phoneX))
		u.vpnAppsCopyPaste(p, excluded, apps)
		ui.ScrollView().Key("vpn-apps").Style(style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
			if len(apps) == 0 {
				ui.Text(i18n.T("没有读到这台手机上的 App", "No apps could be read on this phone")).Style(style.FontSize(textRow), style.TextColor(p.mute), style.Padding(space4, phoneX))
			}
			ui.For(list, func(a droidvpn.App) string { return a.Package }, func(a droidvpn.App) {
				pkg := a.Package
				on := func() bool { return slices.Contains(excluded(), pkg) }
				ui.Column().Children(func() {
					ui.Show(func() bool { l := list(); return len(l) > 0 && l[0].Package != pkg }, func() { phoneRule(p) })
					phoneRow(p).Style(style.Width(style.Fill)).Role(ui.RoleCheckBox).Checked(on).Label(a.Name).OnClick(func() { set(a, !ui.Untrack(on)) }).Children(func() {
						ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
							ui.Text(a.Name).Style(style.FontSize(phoneTextRow), style.TextColor(p.ink), style.MaxLines(1))
							if a.Name != a.Package {
								ui.Text(a.Package).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.MaxLines(1))
							}
						})
						phoneFilterMark(p, on, false, func() style.Color { return p.ink }) // the box the activity filter's rows have
					})
				})
			})
		})
	})
}

// vpnAppsCopyPaste is the list as text, as the Flutter app had it: copied
// to the clipboard, and pasted to add to the apps left out or to take their
// place (vpn_packages.go has the text's form). had is the apps left out,
// followed.
func (u *UI) vpnAppsCopyPaste(p *pal, had func() []string, apps []droidvpn.App) {
	c := ui.Current()
	ask := phoneSheetOpen("vpn-import")
	// pasted is the packages the last import read, while it asks add or
	// replace.
	pasted := ui.NewSignalFunc([]string(nil), nil)
	set := func(next []string) {
		u.setOpt(func(s *settings.Settings) { s.VPNExcluded = next })
	}
	installed := make([]string, len(apps))
	for i, a := range apps {
		installed[i] = a.Package
	}
	ui.Text(i18n.T("导入导出的是不走 Bowel 的包名，每行一个；别的客户端\"只代理选中 App\"的列表，在这里意思正好相反。",
		"Import and export carry the package names that skip Bowel, one per line; another client's list of apps to proxy means the opposite here.")).
		Style(style.FontSize(textBody), style.TextColor(p.mute), style.Padding(0, phoneX, space2, phoneX))
	ui.Row().Style(style.NoShrink(true), style.Gap(space2), style.Padding(0, phoneX, space2, phoneX)).Children(func() {
		u.provBtn(p, i18n.T("从剪贴板导入", "Import"), false).Key("vpn-import").OnClick(func() {
			// Read on the tap only: Android tells the person each time an
			// app reads the clipboard.
			text := c.Clipboard().Text()
			got := parsePackages(text)
			before := ui.Untrack(had)
			pasted.Set(got)
			switch {
			case len(got) == 0 && strings.TrimSpace(text) == "":
				u.toast(i18n.T("剪贴板是空的", "The clipboard is empty"))
			case len(got) == 0:
				u.toast(i18n.T("剪贴板里没有包名", "No package names on the clipboard"))
			case importAsks(before, got):
				ask.Set(true)
			default:
				set(importExcluded(before, got, false))
				u.toast(importedText(got, installed))
			}
		})
		u.provBtn(p, i18n.T("导出到剪贴板", "Export"), false).Key("vpn-export").OnClick(func() {
			now := ui.Untrack(had)
			if len(now) == 0 {
				u.toast(i18n.T("还没有不走 Bowel 的 App", "No apps skip Bowel yet"))
				return
			}
			c.Clipboard().SetText(packagesText(now))
			u.toast(fmt.Sprintf(i18n.T("已复制 %d 个包名", "Copied %d package names"), len(now)))
		})
	})
	take := func(replace bool) {
		got := pasted.Peek()
		set(importExcluded(ui.Untrack(had), got, replace))
		u.toast(importedText(got, installed))
	}
	// Its title says how many were read: made anew for each import.
	ui.DynamicOn(func() int { return len(pasted.Get()) }, func(n int) {
		phoneActions(p, ask, fmt.Sprintf(i18n.T("导入 %d 个不走 Bowel 的 App", "Import %d apps that skip Bowel"), n), "", func() []phoneAction {
			now := len(had())
			return []phoneAction{
				{label: i18n.T("加到现有的里", "Add to the current ones"), sub: fmt.Sprintf(i18n.T("现在有 %d 个", "%d now"), now), run: func() { take(false) }},
				{label: i18n.T("替换现有的", "Replace the current ones"), sub: fmt.Sprintf(i18n.T("现有的 %d 个会恢复走 Bowel", "The %d now will go through Bowel again"), now), run: func() { take(true) }},
			}
		})
	})
}
