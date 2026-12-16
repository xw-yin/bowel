package main

import (
	"log"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/settings"
	"gopkg.in/yaml.v3"
)

// What the VPN cores of Android (app_android.go) and iOS (app_ios.go)
// decide, in plain Go so that the desktop's tests run it.

// renewVPNCore is Android's core.Manager.Renew: whether a running core must
// start anew to take cfg in. started is the TunKey of the config it started
// with ("" a core without the VPN), nil when not known (one taken over).
// mihomo's reload of another TUN closes the VPN's descriptor and opens it
// again by its number (core.TunKey), and a core without the descriptor
// can't take TUN up, nor one with it put it down: only a fresh start, with
// a fresh descriptor or none, gives the core the TUN cfg says.
func renewVPNCore(started *string, cfg []byte) bool {
	return started == nil || *started != core.TunKey(cfg)
}

// tunKeyAnyFD is core.TunKey without the TUN's descriptor: iOS's tunnel
// starts the core on the descriptor it finds (mobile/ios/PacketTunnel), and
// the app learns its number only once the tunnel is up (tunFD in
// app_ios.go), so the config the core started with and the next one name
// different numbers for the same device.
func tunKeyAnyFD(cfg []byte) string {
	var c map[string]any
	if yaml.Unmarshal(cfg, &c) != nil {
		return core.TunKey(cfg)
	}
	if t, ok := c["tun"].(map[string]any); ok {
		delete(t, "file-descriptor")
	}
	b, err := yaml.Marshal(c)
	if err != nil {
		return core.TunKey(cfg)
	}
	return core.TunKey(b)
}

// vpnSpawnPlan is how a core starts from a config with the VPN in it or
// not (cfgTun), when the settings now want the VPN or not: "vpn", "plain",
// or "stale", not at all (a config with the VPN that takeover went off
// since: nobody is to be asked for a VPN no one wants). settle is whether
// the config is another than the settings now make, which then apply
// again once this apply is done (settleVPN), whatever change is still to
// come: an apply under way and another's may run in either order.
func vpnSpawnPlan(cfgTun, wanted bool) (plan string, settle bool) {
	switch {
	case cfgTun && wanted:
		return "vpn", false
	case cfgTun:
		return "stale", true
	}
	return "plain", wanted
}

// vpnRefused puts takeover off where the VPN can't be had: the user said
// no to Android's dialog, or there is none to ask with. The switch then
// says what is so, and nothing asks again until the user turns it on.
func (a *App) vpnRefused() (settings.Settings, error) {
	return a.settings.Update(func(s *settings.Settings) { s.Paused = true })
}

// settleVPN applies the config again, built from the settings as they are
// now, for a core that was started from another (vpnSpawnPlan) or not at
// all (vpnRefused). Called from inside an apply, it runs once that is done.
func (a *App) settleVPN() {
	if err := a.applyConfigIfChanged(); err != nil {
		log.Println("android: VPN: apply again:", err)
		a.mon.Note("android: VPN: apply again: " + err.Error())
	}
	a.refresh()
}

// vpnEventAction is what the app does for an event of the system's side
// (droidvpn.VPN.OnEvent): "takeover on" or "takeover off", "apply" (the
// config again, which starts the core the way the settings say), or ""
// (nothing). takeover is whether the settings have takeover on, wanted
// whether they want the VPN, vpnUp whether the core running reads the
// VPN's descriptor, failed whether the core's last start failed.
func vpnEventAction(ev string, takeover, wanted, vpnUp, failed bool) string {
	switch ev {
	case "on":
		switch {
		case !wanted:
			return "takeover on"
		case !vpnUp && failed:
			// On as the settings say, but the VPN's core did not start: the
			// tile is how the user tries again. (One still starting, as
			// when the system's side started the app, is left to start.)
			return "apply"
		}
	case "off", "revoked":
		switch {
		case takeover:
			return "takeover off"
		case vpnUp:
			// Off as the settings say, yet the VPN's core runs: the tile
			// and the notification must always get the user out.
			return "apply"
		}
	}
	return ""
}
