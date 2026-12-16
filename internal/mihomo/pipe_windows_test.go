package mihomo

import (
	"testing"

	"golang.org/x/sys/windows"
)

func TestPipeEnvOnlyGrantsTheAppUser(t *testing.T) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	got, err := PipeEnv(windows.CurrentProcess())
	if err != nil {
		t.Fatal(err)
	}
	if got != "LISTEN_NAMEDPIPE_SDDL=D:P(A;;GRGW;;;"+user.User.Sid.String()+")" {
		t.Fatal("pipe must grant read/write only to the app user")
	}
	if _, err := PipeEnv(0); err == nil {
		t.Fatal("missing app token should prevent launch")
	}
}
