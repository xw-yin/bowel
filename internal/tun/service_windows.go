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
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/oboo/moho/internal/nowindow"
)

// ServiceSupported is whether this OS offers the optional Windows TUN service.
const ServiceSupported = true

const pipeRejectRemoteClients = 0x00000008 // PIPE_REJECT_REMOTE_CLIENTS

// RunService handles the Windows TUN service entry point (`bowel.exe tun-service ...`).
func RunService(args []string) int {
	cmd, ok := parseServiceArgs(args)
	if !ok {
		return launchBadArgs
	}
	switch cmd.mode {
	case serviceRunFlag:
		if err := svc.Run(cmd.name, newTunService(cmd.name, cmd.sid)); err != nil {
			return 1
		}
		return 0
	case serviceInstallFlag:
		if err := mgrInstallService(cmd.name, cmd.sid); err != nil {
			appendServiceLog(cmd.logPath, err.Error())
			return 1
		}
		return 0
	case serviceStopFlag:
		_ = mgrStopService(cmd.name)
		return 0
	case serviceUninstallFlag:
		if err := mgrUninstallService(cmd.name); err != nil {
			appendServiceLog(cmd.logPath, err.Error())
			return 1
		}
		return 0
	}
	return launchBadArgs
}

func appendServiceLog(path, msg string) {
	if path == "" || msg == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(msg + "\r\n")
}

func mgrInstallService(name, sid string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()

	const (
		displayName = "Bowel TUN Service"
		description = "Runs the Bowel mihomo TUN core without per-start UAC prompts"
	)
	s, err := m.OpenService(name)
	if err == nil {
		defer s.Close()
		_ = stopServiceSync(s, 10*time.Second)
		cfg, cfgErr := s.Config()
		if cfgErr != nil {
			cfg = mgr.Config{}
		}
		cfg.StartType = mgr.StartAutomatic
		cfg.DisplayName = displayName
		cfg.Description = description
		cfg.ServiceStartName = "LocalSystem"
		cfg.BinaryPathName = windows.ComposeCommandLine([]string{self, ServiceArg, serviceRunFlag, name, sid})
		if err := s.UpdateConfig(cfg); err != nil {
			return err
		}
	} else {
		cfg := mgr.Config{
			StartType:        mgr.StartAutomatic,
			DisplayName:      displayName,
			Description:      description,
			ServiceStartName: "LocalSystem",
		}
		s, err = m.CreateService(name, self, cfg, ServiceArg, serviceRunFlag, name, sid)
		if err != nil {
			return err
		}
		defer s.Close()
	}

	if err := s.Start(); err != nil {
		st, qerr := s.Query()
		if qerr != nil || st.State != svc.Running {
			return err
		}
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		st, err := s.Query()
		if err == nil && st.State == svc.Running {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("service %s did not reach running state", name)
}

func mgrStopService(name string) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(name)
	if err != nil {
		if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return nil
		}
		return err
	}
	defer s.Close()
	return stopServiceSync(s, 10*time.Second)
}

func mgrUninstallService(name string) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(name)
	if err != nil {
		if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return nil
		}
		return err
	}
	defer s.Close()
	_ = stopServiceSync(s, 10*time.Second)
	if err := s.Delete(); err != nil && !errors.Is(err, windows.ERROR_SERVICE_MARKED_FOR_DELETE) {
		return err
	}
	return nil
}

func stopServiceSync(s *mgr.Service, timeout time.Duration) error {
	st, err := s.Query()
	if err == nil && st.State == svc.Stopped {
		return nil
	}
	if _, err := s.Control(svc.Stop); err != nil {
		st, qerr := s.Query()
		if qerr == nil && st.State == svc.Stopped {
			return nil
		}
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		st, err := s.Query()
		if err != nil || st.State == svc.Stopped {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("service did not stop within %s", timeout)
}

type serviceCore struct {
	pid    int
	stopEv windows.Handle
	done   chan struct{}
}

type tunService struct {
	name    string
	sid     string
	self    string
	coreBin string

	mu          sync.Mutex
	active      *serviceCore
	wantForward atomic.Bool
}

func newTunService(name, sid string) *tunService {
	self, _ := os.Executable()
	coreBin := ""
	if self != "" {
		coreBin = filepath.Join(filepath.Dir(self), "mihomo.exe")
	}
	return &tunService{name: name, sid: sid, self: self, coreBin: coreBin}
}

func (srv *tunService) Execute(_ []string, r <-chan svc.ChangeRequest, s chan<- svc.Status) (bool, uint32) {
	const accepts = svc.AcceptStop | svc.AcceptShutdown
	s <- svc.Status{State: svc.StartPending}

	stopEv, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		s <- svc.Status{State: svc.Stopped}
		return false, 1
	}
	pipeDone := make(chan struct{})
	go func() {
		defer close(pipeDone)
		srv.servePipe(stopEv)
	}()

	s <- svc.Status{State: svc.Running, Accepts: accepts}

	for c := range r {
		switch c.Cmd {
		case svc.Interrogate:
			s <- c.CurrentStatus
		case svc.Stop, svc.Shutdown:
			s <- svc.Status{State: svc.StopPending}
			_ = windows.SetEvent(stopEv)
			srv.stopCore()
			<-pipeDone
			_ = windows.CloseHandle(stopEv)
			s <- svc.Status{State: svc.Stopped}
			return false, 0
		}
	}
	_ = windows.SetEvent(stopEv)
	srv.stopCore()
	<-pipeDone
	_ = windows.CloseHandle(stopEv)
	s <- svc.Status{State: svc.Stopped}
	return false, 0
}

func (srv *tunService) servePipe(stopEv windows.Handle) {
	sddl := pipeSDDL(srv.sid)
	if sddl == "" {
		return
	}
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return
	}
	sa := windows.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
		SecurityDescriptor: sd,
	}
	namePtr, err := windows.UTF16PtrFromString(pipeNameOf(srv.sid))
	if err != nil {
		return
	}

	for {
		ev, err := windows.WaitForSingleObject(stopEv, 0)
		if err == nil && ev == windows.WAIT_OBJECT_0 {
			return
		}
		pipe, err := windows.CreateNamedPipe(
			namePtr,
			windows.PIPE_ACCESS_DUPLEX|windows.FILE_FLAG_OVERLAPPED,
			windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_WAIT|pipeRejectRemoteClients,
			4,
			16384,
			16384,
			0,
			&sa,
		)
		if err != nil {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		connected, stopNow := waitPipeConnect(pipe, stopEv)
		if stopNow {
			_ = windows.CloseHandle(pipe)
			return
		}
		if !connected {
			_ = windows.CloseHandle(pipe)
			continue
		}
		srv.handleConn(pipe, stopEv)
	}
}

func waitPipeConnect(pipe, stopEv windows.Handle) (connected, stopNow bool) {
	ovEv, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return false, false
	}
	defer windows.CloseHandle(ovEv)
	ov := windows.Overlapped{HEvent: ovEv}
	err = windows.ConnectNamedPipe(pipe, &ov)
	switch {
	case err == nil || errors.Is(err, windows.ERROR_PIPE_CONNECTED):
		return true, false
	case !errors.Is(err, windows.ERROR_IO_PENDING):
		return false, false
	}
	w, err := windows.WaitForMultipleObjects([]windows.Handle{ovEv, stopEv}, false, windows.INFINITE)
	if err != nil || w == windows.WAIT_OBJECT_0+1 {
		_ = windows.CancelIoEx(pipe, &ov)
		return false, true
	}
	var dummy uint32
	if err := windows.GetOverlappedResult(pipe, &ov, &dummy, false); err != nil && !errors.Is(err, windows.ERROR_PIPE_CONNECTED) {
		return false, false
	}
	return true, false
}

func (srv *tunService) handleConn(pipe, stopEv windows.Handle) {
	defer func() {
		_ = windows.FlushFileBuffers(pipe)
		_ = windows.DisconnectNamedPipe(pipe)
		_ = windows.CloseHandle(pipe)
	}()

	raw, err := readPipeLine(pipe, stopEv, 5*time.Second)
	if err != nil {
		return
	}
	var req serviceReq
	if err := json.Unmarshal(raw, &req); err != nil {
		writePipeResp(pipe, stopEv, serviceResp{Error: "invalid request", Version: serviceProtoVersion})
		return
	}
	var resp serviceResp
	switch req.Op {
	case "ping":
		resp = serviceResp{OK: true, Version: serviceProtoVersion}
	case "status":
		resp = srv.handleStatus()
	case "start":
		resp = srv.handleStart(req)
	case "stop":
		resp = srv.handleStop()
	case "forward":
		resp = srv.handleForward(req.Forward)
	default:
		resp = serviceResp{Error: "unknown op", Version: serviceProtoVersion}
	}
	writePipeResp(pipe, stopEv, resp)
}

func readPipeLine(pipe, stopEv windows.Handle, timeout time.Duration) ([]byte, error) {
	ovEv, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(ovEv)

	deadline := time.Now().Add(timeout)
	var line []byte
	buf := make([]byte, 4096)
	for len(line) < 16384 {
		rem := time.Until(deadline)
		if rem <= 0 {
			return nil, errors.New("pipe read timeout")
		}
		_ = windows.ResetEvent(ovEv)
		ov := windows.Overlapped{HEvent: ovEv}
		var n uint32
		err := windows.ReadFile(pipe, buf, &n, &ov)
		if errors.Is(err, windows.ERROR_IO_PENDING) {
			ms := uint32(rem / time.Millisecond)
			if ms == 0 {
				ms = 1
			}
			w, werr := windows.WaitForMultipleObjects([]windows.Handle{ovEv, stopEv}, false, ms)
			if werr != nil || w != windows.WAIT_OBJECT_0 {
				_ = windows.CancelIoEx(pipe, &ov)
				return nil, errors.New("pipe read canceled")
			}
			err = windows.GetOverlappedResult(pipe, &ov, &n, false)
		}
		if n > 0 {
			line = append(line, buf[:n]...)
			if i := bytes.IndexByte(line, '\n'); i >= 0 {
				return bytes.TrimSpace(line[:i]), nil
			}
		}
		if err != nil {
			if len(line) > 0 && errors.Is(err, windows.ERROR_BROKEN_PIPE) {
				return bytes.TrimSpace(line), nil
			}
			return nil, err
		}
	}
	return nil, errors.New("request too large")
}

func writePipeResp(pipe, stopEv windows.Handle, resp serviceResp) {
	b, err := json.Marshal(resp)
	if err != nil {
		return
	}
	b = append(b, '\n')
	ovEv, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return
	}
	defer windows.CloseHandle(ovEv)

	for len(b) > 0 {
		_ = windows.ResetEvent(ovEv)
		ov := windows.Overlapped{HEvent: ovEv}
		var n uint32
		err := windows.WriteFile(pipe, b, &n, &ov)
		if errors.Is(err, windows.ERROR_IO_PENDING) {
			w, werr := windows.WaitForMultipleObjects([]windows.Handle{ovEv, stopEv}, false, 5000)
			if werr != nil || w != windows.WAIT_OBJECT_0 {
				_ = windows.CancelIoEx(pipe, &ov)
				return
			}
			err = windows.GetOverlappedResult(pipe, &ov, &n, false)
		}
		if err != nil {
			return
		}
		b = b[n:]
	}
}

func (srv *tunService) handleStatus() serviceResp {
	srv.mu.Lock()
	sc := srv.active
	srv.mu.Unlock()
	if sc == nil {
		return serviceResp{OK: true, Running: false, Version: serviceProtoVersion}
	}
	return serviceResp{OK: true, PID: sc.pid, Running: true, Version: serviceProtoVersion}
}

func (srv *tunService) handleForward(on bool) serviceResp {
	srv.wantForward.Store(on)
	return srv.handleStatus()
}

func (srv *tunService) handleStop() serviceResp {
	srv.stopCore()
	return serviceResp{OK: true, Running: false, Version: serviceProtoVersion}
}

func (srv *tunService) stopCore() {
	srv.mu.Lock()
	sc := srv.active
	srv.mu.Unlock()
	if sc == nil {
		return
	}
	_ = windows.SetEvent(sc.stopEv)
	<-sc.done
}

func (srv *tunService) handleStart(req serviceReq) serviceResp {
	if srv.coreBin == "" {
		return serviceResp{Error: "missing core binary path", Version: serviceProtoVersion}
	}
	if _, err := os.Stat(srv.coreBin); err != nil {
		return serviceResp{Error: fmt.Sprintf("missing core binary: %v", err), Version: serviceProtoVersion}
	}
	if !validCoreDir(req.CoreDir) {
		return serviceResp{Error: "invalid core directory", Version: serviceProtoVersion}
	}
	cfgPath := filepath.Join(req.CoreDir, "config.yaml")
	fi, err := os.Stat(cfgPath)
	if err != nil || !fi.Mode().IsRegular() {
		return serviceResp{Error: "missing config.yaml in core directory", Version: serviceProtoVersion}
	}
	appH, err := srv.openVerifiedApp(req.AppPID, req.AppCreated)
	if err != nil {
		return serviceResp{Error: err.Error(), Version: serviceProtoVersion}
	}

	srv.stopCore()

	for _, old := range []string{srv.coreBin + ".old", srv.self + ".old"} {
		_ = os.Remove(old)
	}

	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		_ = windows.CloseHandle(appH)
		return serviceResp{Error: fmt.Sprintf("CreateJobObject: %v", err), Version: serviceProtoVersion}
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE},
	}
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		_ = windows.CloseHandle(job)
		_ = windows.CloseHandle(appH)
		return serviceResp{Error: fmt.Sprintf("SetInformationJobObject: %v", err), Version: serviceProtoVersion}
	}

	coreStopEv, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		_ = windows.CloseHandle(job)
		_ = windows.CloseHandle(appH)
		return serviceResp{Error: fmt.Sprintf("CreateEvent: %v", err), Version: serviceProtoVersion}
	}

	args := []string{"-d", req.CoreDir, "-f", cfgPath}
	cmd := nowindow.Command(srv.coreBin, args...)
	cmd.Dir = req.CoreDir
	if err := cmd.Start(); err != nil {
		_ = windows.CloseHandle(coreStopEv)
		_ = windows.CloseHandle(job)
		_ = windows.CloseHandle(appH)
		return serviceResp{Error: fmt.Sprintf("start core: %v", err), Version: serviceProtoVersion}
	}

	pid := cmd.Process.Pid
	procH, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_TERMINATE|windows.PROCESS_SET_QUOTA, false, uint32(pid))
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		_ = windows.CloseHandle(coreStopEv)
		_ = windows.CloseHandle(job)
		_ = windows.CloseHandle(appH)
		return serviceResp{Error: fmt.Sprintf("OpenProcess core: %v", err), Version: serviceProtoVersion}
	}
	if err := windows.AssignProcessToJobObject(job, procH); err != nil {
		_ = windows.TerminateProcess(procH, 1)
		_ = cmd.Wait()
		_ = windows.CloseHandle(procH)
		_ = windows.CloseHandle(coreStopEv)
		_ = windows.CloseHandle(job)
		_ = windows.CloseHandle(appH)
		return serviceResp{Error: fmt.Sprintf("AssignProcessToJobObject: %v", err), Version: serviceProtoVersion}
	}

	srv.wantForward.Store(req.Forward)
	fwd := newForwarder(srv.wantForward.Load, srv.coreBin, args)
	sc := &serviceCore{pid: pid, stopEv: coreStopEv, done: make(chan struct{})}

	srv.mu.Lock()
	srv.active = sc
	srv.mu.Unlock()

	go func() {
		defer close(sc.done)
		defer func() {
			fwd.stop()
			_ = windows.CloseHandle(procH)
			_ = windows.CloseHandle(appH)
			_ = windows.CloseHandle(coreStopEv)
			_ = windows.CloseHandle(job)
			srv.mu.Lock()
			if srv.active == sc {
				srv.active = nil
			}
			srv.mu.Unlock()
		}()

		ev, werr := windows.WaitForMultipleObjects([]windows.Handle{procH, appH, coreStopEv}, false, windows.INFINITE)
		if werr != nil || ev != windows.WAIT_OBJECT_0 {
			_ = windows.TerminateProcess(procH, 1)
			_, _ = windows.WaitForSingleObject(procH, 5000)
		}
		_ = cmd.Wait()
	}()

	return serviceResp{OK: true, PID: pid, Running: true, Version: serviceProtoVersion}
}

func (srv *tunService) openVerifiedApp(pid uint32, wantCreated uint64) (windows.Handle, error) {
	if pid == 0 || wantCreated == 0 {
		return 0, errors.New("missing caller process identity")
	}
	const access = windows.SYNCHRONIZE | windows.PROCESS_QUERY_LIMITED_INFORMATION
	proc, err := windows.OpenProcess(access, false, pid)
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) && enableDebug() == nil {
		proc, err = windows.OpenProcess(access, false, pid)
	}
	if err != nil {
		return 0, fmt.Errorf("cannot open caller process: %w", err)
	}

	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(proc, &created, &exited, &kernel, &user); err != nil || filetime(created) != wantCreated {
		_ = windows.CloseHandle(proc)
		return 0, errors.New("caller process identity mismatch")
	}

	var tok windows.Token
	if err := windows.OpenProcessToken(proc, windows.TOKEN_QUERY, &tok); err != nil {
		_ = windows.CloseHandle(proc)
		return 0, fmt.Errorf("cannot inspect caller token: %w", err)
	}
	u, err := tok.GetTokenUser()
	_ = tok.Close()
	if err != nil {
		_ = windows.CloseHandle(proc)
		return 0, fmt.Errorf("cannot read caller SID: %w", err)
	}
	sid := u.User.Sid.String()
	if !strings.EqualFold(sid, srv.sid) && sid != "S-1-5-32-544" && sid != "S-1-5-18" {
		_ = windows.CloseHandle(proc)
		return 0, errors.New("caller SID is not authorized for this service")
	}
	return proc, nil
}
