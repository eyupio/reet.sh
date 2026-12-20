package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const startAgentSessionTool = "reet_start_agent_session"

// gafferToolDefinitions is every tool Gaffer could be given: reet's MCP tools. A start's request_id is optional for
// Gaffer, which the server gives one (executeMCP); the answer carries it.
func gafferToolDefinitions() []*mcp.Tool {
	out := slices.Clone(mcpToolDefinitions)
	for i, tool := range out {
		if tool.Name != startAgentSessionTool {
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
	if name == startAgentSessionTool {
		return gafferStartSchema, true
	}
	schema, ok := mcpInputSchemas[name]
	return schema, ok
}

var gafferStartSchema = func() *jsonschema.Resolved {
	for _, tool := range gafferToolDefinitions() {
		if tool.Name == startAgentSessionTool {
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
// and answers the session and where to find it. The server's own start (session_starts.go) is its caller, with the
// start's request id: the machine is asked under it, so a create it already recorded is answered, not made again.
// A blank model or effort is filled in from the person's starred default (resolveSessionStart), and the answer's
// applied says what was.
func (s *server) createReviewedChat(ctx context.Context, uid int64, agentID, host, requestID string, c terminalproto.Create) (map[string]any, error) {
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
		other := ""
		if len(chat) > 0 {
			other = ", or choose an agent it can start: " + can
		}
		// A gated chat the account has off reads as unverified whatever the machine said, so that is the reason to give.
		if s.st.ChatOffFor(uid, tool) {
			return nil, errors.New(host + " cannot start a " + tool + " chat: chats with " + tool + " are off for this account while they are still being verified. Turn " + tool + " on under Account, Agents, Chats still being verified" + other + ". Nothing was started.")
		}
		// Where the machine says why, the refusal says it and what to do there.
		for _, a := range *caps.Capabilities.ACPAgents {
			if a.Tool != tool {
				continue
			}
			switch a.State {
			case "missing":
				return nil, errors.New(host + " cannot start a " + tool + " chat: reet there cannot find the adapter its chat needs (" + a.Adapter + ") on its PATH. Install it on " + host + other + ". Nothing was started.")
			case "incompatible":
				return nil, errors.New(host + " cannot start a " + tool + " chat: its chat adapter (" + strings.TrimSpace(a.Adapter+" "+a.Version) + ") is older than reet needs. Update it on " + host + other + ". Nothing was started.")
			}
		}
		return nil, errors.New(host + " cannot start a " + tool + " chat. It can start: " + can + ". Nothing was started.")
	}
	create := c
	create.Cols, create.Rows, create.Structured, create.Yolo, create.Trust = 100, 30, true, false, false
	create.Title, create.TitleOrigin = terminalproto.ResolveTitle("", "", create.Tool, create.Prompt, create.Dir)
	asked := create
	plan := s.resolveSessionStart(startAsk{uid: uid, agentID: agentID, requestID: requestID, create: create, starred: true})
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
	if err != nil && errors.As(err, &unconfirmed) && unconfirmed.EffortNotConfirmed() && c.Effort == "" && create.Effort != "" {
		requestID += "-no-effort"
		plan = s.resolveSessionStart(startAsk{uid: uid, agentID: agentID, requestID: requestID, create: asked, starred: true})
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
		"href": sessionHref(agentID, session.ID)}
	if len(plan.Applied) > 0 {
		out["applied"] = plan.Applied
	}
	if !started {
		out["already_started"] = true
	}
	return out, nil
}

// gafferSessionRequestID is the request id of a Gaffer start that names none, or "" outside a Gaffer turn (the
// server then makes a fresh one). A call Gaffer repeats in the same turn with the same arguments (its answer was lost)
// gets the same id, so it reads the start it made instead of making a second; the same words in a later turn are a
// new start.
func gafferSessionRequestID(ctx context.Context, args map[string]any) string {
	turn, ok := gaffer.ToolCallFrom(ctx)
	if !ok {
		return ""
	}
	h := sha256.New()
	h.Write([]byte(turn))
	h.Write([]byte{0})
	for _, key := range []string{"machine", "agent", "project_id", "folder", "repo", "prompt", "model", "effort", "where", "from"} {
		v, _ := args[key].(string)
		h.Write([]byte(strings.TrimSpace(v)))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:32]
}

// sessionHref is where a session is read, from the site's root.
func sessionHref(agentID, sessionID string) string {
	return "/sessions?agent=" + url.QueryEscape(agentID) + "&session=" + url.QueryEscape(sessionID)
}
