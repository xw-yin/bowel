package main

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestProviderSourceDialog: 更多 › 修改订阅链接… opens with the link in
// use, to edit; a link that won't do says why and leaves the dialog open,
// and one that does closes it. Only a subscription offers it.
func TestProviderSourceDialog(t *testing.T) {
	const old = "https://sub.example-a.com/api/v1/client/subscribe?token=abc"
	const good = "https://sub.example-a.com/api/v1/client/subscribe?token=new"
	u, tt := provParts(t, 1060, 760, func(u *UI, p *pal) {
		provHeadParts(u, p)
		u.provDialogs(p)
	})
	u.prov.share = func(id string) (string, error) { return old, nil }
	var calls [][2]string
	u.prov.setSource = func(id, src string) error {
		calls = append(calls, [2]string{id, src})
		if src != good {
			return errors.New("下载订阅失败: 404 Not Found")
		}
		return nil
	}
	u.prov.open.Set("a")
	tt.Frame()
	provChoose(t, tt, "更多", "修改订阅链接…")
	tt.Advance(time.Second)
	shot(t, tt, "providers-source")
	if !u.prov.srcOpen.Peek() || u.prov.srcText.Peek() != old {
		t.Fatalf("dialog: open=%v text=%q: %q", u.prov.srcOpen.Peek(), u.prov.srcText.Peek(), tt.Texts())
	}

	u.prov.srcText.Set(old + "x")
	tt.Frame()
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	shot(t, tt, "providers-source-failed")
	if !u.prov.srcOpen.Peek() || !hasTextPart(tt, "404 Not Found") {
		t.Errorf("a failed link: open=%v %q", u.prov.srcOpen.Peek(), tt.Texts())
	}

	u.prov.srcText.Set(good)
	tt.Frame()
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if u.prov.srcOpen.Peek() {
		t.Errorf("the dialog stayed open after a link that did")
	}
	if want := [][2]string{{"a", old + "x"}, {"a", good}}; !slices.Equal(calls, want) {
		t.Errorf("calls = %q, want %q", calls, want)
	}

	u.prov.open.Set("c")
	tt.Frame()
	tt.Advance(time.Second)
	if m := provMenu(t, tt, "更多"); slices.Contains(m, "修改订阅链接…") {
		t.Errorf("a node link offers 修改订阅链接…: %q", m)
	}
	noUntracked(t, tt)
}

// TestPhoneProviderSource: on a phone, a subscription's 更多 has 修改订阅
// 链接…, which opens the same dialog.
func TestPhoneProviderSource(t *testing.T) {
	u := fixtureUI()
	provFixture(u)
	u.prov.share = func(id string) (string, error) { return "https://sub.example-a.com/s?token=abc", nil }
	tt := ui.NewTester(u.view, phoneW, phoneH)
	tt.SetInsets(32, 0, 16, 0)
	phoneSettle(tt)
	if err := tt.Click("服务商 A"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	if err := tt.Click("修改订阅链接…"); err != nil {
		t.Fatalf("no 修改订阅链接… in 更多: %q", tt.Texts())
	}
	phoneSettle(tt)
	shot(t, tt, "phone-provider-source")
	if !u.prov.srcOpen.Peek() || !tt.HasText("保存") {
		t.Errorf("dialog: open=%v %q", u.prov.srcOpen.Peek(), tt.Texts())
	}
}
