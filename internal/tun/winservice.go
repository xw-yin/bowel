package tun

import (
	"fmt"
	"strings"

	"github.com/oboo/moho/internal/i18n"
)

// ServiceArg is the app's first argument when it is run as or manages
// Windows' optional TUN service.
const ServiceArg = "tun-service"

// ServiceStatus describes the optional Windows TUN service.
type ServiceStatus struct {
	Supported bool
	Installed bool
	Running   bool
	Stale     bool
}

const (
	serviceRunFlag       = "--run"
	serviceInstallFlag   = "--install"
	serviceStopFlag      = "--stop"
	serviceUninstallFlag = "--uninstall"

	serviceProtoVersion = "1"
	servicePart         = "service"
)

type serviceReq struct {
	Op         string `json:"op"`
	CoreDir    string `json:"coreDir,omitempty"`
	AppPID     uint32 `json:"appPid,omitempty"`
	AppCreated uint64 `json:"appCreated,omitempty"`
	Forward    bool   `json:"forward,omitempty"`
}

type serviceResp struct {
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
	PID     int    `json:"pid,omitempty"`
	Running bool   `json:"running,omitempty"`
	Version string `json:"version,omitempty"`
}

type serviceCmd struct {
	mode    string
	name    string
	sid     string
	logPath string
}

// validSID reports whether sid looks like a Windows security identifier
// (e.g. S-1-5-21-...).
func validSID(sid string) bool {
	if len(sid) < 6 || len(sid) > 128 || !strings.HasPrefix(sid, "S-1-") {
		return false
	}
	if strings.HasSuffix(sid, "-") || strings.Contains(sid, "--") {
		return false
	}
	for i := 2; i < len(sid); i++ {
		c := sid[i]
		if (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
}

func serviceNameOf(sid string) string { return "bowel-tun-" + sid }

func pipeNameOf(sid string) string { return `\\.\pipe\bowel-tun-` + sid }

// pipeSDDL restricts the service named pipe to SYSTEM, Built-in
// Administrators, and the owning user SID.
func pipeSDDL(sid string) string {
	if !validSID(sid) {
		return ""
	}
	return "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GRGW;;;" + sid + ")"
}

// validCoreDir validates a Windows CoreDir passed over the service pipe.
func validCoreDir(dir string) bool {
	if dir == "" || strings.ContainsAny(dir, "\x00\r\n\"") {
		return false
	}
	if len(dir) < 3 {
		return false
	}
	drive := dir[0]
	if !((drive >= 'A' && drive <= 'Z') || (drive >= 'a' && drive <= 'z')) {
		return false
	}
	if dir[1] != ':' || (dir[2] != '\\' && dir[2] != '/') {
		return false
	}
	for _, seg := range strings.FieldsFunc(dir, func(r rune) bool { return r == '\\' || r == '/' }) {
		if seg == ".." {
			return false
		}
	}
	return true
}

func parseServiceArgs(args []string) (serviceCmd, bool) {
	if len(args) == 0 {
		return serviceCmd{}, false
	}
	switch args[0] {
	case serviceRunFlag:
		if len(args) != 3 || !validSID(args[2]) || args[1] != serviceNameOf(args[2]) {
			return serviceCmd{}, false
		}
		return serviceCmd{mode: serviceRunFlag, name: args[1], sid: args[2]}, true
	case serviceInstallFlag:
		if (len(args) != 3 && len(args) != 4) || !validSID(args[2]) || args[1] != serviceNameOf(args[2]) {
			return serviceCmd{}, false
		}
		var logPath string
		if len(args) == 4 {
			if args[3] == "" {
				return serviceCmd{}, false
			}
			logPath = args[3]
		}
		return serviceCmd{mode: serviceInstallFlag, name: args[1], sid: args[2], logPath: logPath}, true
	case serviceStopFlag:
		if len(args) != 2 {
			return serviceCmd{}, false
		}
		sid, ok := strings.CutPrefix(args[1], "bowel-tun-")
		if !ok || !validSID(sid) {
			return serviceCmd{}, false
		}
		return serviceCmd{mode: serviceStopFlag, name: args[1], sid: sid}, true
	case serviceUninstallFlag:
		if len(args) != 2 && len(args) != 3 {
			return serviceCmd{}, false
		}
		sid, ok := strings.CutPrefix(args[1], "bowel-tun-")
		if !ok || !validSID(sid) {
			return serviceCmd{}, false
		}
		var logPath string
		if len(args) == 3 {
			if args[2] == "" {
				return serviceCmd{}, false
			}
			logPath = args[2]
		}
		return serviceCmd{mode: serviceUninstallFlag, name: args[1], sid: sid, logPath: logPath}, true
	}
	return serviceCmd{}, false
}

// winServiceStopStep stops an existing Windows TUN service if the launcher
// is present, ignoring a missing or stopped service.
func winServiceStopStep(launcher, svcName string) Step {
	return Step{
		"(if exist ", launcher,
		` start "" /wait `, launcher,
		" " + ServiceArg + " " + serviceStopFlag + " " + svcName + " & ver >nul)",
	}
}

// winServiceRegisterStep installs (or updates) and starts the Windows TUN
// service using the protected launcher copy.
func winServiceRegisterStep(launcher, svcName, sid, log string) Step {
	return Step{
		"(echo [" + servicePart + "])>> ", log,
		` && start "" /wait `, launcher,
		" " + ServiceArg + " " + serviceInstallFlag + " " + svcName + " " + sid + " ", log,
	}
}

// winServiceUninstallStep stops and deletes the Windows TUN service.
func winServiceUninstallStep(launcher, svcName, log string) Step {
	return Step{
		"if exist ", launcher,
		` (start "" /wait `, launcher,
		" " + ServiceArg + " " + serviceUninstallFlag + " " + svcName + " ", log,
		") else (sc stop " + svcName + " >nul 2>nul & sc delete " + svcName + " >> ", log,
		" 2>&1)",
	}
}

func serviceInstallErr(code uint32, log string) error {
	inService := false
	var lines []string
	for _, line := range strings.Split(log, "\n") {
		line = strings.TrimSpace(line)
		if line == "["+servicePart+"]" {
			inService = true
			lines = nil
			continue
		}
		if inService {
			if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
				break
			}
			if line != "" {
				lines = append(lines, line)
			}
		}
	}
	if inService {
		said := clip(strings.Join(lines, " "))
		if said == "" {
			return fmt.Errorf(i18n.T("安装并启动 Windows 服务失败（退出码 %d）", "Installing and starting the Windows service failed (exit code %d)"), code)
		}
		return fmt.Errorf(i18n.T("安装并启动 Windows 服务失败（退出码 %d）：%s", "Installing and starting the Windows service failed (exit code %d): %s"), code, said)
	}
	return installErr(code, log)
}

func serviceUninstallErr(code uint32, log string) error {
	var lines []string
	for _, line := range strings.Split(log, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	said := clip(strings.Join(lines, " "))
	if said == "" {
		return fmt.Errorf(i18n.T("卸载 Windows 服务失败（退出码 %d）", "Uninstalling the Windows service failed (exit code %d)"), code)
	}
	return fmt.Errorf(i18n.T("卸载 Windows 服务失败（退出码 %d）：%s", "Uninstalling the Windows service failed (exit code %d): %s"), code, said)
}
