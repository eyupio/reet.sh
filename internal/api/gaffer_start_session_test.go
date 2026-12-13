package api

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// Gaffer can be given a tool to start an agent session. It is Gaffer's own, never an MCP tool, starts off like the rest, and
// refuses plainly, starting nothing, when the machine or its agent cannot take the session.
func TestGafferStartsAnAgentSessionOnlyWhereTheMachineCanTakeIt(t *testing.T) {
	t.Parallel()
	s, srv, owner, user := factoryMCPServer(t)
	host := gafferToolHost{s}
	ctx := context.Background()
	for _, tool := range mcpToolDefinitions {
		if tool.Name == gafferStartSessionTool {
			t.Fatal("the start-session tool is offered to MCP clients")
		}
	}
	if _, err := host.CallGafferTool(ctx, user.ID, gafferStartSessionTool, json.RawMessage(`{"machine":"m","agent":"claude","prompt":"Hi"}`)); err == nil || !strings.Contains(err.Error(), "switched off") {
		t.Fatalf("an off tool ran: %v", err)
	}
	if code, body := gafferClient(t, owner, srv, "PUT", "/api/v2/gaffer/tools", `{"modes":{"`+gafferStartSessionTool+`":"ask","reet_list_machines":"allow"}}`); code != 200 || !strings.Contains(body, `"group":"Sessions: start agents"`) {
		t.Fatalf("choose the tool: %d %s", code, body)
	}
	agent, _, err := s.st.EnrollSyncAgent(user.ID, "workbench", "test")
	if err != nil {
		t.Fatal(err)
	}
	caps := chatCaps()
	caps.Tools = []string{"opencode"}
	caps.ACPAgents = &[]terminalproto.ACPAgent{{Tool: "opencode", Adapter: "opencode", State: "available", MinimumVersion: "1"}, {Tool: "claude", Adapter: "claude-agent-acp", State: "missing"}}
	if _, err = s.st.BeginRemoteConnectionFor(user.ID, agent.ID, strings.Repeat("1", 32), caps); err != nil {
		t.Fatal(err)
	}
	for args, want := range map[string]string{
		`{"machine":"nowhere","agent":"opencode","prompt":"Hi"}`:                                  "No machine of yours is called nowhere",
		`{"machine":"WORKBENCH","agent":"claude","prompt":"Hi"}`:                                  "cannot start a claude chat. It can start: opencode",
		`{"machine":"workbench","agent":"opencode","prompt":"` + strings.Repeat("é", 4001) + `"}`: "over 8,000 bytes",
		`{"machine":"workbench","agent":"opencode"}`:                                              "schema",
		`{"machine":"workbench","agent":"opencode","prompt":"Hi","yolo":true}`:                    "schema",
	} {
		out, err := host.CallGafferTool(ctx, user.ID, gafferStartSessionTool, json.RawMessage(args))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: %s %v", args, out, err)
		}
	}
	if sessions, _ := s.st.TerminalSessionsFor(user.ID); len(sessions) != 0 {
		t.Fatalf("a refusal started %d sessions", len(sessions))
	}
}

// Asked to, Gaffer starts the session as a reviewed chat with ordinary approvals, and answers where to find it.
func TestGafferStartsAReviewedAgentSession(t *testing.T) {
	caps := chatCaps()
	caps.AgentsV2, caps.ACPLiveControls, caps.ACPStartOptions = true, true, true // a chat carries its effort
	f := launchAPIFixture(t, caps)
	if err := f.st.SetGafferToolModesFor(f.uid, map[string]string{gafferStartSessionTool: "allow"}); err != nil {
		t.Fatal(err)
	}
	out, err := gafferToolHost{f.srv.s}.CallGafferTool(context.Background(), f.uid, gafferStartSessionTool, json.RawMessage(`{"machine":"`+f.agent.ID+`","agent":"opencode","prompt":"Tidy the README","effort":"high"}`))
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Session struct{ ID, Title, Agent string } `json:"session"`
		Href    string                            `json:"href"`
	}
	if json.Unmarshal([]byte(out), &got) != nil || got.Session.ID == "" || got.Session.Agent != "opencode" || !strings.Contains(got.Href, "session="+got.Session.ID) {
		t.Fatalf("answer: %s", out)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.creates) != 1 || !f.creates[0].Structured || f.creates[0].Yolo || f.creates[0].Trust || f.creates[0].Prompt != "Tidy the README" || f.creates[0].Effort != "high" {
		t.Fatalf("create sent: %+v", f.creates)
	}
}
