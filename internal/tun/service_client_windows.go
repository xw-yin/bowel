//go:build windows

package tun

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"

	"github.com/oboo/moho/internal/i18n"
)

func serviceName() string     { return serviceNameOf(userSID()) }
func servicePipeName() string { return pipeNameOf(userSID()) }

// queryServiceStatus checks the Windows Service Control Manager with
// read-only permissions so non-elevated callers do not get access denied.
func queryServiceStatus(name string) (installed, running bool) {
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return false, false
	}
	defer windows.CloseServiceHandle(scm)

	namePtr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return false, false
	}
	svcH, err := windows.OpenService(scm, namePtr, windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return false, false
	}
	defer windows.CloseServiceHandle(svcH)

	var st windows.SERVICE_STATUS
	if err := windows.QueryServiceStatus(svcH, &st); err != nil {
		return true, false
	}
	return true, st.CurrentState == windows.SERVICE_RUNNING
}

type filePairKey struct{ a, b string }

type filePairCacheEntry struct {
	sizeA, sizeB int64
	modA, modB   int64
	same         bool
}

var sameFileCache struct {
	mu      sync.Mutex
	entries map[filePairKey]filePairCacheEntry
}

// sameFileCached checks whether a and b hold identical bytes, caching the
// comparison by each file's size and modification timestamp so repeated
// background polls avoid re-reading tens of megabytes from disk.
func sameFileCached(a, b string) bool {
	sa, erra := os.Stat(a)
	sb, errb := os.Stat(b)
	if erra != nil || errb != nil {
		return false
	}
	if sa.Size() != sb.Size() {
		return false
	}
	key := filePairKey{a: a, b: b}
	cur := filePairCacheEntry{
		sizeA: sa.Size(),
		sizeB: sb.Size(),
		modA:  sa.ModTime().UnixNano(),
		modB:  sb.ModTime().UnixNano(),
	}
	sameFileCache.mu.Lock()
	if ent, ok := sameFileCache.entries[key]; ok &&
		ent.sizeA == cur.sizeA && ent.sizeB == cur.sizeB &&
		ent.modA == cur.modA && ent.modB == cur.modB {
		sameFileCache.mu.Unlock()
		return ent.same
	}
	sameFileCache.mu.Unlock()

	same := sameFile(a, b)
	cur.same = same
	sameFileCache.mu.Lock()
	if sameFileCache.entries == nil {
		sameFileCache.entries = map[filePairKey]filePairCacheEntry{}
	}
	sameFileCache.entries[key] = cur
	sameFileCache.mu.Unlock()
	return same
}

// serviceCurrent checks whether the protected core and launcher copies
// match the running app and bundled core, regardless of whether the core
// is currently running.
func serviceCurrent(bin, src string) bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	b, err := os.ReadFile(markPath(bin))
	return err == nil && strings.TrimSpace(string(b)) == markText && guarded(bin) &&
		sameFileCached(src, bin) && sameFileCached(exe, launcherPath(bin))
}

// ServiceState reports the current installation and runtime status of
// Windows' optional TUN service.
func ServiceState(bundled, dst string) ServiceStatus {
	st := ServiceStatus{Supported: true}
	st.Installed, st.Running = queryServiceStatus(serviceName())
	if st.Installed {
		st.Stale = !serviceCurrent(dst, bundled)
	}
	return st
}

func callService(req serviceReq, timeout time.Duration) (serviceResp, error) {
	pipePtr, err := windows.UTF16PtrFromString(servicePipeName())
	if err != nil {
		return serviceResp{}, err
	}
	deadline := time.Now().Add(timeout)
	var pipe windows.Handle
	for {
		h, openErr := windows.CreateFile(pipePtr, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, 0, 0)
		if openErr == nil {
			pipe = h
			break
		}
		if !errors.Is(openErr, windows.ERROR_PIPE_BUSY) || time.Now().After(deadline) {
			return serviceResp{}, openErr
		}
		time.Sleep(25 * time.Millisecond)
	}
	defer windows.CloseHandle(pipe)

	payload, err := json.Marshal(req)
	if err != nil {
		return serviceResp{}, err
	}
	payload = append(payload, '\n')
	for len(payload) > 0 {
		var n uint32
		if err := windows.WriteFile(pipe, payload, &n, nil); err != nil {
			return serviceResp{}, err
		}
		payload = payload[n:]
	}

	var raw []byte
	buf := make([]byte, 4096)
	for len(raw) < 16384 {
		var n uint32
		err := windows.ReadFile(pipe, buf, &n, nil)
		if n > 0 {
			raw = append(raw, buf[:n]...)
			if i := bytes.IndexByte(raw, '\n'); i >= 0 {
				raw = raw[:i]
				break
			}
		}
		if err != nil {
			if len(raw) > 0 && errors.Is(err, windows.ERROR_BROKEN_PIPE) {
				break
			}
			return serviceResp{}, err
		}
	}

	var resp serviceResp
	if err := json.Unmarshal(bytes.TrimSpace(raw), &resp); err != nil {
		return serviceResp{}, err
	}
	return resp, nil
}

func servicePing() bool {
	resp, err := callService(serviceReq{Op: "ping"}, 1500*time.Millisecond)
	return err == nil && resp.OK
}

// spawnViaService tries to launch the TUN core through the installed
// Windows service without triggering UAC. used is true when the service
// handled (or attempted to handle) the launch; false means fall back to UAC.
func spawnViaService(bin string) (*Task, bool, error) {
	if !guarded(bin) {
		return nil, false, nil
	}
	if _, err := os.Stat(bin); err != nil {
		return nil, false, nil
	}
	if !servicePing() {
		return nil, false, nil
	}

	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(windows.CurrentProcess(), &created, &exited, &kernel, &user); err != nil {
		return nil, false, nil
	}
	resp, err := callService(serviceReq{
		Op:         "start",
		CoreDir:    CoreDir,
		AppPID:     windows.GetCurrentProcessId(),
		AppCreated: filetime(created),
		Forward:    forwardWanted(),
	}, 15*time.Second)
	if err != nil {
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
			return nil, false, nil
		}
		return nil, true, fmt.Errorf(i18n.T("服务模式启动 TUN 内核失败：%s", "TUN service couldn't start the core: %s"), err)
	}
	if !resp.OK || resp.PID <= 0 {
		msg := resp.Error
		if msg == "" {
			msg = "unknown error"
		}
		return nil, true, fmt.Errorf(i18n.T("服务模式启动 TUN 内核失败：%s", "TUN service couldn't start the core: %s"), msg)
	}

	t := &Task{
		exe:        filepath.Base(bin),
		pid:        resp.PID,
		viaService: true,
		done:       make(chan struct{}),
		stopCh:     make(chan struct{}),
	}
	if h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(resp.PID)); err == nil {
		t.proc = h
	}
	return t, true, nil
}

// InstallService copies the current app and bundled core into the
// protected TUN directory, registers (or updates) the Windows TUN service,
// and starts it under a single UAC prompt.
func InstallService(src, dst string) error {
	sid := userSID()
	if !validSID(sid) {
		return errors.New("could not determine user SID")
	}
	step, err := InstallStep(src, dst)
	if err != nil {
		return err
	}
	log := installLogPath()
	steps := []Step{
		winServiceStopStep(launcherPath(dst), serviceName()),
		step,
		winServiceRegisterStep(launcherPath(dst), serviceName(), sid, log),
	}
	code, said, err := runAdminWithPrompt(steps, log, true)
	if err != nil {
		return err
	}
	if code != 0 {
		return serviceInstallErr(code, said)
	}
	_ = os.Remove(log)
	return nil
}

// UninstallService stops and removes the Windows TUN service under a single
// UAC prompt, keeping the fallback per-start copy intact if present.
func UninstallService(dst string) error {
	dir := stageDir("")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	log := installLogPath()
	if err := os.WriteFile(log, nil, 0o600); err != nil {
		return err
	}
	steps := []Step{winServiceUninstallStep(launcherPath(dst), serviceName(), log)}
	code, said, err := runAdminWithPrompt(steps, log, false)
	if err != nil {
		return err
	}
	if code != 0 {
		return serviceUninstallErr(code, said)
	}
	_ = os.Remove(log)
	return nil
}

func runAdminWithPrompt(steps []Step, log string, clearOnFail bool) (uint32, string, error) {
	sh, err := winScript(steps)
	if err != nil {
		if clearOnFail {
			clearStage()
		}
		return 0, "", err
	}
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		if clearOnFail {
			clearStage()
		}
		return 0, "", err
	}

	owner, answered := uintptr(0), func() {}
	if OnPrompt != nil {
		owner, answered = OnPrompt()
	}
	h, err := shellRunas(filepath.Join(sys, "cmd.exe"), `/d /s /c "`+sh+`"`, "", owner)
	answered()
	if err != nil {
		if log != "" {
			_ = os.Remove(log)
		}
		if clearOnFail {
			clearStage()
		}
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return 0, "", ErrCanceled
		}
		return 0, "", fmt.Errorf(i18n.T("授权失败：%s", "Authorization failed: %s"), err)
	}
	defer windows.CloseHandle(h)

	if _, err := windows.WaitForSingleObject(h, windows.INFINITE); err != nil {
		return 0, "", err
	}
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return 0, "", err
	}
	if code != 0 {
		var said []byte
		if log != "" {
			said, _ = os.ReadFile(log)
		}
		if clearOnFail {
			clearStage()
		}
		return code, consoleText(said), nil
	}
	return 0, "", nil
}
