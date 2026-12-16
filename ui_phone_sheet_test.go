package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestPhoneSheetFits: the providers page's sheets are as tall as what is
// in them, not most of the window: each one's title sits low, its last
// row near the bottom; and none comes higher than 56 under the status bar.
func TestPhoneSheetFits(t *testing.T) {
	u := fixtureUI()
	u.page.Set("providers")
	tt := ui.NewTester(u.view, phoneW, phoneH)
	tt.SetInsets(32, 0, 16, 0)
	phoneSettle(tt)
	check := func(name, title, last string, open func(), close func()) {
		t.Helper()
		open()
		phoneSettle(tt)
		shot(t, tt, "phone-sheet-"+name)
		top, ok := tt.Find(title)
		end, ok2 := tt.Find(last)
		if !ok || !ok2 {
			t.Errorf("%s: no %q or %q: %q", name, title, last, tt.Texts())
		} else {
			t.Logf("%s: title at %.0f, last row at %.0f, window %d", name, top.Y, end.Y, phoneH)
			if top.Y < 32+56 {
				t.Errorf("%s: higher than 56 under the status bar: %.0f", name, top.Y)
			}
			if gap := phoneH - (end.Y + end.H); gap > 110 {
				t.Errorf("%s: %.0f of room under its last row", name, gap)
			}
		}
		close()
		phoneSettle(tt)
	}
	check("add", "从剪贴板粘贴", "创建复合节点…", func() { tt.Click("更多添加方式") }, func() { phoneSheetOpen("prov-add").Set(false) })
	if err := tt.Click("服务商 A"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	check("more", "重命名", "删除", func() { tt.Click("更多") }, func() { tt.Key(0, ui.KeyEscape) })
	check("test", "测 42 个节点", "开发可用性", func() { tt.Click("测速") }, func() { tt.Key(0, ui.KeyEscape) })
	noUntracked(t, tt)
}

// TestPhonePickFits: a pick sheet is as tall as its choices, its last one
// near the bottom; a choice pressed is taken and closes it.
func TestPhonePickFits(t *testing.T) {
	open := ui.NewSignal(false)
	cur := ui.NewSignal("b")
	opts := []phoneOpt{{ID: "a", Label: "甲", Sub: "第一个"}, {ID: "b", Label: "乙"}, {ID: "c", Label: "丙", Sub: "最后一个"}}
	tt := phonePart(func(p *pal) {
		phonePick(p, open, "挑一个", func() []phoneOpt { return opts }, cur.Get, cur.Set)
	})
	if tt.HasText("挑一个") {
		t.Fatal("the sheet shows shut")
	}
	open.Set(true)
	phoneSettle(tt)
	shot(t, tt, "phone-pick")
	top, ok := tt.Find("挑一个")
	end, ok2 := tt.Find("最后一个")
	if !ok || !ok2 {
		t.Fatalf("no title or last choice: %q", tt.Texts())
	}
	if top.Y < phoneH/2 {
		t.Errorf("three choices, and the sheet's title is at %.0f of %d", top.Y, phoneH)
	}
	if gap := phoneH - (end.Y + end.H); gap > 110 {
		t.Errorf("%.0f of room under its last choice", gap)
	}
	if !tt.Checked("乙") || tt.Checked("丙") {
		t.Error("the choice made isn't the one marked")
	}
	if err := tt.Click("丙"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	if cur.Peek() != "c" || open.Peek() || tt.HasText("挑一个") {
		t.Errorf("pressed 丙: cur %q open %v", cur.Peek(), open.Peek())
	}
	noUntracked(t, tt)
}

// TestPhoneSheetPulledUp: a sheet pulled up past its height gives a third
// of the pull, as MyGo's sheets do, and no more, and its paper still
// reaches the window's bottom: the page under it never shows below it.
// Let go, it goes back.
func TestPhoneSheetPulledUp(t *testing.T) {
	// A phone on its side lays out wide, with no sheets: upright only.
	sheetPulledUp(t, phoneW, phoneH)
}

func sheetPulledUp(t *testing.T, W, H float32) {
	t.Helper()
	u := fixtureUI()
	tt := ui.NewTester(u.view, W, H)
	tt.SetInsets(32, 0, 16, 0)
	phoneSettle(tt)
	u.phone.heroPick.Set(true)
	phoneSettle(tt)
	// The sheet's panel is labeled with its title: its top, the grabber.
	const title = "这里显示哪个路由组的出口"
	sheet, ok := tt.Find(title)
	if !ok {
		t.Fatalf("no hero pick sheet: %q", tt.Texts())
	}
	choices := ui.Untrack(u.heroChoices)
	if len(choices) == 0 {
		t.Fatal("no hero choices")
	}
	lastLabel := choices[len(choices)-1].Name
	img := tt.Image()
	sx := float32(img.Bounds().Dx()) / W
	px := func(x, y float32) [4]uint8 {
		c := tt.Image().RGBAAt(int(x*sx), int(y*sx))
		return [4]uint8{c.R, c.G, c.B, c.A}
	}
	paper := px(3, sheet.Y+30)
	// Pulled up from the grabber, 200 in steps, held.
	x, y := W/2, sheet.Y+10
	tt.FingerDown(ui.Point{X: x, Y: y})
	for i := 1; i <= 20; i++ {
		tt.FingerMove(ui.Point{X: x, Y: y - float32(i)*10})
		tt.Frame()
		tt.Advance(16 * time.Millisecond)
	}
	shot(t, tt, fmt.Sprintf("phone-sheet-pulled-up-%.0f", W))
	up, _ := tt.Find(title)
	if lift := sheet.Y - up.Y; lift > 200/3+1 || lift < 4 {
		t.Errorf("pulled up 200, the sheet went %.0f", lift)
	}
	// Under its last row, to the window's bottom: its paper, nothing else.
	lastUp, ok := tt.Find(lastLabel)
	if !ok {
		t.Fatalf("no last row %q: %q", lastLabel, tt.Texts())
	}
	for yy := lastUp.Y + lastUp.H + 2; yy < H; yy += 2 {
		if c := px(3, yy); c != paper {
			t.Fatalf("at %.0f under the sheet: %v, not its paper %v", yy, c, paper)
		}
	}
	for i := 0; i < 10; i++ { // held still a moment: no throw
		tt.Frame()
		tt.Advance(16 * time.Millisecond)
	}
	tt.FingerUp(ui.Point{X: x, Y: y - 200})
	phoneSettle(tt)
	if back, _ := tt.Find(title); back.Y-sheet.Y > .5 || sheet.Y-back.Y > .5 || !u.phone.heroPick.Peek() {
		t.Errorf("let go, it rests at %.0f, not %.0f; open %v", back.Y, sheet.Y, u.phone.heroPick.Peek())
	}
	noUntracked(t, tt)
}
