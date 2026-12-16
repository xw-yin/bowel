package mihomo

import (
	"context"
	"net"
	"net/http"
)

// NewPipe returns a client of a Windows named-pipe controller.
func NewPipe(pipe string) *Client {
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		return dialPipe(ctx, pipe)
	}
	return newClient("http://mihomo", "", &http.Transport{DialContext: dial, DisableCompression: true})
}
