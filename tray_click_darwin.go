//go:build !ios

package main

import (
	"time"

	"github.com/ebitengine/purego/objc"
)

// doubleClickTime is the double click time set in macOS' mouse and
// trackpad settings (NSEvent.doubleClickInterval).
func doubleClickTime() time.Duration {
	c := objc.ID(objc.GetClass("NSEvent"))
	if c == 0 {
		return defaultDoubleClick
	}
	s := objc.Send[float64](c, objc.RegisterName("doubleClickInterval"))
	if s <= 0 || s > 5 {
		return defaultDoubleClick
	}
	return time.Duration(s * float64(time.Second))
}
