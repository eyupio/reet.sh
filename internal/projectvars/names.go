package projectvars

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"unicode"

	"github.com/eyupio/reet.sh/internal/agentaccounts"
	"github.com/eyupio/reet.sh/internal/vmegress"
	"github.com/eyupio/reet.sh/internal/vmhost"
)

// maxRoutes is how many sites one variable may be sent to.
const maxRoutes = 4

// refused are the names a project may not set, each group with why. The OpenCode providers' keys and
// vmhost.FenceEnv are refused too, from the lists the code keeps.
var refused = []struct {
	why   string
	names []string
}{
	{"it changes how programs are found or loaded", strings.Fields(`PATH HOME SHELL USER LOGNAME TMPDIR TERM ENV
		BASH_ENV IFS PROMPT_COMMAND PYTHONPATH PYTHONSTARTUP PERL5OPT RUBYOPT NODE_OPTIONS BUN_OPTIONS JAVA_TOOL_OPTIONS`)},
	{"it chooses which start-up files or sign-in a session uses", strings.Fields(`ZDOTDIR CLAUDE_CONFIG_DIR CODEX_HOME GH_CONFIG_DIR`)},
	{fenceReads, strings.Fields(`HTTPS_PROXY HTTP_PROXY ALL_PROXY
		NO_PROXY FTP_PROXY NODE_USE_ENV_PROXY NODE_EXTRA_CA_CERTS NODE_TLS_REJECT_UNAUTHORIZED SSL_CERT_FILE
		SSL_CERT_DIR REQUESTS_CA_BUNDLE PIP_CERT CURL_CA_BUNDLE AWS_CA_BUNDLE`)},
	{signsIn, strings.Fields(`GH_TOKEN GITHUB_TOKEN ANTHROPIC_API_KEY ANTHROPIC_AUTH_TOKEN ANTHROPIC_BASE_URL
		ANTHROPIC_CUSTOM_HEADERS CLAUDE_CODE_OAUTH_TOKEN OPENAI_API_KEY OPENAI_BASE_URL CODEX_API_KEY CLINE_API_KEY
		CLINEPASS_API_KEY`)},
	// The Codex chat adapter's own two, and where Antigravity sends its sign-in.
	{agentReads, strings.Fields(`DEFAULT_AUTH_REQUEST INITIAL_AGENT_MODE GOOGLE_GEMINI_BASE_URL`)},
}

const fenceReads = "a fenced microVM relies on it for its proxy and certificates"

const signsIn = "an agent or GitHub signs in with it, so set it as a machine sign-in instead"

// agentReads is a way round what reet checks before it starts an agent: its folder's trust, its approvals, its account.
const agentReads = "an agent reads it to choose its account, provider or settings, which a project must not change"

var refusedPrefixes = []string{"LD_", "DYLD_", "GIT_", "SSH_", "TMUX", "REET_"}

// agentPrefixes start the names that the agents reet starts keep for themselves, and the folders their settings and
// sign-ins are in.
var agentPrefixes = []string{"CLAUDE_", "ANTHROPIC_", "CODEX_", "OPENCODE_", "CLINE_", "ANTIGRAVITY_", "AGY_", "COPILOT_", "XDG_"}

// Refused is the names a project may not set, and the starts of more, each with why. Only CheckName decides: this is for
// a page to say so while a name is typed.
func Refused() (names, starts map[string]string) { return refusedNames, refusedStarts }

var refusedNames, refusedStarts = func() (names, starts map[string]string) {
	names, starts = map[string]string{}, map[string]string{}
	for _, group := range refused {
		for _, name := range group.names {
			names[name] = group.why
		}
	}
	for _, p := range agentaccounts.OpenCodeProviders {
		for _, name := range append([]string{p.Key}, p.Also...) {
			names[name] = signsIn
		}
	}
	for _, entry := range vmhost.FenceEnv {
		if name, _, _ := strings.Cut(entry, "="); name == strings.ToUpper(name) { // no other is a variable's name
			names[name] = fenceReads
		}
	}
	for _, start := range agentPrefixes {
		starts[start] = agentReads
	}
	for _, start := range refusedPrefixes {
		starts[start] = "names starting " + start + " change how programs or reet behave"
	}
	return names, starts
}()

// CheckName refuses a name that is no variable's, or that reet will not let a project set.
func CheckName(name string) error {
	// A stand-in value: only the name is being judged, and the error must not repeat a mistyped one.
	if vmhost.ValidSignIn(name, "x") != nil {
		return errors.New("A variable's name is 1 to 64 capital letters, digits and _, starting with a letter.")
	}
	why := refusedNames[name]
	for start, because := range refusedStarts {
		if why == "" && strings.HasPrefix(name, start) {
			why = because
		}
	}
	if why != "" {
		return fmt.Errorf("A project cannot set %s: %s.", name, why)
	}
	return nil
}

// CheckRoutes refuses anything but 1 to 4 sites, each a full host name in the form `reet agent vm signin --to`
// takes. No error repeats a route, in case a value was typed there.
func CheckRoutes(routes []string) error {
	if len(routes) == 0 {
		return errors.New("Name at least one site, or choose Real value.")
	}
	if len(routes) > maxRoutes {
		return fmt.Errorf("A variable may be sent to at most %d sites.", maxRoutes)
	}
	for i, route := range routes {
		r, err := vmegress.ParseRoute(route)
		if err != nil || strings.ContainsFunc(route, func(c rune) bool { return unicode.IsSpace(c) || unicode.IsControl(c) }) {
			return fmt.Errorf("Site %d is not a site reet can read: write it as a host name, such as api.example.com.", i+1)
		}
		labels := strings.Split(r.Host, ".")
		last := labels[len(labels)-1]
		// A name ending in a number is an address written another way.
		numeric := strings.HasPrefix(last, "0x") || strings.Trim(last, "0123456789") == ""
		if len(labels) < 2 || numeric || last == "localhost" || net.ParseIP(r.Host) != nil || strings.Contains(r.Host, "*") {
			return fmt.Errorf("Site %d must be a full host name: no address, no *, no localhost and no name without a dot.", i+1)
		}
	}
	return nil
}
