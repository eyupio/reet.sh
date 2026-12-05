package api

import (
	"errors"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// mcpSessionTool names the two tools a connection of kind "session" is
// given: a Factory stage's worker can look up a skill and load one, and do
// nothing else through reet.
func mcpSessionTool(name string) bool {
	return name == "reet_recommend_skills" || name == "reet_load_skill"
}

// errSessionToolRefused is the answer to any other tool on a session connection.
var errSessionToolRefused = errors.New("A Factory stage's connection can only look up and load skills (reet_recommend_skills and reet_load_skill).")

// sessionMCPFor makes the MCP connection one Factory stage's chat is given,
// and returns the server for its create and the connection's id. It makes
// none (nil, 0) for a create that is not a chat, a request already recorded
// (its first start had its own), a machine that did not negotiate
// session-mcp, an account whose MCP access is off, a controller whose public
// origin is not HTTPS, or when the connection could not be made: the chat then
// starts without reet's tools, as before. Plain HTTP is refused even on
// loopback: a machine that reaches the controller another way would be told to
// send the token to its own localhost, where another program may listen.
// The token is returned once, here, and is never logged or stored; only its
// hash is.
func (s *server) sessionMCPFor(uid int64, agentID, requestID, title string, create terminalproto.Create) (*terminalproto.SessionMCP, int64) {
	if !create.Structured || s.authMode != AuthAccounts || s.terminalCreateRecorded(uid, agentID, requestID) {
		return nil, 0
	}
	caps, err := s.st.RemoteCapabilitiesFor(uid, agentID)
	if err != nil || !caps.Capabilities.SessionMCP {
		return nil, 0
	}
	if on, err := s.st.MCPEnabled(uid); err != nil || !on {
		return nil, 0
	}
	origin := strings.TrimRight(s.publicOrigin(), "/")
	if !strings.HasPrefix(strings.ToLower(origin), "https://") {
		return nil, 0
	}
	raw, err := auth.NewToken()
	if err != nil {
		return nil, 0
	}
	entry := &terminalproto.SessionMCP{URL: origin + "/mcp", Token: terminalproto.SessionMCPTokenPrefix + raw}
	if !entry.Valid() {
		return nil, 0
	}
	name := "Factory stage: " + title
	for len(name) > 100 {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	c, err := s.st.CreateMCPConnectionOfKind(uid, store.MCPSessionKind, name, "read", auth.HashToken(entry.Token), time.Now().UnixMilli()+store.SessionMCPLifetime)
	if err != nil {
		log.Printf("gaffer: a stage's skill tools were not made: %v", err)
		return nil, 0
	}
	return entry, c.ID
}
