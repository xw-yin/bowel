//go:build !darwin || ios

package tun

func signedApart(bundled, installed string) bool { return false }
