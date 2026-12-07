package tun

import (
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"

	"github.com/oboo/moho/internal/netif"
	"github.com/oboo/moho/internal/nowindow"
)

// Gateway mode on Windows. Windows forwards per adapter: the LAN's, for
// what other devices send through this computer, and TUN's, for what the
// core sends back to them. Changing either takes an elevated process, and
// TUN's adapter is made anew at each start of the core. Windows' firewall
// also drops what the devices send to the core (DNS on port 53 among it)
// until a rule lets it in.
//
// The elevated process is already there: the launcher, which runs while
// TUN's core does (see Launch). So it does the gateway's part as well,
// and no prompt is added. The app says only whether it wants forwarding,
// by an event the launcher copies out of the app's process as it does the
// stop event (see appRef); the launcher, while the event is set, turns
// forwarding on for the LAN's adapters and TUN's, as they come, and lets
// its core in through the firewall. When the event is reset, or the
// launcher ends with its core, it puts back what it changed: forwarding
// on the adapters it turned it on for, and its rule. Forwarding changes
// only the running system's state, so a restart puts it back too.

var forward struct {
	once sync.Once
	ev   windows.Handle // manual-reset: set while the gateway wants forwarding
	want atomic.Bool
}

func forwardWanted() bool { return forward.want.Load() }

// forwardEvent is the app's event, made once and kept for every start of
// the core: what the gateway wants outlasts a restart of the core.
func forwardEvent() windows.Handle {
	forward.once.Do(func() {
		if ev, err := windows.CreateEvent(nil, 1, 0, nil); err == nil {
			forward.ev = ev
		}
	})
	return forward.ev
}

// Forward asks the launcher (or service) of TUN's core to forward between the LAN and
// TUN, or to stop. It only says so: the launcher acts within a second or
// two when it runs, and when it starts, while forwarding is wanted.
func Forward(on bool) error {
	forward.want.Store(on)
	go func() {
		_, _ = callService(serviceReq{Op: "forward", Forward: on}, 2*time.Second)
	}()
	ev := forwardEvent()
	if ev == 0 {
		return windows.ERROR_INVALID_HANDLE
	}
	if on {
		return windows.SetEvent(ev)
	}
	return windows.ResetEvent(ev)
}

func init() {
	fwdAdapters = func() []fwdAdapter {
		var out []fwdAdapter
		for _, a := range netif.Adapters() {
			out = append(out, fwdAdapter{Name: a.Name, Index: a.Index, Type: a.Type, Up: a.Up, Gateways: a.Gateways})
		}
		return out
	}
	fwdGet, fwdSet, fwdNetsh = netif.Forwarding, netif.SetForwarding, netsh
}

// startForwarder watches ev for the core at core, started with args.
func startForwarder(ev windows.Handle, core string, args []string) *forwarder {
	return newForwarder(func() bool {
		r, err := windows.WaitForSingleObject(ev, 0)
		return err == nil && r == windows.WAIT_OBJECT_0
	}, core, args)
}

// netsh runs the system's netsh with params as its command line: its own
// parser wants program="…" as written, which Go's quoting would change.
func netsh(params string) error {
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	bin := filepath.Join(sys, "netsh.exe")
	cmd := nowindow.Command(bin)
	cmd.SysProcAttr.CmdLine = `"` + bin + `" ` + params
	return cmd.Run()
}
