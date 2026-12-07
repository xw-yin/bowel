//go:build !windows

package tun

// ServiceSupported is whether this OS offers the optional Windows TUN service.
const ServiceSupported = false

// RunService runs the Windows TUN service entry point; unused elsewhere.
func RunService([]string) int { return launchBadArgs }

// ServiceState reports the optional Windows TUN service status.
func ServiceState(bundled, dst string) ServiceStatus { return ServiceStatus{} }

// InstallService installs and starts the optional Windows TUN service.
func InstallService(src, dst string) error { return nil }

// UninstallService stops and removes the optional Windows TUN service.
func UninstallService(dst string) error { return nil }
