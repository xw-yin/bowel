package main

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/speed"
)

type pageView struct {
	tests map[speed.Target]int
	pings map[string]int
}

// viewSet is what a window shows now that shows a test's result: each
// test and ping with the number of elements showing it. An element adds
// its own as it is made (see, seePing) and takes them away as it goes, so
// a list that makes only the rows in view counts only those.
type viewSet struct {
	win    string
	tabbed bool
	active string
	pages  map[string]*pageView
	// told is whether the app has been told of the set as it is.
	told bool
}

func (v *viewSet) bucket(page string) *pageView {
	if !v.tabbed {
		page = ""
	}
	if v.pages == nil {
		v.pages = map[string]*pageView{}
	}
	b := v.pages[page]
	if b == nil {
		b = &pageView{tests: map[speed.Target]int{}, pings: map[string]int{}}
		v.pages[page] = b
	}
	return b
}

// watch makes what window win ("window" or "panel") shows that shows a
// test's result known to the app, for as long as the view calling it
// lasts: the app keeps tested what the window shows.
func (u *UI) watch(win string) {
	c := ui.Current()
	if u.views == nil {
		u.views = map[*ui.Context]*viewSet{}
	}
	u.views[c] = &viewSet{win: win, told: true}
	ui.OnCleanup(func() { delete(u.views, c) })
}

// setViewPage records the active desktop tab for window c so hidden keep-alive
// tabs do not keep their nodes marked as visible to the background tester.
func (u *UI) setViewPage(c *ui.Context, pg string) {
	v := u.views[c]
	if v == nil {
		return
	}
	norm := "home"
	switch pg {
	case "activity", "providers", "routes", "settings":
		norm = pg
	}
	v.tabbed = true
	if v.active == norm {
		return
	}
	v.active = norm
	u.tellSoon(c.Post, v)
}

// see notes that the element being made shows node's delay on url, until
// it goes.
func (u *UI) see(node, url string) { u.seeOn("home", node, url) }

// seeOn is see scoped to desktop tab page.
func (u *UI) seeOn(page, node, url string) {
	if node != "" && url != "" {
		u.seeing(page, func(b *pageView, n int) { addCount(b.tests, speed.Target{Node: node, URL: url}, n) })
	}
}

// seePing notes that the element being made shows node's ping, until it
// goes.
func (u *UI) seePing(node string) { u.seePingOn("home", node) }

// seePingOn is seePing scoped to desktop tab page.
func (u *UI) seePingOn(page, node string) {
	if node != "" {
		u.seeing(page, func(b *pageView, n int) { addCount(b.pings, node, n) })
	}
}

// seeing adds one to the window's count with add now, and takes it away
// as the element being made goes; the app hears of the change once the
// handlers and views of the moment are done.
func (u *UI) seeing(page string, add func(b *pageView, n int)) {
	c := ui.Current()
	v := u.views[c]
	if v == nil {
		return
	}
	b := v.bucket(page)
	add(b, 1)
	u.tellSoon(c.Post, v)
	ui.OnCleanup(func() {
		add(b, -1)
		u.tellSoon(c.Post, v)
	})
}

func addCount[K comparable](m map[K]int, k K, n int) {
	if m[k] += n; m[k] <= 0 {
		delete(m, k)
	}
}

// tellSoon has the views told on the window's post, once, if they changed:
// it is called from a cleanup too, where the window may be gone.
func (u *UI) tellSoon(post func(func()), v *viewSet) {
	if !v.told {
		return
	}
	v.told = false
	post(func() { u.tell(v) })
}

// tell tells the app what window v shows, if it does not know.
func (u *UI) tell(v *viewSet) {
	v.told = true
	key := ""
	if v.tabbed {
		key = v.active
	}
	var cur viewing
	if b := v.pages[key]; b != nil {
		cur = viewing{tests: make([]speed.Target, 0, len(b.tests)), pings: make([]string, 0, len(b.pings))}
		for t := range b.tests {
			cur.tests = append(cur.tests, t)
		}
		for n := range b.pings {
			cur.pings = append(cur.pings, n)
		}
	}
	slices.SortFunc(cur.tests, func(a, b speed.Target) int {
		if c := strings.Compare(a.Node, b.Node); c != 0 {
			return c
		}
		return strings.Compare(a.URL, b.URL)
	})
	slices.Sort(cur.pings)
	last := u.seen[v.win]
	if slices.Equal(last.tests, cur.tests) && slices.Equal(last.pings, cur.pings) {
		return
	}
	if u.seen == nil {
		u.seen = map[string]viewing{}
	}
	u.seen[v.win] = cur
	if u.app != nil {
		u.app.setViewing(v.win, cur)
	}
}
