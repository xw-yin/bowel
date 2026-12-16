//go:build ios

package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/iosvpn"
	"github.com/oboo/moho/internal/mihomo"
	"github.com/oboo/moho/internal/settings"
)

// On iOS the core runs in the VPN's tunnel, the app's Network Extension
// (mobile/ios/PacketTunnel), with mihomo linked in: an iOS app may start no
// program of its own. The app keeps its data in the App Group folder it
// shares with the tunnel, writes the core's config there as everywhere, and
// reaches the core's controller there once the tunnel is up; with the VPN
// off there is no core (core.ErrIdle). As on Android, taking the device
// over is the VPN alone: no system proxy to set, nothing to install. What
// iOS asks of the app and Android's does not (the tile, the notification,
// the apps left out) has no counterpart here.

const onAndroid = false

var (
	vpnOnce sync.Once
	vpn     iosvpn.VPN
	vpnErr  error
	// coreTun is tunKeyAnyFD of the config the running core started with.
	coreTun atomic.Pointer[string]
	// tunnel is the core the tunnel runs, while it is the manager's.
	tunnel atomic.Pointer[tunnelCore]
)

func iosVPN() (iosvpn.VPN, error) {
	vpnOnce.Do(func() { vpn, vpnErr = iosvpn.NewVPN() })
	return vpn, vpnErr
}

func init() {
	// The App Group's folder is the data folder, before newApp opens it, for
	// the tunnel reads the config and the files it names from there. Without
	// one (the simulator, a build signed without the group) the app's own.
	platformData = func() {
		v, err := iosVPN()
		if err != nil {
			log.Println("ios: no VPN module:", err)
			return
		}
		// What the Flutter app kept outside the group, for migrateFlutter:
		// its gallery's skins beside the app's own data folder, and its
		// choices in UserDefaults.
		if own, err := mygo.App.Path(mygo.PathUserData); err == nil {
			flutterIOS.appSupport = filepath.Dir(own)
		}
		flutterIOS.prefs = func() map[string]string {
			var m map[string]string
			if s := v.FlutterPrefs(); s != "" {
				_ = json.Unmarshal([]byte(s), &m)
			}
			return m
		}
		flutterIOS.forget = v.ForgetFlutterPrefs
		if dir := v.GroupDir(); dir != "" {
			mygo.App.SetPath(mygo.PathUserData, dir)
		}
	}
}

// platformCore stands for the core, which is the tunnel's: the manager
// wants a file that is there, and starts nothing from it (Spawn).
func platformCore() string {
	exe, _ := os.Executable()
	return exe
}

// platformSetup makes the core the tunnel's.
func platformSetup(a *App) {
	// The config is a phone's (core.BuildConfig with TunFD), and names the
	// descriptor the tunnel started the core with; until it says which, any
	// number, which the tunnel replaces with its own.
	core.TunFD = tunFD(a.core.Dir)
	lockTunnel(a)
	osTun.installed = func(string) bool { return true }
	osTun.needsRule = func(string) bool { return false }
	osTun.install = func(string, string) error { return nil }
	osTun.linkDNS = func(context.Context) (bool, bool) { return true, true }
	osTun.firewall = func() bool { return false }
	a.tunBin = a.coreBin
	a.core.SetBin(a.coreBin)
	// No core in the app to run `mihomo -t`: the tunnel's core refuses what
	// it can't load, as it starts or reloads.
	a.core.Tester = func(string) error { return nil }
	a.core.Attach = nil
	// A reload that changes the TUN closes the tunnel's descriptor
	// (core.TunKey), and one without TUN is the VPN off: the tunnel starts
	// anew, or stops.
	a.core.Renew = func(cfg []byte) bool {
		started := coreTun.Load()
		return started == nil || *started != tunKeyAnyFD(cfg)
	}
	a.core.Spawn = func(string) (core.Process, error) { return startTunnel(a) }
	mygo.Power.OnSuspend(func() { a.setAway(true) })
	mygo.Power.OnResume(func() { a.setAway(false) })
	if st := a.settings.Get(); st.SystemProxy {
		_, _ = a.settings.Update(func(s *settings.Settings) { s.SystemProxy, s.Tun = false, true })
	}
}

// lockTunnel gives the tunnel's core a config with no port open
// (tunnelConfig), and the app's probes the login of the one listener left,
// theirs. The password is new each run, as on Android (lockCore).
func lockTunnel(a *App) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err) // no randomness: no lock worth having
	}
	l := droidLock{Pass: hex.EncodeToString(b)}
	coreFinish = func(cfg map[string]any) error { return tunnelConfig(cfg, l) }
	login := url.UserPassword(droidUser, l.Pass)
	a.loc.Login = func() *url.Userinfo { return login }
}

// platformTakeOver does nothing: the tunnel outlives the app, and Spawn
// finds it.
func platformTakeOver(*App) {}

// platformStart follows the tunnel as the system's side changes it: the
// switch in the Settings app, another VPN taking over, a failure.
func platformStart(a *App) {
	v, err := iosVPN()
	if err != nil {
		return
	}
	sub := v.OnStatus(func(status, reason string) {
		go a.tunnelEvent(status, reason) // off the main thread, where the callback runs
	})
	_ = sub // for the process's life
}

// platformUseCore does nothing: the apply itself starts or stops the
// tunnel (Renew, Spawn).
func platformUseCore(*App, settings.Settings) {}

// startTunnel is the manager's Spawn: the tunnel, started for the config
// about to run, or taken as it runs when it is up already (the app opened
// again with the VPN on).
func startTunnel(a *App) (core.Process, error) {
	cfg, _ := os.ReadFile(a.core.ConfigPath())
	key := tunKeyAnyFD(cfg)
	plan, settle := vpnSpawnPlan(key != "", a.tunWanted(a.settings.Get()))
	if settle {
		go a.settleVPN()
	}
	switch plan {
	case "stale":
		return nil, errors.New(i18n.T("VPN 还没建立就被关掉了", "The VPN was turned off before it came up"))
	case "plain":
		coreTun.Store(&key)
		return nil, core.ErrIdle // no VPN, no core
	}
	v, err := iosVPN()
	if err != nil {
		return nil, err
	}
	// Long enough for the user to read the system's dialog the first time.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	p := &tunnelCore{vpn: v, up: make(chan struct{}), done: make(chan struct{})}
	tunnel.Store(p)
	if st, err := v.Status(ctx); err == nil && st == "on" {
		p.markUp(a.core.Dir)
		// It runs the config of the run that started it: this one's, now.
		if err := reloadTunnel(ctx, a); err != nil {
			log.Println("ios: the tunnel's core did not take the config:", err)
		}
		coreTun.Store(&key)
		return p, nil
	}
	if err := v.Start(ctx, a.settings.Get().VPNOnDemand); err != nil {
		tunnel.CompareAndSwap(p, nil)
		// Refused, or no tunnel to start (the simulator): takeover goes
		// off, as the switch is to show, and nothing asks again until the
		// user turns it on.
		if _, uerr := a.vpnRefused(); uerr == nil {
			go a.settleVPN()
		}
		a.mon.Note("ios: VPN did not start: " + err.Error())
		return nil, fmt.Errorf("VPN: %w", err)
	}
	// The manager waits for the controller once this returns: not before
	// the tunnel is up, which the user's dialog may hold.
	select {
	case <-p.up:
	case <-p.done:
		return nil, p.err()
	case <-ctx.Done():
		p.Stop()
		return nil, errors.New(i18n.T("VPN 没有建立", "The VPN did not come up"))
	}
	coreTun.Store(&key)
	return p, nil
}

// reloadTunnel has the core the tunnel runs load the config at ConfigPath,
// which names the descriptor the tunnel started it with.
func reloadTunnel(ctx context.Context, a *App) error {
	f := a.core.ControllerFields()
	var c *mihomo.Client
	if s, _ := f["external-controller-unix"].(string); s != "" {
		c = mihomo.NewUnix(s)
	} else {
		addr, _ := f["external-controller"].(string)
		secret, _ := f["secret"].(string)
		c = mihomo.NewTCP(addr, secret)
	}
	return c.Reload(ctx, a.core.ConfigPath())
}

// tunnelEvent does what a change of the tunnel's status asks.
func (a *App) tunnelEvent(status, reason string) {
	p := tunnel.Load()
	switch status {
	case "on":
		if p != nil {
			p.markUp(a.core.Dir)
		}
	case "off":
		if p != nil {
			tunnel.CompareAndSwap(p, nil)
			p.end(reason)
		}
	default:
		return
	}
	if reason != "" {
		log.Println("ios: the VPN went off:", reason)
		a.mon.Note("ios: VPN went off: " + reason)
	}
	s := a.settings.Get()
	failed := a.core.Status().State == core.Failed
	var err error
	switch vpnEventAction(status, a.takeoverOn(s), a.tunWanted(s), p != nil, failed) {
	case "takeover on":
		err = a.setTakeover(true)
	case "takeover off":
		err = a.setTakeover(false)
	case "apply":
		err = a.applyConfigIfChanged()
	}
	if err != nil {
		log.Println("ios: VPN", status+":", err)
		a.mon.Note("ios: VPN " + status + ": " + err.Error())
	}
}

// tunFD is the descriptor the tunnel last started the core with, which it
// writes beside the config (mobile/bridge/tunnel); 3 before any did.
func tunFD(dir string) int {
	b, err := os.ReadFile(filepath.Join(dir, "tun.fd"))
	if err == nil {
		if fd, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && fd > 0 {
			return fd
		}
	}
	return 3
}

// tunnelCore is the core the tunnel runs, as the manager waits for it and
// ends it: up once the tunnel is, done once it is off.
type tunnelCore struct {
	vpn      iosvpn.VPN
	up, done chan struct{}
	upOnce   sync.Once
	endOnce  sync.Once
	reason   string
}

func (c *tunnelCore) markUp(dir string) {
	c.upOnce.Do(func() {
		core.TunFD = tunFD(dir) // what the next config names
		close(c.up)
	})
}

func (c *tunnelCore) end(reason string) {
	c.endOnce.Do(func() {
		c.reason = reason
		close(c.done)
	})
}

func (c *tunnelCore) err() error {
	if c.reason == "" {
		return nil
	}
	return errors.New(c.reason)
}

// Pid is none: the tunnel is the system's process, not one to signal.
func (c *tunnelCore) Pid() int { return 0 }

func (c *tunnelCore) Wait() error {
	<-c.done
	return c.err()
}

// Stop asks the system to stop the tunnel; asked again, it asks again.
func (c *tunnelCore) Stop() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.vpn.Stop(ctx); err != nil {
		log.Println("ios: stopping the VPN:", err)
	}
}
