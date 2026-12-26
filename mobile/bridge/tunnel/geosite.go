// Copyright (c) 2026 Oboo Cheng
// SPDX-License-Identifier: GPL-3.0-only

package tunnel

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"unsafe" // and go:linkname

	"github.com/metacubex/mihomo/common/singleflight"
	"github.com/metacubex/mihomo/component/geodata/memconservative"
	"github.com/metacubex/mihomo/component/geodata/router"
	C "github.com/metacubex/mihomo/constant"
	"google.golang.org/protobuf/encoding/protowire"
)

// iOS ends the tunnel at 50 MB, and mihomo's way to a GeoSite list passes
// through an object for each of its domains: the 110,000 of cn alone took
// 33 MB of heap as the core started, and 13 MB of it stayed, kept for a list
// asked for again. siteList answers from the list's bytes as the file has
// them, with where each domain starts, sorted. prepareSites puts one where
// mihomo looks for the matcher of a list before it loads it.

// mihomo's matchers by the list's name, and the domains they were made of.
//
//go:linkname siteMatchers github.com/metacubex/mihomo/component/geodata.loadGeoSiteMatcherSF
var siteMatchers singleflight.Group[router.DomainMatcher]

//go:linkname siteDomains github.com/metacubex/mihomo/component/geodata.loadGeoSiteMatcherListSF
var siteDomains singleflight.Group[[]*router.Domain]

var (
	siteRule   = regexp.MustCompile(`(?i)\bGEOSITE,\s*!?([^,\s"')]+)`)
	sitePolicy = regexp.MustCompile(`(?i)\bgeosite:([^\s"']+)`)
)

// siteNames returns the GeoSite lists a config names, but those narrowed to
// an attribute (google@cn), which mihomo filters itself.
func siteNames(config []byte) []string {
	var names []string
	add := func(s string) {
		s = strings.ToLower(strings.TrimPrefix(strings.TrimRight(s, ":"), "!"))
		if s != "" && !strings.Contains(s, "@") && !slices.Contains(names, s) {
			names = append(names, s)
		}
	}
	for _, m := range siteRule.FindAllSubmatch(config, -1) {
		add(string(m[1]))
	}
	for _, m := range sitePolicy.FindAllSubmatch(config, -1) {
		for s := range strings.SplitSeq(string(m[1]), ",") {
			add(s)
		}
	}
	return names
}

// prepareSites makes the matchers of the lists config names. One that can't
// be made is left to mihomo, which says what is wrong with it.
func prepareSites(config []byte) {
	file := C.Path.GetAssetLocation(C.GeositeName)
	if _, err := os.Stat(file); err != nil {
		return // mihomo downloads it
	}
	for _, name := range siteNames(config) {
		_, err, _ := siteMatchers.Do(name, func() (router.DomainMatcher, error) {
			b, err := memconservative.Decode(file, name)
			if err != nil {
				return nil, err
			}
			return newSiteList(b)
		})
		if err != nil {
			siteMatchers.Forget(name)
		}
	}
}

// forgetSiteDomains lets go of the domains mihomo made matchers of, as for a
// rule added since the start.
func forgetSiteDomains() { siteDomains.Reset() }

// siteList is a GeoSite list: a router.DomainMatcher.
type siteList struct {
	// data is the list as the file has it, and full and suffix where the
	// values in it start, each after its length, by value: the names
	// themselves, and those whose subdomains match too.
	data         []byte
	full, suffix []uint32
	// keywords are part of a name, patterns match it.
	keywords []string
	patterns []*regexp.Regexp
	count    int
}

// newSiteList reads a router.GeoSite, which it keeps.
func newSiteList(b []byte) (*siteList, error) {
	l := &siteList{data: b}
	for at := 0; at < len(b); {
		num, typ, n := protowire.ConsumeTag(b[at:])
		if n < 0 {
			return nil, protowire.ParseError(n)
		}
		at += n
		if num != 2 || typ != protowire.BytesType {
			if n = protowire.ConsumeFieldValue(num, typ, b[at:]); n < 0 {
				return nil, protowire.ParseError(n)
			}
			at += n
			continue
		}
		d, n := protowire.ConsumeBytes(b[at:])
		if n < 0 {
			return nil, protowire.ParseError(n)
		}
		if err := l.add(at+n-len(d), d); err != nil {
			return nil, err
		}
		at += n
	}
	by := func(a, b uint32) int { return cmp.Compare(l.value(a), l.value(b)) }
	slices.SortFunc(l.full, by)
	slices.SortFunc(l.suffix, by)
	l.full, l.suffix = slices.Clip(l.full), slices.Clip(l.suffix)
	return l, nil
}

// add reads a router.Domain, d, which starts at in the data.
func (l *siteList) add(start int, d []byte) error {
	kind, value := router.Domain_Plain, -1
	for at := 0; at < len(d); {
		num, typ, n := protowire.ConsumeTag(d[at:])
		if n < 0 {
			return protowire.ParseError(n)
		}
		at += n
		switch {
		case num == 1 && typ == protowire.VarintType:
			v, _ := protowire.ConsumeVarint(d[at:])
			kind = router.Domain_Type(v)
		case num == 2 && typ == protowire.BytesType:
			value = at
		}
		if n = protowire.ConsumeFieldValue(num, typ, d[at:]); n < 0 {
			return protowire.ParseError(n)
		}
		at += n
	}
	if value < 0 {
		return fmt.Errorf("a domain without a value")
	}
	l.count++
	at := uint32(start + value)
	switch kind {
	case router.Domain_Full, router.Domain_Domain:
		_, n := binary.Uvarint(l.data[at:])
		v := l.bytes(at)
		for i, c := range v {
			if 'A' <= c && c <= 'Z' {
				l.data[int(at)+n+i] = c + 'a' - 'A'
			}
		}
		if kind == router.Domain_Full {
			l.full = append(l.full, at)
		} else {
			l.suffix = append(l.suffix, at)
		}
	case router.Domain_Plain:
		l.keywords = append(l.keywords, string(l.bytes(at)))
	case router.Domain_Regex:
		re, err := regexp.Compile(string(l.bytes(at)))
		if err != nil {
			return err
		}
		l.patterns = append(l.patterns, re)
	default:
		return fmt.Errorf("unsupported domain type %v", kind)
	}
	return nil
}

func (l *siteList) bytes(at uint32) []byte {
	v, n := binary.Uvarint(l.data[at:])
	return l.data[int(at)+n:][:v]
}

func (l *siteList) value(at uint32) string {
	b := l.bytes(at)
	return unsafe.String(unsafe.SliceData(b), len(b))
}

func (l *siteList) has(in []uint32, name string) bool {
	_, ok := slices.BinarySearchFunc(in, name, func(at uint32, name string) int { return cmp.Compare(l.value(at), name) })
	return ok
}

// ApplyDomain reports whether the list has domain.
func (l *siteList) ApplyDomain(domain string) bool {
	name := strings.ToLower(domain)
	if l.has(l.full, name) {
		return true
	}
	for s := name; s != ""; {
		if l.has(l.suffix, s) {
			return true
		}
		_, s, _ = strings.Cut(s, ".")
	}
	for _, k := range l.keywords {
		if strings.Contains(domain, k) {
			return true
		}
	}
	for _, re := range l.patterns {
		if re.MatchString(domain) {
			return true
		}
	}
	return false
}

// Count returns how many domains the list has.
func (l *siteList) Count() int { return l.count }
