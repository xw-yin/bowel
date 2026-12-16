//go:build windows

package mihomo

import (
	"context"
	"net"

	"github.com/tailscale/go-winio"
	"golang.org/x/sys/windows"
)

func dialPipe(ctx context.Context, pipe string) (net.Conn, error) {
	return winio.DialPipeContext(ctx, pipe)
}

// PipeEnv restricts mihomo's unauthenticated pipe to the app user. The
// elevated TUN launcher can run as a different user, so query the app.
func PipeEnv(app windows.Handle) (string, error) {
	var token windows.Token
	if err := windows.OpenProcessToken(app, windows.TOKEN_QUERY, &token); err != nil {
		return "", err
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return "", err
	}
	return "LISTEN_NAMEDPIPE_SDDL=D:P(A;;GRGW;;;" + user.User.Sid.String() + ")", nil
}
