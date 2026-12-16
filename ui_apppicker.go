package main

import (
	"image"
	"runtime"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
)

// appPicker is what the rule editor offers for a rule of kind 应用: the
// applications running now and those with connections, each a click away,
// so that no one has to know a program's name or wait for it in the Log.
// The rule editor (ui_rule_add.go) lists them.
type appPicker struct {
	apps  []appChoice
	at    time.Time // when apps was listed; zero: never
	busy  bool      // a listing is under way
	icons map[string]*ui.Bitmap
	tried map[string]bool // the iconKeys whose icon was looked for
}

// none says the list came back empty: no process list here and no
// connections, so there is nothing to pick.
func (pk *appPicker) none() bool { return !pk.at.IsZero() && len(pk.apps) == 0 }

// appsEvery is how old the list may get while the editor shows it.
const appsEvery = 5 * time.Second

// loadApps lists the applications again, off the window's thread, when the
// list is older than appsEvery and none is under way. Icons are read once
// an app. The first list shows before its icons are read: a phone has
// hundreds of apps.
func (u *UI) loadApps() {
	pk := &u.routes.picker
	if u.app == nil || u.win == nil || pk.busy || !pk.at.IsZero() && time.Since(pk.at) < appsEvery {
		return
	}
	pk.busy = true
	tried := make(map[string]bool, len(pk.tried))
	for b := range pk.tried {
		tried[b] = true
	}
	go func() {
		apps := u.app.runningApps()
		if len(tried) == 0 {
			u.win.Update(func() {
				pk.apps, pk.at = apps, time.Now()
				u.routes.appsListed.Set(u.routes.appsListed.Peek() + 1)
			})
		}
		icons := appIcons(apps, tried)
		u.win.Update(func() { u.appsListed(apps, tried, icons) })
	}()
}

// appIcons reads the icons of those of apps whose key is not in tried yet,
// by their iconKey, and puts the keys there.
func appIcons(apps []appChoice, tried map[string]bool) map[string]image.Image {
	icons := map[string]image.Image{}
	for _, a := range apps {
		k := a.iconKey()
		if k == "" || tried[k] {
			continue
		}
		tried[k] = true
		if img := a.icon(); img != nil {
			icons[k] = img
		}
	}
	return icons
}

// appsListed takes a listing loadApps asked for. Main thread.
func (u *UI) appsListed(apps []appChoice, tried map[string]bool, icons map[string]image.Image) {
	pk := &u.routes.picker
	pk.apps, pk.at, pk.busy, pk.tried = apps, time.Now(), false, tried
	if pk.icons == nil {
		pk.icons = map[string]*ui.Bitmap{}
	}
	for b, img := range icons {
		pk.icons[b] = ui.NewBitmap(img)
	}
	u.routes.appsListed.Set(u.routes.appsListed.Peek() + 1)
}

// pickable are the applications shown for what is typed: those whose name
// has it, or all of them when it is the name of one already, so that a
// choice made can be changed.
func pickable(apps []appChoice, typed string) []appChoice {
	q := strings.ToLower(strings.TrimSpace(typed))
	if q == "" || slices.ContainsFunc(apps, func(a appChoice) bool { return a.Label == "" && strings.ToLower(a.Name) == q }) {
		return apps
	}
	var out []appChoice
	for _, a := range apps {
		if strings.Contains(strings.ToLower(a.Name), q) || strings.Contains(strings.ToLower(a.Label), q) {
			out = append(out, a)
		}
	}
	return out
}

// appNoteView says, under a new rule for app, what the rule does that the
// name does not (routes.AppNote). For an app whose pages the WebKit process
// loads it offers that process in its place, one click away. It is made
// for one app: its caller makes it again for another.
func (u *UI) appNoteView(p *pal, app string) {
	note := routes.AppNote(app)
	if note == "" {
		return
	}
	ui.Row().Key("app-note").Style(s.Gap(10), s.Align(s.Center), s.Padding(7, 10), s.Radius(p.r(radiusBox)), s.Background(p.hair2)).Children(func() {
		ui.Text(note).Style(s.FontSize(textMeta), s.TextColor(p.ink), s.Grow(1), s.Basis(0), s.MinWidth(0))
		if routes.UsesWebKit(app) {
			btn(p, i18n.T("改用 WebKit 网络进程", "Use the WebKit process")).Key("use-webkit").OnClick(func() { u.useWebKit(app) })
		}
	})
}

// useWebKit puts the WebKit process in app's place among the apps picked
// for new rules, and in the new rule.
func (u *UI) useWebKit(app string) {
	st := &u.routes
	if apps := st.apps.Peek(); slices.Contains(apps, app) {
		i := slices.Index(apps, app)
		st.apps.Set(slices.Compact(slices.Replace(slices.Clone(apps), i, i+1, routes.WebKitProcess)))
	}
	st.rule.Set(routes.WebKitProcess)
	st.ruleErr.Set("")
	st.conflict.Set(nil)
}

// displayApp is an application's name as a person knows it: a macOS
// bundle without ".app". The rule keeps the whole name.
func displayApp(name string) string {
	if runtime.GOOS == "darwin" && len(name) > 4 && strings.EqualFold(name[len(name)-4:], ".app") {
		return name[:len(name)-4]
	}
	return name
}
