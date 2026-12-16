package main

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestActivityPhone: at a phone's width (the test phone is 363 wide) the
// page is one column — the title and numbers on top, the list, and at the
// bottom, in the thumb's reach, the search, 筛选, 测试, 实时 and 连接 / 日志 /
// 设备 — with the detail of a connection and a line of the log in sheets,
// the views, fields and sort in the filter sheet, and every desktop
// control keeping a way in.
func TestActivityPhone(t *testing.T) {
	u := actPhoneUI(t)
	const W, H = 360, 780
	tt := ui.NewTester(u.view, W, H)
	actPhoneSettle(tt)
	shot(t, tt, "activity-phone")
	if !u.act.phone {
		t.Fatal("360 wide is not a phone's layout")
	}
	for _, want := range []string{"活动", "连接", "日志", "筛选", "测试", "个活跃连接", "全部断开", "registry-1.docker.io"} {
		if !hasTextPart(tt, want) {
			t.Errorf("phone activity lacks %q: %q", want, tt.Texts())
		}
	}
	// The sources are the head's tabs, over the result's line; the tools
	// are at the bottom, the search's row under the list, inside the page.
	src, _ := tt.Find("连接")
	head, _ := tt.Find("个活跃连接")
	row, _ := tt.Find("registry-1.docker.io:443")
	filter, _ := tt.Find("筛选")
	if !(src.Y+src.H <= head.Y && head.Y < row.Y && row.Y+row.H <= filter.Y && filter.Y+filter.H <= H) {
		t.Errorf("not 连接 %v < head %v < row %v < 筛选 %v ≤ %d", src, head, row, filter, H)
	}
	if filter.Y < H/2 {
		t.Errorf("筛选 at %v is not at the bottom", filter)
	}
	// 实时 / 暂停 is one button.
	if !tt.HasText("实时") {
		t.Errorf("the live button lacks 实时: %q", tt.Texts())
	}
	if err := tt.Click("实时，点按暂停"); err != nil {
		t.Fatal(err)
	}
	actPhoneSettle(tt)
	if !u.act.paused.Peek() || !tt.HasText("已暂停") || tt.HasText("实时") {
		t.Errorf("实时 did not pause: %q", tt.Texts())
	}
	if err := tt.Click("已暂停，点按继续"); err != nil {
		t.Fatal(err)
	}
	actPhoneSettle(tt)
	if u.act.paused.Peek() {
		t.Errorf("已暂停 did not resume")
	}

	// A row opens its sheet: the detail and its actions.
	if err := tt.Click("api.anthropic.com:443"); err != nil {
		t.Fatal(err)
	}
	actPhoneSettle(tt)
	if u.act.open.Peek() != "c04" || !u.act.connSheet.Peek() {
		t.Fatalf("open %q sheet %v", u.act.open.Peek(), u.act.connSheet.Peek())
	}
	for _, want := range []string{"anthropic.com 和它的子域名", "复制域名", "相关日志", "断开", "只看这个应用"} {
		if !hasTextPart(tt, want) {
			t.Errorf("the sheet lacks %q: %q", want, tt.Texts())
		}
	}
	shot(t, tt, "activity-phone-sheet")
	if err := tt.Click("只看这个应用"); err != nil {
		t.Fatal(err)
	}
	actPhoneSettle(tt)
	if u.act.open.Peek() != "" || len(u.act.conds.Peek()) != 1 {
		t.Errorf("只看这个应用: open %q conds %v", u.act.open.Peek(), u.act.conds.Peek())
	}
	// The condition shows over the search, and 筛选 counts it.
	if chip, ok := tt.Find("Claude"); !ok || chip.Y < H/2 {
		t.Errorf("the condition's chip is not in the dock: %v %q", chip, tt.Texts())
	}
	if !hasTextPart(tt, "1") {
		t.Errorf("筛选 does not count the condition")
	}
	u.act.clearFilter()
	u.act.status.Set(0) // 只看这个应用 shows every status
	tt.Frame()

	// 筛选 opens the sheet: a section for each dimension, 状态 open first.
	if err := tt.Click("筛选"); err != nil {
		t.Fatal(err)
	}
	actPhoneSettle(tt)
	if !u.act.pop.Peek() {
		t.Fatal("筛选 did not open the sheet")
	}
	for _, want := range []string{"状态", "出口", "规则", "应用", "排序", "已关闭", "失败", "重置", "确定（13 个）"} {
		if !hasTextPart(tt, want) {
			t.Errorf("the filter sheet lacks %q: %q", want, tt.Texts())
		}
	}
	shot(t, tt, "activity-phone-filter")
	// A choice shows in 确定's number, not yet in the list.
	if err := tt.Click("已关闭"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if u.act.status.Peek() != 0 || !hasTextPart(tt, "确定（5 个）") {
		t.Errorf("已关闭: status %d %q", u.act.status.Peek(), tt.Texts())
	}
	// One section open at a time: 出口 opens, 状态 closes.
	if err := tt.Click("出口 · 全部"); err != nil {
		t.Fatal(err)
	}
	actPhoneSettle(tt)
	if hasTextPart(tt, "失败") || !hasTextPart(tt, "新加坡 01") {
		t.Errorf("出口 did not open alone: %q", tt.Texts())
	}
	if err := tt.Click("新加坡 01"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("排除选中的"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !hasTextPart(tt, "排除 1") {
		t.Errorf("排除 is not in the head: %q", tt.Texts())
	}
	actPhoneSettle(tt)
	shot(t, tt, "activity-phone-filter-exclude")
	if err := tt.Click("确定"); err != nil {
		t.Fatal(err)
	}
	actPhoneSettle(tt)
	if u.act.pop.Peek() || u.act.status.Peek() != 1 || len(u.act.conds.Peek()) != 1 || u.act.conds.Peek()[0].Field != "node" || !u.act.conds.Peek()[0].Neg {
		t.Errorf("确定: pop %v status %d conds %+v", u.act.pop.Peek(), u.act.status.Peek(), u.act.conds.Peek())
	}
	// The condition's chip opens the sheet at its own section.
	if err := tt.Click("出口 不是 新加坡 01"); err != nil {
		t.Fatal(err)
	}
	actPhoneSettle(tt)
	if !u.act.pop.Peek() || !hasTextPart(tt, "洛杉矶 VPS") {
		t.Errorf("the chip did not open 出口: %q", tt.Texts())
	}
	// 重置 puts it all back; dragged away, nothing changes; 确定 applies.
	if err := tt.Click("重置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !hasTextPart(tt, "确定（13 个）") || len(u.act.conds.Peek()) != 1 {
		t.Errorf("重置: %q conds %v", tt.Texts(), u.act.conds.Peek())
	}
	// The sort is the last section.
	for range 6 {
		if r, ok := tt.Find("排序 · 速率"); ok && r.Y+r.H < 780-90 {
			break
		}
		tt.Wheel(ui.Point{X: 180, Y: 500}, 0, 300, false, 0)
		actPhoneSettle(tt)
	}
	if err := tt.Click("排序 · 速率"); err != nil {
		t.Fatal(err)
	}
	actPhoneSettle(tt)
	for range 6 {
		if r, ok := tt.Find("时长"); ok && r.Y+r.H < 780-90 {
			break
		}
		tt.Wheel(ui.Point{X: 180, Y: 500}, 0, 300, false, 0)
		actPhoneSettle(tt)
	}
	shot(t, tt, "activity-phone-filter-sort")
	if err := tt.Click("时长"); err != nil {
		t.Fatal(err)
	}
	if r, ok := tt.Find("重置"); !ok || r.Y+r.H > 780 {
		t.Errorf("重置 at %v is out of sight", r)
	}
	if err := tt.Click("确定"); err != nil {
		t.Fatal(err)
	}
	actPhoneSettle(tt)
	if u.act.pop.Peek() || u.act.status.Peek() != 0 || len(u.act.conds.Peek()) != 0 || u.act.sort.Peek() != "dur" {
		t.Errorf("重置 + 时长: pop %v status %d conds %v sort %q", u.act.pop.Peek(), u.act.status.Peek(), u.act.conds.Peek(), u.act.sort.Peek())
	}
	u.act.sort.Set("")
	tt.Frame()

	// The log: compact lines, a tap shows one whole, and 导出.
	if err := tt.Click("日志"); err != nil {
		t.Fatal(err)
	}
	actPhoneSettle(tt)
	for _, want := range []string{"WARN", "ERR", "导出这 12 行"} {
		if !hasTextPart(tt, want) {
			t.Errorf("phone log lacks %q: %q", want, tt.Texts())
		}
	}
	shot(t, tt, "activity-phone-logs")
	if err := tt.Click("[TCP] dial 流媒体 (match GeoSite/netflix) 127.0.0.1:50575(Netflix) --> ipv4-c001-hkg001.1.oca.nflxvideo.net:443 error: connect: connection refused"); err != nil {
		t.Fatal(err)
	}
	actPhoneSettle(tt)
	if u.act.logOpen.Peek() != 12 || !hasTextPart(tt, "复制这一行") {
		t.Errorf("log line: open %d %q", u.act.logOpen.Peek(), tt.Texts())
	}
	u.act.logOpen.Set(0)
	u.act.logSheet.Set(false)
	actPhoneSettle(tt)
	// The log's filter has its levels.
	if err := tt.Click("筛选"); err != nil {
		t.Fatal(err)
	}
	actPhoneSettle(tt)
	for _, want := range []string{"级别", "错误", "确定（12 行）"} {
		if !hasTextPart(tt, want) {
			t.Errorf("the log's filter lacks %q: %q", want, tt.Texts())
		}
	}
	shot(t, tt, "activity-phone-logfilter")
	noUntracked(t, tt)
}

// TestActivityPhoneDesktopSame: a desktop's width keeps the table.
func TestActivityPhoneDesktopSame(t *testing.T) {
	u := actPhoneUI(t)
	tt := ui.NewTester(u.view, 1060, 760)
	actPhoneSettle(tt)
	if u.act.phone || !tt.HasText("＋ 筛选") || hasTextPart(tt, "完成（") {
		t.Errorf("desktop shows the phone's layout: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// When rates change, the new leader should take the top row on the phone.
func TestActivityPhoneRateSortKeepsPosition(t *testing.T) {
	u := actPhoneUI(t)
	conns := make([]Conn, 102)
	for i := range conns {
		conns[i] = Conn{ID: fmt.Sprint(i), Host: fmt.Sprintf("host%d.example", i), Port: 443, Status: "active", DownRate: int64(102-i) * 1000}
	}
	u.act.apply(conns, nil)
	tt := ui.NewTester(u.view, 360, 780)
	tt.Advance(time.Second)
	top, ok := tt.Find("host0.example:443")
	if !u.act.phone || !ok {
		t.Fatal("missing first connection in phone layout")
	}

	conns = slices.Clone(conns)
	conns[0].DownRate = 41500
	u.act.apply(conns, nil)
	tt.Advance(time.Second)
	if got := u.act.rows.Peek()[60]; got.ID != conns[0].ID || got.DownRate != 41500 {
		t.Errorf("row 60 has ID %q and rate %d", got.ID, got.DownRate)
	}
	if next, ok := tt.Find("host1.example:443"); !ok || next.Y < top.Y-1 || next.Y > top.Y+1 {
		t.Errorf("new leader at %v, want the previous top at %v", next, top)
	}
}

// actPhoneUI is actUI once the phone's files are ported too.
func actPhoneUI(t *testing.T) *UI {
	t.Helper()
	return actUI(t)
}

// actPhoneSettle runs frames until the sheets have come up or gone.
func actPhoneSettle(tt *ui.Tester) {
	for range 60 {
		tt.Frame()
		tt.Advance(16 * time.Millisecond)
	}
}

// TestActivityPhoneDockLooks: the dock in a light and a dark window, live
// and paused, for the eye (MOHO_SHOTS); the button is 44 tall either way
// and the search's glass 19.
func TestActivityPhoneDockLooks(t *testing.T) {
	for _, dark := range []bool{false, true} {
		u := actPhoneUI(t)
		tt := ui.NewTesterWith(u.view, 360, 780, ui.TesterOptions{Dark: dark})
		actPhoneSettle(tt)
		name := map[bool]string{false: "light", true: "dark"}[dark]
		shot(t, tt, "activity-dock-"+name+"-live")
		r, ok := tt.Find("实时，点按暂停")
		if !ok || r.H < 44 {
			t.Errorf("%s: the live button %v", name, r)
		}
		u.act.paused.Set(true)
		actPhoneSettle(tt)
		shot(t, tt, "activity-dock-"+name+"-paused")
		if r, ok := tt.Find("已暂停，点按继续"); !ok || r.H < 44 {
			t.Errorf("%s: the paused button %v", name, r)
		}
		noUntracked(t, tt)
	}
}

// TestActivityPhoneSearchWidens: the search, focused, takes the dock's row
// — 筛选, 测试 and 实时 go, 取消 comes — and the keyboard pushes the dock up
// with it; 取消 puts the row back, the words kept, 筛选 counting them.
func TestActivityPhoneSearchWidens(t *testing.T) {
	const W, H = 390, 800
	u := actPhoneUI(t)
	tt := ui.NewTester(u.view, W, H)
	actPhoneSettle(tt)
	before, ok := tt.Find("筛选连接")
	if !ok {
		t.Fatalf("no search field: %q", tt.Texts())
	}
	if err := tt.Click("筛选连接"); err != nil {
		t.Fatal(err)
	}
	actPhoneSettle(tt)
	if !u.act.searching.Peek() || !tt.HasText("取消") || tt.HasText("测试") || tt.HasText("实时") {
		t.Fatalf("focused, the row is %q", tt.Texts())
	}
	field, _ := tt.Find("筛选连接")
	cancel, _ := tt.Find("取消搜索")
	if field.W <= before.W+100 || cancel.X+cancel.W > W {
		t.Errorf("the field did not widen: %v then %v, 取消 at %v", before, field, cancel)
	}
	tt.Type("google")
	// The keyboard: the window's bottom 320 is under it.
	tt.SetInsets(0, 0, 320, 0)
	actPhoneSettle(tt)
	shot(t, tt, "activity-phone-search")
	if r, _ := tt.Find("取消搜索"); r.Y+r.H > H-320 {
		t.Errorf("the keyboard covers the dock: 取消 at %v", r)
	}
	if err := tt.Click("取消搜索"); err != nil {
		t.Fatal(err)
	}
	tt.SetInsets(0, 0, 0, 0)
	actPhoneSettle(tt)
	if u.act.searching.Peek() || !tt.HasText("测试") || u.act.q.Peek() != "google" {
		t.Errorf("取消: searching %v q %q %q", u.act.searching.Peek(), u.act.q.Peek(), tt.Texts())
	}
	if !tt.HasText("1") {
		t.Errorf("筛选 does not count the words kept: %q", tt.Texts())
	}
	shot(t, tt, "activity-phone-search-kept")
	noUntracked(t, tt)
}
