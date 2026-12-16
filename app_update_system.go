package main

// What the system must have for an update to run. On Linux, this version
// and the ones after it draw with MyGo 1.0, which needs GTK 4.14 or later:
// on an older system the update would replace the files of a user install
// (~/.local) and then not start at all. An update there is not installed,
// and the app says why. Packages (deb, rpm, AUR) are held back by their
// own dependencies and never update themselves.

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/oboo/moho/internal/i18n"
)

// updateGTKMinor is the GTK 4 an update needs: 4.14.
const updateGTKMinor = 14

// updateBlocked says why this system cannot run an update, "" when it can
// or cannot tell. Tests replace it.
var updateBlocked = func() string {
	if runtime.GOOS != "linux" {
		return ""
	}
	return gtkTooOld(gtkInstalled(gtkLibDirs()))
}

// gtkLibDirs are where the distributions put libgtk: the multiarch
// directory of Debian and Ubuntu, Fedora's lib64, Arch's lib.
func gtkLibDirs() []string {
	multi := map[string]string{"amd64": "x86_64-linux-gnu", "arm64": "aarch64-linux-gnu", "arm": "arm-linux-gnueabihf"}[runtime.GOARCH]
	dirs := []string{"/usr/lib64", "/usr/lib", "/lib64", "/lib"}
	if multi != "" {
		dirs = append([]string{"/usr/lib/" + multi, "/lib/" + multi}, dirs...)
	}
	return dirs
}

// gtkFound is the GTK a system has, as its libraries' file names say.
type gtkFound struct {
	minor, micro int
	gtk4         bool // a libgtk-4 is there, of version 4.minor.micro
	gtk3         bool // a libgtk-3 is there
}

// gtkInstalled reads the GTK in dirs from its libraries' names, which carry
// the version: libgtk-4.so.1.1400.2 is GTK 4.14.2. The newest one counts.
func gtkInstalled(dirs []string) gtkFound {
	var f gtkFound
	for _, dir := range dirs {
		if m, _ := filepath.Glob(filepath.Join(dir, "libgtk-3.so.0*")); len(m) > 0 {
			f.gtk3 = true
		}
		names, _ := filepath.Glob(filepath.Join(dir, "libgtk-4.so.1.*"))
		for _, name := range names {
			v := strings.Split(strings.TrimPrefix(filepath.Base(name), "libgtk-4.so.1."), ".")
			if len(v) != 2 {
				continue
			}
			mm, err1 := strconv.Atoi(v[0])
			micro, err2 := strconv.Atoi(v[1])
			if err1 != nil || err2 != nil {
				continue
			}
			if minor := mm / 100; !f.gtk4 || minor > f.minor || minor == f.minor && micro > f.micro {
				f.minor, f.micro, f.gtk4 = minor, micro, true
			}
		}
	}
	return f
}

// gtkTooOld says what the system lacks, "" when its GTK will do or there
// is no telling: a system with neither GTK in the usual places lays its
// libraries out otherwise (NixOS, a Flatpak), and is left to try.
func gtkTooOld(f gtkFound) string {
	switch {
	case f.gtk4 && f.minor >= updateGTKMinor:
		return ""
	case f.gtk4:
		return fmt.Sprintf(i18n.T("新版本需要 GTK 4.14 或更高，这台电脑是 GTK 4.%d.%d：请先升级系统，再更新 Bowel", "The new version needs GTK 4.14 or later, and this computer has GTK 4.%d.%d: upgrade the system first, then update Bowel"), f.minor, f.micro)
	case f.gtk3:
		return i18n.T("新版本需要 GTK 4.14 或更高，这台电脑没有 GTK 4：请先装上 GTK 4（Debian、Ubuntu 是 libgtk-4-1）或升级系统，再更新 Bowel", "The new version needs GTK 4.14 or later, and this computer has no GTK 4: install it (libgtk-4-1 on Debian and Ubuntu) or upgrade the system first, then update Bowel")
	}
	return ""
}
