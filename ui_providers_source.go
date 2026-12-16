package main

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// provSourceOpen opens 修改订阅链接 for subscription id, with the link it
// uses now to edit.
func (u *UI) provSourceOpen(id string) {
	pr := &u.prov
	pr.srcID = id
	text, _ := u.provShareText(id)
	pr.srcText.Set(text)
	pr.srcErr.Set("")
	pr.srcBusy.Set(false)
	pr.srcOpen.Set(true)
}

// provSourceDialog is 修改订阅链接: the link, to edit, and what stays. The
// new link is downloaded and checked before it replaces the old one; one
// that won't do says why here, and the old one goes on being used.
func (u *UI) provSourceDialog(p *pal) {
	pr := &u.prov
	u.provClosesGone(pr.srcOpen, &pr.srcID)
	ui.Watch(pr.srcOpen.Get, func(open, _ bool) {
		if !open {
			pr.srcText.Set("") // the link is a secret: keep it no longer
		}
	})
	save := func() {
		id, src := pr.srcID, strings.TrimSpace(pr.srcText.Peek())
		if src == "" || pr.srcBusy.Peek() {
			return
		}
		done := func(err error) {
			pr.srcBusy.Set(false)
			if err != nil {
				pr.srcErr.Set(err.Error())
				return
			}
			pr.srcOpen.Set(false)
			u.toasts.Update(func(m []string) []string {
				return append(m, i18n.T("已改用新的订阅链接", "Now using the new link"))
			})
		}
		pr.srcErr.Set("")
		if pr.setSource != nil {
			done(pr.setSource(id, src))
			return
		}
		if u.app == nil {
			return
		}
		pr.srcBusy.Set(true)
		go func() {
			err := u.app.setProviderSource(bg(), id, src)
			if u.win != nil {
				u.win.Update(func() { done(err) })
			}
		}()
	}
	ui.Dialog(pr.srcOpen, func(panel ui.Element) {
		panel.Key("source")
		pv := provByID(u.snap.Peek().Providers, pr.srcID)
		dialogBox(panel, p, 440, func() {
			dialogTitle(p, i18n.T("修改订阅链接", "Change link"))
			ui.Text(pv.Name).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.MaxLines(1))
			ctlField(ui.TextInput(pr.srcText).Placeholder("https://…").OnSubmit(save).Key("source-input").
				Label(i18n.T("订阅链接", "Subscription link")).AutoFocus(), p, ctlM).Style(style.Font("SF Mono, Menlo"))
			ui.Text(i18n.T("名称、隐藏的节点、自动更新和路由组里的引用都不变。新链接下载并通过检查后才替换，不行就继续用现在的。",
				"Its name, hidden nodes, auto-update and the route groups that use it stay. The new link is downloaded and checked first; if it won't do, the current one stays in use.")).
				Style(style.FontSize(textBody), style.LineHeight(leadText), style.TextColor(p.ink2))
			ui.Show(func() bool { return pr.srcErr.Get() != "" }, func() {
				ui.Text(pr.srcErr.Get).Style(style.FontSize(textBody), style.LineHeight(leadText), style.TextColor(p.signal))
			})
			dialogFoot(func() {
				button(p, i18n.T("取消", "Cancel"), ctlPlain, ctlM).Key("source-no").OnClick(func() { pr.srcOpen.Set(false) })
				ui.DynamicOn(pr.srcBusy.Get, func(busy bool) {
					word := i18n.T("保存", "Save")
					if busy {
						word = i18n.T("正在检查…", "Checking…")
					}
					b := button(p, word, ctlPrimary, ctlM).Key("source-yes").OnClick(save)
					if busy {
						b.Disabled(true).DimDisabled(false).Busy(true)
					}
				})
			})
		})
	})
}
