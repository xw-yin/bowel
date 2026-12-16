package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/oboo/moho/internal/mihomo"
)

// While the core reloads a config whose subscription it has to download
// first, the config's fastest group has no node, and reading the groups
// then has it pick its empty fallback, direct, which the core keeps for
// 10 s. What Bowel reads every second meanwhile leaves the group alone:
// once the reload is in, the group is on its node.
func TestReloadLeavesFastestGroupsAlone(t *testing.T) {
	a, _ := routingApp(t, nil)
	sub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(3 * time.Second):
			io.WriteString(w, "proxies:\n  - {name: Far 1, type: direct}\n")
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(sub.Close)
	src := fmt.Sprintf("proxy-providers:\n  far: {type: http, url: '%s/sub', interval: 86400, proxy: DIRECT}\n"+
		"proxy-groups:\n  - {name: Fast, type: url-test, use: [far], url: 'http://127.0.0.1:1/', interval: 600, lazy: true}\n"+
		"rules:\n  - MATCH,Fast\n", sub.URL)
	v, err := a.addProvider(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	stop, done := make(chan struct{}), make(chan struct{})
	go func() { // the window's poll
		defer close(done)
		for {
			select {
			case <-stop:
				return
			case <-time.After(200 * time.Millisecond):
				a.refresh()
			}
		}
	}()
	err = a.setImportedRouting(v.ID)
	close(stop)
	<-done
	if err != nil {
		t.Fatal(err)
	}
	var g mihomo.Proxy
	if err := a.coreCall(5*time.Second, func(ctx context.Context, c *mihomo.Client) (err error) {
		g, err = c.Proxy(ctx, "Fast")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if g.Now != "Far 1" {
		t.Errorf("Fast is on %q, not on its node", g.Now)
	}
}
