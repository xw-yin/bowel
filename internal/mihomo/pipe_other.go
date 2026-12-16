//go:build !windows

package mihomo

import (
	"context"
	"errors"
	"net"
)

func dialPipe(context.Context, string) (net.Conn, error) {
	return nil, errors.New("named-pipe controller is only supported on Windows")
}
