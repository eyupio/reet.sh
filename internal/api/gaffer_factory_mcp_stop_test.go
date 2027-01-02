package api

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// runningStageSession stores a session that runs on the crew machine, as a stage's worker.
func runningStageSession(t *testing.T, m crewMachine, request string) string {
	t.Helper()
	caps, err := m.s.st.RemoteCapabilitiesFor(m.user.ID, m.agent)
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := m.s.st.ReserveTerminalCreateFor(m.user.ID, m.agent, request, caps.Generation, terminalproto.Create{
		Title: "Code stage", Tool: "opencode", Model: "mid", Dir: "/work/crew", Structured: true, Cols: 80, Rows: 24,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.s.st.ObserveTerminalStateFor(m.user.ID, m.agent, session.ID, caps.Generation, terminalproto.Running, nil); err != nil {
		t.Fatal(err)
	}
	return session.ID
}

// The page's "Stop the worker…" over MCP: it ends the running session of a
// pipeline nothing follows, only for a connection the person allowed, with
// confirm, and changes nothing else. A pipeline that is followed, not sure it
// started or already ended is refused, and the same request_id sent again
// after a lost answer reads that stop.
func TestFactoryMCPStopsTheWorkerOfAPipelineNothingFollows(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	ctx := context.Background()
	stages := func(session string) []store.GafferOutcomeStage {
		st := threeStages()
		st[0].SessionID = session
		return st
	}
	// Not followed, on YOLO: stopping starts and approves nothing, so YOLO does not refuse it.
	worker := runningStageSession(t, m, strings.Repeat("f", 32))
	o := stagePipeline(t, m, "s", stages(worker), "unfollowed", 0, func(o *store.GafferOutcome) {
		o.Sessions[0].SessionID, o.Yolo = worker, true
	})
	// Followed: its worker is not this tool's to stop.
	followed := runningStageSession(t, m, strings.Repeat("e", 32))
	f := stagePipeline(t, m, "t", stages(followed), "following", 0, func(o *store.GafferOutcome) { o.Sessions[0].SessionID = followed })

	stateOf := func(session string) terminalproto.SessionState {
		t.Helper()
		row, err := m.s.st.TerminalSessionFor(m.user.ID, session)
		if err != nil {
			t.Fatal(err)
		}
		return row.State
	}
	request := strings.Repeat("a", 32)
	args := func(id, rid string) map[string]any {
		return map[string]any{"outcome_id": id, "pipeline": "a", "request_id": rid, "confirm": true}
	}
	off, on := m.write, m.write
	if err := m.s.st.SetMCPEnabled(m.user.ID, true); err != nil {
		t.Fatal(err)
	}
	full, err := m.s.st.CreateMCPWithPermission(m.user.ID, "full", "write", "factory-full", time.Now().Add(time.Hour).UnixMilli(), "full")
	if err != nil {
		t.Fatal(err)
	}
	on.Connection = full
	if m.s.st.FullMCPChat(m.user.ID, full.ID, worker) {
		t.Fatal("Factory worker listed as standalone chat")
	}

	// The one-outcome read says the session still runs.
	read, err := m.s.executeMCPFactory(ctx, on, "reet_get_factory_outcome", map[string]any{"outcome_id": o.ID})
	if err != nil || pipelinesOf(t, read["outcome"])[0]["session_state"] != "running" {
		t.Fatalf("read: %v %v", read, err)
	}

	// The switch is off until the person turns it on.
	if _, err := m.s.executeMCPFactory(ctx, off, "reet_stop_pipeline_worker", args(o.ID, request)); err == nil || !strings.Contains(err.Error(), "May stop Factory workers") {
		t.Fatalf("switch off: %v", err)
	}
	// It needs confirm and a request_id.
	noConfirm := args(o.ID, request)
	delete(noConfirm, "confirm")
	if _, err := m.s.executeMCPFactory(ctx, on, "reet_stop_pipeline_worker", noConfirm); err == nil || !strings.Contains(err.Error(), "confirm=true") {
		t.Fatalf("no confirm: %v", err)
	}
	if _, err := m.s.executeMCPFactory(ctx, on, "reet_stop_pipeline_worker", args(o.ID, "not-hex")); err == nil || !strings.Contains(err.Error(), "request_id") {
		t.Fatalf("no request_id: %v", err)
	}
	// A followed pipeline is refused, here for the signed-in page, which needs no switch.
	browser := mcpAccess{User: m.user, Connection: store.MCPConnection{Name: "Browser WebMCP", Scope: "write", Kind: "browser"}}
	if _, err := m.s.executeMCPFactory(ctx, browser, "reet_stop_pipeline_worker", args(f.ID, strings.Repeat("b", 32))); err == nil || !strings.Contains(err.Error(), `not "Not followed"`) {
		t.Fatalf("a followed pipeline: %v", err)
	}
	// A launch reet is not sure started is checked first.
	unsure := stagePipeline(t, m, "u", stages(""), "unfollowed", 0, func(o *store.GafferOutcome) { o.Sessions[0].UnsureRequest = strings.Repeat("9", 32) })
	if _, err := m.s.executeMCPFactory(ctx, on, "reet_stop_pipeline_worker", args(unsure.ID, strings.Repeat("c", 32))); err == nil || !strings.Contains(err.Error(), "reet_check_pipeline_launch") {
		t.Fatalf("an uncertain launch: %v", err)
	}
	if stateOf(worker) != terminalproto.Running || stateOf(followed) != terminalproto.Running {
		t.Fatal("a refused stop ended a session")
	}

	out, err := m.s.executeMCPFactory(ctx, on, "reet_stop_pipeline_worker", args(o.ID, request))
	if err != nil || out["applied"] != true || out["terminal_state"] != string(terminalproto.EndRequested) {
		t.Fatalf("stop: %v %v", out, err)
	}
	if stateOf(worker) != terminalproto.EndRequested || stateOf(followed) != terminalproto.Running {
		t.Fatal("the stop did not end exactly that worker")
	}
	if now, err := m.s.st.GafferOutcomeFor(m.user.ID, o.ID); err != nil || now.Revision != o.Revision {
		t.Fatalf("the stop changed the outcome: %+v %v", now, err)
	}
	if op, err := m.s.st.TerminalOperationFor(m.user.ID, m.agent, "end", request); err != nil || op.SessionID != worker {
		t.Fatalf("the end was not asked under the request_id: %+v %v", op, err)
	}
	stops := func() int {
		events, _ := m.s.st.ListEventsFor(m.user.ID, 50, "")
		n := 0
		for _, e := range events {
			if e.Action == "mcp-factory-control" && strings.Contains(e.Detail, `"tool":"reet_stop_pipeline_worker"`) {
				n++
			}
		}
		return n
	}
	if stops() != 1 {
		t.Fatalf("Activity should name the stop once: %d", stops())
	}

	// The answer was lost: the same request_id reads that stop.
	again, err := m.s.executeMCPFactory(ctx, on, "reet_stop_pipeline_worker", args(o.ID, request))
	if err != nil || again["applied"] != false || again["session_id"] != worker || stops() != 1 {
		t.Fatalf("the same request again: %v %v, %d stops in Activity", again, err, stops())
	}
	// The same request_id for another worker is a different stop, and is refused.
	other := runningStageSession(t, m, strings.Repeat("7", 32))
	o2 := stagePipeline(t, m, "v", stages(other), "unfollowed", 0, func(o *store.GafferOutcome) { o.Sessions[0].SessionID = other })
	if _, err := m.s.executeMCPFactory(ctx, on, "reet_stop_pipeline_worker", args(o2.ID, request)); err == nil || !strings.Contains(err.Error(), "already used for another stop") {
		t.Fatalf("a request_id reused for another worker: %v", err)
	}
	if stateOf(other) != terminalproto.Running {
		t.Fatal("a reused request_id ended another worker")
	}
	// A new request finds a worker already stopping, and asks nothing.
	if _, err := m.s.executeMCPFactory(ctx, on, "reet_stop_pipeline_worker", args(o.ID, strings.Repeat("d", 32))); err == nil || !strings.Contains(err.Error(), "already ended") {
		t.Fatalf("a new request after the stop: %v", err)
	}
	if _, err := m.s.st.TerminalOperationFor(m.user.ID, m.agent, "end", strings.Repeat("d", 32)); err == nil {
		t.Fatal("a refused stop asked the machine")
	}
	if gafferToolOffered("reet_stop_pipeline_worker") {
		t.Fatal("Gaffer is offered the tool")
	}
}
