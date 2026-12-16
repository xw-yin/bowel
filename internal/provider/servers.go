package provider

import (
	"encoding/base64"
	"encoding/json"
	"net"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
)

// Servers maps a provider's node names, as the provider's content has
// them, to their servers' hosts. Nodes it can't read are absent, and so
// are the entries that only carry information (IsInfo) and the nodes the
// user removed (Hidden).
func (s *Store) Servers(id string) map[string]string {
	b, err := os.ReadFile(s.Path(id))
	if err != nil {
		return nil
	}
	out := parseServers(b)
	for _, n := range s.hidden(id) {
		delete(out, n)
	}
	if only, ok := s.only(id); ok {
		for n := range out {
			if n != only {
				delete(out, n)
			}
		}
	}
	return out
}

// only is the one node a composite node takes from its file.
func (s *Store) only(id string) (string, bool) {
	if p, _ := s.Get(id); p.Chain != nil {
		return p.Chain.Landing, true
	}
	return "", false
}

// Names are the names of provider id's nodes as its file has them, those
// without a server of their own (direct, WireGuard's peers) too, but not
// the entries that only carry information (IsInfo), which the core leaves
// out as well, nor the nodes the user removed (Hidden), which the core is
// told to leave out.
func (s *Store) Names(id string) []string {
	b, err := os.ReadFile(s.Path(id))
	if err != nil {
		return nil
	}
	hidden := s.hidden(id)
	only, one := s.only(id)
	return slices.DeleteFunc(parseNames(b), func(n string) bool { return slices.Contains(hidden, n) || one && n != only })
}

func parseNames(data []byte) []string {
	var out []string
	if list, _ := clashProxies(data); len(list) > 0 {
		for _, p := range list {
			if n := str(p["name"]); n != "" && !IsInfo(n) {
				out = append(out, n)
			}
		}
		return out
	}
	// In the file's order, as a Clash file's are, a name once: a map's
	// order is another at every read.
	seen := map[string]bool{}
	for _, line := range linkLines(data) {
		if name, _, ok := parseLink(line); ok && !IsInfo(name) && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// linkLines is data's lines as node links, out of Base64 when in it.
func linkLines(data []byte) []string {
	text := strings.TrimSpace(string(data))
	if !strings.Contains(text, "://") {
		if b := decodeB64(text); b != nil {
			text = string(b)
		}
	}
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(l)
	}
	return lines
}

// parseServers reads what mihomo reads: Clash YAML, or node links, perhaps
// in Base64.
func parseServers(data []byte) map[string]string {
	out := map[string]string{}
	if list, _ := clashProxies(data); len(list) > 0 {
		for _, p := range list {
			if n, server := str(p["name"]), str(p["server"]); server != "" && !IsInfo(n) {
				out[n] = server
			}
		}
		return out
	}
	for _, line := range linkLines(data) {
		if name, host, ok := parseLink(line); ok && !IsInfo(name) {
			out[name] = host
		}
	}
	return out
}

func decodeB64(s string) []byte {
	s = strings.Join(strings.Fields(s), "")
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(s); err == nil {
			return b
		}
	}
	return nil
}

func parseLink(line string) (string, string, bool) {
	scheme, rest, ok := strings.Cut(line, "://")
	if !ok {
		return "", "", false
	}
	if strings.EqualFold(scheme, "vmess") {
		return parseVmess(rest)
	}
	rest, frag, _ := strings.Cut(rest, "#")
	name, err := url.PathUnescape(frag)
	if err != nil {
		name = frag
	}
	rest, _, _ = strings.Cut(rest, "?")
	rest, _, _ = strings.Cut(rest, "/")
	if strings.EqualFold(scheme, "ss") && !strings.Contains(rest, "@") {
		// ss://<base64 of method:password@host:port>
		b := decodeB64(rest)
		if b == nil {
			return "", "", false
		}
		rest = string(b)
	}
	host := authorityHost(rest[strings.LastIndex(rest, "@")+1:])
	return name, host, host != ""
}

func parseVmess(b64 string) (string, string, bool) {
	var v struct {
		Name string `json:"ps"`
		Host string `json:"add"`
	}
	if b := decodeB64(b64); b == nil || json.Unmarshal(b, &v) != nil {
		return "", "", false
	}
	return v.Name, v.Host, v.Host != ""
}

// authorityHost is the host of host:port, "" if that isn't what s is. The
// port may be a hopping range such as "443,20000-30000".
func authorityHost(s string) string {
	i := strings.LastIndex(s, ":")
	if i < 0 || !validPort(s[i+1:]) {
		return ""
	}
	host := strings.Trim(s[:i], "[]")
	if net.ParseIP(host) == nil && strings.Contains(host, ":") {
		return ""
	}
	return host
}

func validPort(s string) bool {
	s, _, _ = strings.Cut(s, ",")
	s, _, _ = strings.Cut(s, "-")
	p, err := strconv.Atoi(strings.TrimSpace(s))
	return err == nil && p > 0 && p <= 65535
}
