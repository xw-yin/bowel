package mihomo

// What an answer of the core holds is mostly said over and over: each group
// lists every node's name, and each node has the address of every test.
// Decoded, each of them is a string of its own, and each node's tests a slice
// with room for more. A kept answer (kept.go) stays for as long as nothing
// changes, so it is made to hold each string once and no spare room.

// words are the strings of one answer, each by itself.
type words map[string]string

func (w words) one(s string) string {
	if s == "" {
		return ""
	}
	if k, ok := w[s]; ok {
		return k
	}
	w[s] = s
	return s
}

func (a *proxiesAnswer) tidy() {
	w := words{}
	for name, p := range a.Proxies {
		p.tidy(w)
		a.Proxies[name] = p
	}
}

func (a *providersAnswer) tidy() {
	w := words{}
	for name, p := range a.Providers {
		p.Proxies = exact(p.Proxies)
		for i := range p.Proxies {
			p.Proxies[i].tidy(w)
		}
		a.Providers[name] = p
	}
}

func (p *Proxy) tidy(w words) {
	p.Name, p.Type, p.Now, p.Icon, p.DialerProxy = w.one(p.Name), w.one(p.Type), w.one(p.Now), w.one(p.Icon), w.one(p.DialerProxy)
	for i, n := range p.All {
		p.All[i] = w.one(n)
	}
	p.All, p.History = exact(p.All), exact(p.History)
	if len(p.Extra) == 0 {
		return
	}
	extra := make(map[string]URLTests, len(p.Extra))
	for url, t := range p.Extra {
		t.History = exact(t.History)
		extra[w.one(url)] = t
	}
	p.Extra = extra
}

// exact is s without spare room.
func exact[T any](s []T) []T {
	if len(s) == cap(s) {
		return s
	}
	return append(make([]T, 0, len(s)), s...)
}
