package main

// Download sources, in the expanded 模式 cell under 开发工具: where npm,
// pip, Go and Cargo get their packages, whether that answers, and one
// press to put it right when it does not. Each is a built-in service of a
// route group, so its official address follows that group; using a mirror
// instead is the tool's own setting, which bowel changes on the press.
// See internal/devtools/sources.go.

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/devtools"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// nested is what belongs to the row above it: set in, with a rule down
// its left side, so that a list inside a list still reads as one.
func nested(p *pal, content func()) {
	ui.Column().Style(style.Margin(2, 0, 10, 8), style.Padding(0, 0, 0, 16), style.BorderColor(p.hair), style.BorderWidth(0, 0, 0, 2)).Children(content)
}

// sourceRoute is the route group a source's official address goes by.
func (u *UI) sourceRoute(id string) (r routes.Route, ok bool) {
	s := u.shownSettings()
	all := routes.Build(s.Routing, s.Rules)
	for _, g := range all {
		for _, sv := range g.Services {
			if sv.Builtin && sv.ID == id {
				if !sv.Off {
					return g, true
				}
				// Switched off, its traffic falls to the default group.
				for _, d := range all {
					if d.ID == routes.Default {
						return d, true
					}
				}
			}
		}
	}
	return routes.Route{}, false
}

func (u *UI) sourceFix(src devtools.Source) (kind, mirror string) {
	r, _ := u.sourceRoute(src.ID)
	return src.Fix(r.Direct)
}

func sourcesDown(list []devtools.Source) []devtools.Source {
	var out []devtools.Source
	for _, s := range list {
		if s.Down() {
			out = append(out, s)
		}
	}
	return out
}

func msWord(p devtools.Probe, measured bool) string {
	switch {
	case !measured:
		return ""
	case !p.OK:
		return i18n.T("连不上", "No answer")
	}
	return fmt.Sprintf("%d ms", p.Ms)
}

// wayName is one way of reaching a source, as a row names it.
func (u *UI) wayName(src devtools.Source, mirror string) string {
	if mirror != "" {
		return devtools.MirrorHost(mirror)
	}
	r, ok := u.sourceRoute(src.ID)
	switch {
	case !ok:
		return i18n.T("官方源", "Official source")
	case r.Direct:
		return i18n.T("官方源 · 直接连接", "Official source · direct")
	}
	return fmt.Sprintf(i18n.T("官方源 · 走「%s」", "Official source · via %s"), routes.Title(r))
}

// fixWord is what the fix will do, for its tooltip.
func fixWord(kind, mirror string) string {
	switch kind {
	case devtools.FixMirror:
		return fmt.Sprintf(i18n.T("换成镜像 %s", "Switch to the mirror %s"), devtools.MirrorHost(mirror))
	case devtools.FixOfficial:
		return i18n.T("换回官方源", "Go back to the official source")
	case devtools.FixRoute:
		return i18n.T("让它重新走节点：恢复这个服务默认的路由组", "Send it through a node again: put its service back in its default route group")
	}
	return ""
}

// fixSource does what sourceFix found.
func (u *UI) fixSource(src devtools.Source) {
	kind, mirror := u.sourceFix(src)
	switch kind {
	case devtools.FixMirror, devtools.FixOfficial:
		u.do(func() error { return u.app.setSource(src.ID, mirror) })
	case devtools.FixRoute:
		u.changeRouting(func(st *settings.Settings) { st.Rules = st.Routing.RemoveService(st.Rules, src.ID) }, func() { u.app.probeSources() })
	}
}

func sourcesLine(down []devtools.Source) string {
	if len(down) == 1 {
		return fmt.Sprintf(i18n.T("%s 的下载源连不上", "%s can't reach its source"), down[0].Tool)
	}
	return fmt.Sprintf(i18n.T("%d 个下载源连不上", "%d download sources can't be reached"), len(down))
}

// sourcesSection is the section of the expanded 模式 cell: one sentence,
// the fix when one is needed, and a source to a row when asked for.
func (u *UI) sourcesSection(p *pal) {
	if !devtools.SourcesSupported() || onMobile {
		return
	}
	h := &u.hero
	list := func() []devtools.Source { return u.snap.Get().Sources }
	ui.Show(func() bool { return len(list()) > 0 }, func() {
		// A source can be changed in a terminal too: look again while shown.
		if u.app != nil {
			c := ui.Current()
			every(3*time.Second, func() {
				if c.Now().Sub(h.srcAt) < 3*time.Second {
					return
				}
				h.srcAt = c.Now()
				go func() {
					u.app.refreshSources()
					u.app.probeSourcesIfOlder(time.Minute)
				}()
			})
		}
		fixable := func() []devtools.Source {
			var out []devtools.Source
			for _, s := range sourcesDown(list()) {
				if kind, _ := u.sourceFix(s); kind != "" {
					out = append(out, s)
				}
			}
			return out
		}
		type head struct {
			line      string
			warn, fix bool
		}
		toggle := func() { h.srcList.Update(func(on bool) bool { return !on }) }
		ui.DynamicOn(func() head {
			all := list()
			if down := sourcesDown(all); len(down) > 0 {
				return head{sourcesLine(down), true, len(fixable()) > 0}
			}
			return head{fmt.Sprintf(i18n.T("%d 个下载源都通", "All %d download sources answer"), len(all)), false, false}
		}, func(hd head) {
			col := p.ink2
			if hd.warn {
				col = p.warn
			}
			secHead(p, i18n.T("依赖源", "Download sources"), hd.line, col, toggle, func() {
				if hd.fix {
					secLink(p, i18n.T("一键修复", "Fix")).OnClick(func() {
						for _, s := range ui.Untrack(fixable) {
							u.fixSource(s)
						}
					})
				}
				selectBtn(p, func() string {
					if h.srcList.Get() {
						return i18n.T("收起", "Hide")
					}
					return i18n.T("查看", "Show")
				}, ctlS, h.srcList.Get).OnClick(toggle)
			})
		})
		ui.Show(h.srcList.Get, func() {
			type row struct {
				src   devtools.Source
				first bool
			}
			rows := func() []row {
				var out []row
				for i, s := range list() {
					out = append(out, row{s, i == 0})
				}
				return out
			}
			rowsCard(p, func() {
				ui.For(rows, func(r row) string { return r.src.ID }, func(r row) { u.sourceRow(p, r.src, r.first) })
			})
		})
	})
}

// every runs fn now, then every d for as long as the component making it
// lasts.
func every(d time.Duration, fn func()) {
	c := ui.Current()
	var cancel func()
	var tick func()
	tick = func() {
		fn()
		cancel = c.After(d, tick)
	}
	tick()
	ui.OnCleanup(func() { cancel() })
}

// sourceRow is one tool, on the tools' columns: what it downloads from
// now and how that answers, the fix when it does not, and the other ways
// only when asked for. A row is made again when its source changes.
func (u *UI) sourceRow(p *pal, src devtools.Source, first bool) {
	h := &u.hero
	open := func() bool { return h.srcOpen.Get() == src.ID }
	busy := func() bool { return u.pending("source:" + src.ID) }
	now, measured := src.ProbeOf(src.Mirror)
	flip := func() {
		h.srcOpen.Update(func(id string) string {
			if id == src.ID {
				return ""
			}
			return src.ID
		})
	}
	ui.Column().Key(src.ID).Children(func() {
		// The way follows the route groups, which the settings change.
		ui.DynamicOn(func() string { return u.wayName(src, src.Mirror) }, func(way string) {
			if src.Mirror != "" {
				way = fmt.Sprintf(i18n.T("镜像 %s", "Mirror %s"), way)
			}
			gridRow(p, first, src.Tool, way, func() {
				ui.Show(busy, func() {
					shimmer(ui.Text(i18n.T("正在切换…", "Switching…")).Style(style.FontSize(textMeta), style.FontWeight(600), style.NoWrap(true)), true, p)
				}, func() {
					col := p.good
					if src.Down() {
						col = p.warn
					}
					ui.Text(msWord(now, measured)).Style(style.FontSize(textMeta), style.FontWeight(600), style.TextColor(col), style.NoWrap(true))
				})
			}, func() {
				ui.Show(func() bool { return !busy() }, func() {
					type fix struct{ kind, mirror string }
					ui.DynamicOn(func() fix { k, m := u.sourceFix(src); return fix{k, m} }, func(f fix) {
						if f.kind != "" {
							tb(p, i18n.T("修复", "Fix"), true).Tooltip(fixWord(f.kind, f.mirror)).OnClick(func() { u.fixSource(src) })
						}
					})
					ui.DynamicOn(open, func(open bool) {
						label := i18n.T("换源", "Change")
						if open {
							label = i18n.T("收起", "Hide")
						}
						tb(p, label, false).OnClick(flip)
					})
				})
			}, func() {
				ui.Show(open, func() {
					ui.Column().Style(style.Margin(6, 0, 0, 0)).Children(func() {
						for _, m := range append([]string{""}, src.Mirrors...) {
							u.sourceWay(p, src, m, busy)
						}
					})
				})
			}, flip)
		})
	})
}

// sourceWay is one way of reaching a source: pressing it uses it.
func (u *UI) sourceWay(p *pal, src devtools.Source, mirror string, busy func() bool) {
	key := mirror
	if key == "" {
		key = "official"
	}
	pr, measured := src.ProbeOf(mirror)
	ui.Row().Key(key).Style(style.Gap(12), style.MinHeight(36), style.Padding(4, 0), style.Align(style.Center), style.BorderColor(p.hair2), style.BorderWidth(1, 0, 0, 0)).Children(func() {
		name := []style.Attr{style.FontSize(textBody), style.TextColor(p.ink), style.SingleLine(true), style.Grow(1), style.Basis(0), style.MinWidth(0)}
		if mirror != "" {
			name = append(name, style.Font(actMono))
		}
		ui.Text(func() string { return u.wayName(src, mirror) }).Style(name...)
		if w := msWord(pr, measured); w != "" {
			col := p.mute
			if !pr.OK {
				col = p.signal
			}
			ui.Text(w).Style(style.FontSize(textMeta), style.TextColor(col), style.NoWrap(true))
		}
		if mirror == src.Mirror {
			ui.Text(i18n.T("使用中", "In use")).Style(style.FontSize(textMeta), style.FontWeight(600), style.TextColor(p.good), style.NoWrap(true), style.Padding(0, 11))
			return
		}
		ui.Show(func() bool { return !busy() }, func() {
			btn(p, i18n.T("用这个", "Use this")).OnClick(func() {
				u.do(func() error { return u.app.setSource(src.ID, mirror) })
			})
		})
	})
}
