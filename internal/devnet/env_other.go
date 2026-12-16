//go:build (!darwin && !linux && !windows) || ios

package devnet

import "context"

func osDetect(context.Context) ([]Route, []Resolver, []string) { return nil, nil, nil }
