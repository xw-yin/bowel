// Package droidvpn is Android's side of taking the device over: the VPN
// service that gives the core its TUN descriptor, and where the core the app
// ships as lib<name>.so is. It is a native module, implemented in Kotlin
// (see AGENTS.md); elsewhere its constructor reports errors.ErrUnsupported.
package droidvpn

import "io"

// VPN is Android's VpnService, as the app drives it.
//
//mygo:native
type VPN interface {
	// LibDir is the app's nativeLibraryDir, where the executables it ships
	// as lib<name>.so are, the only files it may run.
	LibDir() string
	// Prepare asks the user to let the app be the VPN, when it is not yet:
	// the system's dialog. It reports whether the app may be.
	Prepare() (bool, error)
	// Start starts the VPN service, which brings its TUN device up and runs
	// c with the device as fd 3, and returns the core's pid. Both are in a
	// process of their own, and outlive this one when Android ends it: the
	// core is then taken over by its pid. The VPN lasts as long as the core.
	Start(o Options, c Core) (int64, error)
	// Await waits until the core pid has ended, and says how it did ("exit
	// status 2"), "" when not known. pid is one Start returned, in this run
	// of the app or in one before.
	Await(pid int64) string
	// Shut ends the core and takes the VPN down. (Not Close: a native
	// object's Close releases the object, and the app keeps this one.)
	Shut() error
	// StoppedAway reports whether the user turned the VPN off while this
	// process was not there to be told, and forgets it.
	StoppedAway() bool
	// Up reports whether the VPN is up.
	Up() bool

	// OnEvent calls f with what the system's side asks of the app, as the
	// Flutter app's VPN service did: "on" (the Quick Settings tile, the
	// system's always-on VPN, a restart after the app was killed, the phone
	// starting up), "off" (the tile, the notification's Disconnect),
	// "revoked" (the user, or another app, took the VPN) and "mode:<mode>"
	// (the notification's next-mode button). What came before f was set,
	// as when one of them started the app, is delivered to it first.
	OnEvent(f func(event string)) io.Closer
	// SetWanted records whether the VPN should be on, in a file that
	// outlives the process: a restart after a kill, an update or the
	// phone's start bring the VPN back from it, without the app's window.
	// boot is false when the user turned that off for the phone's start.
	SetWanted(on, boot bool)
	// AlwaysOn reports whether the system runs this app as its always-on
	// VPN; known only while the VPN is up (VpnService.isAlwaysOn).
	AlwaysOn() bool
	// Notify shows the VPN's notification as s says, once it runs.
	Notify(s Status)

	// SetHideFromRecents keeps the app out of the recent apps, or not.
	SetHideFromRecents(on bool)
	// Apps is the apps on the phone's launcher and on a TV's, which the
	// VPN can leave out and rules can name, sorted by name.
	Apps() ([]App, error)
	// AppIcon is the icon of package pkg as a PNG of size by size pixels,
	// empty when the app can't see pkg or its icon can't be drawn.
	AppIcon(pkg string, size int) []byte
	// CanSee reports whether the app can see package pkg: from Android 11
	// only those with a launcher icon, and a rule for another never matches.
	CanSee(pkg string) bool
	// KeepAlive is what keeps the VPN from being stopped in the background.
	KeepAlive() KeepAlive
	// OpenKeepAlive opens a screen of the system's: "battery" asks to be
	// let off battery optimization, "autostart" the vendor's screen for
	// starting in the background, "app" this app's details, "vpn" the
	// system's VPN settings (always-on, block connections without VPN). It
	// reports whether one opened.
	OpenKeepAlive(screen string) bool
}

// Status is what the VPN's notification says.
type Status struct {
	// Text is the line under the title; Big the lines it opens to (""
	// leaves it one line). SubText is the header's (the mode, LAN sharing).
	Text, Big, SubText string
	// NextMode is the mode the first button switches to, and NextLabel its
	// label; no button when "". StopLabel is Disconnect's.
	NextMode, NextLabel, StopLabel string
}

// App is an app on the phone.
type App struct {
	Package, Name string
}

// KeepAlive is what the system does to an app in the background.
type KeepAlive struct {
	// BatteryExempt: the app is let off battery optimization.
	BatteryExempt bool
	// AlwaysOn: the system runs the VPN as its always-on one (only known
	// while it is up).
	AlwaysOn bool
	// Autostart: the vendor has a screen of its own for starting in the
	// background (Vendor, lower case), which OpenKeepAlive("autostart") opens.
	Autostart bool
	Vendor    string
}

// Core is the core the VPN service runs.
type Core struct {
	Bin  string
	Args []string
	Dir  string
	Env  []string
	// Log is the file that takes what it prints, emptied first.
	Log string
}

// Options are what the TUN device is made with.
type Options struct {
	// Session names the VPN in the system's settings and notification.
	Session string
	MTU     int32
	// Excluded are packages whose traffic goes around the VPN; the app
	// itself always does, its core included.
	Excluded []string
	// OwnerSocket is where the core asks which app opened a connection
	// (mobile/android/owner); the service answers there, with
	// ConnectivityManager.getConnectionOwnerUid, while the VPN is up. ""
	// asks nothing.
	OwnerSocket string
}
