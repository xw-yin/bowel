package main

// Menus are the system's: on macOS, NSMenu, with its look, its keys and
// its scrolling. Only the button that opens one is drawn here.

import (
	"slices"

	"github.com/egoist/mygo/ui"
)

// selectMenu is a drop-down choosing one of options into cur, as
// ui.Select, but opening the system's menu: words, if given, are what the
// options read as; a value of cur that is none of them (a prompt, as
// "移到…") shows as it is. Follow a choice with ui.Watch(cur.Get, …).
func selectMenu(p *pal, cur *ui.Signal[string], options, words []string) ui.Element {
	if words == nil {
		words = options
	}
	shown := func() string {
		c := cur.Get()
		if i := slices.Index(options, c); i >= 0 {
			return words[i]
		}
		return c
	}
	b := selectBtn(p, shown, ctlM, false)
	b.Menu(func(m *ui.Menu) { radioItems(m, cur, options, words) })
	return b
}

// radioItems fills m with options as radio items, the one cur holds
// marked; a choice sets cur.
func radioItems(m *ui.Menu, cur *ui.Signal[string], options, words []string) {
	if words == nil {
		words = options
	}
	now := cur.Peek()
	for i, o := range options {
		it := m.Item(words[i])
		it.Radio(o == now)
		it.OnClick(func() { cur.Set(o) })
	}
}
