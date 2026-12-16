//go:build !darwin || ios

package netsetup

import (
	"context"
	"errors"
)

// Supported says whether this system has networksetup, and with it the
// rule.
const Supported = false

// run is networksetup's alone: there is none here.
func run(context.Context, string, ...string) (string, error) {
	return "", errors.New("netsetup: not on this system")
}

// Ready says whether the rule is installed for this user.
func Ready() bool { return false }

// Authorize installs the rule, where there is networksetup.
func Authorize(string) error { return errors.New("netsetup: not on this system") }
