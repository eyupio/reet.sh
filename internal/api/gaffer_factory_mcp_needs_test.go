package api

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func pipelinesOf(t *testing.T, outcome any) []map[string]any {
	t.Helper()
	rows, ok := outcome.(map[string]any)["pipelines"].([]map[string]any)
	if !ok || len(rows) == 0 {
		t.Fatalf("no pipelines in %v", outcome)
	}
	return rows
}

// operatorGoal gives a session a goal that Gaffer has brought to the person,
// and returns the session and the conversation a pipeline names them by.
func operatorGoal(t *testing.T, s *server, uid int64, note string) (session, conversation string) {
	t.Helper()
	agent, caps := operatorMachine(t, s, uid, "goal-box")
	n := 0
	next := func() string { n++; return fmt.Sprintf("%032x", n) }
	row, created, err := s.st.ReserveTerminalCreateFor(uid, agent.ID, next(), caps.Generation, terminalproto.Create{Title: "Session", Tool: "opencode", Structured: true, Cols: 80, Rows: 24})
	if err != nil || !created {
		t.Fatal(created, err)
	}
	provider, err := s.st.SaveGafferProviderFor(uid, store.GafferProvider{ID: next(), Name: "operator", Kind: "openai", BaseURL: "http://127.0.0.1:1/v1", Model: "fake", Enabled: true, AllowSessions: true, AllowCode: true})
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.st.CreateGafferConversationFor(uid, store.GafferConversation{ID: next(), SessionID: row.ID, ProviderID: provider.ID})
	if err != nil {
		t.Fatal(err)
	}
	worker, err := s.st.SetWorkerGrantFor(uid, "gaffer", c.ID, 0, store.WorkerGrant{SessionID: row.ID, Enabled: true, ProviderID: provider.ID, ProviderRevision: provider.Revision, Model: provider.Model})
	if err != nil {
		t.Fatal(err)
	}
	grant, err := s.st.SetContextGrantFor(uid, "gaffer", c.ID, 0, store.ContextGrant{SessionID: row.ID, ContextFlags: store.ContextFlags{History: true, Text: true}, ProviderID: provider.ID, ProviderRevision: provider.Revision, Model: provider.Model})
	if err != nil {
		t.Fatal(err)
	}
	g, err := s.st.SaveGafferGoal(uid, 0, store.GafferGoal{ID: next(), ConversationID: c.ID, Text: "Outcome: ship it", MaxReviews: 12, ExpiresAt: time.Now().Add(time.Hour).UnixMilli(), ProviderID: provider.ID, ProviderRevision: provider.Revision, Model: provider.Model, ContextRevision: grant.Revision, WorkerRevision: worker.Revision})
	if err != nil {
		t.Fatal(err)
	}
	if g, err = s.st.GafferGoalFor(uid, c.ID); err != nil {
		t.Fatal(err)
	}
	if err = s.st.ObserveGafferGoal(g, "needs_user", note, 0); err != nil {
		t.Fatal(err)
	}
	return row.ID, c.ID
}

// A pipeline that still reads "following" says when it waits for the person,
// and why, in the list and in the outcome's own read.
func TestFactoryMCPListSaysWhichPipelinesNeedThePerson(t *testing.T) {
	t.Parallel()
	s, user, write := factoryMCPFixture(t)
	ctx := context.Background()
	session, conversation := operatorGoal(t, s, user.ID, "Which database should this use?")
	asked := factoryRecord(t, s, user.ID, "c", "following", func(p *store.GafferOutcomeSession) { p.SessionID, p.ConversationID = session, conversation })
	factoryRecord(t, s, user.ID, "d", "following", nil)
	factoryRecord(t, s, user.ID, "e", "ready_to_merge", nil)
	factoryRecord(t, s, user.ID, "f", "failed", func(p *store.GafferOutcomeSession) { p.Note = "The machine went offline." })
	out, err := s.executeMCPFactory(ctx, write, "reet_list_factory", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]map[string]any{}
	for _, item := range out["items"].([]any) {
		rows[item.(map[string]any)["id"].(string)[:1]] = item.(map[string]any)
	}
	if got := pipelinesOf(t, rows["c"])[0]; rows["c"]["needs_you"] != true || got["state"] != "following" || got["needs"] != "goal needs you: Which database should this use?" {
		t.Fatalf("a goal that needs the person: %v", rows["c"])
	}
	if _, has := pipelinesOf(t, rows["d"])[0]["needs"]; has || rows["d"]["needs_you"] != nil {
		t.Fatalf("a pipeline at work: %v", rows["d"])
	}
	if got := pipelinesOf(t, rows["e"])[0]; rows["e"]["needs_you"] != true || got["needs"] != "merge approval" {
		t.Fatalf("a merge that waits: %v", rows["e"])
	}
	if got := pipelinesOf(t, rows["f"])[0]; rows["f"]["needs_you"] != true || rows["f"]["progress"] != "waiting_for_you" || got["needs"] != "failed: The machine went offline." {
		t.Fatalf("a pipeline that failed: %v", rows["f"])
	}
	one, err := s.executeMCPFactory(ctx, write, "reet_get_factory_outcome", map[string]any{"outcome_id": asked.ID})
	if err != nil {
		t.Fatal(err)
	}
	if o := one["outcome"].(map[string]any); o["needs_you"] != true || pipelinesOf(t, o)[0]["needs"] != "goal needs you: Which database should this use?" {
		t.Fatalf("the outcome's own read: %v", o)
	}
}

// The stored state reads "settled" whatever the pipelines are doing; progress
// says where the outcome stands.
func TestFactoryMCPProgressTellsRunningFromFinished(t *testing.T) {
	t.Parallel()
	s, user, write := factoryMCPFixture(t)
	ctx := context.Background()
	want := map[string]string{"following": "working", "done": "finished", "unfollowed": "stopped", "failed": "waiting_for_you", "ready_to_merge": "waiting_for_you"}
	ids := map[string]string{}
	for i, state := range []string{"following", "done", "unfollowed", "failed", "ready_to_merge"} {
		ids[factoryRecord(t, s, user.ID, string("abcdef"[i]), state, nil).ID] = state
	}
	out, err := s.executeMCPFactory(ctx, write, "reet_list_factory", map[string]any{})
	if err != nil || len(out["items"].([]any)) != len(want) {
		t.Fatal(out, err)
	}
	for _, item := range out["items"].([]any) {
		row := item.(map[string]any)
		state := ids[row["id"].(string)]
		if row["state"] != "settled" || row["progress"] != want[state] {
			t.Errorf("a %s pipeline: state %v, progress %v, want %s", state, row["state"], row["progress"], want[state])
		}
		one, err := s.executeMCPFactory(ctx, write, "reet_get_factory_outcome", map[string]any{"outcome_id": row["id"]})
		if err != nil || one["outcome"].(map[string]any)["progress"] != want[state] {
			t.Errorf("the outcome's own read of a %s pipeline: %v %v", state, one, err)
		}
	}
}

// A handover is clipped in the outcome's read and whole when its stage is
// asked for, for a connection that may read handovers at all.
func TestFactoryMCPReadsOneStagesWholeHandover(t *testing.T) {
	t.Parallel()
	s, user, write := factoryMCPFixture(t)
	ctx := context.Background()
	note := strings.Repeat("Done and checked. ", 150) + "Open risk: the migration is not reversible."
	o := factoryRecord(t, s, user.ID, "c", "following", func(p *store.GafferOutcomeSession) {
		p.Stage = 1
		p.Stages = []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "done", Summary: note}, {Kind: "review", Tool: "opencode", State: "running"}}
	})
	args := map[string]any{"outcome_id": o.ID, "pipeline": "a"}
	out, err := s.executeMCPFactory(ctx, write, "reet_get_factory_outcome", args)
	if err != nil {
		t.Fatal(err)
	}
	clipped, _ := pipelinesOf(t, out["outcome"])[0]["stages"].([]map[string]any)[0]["handover"].(string)
	if len(clipped) > mcpHandoverBytes+3 || strings.Contains(clipped, "Open risk") {
		t.Fatalf("the default read is not clipped: %d bytes", len(clipped))
	}
	args["handover_stage"] = "code"
	out, err = s.executeMCPFactory(ctx, write, "reet_get_factory_outcome", args)
	if err != nil {
		t.Fatal(err)
	}
	notes, _ := out["handovers"].([]map[string]any)
	if len(notes) != 1 || notes[0]["text"] != note || out["truncated"] != nil || out["outcome"] != nil {
		t.Fatalf("the whole handover: %v", out)
	}
	read := mcpAccess{User: user, Connection: store.MCPConnection{ID: 3, Name: "reader", Scope: "read"}}
	if _, err := s.executeMCPFactory(ctx, read, "reet_get_factory_outcome", args); err == nil || !strings.Contains(err.Error(), "management scope") {
		t.Fatalf("a read-only connection: %v", err)
	}
	args["handover_stage"] = "merge"
	if _, err := s.executeMCPFactory(ctx, write, "reet_get_factory_outcome", args); err == nil || !strings.Contains(err.Error(), "Its stages are: code, review") {
		t.Fatalf("a stage the pipeline does not have: %v", err)
	}
	delete(args, "pipeline")
	if _, err := s.executeMCPFactory(ctx, write, "reet_get_factory_outcome", args); err == nil || !strings.Contains(err.Error(), "Pass pipeline") {
		t.Fatalf("no pipeline: %v", err)
	}
}

// A read says when it was made, and repeats the whole objective only when asked.
func TestFactoryMCPReadsCarryTheirTimeAndAClippedObjective(t *testing.T) {
	t.Parallel()
	s, user, write := factoryMCPFixture(t)
	ctx := context.Background()
	o := factoryRecord(t, s, user.ID, "c", "following", nil)
	long := strings.Repeat("Ship the export. ", 100)
	if _, err := s.st.UpdateGafferOutcomeFor(user.ID, o.ID, o.Revision, func(o *store.GafferOutcome) bool { o.Objective = long; return true }); err != nil {
		t.Fatal(err)
	}
	before := time.Now().UnixMilli()
	for _, tool := range []string{"reet_list_factory", "reet_get_factory_outcome"} {
		out, err := s.executeMCPFactory(ctx, write, tool, map[string]any{"outcome_id": o.ID})
		if at, _ := out["read_at"].(int64); err != nil || at < before || at > time.Now().UnixMilli() {
			t.Fatalf("%s: read_at %v %v", tool, out["read_at"], err)
		}
	}
	out, err := s.executeMCPFactory(ctx, write, "reet_get_factory_outcome", map[string]any{"outcome_id": o.ID})
	if got, _ := out["outcome"].(map[string]any)["objective"].(string); err != nil || len(got) > mcpObjectiveBytes+3 {
		t.Fatalf("the objective is not clipped: %d bytes %v", len(got), err)
	}
	out, err = s.executeMCPFactory(ctx, write, "reet_get_factory_outcome", map[string]any{"outcome_id": o.ID, "full_objective": true})
	if err != nil || out["outcome"].(map[string]any)["objective"] != long {
		t.Fatalf("the whole objective: %v", err)
	}
}

// A stage done again shows what its earlier attempts used with the new one's.
func TestFactoryMCPStageTokensIncludeEarlierAttempts(t *testing.T) {
	t.Parallel()
	s, user, write := factoryMCPFixture(t)
	rec := factoryRecord(t, s, user.ID, "g", "following", func(p *store.GafferOutcomeSession) {
		p.Stages = []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "running", AgentInputTokens: 300, AgentOutputTokens: 50, AgentCachedTokens: 5, EarlierInputTokens: 1000, EarlierOutputTokens: 200, EarlierCachedTokens: 40, AgentUsageReported: true}}
		p.Stage = 0
	})
	one, err := s.executeMCPFactory(context.Background(), write, "reet_get_factory_outcome", map[string]any{"outcome_id": rec.ID})
	if err != nil {
		t.Fatal(err)
	}
	stage := pipelinesOf(t, one["outcome"])[0]["stages"].([]map[string]any)[0]
	if stage["agent_tokens"] != int64(1550) || stage["agent_cached_tokens"] != int64(45) {
		t.Fatalf("stage view: %v", stage)
	}
}
