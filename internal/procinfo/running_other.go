//go:build (!darwin && !linux && !windows) || ios

package procinfo

func running() []string { return nil }
