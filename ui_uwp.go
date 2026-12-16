package main

import (
	"errors"
	"fmt"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/uwploop"
)

// uwpRow is the System proxy option that lets Windows' packaged apps
// reach it (issue #320): how many may, and the buttons that allow them
// all or undo what bowel allowed. The count is read when the page is
// first made and after each change, not as it is shown.
func (u *UI) uwpRow(p *pal) {
	if !uwploop.Supported {
		return
	}
	if u.set.uwp.Peek() == nil && !u.set.uwpReading && u.app != nil {
		u.uwpReload()
	}
	st := u.set.uwp.Get
	optRow(p, uwpTitle(), func() string { return uwpDesc(st()) }, func() {
		optShow(func() bool { s := st(); return s == nil || !s.All() }, func() {
			u.uwpAction(p, "uwp-allow", i18n.T("全部允许", "Allow all"),
				i18n.T("UWP 应用现在可以使用代理了", "UWP apps can now use the proxy"), func() error { return u.app.uwpAllow() })
		})
		optShow(func() bool { s := st(); return s != nil && s.Added > 0 }, func() {
			u.uwpAction(p, "uwp-undo", i18n.T("撤销", "Undo"),
				i18n.T("已撤销 Bowel 允许的 UWP 应用", "Undid the UWP apps Bowel allowed"), func() error { return u.app.uwpUndo() })
		})
	})
}

func uwpTitle() string { return i18n.T("允许 UWP 应用使用代理", "Let UWP apps use the proxy") }

// uwpDesc says what the option is for, and how far it is done.
func uwpDesc(st *uwploop.Status) string {
	why := i18n.T("微软商店、邮件、Xbox 等 UWP 应用默认连不上本机的代理；允许时 Windows 可能要管理员授权", "The Store, Mail, Xbox and other UWP apps can't reach a proxy on this computer by default; allowing them may take an administrator")
	switch {
	case st == nil || st.Total == 0:
		return why
	case st.All():
		return fmt.Sprintf(i18n.T("这台电脑上的 %d 个 UWP 应用都可以使用代理", "All %d UWP apps on this computer can use the proxy"), st.Total)
	}
	return why + fmt.Sprintf(i18n.T("（已允许 %d / %d 个）", " (%d of %d allowed)"), st.Exempt, st.Total)
}

// uwpReload reads the count again, in the background.
func (u *UI) uwpReload() {
	u.set.uwpReading = true
	go func() {
		st, err := u.app.uwpStatus()
		u.settingsUpdate(func() {
			u.set.uwpReading = false
			if err != nil {
				u.setToast(err.Error())
				st = uwploop.Status{}
			}
			u.set.uwp.Set(&st)
		})
	}()
}

// uwpAction is a button as optAction's, for a change the user may cancel
// in Windows' prompt: that says nothing, and after either the count is
// read again.
func (u *UI) uwpAction(p *pal, key, label, done string, run func() error) {
	busy := func() bool { return u.set.busy.Get()[key] }
	actionBtn(p, label, busy).Key(key).OnClick(func() {
		if u.app == nil || u.set.busy.Peek()[key] {
			return
		}
		u.setBusy(key, true)
		go func() {
			err := run()
			u.settingsUpdate(func() {
				u.setBusy(key, false)
				switch {
				case errors.Is(err, uwploop.ErrCanceled):
				case err != nil:
					u.setToast(err.Error())
				default:
					u.setToast(done)
				}
				u.uwpReload()
			})
		}()
	})
}
