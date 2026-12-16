package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/speed"
)

// The node list gets a download column once a node has been tested, and
// the button asks first, saying what it may cost.
func TestBandwidthInNodeList(t *testing.T) {
	onTablet(t)
	for _, dark := range []bool{false, true} {
		suffix := map[bool]string{false: "", true: "-dark"}[dark]
		u := fixtureUI()
		tt := ui.NewTesterWith(u.view, 1060, 1000, ui.TesterOptions{Dark: dark})
		u.home.x.Set("routes")
		u.home.sub.Set("media")
		tt.Frame()
		tt.Advance(2 * time.Second)
		items := routeTestItems(t, tt)
		if !slices.Contains(items, "测下载") || !slices.Contains(items, "全部测速") {
			t.Fatalf("no download test in 测速: %q", items)
		}
		tt.Advance(time.Second)
		if slices.ContainsFunc(tt.Texts(), func(s string) bool { return strings.HasSuffix(s, "Mbps") }) {
			t.Error("a download column before any test")
		}

		now := time.Now()
		for i, mbps := range []float64{64.6, 188, 0} {
			u.editSnap(func(s *Snapshot) { s.Nodes[i].Download = &DownloadTest{Mbps: mbps, Failed: mbps == 0, At: now} })
		}
		tt.Frame()
		tt.Advance(time.Second)
		for _, s := range []string{"下载", "65 Mbps", "188 Mbps", "失败"} {
			if !tt.HasText(s) {
				t.Errorf("no %q: %q", s, tt.Texts())
			}
		}
		if tt.HasText("测出来的下载速度都差不多：瓶颈可能在本地网络，换节点帮助不大。") {
			t.Error("65 against 188 Mbps read as alike")
		}
		shot(t, tt, "bandwidth-column"+suffix)

		u.home.bwPlan = bandwidthPlan{Nodes: []string{u.snap.Peek().Nodes[0].Name, u.snap.Peek().Nodes[1].Name, u.snap.Peek().Nodes[5].Name}, MaxBytes: 3 * speed.DownloadCap, Cap: speed.DownloadCap, URL: "https://speed.cloudflare.com/__down?bytes=50000000"}
		u.home.bwOpen.Set(true)
		tt.Frame()
		tt.Advance(time.Second)
		for _, s := range []string{"测流媒体的下载速度", "开始测试", "取消", "当前"} {
			if !tt.HasText(s) {
				t.Errorf("dialog lacks %q: %q", s, tt.Texts())
			}
		}
		shot(t, tt, "bandwidth-dialog"+suffix)
	}
}

// 测下载 takes its nodes from the rows the list's filters let through: the
// range of 自动最快, the region chosen in the others, and the search (issue
// 267).
func TestBandwidthOfTheRowsShown(t *testing.T) {
	onTablet(t)
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 1000)
	u.home.x.Set("routes")
	u.home.sub.Set("media")
	tt.Frame()
	tt.Advance(2 * time.Second)
	var hk []string
	for _, n := range u.snap.Peek().Nodes {
		if n.Where.Place != nil && n.Where.Place.Country == "HK" {
			hk = append(hk, n.Name)
		}
	}
	slices.Sort(hk)
	// planned opens the dialog, reads its plan and closes it again.
	planned := func(why string) []string {
		t.Helper()
		tt.Frame()
		tt.Advance(time.Second)
		openRouteTest(t, tt)
		if err := tt.ChooseMenuItem("测下载"); err != nil {
			t.Fatalf("%s: %v: %q", why, err, tt.Menu())
		}
		tt.Frame()
		tt.Advance(time.Second)
		got := slices.Sorted(slices.Values(u.home.bwPlan.Nodes))
		u.home.bwOpen.Set(false)
		tt.Frame()
		tt.Advance(time.Second)
		return got
	}

	// 自动最快 with its range set to HK.
	chooseScope(t, tt, "地区", "HK · 香港")
	if got := planned("range"); !slices.Equal(got, hk) {
		t.Errorf("with the range HK the test takes %q, want %q", got, hk)
	}

	// 固定节点, the list filtered to HK: the range is 自动最快's alone.
	chooseIn(t, tt, "地区 HK", "全部地区") // the range back to every region
	pickPolicy(t, tt, "选定节点")
	tt.Advance(time.Second)
	if got := planned("fixed, every region"); len(got) != len(u.snap.Peek().Nodes) {
		t.Errorf("with no region chosen the test takes %d of %d nodes: %q", len(got), len(u.snap.Peek().Nodes), got)
	}
	chooseScope(t, tt, "地区", "🇭🇰 HK · 香港")
	if got := planned("fixed, HK"); !slices.Equal(got, hk) {
		t.Errorf("with HK chosen the test takes %q, want %q", got, hk)
	}
	u.home.bwOpen.Set(true)
	tt.Frame()
	tt.Advance(time.Second)
	shot(t, tt, "bandwidth-region")
	u.home.bwOpen.Set(false)

	// And a search among them.
	u.home.query.Set("iplc")
	if got := planned("search"); len(got) != 1 || display(got[0]) != "香港 03 IPLC" {
		t.Errorf("searched for iplc among HK, the test takes %q", got)
	}
	noUntracked(t, tt)
}

// With every rate about the same, the list says the line is the limit.
func TestBandwidthAlikeNote(t *testing.T) {
	onTablet(t)
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 1000)
	u.home.x.Set("routes")
	u.home.sub.Set("media")
	now := time.Now()
	for i, mbps := range []float64{62, 65, 68} {
		u.editSnap(func(s *Snapshot) { s.Nodes[i].Download = &DownloadTest{Mbps: mbps, At: now} })
	}
	tt.Frame()
	tt.Advance(2 * time.Second)
	if !tt.HasText("测出来的下载速度都差不多：瓶颈可能在本地网络，换节点帮助不大。") {
		t.Errorf("no note: %q", tt.Texts())
	}
	shot(t, tt, "bandwidth-alike")
	noUntracked(t, tt)
}

// 自动最快 offers to choose by download speed: the choice and how often go
// in the group's policy, and the note says what was chosen and what it
// costs.
func TestChooseByDownload(t *testing.T) {
	onTablet(t)
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Settings.Paused, s.Settings.SystemProxy = false, true })
	tt := ui.NewTester(u.view, 1060, 1000)
	u.home.x.Set("routes")
	u.home.sub.Set("media")
	tt.Frame()
	tt.Advance(2 * time.Second)
	if !tt.HasText("＋ 筛选") || tt.HasText("每 12 小时") {
		t.Fatalf("by-download row: %q", tt.Texts())
	}
	chooseScope(t, tt, "选法", "每 12 小时")
	if q := u.policy("media"); q.DownloadEvery != defaultDownloadEvery || !q.ByDownload() {
		t.Fatalf("policy %+v", q)
	}
	// The download test is a round now, which chooses.
	tt.Frame()
	if items := routeTestItems(t, tt); !slices.Contains(items, "现在测一轮") || slices.Contains(items, "测下载") {
		t.Errorf("the download button in a group that chooses by it: %q", items)
	}
	u.home.bwPlan = bandwidthPlan{Nodes: []string{u.snap.Peek().Nodes[0].Name, u.snap.Peek().Nodes[5].Name}, MaxBytes: 2 * scheduledCap, Cap: scheduledCap, URL: "https://speed.cloudflare.com/__down?bytes=50000000", Round: true}
	u.home.bwOpen.Set(true)
	tt.Frame()
	tt.Advance(time.Second)
	if !slices.ContainsFunc(tt.Texts(), func(s string) bool { return strings.HasPrefix(s, "现在就测一轮") }) || !tt.HasText("最多会用掉约 40.0 MB 流量（每个节点最多 20.0 MB）。订阅按流量计费的话请留意；有的服务商不允许测速。") {
		t.Errorf("the round's dialog: %q", tt.Texts())
	}
	shot(t, tt, "bandwidth-round-dialog")
	u.home.bwOpen.Set(false)
	tt.Frame()
	chooseIn(t, tt, "选法 下载速度 · 每 12 小时", "每 6 小时")
	if q := u.policy("media"); q.DownloadEvery != 6 {
		t.Fatalf("every %d", q.DownloadEvery)
	}

	now := time.Now()
	for i := range u.snap.Peek().Routes {
		if u.snap.Peek().Routes[i].ID == "media" {
			u.editSnap(func(s *Snapshot) {
				s.Routes[i].Download = &DownloadPickView{Node: s.Nodes[1].Name, Mbps: 188, At: now.Add(-2 * time.Hour), Next: now.Add(4 * time.Hour)}
			})
		}
	}
	tt.Frame()
	tt.Advance(time.Second)
	found := slices.ContainsFunc(tt.Texts(), func(s string) bool {
		return strings.Contains(s, "下载最快（188 Mbps）") && strings.Contains(s, "每天 4 轮")
	})
	if !found {
		t.Errorf("no pick note: %q", tt.Texts())
	}
	shot(t, tt, "bandwidth-by-download")

	chooseIn(t, tt, "选法 下载速度 · 每 6 小时", "延迟最低")
	if q := u.policy("media"); q.ByDownload() {
		t.Errorf("back to delay: %+v", q)
	}
	noUntracked(t, tt)
}

// openRouteTest opens the node list's 测速, whose menu holds 全部测速 and
// 测下载 (or 现在测一轮).
func openRouteTest(t *testing.T, tt *ui.Tester) {
	t.Helper()
	openMenu(t, tt, "测速")
}

// routeTestItems are the items of the node list's 测速 menu, which it
// opens and shuts.
func routeTestItems(t *testing.T, tt *ui.Tester) []string {
	t.Helper()
	return menuItems(t, tt, "测速")
}

// TestRouteTestMenu: the node list's 测速 holds the delay test, the
// download test and the test sites, as 提供商's 测速 holds its tests.
func TestRouteTestMenu(t *testing.T) {
	onTablet(t)
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 1000)
	u.home.x.Set("routes")
	u.home.sub.Set("media")
	tt.Frame()
	tt.Advance(2 * time.Second)
	for _, gone := range []string{"全部测速", "测下载", "测速站点"} {
		if tt.HasText(gone) {
			t.Errorf("%q outside 测速's menu: %q", gone, tt.Texts())
		}
	}
	openRouteTest(t, tt)
	shot(t, tt, "route-test-menu")
	for _, want := range []string{"全部测速", "测下载", "测速站点…"} {
		if !slices.Contains(tt.Menu(), want) {
			t.Errorf("no %q in 测速's menu: %q", want, tt.Menu())
		}
	}
	if err := tt.ChooseMenuItem("测速站点…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(time.Second)
	if !u.home.targetsOpen.Peek() || tt.Menu() != nil {
		t.Errorf("测速站点… didn't open the sites (targets %v, menu %q)", u.home.targetsOpen.Peek(), tt.Menu())
	}
	noUntracked(t, tt)
}
