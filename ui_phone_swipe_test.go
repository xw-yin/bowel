package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// A pushed page leaves Escape to nobody on a phone: the shell taking it, as
// something to close first, had iOS's swipe move no page.
func TestPhonePushedPageLeavesEscape(t *testing.T) {
	u := fixtureUI()
	u.page.Set("settings")
	tt := ui.NewTester(func() {
		u.escapes(true)
		u.window(windowPal(palette()))
	}, phoneW, phoneH)
	tt.Advance(time.Second)
	u.phonePush("/settings/sec/general")
	tt.Advance(time.Second)
	b := u.phone.router.BeginBack()
	b.Update(0.5)
	b.Cancel()
	tt.Advance(time.Second)
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if got := u.phone.router.Path(); got != "/settings/sec/general" {
		t.Errorf("Escape went back to %s: a finger going back moves no page", got)
	}
}
