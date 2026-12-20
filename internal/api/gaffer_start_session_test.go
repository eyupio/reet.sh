package api

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// Gaffer can be given the tool to start an agent session. It is the MCP tool, starts off like the rest, and
// refuses plainly, starting nothing, when the machine or its agent cannot take the session.
func TestGafferStartsAnAgentSessionOnlyWhereTheMachineCanTakeIt(t *testing.T) {
	t.Parallel()
	s, srv, owner, user := factoryMCPServer(t)
	host := gafferToolHost{s}
	ctx := context.Background()
	if _, err := host.CallGafferTool(ctx, user.ID, startAgentSessionTool, json.RawMessage(`{"machine":"m","agent":"claude","prompt":"Hi"}`)); err == nil || !strings.Contains(err.Error(), "switched off") {
		t.Fatalf("an off tool ran: %v", err)
	}
	if code, body := gafferClient(t, owner, srv, "PUT", "/api/v2/gaffer/tools", `{"modes":{"`+startAgentSessionTool+`":"ask","reet_list_machines":"allow"}}`); code != 200 || !strings.Contains(body, `"group":"Sessions: start agents"`) {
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
	rid := `"request_id":"` + strings.Repeat("c", 32) + `"`
	for args, want := range map[string]string{
		`{"machine":"nowhere","agent":"opencode","prompt":"Hi",` + rid + `}`:                                  "No machine of yours is called nowhere",
		`{"machine":"workbench","agent":"opencode","prompt":"` + strings.Repeat("é", 4001) + `",` + rid + `}`: "over 8,000 bytes",
		`{"machine":"workbench",` + rid + `}`:                                                                 "schema",
		`{"machine":"workbench","agent":"opencode","prompt":"Hi","yolo":true}`:                                "schema",
		`{"machine":"workbench","agent":"opencode","prompt":"Hi","request_id":"nope"}`:                        "schema",
	} {
		out, err := host.CallGafferTool(ctx, user.ID, startAgentSessionTool, json.RawMessage(args))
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
	if err := f.st.SetGafferToolModesFor(f.uid, map[string]string{startAgentSessionTool: "allow"}); err != nil {
		t.Fatal(err)
	}
	call := `{"machine":"` + f.agent.ID + `","agent":"opencode","where":"machine","prompt":"Tidy the README","effort":"high","request_id":"` + strings.Repeat("d", 32) + `"}`
	var got struct {
		State   string
		Session struct{ ID, Title, Agent string } `json:"session"`
		Href    string                            `json:"href"`
	}
	// A start answers at once; asked again with its request id, it reads the same start.
	for deadline := time.Now().Add(5 * time.Second); got.State != "started"; time.Sleep(5 * time.Millisecond) {
		out, err := gafferToolHost{f.srv.s}.CallGafferTool(context.Background(), f.uid, startAgentSessionTool, json.RawMessage(call))
		if err != nil || json.Unmarshal([]byte(out), &got) != nil || got.State == "failed" || time.Now().After(deadline) {
			t.Fatalf("answer: %s %v", out, err)
		}
	}
	if got.Session.ID == "" || got.Session.Agent != "opencode" || !strings.Contains(got.Href, "session="+got.Session.ID) {
		t.Fatalf("answer: %+v", got)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.creates) != 1 || !f.creates[0].Structured || f.creates[0].Yolo || f.creates[0].Trust || f.creates[0].Prompt != "Tidy the README" || f.creates[0].Effort != "high" {
		t.Fatalf("create sent: %+v", f.creates)
	}
}
