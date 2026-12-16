package main

// Backing the configuration up to a WebDAV server, and restoring it from
// there: the same file 导出/导入 uses (internal/backup), sent with WebDAV
// (MKCOL to make the folder, PUT to upload, GET to download).
//
// Requests go through the app's own HTTP transport (a.http's), so they
// follow the system proxy like the app's other downloads and fall back to a
// direct connection when that proxy is down — on a client of our own that
// never follows redirects, so a PUT is never turned into a GET by a 3xx and
// a backup is never re-sent to another origin.
//
// The server's address, the account and its password live in webdav.json
// in the data folder, for the user alone to read. Two operations at once
// would race on latest.bowel, so they are serialized.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/oboo/moho/internal/backup"
	"github.com/oboo/moho/internal/configmerge"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/webdav"
)

// webdavConfig is where the configuration is backed up.
type webdavConfig struct {
	URL            string `json:"url"`
	User           string `json:"user"`
	Password       string `json:"password"`
	Dir            string `json:"dir"`
	BackupPassword string `json:"backupPassword"` // seals the uploaded file; "" leaves it plain
	AutoMinutes    int    `json:"autoMinutes"`    // 0: only when the user asks
	KeepBackups    *int   `json:"-"`              // settings' webdavKeepBackups: nil, defaultKeepBackups; 0, all
	// CredPair binds Password to the URL+user it was saved for, so a saved
	// secret is never silently reused against a different server.
	CredPair string `json:"credPair"`
}

const (
	webdavFile    = "webdav.json"
	webdavLatest  = "latest.bowel"
	webdavTimeout = 90 * time.Second
	webdavMaxBody = 160 << 20 // the most a backup file may be
)

// webdavOp serializes backups and restores: two at once could overwrite
// latest.bowel in the wrong order, or snapshot while an import runs.
var webdavOp sync.Mutex

func (a *App) webdavPath() string { return filepath.Join(a.dataDir, webdavFile) }

// webdavConfig reads the saved server, the zero value when there is none. A
// file that is there but unreadable is logged and treated as unset.
func (a *App) webdavConfig() webdavConfig {
	var c webdavConfig
	if a.settings != nil {
		c.KeepBackups = a.settings.Get().WebDAVKeepBackups // also before a server is saved
	}
	b, err := os.ReadFile(a.webdavPath())
	if err != nil {
		if !os.IsNotExist(err) {
			log.Println("webdav: reading config:", err)
		}
		return c
	}
	if err := json.Unmarshal(b, &c); err != nil {
		log.Println("webdav: parsing config:", err)
		return webdavConfig{KeepBackups: c.KeepBackups}
	}
	return c
}

// validateWebdavURL checks the endpoint: https, and a host. Plain http is
// allowed only to a loopback IP, for a local server.
func validateWebdavURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		// Not the parse error's own text: url.Parse echoes the input, which may
		// carry a password someone typed into the address.
		return errors.New(i18n.T("WebDAV 地址无效", "Invalid WebDAV URL"))
	}
	if u.Host == "" {
		return errors.New(i18n.T("WebDAV 地址缺少主机名", "The WebDAV URL has no host"))
	}
	if u.User != nil {
		return errors.New(i18n.T("WebDAV 地址里不要带账号密码，请分开填写", "Do not put credentials in the WebDAV URL; use the fields"))
	}
	if u.Scheme == "https" {
		return nil
	}
	if u.Scheme == "http" && isLoopbackHost(u.Hostname()) {
		return nil
	}
	return errors.New(i18n.T("WebDAV 地址必须是 https://", "The WebDAV URL must be https://"))
}

// isLoopbackHost is true only for an actual loopback IP or "localhost", never
// for a name that merely starts with "127." (e.g. 127.example.com).
func isLoopbackHost(h string) bool {
	if strings.EqualFold(h, "localhost") {
		return true
	}
	addr, err := netip.ParseAddr(h)
	return err == nil && addr.IsLoopback()
}

// credPair is what a password is bound to: the endpoint and account it was
// entered for.
func credPair(urlStr, user string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(urlStr) + "\x00" + user))
	return hex.EncodeToString(sum[:])
}

// saveWebDAV keeps c for the next run, whole or not at all.
func (a *App) saveWebDAV(c webdavConfig) error {
	if strings.TrimSpace(c.URL) != "" {
		if err := validateWebdavURL(c.URL); err != nil {
			return err
		}
	}
	old := a.webdavConfig()
	if c.Password != "" {
		c.CredPair = credPair(c.URL, c.User)
	} else {
		// A blank password keeps the saved one — but only for the same
		// server and account; a changed endpoint must be given its own.
		c.Password = old.Password
		c.CredPair = old.CredPair
		if old.Password != "" && old.CredPair != credPair(c.URL, c.User) {
			return errors.New(i18n.T("改了服务器或用户名，请重新输入密码", "Server or user changed: enter the password again"))
		}
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(a.dataDir, "webdav-*.json.tmp") // 0600
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(b); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, a.webdavPath()); err != nil {
		os.Remove(tmp)
		return err
	}
	if a.settings != nil {
		if err := a.updateSettings(func(st *settings.Settings) { st.WebDAVKeepBackups = c.KeepBackups }); err != nil {
			return err
		}
	}
	return nil
}

// davClient is a client for the WebDAV requests: the app's transport (system
// proxy + direct fallback) but never following redirects.
func (a *App) davClient() *http.Client {
	tr := http.DefaultTransport
	if a.http != nil && a.http.Transport != nil {
		tr = a.http.Transport
	}
	return &http.Client{
		Transport:     tr,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// webdavBackup uploads the configuration now and says what it did.
func (a *App) webdavBackup() (string, error) {
	return a.webdavBackupWith(a.webdavConfig())
}

// webdavBackupWith is webdavBackup for a configuration already read, so the
// scheduler acts on exactly the settings it checked.
func (a *App) webdavBackupWith(c webdavConfig) (string, error) {
	if strings.TrimSpace(c.URL) == "" {
		return "", errors.New(i18n.T("还没有设置 WebDAV", "WebDAV is not set up yet"))
	}
	if err := validateWebdavURL(c.URL); err != nil {
		return "", err
	}
	webdavOp.Lock()
	defer webdavOp.Unlock()
	b, err := a.configBundle()
	if err != nil {
		return "", err
	}
	data, err := backup.Encode(b, c.BackupPassword)
	if err != nil {
		return "", err
	}
	if len(data) > webdavMaxBody {
		return "", errors.New(i18n.T("配置太大，无法上传 WebDAV", "The configuration is too big to upload"))
	}
	cl := a.davClient()
	// Nothing changed: uploading again would only add another copy of the
	// same configuration. The files themselves always differ — each carries
	// the time it was written, and a sealed one a fresh salt and nonce — so
	// what is compared is what they hold.
	if old, err := webdavGet(cl, c, webdavLatest); err == nil && backup.Holds(old, c.BackupPassword, b) {
		return i18n.T("配置没有变化，服务器上已经是最新的", "Nothing changed: the server already holds this configuration"), nil
	}
	name := stampName(time.Now())
	if err := webdavPut(cl, c, name, data); err != nil {
		return "", err
	}
	// latest.bowel last: only once the timestamped copy is safely up.
	if err := webdavPut(cl, c, webdavLatest, data); err != nil {
		return "", err
	}
	pruneRemote(cl, c)
	return fmt.Sprintf(i18n.T("已备份到 WebDAV（%s，%d 字节）", "Backed up to WebDAV (%s, %d bytes)"), name, len(data)), nil
}

// stampLayout is the time in a timestamped copy's name. Nanoseconds keep
// two runs in the same second apart.
const stampLayout = "20060102-150405.000000000"

// stampName is the name of the timestamped copy made at t.
func stampName(t time.Time) string { return "bowel-" + t.Format(stampLayout) + "." + backup.Ext }

// isStampName says n is a timestamped copy's name, exactly as stampName
// writes it: other files in the folder, even ones named a little like it,
// are the user's and never deleted.
func isStampName(n string) bool {
	mid, ok := strings.CutPrefix(n, "bowel-")
	if !ok {
		return false
	}
	mid, ok = strings.CutSuffix(mid, "."+backup.Ext)
	if !ok {
		return false
	}
	t, err := time.Parse(stampLayout, mid)
	return err == nil && t.Format(stampLayout) == mid
}

// defaultKeepBackups is how many timestamped copies stay when the user has
// not chosen: what every version before the setting kept.
const defaultKeepBackups = 20

// keepBackups is how many timestamped copies stay; 0 keeps them all.
func (c webdavConfig) keepBackups() int {
	if c.KeepBackups == nil {
		return defaultKeepBackups
	}
	return *c.KeepBackups
}

// pruneRemote drops the oldest timestamped copies beyond the configured limit.
// A server that will not list or delete is not a failed backup: the copy just
// uploaded is up, and the folder can be tidied by hand.
func pruneRemote(cl *http.Client, c webdavConfig) {
	keep := c.keepBackups()
	if keep <= 0 {
		return
	}
	names, err := webdav.List(cl, c.shared())
	if err != nil {
		log.Println("webdav: listing the folder to drop old backups:", err)
		return
	}
	var stamps []string
	for _, n := range names {
		if isStampName(n) {
			stamps = append(stamps, n)
		}
	}
	if len(stamps) <= keep {
		return
	}
	// The names carry the time, so sorting them by name is sorting by age.
	sort.Strings(stamps)
	for _, n := range stamps[:len(stamps)-keep] {
		if err := webdav.Delete(cl, c.shared(), n); err != nil {
			log.Println("webdav: deleting old backup", n+":", err)
		}
	}
}

// webdavRestore downloads the latest backup and imports it, replacing what is
// here. The lock is held through the import so no backup snapshots the
// configuration mid-import.
func (a *App) webdavRestore() (string, error) {
	return a.webdavRestoreMode(configmerge.Overwrite)
}

// webdavRestoreMode is webdavRestore in a chosen mode: overwrite, or merge in
// only what the local configuration lacks.
func (a *App) webdavRestoreMode(mode configmerge.Mode) (string, error) {
	c := a.webdavConfig()
	if strings.TrimSpace(c.URL) == "" {
		return "", errors.New(i18n.T("还没有设置 WebDAV", "WebDAV is not set up yet"))
	}
	if err := validateWebdavURL(c.URL); err != nil {
		return "", err
	}
	webdavOp.Lock()
	defer webdavOp.Unlock()
	data, err := webdavGet(a.davClient(), c, webdavLatest)
	if err != nil {
		return "", err
	}
	f, err := os.CreateTemp("", "bowel-webdav-*."+backup.Ext) // 0600
	if err != nil {
		return "", err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.Write(data); err != nil {
		f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	if err := a.importConfigMode(tmp, c.BackupPassword, mode); err != nil {
		return "", err
	}
	if mode == configmerge.Compatible {
		return i18n.T("已从 WebDAV 恢复配置（兼容：只补了本机没有的 Provider）", "Configuration restored from WebDAV (merge: only the Providers this machine lacked were added)"), nil
	}
	return i18n.T("已从 WebDAV 恢复配置（可在「备份与恢复」撤销上次导入）", "Configuration restored from WebDAV (undo the import under Backup and restore)"), nil
}

// webdavLoop backs up on the interval the user chose. The first run is one
// interval after start; a failed run waits the interval again.
func (a *App) webdavLoop() {
	last := time.Now()
	for {
		time.Sleep(time.Minute)
		c := a.webdavConfig()
		if strings.TrimSpace(c.URL) == "" || c.AutoMinutes <= 0 {
			continue
		}
		if time.Since(last) < time.Duration(c.AutoMinutes)*time.Minute {
			continue
		}
		_, err := a.webdavBackupWith(c)
		last = time.Now()
		if err != nil {
			log.Println("webdav:", err)
		}
	}
}

// --- the requests ---
//
// The client is internal/webdav, which Android uses too: one implementation
// of MKCOL, PUT and GET for both, so the two cannot drift apart.

// shared is the configuration as the shared client wants it.
func (c webdavConfig) shared() webdav.Config {
	return webdav.Config{URL: c.URL, User: c.User, Password: c.Password, Dir: c.Dir}
}

func webdavEnsureDir(cl *http.Client, c webdavConfig) error { return webdav.EnsureDir(cl, c.shared()) }

// webdavPut uploads data as name in the configured folder.
func webdavPut(cl *http.Client, c webdavConfig, name string, data []byte) error {
	return webdav.Put(cl, c.shared(), name, data)
}

// webdavGet downloads name from the configured folder.
func webdavGet(cl *http.Client, c webdavConfig, name string) ([]byte, error) {
	return webdav.Get(cl, c.shared(), name)
}
