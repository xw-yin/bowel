package main

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// commonRegionCount is how many regions lead the 地区 row until the user
// chooses their own.
const commonRegionCount = 6

func regionMenuLabel(code string) string {
	name := provRegionName(code)
	if code == "" || name == code {
		return name
	}
	return code + " · " + name
}

// regionCounts is how many nodes leave from each country.
func regionCounts(nodes []NodeView) map[string]int {
	counts := map[string]int{}
	for _, n := range nodes {
		if pl := n.Where.Place; pl != nil {
			counts[pl.Country]++
		}
	}
	return counts
}

// commonOf is the common list: the saved one, or the regions with the most
// nodes.
func commonOf(saved []string, counts map[string]int) []string {
	if len(saved) > 0 {
		return slices.Clone(saved)
	}
	out := slices.Collect(maps.Keys(counts))
	slices.SortFunc(out, func(a, b string) int {
		return cmp.Or(cmp.Compare(counts[b], counts[a]), cmp.Compare(a, b))
	})
	return out[:min(len(out), commonRegionCount)]
}

// regionLists sorts the regions into the common ones, in the list's order,
// and the rest, by code. A region with no node now is left out unless it is
// in keep, so one the subscription dropped comes back with its nodes.
func regionLists(saved, keep []string, counts map[string]int) (common, rest []string) {
	for _, r := range commonOf(saved, counts) {
		if !slices.Contains(common, r) && (counts[r] > 0 || slices.Contains(keep, r)) {
			common = append(common, r)
		}
	}
	for r := range counts {
		if !slices.Contains(common, r) {
			rest = append(rest, r)
		}
	}
	for _, r := range keep {
		if counts[r] == 0 && !slices.Contains(common, r) && !slices.Contains(rest, r) {
			rest = append(rest, r)
		}
	}
	slices.Sort(rest)
	return common, rest
}

// movedEarlier is list with v one place nearer the front.
func movedEarlier(list []string, v string) []string {
	if i := slices.Index(list, v); i > 0 {
		list[i-1], list[i] = list[i], list[i-1]
	}
	return list
}

// commonEditor is the 地区 row while the common regions are being chosen
// (调整常用地区… in its menu, regionMenu): the common ones lead that menu. A
// change applies to every route group at once. The first one turns the
// regions picked by node count into the user's own list; taking out the last
// goes back to picking.
func (u *UI) commonEditor(p *pal, saved []string, counts map[string]int, label func(string) (string, string)) {
	auto := commonOf(nil, counts)
	change := func(fn func([]string) []string) {
		u.changeRouting(func(s *settings.Settings) {
			list := s.CommonRegions
			if len(list) == 0 {
				list = auto
			}
			s.CommonRegions = fn(slices.Clone(list))
		}, nil)
	}
	common, rest := regionLists(saved, saved, counts)
	ui.Text(i18n.T("点选常用地区", "Pick common regions")).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.NoWrap(true), style.Margin(0, 6, 0, 0))
	for i, r := range common {
		text, widest := label(r)
		chip(p, r, text, widest, true, func() {
			change(func(l []string) []string { return toggled(l, r) })
		})
		if i > 0 {
			u.moveChip(p, r, func() {
				change(func(l []string) []string { return movedEarlier(l, r) })
			})
		}
	}
	for _, r := range rest {
		text, widest := label(r)
		chip(p, r, text, widest, false, func() {
			change(func(l []string) []string { return toggled(l, r) })
		})
	}
	if len(saved) > 0 {
		reset := i18n.T("恢复默认", "Reset")
		chip(p, "reset", reset, reset, false, func() {
			u.changeRouting(func(s *settings.Settings) { s.CommonRegions = nil }, nil)
		})
	}
	done := i18n.T("完成", "Done")
	chip(p, "done", done, done, false, func() { u.cellRegionsEdit().Set(false) })
}

// moveChip moves common region r one place nearer the front.
func (u *UI) moveChip(p *pal, r string, onClick func()) {
	name := fmt.Sprintf(i18n.T("%s 前移", "Move %s earlier"), r)
	b := ui.ButtonBase().Key("move"+r).Group().Style(style.Padding(3, 4), style.Radius(p.r(radiusPill)), style.NoShrink(true)).Label(name).Tooltip(name)
	b.OnClick(onClick).Children(func() {
		ui.Text("←").Style(style.FontSize(textMeta), style.TextColor(p.mute), style.NoWrap(true))
	})
}
