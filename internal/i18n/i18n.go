// Package i18n holds the interface's language. Strings are written in
// place as pairs, T("中文", "English"), so each reads where it is used.
// Other languages are tables keyed by the Chinese of the pair (ja.go,
// hant.go); a string missing from them falls back to English for Japanese
// and to Simplified Chinese for Traditional.
package i18n

import (
	"maps"
	"sync/atomic"
)

// Languages are the interface's languages, in the order the settings list them.
var Languages = []string{"zh", "zh-Hant", "en", "ja"}

// Names are the languages as the settings show them, each in itself.
var Names = map[string]string{"zh": "简体中文", "zh-Hant": "繁體中文", "en": "English", "ja": "日本語"}

const (
	zh int32 = iota
	en
	ja
	hant
)

var lang atomic.Int32

// Known says whether l is one of Languages.
func Known(l string) bool {
	_, ok := Names[l]
	return ok
}

// Set changes the interface's language. Unknown languages are Chinese.
func Set(l string) {
	switch l {
	case "en":
		lang.Store(en)
	case "ja":
		lang.Store(ja)
	case "zh-Hant":
		lang.Store(hant)
	default:
		lang.Store(zh)
	}
}

// Lang is the interface's language, one of Languages.
func Lang() string {
	switch lang.Load() {
	case en:
		return "en"
	case ja:
		return "ja"
	case hant:
		return "zh-Hant"
	}
	return "zh"
}

// En says whether the interface is in English.
func En() bool { return lang.Load() == en }

// T is the pair's string in the interface's language. Strings are
// written for a Mac; on other systems "Mac" reads as "computer" does in
// that language (computer.go).
func T(zhs, ens string) string {
	s := pair(zhs, ens)
	if notMac {
		return computer(s, lang.Load())
	}
	return s
}

// addition is one file's words for ja.go's and hant.go's tables.
type addition struct {
	ja, hant map[string]string
	missing  bool // only for what the tables have no words for yet
}

var additions []addition

// add and addMissing are for the init functions of this package's files.
func add(ja, hant map[string]string)        { additions = append(additions, addition{ja: ja, hant: hant}) }
func addMissing(ja, hant map[string]string) { additions = append(additions, addition{ja, hant, true}) }

// japanese and traditional are the whole tables.
var (
	japanese    = table{base: jaTable, of: func(a addition) map[string]string { return a.ja }}
	traditional = table{base: hantTable, of: func(a addition) map[string]string { return a.hant }}
)

// table is a language's words, put together when one is first looked up: a
// run in Chinese or English never does.
type table struct {
	base map[string]string
	of   func(addition) map[string]string
	all  atomic.Pointer[map[string]string]
}

func (t *table) words() map[string]string {
	if m := t.all.Load(); m != nil {
		return *m
	}
	n := len(t.base)
	for _, a := range additions {
		n += len(t.of(a))
	}
	m := make(map[string]string, n)
	maps.Copy(m, t.base)
	for _, a := range additions {
		for k, v := range t.of(a) {
			if _, there := m[k]; !there || !a.missing {
				m[k] = v
			}
		}
	}
	t.all.Store(&m) // two at once make the same
	return m
}

func pair(zhs, ens string) string {
	switch lang.Load() {
	case en:
		return ens
	case ja:
		if s, ok := japanese.words()[zhs]; ok {
			return s
		}
		return ens
	case hant:
		if s, ok := traditional.words()[zhs]; ok {
			return s
		}
	}
	return zhs
}

// Every is the pair's string in each of Languages, for recognising a
// value saved in whichever language the interface showed then.
func Every(zhs, ens string) []string {
	out := []string{zhs, ens}
	if s, ok := japanese.words()[zhs]; ok {
		out = append(out, s)
	}
	if s, ok := traditional.words()[zhs]; ok {
		out = append(out, s)
	}
	return out
}
