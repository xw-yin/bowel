//go:build android

package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/netproxy"
	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/devnet"
	"github.com/oboo/moho/internal/i18n"
)

// lockCore makes every listener of the core ask for a login (droidlock.go)
// and gives the app's own clients that login: the location and speed
// probes, and its requests (providers, rule sets, updates), which go by the
// core's selfListener while the core runs. The VPN leaves the app out, so
// without it they would go direct, where GitHub and the like are often out
// of reach. The password is new each run: a core this run starts is given
// it with the config. One that outlived the last run (platformTakeOver) has
// its own, kept with its ports, so that its listeners stay as they are.
func lockCore(a *App) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err) // no randomness: no lock worth having
	}
	l := droidLock{Pass: hex.EncodeToString(b)}
	if core.Left(a.core.Dir) != 0 {
		cfg, _ := os.ReadFile(a.core.ConfigPath())
		if left, probe, ok := lockOf(cfg); ok {
			l, a.probePort = left, probe
		}
	}
	for range 5 {
		if l.SelfPort != 0 {
			break
		}
		p, err := core.FreePort()
		if err == nil && p != a.probePort {
			l.SelfPort = p
			break
		}
	}
	if l.SelfPort == 0 {
		log.Println("android: no port for the app's own requests: they go direct")
	}
	coreFinish = func(cfg map[string]any) error { return lockListeners(cfg, l) }
	login := url.UserPassword(droidUser, l.Pass)
	a.loc.Login = func() *url.Userinfo { return login }
	if l.SelfPort == 0 {
		return
	}
	via := &url.URL{Scheme: "http", User: login, Host: "127.0.0.1:" + strconv.Itoa(l.SelfPort)}
	tr := netproxy.Transport().Clone()
	tr.Proxy = func(req *http.Request) (*url.URL, error) {
		// A tailnet machine (a subscription on a Headscale box, say) is
		// reached only by the core's node: without it, say why at once
		// rather than wait out the timeout, as the Flutter app did.
		if t := a.settings.Get().Tailnet; devnet.InTailnet(req.URL.Hostname(), t.Domain) {
			switch {
			case !t.On:
				return nil, errors.New(i18n.T("这个地址在 tailnet 里：先在设置里打开内置 Tailscale",
					"This address is on a tailnet: turn on the built-in Tailscale in Settings first"))
			case a.core.Status().State != core.Running:
				return nil, errors.New(i18n.T("这个地址在 tailnet 里：先开启 VPN", "This address is on a tailnet: turn the VPN on first"))
			}
			return via, nil
		}
		if h := req.URL.Hostname(); h == "" || loopbackAddr(h) || a.core.Status().State != core.Running {
			return nil, nil // this phone's own, or no core to go by
		}
		return via, nil
	}
	// The core not answering: direct (directWhenProxyIsDown).
	a.http.Transport = directWhenProxyIsDown(tr)
	mygo.Updater.SetHTTPClient(a.http)
}
