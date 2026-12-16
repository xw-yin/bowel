package main

// The order of providers, route groups and rule sets, by a TV's remote: on
// the desktop's pages a TV shows (tvFull) the order is dragged, which a
// remote cannot do, so under tvMode() each such row has ↑ and ↓ beside it,
// as a phone's rows have (provPhoneMore, routesPhoneRow).

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// tvMoves is a row's ↑ and ↓ on a TV, reached from the row with →. key
// names the row, name is said with each; up or down is nil at that end.
// The focus stays with the row as it moves, made anew where it went: on
// the button pressed, or on the other one once the row reaches the end.
func (u *UI) tvMoves(p *pal, key, name string, up, down func()) ui.Element {
	s := u.tvs()
	moves := [2]func(){up, down}
	labels := [2]string{
		fmt.Sprintf(i18n.T("上移 %s", "Move %s up"), name),
		fmt.Sprintf(i18n.T("下移 %s", "Move %s down"), name),
	}
	keys := [2]string{"tv-moved:" + key + ":0", "tv-moved:" + key + ":1"}
	for i := range 2 {
		if s.refocus == keys[i] && moves[i] == nil { // at the end now: the way back
			s.refocus = keys[1-i]
			break
		}
	}
	return ui.Column().Key("tv-moves:"+key).Style(style.Gap(2), style.NoShrink(true), style.Justify(style.Center)).Children(func() {
		for i, mark := range []string{"↑", "↓"} {
			on := moves[i] != nil
			ink, edge := p.ink, p.hair
			if !on {
				ink, edge = p.faint, p.hair2
			}
			b := ui.ButtonBase().Key(i).Style(style.Width(34), style.Height(24), style.Radius(p.r(radiusBox)), style.Justify(style.Center), style.Align(style.Center), style.BorderWidth(1), style.BorderColor(edge)).Label(labels[i]).Disabled(!on)
			tvFocusRoom(b, p)
			u.tvRefocus(b, keys[i])
			b.OnClick(func() {
				if moves[i] != nil {
					moves[i]()
					u.tvFocusBack(keys[i])
				}
			})
			b.Children(func() {
				ui.Text(mark).Style(style.FontSize(15), style.FontWeight(600), tvInk(p, ink))
			})
		}
	})
}
