//go:build android

package main

import (
	"io"
	"log"
	"os/exec"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/droidvpn"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// What the Flutter app's VPN service did beside the VPN itself (its
// BowelVpnService, BowelTileService, BootReceiver and MainActivity): the
// system's side asks the app to turn the VPN on or off (the Quick Settings
// tile, the system's always-on VPN, a restart, the notification's buttons),
// the VPN comes back after a kill, an update or the phone's start, the
// notification shows the speeds and the mode, and the app can stay out of
// the recent apps. droidvpn does the Android part; this is the app's.

func init() {
	// From Android 10 the VPN app may ask who owns a connection
	// (ConnectionOwners), which app rules need; before, a rule never matches.
	routes.AppRules = androidSDK() >= 29
	androidKeepAlive = func() droidvpn.KeepAlive {
		if v, err := androidVPN(); err == nil {
			return v.KeepAlive()
		}
		return droidvpn.KeepAlive{}
	}
	androidApps = func() []droidvpn.App {
		if v, err := androidVPN(); err == nil {
			apps, _ := v.Apps()
			return apps
		}
		return nil
	}
	androidAppIcon = func(pkg string, px int) []byte {
		if v, err := androidVPN(); err == nil {
			return v.AppIcon(pkg, px)
		}
		return nil
	}
	androidOpen = func(screen string) bool {
		if v, err := androidVPN(); err == nil {
			return v.OpenKeepAlive(screen)
		}
		return false
	}
}

// androidSDK is the system's API level, 0 when it can't be read.
func androidSDK() int {
	out, err := exec.Command("/system/bin/getprop", "ro.build.version.sdk").Output()
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	return n
}

// platformStart starts it, once the app has started.
func platformStart(a *App) {
	v, err := androidVPN()
	if err != nil {
		return
	}
	var sub io.Closer = v.OnEvent(func(ev string) {
		go a.vpnEvent(ev) // off the main thread, where the callback runs
	})
	_ = sub // for the process's life
	s := a.settings.Get()
	androidApply(a, s)
	go a.vpnNotes(v)
}

// androidApply follows the settings: whether the VPN is wanted, which a
// restart without the window reads, and staying out of the recent apps.
func androidApply(a *App, s settings.Settings) {
	v, err := androidVPN()
	if err != nil {
		return
	}
	v.SetWanted(a.tunWanted(s), !s.NoBootStart)
	v.SetHideFromRecents(s.HideFromRecents)
	// The apps left out are the VPN's at its start: a change takes a new
	// one, which stopping the core makes (vpnCore.Wait, then the apply).
	ex := strings.Join(s.VPNExcluded, ",")
	if old := vpnExcluded.Swap(&ex); old != nil && *old != ex && vpnCoreUp.Load() {
		a.core.Stop()
	}
}

// vpnExcluded is the apps left out of the VPN as the settings last said.
var vpnExcluded atomic.Pointer[string]

// vpnEvent does what the system's side asked.
func (a *App) vpnEvent(ev string) {
	<-tookOver
	var err error
	// Revoked: the user turned the VPN off in the system's settings, or
	// another app took it. Either way it is off, as the switch says.
	s := a.settings.Get()
	failed := a.core.Status().State == core.Failed
	switch vpnEventAction(ev, a.takeoverOn(s), a.tunWanted(s), vpnCoreUp.Load(), failed) {
	case "takeover on":
		err = a.setTakeover(true)
	case "takeover off":
		err = a.setTakeover(false)
	case "apply": // the core runs another way than the settings say
		err = a.applyConfigIfChanged()
	}
	if strings.HasPrefix(ev, "mode:") {
		err = a.setMode(strings.TrimPrefix(ev, "mode:"))
	}
	if (ev == "off" || ev == "revoked") && vpnCoreUp.Load() && !a.tunWanted(a.settings.Get()) {
		// The config without the VPN was refused, and the core on it runs
		// on: off is off all the same, and the VPN goes with it.
		log.Println("android: VPN", ev+": stopping the core on it")
		a.core.Stop()
	}
	if err != nil {
		log.Println("android: VPN", ev+":", err)
		a.mon.Note("android: VPN " + ev + ": " + err.Error())
	}
}

// vpnNotes keeps the VPN's notification on the speeds and the mode, once a
// second while it is up; droidvpn shows only what changed, and nothing
// while the screen is off.
func (a *App) vpnNotes(v droidvpn.VPN) {
	for range time.Tick(time.Second) {
		if !v.Up() {
			continue
		}
		s := a.settings.Get()
		v.Notify(vpnStatus(s.Mode, s.AllowLan, !s.NoNotifySpeed, a.mon.Split()))
	}
}
