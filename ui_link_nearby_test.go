package main

import (
	"errors"
	"testing"
	"time"

	"github.com/oboo/moho/internal/nearby"
	"github.com/oboo/moho/internal/provider"
)

// The links Android opens Bowel with: a Bowel's code (the camera scanned
// it) goes to the nearby send, not to the subscription dialog, which
// would refuse it as a link it can't open.
func TestOpenedLinkDispatch(t *testing.T) {
	for raw, want := range map[string]string{
		"https://bowel.dev/s#192.168.1.60:7901": "192.168.1.60:7901",
		"https://bowel.dev/s#[fe80::1]:7901":    "[fe80::1]:7901",
		"bowel://send#10.0.0.2:40000":           "10.0.0.2:40000",
	} {
		addr, ok := nearby.ParseLink(raw)
		if !ok || addr != want {
			t.Errorf("%s: nearby %q %v, want %s", raw, addr, ok, want)
		}
		if _, ok := skinLinkID(raw); ok {
			t.Errorf("%s taken as a skin link", raw)
		}
		if _, err := provider.ParseAddLink(raw); err == nil {
			t.Errorf("%s taken as a subscription link", raw)
		}
	}
	// What the app link's filter lets through but is no Bowel's code: a
	// public address, no port. It falls to the subscription dialog, which
	// says it can't open it.
	for _, raw := range []string{"https://bowel.dev/s#8.8.8.8:7901", "https://bowel.dev/s#192.168.1.2", "https://bowel.dev/s"} {
		if _, ok := nearby.ParseLink(raw); ok {
			t.Errorf("%s taken as a Bowel's code", raw)
		}
	}
}

// A code's Bowel answered: the dialog names it and sends nothing until
// 发送; 取消 sends nothing.
func TestNearbyLinkAsksBeforeSending(t *testing.T) {
	u := snapUI()
	u.nearbyLinkHello(nearby.Device{Name: "客厅的电视", Kind: nearby.KindTV, Addr: "192.168.1.60:7901"}, nil)
	tt := dialogParts(u.nearbyLinkDialog)
	tt.Advance(time.Second)
	if !hasTextPart(tt, "把配置发给 客厅的电视？") || !hasTextPart(tt, "192.168.1.60:7901") {
		t.Fatalf("the dialog doesn't name the Bowel: %q", tt.Texts())
	}
	if u.near.sending.Peek() != nil {
		t.Fatal("sent before it was confirmed")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Advance(time.Second)
	if u.nearLink.open.Peek() || u.near.sending.Peek() != nil || hasTextPart(tt, "把配置发给") {
		t.Errorf("after 取消: open %v, sending %v", u.nearLink.open.Peek(), u.near.sending.Peek())
	}

	// Another code, while the dialog's window is still there: it asks
	// about the new Bowel.
	u.nearbyLinkHello(nearby.Device{Name: "书房的 Mac", Kind: nearby.KindMac, Addr: "192.168.1.61:7901"}, nil)
	tt.Advance(time.Second)
	if !hasTextPart(tt, "把配置发给 书房的 Mac？") {
		t.Fatalf("the second code's dialog doesn't name its Bowel: %q", tt.Texts())
	}
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Advance(time.Second)
	if u.nearLink.open.Peek() || hasTextPart(tt, "把配置发给") {
		t.Error("the dialog stayed open after 发送")
	}
	noUntracked(t, tt)
}

// A code whose Bowel doesn't answer says why, with no dialog.
func TestNearbyLinkNoAnswer(t *testing.T) {
	u := snapUI()
	u.nearbyLinkHello(nearby.Device{}, errors.New("192.168.1.60:7901 没有回应"))
	if u.nearLink.open.Peek() {
		t.Error("a dialog opened for a Bowel that didn't answer")
	}
	if got := u.set.toasts.Peek(); len(got) != 1 {
		t.Errorf("toasts %q", got)
	}
}
