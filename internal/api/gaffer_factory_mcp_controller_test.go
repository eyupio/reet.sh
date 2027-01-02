package api

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func startWithControl(t *testing.T, switchOn bool, extra map[string]any) (*server, int64, mcpAccess, map[string]any, error) {
	t.Helper()
	s, user, write, project, _ := factoryMCPPathways(t)
	write.Connection.ControlFactory = switchOn
	args := pathwayStartArgs(project, "", nil)
	delete(args, "pathway")
	args["control"] = true
	for k, v := range extra {
		args[k] = v
	}
	out, err := s.executeMCPFactory(context.Background(), write, "reet_start_outcome", args)
	return s, user.ID, write, out, err
}

func TestStartWithControlNeedsTheSwitch(t *testing.T) {
	t.Parallel()
	s, uid, _, _, err := startWithControl(t, false, nil)
	if err == nil || !strings.Contains(err.Error(), "May control Factory outcomes") {
		t.Fatalf("start without the switch: %v", err)
	}
	if rows, _ := s.st.GafferOutcomesFor(uid); len(rows) != 0 {
		t.Fatalf("%d outcomes started", len(rows))
	}
}

func TestStartWithControlRecordsTheController(t *testing.T) {
	t.Parallel()
	s, uid, write, out, err := startWithControl(t, true, nil)
	if err != nil || out["applied"] != true {
		t.Fatalf("start: %v %v", out, err)
	}
	rows, _ := s.st.GafferOutcomesFor(uid)
	if len(rows) != 1 || rows[0].ControllerID != 2 || rows[0].Automation {
		t.Fatalf("stored outcome: %+v", rows)
	}
	got, err := s.executeMCPFactory(context.Background(), write, "reet_get_factory_outcome", map[string]any{"outcome_id": rows[0].ID})
	if err != nil || got["outcome"].(map[string]any)["decisions_by"] != "agent" {
		t.Fatalf("read: %v %v", got, err)
	}
}

func TestStartWithControlRefusesReportsByItself(t *testing.T) {
	t.Parallel()
	s, uid, _, _, err := startWithControl(t, true, map[string]any{"reports_by_itself": true})
	if err == nil {
		t.Fatal("started with both")
	}
	if rows, _ := s.st.GafferOutcomesFor(uid); len(rows) != 0 {
		t.Fatalf("%d outcomes started", len(rows))
	}
}

// controlledRecord is an outcome whose pipeline follows its code stage,
// controlled by a write connection of its own, with that connection's access.
func controlledRecord(t *testing.T) (*server, int64, mcpAccess, store.GafferOutcome) {
	t.Helper()
	s, user, write := factoryMCPFixture(t)
	conn, err := s.st.CreateMCPConnection(user.ID, "Night agent", "write", "controller-hash", time.Now().Add(time.Hour).UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	if err = s.st.SetMCPFactoryAccess(user.ID, store.FactoryAccess{ControlFactory: true}); err != nil {
		t.Fatal(err)
	}
	conn, _ = s.st.MCPConnectionFor(user.ID, conn.ID)
	write.Connection = conn
	o := factoryRecord(t, s, user.ID, "c", "following", func(p *store.GafferOutcomeSession) {
		p.ConversationID, p.ControllerWait, p.ControllerNote = strings.Repeat("6", 32), 1000, "Night agent is up: the working agent has stopped with new progress."
		p.Stages = []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "running"}, {Kind: "merge", Tool: "opencode", State: "pending"}}
	})
	o, err = s.st.UpdateGafferOutcomeFor(user.ID, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
		o.ControllerID = conn.ID
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	return s, user.ID, write, o
}

// Any call on its outcome from the controlling connection marks it seen; a
// call from another connection does not.
func TestControllerReadMarksSeen(t *testing.T) {
	t.Parallel()
	s, uid, write, o := controlledRecord(t)
	other := write
	other.Connection = store.MCPConnection{ID: write.Connection.ID + 100, Name: "other", Scope: "write"}
	read := map[string]any{"outcome_id": o.ID}
	if _, err := s.executeMCPFactory(context.Background(), other, "reet_get_factory_outcome", read); err != nil {
		t.Fatal(err)
	}
	if now, _ := s.st.GafferOutcomeFor(uid, o.ID); now.ControllerSeenAt != 0 {
		t.Fatalf("another connection's read marked it seen: %d", now.ControllerSeenAt)
	}
	if _, err := s.executeMCPFactory(context.Background(), write, "reet_get_factory_outcome", read); err != nil {
		t.Fatal(err)
	}
	if now, _ := s.st.GafferOutcomeFor(uid, o.ID); now.ControllerSeenAt == 0 {
		t.Fatal("the controller's read did not mark it seen")
	}
}

func moveOnArgs(o store.GafferOutcome) map[string]any {
	return map[string]any{"outcome_id": o.ID, "pipeline": "a", "stage": "code", "confirm": true, "summary": "Tests pass; PR next."}
}

// The controller's move-on gives the next stage its own handover, and the
// pipeline no longer waits on it.
func TestControllerMoveOnSummaryIsTheHandover(t *testing.T) {
	t.Parallel()
	s, uid, write, o := controlledRecord(t)
	if _, err := s.executeMCPFactory(context.Background(), write, "reet_move_pipeline_on", moveOnArgs(o)); err != nil {
		t.Fatal(err)
	}
	now, _ := s.st.GafferOutcomeFor(uid, o.ID)
	piece := now.Sessions[0]
	if done := piece.Stages[0]; done.State != "done" || done.ClosedBy != "controller" || done.Summary != "Night agent, controlling this outcome, moved it on. Its handover: Tests pass; PR next." {
		t.Fatalf("closed stage: %+v", done)
	}
	if piece.ControllerWait != 0 || piece.ControllerNote != "" || now.ControllerSeenAt == 0 {
		t.Fatalf("still waits on the controller: %+v seen=%d", piece, now.ControllerSeenAt)
	}
}

// Another connection moving a controlled outcome on is the person's move: its
// summary is not a controller's handover, and the controller was not seen.
// The pipeline has left the stage, so it no longer waits on the controller.
func TestOtherConnectionMoveOnIsThePersons(t *testing.T) {
	t.Parallel()
	s, uid, write, o := controlledRecord(t)
	other := write
	other.Connection = store.MCPConnection{ID: write.Connection.ID + 100, Name: "other", Scope: "write"}
	if _, err := s.executeMCPFactory(context.Background(), other, "reet_move_pipeline_on", moveOnArgs(o)); err != nil {
		t.Fatal(err)
	}
	now, _ := s.st.GafferOutcomeFor(uid, o.ID)
	if done := now.Sessions[0].Stages[0]; done.ClosedBy != "person" || !strings.HasPrefix(done.Summary, "The person moved this pipeline on") || strings.Contains(done.Summary, "Tests pass") {
		t.Fatalf("closed stage: %+v", done)
	}
	if now.ControllerSeenAt != 0 || now.Sessions[0].ControllerWait != 0 || now.Sessions[0].ControllerNote != "" {
		t.Fatalf("another connection counted as the controller: %+v", now)
	}
}

// A read names the controller, when it last acted and what waits on it, and
// the list says what waits on it too.
func TestReadShowsTheController(t *testing.T) {
	t.Parallel()
	s, _, write, o := controlledRecord(t)
	got, err := s.executeMCPFactory(context.Background(), write, "reet_get_factory_outcome", map[string]any{"outcome_id": o.ID})
	if err != nil {
		t.Fatal(err)
	}
	out := got["outcome"].(map[string]any)
	controller, _ := out["controller"].(map[string]any)
	if out["decisions_by"] != "agent" || controller["name"] != "Night agent" || controller["last_acted_at"].(int64) == 0 {
		t.Fatalf("read: %v", out)
	}
	want := "Night agent is up: the working agent has stopped with new progress."
	if pipe := out["pipelines"].([]map[string]any)[0]; pipe["needs_controller"] != want {
		t.Fatalf("pipeline: %v", pipe)
	}
	list, err := s.executeMCPFactory(context.Background(), write, "reet_list_factory", map[string]any{})
	if raw, _ := json.Marshal(list); err != nil || !strings.Contains(string(raw), `"needs_controller":"`+want+`"`) {
		t.Fatalf("list: %s %v", raw, err)
	}
}

// An outcome the person stopped stays stopped when its controller moves a
// pipeline on: nothing more starts on the controller's word.
func TestControllerMoveOnLeavesAStoppedOutcomeStopped(t *testing.T) {
	t.Parallel()
	s, uid, write, o := controlledRecord(t)
	// The page's Stop: nothing more starts, and the pipeline already running keeps following.
	writeOutcome(t, s.st, uid, o.ID, func(now store.GafferOutcome) (err error) {
		o, err = s.st.UpdateGafferOutcomeFor(uid, now.ID, now.Revision, func(o *store.GafferOutcome) bool { o.State = "starting"; return true })
		if err != nil {
			return err
		}
		_, err = s.gafferProviders.StopOutcome(uid, o.ID, o.Revision)
		return err
	})
	if now, _ := s.st.GafferOutcomeFor(uid, o.ID); now.State != "stopped" || now.Sessions[0].State != "following" {
		t.Fatalf("after stop: %s %s", now.State, now.Sessions[0].State)
	}
	if _, err := s.executeMCPFactory(context.Background(), write, "reet_move_pipeline_on", moveOnArgs(o)); err != nil {
		t.Fatal(err)
	}
	now, _ := s.st.GafferOutcomeFor(uid, o.ID)
	if now.State != "stopped" || now.Sessions[0].Stages[1].State != "pending" {
		t.Fatalf("the controller revived it: %s %+v", now.State, now.Sessions[0].Stages[1])
	}
}

// The controller reading again soon after does not move the revision the
// person's page acts on.
func TestControllerReadsDoNotChurnTheRevision(t *testing.T) {
	t.Parallel()
	s, uid, write, o := controlledRecord(t)
	read := map[string]any{"outcome_id": o.ID}
	if _, err := s.executeMCPFactory(context.Background(), write, "reet_get_factory_outcome", read); err != nil {
		t.Fatal(err)
	}
	first, _ := s.st.GafferOutcomeFor(uid, o.ID)
	if _, err := s.executeMCPFactory(context.Background(), write, "reet_get_factory_outcome", read); err != nil {
		t.Fatal(err)
	}
	if second, _ := s.st.GafferOutcomeFor(uid, o.ID); second.Revision != first.Revision || second.UpdatedAt != first.UpdatedAt {
		t.Fatalf("revision %d -> %d", first.Revision, second.Revision)
	}
}

// Gaffer does not review a stage its controller decides, so the stage in hand
// has no handover yet: its read gives the controller the agent's latest reply
// to judge instead.
func TestControllerHandoverReadGivesTheAgentsReply(t *testing.T) {
	t.Parallel()
	s, uid, write, o := controlledRecord(t)
	// Store the live session before attaching it to the pipeline. The
	// supervisor stops following missing sessions and clears the controller
	// wait, which could erase this fixture's wait while the test was running.
	machine, _, err := s.st.EnrollSyncAgent(uid, "handover-machine", "test")
	if err != nil {
		t.Fatal(err)
	}
	caps, err := s.st.BeginRemoteConnectionFor(uid, machine.ID, strings.Repeat("7", 32), launchCaps("opencode"))
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := s.st.ReserveTerminalCreateFor(uid, machine.ID, strings.Repeat("9", 32), caps.Generation, terminalproto.Create{
		Title: "Code stage", Tool: "opencode", Dir: "/work", Structured: true, Cols: 80, Rows: 24,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.st.ObserveTerminalStateFor(uid, machine.ID, session.ID, caps.Generation, terminalproto.Running, nil); err != nil {
		t.Fatal(err)
	}
	for i, event := range []string{`{"kind":"user","text":"Do it."}`, `{"kind":"agent","messageId":"m1","text":"Tests pass; "}`, `{"kind":"agent","messageId":"m1","text":"PR is open."}`} {
		if err = s.st.AppendTerminalChatEventFor(uid, session.ID, int64(i+1), time.Now().UnixMilli(), []byte(event)); err != nil {
			t.Fatal(err)
		}
	}
	o, err = s.st.UpdateGafferOutcomeFor(uid, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
		o.Sessions[0].SessionID = session.ID
		o.Sessions[0].Stages[0].SessionID = session.ID
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	read := map[string]any{"outcome_id": o.ID, "pipeline": "a", "handover_stage": "code"}
	got, err := s.executeMCPFactory(context.Background(), write, "reet_get_factory_outcome", read)
	if reply, _ := got["agent_reply"].(map[string]any); err != nil || reply["text"] != "Tests pass; PR is open." {
		t.Fatalf("read: %v %v", got, err)
	}
	// A stage that does not wait on the controller is Gaffer's to review: no reply is given.
	o, _ = s.st.GafferOutcomeFor(uid, o.ID)
	if _, err = s.st.UpdateGafferOutcomeFor(uid, o.ID, o.Revision, func(o *store.GafferOutcome) bool { o.Sessions[0].ControllerNote = ""; return true }); err != nil {
		t.Fatal(err)
	}
	if got, err = s.executeMCPFactory(context.Background(), write, "reet_get_factory_outcome", read); err != nil || got["agent_reply"] != nil {
		t.Fatalf("uncontrolled read: %v %v", got, err)
	}
}

func TestControllerSkillDelegatesToMixedCrew(t *testing.T) {
	t.Parallel()
	doc, err := builtinSkills.ReadFile("builtin_skills/factory-controller/delegation.md")
	if err != nil {
		t.Fatal(err)
	}
	_, block, ok := strings.Cut(string(doc), "```markdown\n")
	order, _, closed := strings.Cut(block, "```")
	if !ok || !closed {
		t.Fatal("missing delegation example")
	}
	m := newCrewMachine(t)
	listOpenCodeModels(t, m)
	access := m.write
	access.Connection.ControlFactory = true
	ctx := context.Background()
	args := map[string]any{"work_order": order, "project_id": m.project, "agent": "opencode", "control": true}
	check, err := m.s.executeMCPFactory(ctx, access, "reet_check_work_order", args)
	if err != nil || check["would_start"] != true {
		t.Fatalf("check: %v %v", check, err)
	}
	args = mcpOrderArgs(m.project, order)
	args["control"] = true
	if _, err := m.s.executeMCPFactory(ctx, access, "reet_start_outcome", args); err != nil {
		t.Fatal(err)
	}
	read, err := m.s.executeMCPFactory(ctx, access, "reet_get_factory_outcome", map[string]any{"outcome_id": crewOutcomes(t, m)[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	outcome := read["outcome"].(map[string]any)
	stages := outcome["pipelines"].([]map[string]any)[0]["stages"].([]map[string]any)
	sameWho(t, check["plan"].([]map[string]any)[0]["stages"].([]map[string]any), stages)
	if outcome["decisions_by"] != "agent" || len(stages) != 3 || stages[2]["kind"] != "verify" ||
		stages[0]["kind"] != "code" || stages[0]["agent"] != "claude" || stages[0]["model"] != "model-02" || stages[0]["effort"] != "high" ||
		stages[1]["kind"] != "test" || stages[1]["agent"] != "opencode" || stages[1]["model"] != "listed" {
		t.Fatalf("controller %v, stages %v", outcome["decisions_by"], stages)
	}
}
