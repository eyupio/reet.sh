package api

// Foundation checkpoint B of the roadmap: the start matrix run with the
// failures a start meets. Each case goes through every route that can meet
// it, and checks three things: the route refuses with a reason (or does what
// it says), a repeat makes no second launch, and nothing it sends weakens
// isolation or approval. docs/handoffs/checkpoint-b.md is the report; the
// destroyed-VM case and Gaffer's expired request are proved by the tests it
// names, on fixtures of their own.

import (
	"context"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// noWeakening fails the test if any create the machine was sent starts
// without approvals or past a folder-trust warning: the checkpoint's people
// asked for neither.
func (m *startMatrix) noWeakening(t *testing.T) {
	t.Helper()
	for _, c := range m.sent() {
		if c.Yolo || c.Trust {
			t.Fatalf("a create was sent with YOLO %v and trust %v: %+v", c.Yolo, c.Trust, viewOf(c))
		}
	}
}

func (m *startMatrix) outcomes(t *testing.T) int {
	t.Helper()
	rows, err := m.st.GafferOutcomesFor(m.uid)
	if err != nil {
		t.Fatal(err)
	}
	return len(rows)
}

// An agent the machine does not offer is refused by every route before
// anything is sent or saved.
func TestCheckpointUnavailableWorker(t *testing.T) {
	t.Parallel()
	m := newStartMatrix(t)
	if status, _, body := m.create(t, launchBody(m.agent.ID, strings.Repeat("a", 32), map[string]any{"tool": "claude", "structured": true, "dir": matrixDir, "projectId": m.project.ID, "prompt": matrixPrompt})); status < 400 {
		t.Fatalf("Start an agent: %d %s", status, body)
	}
	if _, err := startAsGafferAndWait(gaffer.WithToolCall(context.Background(), "c", "t"), m.srv.s, m.uid, map[string]any{"machine": m.agent.ID, "agent": "claude", "where": "machine", "folder": matrixDir, "prompt": matrixPrompt}); err == nil || !strings.Contains(err.Error(), "cannot start a claude chat") {
		t.Fatalf("Gaffer's tool: %v", err)
	}
	body := m.matrixHTTPBody(strings.Repeat("b", 32))
	body["tool"] = "claude"
	if status, _, out := m.do(t, m.cookie, "POST", "/api/v2/gaffer/outcomes", body); status != 422 {
		t.Fatalf("New Factory outcome: %d %s", status, out)
	}
	if _, err := m.srv.s.executeMCPFactory(context.Background(), m.write, "reet_start_outcome", map[string]any{"work_order": matrixOrder, "project_id": m.project.ID, "agent": "claude", "confirm": true, "request_id": strings.Repeat("c", 32)}); err == nil {
		t.Fatal("MCP start: started")
	}
	if n := len(m.sent()); n != 0 {
		t.Fatalf("%d creates were sent", n)
	}
	if n := m.outcomes(t); n != 0 {
		t.Fatalf("%d outcomes were saved", n)
	}
}

// A crew the connection may not choose is not applied, and the check says so
// for the stage it would have changed. A crew the machine cannot run is
// refused for a connection that may choose one.
func TestCheckpointDeniedCrewChoice(t *testing.T) {
	t.Parallel()
	m := newStartMatrix(t)
	m.starDefault(t)
	ctx := context.Background()
	check, err := m.srv.s.executeMCPFactory(ctx, m.write, "reet_check_work_order", map[string]any{"work_order": matrixOrder, "project_id": m.project.ID, "agent": "opencode"})
	if err != nil {
		t.Fatal(err)
	}
	marked := false
	for _, p := range check["plan"].([]map[string]any) {
		for _, st := range p["stages"].([]map[string]any) {
			marked = marked || st["changed"] == workOrderCrewNote
		}
	}
	if !marked || check["would_start"] != true {
		t.Fatalf("the check of a crew this connection may not choose: %v", check)
	}
	m.write.Connection.ChooseCrew = true
	order := strings.Replace(matrixOrder, "crew: heavy=opencode/deep/reviewer", "crew: heavy=codex/gpt-5.3-codex", 1)
	if _, err := m.srv.s.executeMCPFactory(ctx, m.write, "reet_start_outcome", map[string]any{"work_order": order, "project_id": m.project.ID, "agent": "opencode", "confirm": true, "request_id": strings.Repeat("d", 32)}); err == nil || !strings.Contains(err.Error(), "Nothing was started") {
		t.Fatalf("a crew the machine cannot run: %v", err)
	}
	if n := m.outcomes(t); n != 0 {
		t.Fatalf("%d outcomes were saved", n)
	}
}

// A folder with plugins that would run is never started past its warning: the
// machine refuses, each route says only the person can trust it, and no route
// asks for trust itself.
func TestCheckpointUntrustedFolder(t *testing.T) {
	t.Parallel()
	m := newStartMatrix(t)
	m.mu.Lock()
	m.reply = func(op terminalproto.Create) terminalproto.Body {
		if !op.Trust {
			return terminalproto.Result{Code: terminalproto.ACPTrustRequired, Detail: ".opencode/plugins"}
		}
		return terminalproto.SessionChanged{State: terminalproto.Running}
	}
	m.mu.Unlock()
	status, out, body := m.create(t, launchBody(m.agent.ID, strings.Repeat("a", 32), map[string]any{"tool": "opencode", "structured": true, "dir": matrixDir, "projectId": m.project.ID, "prompt": matrixPrompt}))
	if status != 409 || out["code"] != "acp_trust_required" {
		t.Fatalf("Start an agent: %d %s", status, body)
	}
	if _, err := startAsGafferAndWait(gaffer.WithToolCall(context.Background(), "c", "t"), m.srv.s, m.uid, map[string]any{"machine": m.agent.ID, "agent": "opencode", "where": "machine", "folder": matrixDir, "prompt": matrixPrompt}); err == nil || !strings.Contains(err.Error(), "Only the user can trust it") {
		t.Fatalf("Gaffer's tool: %v", err)
	}
	if _, err := m.srv.s.executeMCPFactory(context.Background(), m.write, "reet_start_outcome", map[string]any{"work_order": matrixOrder, "project_id": m.project.ID, "agent": "opencode", "confirm": true, "request_id": strings.Repeat("e", 32)}); err != nil {
		t.Fatalf("MCP start: %v", err)
	}
	// The outcome's first stage reaches the machine, which refuses it the same way.
	m.waitSent(t, 3)
	m.noWeakening(t)
}

// A project removed between the check and the start is refused on every route
// that names it, before anything is sent. A start already recorded before the
// removal answers the session it started: its reply was lost, not its work.
func TestCheckpointChangedProject(t *testing.T) {
	t.Parallel()
	m := newStartMatrix(t)
	recorded := launchBody(m.agent.ID, strings.Repeat("a", 32), map[string]any{"tool": "opencode", "structured": true, "dir": matrixDir, "projectId": m.project.ID, "prompt": matrixPrompt})
	status, first, body := m.create(t, recorded)
	if status != 200 {
		t.Fatalf("Start an agent: %d %s", status, body)
	}
	if _, err := m.srv.s.executeMCPFactory(context.Background(), m.write, "reet_check_work_order", map[string]any{"work_order": matrixOrder, "project_id": m.project.ID, "agent": "opencode"}); err != nil {
		t.Fatalf("MCP check before the change: %v", err)
	}
	if err := m.st.DeleteFolderProjectFor(m.uid, m.project.ID, 0); err != nil {
		t.Fatal(err)
	}
	if status, again, body := m.create(t, recorded); status != 200 || again["id"] != first["id"] {
		t.Fatalf("a resend of the recorded start: %d %s", status, body)
	}
	if status, _, body := m.create(t, launchBody(m.agent.ID, strings.Repeat("b", 32), map[string]any{"tool": "opencode", "structured": true, "dir": matrixDir, "projectId": m.project.ID, "prompt": matrixPrompt})); status != 404 {
		t.Fatalf("a new start in the removed project: %d %s", status, body)
	}
	if status, _, out := m.do(t, m.cookie, "POST", "/api/v2/gaffer/outcomes", m.matrixHTTPBody(strings.Repeat("c", 32))); status != 422 || !strings.Contains(out, "Choose a project") {
		t.Fatalf("New Factory outcome: %d %s", status, out)
	}
	if _, err := m.srv.s.executeMCPFactory(context.Background(), m.write, "reet_start_outcome", map[string]any{"work_order": matrixOrder, "project_id": m.project.ID, "agent": "opencode", "confirm": true, "request_id": strings.Repeat("d", 32)}); err == nil || !strings.Contains(err.Error(), "Nothing was started") {
		t.Fatalf("MCP start in a removed project: %v", err)
	}
	if n := len(m.sent()); n != 1 {
		t.Fatalf("%d creates were sent, want the first one only", n)
	}
	if n := m.outcomes(t); n != 0 {
		t.Fatalf("%d outcomes were saved", n)
	}
}

// A permission taken away before the start is refused: a connection without
// management access, and a Gaffer tool the person switched off.
func TestCheckpointExpiredPermission(t *testing.T) {
	t.Parallel()
	m := newStartMatrix(t)
	read := m.write
	read.Connection.Scope = "read"
	if _, err := m.srv.s.executeMCPFactory(context.Background(), read, "reet_start_outcome", map[string]any{"work_order": matrixOrder, "project_id": m.project.ID, "agent": "opencode", "confirm": true, "request_id": strings.Repeat("a", 32)}); err == nil || !strings.Contains(err.Error(), "management access") {
		t.Fatalf("MCP start without management access: %v", err)
	}
	if _, err := (gafferToolHost{s: m.srv.s}).CallGafferTool(context.Background(), m.uid, startAgentSessionTool, []byte(`{"machine":"`+m.agent.ID+`","agent":"opencode","prompt":"Hello"}`)); err == nil || !strings.Contains(err.Error(), "switched off") {
		t.Fatalf("Gaffer's tool, switched off: %v", err)
	}
	if n := len(m.sent()); n != 0 {
		t.Fatalf("%d creates were sent", n)
	}
	if n := m.outcomes(t); n != 0 {
		t.Fatalf("%d outcomes were saved", n)
	}
}

// A lost response, retried on every route with the same request: one launch
// each, and the retry answers it.
func TestCheckpointLostResponse(t *testing.T) {
	t.Parallel()
	m := newStartMatrix(t)
	ctx := context.Background()
	direct := launchBody(m.agent.ID, strings.Repeat("a", 32), map[string]any{"tool": "opencode", "structured": true, "dir": matrixDir, "projectId": m.project.ID, "prompt": matrixPrompt})
	turn := gaffer.WithToolCall(ctx, "c", "t")
	gafferArgs := map[string]any{"machine": m.agent.ID, "agent": "opencode", "where": "machine", "folder": matrixDir, "prompt": matrixPrompt}
	mcpArgs := map[string]any{"work_order": matrixOrder, "project_id": m.project.ID, "agent": "opencode", "confirm": true, "request_id": strings.Repeat("c", 32)}
	for try := range 2 {
		if status, _, body := m.create(t, direct); status != 200 {
			t.Fatalf("Start an agent, try %d: %d %s", try, status, body)
		}
		if _, err := startAsGafferAndWait(turn, m.srv.s, m.uid, gafferArgs); err != nil {
			t.Fatalf("Gaffer's tool, try %d: %v", try, err)
		}
		if status, _, out := m.do(t, m.cookie, "POST", "/api/v2/gaffer/outcomes", m.matrixHTTPBody(strings.Repeat("b", 32))); status != 201 {
			t.Fatalf("New Factory outcome, try %d: %d %s", try, status, out)
		}
		if _, err := m.srv.s.executeMCPFactory(ctx, m.write, "reet_start_outcome", mcpArgs); err != nil {
			t.Fatalf("MCP start, try %d: %v", try, err)
		}
	}
	if n := m.outcomes(t); n != 2 {
		t.Fatalf("%d outcomes, want one per route", n)
	}
	// Two sessions, and the first stage of each of the two outcomes.
	m.waitSent(t, 4)
	if n := len(m.sent()); n != 4 {
		t.Fatalf("%d creates, want 4", n)
	}
	m.noWeakening(t)
}
