package routes

import (
	"strings"

	"github.com/oboo/moho/internal/i18n"
)

// A builtin is a service Moho ships: a name, the route group it starts in
// and its rules. Rules are written short: a domain means it and what is
// under it, geo:x is a GeoSite list and geoip:X a GeoIP one.
type builtin struct {
	id, name, group string
	rules           []string
	// except are domains (and what is under them) the rules would take but
	// that go to the default route instead (Service.Except), and exceptList
	// a GeoSite list of such domains (Service.ExceptList).
	except     []string
	exceptList string
}

func sv(id, name, group, rules string) builtin {
	b := builtin{id: id, name: name, group: group}
	for _, f := range strings.Fields(rules) {
		switch {
		case strings.HasPrefix(f, "geo:"):
			b.rules = append(b.rules, "GEOSITE,"+f[len("geo:"):])
		case strings.HasPrefix(f, "geoip:"):
			b.rules = append(b.rules, "GEOIP,"+f[len("geoip:"):]+",no-resolve")
		default:
			b.rules = append(b.rules, "DOMAIN-SUFFIX,"+f)
		}
	}
	return b
}

var builtins = []builtin{
	// The ai group's domains are the ones GeoSite's per-service lists hold
	// (openai, anthropic, google-gemini, github-copilot and so on), written
	// out so that a rule switched off stays off; Replicate, Copilot's
	// origin-tracker and Vertex's aiplatform come from their own docs.
	// Hosts a service shares with others stay out: Google's sign-in and
	// static hosts, api.github.com, LiveKit's and Azure's shared ones.
	// DeepSeek is in the mainland list and stays 国内网站.
	sv("openai", "OpenAI", "ai", "openai.com chatgpt.com oaistatic.com oaiusercontent.com sora.com"+
		" chat.com openai.org oaistatsig.com chatgpt.site crixet.com chatgpt.livekit.cloud"),
	sv("claude", "Claude", "ai", "anthropic.com claude.ai claude.com claudeusercontent.com claudemcpclient.com claudemcpcontent.com"+
		" claude.app claude.dev claude.new claude.site clau.de claudepages.dev claudestudio.com claudeacademy.com"+
		" anthropic.team ant.dev antspace.dev chatbotclaude.com"),
	sv("gemini", "Gemini", "ai", "gemini.google.com generativelanguage.googleapis.com aistudio.google.com notebooklm.google.com bard.google.com"+
		" gemini.google gemini.gstatic.com geminiweb-pa.clients.google.com geminiweb-pa.clients6.google.com"+
		" ai.google.dev ai.studio makersuite.google.com generativeai.google"+
		" alkalicore-pa.clients6.google.com alkalimakersuite-pa.clients6.google.com"+
		" notebooklm.google notebook.google notebook.google.com notebooklm.googleapis.com notebooklm-pa.googleapis.com"+
		// Gemini CLI, Code Assist, Gemini in Workspace and Cloud, Vertex.
		" cloudcode-pa.googleapis.com daily-cloudcode-pa.googleapis.com cloudaicompanion.googleapis.com"+
		" aicode.googleapis.com aida.googleapis.com aiplatform.googleapis.com"+
		" appsgenaiserver-pa.clients.google.com appsgenaiserver-pa.clients6.google.com appsgenaiserver-pa.googleapis.com"+
		" proactivebackend-pa.googleapis.com geller-pa.googleapis.com robinfrontend-pa.googleapis.com"+
		// Jules, Antigravity, Labs and its tools, DeepMind.
		" jules.google jules.google.com antigravity.google antigravity-unleash.goog antigravity.googleapis.com antigravity-pa.googleapis.com"+
		" labs.google labs.google.com flow.google flow.google.com opal.google opal.google.com stitch.withgoogle.com"+
		" aisandbox-pa.googleapis.com labstailwind.pa.googleapis.com deepmind.google deepmind.com"),
	sv("perplexity", "Perplexity", "ai", "perplexity.ai perplexity.com pplx.ai"),
	sv("grok", "Grok", "ai", "x.ai grok.com grok.x.com grokipedia.com grokbot.com"),
	sv("cursor", "Cursor", "ai", "cursor.com cursor.sh cursorapi.com cursor-cdn.com cursorvm.com"),
	sv("poe", "Poe", "ai", "poe.com poecdn.net"),
	sv("mistral", "Mistral", "ai", "mistral.ai"),
	sv("hf", "Hugging Face", "ai", "huggingface.co hf.co hf.space"),
	sv("openrouter", "OpenRouter", "ai", "openrouter.ai"),
	sv("midjourney", "Midjourney", "ai", "midjourney.com"),
	sv("characterai", "Character.AI", "ai", "character.ai"),
	// Copilot's own hosts are under githubusercontent.com, which GitHub has:
	// AI 服务 is listed before 开发, so they come here (were 开发 dragged
	// above, the list would say they no longer match). Its sign-in and
	// token stay on github.com.
	sv("copilot", "GitHub Copilot", "ai", "githubcopilot.com copilot-proxy.githubusercontent.com origin-tracker.githubusercontent.com copilot-workspace.githubnext.com"),
	sv("mscopilot", "Microsoft Copilot", "ai", "copilot.microsoft.com copilot.cloud.microsoft copilot.com"),
	sv("windsurf", "Windsurf", "ai", "windsurf.com windsurf.build codeium.com codeiumdata.com"),
	sv("groq", "Groq", "ai", "groq.com"),
	sv("metaai", "Meta AI", "ai", "meta.ai metaaiusercontent.com metaaivm.com"),
	sv("replicate", "Replicate", "ai", "replicate.com replicate.delivery"),
	sv("elevenlabs", "ElevenLabs", "ai", "elevenlabs.io elevenlabs.com"),

	sv("youtube", "YouTube", "media", "geo:youtube"),
	sv("netflix", "Netflix", "media", "geo:netflix netflix.com nflxvideo.net"),
	sv("spotify", "Spotify", "media", "geo:spotify"),
	sv("disney", "Disney+", "media", "geo:disney"),
	sv("hbo", "HBO", "media", "geo:hbo"),
	sv("prime", "Prime Video", "media", "geo:primevideo"),
	sv("twitch", "Twitch", "media", "geo:twitch"),
	sv("tiktok", "TikTok", "media", "geo:tiktok"),
	sv("bahamut", "巴哈姆特", "media", "geo:bahamut"),
	sv("abema", "AbemaTV", "media", "geo:abema"),

	sv("github", "GitHub", "dev", "github.com githubusercontent.com githubassets.com github.io ghcr.io"),
	sv("npm", "npm", "dev", "npmjs.org npmjs.com yarnpkg.com"),
	sv("docker", "Docker", "dev", "docker.io docker.com"),
	sv("pypi", "PyPI", "dev", "pypi.org pythonhosted.org"),
	sv("golang", "Go", "dev", "golang.org go.dev proxy.golang.org"),
	sv("rust", "Rust", "dev", "crates.io rust-lang.org"),
	sv("gitlab", "GitLab", "dev", "gitlab.com"),
	sv("bitbucket", "Bitbucket", "dev", "bitbucket.org"),
	sv("so", "Stack Overflow", "dev", "stackoverflow.com"),
	sv("cdn", "前端 CDN", "dev", "jsdelivr.net unpkg.com"),
	sv("vercel", "Vercel", "dev", "vercel.com"),
	sv("brew", "Homebrew", "dev", "brew.sh"),

	sv("lan", "局域网", "direct", "geo:private geoip:private"),
	// Play downloads apps from hosts under googleapis.cn, which the
	// mainland list holds; from there they don't reach Google. They are
	// the list's exception, shown with it, and take the default route.
	// So do the domains the data's gfw list holds too, which can't be
	// reached from the mainland: the mainland list took 23 of them in the
	// data of November 2026 and 65 a month later, oklink.com among them.
	except(sv("cn", "国内网站", "direct", "geo:cn geoip:CN"), "geo:gfw googleapis.cn xn--ngstr-lra8j.com"),
}

// except gives b its exceptions, written as its rules are: domains, and
// geo:x for a GeoSite list of them.
func except(b builtin, what string) builtin {
	for _, f := range strings.Fields(what) {
		if list, ok := strings.CutPrefix(f, "geo:"); ok {
			b.exceptList = list
		} else {
			b.except = append(b.except, f)
		}
	}
	return b
}

var serviceEn = map[string]string{"bahamut": "Bahamut", "cdn": "Web CDNs", "lan": "Local network", "cn": "Mainland sites"}

// builtinRules are the rules of the built-in services of group id, as
// mihomo writes them.
func builtinRules(id string) []string {
	var out []string
	for _, b := range builtins {
		if b.group == id {
			out = append(out, b.rules...)
		}
	}
	return out
}

// Rule is one line of a service.
type Rule struct {
	Text    string // as mihomo writes it, without its target
	Kind    string // one of AllKinds, KindGeo or KindGeoIP
	Value   string
	Builtin bool // Moho's: it can be switched off, not deleted
	Off     bool
	Resolve bool // a rule of addresses that looks a name up (UserRule.Resolve)
}

// Shown is the rule as people read it: *.example.com for a suffix.
func (r Rule) Shown() string {
	switch r.Kind {
	case KindSuffix:
		return "*." + r.Value
	case KindPort:
		return portShown(r.Value)
	}
	return r.Value
}

// User is a rule of the user's as it is stored.
func (r Rule) User(s Service) UserRule {
	u := UserRule{Kind: r.Kind, Value: r.Value, Route: s.Group, Resolve: r.Resolve}
	if !s.Mine {
		u.Service = s.ID
	}
	return u
}

// RuleOf reads a rule as mihomo writes it, without its target, back into
// a Rule, to show it.
func RuleOf(text string) Rule { return ruleOf(text) }

// ruleOf reads a line of mihomo's back into a Rule.
func ruleOf(text string) Rule {
	if network, ports, ok := PortRule(text); ok {
		if network != "" {
			ports = network + ":" + ports
		}
		return Rule{Text: text, Kind: KindPort, Value: ports}
	}
	kind, rest, _ := strings.Cut(text, ",")
	value, _, _ := strings.Cut(rest, ",")
	r := Rule{Text: text, Value: value}
	switch kind {
	case "DOMAIN":
		r.Kind = KindDomain
	case "DOMAIN-SUFFIX":
		r.Kind = KindSuffix
	case "DOMAIN-KEYWORD":
		r.Kind = KindKeyword
	case "IP-CIDR", "IP-CIDR6":
		r.Kind = KindIP
	case "GEOSITE":
		r.Kind = KindGeo
	case "GEOIP":
		r.Kind = KindGeoIP
	case "PROCESS-NAME":
		r.Kind = KindApp
	case "PROCESS-PATH-WILDCARD":
		// Only the form UserRule.Mihomo writes for a bundle.
		if app, ok := strings.CutPrefix(value, "*/"); ok {
			if app, ok = strings.CutSuffix(app, "/*"); ok && isBundle(app) && !strings.ContainsAny(app, "/*?") {
				r.Kind, r.Value = KindApp, app
			}
		}
	}
	return r
}

// Service is what one site or product needs: the rules that recognise it.
// It lives in one route group; services do not exist for the core, which
// only sees their rules.
type Service struct {
	ID      string
	Name    string
	Group   string // the route group's id
	Builtin bool
	Mine    bool // the group's 我添加的: where rules made from Log land
	Off     bool
	// Aside says a built-in's own rules leave their traffic to the config
	// below bowel's routing (Plan.Below); the user's rules in it count.
	Aside   bool
	Changed bool // a built-in that differs from what Moho ships
	Rules   []Rule
	Source  string // a rule set's link or file; its rules aren't in Rules
	// Pack is the id of the service pack it is, or of the group pack it is
	// one of the services of (ServiceConf.Pack, PackPart): its
	// Rules are the pack's apps and sites, which can be switched off and
	// not deleted, as a built-in's; Sets are its rule sets' ids, and
	// Pending the apps an update added that wait for the user's yes.
	// Missing says the pack's file is gone.
	Pack    string
	Sets    []string
	Pending []string
	Missing bool
	// Except are domains, and what is under them, that the service's rules
	// would take but that go to the default route: they are tried right
	// before its rules, wherever its group is. A built-in's own, shown with
	// it (国内网站's Google Play hosts).
	Except []string
	// ExceptList is a GeoSite list of such domains: those of them that a
	// GeoSite list of the service's own rules holds go to the default route
	// as Except's do (国内网站's cn list and the data's gfw). Not a domain
	// the service's list hasn't, which stays with the group that has it.
	ExceptList string
}

// ExceptLines are the lines that send s's exceptions to the default route,
// as the core writes them: none while s is off.
func (s Service) ExceptLines() []string {
	if s.Off || s.Aside {
		return nil
	}
	var out []string
	for _, d := range s.Except {
		out = append(out, "DOMAIN-SUFFIX,"+d)
	}
	for _, own := range s.ExceptOf() {
		out = append(out, inBoth(own, s.ExceptList))
	}
	return out
}

// ExceptOf are the GeoSite lists of s's own rules whose domains in
// ExceptList go to the default route now: those of its built-in rules that
// are on, and only while the data is known to hold ExceptList, since the
// core refuses a whole config that names a list its data hasn't (geoHeld).
func (s Service) ExceptOf() []string {
	if s.Off || s.Aside || s.ExceptList == "" || geoHeld(KindGeo, s.ExceptList) != held {
		return nil
	}
	var out []string
	for _, l := range s.Live() {
		if l.Builtin && l.Kind == KindGeo {
			out = append(out, l.Value)
		}
	}
	return out
}

// inBoth is the line that takes the names GeoSite lists a and b both hold.
func inBoth(a, b string) string { return "AND,((GEOSITE," + a + "),(GEOSITE," + b + "))" }

// bothOf reads the lists of inBoth's line back.
func bothOf(text string) (a, b string, ok bool) {
	rest, ok := strings.CutPrefix(text, "AND,((GEOSITE,")
	if !ok {
		return "", "", false
	}
	a, rest, ok = strings.Cut(rest, "),(GEOSITE,")
	if !ok {
		return "", "", false
	}
	b, ok = strings.CutSuffix(rest, "))")
	return a, b, ok && !strings.ContainsAny(a+b, "(),")
}

// IsBoth says whether text is inBoth's line: a logic rule already, which
// stands inside another as it is.
func IsBoth(text string) bool {
	_, _, ok := bothOf(text)
	return ok
}

// exceptMatched says whether line, an exception's (ExceptLines), is the
// rule the core reports having matched: one of two lists as its parts,
// "((GeoSite,cn) && (GeoSite,gfw))".
func exceptMatched(line, ruleType, payload string) bool {
	if a, b, ok := bothOf(line); ok {
		return strings.EqualFold(ruleType, "AND") && strings.EqualFold(payload, "((GeoSite,"+a+") && (GeoSite,"+b+"))")
	}
	r := ruleOf(line)
	return (UserRule{Kind: r.Kind, Value: r.Value}).Matched(ruleType, payload)
}

// MineID is the id of group's 我添加的 service.
func MineID(group string) string { return "mine:" + group }

// ServiceTitle is a service's name in the interface's language.
func ServiceTitle(s Service) string {
	if s.Mine {
		return i18n.T("我添加的", "Added by me")
	}
	if en, ok := serviceEn[s.ID]; ok && s.Builtin {
		return i18n.T(s.Name, en)
	}
	return s.Name
}

// Live are the rules of s that count now.
func (s Service) Live() []Rule {
	if s.Off {
		return nil
	}
	var out []Rule
	for _, r := range s.Rules {
		if !r.Off && !(s.Aside && r.Builtin) {
			out = append(out, r)
		}
	}
	return out
}
