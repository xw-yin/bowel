package main

import (
	"fmt"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// TestTrafficFootLinesUp: 流量 and 连接 sit side by side on the board, and
// their last lines end on one line, each 18 from its cell's bottom; 流量
// kept 12 there, so its foot sat 6 lower than 连接's (ux050 P1-2).
func TestTrafficFootLinesUp(t *testing.T) {
	onTablet(t)
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 760)
	actPhoneSettle(tt)
	shot(t, tt, "traffic-foot")
	tk := u.tick.Peek()
	traffic := fmt.Sprintf(i18n.T("今日 %s", "Today %s"), fmtBytes(tk.TodayDown))
	conns := fmt.Sprintf(i18n.T("%d 个连接 · ", "%d connections · "), tk.Active) + i18n.T("实时", "Live")
	a, ok := tt.Find(traffic)
	if !ok {
		t.Fatalf("no %q: %q", traffic, tt.Texts())
	}
	b, ok := tt.Find(conns)
	if !ok {
		t.Fatalf("no %q: %q", conns, tt.Texts())
	}
	if d := (a.Y + a.H) - (b.Y + b.H); math.Abs(float64(d)) > 1 {
		t.Errorf("流量's foot %v ends %.1f from 连接's %v, want them on one line", a, d, b)
	}
}
