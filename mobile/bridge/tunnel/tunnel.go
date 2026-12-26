// Copyright (c) 2026 Oboo Cheng
// SPDX-License-Identifier: GPL-3.0-only

// Package tunnel runs mihomo as a library inside the iOS packet tunnel
// extension. It reads the config.yaml the app wrote into the App Group
// folder, points the core's TUN at the utun descriptor the system gave the
// extension and serves the controller on a unix socket in the same folder.
//
// It is a package of its own so the extension links mihomo and the app does
// not: gomobile builds one framework for each.
package tunnel

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"sync"
	"time"

	"github.com/metacubex/mihomo/component/iface"
	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub"
	"github.com/metacubex/mihomo/hub/executor"
	"github.com/metacubex/mihomo/tunnel/statistic"
	"gopkg.in/yaml.v3"
)

var (
	mu      sync.Mutex
	running bool
)

// SocketName is the controller's socket, in the App Group folder.
const SocketName = "c.sock"

const tunFDFile = "tun.fd"

// Start blocks until the core is up, or returns why it could not start.
// memLimitMB bounds the Go heap softly; 0 leaves it alone.
func Start(dir string, fd int32, memLimitMB int32) error {
	mu.Lock()
	defer mu.Unlock()
	if running {
		return fmt.Errorf("already running")
	}
	if memLimitMB > 0 {
		debug.SetMemoryLimit(int64(memLimitMB) << 20)
	}
	debug.SetGCPercent(50)

	raw, err := os.ReadFile(filepath.Join(dir, "config.yaml"))
	if err != nil {
		return err
	}
	var cfg map[string]any
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return err
	}
	tun, _ := cfg["tun"].(map[string]any)
	if tun == nil {
		return fmt.Errorf("config has no tun section")
	}
	tun["file-descriptor"] = int(fd)
	// The app names the same descriptor when it reloads the config.
	if err := os.WriteFile(filepath.Join(dir, tunFDFile), []byte(strconv.Itoa(int(fd))), 0o600); err != nil {
		return err
	}
	patched, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}

	C.SetHomeDir(dir)
	sock := filepath.Join(dir, SocketName)
	// The MyGo app's config names the socket its core manager reaches the
	// core by (core.Manager.ControllerFields); the Flutter app's names none.
	if s, _ := cfg["external-controller-unix"].(string); s != "" {
		sock = s
	}
	_ = os.Remove(sock)
	prepareSites(patched)
	if err := hub.Parse(patched, hub.WithExternalControllerUnix(sock)); err != nil {
		return err
	}
	running = true
	// What reading the config took, before the first connections come.
	FreeMemory()
	return nil
}

// Stop shuts the core down.
func Stop() {
	mu.Lock()
	defer mu.Unlock()
	if !running {
		return
	}
	executor.Shutdown()
	running = false
}

// NetworkChanged drops what belongs to the network the device left: the
// connections, whose sockets are bound to its address and would only time
// out, and the resolvers' own. Apps see theirs closed and connect again. The
// core does the same itself where it watches the interfaces, which it does
// only for a TUN it routes to (auto-detect-interface), not for this one.
func NetworkChanged() {
	mu.Lock()
	defer mu.Unlock()
	if !running {
		return
	}
	iface.FlushCache()
	resolver.ResetConnection()
	statistic.DefaultManager.Range(func(c statistic.Tracker) bool {
		_ = c.Close()
		return true
	})
}

// Woke drops the resolvers' connections, which a server or a NAT gives up
// during a long sleep without the device hearing of it. The apps' are left:
// one that lived through it is worth keeping.
func Woke() {
	mu.Lock()
	defer mu.Unlock()
	if running {
		resolver.ResetConnection()
	}
}

// FreeMemory returns what the Go runtime can give back to the system. The
// extension calls it when the system warns about memory, when it nears its
// own limit, and before the device sleeps.
func FreeMemory() {
	forgetSiteDomains()
	debug.FreeOSMemory()
}

// GoStats describes the Go runtime's memory, as "heapInuse sys goroutines"
// in KiB, KiB and a count.
func GoStats() string {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return fmt.Sprintf("%d %d %d %d", m.HeapInuse>>10, m.Sys>>10, runtime.NumGoroutine(), time.Now().UnixMilli())
}
