//go:build (darwin && !ios) || (linux && !android)

package devnet

import (
	"context"
	"net"
	"testing"
	"time"
)

// A dialer by an interface connects over IPv4 as well: by the loopback to
// what listens on it, and by an interface that is not there to nothing.
func TestDialerByLeavesByTheInterface(t *testing.T) {
	lo := ""
	ifs, _ := net.Interfaces()
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagLoopback != 0 {
			lo = ifc.Name
			break
		}
	}
	if lo == "" {
		t.Skip("no loopback interface")
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for network, addr := range map[string]string{"tcp": l.Addr().String(), "udp": pc.LocalAddr().String()} {
		c, err := DialerBy(lo).DialContext(ctx, network, addr)
		if err != nil {
			t.Errorf("%s by %s: %v", network, lo, err)
			continue
		}
		c.Close()
		if c, err := DialerBy("no-such-interface").DialContext(ctx, network, addr); err == nil {
			c.Close()
			t.Errorf("%s connected by an interface that is not there", network)
		}
	}
}
