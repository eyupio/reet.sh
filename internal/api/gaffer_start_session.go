package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"

	"github.com/eyupio/reet.sh/internal/gaffer"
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
  "description": "Start a reviewed agent chat on one of the user's machines, with the prompt as its first message. Use only when the user asked you to start this session. Find the machine and the agents it can chat with in reet_list_machines (chat_tools). The session asks the user for its own approvals as usual; it never starts in YOLO and never past a folder-trust warning. Answers the session's id, title, model, effort and link, and what was filled in from the user's defaults (applied); offer to look after it. Calling it again in the same turn with the same arguments answers the session already started (already_started) rather than starting another.",
  "inputSchema": {"type": "object", "additionalProperties": false, "required": ["machine", "agent", "prompt"], "properties": {
    "machine": {"type": "string", "minLength": 1, "maxLength": 200, "description": "The machine's id or name, from reet_list_machines."},
    "agent": {"type": "string", "minLength": 1, "maxLength": 40, "description": "One of the machine's chat_tools, such as claude, codex or opencode."},
    "folder": {"type": "string", "maxLength": 4096, "description": "The folder on that machine to work in. Omit for the agent's default."},
    "prompt": {"type": "string", "minLength": 1, "maxLength": 8000, "description": "The first message, in the user's words: at most 8,000 bytes."},
    "model": {"type": "string", "maxLength": 200, "description": "A model the agent takes. Omit for the user's starred default for that agent, else the agent's own."},
    "effort": {"type": "string", "maxLength": 40, "description": "A thinking level the agent offers, such as low, medium or high. Omit for the user's starred default for that agent, else the agent's own."}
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
		// A destroyed VM is not a machine to start on any more; say so rather than that it does not exist.
		if all, err := s.st.SyncAgentsWithVMsFor(uid); err == nil {
			for _, a := range all {
				if a.GoneAt > 0 && (a.ID == want || strings.EqualFold(a.Host, want)) {
					return nil, errors.New(s.goneVM(uid, a.ID) + " Nothing was started.")
				}
			}
		}
		return nil, errors.New("No machine of yours is called " + want + ". Read reet_list_machines for its id. Nothing was started.")
	}
	// The launch protocol counts bytes; the schema can only count characters.
	if len(str("prompt")) > terminalproto.MaxPromptBytes {
		return nil, errors.New("The prompt is over 8,000 bytes. Shorten it, or start the session from Start agent. Nothing was started.")
	}
	tool := strings.ToLower(str("agent"))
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
	requestID, err := gafferSessionRequestID(ctx, agentID, tool, args)
	if err != nil {
		return nil, errors.New("Nothing was started. Try again.")
	}
	create := terminalproto.Create{Cols: 100, Rows: 30, Tool: tool, Model: str("model"), Effort: str("effort"), Dir: str("folder"), Prompt: str("prompt"), Structured: true}
	create.Title, create.TitleOrigin = terminalproto.ResolveTitle("", "", create.Tool, create.Prompt, create.Dir)
	asked := create
	plan := s.resolveSessionStart(sessionStart{uid: uid, agentID: agentID, requestID: requestID, create: create, starred: true})
	if plan.Blocking != nil {
		why := plan.Blocking.Message
		if why == "" {
			why = "The session cannot start: " + plan.Blocking.Err.Error() + "."
		}
		return nil, errors.New(why + " Nothing was started.")
	}
	create = plan.Create
	// What the VM can start is read from its last report, so it is booted only for a start that passed those checks.
	if asleep := s.wakeKeptVM(ctx, uid, agentID); asleep != "" {
		return nil, errors.New(asleep + " No session was started.")
	}
	session, started, err := s.terminals.CreateSession(ctx, uid, agentID, requestID, create)
	// An effort filled in from the star, which the agent then did not confirm for the model (OpenCode lists its levels
	// only once a model is chosen), is dropped and the start asked for once more, on a request of its own, as a Factory
	// stage is. An effort the request named is never dropped.
	var unconfirmed *terminalbroker.ACPUnavailableError
	if err != nil && errors.As(err, &unconfirmed) && unconfirmed.EffortNotConfirmed() && str("effort") == "" && create.Effort != "" {
		requestID += "-no-effort"
		plan = s.resolveSessionStart(sessionStart{uid: uid, agentID: agentID, requestID: requestID, create: asked, starred: true})
		if plan.Blocking != nil {
			return nil, errors.New("The session did not start. Nothing was started.")
		}
		plan.Create.Effort = ""
		plan.Applied = slices.DeleteFunc(plan.Applied, func(a startApplied) bool { return a.Field == "effort" })
		create = plan.Create
		session, started, err = s.terminals.CreateSession(ctx, uid, agentID, requestID, create)
	}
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
	out := map[string]any{"session": map[string]any{"id": session.ID, "agent_id": agentID, "title": session.Title, "machine": host, "agent": tool, "model": create.Model, "effort": create.Effort},
		"href": "/sessions?agent=" + url.QueryEscape(agentID) + "&session=" + url.QueryEscape(session.ID)}
	if len(plan.Applied) > 0 {
		out["applied"] = plan.Applied
	}
	if !started {
		out["already_started"] = true
	}
	return out, nil
}

// gafferSessionRequestID is the start's request id. A call Gaffer repeats in
// the same turn with the same arguments (its answer was lost) gets the same
// id, so the broker answers the session it started instead of starting a
// second. A call made outside a Gaffer turn gets a fresh one.
func gafferSessionRequestID(ctx context.Context, agentID, tool string, args map[string]any) (string, error) {
	turn, ok := gaffer.ToolCallFrom(ctx)
	if !ok {
		var b [16]byte
		if _, err := rand.Read(b[:]); err != nil {
			return "", err
		}
		return hex.EncodeToString(b[:]), nil
	}
	h := sha256.New()
	for _, part := range []string{turn, agentID, tool} {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	for _, key := range []string{"folder", "prompt", "model", "effort"} {
		v, _ := args[key].(string)
		h.Write([]byte(strings.TrimSpace(v)))
		h.Write([]byte{0})
	}
	return "gaffer-" + hex.EncodeToString(h.Sum(nil))[:32], nil
}
