package main

import "embed"

// iOS was not released with more skins built in than the default, so no
// update takes one away there and none is carried.
var (
	formerFS    embed.FS
	formerSkins []string
)
