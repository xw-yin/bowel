package main

// Adding rules to a service: one field, the kind a label at its start,
// chosen there, then what the rule matches; for 应用, a dropdown of the
// applications, several picked at once.

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
)

// kindLabel is the kind of a new rule as the label at the start of its
// field: its mark and name, and a chevron, opening the kinds. changed runs
// after a choice that changes it.
func kindLabel(p *pal, kind *ui.Signal[string], changed func()) ui.Element {
	return kindPicker(p, kind, true, changed)
}

// appsField is the field of a rule of kind 应用: the applications picked,
// in a trigger that opens the running ones to pick from, with a box to
// look for one or to type a name that isn't running. box is the field.
func (u *UI) appsField(p *pal, box ui.Element) {
	st := &u.routes
	u.loadApps()
	tr := ui.ButtonBase().Key("apps-pick").Style(style.Direction(style.Horizontal), style.Gap(6), style.Align(style.Center), style.Padding(0, 9), style.Grow(1), style.Basis(0), style.MinWidth(0)).
		Label(i18n.T("选择应用", "Choose apps"))
	// The field reads as focused while its dropdown is open.
	box.Style(style.When(st.appsOpen, style.BorderColor(p.accentLine)))
	tr.OnClick(func() { st.appsOpen.Set(!st.appsOpen.Peek()) }).Children(func() {
		ui.DynamicOn(func() string { return strings.Join(st.apps.Get(), "\x00") }, func(string) {
			apps := st.apps.Peek()
			if len(apps) == 0 {
				ui.Text(i18n.T("选择应用…", "Choose apps…")).Style(style.FontSize(textBody), style.TextColor(p.faint), style.SingleLine(true), style.Grow(1), style.Basis(0), style.MinWidth(0))
				return
			}
			ui.Row().Style(style.Gap(4), style.Align(style.Center), style.Grow(1), style.Basis(0), style.MinWidth(0), style.Overflow(style.Clip)).Children(func() {
				for _, a := range apps {
					u.appTag(p, a)
				}
			})
		})
		chevron(p.mute, st.appsOpen.Get)
	})
	trSize := tr.Size()
	ui.PopoverBase(tr, st.appsOpen, func(panel ui.Element) {
		popFrame(panel, p)
		panel.Key("apps-pop").Style(style.Margin(4, 0, 0, 0), style.Padding(6), style.Width(func() float32 { return max(260, trSize.Get().Width) }), style.Gap(4))
		panel.Children(func() { u.appsPanel(p) })
	})
}

// appsPanel is the dropdown of the applications: a box narrowing them, or
// naming one not running, then those with connections and the others
// running, each picked or not with a press. The running apps are the
// picker's as the dropdown opens (u.routes.picker, a plain field).
func (u *UI) appsPanel(p *pal) {
	st := &u.routes
	pk := &st.picker
	clear := func() {
		st.ruleErr.Set("")
		st.conflict.Set(nil)
		st.added.Set("")
	}
	in := ui.TextInput(st.rule).
		Placeholder(i18n.T("搜索，或写应用、进程的名字", "Search, or type an app's or a program's name")).
		OnSubmit(func() { // a name as typed, picked
			if q := strings.TrimSpace(st.rule.Peek()); q != "" {
				st.apps.Set(toggled(st.apps.Peek(), q))
				st.rule.Set("")
			}
		}).
		OnChange(clear)
	el := in.Key("rule").Ref(&st.ruleEl).Label(i18n.T("新规则", "New rule"))
	if focusUnasked() {
		el.AutoFocus()
	}
	ctlField(el, p, ctlM).Style(style.Font(actMono))
	// Made anew as what is typed or picked changes, or a listing comes
	// back; the box above stays.
	key := func() string {
		return st.rule.Get() + "\x00" + strings.Join(st.apps.Get(), "\x01") + "\x00" + strconv.Itoa(st.appsListed.Get())
	}
	ui.Row().Style(style.Gap(6), style.Padding(2, 0)).Children(func() {
		btn(p, i18n.T("从目录添加…", "Add from folder…")).Key("apps-folder").OnClick(func() { u.addAppsFromFolder() })
		ui.Text(i18n.T("递归扫描可执行文件，已添加的会跳过", "Recursively scans executables; existing rules are skipped")).Style(style.FontSize(textLabel), style.TextColor(p.faint), style.Grow(1), style.MinWidth(0))
	})
	ui.ScrollView().Key("apps").Style(style.MaxHeight(260), style.Gap(1)).Children(func() {
		ui.DynamicOn(key, func(string) {
			q := strings.TrimSpace(st.rule.Peek())
			picked := st.apps.Peek()
			shown := pickable(pk.apps, q)
			all := u.builtNow()
			// What is picked but isn't running: named, or no longer there.
			for _, a := range picked {
				if !slices.ContainsFunc(pk.apps, func(o appChoice) bool { return strings.EqualFold(o.Name, a) }) {
					u.appOption(p, appChoice{Name: a}, all)
				}
			}
			if q != "" && !slices.ContainsFunc(pk.apps, func(o appChoice) bool { return strings.EqualFold(o.Name, q) }) &&
				!slices.ContainsFunc(picked, func(a string) bool { return strings.EqualFold(a, q) }) {
				o := ui.ButtonBase().Key("use-typed").Style(style.Direction(style.Horizontal), style.Gap(8), style.Align(style.Center), style.Padding(6, 8), style.Radius(p.r(radiusInner)), style.Hover(style.Background(p.hover))).
					Label(fmt.Sprintf(i18n.T("使用「%s」", "Use “%s”"), q))
				o.OnClick(func() {
					st.apps.Set(toggled(st.apps.Peek(), q))
					st.rule.Set("")
				}).Children(func() {
					ui.Text("＋").Style(style.FontSize(textBody), style.TextColor(p.mute), style.Width(18), style.NoShrink(true))
					ui.Textf(i18n.T("使用「%s」", "Use “%s”"), q).Style(style.FontSize(textBody), style.TextColor(p.ink), style.SingleLine(true), style.MinWidth(0))
				})
			}
			switch {
			case pk.at.IsZero() && pk.busy:
				ui.Text(i18n.T("正在列出运行中的应用…", "Listing the running apps…")).Style(style.FontSize(textMeta), style.TextColor(p.faint), style.Padding(6, 8))
				return
			case len(shown) == 0 && q != "" && len(pk.apps) > 0:
				ui.Textf(i18n.T("没有名字含「%s」的应用在运行，可以照样添加。", "No running app has “%s” in its name; it can be added all the same."), q).
					Style(style.FontSize(textMeta), style.TextColor(p.faint), style.Padding(6, 8))
				return
			}
			i := slices.IndexFunc(shown, func(a appChoice) bool { return a.Conns == 0 })
			if i < 0 {
				i = len(shown)
			}
			section := func(title string, apps []appChoice) {
				if len(apps) == 0 {
					return
				}
				ui.Text(title).Style(style.FontSize(textLabel), style.FontWeight(600), style.TextColor(p.mute), style.Padding(6, 8, 2, 8))
				for _, a := range apps {
					u.appOption(p, a, all)
				}
			}
			section(i18n.T("有连接的应用", "Apps with connections"), shown[:i])
			section(i18n.T("正在运行的应用", "Running apps"), shown[i:])
		})
	})
}

// appOption is an application in the dropdown: a check while picked, its
// icon, its name, and how many connections it has. Its list is made anew
// as the apps picked change.
func (u *UI) appOption(p *pal, a appChoice, all []routes.Route) {
	st := &u.routes
	on := slices.ContainsFunc(st.apps.Peek(), func(x string) bool { return strings.EqualFold(x, a.Name) })
	label := a.Name
	if a.Label != "" {
		label = a.Label + " · " + a.Name
	}
	if a.Conns > 0 {
		label = fmt.Sprintf(i18n.T("%s，%d 个连接", "%s, %d connections"), label, a.Conns)
	}
	o := ui.ButtonBase().Key("app:"+strings.ToLower(a.Name)).Style(style.Direction(style.Horizontal), style.Gap(8), style.Align(style.Center), style.Padding(5, 8), style.Radius(p.r(radiusInner)), style.Hover(style.Background(p.hover))).
		Label(label).Role(ui.RoleCheckBox).Checked(on)
	// An app that skips Bowel takes no rule: picking it says why.
	skips := appSkipsBowel(routes.UserRule{Kind: routes.KindApp, Value: a.Name}, excludedApps(u.settingsNow()))
	// Tell the user when this app already has a rule, and which group it is in.
	addedBadge := ""
	if r, err := routes.ParseRule(routes.KindApp, a.Name, ""); err == nil {
		if from, ok := routes.FindRule(all, r.Mihomo()); ok {
			if from.ID == st.svc.Peek() {
				addedBadge = i18n.T("已添加", "Added")
			} else if g, ok := groupOf(all, from.Group); ok {
				addedBadge = fmt.Sprintf(i18n.T("已在「%s」", "In %s"), routes.Title(g))
			} else {
				addedBadge = i18n.T("已添加", "Added")
			}
		}
	}
	o.OnClick(func() {
		apps := slices.DeleteFunc(slices.Clone(st.apps.Peek()), func(x string) bool { return strings.EqualFold(x, a.Name) })
		st.ruleErr.Set("")
		st.conflict.Set(nil)
		st.added.Set("")
		switch {
		case skips && !on:
			st.ruleErr.Set(skipsBowelErr(a.Name).Error())
		case !on:
			apps = append(apps, a.Name)
		}
		st.apps.Set(apps)
	}).Children(func() {
		ui.Box().Style(style.Width(16), style.Height(16), style.NoShrink(true), style.Radius(p.r(radiusTag)), style.BorderWidth(1), style.BorderColor(p.hair), style.Justify(style.Center), style.Align(style.Center)).AccessHidden(true).Children(func() {
			if on {
				ui.Text("✓").Style(style.FontSize(textLabel), style.FontWeight(600), style.TextColor(p.ink))
			}
		})
		u.appIcon(p, a, 18)
		col := p.ink
		if skips || addedBadge != "" {
			col = p.mute
		}
		if a.Label != "" {
			ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				ui.Text(a.Label).Style(style.FontSize(textBody), style.FontWeight(500), style.TextColor(col), style.SingleLine(true))
				if a.Label != a.Name {
					ui.Text(a.Name).Style(style.FontSize(textLabel), style.TextColor(p.mute), style.SingleLine(true))
				}
			})
		} else {
			ui.Text(displayApp(a.Name)).Style(style.FontSize(textBody), style.FontWeight(500), style.TextColor(col), style.SingleLine(true), style.Grow(1), style.Basis(0), style.MinWidth(0))
		}
		if skips {
			ui.Text(i18n.T("不走 Bowel", "skips Bowel")).Style(style.FontSize(textLabel), style.TextColor(p.mute), style.NoWrap(true), style.NoShrink(true))
		} else if addedBadge != "" {
			ui.Text(addedBadge).Style(style.FontSize(textLabel), style.TextColor(p.mute), style.NoWrap(true), style.NoShrink(true))
		}
		if a.Conns > 0 {
			ui.Textf(i18n.T("%d 个连接", "%d conns"), a.Conns).Style(style.FontSize(textLabel), style.TextColor(p.mute), style.NoWrap(true), style.NoShrink(true))
		}
	})
}

// appTag is an application picked, in the field: its icon and name.
func (u *UI) appTag(p *pal, name string) {
	a := appChoice{Name: name}
	if i := slices.IndexFunc(u.routes.picker.apps, func(o appChoice) bool { return strings.EqualFold(o.Name, name) }); i >= 0 {
		a = u.routes.picker.apps[i]
	}
	ui.Row().Key("tag:"+strings.ToLower(name)).Style(style.Gap(4), style.Align(style.Center), style.Padding(1, 7, 1, 3), style.Radius(p.r(radiusPill)), style.Background(p.hair2), style.NoShrink(true)).Children(func() {
		u.appIcon(p, a, 15)
		ui.Text(cmp.Or(a.Label, displayApp(name))).Style(style.FontSize(textMeta), style.FontWeight(500), style.TextColor(p.ink), style.NoWrap(true))
	})
}

// appIcon is an application's icon, or its initial in a square: as the
// picker has it when the icon is made.
func (u *UI) appIcon(p *pal, a appChoice, size float32) {
	if bmp := u.routes.picker.icons[a.iconKey()]; bmp != nil {
		ui.Image(bmp).Style(style.Width(size), style.Height(size), style.NoShrink(true)).AccessHidden(true)
		return
	}
	r, _ := utf8.DecodeRuneInString(cmp.Or(a.Label, strings.TrimSuffix(a.Name, ".app")))
	ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(p.r(radiusTag)), style.Background(p.hair2), style.Justify(style.Center), style.Align(style.Center)).
		AccessHidden(true).Children(func() {
		ui.Text(strings.ToUpper(string(r))).Style(style.FontSize(size*.55), style.FontWeight(600), style.TextColor(p.ink2))
	})
}

// addApps adds a rule of kind 应用 to service s for each application
// picked. One a rule of another service has already is offered to be
// moved here (the first of them); one this service has is left as it is.
func (u *UI) addApps(s routes.Service) {
	st := &u.routes
	all := u.builtNow()
	st.ruleErr.Set("")
	st.conflict.Set(nil)
	var keep []string
	// Last first: each new rule goes to the top, so that they list in the
	// order they were picked.
	for _, a := range slices.Backward(st.apps.Peek()) {
		r, err := routes.ParseRule(routes.KindApp, a, s.Group)
		if err == nil && appSkipsBowel(r, excludedApps(u.settingsNow())) {
			err = skipsBowelErr(a) // vpn_rules.go
		}
		if err != nil {
			st.ruleErr.Set(fmt.Sprintf("%s：%v", a, err))
			keep = append(keep, a)
			continue
		}
		if !s.Mine {
			r.Service = s.ID
		}
		if from, ok := routes.FindRule(all, r.Mihomo()); ok {
			if from.ID != s.ID && st.conflict.Peek() == nil {
				st.conflict.Set(&ruleConflict{r, from})
			}
			continue
		}
		u.setRule(r, false)
		st.added.Set(routes.ShadowKey(s.ID, r.Mihomo()))
	}
	slices.Reverse(keep)
	st.apps.Set(keep)
	st.rule.Set("")
	st.appsOpen.Set(false)
}

// addAppsFromFolder lets a person add every executable below one folder to the
// current app-rule draft. Existing selections remain and duplicate names drop.
func (u *UI) addAppsFromFolder() {
	if u.win == nil {
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: u.win, Title: i18n.T("选择应用目录", "Choose an applications folder"),
			ButtonLabel: i18n.T("选择", "Choose"), Directory: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		apps, err := appsInDirectory(paths[0])
		if err != nil {
			u.win.Update(func() { u.routes.ruleErr.Set(err.Error()) })
			return
		}
		u.win.Update(func() {
			st := &u.routes
			picked := slices.Clone(st.apps.Peek())
			for _, app := range apps {
				if !slices.ContainsFunc(picked, func(x string) bool { return strings.EqualFold(x, app) }) {
					picked = append(picked, app)
				}
			}
			st.apps.Set(picked)
			st.ruleErr.Set("")
		})
	}()
}
