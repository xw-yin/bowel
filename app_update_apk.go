package main

// Updating bowel on Android. mygo's updater replaces an installed app on the
// desktop and has nothing for a phone, where only the system installs an
// APK. As the Flutter app did (mobile/bridge/update.go, state.dart), the app
// asks the project's releases now and then whether there is a newer one and,
// when the user taps 去下载, opens that release's APK for this ABI in the
// browser on phones. A TV downloads the same release in the app and asks
// the system to confirm installation (app_tv_update.go). The
// update shows through the desktop's state (a.upd) and words (ui_update.go):
// osUpdate is replaced here, and a found update has open in place of
// install. The notice on 代理 can be closed for one version; 设置 › 关于
// goes on offering it.

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"github.com/oboo/moho/internal/i18n"
)

// platformUpdate, when set, makes osUpdate this platform's: updateLoop
// calls it first.
var platformUpdate func(a *App)

func init() {
	if onAndroid {
		platformUpdate = (*App).useAPKUpdates
	}
}

// apkReleasesURL is the project's releases. Its /latest redirects to the
// newest release that is neither a draft nor a prerelease, and unlike
// GitHub's API it is not counted against the address asking, which with a
// shared node is soon used up.
var apkReleasesURL = "https://github.com/21stware/bowel/releases"

const (
	// apkCheckTimeout is the most one way out is given to answer.
	apkCheckTimeout = 12 * time.Second
	// apkFresh is how old an answer may be and still be the one 去下载
	// opens: releases can come hours apart, and a link found before the
	// newer one goes on getting the older file (#371). apkStale is how old
	// it may be when the app comes back to the front.
	apkFresh = 5 * time.Minute
	apkStale = time.Hour
	// apkDismissed keeps the version whose notice on 代理 was closed.
	apkDismissed = "update-dismissed"
)

// apkArch names the release's Android file for goarch: armv7 for the 32-bit
// ARM userspace of many TV boxes, arm64 for phones. GOARCH is the ABI the
// system installed the app for.
func apkArch(goarch string) string {
	if goarch == "arm" {
		return "armv7"
	}
	return "arm64"
}

// apkURL is the release's APK for goarch, as the release workflow names it.
func apkURL(releases, tag, goarch string) string {
	return releases + "/download/" + tag + "/bowel-" + strings.TrimPrefix(tag, "v") + "-android-" + apkArch(goarch) + ".apk"
}

// apkUpdate is what the last check found.
type apkUpdate struct {
	Version string
	URL     string // the APK, or the release's page when it is not there
	// Arch is the APK's build (apkArch) and Size its bytes, as the
	// release's storage tells them: "" and 0 when not known, as for the
	// release's page.
	Arch string
	Size int64
}

// apkPackageText is which APK 去下载 gets and how big it is, beside it;
// each that the check could not find out says it is not known.
func apkPackageText(arch string, size int64) string {
	a, n := arch, i18n.T("大小未知", "unknown size")
	if a == "" {
		a = i18n.T("架构未知", "unknown architecture")
	}
	if size > 0 {
		n = fmtBytes(size)
	}
	return fmt.Sprintf(i18n.T("安装包 %s · %s", "Package: %s · %s"), a, n)
}

// updatePackage is apkPackageText for the version up offers: "" where the
// app installs its updates itself.
func updatePackage(up *UpdateView) string {
	if !onAndroid || up == nil || up.Status != updateAvailable {
		return ""
	}
	apkState.mu.Lock()
	f := apkState.found
	apkState.mu.Unlock()
	if f == nil || f.Version != up.Version {
		return apkPackageText("", 0)
	}
	return apkPackageText(f.Arch, f.Size)
}

// apkState is the Android update's own state, beside a.upd.
var apkState struct {
	mu        sync.Mutex
	checked   time.Time
	found     *apkUpdate
	dismissed string
	opening   atomic.Bool
}

// useAPKUpdates makes osUpdate check the releases and open the APK.
func (a *App) useAPKUpdates() {
	current := mygo.App.Version()
	if b, err := os.ReadFile(filepath.Join(a.dataDir, apkDismissed)); err == nil {
		apkState.mu.Lock()
		apkState.dismissed = strings.TrimSpace(string(b))
		apkState.mu.Unlock()
	}
	osUpdate.enabled = func() bool { return versionParts(current) != nil }
	osUpdate.check = func(ctx context.Context) (*foundUpdate, error) {
		var up *apkUpdate
		var err error
		for _, c := range a.apkClients() {
			up, err = latestAPK(ctx, c, apkReleasesURL, current, runtime.GOARCH)
			c.CloseIdleConnections()
			if err == nil {
				break
			}
		}
		if err != nil {
			return nil, err
		}
		apkState.mu.Lock()
		apkState.checked, apkState.found = time.Now(), up
		apkState.mu.Unlock()
		if up == nil {
			return nil, nil
		}
		if tvMode() {
			return a.tvAPKUpdate(*up), nil
		}
		return &foundUpdate{Version: up.Version, open: a.openAPKUpdate}, nil
	}
	osUpdate.relaunch = func() {} // nothing is installed beside this version
	// Back in front after a while: what was found may be out of date.
	mygo.Power.OnResume(func() {
		apkState.mu.Lock()
		stale := !apkState.checked.IsZero() && time.Since(apkState.checked) > apkStale
		apkState.mu.Unlock()
		if stale {
			go func() {
				if err := a.checkUpdate(); err != nil {
					log.Println("update:", err)
				}
			}()
		}
	})
}

// apkClients are the ways out to try in turn: the app's own client, which
// goes through the core while it runs (its bowel-self listener, with the
// login only the app has: app_android_listen.go), the app being outside its
// own VPN and GitHub often out of reach without a node; then directly.
func (a *App) apkClients() []*http.Client {
	direct := &http.Client{Transport: &http.Transport{Proxy: nil, ForceAttemptHTTP2: true}}
	if a.http == nil || !coreUp(a) {
		return []*http.Client{direct}
	}
	own := *a.http // latestAPK sets its own CheckRedirect on the copy it makes
	return []*http.Client{&own, direct}
}

// openAPKUpdate opens the newest version's APK in the browser: the tap on
// 去下载. An answer older than apkFresh is asked again first; when that
// cannot be asked, what was found is opened.
func (a *App) openAPKUpdate() {
	if !apkState.opening.CompareAndSwap(false, true) {
		return
	}
	defer apkState.opening.Store(false)
	apkState.mu.Lock()
	stale := time.Since(apkState.checked) > apkFresh
	apkState.mu.Unlock()
	if stale {
		if err := a.checkUpdate(); err != nil {
			log.Println("update:", err)
		}
	}
	apkState.mu.Lock()
	found := apkState.found
	apkState.mu.Unlock()
	if found == nil {
		return // the latest already: the notice has gone
	}
	if err := openURL(found.URL); err != nil {
		log.Println("update:", err)
	}
}

// updateHidden: the notice of this available version was closed on 代理.
func updateHidden(up *UpdateView) bool {
	if !onAndroid || up == nil || up.Status != updateAvailable {
		return false
	}
	apkState.mu.Lock()
	defer apkState.mu.Unlock()
	return apkState.dismissed != "" && apkState.dismissed == up.Version
}

// updateStartLabel is the button that gets the update.
func updateStartLabel() string {
	if onAndroid {
		return i18n.T("去下载", "Download")
	}
	return i18n.T("升级", "Update")
}

// updateExtraActions are the notice's actions beyond getting the update:
// on Android, closing it for this version.
func (u *UI) updateExtraActions(up *UpdateView) []updateAction {
	if !onAndroid || up == nil || u.app == nil {
		return nil
	}
	v := up.Version
	return []updateAction{{"update-hide", i18n.T("忽略此版本", "Skip this version"), "", func() { go u.app.dismissAPKUpdate(v) }}}
}

// dismissAPKUpdate closes the notice of version v on 代理, for good.
func (a *App) dismissAPKUpdate(v string) {
	apkState.mu.Lock()
	apkState.dismissed = v
	apkState.mu.Unlock()
	if err := os.WriteFile(filepath.Join(a.dataDir, apkDismissed), []byte(v), 0o600); err != nil {
		log.Println("update:", err)
	}
	a.upd.changed()
}

// latestAPK asks for the latest release; nil when current is it, or newer.
func latestAPK(ctx context.Context, c *http.Client, releases, current, goarch string) (*apkUpdate, error) {
	ctx, cancel := context.WithTimeout(ctx, apkCheckTimeout)
	defer cancel()
	cc := *c
	// The answers wanted are the redirects themselves.
	cc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	to, err := redirectOf(ctx, &cc, http.MethodGet, releases+"/latest")
	if err != nil {
		return nil, err
	}
	tag := path.Base(to)
	version := strings.TrimPrefix(tag, "v")
	if !strings.Contains(to, "/releases/tag/") || versionParts(version) == nil {
		return nil, fmt.Errorf("unexpected latest release: %s", to)
	}
	if !newerVersion(version, current) {
		return nil, nil
	}
	up := &apkUpdate{Version: version, URL: releases + "/tag/" + tag}
	apk := apkURL(releases, tag, goarch)
	if to, err := redirectOf(ctx, &cc, http.MethodHead, apk); err == nil {
		up.URL, up.Arch, up.Size = apk, apkArch(goarch), sizeAt(ctx, &cc, apk, to)
	}
	return up, nil
}

// sizeAt is the bytes of the file stored at to, where from redirected: 0
// when the storage does not say.
func sizeAt(ctx context.Context, c *http.Client, from, to string) int64 {
	base, err := url.Parse(from)
	if err != nil {
		return 0
	}
	at, err := base.Parse(to)
	if err != nil {
		return 0
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, at.String(), nil)
	if err != nil {
		return 0
	}
	resp, err := c.Do(req)
	if err != nil {
		return 0
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength <= 0 {
		return 0
	}
	return resp.ContentLength
}

// redirectOf is where the address sends the request on.
func redirectOf(ctx context.Context, c *http.Client, method, address string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, method, address, nil)
	if err != nil {
		return "", err
	}
	resp, err := c.Do(req)
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	to := resp.Header.Get("Location")
	if resp.StatusCode/100 != 3 || to == "" {
		return "", fmt.Errorf("%s: %s", address, resp.Status)
	}
	return to, nil
}

// newerVersion: both are dotted numbers and latest is the greater. Anything
// else, as a development build's name, is not compared.
func newerVersion(latest, current string) bool {
	a, b := versionParts(latest), versionParts(current)
	if a == nil || b == nil {
		return false
	}
	for i := 0; i < len(a) || i < len(b); i++ {
		var m, n int
		if i < len(a) {
			m = a[i]
		}
		if i < len(b) {
			n = b[i]
		}
		if m != n {
			return m > n
		}
	}
	return false
}

func versionParts(v string) []int {
	out := []int{}
	for _, s := range strings.Split(v, ".") {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 {
			return nil
		}
		out = append(out, n)
	}
	return out
}
