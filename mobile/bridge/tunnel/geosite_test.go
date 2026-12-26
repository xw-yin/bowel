// Copyright (c) 2026 Oboo Cheng
// SPDX-License-Identifier: GPL-3.0-only

package tunnel

import (
	"bytes"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/metacubex/mihomo/component/geodata"
	"github.com/metacubex/mihomo/component/geodata/memconservative"
	"github.com/metacubex/mihomo/component/geodata/router"
	C "github.com/metacubex/mihomo/constant"
	"google.golang.org/protobuf/proto"
)

const shippedSites = "../../../resources/geo/GeoSite.dat"

// A list answers as mihomo's own matcher does, for domains of the lists the
// app's rules name, names inside them, beside them and none at all.
func TestSiteListMatchesAsMihomo(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 2))
	for _, name := range []string{"cn", "private", "google", "youtube", "netflix", "telegram", "category-ads-all", "geolocation-!cn"} {
		b, err := memconservative.Decode(shippedSites, name)
		if err != nil {
			t.Logf("%s: %v", name, err)
			continue
		}
		var site router.GeoSite
		if err := proto.Unmarshal(b, &site); err != nil {
			t.Fatal(err)
		}
		want, err := router.NewSuccinctMatcherGroup(site.Domain)
		if err != nil {
			t.Fatal(err)
		}
		got, err := newSiteList(b)
		if err != nil {
			t.Fatal(err)
		}
		if got.Count() != want.Count() {
			t.Errorf("%s: %d domains, want %d", name, got.Count(), want.Count())
		}
		bad := 0
		step := len(site.Domain)/5000 + 1
		for i := 0; i < len(site.Domain); i += step {
			d := site.Domain[i]
			v := d.Value
			tries := []string{v, "www." + v, "a.b." + v, "x" + v, v + ".com", v[:rnd.IntN(len(v))+1], v[rnd.IntN(len(v)):]}
			if _, rest, ok := bytes.Cut([]byte(v), []byte(".")); ok {
				tries = append(tries, string(rest))
			}
			for _, s := range tries {
				if s[0] == '.' || s[len(s)-1] == '.' {
					continue // no name the core asks of
				}
				if g, w := got.ApplyDomain(s), want.ApplyDomain(s); g != w {
					if bad++; bad < 5 {
						t.Errorf("%s: %q is %v, want %v", name, s, g, w)
					}
				}
			}
		}
		t.Logf("%s: %d domains", name, got.Count())
	}
}

// mihomo takes the prepared matcher, by the variables geosite.go links to: one
// renamed in a new version would leave it loading the lists its own way.
func TestMihomoTakesSiteList(t *testing.T) {
	home := C.Path.HomeDir()
	defer C.SetHomeDir(home)
	dir := t.TempDir()
	b, err := os.ReadFile(shippedSites)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "GeoSite.dat"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	C.SetHomeDir(dir)
	prepareSites([]byte("- GEOSITE,youtube,X"))
	defer geodata.ClearGeoSiteCache()
	if m, err := geodata.LoadGeoSiteMatcher("youtube"); err != nil {
		t.Fatal(err)
	} else if _, ok := m.(*siteList); !ok {
		t.Errorf("mihomo matches with its own %T", m)
	}
	// One of a rule added later is mihomo's, and what it was made of goes.
	if _, err := geodata.LoadGeoSiteMatcher("netflix"); err != nil {
		t.Fatal(err)
	}
	forgetSiteDomains()
	kept := true
	_, _, _ = siteDomains.Do("netflix", func() ([]*router.Domain, error) { kept = false; return nil, nil })
	if kept {
		t.Error("mihomo's list of domains is still there")
	}
}

func TestSiteNames(t *testing.T) {
	got := siteNames([]byte(`rules:
  - GEOSITE,CN,DIRECT
  - AND,((NETWORK,UDP),(NOT,((GEOSITE,private)))),REJECT
  - GEOSITE,google@cn,DIRECT
  - GEOSITE,cn,x
dns:
  nameserver-policy:
    "geosite:cn,youtube": [1.1.1.1]
    geosite:netflix: 1.1.1.1
`))
	if want := []string{"cn", "private", "youtube", "netflix"}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}
