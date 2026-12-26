//go:build !ios

package main

import "embed"

//go:embed skins/broadsheet/skin.json skins/phosphor/skin.json skins/neon/skin.json skins/blueprint/skin.json
//go:embed skins/sakura/skin.json skins/shanshui/skin.json skins/celadon/skin.json skins/dunhuang/skin.json
//go:embed skins/dusk/skin.json skins/aurora/skin.json skins/obsidian/skin.json skins/riso/skin.json
//go:embed skins/mrrobot/skin.json skins/machine/skin.json skins/samaritan/skin.json skins/christmas/skin.json
//go:embed skins/aurora/*.png
var formerFS embed.FS

// formerSkins are the packs that were built in once (skin_former.go).
var formerSkins = []string{"broadsheet", "phosphor", "neon", "blueprint", "sakura", "shanshui", "celadon", "dunhuang",
	"dusk", "aurora", "obsidian", "riso", "mrrobot", "machine", "samaritan", "christmas"}
