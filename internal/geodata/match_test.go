package geodata

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/oboo/moho/internal/routes"
)

// domain is a GeoSite list's domain of type kind, marked with attrs.
func domain(kind int, value string, attrs ...string) []byte {
	d := cat(field(1, kind), field(2, value))
	for _, a := range attrs {
		d = append(d, field(3, cat(field(1, a), field(2, 1)))...)
	}
	return field(2, d)
}

func TestHasDomain(t *testing.T) {
	path := filepath.Join(t.TempDir(), SiteFile)
	write := func(b []byte, mod time.Time) {
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
		_ = os.Chtimes(path, mod, mod)
	}
	now := time.Now()
	write(cat(
		field(1, cat(field(1, "OTHER"), domain(suffix, "other.com"))),
		field(1, cat(field(1, "YOUTUBE"), domain(suffix, "YouTube.com"), domain(full, "yt.be"),
			domain(plain, "ytimg"), domain(regex, `^r\d+\.gvt1\.com$`), domain(suffix, "youtube.cn", "cn"))),
	), now)
	for _, c := range []struct {
		list, host string
		want       bool
	}{
		{"youtube", "www.youtube.com", true},
		{"youtube", "YouTube.com.", true},
		{"youtube", "notyoutube.com", false},
		{"youtube", "yt.be", true},
		{"youtube", "www.yt.be", false},
		{"youtube", "i.ytimg.com", true},
		{"youtube", "r12.gvt1.com", true},
		{"youtube", "rx.gvt1.com", false},
		{"youtube", "other.com", false},
		{"youtube@cn", "www.youtube.cn", true},
		{"youtube@cn", "www.youtube.com", false},
		{"youtube", "", false},
	} {
		if has, ok := hasDomain(path, c.list, c.host); !ok || has != c.want {
			t.Errorf("%s has %q: %v %v, want %v", c.list, c.host, has, ok, c.want)
		}
	}
	if _, ok := hasDomain(path, "none", "other.com"); ok {
		t.Error("a list that isn't there can tell")
	}
	if _, ok := hasDomain(path+"x", "youtube", "other.com"); ok {
		t.Error("a file that isn't there can tell")
	}
	write(field(1, cat(field(1, "YOUTUBE"), domain(suffix, "new.com"))), now.Add(time.Minute))
	if has, _ := hasDomain(path, "youtube", "www.youtube.com"); has {
		t.Error("the list wasn't read again after the file changed")
	}
}

func TestHasAddr(t *testing.T) {
	path := filepath.Join(t.TempDir(), IPFile)
	v6 := make([]byte, 16)
	v6[0], v6[1] = 0x24, 0x08
	cidr := func(ip []byte, bits int) []byte { return field(2, cat(field(1, ip), field(2, bits))) }
	if err := os.WriteFile(path, field(1, cat(field(1, "CN"), cidr([]byte{1, 0, 1, 0}, 24), cidr(v6, 16))), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		list, ip string
		want     bool
	}{
		{"CN", "1.0.1.9", true}, {"CN", "::ffff:1.0.1.9", true}, {"CN", "1.0.2.9", false}, {"CN", "2408::1", true},
		{"lan", "192.168.1.1", true}, {"lan", "1.0.1.9", false},
	} {
		if has, ok := hasAddr(path, c.list, c.ip); !ok || has != c.want {
			t.Errorf("%s has %s: %v %v, want %v", c.list, c.ip, has, ok, c.want)
		}
	}
}

// TestExplainGeoBeforeSet (#677): a GeoSite rule of a group above takes a
// host before a rule set of a group below, as at the core.
func TestExplainGeoBeforeSet(t *testing.T) {
	old, oldHolds := routes.GeoLists, routes.GeoHolds
	t.Cleanup(func() { routes.GeoLists, routes.GeoHolds = old, oldHolds })
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, SiteFile), field(1, cat(field(1, "YOUTUBE"), domain(suffix, "youtube.com"))), 0o644); err != nil {
		t.Fatal(err)
	}
	Use(dir)
	all := []routes.Route{
		{ID: "media", Rules: []string{"GEOSITE,youtube"}},
		{ID: "abroad", Services: []routes.Service{{ID: "gfw", Group: "abroad", Source: "https://example.com/gfw.txt"}}},
		{ID: routes.Default},
	}
	set := func(id, host, ip string) (string, bool) { return "+." + host, true }
	if r, rule, in, _, sure := routes.ExplainSets("www.youtube.com", nil, all, set); r != "media" || rule != "GEOSITE,youtube" || in != "" || !sure {
		t.Errorf("www.youtube.com: %q by %q of %q, sure %v; want media by GEOSITE,youtube", r, rule, in, sure)
	}
	if r, _, in, _, sure := routes.ExplainSets("www.example.org", nil, all, set); r != "abroad" || in != "gfw" || !sure {
		t.Errorf("www.example.org: %q of %q, sure %v; want abroad of gfw", r, in, sure)
	}
}

// useSites has the rules and Explain go by a GeoSite.dat of lists while a
// test runs.
func useSites(t *testing.T, lists []byte) {
	t.Helper()
	old, oldHolds := routes.GeoLists, routes.GeoHolds
	t.Cleanup(func() { routes.GeoLists, routes.GeoHolds = old, oldHolds })
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, SiteFile), lists, 0o644); err != nil {
		t.Fatal(err)
	}
	Use(dir)
}

// named are the lines of all that name the GeoSite list.
func named(all []routes.Route, list string) []string {
	var out []string
	for _, l := range routes.Lines(all, nil) {
		if strings.Contains(l.Text, "GEOSITE,"+list) {
			out = append(out, l.Text+"→"+l.Route)
		}
	}
	return out
}

// TestMainlandListLeavesBlocked: the data's cn list can hold a domain its
// gfw list says can't be reached from the mainland, which 国内网站 sent out
// direct all the same. It leaves such a domain to the default route, by a
// line that is in the list before the cn list's, and keeps a domain of cn
// alone. A domain of gfw alone goes where it did, by the group that has it,
// also with 直连 listed above that group.
func TestMainlandListLeavesBlocked(t *testing.T) {
	useSites(t, cat(
		field(1, cat(field(1, "CN"), domain(suffix, "both.example"), domain(suffix, "home.example"))),
		field(1, cat(field(1, "GFW"), domain(suffix, "both.example"), domain(suffix, "tube.example"))),
		field(1, cat(field(1, "YOUTUBE"), domain(suffix, "tube.example"))),
	))
	var up routes.Plan
	if !up.MoveGroup("direct", "ai") {
		t.Fatal("直连 didn't move up")
	}
	const leave = "AND,((GEOSITE,cn),(GEOSITE,gfw))"
	for name, p := range map[string]routes.Plan{"as shipped": {}, "直连 first": up} {
		all := routes.Build(p, nil)
		for _, c := range []struct{ host, route, rule string }{
			{"www.both.example", routes.Default, leave},
			{"www.home.example", "direct", "GEOSITE,cn"},
			{"www.tube.example", "media", "GEOSITE,youtube"},
		} {
			if r, rule, _, sure := routes.Explain(c.host, nil, all); r != c.route || rule != c.rule || !sure {
				t.Errorf("%s: %s goes to %q by %q, sure %v; want %q by %q", name, c.host, r, rule, sure, c.route, c.rule)
			}
		}
		if got, want := named(all, "cn"), []string{leave + "→" + routes.Default, "GEOSITE,cn→direct"}; !slices.Equal(got, want) {
			t.Errorf("%s: the lines naming cn are %q, want %q", name, got, want)
		}
	}
}

// TestMainlandExceptionGoesWithItsLists: the exception is of 国内网站's cn
// list, by the data's gfw list, and goes when either does. With 国内网站 off,
// or its cn list alone, no rule takes the blocked domain, which is left to
// the default route as all that is. Data without a gfw list, as a link of
// the user's own may give, has no line naming it: the core refuses a whole
// config over a list that isn't there. The cn list then takes the domain as
// it did.
func TestMainlandExceptionGoesWithItsLists(t *testing.T) {
	cn := field(1, cat(field(1, "CN"), domain(suffix, "both.example")))
	gfw := field(1, cat(field(1, "GFW"), domain(suffix, "both.example")))
	var off, listOff routes.Plan
	off.ToggleService("cn")
	listOff.ToggleRule("cn", "GEOSITE,cn")
	for _, c := range []struct {
		name  string
		data  []byte
		plan  routes.Plan
		route string
	}{
		{"国内网站 off", cat(cn, gfw), off, ""},
		{"its cn list off", cat(cn, gfw), listOff, ""},
		{"no gfw list in the data", cn, routes.Plan{}, "direct"},
	} {
		t.Run(c.name, func(t *testing.T) {
			useSites(t, c.data)
			all := routes.Build(c.plan, nil)
			if got := named(all, "gfw"); len(got) > 0 {
				t.Errorf("lines naming gfw: %q", got)
			}
			if r, rule, _, _ := routes.Explain("www.both.example", nil, all); r != c.route {
				t.Errorf("www.both.example goes to %q by %q, want %q", r, rule, c.route)
			}
		})
	}
}

// TestMainlandExceptionYieldsToTheUser: a rule of the user's own in 直连
// for a domain both lists hold comes before the exception, and the domain
// goes out direct again.
func TestMainlandExceptionYieldsToTheUser(t *testing.T) {
	useSites(t, cat(
		field(1, cat(field(1, "CN"), domain(suffix, "both.example"))),
		field(1, cat(field(1, "GFW"), domain(suffix, "both.example")))))
	users := []routes.UserRule{{Kind: routes.KindSuffix, Value: "both.example", Route: "direct"}}
	all := routes.Build(routes.Plan{}, users)
	if r, rule, mine, _ := routes.Explain("www.both.example", users, all); r != "direct" || rule != "DOMAIN-SUFFIX,both.example" || !mine {
		t.Errorf("www.both.example goes to %q by %q, the user's %v", r, rule, mine)
	}
}
