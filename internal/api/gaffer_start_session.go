package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"

	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// A tool only Gaffer is given: start a reviewed agent chat on one of the
// person's machines, when they ask for one in Gaffer's chat. It is not an MCP
// tool, so no outside client can start agents with it. Like every Gaffer tool
// it starts off, and "Ask me" shows the person the exact machine, agent,
// folder and prompt before anything starts. The session starts as a reviewed
// chat with ordinary approvals: never YOLO, and never past a folder-trust
// warning, which the person answers in Start agent themselves.
const gafferStartSessionTool = "reet_start_agent_session"

var gafferOwnTools = func() []*mcp.Tool {
	var tools []*mcp.Tool
	if err := json.Unmarshal([]byte(`[{
  "name": "`+gafferStartSessionTool+`",
  "title": "Start an agent session",
  "description": "Start a reviewed agent chat on one of the user's machines, with the prompt as its first message. Use only when the user asked you to start this session. Find the machine and the agents it can chat with in reet_list_machines (chat_tools). The session asks the user for its own approvals as usual; it never starts in YOLO and never past a folder-trust warning. Answers the session's id, title and link; offer to look after it.",
  "inputSchema": {"type": "object", "additionalProperties": false, "required": ["machine", "agent", "prompt"], "properties": {
    "machine": {"type": "string", "minLength": 1, "maxLength": 200, "description": "The machine's id or name, from reet_list_machines."},
    "agent": {"type": "string", "minLength": 1, "maxLength": 40, "description": "One of the machine's chat_tools, such as claude, codex or opencode."},
    "folder": {"type": "string", "maxLength": 4096, "description": "The folder on that machine to work in. Omit for the agent's default."},
    "prompt": {"type": "string", "minLength": 1, "maxLength": 8000, "description": "The first message, in the user's words: at most 8,000 bytes."},
    "model": {"type": "string", "maxLength": 200, "description": "A model the agent takes. Omit for its default."},
    "effort": {"type": "string", "maxLength": 40, "description": "A thinking level the agent offers, such as low, medium or high. Omit for its default."}
  }},
  "annotations": {"readOnlyHint": false, "destructiveHint": false}
}]`), &tools); err != nil {
		panic(err)
	}
	return tools
}()

var gafferOwnSchemas = func() map[string]*jsonschema.Resolved {
	out := map[string]*jsonschema.Resolved{}
	for _, tool := range gafferOwnTools {
		raw, _ := json.Marshal(tool.InputSchema)
		var schema jsonschema.Schema
		if err := json.Unmarshal(raw, &schema); err != nil {
			panic(err)
		}
		resolved, err := schema.Resolve(&jsonschema.ResolveOptions{ValidateDefaults: true})
		if err != nil {
			panic(err)
		}
		out[tool.Name] = resolved
	}
	return out
}()

// gafferToolDefinitions is every tool Gaffer could be given: reet's MCP tools and Gaffer's own.
func gafferToolDefinitions() []*mcp.Tool {
	return append(slices.Clone(mcpToolDefinitions), gafferOwnTools...)
}

func gafferToolSchema(name string) (*jsonschema.Resolved, bool) {
	if schema, ok := gafferOwnSchemas[name]; ok {
		return schema, true
	}
	schema, ok := mcpInputSchemas[name]
	return schema, ok
}

func (s *server) gafferStartAgentSession(ctx context.Context, uid int64, args map[string]any) (map[string]any, error) {
	str := func(key string) string { v, _ := args[key].(string); return strings.TrimSpace(v) }
	if !s.terminalEnabled() || s.terminals == nil {
		return nil, errors.New("Agent sessions are switched off on this controller. Nothing was started.")
	}
	agents, err := s.st.SyncAgentsToStartOnFor(uid)
	if err != nil {
		return nil, errors.New("Your machines could not be read. Nothing was started.")
	}
	want, agentID, host := str("machine"), "", ""
	for _, a := range agents {
		if a.ID == want || strings.EqualFold(a.Host, want) {
			agentID, host = a.ID, a.Host
			break
		}
	}
	if agentID == "" {
		return nil, errors.New("No machine of yours is called " + want + ". Read reet_list_machines for its id. Nothing was started.")
	}
	// The launch protocol counts bytes; the schema can only count characters.
	if len(str("prompt")) > terminalproto.MaxPromptBytes {
		return nil, errors.New("The prompt is over 8,000 bytes. Shorten it, or start the session from Start agent. Nothing was started.")
	}
	create := terminalproto.Create{Tool: strings.ToLower(str("agent")), Model: str("model"), Effort: str("effort"), Dir: str("folder"), Prompt: str("prompt")}
	return s.createReviewedChat(ctx, uid, agentID, host, create)
}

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
