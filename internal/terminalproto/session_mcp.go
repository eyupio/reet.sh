package terminalproto

import (
	"net/url"
	"strings"
)

// SessionMCPFeature lets a controller pass a structured create reet's own MCP
// server (SessionMCP), which the connector hands to the agent at session/new
// when the agent says it takes an HTTP MCP server. A machine without it is
// never sent the field: its strict decoder would refuse the create.
const SessionMCPFeature = "session-mcp"

// SupportsSessionMCP reports whether the peer negotiated session-mcp.
func SupportsSessionMCP(features string) bool {
	return ParseFeatures(features).Has(SessionMCPFeature)
}

// SessionMCP is the reet MCP server one Factory stage's chat is given: the
// controller's /mcp URL and a bearer token for a connection of kind
// "session", which reads two skill tools only and ends with its session. The
// token is a credential: it is never stored with a create's parameters,
// logged or printed (String leaves it out).
type SessionMCP struct {
	URL   string `json:"url"`
	Token string `json:"token"`
}

// SessionMCPTokenPrefix starts every MCP credential reet issues.
const SessionMCPTokenPrefix = "reet_mcp_"

// MaxSessionMCPURLBytes bounds the URL a create may carry.
const MaxSessionMCPURLBytes = 2048

// Valid reports whether the URL is a plain http(s) URL whose path is /mcp,
// with no credentials, query or fragment, and the token is one reet issues.
func (m SessionMCP) Valid() bool {
	if len(m.URL) > MaxSessionMCPURLBytes {
		return false
	}
	u, err := url.Parse(m.URL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return false
	}
	if !strings.HasSuffix(u.Path, "/mcp") || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return false
	}
	secret, ok := strings.CutPrefix(m.Token, SessionMCPTokenPrefix)
	if !ok || len(secret) < 20 || len(secret) > 128 {
		return false
	}
	for _, r := range secret {
		plain := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_'
		if !plain {
			return false
		}
	}
	return true
}

// String names the server without its token, so a create printed with %v or
// %+v never shows the credential.
func (m SessionMCP) String() string { return "SessionMCP{url: " + m.URL + ", token: redacted}" }

// GoString is String for %#v.
func (m SessionMCP) GoString() string { return m.String() }
