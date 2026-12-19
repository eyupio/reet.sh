package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const gafferStartSessionTool = "reet_start_agent_session"

// gafferToolDefinitions is every tool Gaffer could be given: reet's MCP tools. A start's request_id is optional for
// Gaffer, which the server gives one (executeMCP); the answer carries it.
func gafferToolDefinitions() []*mcp.Tool {
	out := slices.Clone(mcpToolDefinitions)
	for i, tool := range out {
		if tool.Name != gafferStartSessionTool {
			continue
		}
		schema, ok := tool.InputSchema.(map[string]any)
		if !ok {
			panic("reet_start_agent_session's schema is not an object")
		}
		clone := *tool
		schema = maps.Clone(schema)
		required, _ := schema["required"].([]any)
		schema["required"] = slices.DeleteFunc(slices.Clone(required), func(v any) bool { return v == "request_id" })
		clone.InputSchema = schema
		out[i] = &clone
	}
	return out
}

func gafferToolSchema(name string) (*jsonschema.Resolved, bool) {
	if name == gafferStartSessionTool {
		return gafferStartSchema, true
	}
	schema, ok := mcpInputSchemas[name]
	return schema, ok
}

var gafferStartSchema = func() *jsonschema.Resolved {
	for _, tool := range gafferToolDefinitions() {
		if tool.Name == gafferStartSessionTool {
			raw, _ := json.Marshal(tool.InputSchema)
			var schema jsonschema.Schema
			if err := json.Unmarshal(raw, &schema); err != nil {
				panic(err)
			}
			resolved, err := schema.Resolve(&jsonschema.ResolveOptions{ValidateDefaults: true})
			if err != nil {
				panic(err)
			}
			return resolved
		}
	}
	panic("reet_start_agent_session is not an MCP tool")
}()

// createReviewedChat starts c on agentID, called host, as a reviewed chat with ordinary approvals: never YOLO, and
// never past a folder-trust warning. It refuses, starting nothing, when the machine or its agent cannot take the chat,
// and answers the session and where to find it. Gaffer's tool and the server's own start (session_starts.go) share it.
func (s *server) createReviewedChat(ctx context.Context, uid int64, agentID, host string, c terminalproto.Create) (map[string]any, error) {
	tool := c.Tool
	caps, err := s.st.RemoteCapabilitiesFor(uid, agentID)
	if err != nil || !caps.Capabilities.TerminalEnabled {
		return nil, errors.New(host + " does not take agent sessions from the browser. Nothing was started.")
	}
	chat := []string{}
	if caps.Capabilities.ACPAgents != nil {
		for _, a := range *caps.Capabilities.ACPAgents {
			if a.State == "available" {
				chat = append(chat, a.Tool)
			}
		}
	}
	// A machine from before per-agent descriptors says nothing here; the broker checks its launch as it does any other.
	if caps.Capabilities.ACPAgents != nil && !slices.Contains(chat, tool) {
		can := "none"
		if len(chat) > 0 {
			can = strings.Join(chat, ", ")
		}
		return nil, errors.New(host + " cannot start a " + tool + " chat. It can start: " + can + ". Nothing was started.")
	}
	// What the VM can start is read from its last report, so it is booted only for a start that passed those checks.
	if asleep := s.wakeKeptVM(ctx, uid, agentID); asleep != "" {
		return nil, errors.New(asleep + " No session was started.")
	}
	var b [16]byte
	if _, err = rand.Read(b[:]); err != nil {
		return nil, errors.New("Nothing was started. Try again.")
	}
	requestID := hex.EncodeToString(b[:])
	create := c
	create.Cols, create.Rows, create.Structured, create.Yolo, create.Trust = 100, 30, true, false, false
	create.Title, create.TitleOrigin = terminalproto.ResolveTitle("", "", create.Tool, create.Prompt, create.Dir)
	s.isolateWorktree(uid, agentID, requestID, &create)
	session, started, err := s.terminals.CreateSession(ctx, uid, agentID, requestID, create)
	if err != nil {
		var trust *terminalbroker.ACPTrustError
		if errors.As(err, &trust) {
			return nil, errors.New("That folder has agent plugins or hooks that would run. Only the user can trust it: ask them to start this from Start agent. Nothing was started.")
		}
		return nil, errors.New("The session did not start: " + err.Error())
	}
	if started {
		s.auditTerminalLaunch(uid, agentID, create, session)
	}
	return map[string]any{"session": map[string]any{"id": session.ID, "agent_id": agentID, "title": session.Title, "machine": host, "agent": tool},
		"href": sessionHref(agentID, session.ID)}, nil
}

// sessionHref is where a session is read, from the site's root.
func sessionHref(agentID, sessionID string) string {
	return "/sessions?agent=" + url.QueryEscape(agentID) + "&session=" + url.QueryEscape(sessionID)
}
