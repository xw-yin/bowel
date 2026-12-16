//go:build windows

package main

import "golang.org/x/sys/windows"

var procSetProcessWorkingSetSize = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetProcessWorkingSetSize")

// trimWorkingSet asks Windows to move unused resident pages out of the
// process working set when the app sits hidden in the system tray.
func trimWorkingSet() {
	const trim = ^uintptr(0)
	_, _, _ = procSetProcessWorkingSetSize.Call(uintptr(windows.CurrentProcess()), trim, trim)
}
