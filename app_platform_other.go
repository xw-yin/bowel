//go:build !android && !ios

package main

import "github.com/oboo/moho/internal/settings"

// onAndroid is whether the app runs on Android (app_android.go).
const onAndroid = false

// platformCore is "" here: the bundled core is in the app's resources.
func platformCore() string { return "" }

// platformSetup does nothing on desktops.
func platformSetup(*App) {}

// platformStart does nothing on desktops.
func platformStart(*App) {}

// platformTakeOver does nothing on desktops: only an update leaves a core.
func platformTakeOver(*App) {}

// platformUseCore does nothing on desktops: the core makes its own device.
func platformUseCore(*App, settings.Settings) {}
