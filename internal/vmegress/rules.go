package vmegress

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"

	"golang.org/x/net/http/httpguts"
	"golang.org/x/net/idna"
)

// Route is a place a key may be swapped for its real value.
type Route struct {
	Host string // may be "*.name"
	Port int    // 0 means 443
	Path string
	// The fake is swapped in Authorization and X-Api-Key, and in these headers and query parameters too.
	Headers []string
	Query   []string
}

type Key struct {
	Name, Real, Fake string
	Routes           []Route
	// Live is the file of a sign-in made on the machine (claudesignin), read for Real on each request and renewed
	// there. Real is then empty in the config: the value changes as it is renewed.
	Live string `json:",omitempty"`
	// Project is whose variable this is, for one of a project, and ID which of those it has had by this name. Its value is
	// asked of the machine for each request (Proxy.Var), and Real is empty in the config: there is none to go on with.
	Project string `json:",omitempty"`
	ID      string `json:",omitempty"`
}

// KeptAs is what a VM's record keeps k's stand-in under, so that only the same key is given it again. No sign-in's name
// has a space.
func (k Key) KeptAs() string {
	if k.Project == "" {
		return k.Name
	}
	return k.Name + " " + k.ID
}

type Rules struct {
	Allow  []string // names, "*.name", or IP literals
	Splice []string // "host:port" spliced unread outside Allow: the controller and its relays
	Keys   []Key
}

type Verdict int

const (
	Refuse Verdict = iota
	Splice
	Open
)

var BaseList = []string{
	"api.anthropic.com", "github.com", "api.github.com", "uploads.github.com", "codeload.github.com",
	"objects.githubusercontent.com", "raw.githubusercontent.com", "release-assets.githubusercontent.com",
	"github-cloud.githubusercontent.com", "github-cloud.s3.amazonaws.com", // git LFS files
	"registry.npmjs.org", "pypi.org", "files.pythonhosted.org",
	"proxy.golang.org", "sum.golang.org", "crates.io", "index.crates.io", "static.crates.io",
	"archive.ubuntu.com", "*.archive.ubuntu.com", "security.ubuntu.com",
}

var DefaultRoutes = map[string][]string{
	"ANTHROPIC_API_KEY": {"api.anthropic.com"},
	// A subscription sign-in, sent as Authorization: Bearer. Beside the model API it serves claude.ai's account calls
	// and the proxy Anthropic runs for claude.ai's connectors.
	"CLAUDE_CODE_OAUTH_TOKEN": {"api.anthropic.com", "claude.ai", "mcp-proxy.anthropic.com"},
	"GH_TOKEN":                {"github.com", "api.github.com", "uploads.github.com"},
	"OPENAI_API_KEY":          {"api.openai.com"},
	// What OpenCode signs in to its other providers with (agentaccounts.OpenCodeProviders).
	"OLLAMA_API_KEY":               {"ollama.com"},
	"OPENCODE_API_KEY":             {"opencode.ai?header=X-Goog-Api-Key"}, // sent so for Google's models
	"OPENROUTER_API_KEY":           {"openrouter.ai"},
	"GOOGLE_GENERATIVE_AI_API_KEY": {"generativelanguage.googleapis.com?header=X-Goog-Api-Key"},
	"GROQ_API_KEY":                 {"api.groq.com"},
	"DEEPSEEK_API_KEY":             {"api.deepseek.com"},
	"XAI_API_KEY":                  {"api.x.ai"},
	"MISTRAL_API_KEY":              {"api.mistral.ai"},
}

// ParseHost normalises a host: lower case, no trailing dot, IDN as ASCII.
// A project may not use "*" or a wildcard with fewer than two labels after "*.".
func ParseHost(s string, project bool) (string, error) {
	s = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), ".")
	if s == "*" {
		if project {
			return "", errors.New("a project may not allow every host")
		}
		return s, nil
	}
	if ip := net.ParseIP(strings.Trim(s, "[]")); ip != nil {
		if project {
			return "", fmt.Errorf("%s is an address; only the machine may allow an address", s)
		}
		return ip.String(), nil
	}
	name, wild := strings.CutPrefix(s, "*.")
	if wild && project && strings.Count(name, ".") < 1 {
		return "", fmt.Errorf("%s is too broad for a project", s)
	}
	ascii, err := idna.Lookup.ToASCII(name)
	if err != nil && plainHost(name) {
		ascii, err = name, nil
	}
	if err != nil || ascii == "" || len(ascii) > maxHost || strings.ContainsAny(ascii, "*:/ ") {
		return "", fmt.Errorf("%q is not a host name", s)
	}
	if wild {
		return "*." + ascii, nil
	}
	return ascii, nil
}

// plainHost is whether s is a name hosts have that the rules for international names refuse: one with an underscore,
// or with -- as its third and fourth characters.
func plainHost(s string) bool {
	if len(s) > maxHost {
		return false
	}
	for _, label := range strings.Split(s, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' || strings.HasPrefix(label, "xn--") ||
			strings.Trim(label, "abcdefghijklmnopqrstuvwxyz0123456789-_") != "" {
			return false
		}
	}
	return true
}

// ParseRoute reads "host[:port][/path][?header=NAME&query=NAME]", where each header or query names one more place
// the key's fake may be swapped.
func ParseRoute(s string) (Route, error) {
	s, more, _ := strings.Cut(s, "?")
	hostport, path, _ := strings.Cut(s, "/")
	r := Route{Port: 443}
	for _, m := range strings.Split(more, "&") {
		if more == "" {
			break
		}
		kind, name, _ := strings.Cut(m, "=")
		switch {
		case kind == "header" && httpguts.ValidHeaderFieldName(name):
			r.Headers = append(r.Headers, http.CanonicalHeaderKey(name))
		case kind == "query" && name != "" && !strings.ContainsAny(name, "=&#%+ "):
			r.Query = append(r.Query, name)
		default:
			return Route{}, fmt.Errorf("%q: after ? a route takes only header=NAME and query=NAME, joined by &", m)
		}
	}
	if path != "" {
		r.Path = "/" + path
	}
	host := hostport
	if h, p, err := net.SplitHostPort(hostport); err == nil {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return Route{}, fmt.Errorf("%q has no valid port", s)
		}
		host, r.Port = h, n
	}
	var err error
	if r.Host, err = ParseHost(host, false); err != nil {
		return Route{}, err
	}
	if name, wild := strings.CutPrefix(r.Host, "*."); r.Host == "*" || wild && strings.Count(name, ".") < 1 {
		return Route{}, fmt.Errorf("%q is too broad for a key's route", r.Host)
	}
	return r, nil
}

func hostMatches(pattern, host string) bool {
	if p, err := ParseHost(pattern, false); err == nil {
		pattern = p
	}
	if pattern == "*" || pattern == host {
		return true
	}
	suffix, ok := strings.CutPrefix(pattern, "*")
	return ok && strings.HasSuffix(host, suffix) && len(host) > len(suffix)
}

// Decide says what to do with a connection to host:port. The string is the
// refusal line, empty unless the verdict is Refuse.
func (r Rules) Decide(host string, port int) (Verdict, string) {
	if h, p, err := net.SplitHostPort(host); err == nil {
		host = h
		if n, err := strconv.Atoi(p); err == nil && port == 0 {
			port = n
		}
	}
	h, err := ParseHost(host, false)
	if err != nil || h == "*" || strings.HasPrefix(h, "*") {
		return Refuse, refusal(host)
	}
	for _, s := range r.Splice {
		if sh, sp, err := net.SplitHostPort(s); err == nil && sp == strconv.Itoa(port) {
			if n, err := ParseHost(sh, false); err == nil && n == h {
				return Splice, ""
			}
		}
	}
	for _, k := range r.Keys {
		for _, rt := range k.Routes {
			if p := rt.Port; (p == 0 && port == 443 || p == port) && hostMatches(rt.Host, h) {
				return Open, "" // a routed host is allowed whether or not Allow lists it
			}
		}
	}
	for _, a := range r.Allow {
		if hostMatches(a, h) {
			return Splice, ""
		}
	}
	return Refuse, refusal(h)
}

func refusal(host string) string {
	return "reet: " + host + " is not allowed for this VM. It is waiting for you in reet."
}
