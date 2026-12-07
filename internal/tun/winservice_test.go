package tun

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/oboo/moho/internal/i18n"
)

func TestValidSID(t *testing.T) {
	for _, good := range []string{
		"S-1-5-18",
		"S-1-5-21-1234567890-987654321-111222333-1001",
	} {
		if !validSID(good) {
			t.Errorf("validSID(%q) = false, want true", good)
		}
	}
	for _, bad := range []string{
		"",
		"user",
		"S-1-",
		"S-2-5-18",
		"S-1-5--18",
		"S-1-5-18-",
		"S-1-5-18 & calc",
		`S-1-5-18"`,
		"../S-1-5-18",
	} {
		if validSID(bad) {
			t.Errorf("validSID(%q) = true, want false", bad)
		}
	}
}

func TestServiceNamesAndSDDL(t *testing.T) {
	const sid = "S-1-5-21-100-200-300-1001"
	if got := serviceNameOf(sid); got != "bowel-tun-"+sid {
		t.Errorf("serviceNameOf = %q", got)
	}
	if got := pipeNameOf(sid); got != `\\.\pipe\bowel-tun-`+sid {
		t.Errorf("pipeNameOf = %q", got)
	}
	sddl := pipeSDDL(sid)
	if !strings.Contains(sddl, "(A;;GA;;;SY)") || !strings.Contains(sddl, "(A;;GA;;;BA)") || !strings.Contains(sddl, "(A;;GRGW;;;"+sid+")") {
		t.Errorf("unexpected SDDL: %q", sddl)
	}
	if pipeSDDL("invalid") != "" {
		t.Error("pipeSDDL allowed invalid SID")
	}
}

func TestValidCoreDir(t *testing.T) {
	for _, good := range []string{
		`C:\Users\alice\AppData\Roaming\bowel\core`,
		`D:/bowel/core`,
	} {
		if !validCoreDir(good) {
			t.Errorf("validCoreDir(%q) = false, want true", good)
		}
	}
	for _, bad := range []string{
		"",
		`core`,
		`\ProgramData\bowel`,
		`\\server\share\core`,
		`C:\Users\alice\..\other`,
		"C:\\bowel\\core\n",
		`C:\bowel\"core`,
		"C:\\bowel\\core\x00",
	} {
		if validCoreDir(bad) {
			t.Errorf("validCoreDir(%q) = true, want false", bad)
		}
	}
}

func TestParseServiceArgs(t *testing.T) {
	const sid = "S-1-5-21-1-2-3-1001"
	const name = "bowel-tun-" + sid

	cmd, ok := parseServiceArgs([]string{serviceRunFlag, name, sid})
	if !ok || cmd.mode != serviceRunFlag || cmd.name != name || cmd.sid != sid {
		t.Fatalf("run: ok=%v cmd=%+v", ok, cmd)
	}
	cmd, ok = parseServiceArgs([]string{serviceInstallFlag, name, sid, `C:\Temp\install.log`})
	if !ok || cmd.mode != serviceInstallFlag || cmd.logPath != `C:\Temp\install.log` {
		t.Fatalf("install: ok=%v cmd=%+v", ok, cmd)
	}
	cmd, ok = parseServiceArgs([]string{serviceStopFlag, name})
	if !ok || cmd.mode != serviceStopFlag || cmd.sid != sid {
		t.Fatalf("stop: ok=%v cmd=%+v", ok, cmd)
	}
	cmd, ok = parseServiceArgs([]string{serviceUninstallFlag, name, `C:\Temp\uninstall.log`})
	if !ok || cmd.mode != serviceUninstallFlag || cmd.logPath != `C:\Temp\uninstall.log` {
		t.Fatalf("uninstall: ok=%v cmd=%+v", ok, cmd)
	}

	for _, bad := range [][]string{
		nil,
		{"--unknown"},
		{serviceRunFlag, "other-service", sid},
		{serviceRunFlag, name, "bad-sid"},
		{serviceInstallFlag, name, sid, ""},
		{serviceStopFlag, "other"},
		{serviceUninstallFlag, name, ""},
	} {
		if _, ok := parseServiceArgs(bad); ok {
			t.Errorf("parseServiceArgs(%q) succeeded, want false", bad)
		}
	}
}

func TestWinServiceStepsScript(t *testing.T) {
	const sid = "S-1-5-21-1-2-3-1001"
	const svcName = "bowel-tun-" + sid
	const launcher = `C:\ProgramData\bowel\tun\S-1-5-21-1-2-3-1001\bowel-tun.exe`
	const log = `C:\Users\a b\Temp\bowel-tun\.mihomo-install.log`

	stopSt := winServiceStopStep(launcher, svcName)
	regSt := winServiceRegisterStep(launcher, svcName, sid, log)
	unSt := winServiceUninstallStep(launcher, svcName, log)

	sh, err := winScript([]Step{stopSt, regSt})
	if err != nil {
		t.Fatalf("install script: %v", err)
	}
	if !strings.Contains(sh, `tun-service --stop `+svcName) || !strings.Contains(sh, `tun-service --install `+svcName+` `+sid) {
		t.Errorf("unexpected install script: %s", sh)
	}
	unSh, err := winScript([]Step{unSt})
	if err != nil {
		t.Fatalf("uninstall script: %v", err)
	}
	if !strings.Contains(unSh, `tun-service --uninstall `+svcName) || !strings.Contains(unSh, `sc delete `+svcName) {
		t.Errorf("unexpected uninstall script: %s", unSh)
	}
}

func TestServiceInstallAndUninstallErrors(t *testing.T) {
	saved := i18n.Lang()
	defer i18n.Set(saved)
	i18n.Set("en")

	// When [service] ran and failed, report the service section output.
	log := "[staged]\r\n[done]\r\n[service]\r\nAccess is denied.\r\n"
	err := serviceInstallErr(1, log)
	if !strings.Contains(err.Error(), "Windows service") || !strings.Contains(err.Error(), "Access is denied.") {
		t.Errorf("serviceInstallErr([service]): %v", err)
	}

	// When failure happened before [service], fall back to installErr.
	preLog := "[staged]\r\n[dir]\r\nThe system cannot find the path specified.\r\n"
	err = serviceInstallErr(5, preLog)
	if !strings.Contains(err.Error(), "exit code 5") || !strings.Contains(err.Error(), "making the installation's folder") {
		t.Errorf("serviceInstallErr(pre): %v", err)
	}

	uerr := serviceUninstallErr(2, "OpenService failed\r\n")
	if !strings.Contains(uerr.Error(), "Uninstalling the Windows service failed (exit code 2)") || !strings.Contains(uerr.Error(), "OpenService failed") {
		t.Errorf("serviceUninstallErr: %v", uerr)
	}
}

func TestServiceProtocolJSONRoundTrip(t *testing.T) {
	req := serviceReq{
		Op:         "start",
		CoreDir:    `C:\Users\alice\AppData\Roaming\bowel\core`,
		AppPID:     4242,
		AppCreated: 133000000000000000,
		Forward:    true,
	}
	b, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var gotReq serviceReq
	if err := json.Unmarshal(b, &gotReq); err != nil {
		t.Fatal(err)
	}
	if gotReq != req {
		t.Errorf("req round-trip = %+v, want %+v", gotReq, req)
	}

	resp := serviceResp{OK: true, PID: 9001, Running: true, Version: serviceProtoVersion}
	rb, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	var gotResp serviceResp
	if err := json.Unmarshal(rb, &gotResp); err != nil {
		t.Fatal(err)
	}
	if gotResp != resp {
		t.Errorf("resp round-trip = %+v, want %+v", gotResp, resp)
	}
}
