package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// Small line icons drawn in the text's color.
)

var (
	openIcon     = icon(`<path d="M14 5h5v5"/><path d="M19 5l-6 6"/><path d="M10 19H5v-5"/><path d="M5 19l6-6"/>`)
	awayIcon     = icon(`<path d="M5 12h14"/><path d="M13 6l6 6-6 6"/>`)
	infoIcon     = icon(`<circle cx="12" cy="12" r="9"/><path d="M12 11v5.5"/><path d="M12 7.6v.01"/>`)
	nextIcon     = icon(`<path d="M9 6l6 6-6 6"/>`)
	scanIcon     = icon(`<path d="M4 8V5.5A1.5 1.5 0 0 1 5.5 4H8"/><path d="M16 4h2.5A1.5 1.5 0 0 1 20 5.5V8"/><path d="M20 16v2.5a1.5 1.5 0 0 1-1.5 1.5H16"/><path d="M8 20H5.5A1.5 1.5 0 0 1 4 18.5V16"/><path d="M7.5 12h9"/>`)
	refreshIcon  = icon(`<path d="M20 11a8 8 0 1 0-2.3 5.7"/><path d="M20 5v6h-6"/>`)
	editIcon     = icon(`<path d="M4 20l1-4.5L16.5 4a2.1 2.1 0 0 1 3 0l.5.5a2.1 2.1 0 0 1 0 3L8.5 19 4 20z"/><path d="M14.5 6l3.5 3.5"/>`)
	checkIcon    = icon(`<path d="M5 12.5l4.5 4.5L19 7.5"/>`)
	sortDownIcon = icon(`<path d="M12 5v14"/><path d="M6 13l6 6 6-6"/>`)
	sortUpIcon   = icon(`<path d="M12 19V5"/><path d="M6 11l6-6 6 6"/>`)
	uploadIcon   = icon(`<path d="M12 15V4"/><path d="M7.5 8.5 12 4l4.5 4.5"/><path d="M5 14v4a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2v-4"/>`)
)

// infoTip is an ⓘ whose tooltip says text, and says it to a screen
// reader too. A TV has none: the remote would stop at it, and it shows no
// tooltips.
func infoTip(p *pal, key, text string) ui.Element {
	if tvMode() {
		return ui.Box().Key(key)
	}
	b := ui.ButtonBase().Key(key).Group().Style(s.Width(18), s.Height(18), s.NoShrink(true), s.Justify(s.Center), s.Align(s.Center), s.Radius(p.r(radiusPill)), s.Cursor(s.CursorDefault)).Label(text).Tooltip(text)
	b.Children(func() {
		ui.Icon(infoIcon).Style(s.Width(13), s.Height(13), s.TextColor(p.faint), s.GroupHover(s.TextColor(p.ink2)))
	})
	return b
}

// icon is a 24×24 line glyph drawn in the text color, from its SVG shapes.
func icon(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}
