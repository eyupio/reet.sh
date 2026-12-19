package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func (f *browseAPI) mcpStart(t *testing.T, access mcpAccess, args map[string]any) (map[string]any, error) {
	t.Helper()
	return f.srv.s.executeMCP(t.Context(), nil, access, "http://localhost", startAgentSessionTool, args)
}

func (f *browseAPI) mcpAccess(t *testing.T, scope string) mcpAccess {
	t.Helper()
	user, ok, err := f.st.UserByID(f.uid)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	return mcpAccess{User: user, Connection: store.MCPConnection{ID: 7, Name: "Claude", Scope: scope}}
}

func TestTheMCPStartDefaultsToTheVMAndNeedsConfirm(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body { return nil }})
	like := f.savedLike(t, "acme/site")
	access := f.mcpAccess(t, "write")
	args := map[string]any{"machine": f.agent, "agent": "opencode", "project_id": like.ID, "prompt": "Hi", "request_id": strings.Repeat("a", 32)}
	if _, err := f.mcpStart(t, access, args); err == nil || !strings.Contains(err.Error(), "confirm=true") || !strings.HasSuffix(err.Error(), "Nothing was started.") {
		t.Fatalf("without confirm: %v", err)
	}
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("a refusal asked the machines %+v", sent)
	}
	args["confirm"] = true
	out, err := f.mcpStart(t, access, args)
	if err != nil || out["state"] != "starting" || out["where"] != "vm" || out["request_id"] != strings.Repeat("a", 32) {
		t.Fatalf("the answer: %v %v", out, err)
	}
}

func TestTheMCPStartRefusesAReadOnlyConnection(t *testing.T) {
	f := serverStarts(t, vmCloneHost{})
	like := f.savedLike(t, "acme/site")
	_, err := f.mcpStart(t, f.mcpAccess(t, "read"), map[string]any{"machine": f.agent, "agent": "opencode", "project_id": like.ID, "request_id": strings.Repeat("b", 32), "confirm": true})
	if err == nil || !strings.Contains(err.Error(), "management access") {
		t.Fatalf("a read-only connection: %v", err)
	}
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("the machines were asked %+v", sent)
	}
}

func TestGafferStartWithoutARequestIDGetsOne(t *testing.T) {
	f := serverStarts(t, vmCloneHost{})
	like := f.savedLike(t, "acme/site")
	user, _, _ := f.st.UserByID(f.uid)
	gaffer := mcpAccess{User: user, Connection: store.MCPConnection{Name: "Gaffer", Scope: "write", Kind: "gaffer"}}
	args := map[string]any{"machine": f.agent, "agent": "opencode", "project_id": like.ID, "prompt": "Hi"}
	first, err := f.mcpStart(t, gaffer, args)
	if err != nil || !startRequestID.MatchString(first["request_id"].(string)) {
		t.Fatalf("the first: %v %v", first, err)
	}
	second, err := f.mcpStart(t, gaffer, args)
	if err != nil || second["request_id"] == first["request_id"] {
		t.Fatalf("asking again made the same start: %v %v", second, err)
	}
}

func TestGafferHasOneStartSessionTool(t *testing.T) {
	n := 0
	for _, tool := range gafferToolDefinitions() {
		if tool.Name != startAgentSessionTool {
			continue
		}
		n++
		raw, _ := json.Marshal(tool.InputSchema)
		var schema struct {
			Required   []string
			Properties map[string]any
		}
		if json.Unmarshal(raw, &schema) != nil || schema.Properties["where"] == nil || schema.Properties["from"] == nil || schema.Properties["request_id"] == nil {
			t.Fatalf("the schema: %s", raw)
		}
		for _, r := range schema.Required {
			if r == "request_id" {
				t.Fatal("Gaffer must not be made to name a request id")
			}
		}
	}
	if n != 1 {
		t.Fatalf("%d start tools", n)
	}
	// MCP clients still must name one.
	for _, tool := range mcpToolDefinitions {
		if tool.Name == startAgentSessionTool && !strings.Contains(mustJSON(tool.InputSchema), `"required":["machine","agent","request_id"`) {
			t.Fatalf("MCP's required: %s", mustJSON(tool.InputSchema))
		}
	}
}

func TestAnAskAgainWithAKnownRequestIDReadsTheStartWithoutConfirm(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body { return nil }})
	like := f.savedLike(t, "acme/site")
	access := f.mcpAccess(t, "write")
	args := map[string]any{"machine": f.agent, "agent": "opencode", "project_id": like.ID, "prompt": "Hi", "request_id": strings.Repeat("a", 32)}
	// An id nobody has used still needs confirm.
	if _, err := f.mcpStart(t, access, args); err == nil || !strings.Contains(err.Error(), "confirm=true") {
		t.Fatalf("an unknown id: %v", err)
	}
	args["confirm"] = true
	if _, err := f.mcpStart(t, access, args); err != nil {
		t.Fatal(err)
	}
	delete(args, "confirm")
	out, err := f.mcpStart(t, access, args)
	if err != nil || out["state"] != "starting" || out["request_id"] != strings.Repeat("a", 32) {
		t.Fatalf("asking again: %v %v", out, err)
	}
	// A known id read with other fields reads the held start and asks nothing of the machines.
	sent, creates := len(f.sentRequests()), len(f.createsSent())
	args["machine"], args["agent"], args["prompt"] = "elsewhere", "claude", "Something else"
	out, err = f.mcpStart(t, access, args)
	if err != nil || out["request_id"] != strings.Repeat("a", 32) || out["where"] != "vm" || len(f.sentRequests()) != sent || len(f.createsSent()) != creates {
		t.Fatalf("a read with other fields: %v %v", out, err)
	}
	// Another account's id is not this one's: end to end it is refused for want of confirm, and nothing is sent.
	other := access
	other.User.ID++
	other.User.Role = "member"
	if _, err = f.mcpStart(t, other, args); err == nil || !strings.Contains(err.Error(), "confirm=true") || len(f.sentRequests()) != sent {
		t.Fatalf("another account: %v", err)
	}
}

// A call let through as a read never starts, even when the start it read has gone by the time it is made.
func TestAReadOnlyAskForAStartThatIsGoneStartsNothing(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady})
	like := f.savedLike(t, "acme/site")
	_, err := f.srv.s.startAgentSession(f.uid, sessionStartInput{RequestID: strings.Repeat("a", 32), Machine: f.agent, ProjectID: like.ID, Tool: "opencode", Prompt: "Hi", By: "mcp", ReadOnly: true})
	refusedWith(t, err, "reet no longer holds that start. Ask again with a new request_id to start one.")
	if sent := f.sentRequests(); len(sent) != 0 || f.srv.s.startKnown(f.uid, strings.Repeat("a", 32)) {
		t.Fatalf("something started: %+v", sent)
	}
}

// Gaffer's call let through its Ask gate as a read never starts, even when the start it read has gone since.
func TestAGafferReadOfAStartThatIsGoneStartsNothing(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady})
	like := f.savedLike(t, "acme/site")
	user, _, _ := f.st.UserByID(f.uid)
	rid := strings.Repeat("a", 32)
	_, err := f.srv.s.executeMCP(gaffer.AskSkippedContext(t.Context()), nil, mcpAccess{User: user, Connection: store.MCPConnection{Name: "Gaffer", Scope: "write", Kind: "gaffer"}},
		"http://localhost", startAgentSessionTool, map[string]any{"machine": f.agent, "agent": "opencode", "project_id": like.ID, "prompt": "Hi", "request_id": rid})
	refusedWith(t, err, "reet no longer holds that start. Ask again with a new request_id to start one.")
	if sent := f.sentRequests(); len(sent) != 0 || f.srv.s.startKnown(f.uid, rid) {
		t.Fatalf("something started: %+v", sent)
	}
}

func TestGafferInAskModeReadsAKnownStartWithoutAskingAndAsksForANewOne(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body { return nil }})
	like := f.savedLike(t, "acme/site")
	host := gafferToolHost{f.srv.s}
	rid := strings.Repeat("a", 32)
	call := json.RawMessage(`{"machine":"` + f.agent + `","agent":"opencode","project_id":"` + like.ID + `","request_id":"` + rid + `"}`)
	if host.ReadsStart(f.uid, startAgentSessionTool, call) {
		t.Fatal("an unknown id was taken for a read")
	}
	user, _, _ := f.st.UserByID(f.uid)
	if _, err := f.srv.s.executeMCP(t.Context(), nil, mcpAccess{User: user, Connection: store.MCPConnection{Name: "Gaffer", Scope: "write", Kind: "gaffer"}}, "http://localhost", startAgentSessionTool, map[string]any{"machine": f.agent, "agent": "opencode", "project_id": like.ID, "request_id": rid}); err != nil {
		t.Fatal(err)
	}
	if !host.ReadsStart(f.uid, startAgentSessionTool, call) || host.ReadsStart(f.uid, "reet_stop_outcome", call) || host.ReadsStart(f.uid+1, startAgentSessionTool, call) {
		t.Fatal("only this tool, for the account that started it, reads a known start")
	}
}

func TestAViewerCannotStartASessionByConnectionOrGaffer(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady})
	like := f.savedLike(t, "acme/site")
	if err := f.st.UpdateUserRole(f.uid, "viewer"); err != nil {
		t.Fatal(err)
	}
	args := map[string]any{"machine": f.agent, "agent": "opencode", "project_id": like.ID, "request_id": strings.Repeat("a", 32), "confirm": true}
	if _, err := f.mcpStart(t, f.mcpAccess(t, "write"), args); err == nil || !strings.Contains(err.Error(), "writer account") {
		t.Fatalf("a viewer's write connection: %v", err)
	}
	if err := f.st.SetGafferToolModesFor(f.uid, map[string]string{startAgentSessionTool: "allow"}); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(args)
	if _, err := (gafferToolHost{f.srv.s}).CallGafferTool(t.Context(), f.uid, startAgentSessionTool, raw); err == nil || !strings.Contains(err.Error(), "cannot use reet's tools") {
		t.Fatalf("a viewer through Gaffer: %v", err)
	}
	if sent := f.sentRequests(); len(sent) != 0 || f.srv.s.startKnown(f.uid, strings.Repeat("a", 32)) {
		t.Fatalf("something started: %+v", sent)
	}
}
