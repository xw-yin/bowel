//go:build (!darwin && !windows) || ios

package main

// pumpUntil waits for done.
func pumpUntil(done <-chan struct{}) { <-done }
