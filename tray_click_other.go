//go:build (!darwin && !windows) || ios

package main

import "time"

// doubleClickTime is Windows' default: on Linux a click on the icon opens
// the window already, and no double click is told apart.
func doubleClickTime() time.Duration { return defaultDoubleClick }
