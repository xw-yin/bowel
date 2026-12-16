package main

// The 设置 window's rows for backing the configuration up to a WebDAV
// server and restoring it (app_webdav.go), in the backup section.

import (
	"errors"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/configmerge"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// webdavTextInput is a plain single-line field bound to f.
func webdavTextInput(p *pal, key, label, placeholder string, f *optField) func() {
	return func() {
		in := ui.TextInput(f.text).Placeholder(placeholder).Key(key).Label(label)
		ctlField(in, p, ctlM).Style(style.Font("SF Mono, Menlo"), style.Width(280))
	}
}

// webdavPassInput is the same, masked. Passwords are never filled back in:
// the field is empty and typing a new one replaces the saved one (leaving it
// empty keeps the saved one).
func webdavPassInput(p *pal, key, label, placeholder string, f *optField) func() {
	return func() {
		in := ui.TextInput(f.text).Placeholder(placeholder).Password(true).Key(key).Label(label)
		ctlField(in, p, ctlM).Style(style.Font("SF Mono, Menlo"), style.Width(220))
	}
}

func (u *UI) webdavRows(p *pal) {
	urlF := u.set.field("webdav-url")
	userF := u.set.field("webdav-user")
	passF := u.set.field("webdav-pass")
	dirF := u.set.field("webdav-dir")
	bpF := u.set.field("webdav-bp")
	autoF := u.set.field("webdav-auto")
	keepF := u.set.field("webdav-keep")

	// Show the saved, non-secret values once, when the page first opens.
	// (Filling them each time it is made would undo a field the user
	// cleared.)
	if u.app != nil && !urlF.init {
		urlF.init = true
		cfg := u.app.webdavConfig()
		ui.Current().Post(func() {
			set := func(f *optField, v string) {
				if v != "" {
					f.text.Set(v)
				}
			}
			set(urlF, cfg.URL)
			set(userF, cfg.User)
			set(dirF, cfg.Dir)
			if cfg.AutoMinutes > 0 {
				autoF.text.Set(strconv.Itoa(cfg.AutoMinutes / 60))
			}
			if cfg.KeepBackups != nil {
				keepF.text.Set(strconv.Itoa(*cfg.KeepBackups))
			}
		})
	}

	optRow(p, i18n.T("服务器地址", "WebDAV URL"),
		i18n.T("如 https://dav.example.com/dav；有的服务商要求「应用密码」", "e.g. https://dav.example.com/dav; some services want an app password"),
		webdavTextInput(p, "webdav-url", i18n.T("WebDAV 地址", "WebDAV URL"), "https://…", urlF))
	optRow(p, i18n.T("用户名", "User"),
		i18n.T("WebDAV 登录用户名，通常是邮箱", "WebDAV user, usually an email address"),
		webdavTextInput(p, "webdav-user", i18n.T("用户名", "User"), "user", userF))
	optRow(p, i18n.T("密码", "Password"),
		i18n.T("WebDAV 登录密码，有的服务商要求「应用密码」；留空则保留已保存的", "WebDAV password, an app password where the service asks for one; empty keeps the saved one"),
		webdavPassInput(p, "webdav-pass", i18n.T("密码", "Password"), "••••", passF))
	optRow(p, i18n.T("远端目录", "Remote folder"),
		i18n.T("WebDAV 上的子目录，留空用根目录", "Folder on the server; empty for the root"),
		webdavTextInput(p, "webdav-dir", i18n.T("远端目录", "Remote folder"), "bowel", dirF))
	optRow(p, i18n.T("备份文件密码", "Backup file password"),
		i18n.T("可选。填了，上传的备份就用它加密；留空则保留已保存的", "Optional. With one, the uploaded backup is encrypted; empty keeps the saved one"),
		webdavPassInput(p, "webdav-bp", i18n.T("备份文件密码", "Backup file password"), i18n.T("不加密", "No encryption"), bpF))
	optRow(p, i18n.T("清除备份文件密码", "Clear backup file password"),
		i18n.T("删掉已保存的备份文件密码；之后上传的备份不再加密", "Remove the saved backup password; later uploads are not encrypted"),
		func() {
			u.backupAction(p, "webdav-bp-clear", i18n.T("清除", "Clear"), func(v map[string]string) (string, error) {
				if u.app == nil {
					return "", nil
				}
				cur := u.app.webdavConfig()
				cur.BackupPassword = ""
				return i18n.T("已清除备份文件密码", "Cleared the backup file password"), u.app.saveWebDAV(cur)
			})
		})
	optRow(p, i18n.T("自动备份间隔", "Auto-backup interval"),
		i18n.T("小时（0–720）；0 或留空表示只在手动点击时备份", "Hours (0–720); 0 or empty means only when you click"),
		webdavTextInput(p, "webdav-auto", i18n.T("小时", "Hours"), "0", autoF))
	optRow(p, i18n.T("保留备份数量", "Backups to keep"),
		i18n.T("只留最近几份带时间的备份，更早的自动删除；留空是 20 份，0 是全部保留", "Keep only the newest timestamped backups and delete older ones; empty keeps 20, 0 keeps them all"),
		webdavTextInput(p, "webdav-keep", i18n.T("份数", "Copies"), "20", keepF))

	optRow(p, i18n.T("保存 WebDAV 设置", "Save WebDAV settings"),
		i18n.T("保存上面的服务器、账号和密码", "Save the server, user and password above"),
		func() {
			u.backupAction(p, "webdav-save", i18n.T("保存", "Save"), func(v map[string]string) (string, error) {
				if u.app == nil {
					return "", nil
				}
				hours := 0
				if s := strings.TrimSpace(v["webdav-auto"]); s != "" {
					n, err := strconv.Atoi(s)
					if err != nil || n < 0 || n > 720 {
						return "", errors.New(i18n.T("自动备份间隔需为 0–720 小时", "The auto-backup interval must be 0–720 hours"))
					}
					hours = n
				}
				var keep *int
				if s := strings.TrimSpace(v["webdav-keep"]); s != "" {
					n, err := strconv.Atoi(s)
					if err != nil || n < 0 {
						return "", errors.New(i18n.T("保留备份数量需为 0 或更大", "Backups to keep must be 0 or more"))
					}
					keep = &n
				}
				cur := u.app.webdavConfig()
				bp := cur.BackupPassword
				if v["webdav-bp"] != "" {
					bp = v["webdav-bp"]
				}
				err := u.app.saveWebDAV(webdavConfig{
					URL:            strings.TrimSpace(v["webdav-url"]),
					User:           strings.TrimSpace(v["webdav-user"]),
					Password:       v["webdav-pass"], // blank keeps the saved one (bound to url+user)
					Dir:            strings.TrimSpace(v["webdav-dir"]),
					BackupPassword: bp,
					AutoMinutes:    hours * 60,
					KeepBackups:    keep,
				})
				if err == nil {
					u.settingsUpdate(func() { // the secrets typed go, as saved
						passF.text.Set("")
						bpF.text.Set("")
					})
				}
				return i18n.T("已保存 WebDAV 设置", "Saved WebDAV settings"), err
			})
		})
	optRow(p, i18n.T("备份到 WebDAV", "Back up to WebDAV"),
		i18n.T("把当前配置上传到 WebDAV（latest.bowel + 一份带时间的副本）", "Upload the configuration (latest.bowel and a timestamped copy)"),
		func() {
			u.backupAction(p, "webdav-backup", i18n.T("备份", "Back up"), func(v map[string]string) (string, error) {
				if u.app == nil {
					return "", nil
				}
				return u.app.webdavBackup()
			})
		})
	optRow(p, i18n.T("从 WebDAV 恢复（兼容）", "Restore from WebDAV (merge)"),
		i18n.T("下载 latest.bowel，只补本机没有的 Provider；不覆盖、不删除本机已有的，设置和规则集都不动",
			"Download latest.bowel and add only the Providers this machine lacks; nothing here is replaced or deleted, and the settings and rule sets stay"),
		func() {
			u.backupAction(p, "webdav-restore-merge", i18n.T("恢复", "Restore"), func(v map[string]string) (string, error) {
				if u.app == nil {
					return "", nil
				}
				return u.app.webdavRestoreMode(configmerge.Compatible)
			})
		})
	optRow(p, i18n.T("从 WebDAV 恢复（覆盖）", "Restore from WebDAV (overwrite)"),
		i18n.T("下载 latest.bowel，用备份替换本机的 Provider、规则集和设置；本机设置保留，导入后可撤销",
			"Download latest.bowel and replace this machine's Providers, rule sets and settings with it; this machine's own settings stay, and the import can be undone"),
		func() {
			u.backupAction(p, "webdav-restore", i18n.T("恢复", "Restore"), func(v map[string]string) (string, error) {
				if u.app == nil {
					return "", nil
				}
				return u.app.webdavRestoreMode(configmerge.Overwrite)
			})
		})
}

// backupSection is the 设置 window's backup page: a local file and a
// WebDAV server, in one place.
func (u *UI) backupSection(p *pal, _ settings.Settings) {
	sectionNote(p, i18n.T("把设置、Provider、规则和规则集备份到本地文件或你的 WebDAV 服务器，换机时恢复",
		"Back up the settings, Providers, rules and rule sets to a local file or your own WebDAV server, and restore them on another machine"))
	optGroup(p, i18n.T("本地文件", "Local file"), func() {
		u.backupRows(p)
	})
	optGroup(p, i18n.T("WebDAV", "WebDAV"), func() {
		u.webdavRows(p)
	})
}
