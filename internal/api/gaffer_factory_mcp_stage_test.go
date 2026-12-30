package api

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// stagePipeline saves an outcome on the crew machine whose one pipeline, "a",
// has these stages and is at stage at, with the updated_at a client reads as 5000.
func stagePipeline(t *testing.T, m crewMachine, id string, stages []store.GafferOutcomeStage, state string, at int, change func(*store.GafferOutcome)) store.GafferOutcome {
	t.Helper()
	o, err := m.s.st.CreateGafferOutcomeFor(m.user.ID, store.GafferOutcome{ID: strings.Repeat(id, 32), Objective: "Ship it.", AgentID: m.agent, ProjectID: m.project, ProjectName: "crew", Tool: "opencode",
		Sessions: []store.GafferOutcomeSession{{Key: "a", Title: "Part", Prompt: "Do it.", RequestID: strings.Repeat("8", 32), Stages: stages}}})
	if err != nil {
		t.Fatal(err)
	}
	o, err = m.s.st.UpdateGafferOutcomeFor(m.user.ID, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
		row := &o.Sessions[0]
		o.State, row.State, row.Stage, row.UpdatedAt = "following", state, at, 5000
		for i := range row.Stages {
			switch {
			case i < at:
				row.Stages[i].State = "done"
			case i == at && state == "following":
				row.Stages[i].State = "running"
			default:
				row.Stages[i].State = "pending"
			}
		}
		if change != nil {
			change(o)
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// threeStages is code in hand with a running session, then test and pr to come.
func threeStages() []store.GafferOutcomeStage {
	return []store.GafferOutcomeStage{
		{Kind: "code", Tool: "opencode", Model: "mid", SessionID: strings.Repeat("d", 48), ConversationID: "conv", RequestID: strings.Repeat("1", 32)},
		{Kind: "test", Tool: "opencode", Model: "mid", Effort: "low", RequestID: strings.Repeat("2", 32), Tier: "standard", FromCrew: true},
		{Kind: "pr", Tool: "opencode", RequestID: strings.Repeat("3", 32)},
	}
}

func stageArgs(o store.GafferOutcome, stage string, with map[string]any) map[string]any {
	args := map[string]any{"outcome_id": o.ID, "pipeline": "a", "stage": stage, "agent": "claude", "seen_updated_at": float64(5000), "confirm": true}
	for k, v := range with {
		args[k] = v
	}
	return args
}

func unchanged(t *testing.T, m crewMachine, before store.GafferOutcome, what string) {
	t.Helper()
	if now, err := m.s.st.GafferOutcomeFor(m.user.ID, before.ID); err != nil || now.Revision != before.Revision {
		t.Fatalf("%s changed the record: %v", what, err)
	}
}

// Changing a stage over MCP is the crew choice again, after the start, so only
// a connection the person allowed to choose the crew may do it. Gaffer's own
// tools have no such switch to be told about.
func TestMCPSetPipelineStageNeedsThePermissionToChooseTheCrew(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	o := stagePipeline(t, m, "a", threeStages(), "following", 0, nil)
	_, err := m.s.executeMCPFactory(context.Background(), m.off, "reet_set_pipeline_stage", stageArgs(o, "test", nil))
	if err == nil || !strings.Contains(err.Error(), "may not choose the crew") || !strings.Contains(err.Error(), "Account → MCP access") || !strings.Contains(err.Error(), "Nothing was changed.") {
		t.Fatalf("without the switch: %v", err)
	}
	unchanged(t, m, o, "a refused change")
	gaffer := mcpAccess{User: m.user, Connection: store.MCPConnection{Name: "Gaffer", Scope: "write", Kind: "gaffer"}}
	if _, err = m.s.executeMCPFactory(context.Background(), gaffer, "reet_set_pipeline_stage", stageArgs(o, "test", nil)); err == nil || !strings.Contains(err.Error(), "may not choose the crew") || strings.Contains(err.Error(), "MCP access") {
		t.Fatalf("for Gaffer: %v", err)
	}
	unchanged(t, m, o, "Gaffer's refused change")
}

// The change is of the pipeline as it was read, so a call made twice, or on a
// read that has gone stale, changes nothing.
func TestMCPSetPipelineStageIsOfThePipelineAsItWasRead(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	o := stagePipeline(t, m, "b", threeStages(), "following", 0, nil)
	for name, seen := range map[string]any{"no read": nil, "an older read": float64(4000)} {
		args := stageArgs(o, "test", nil)
		delete(args, "seen_updated_at")
		if seen != nil {
			args["seen_updated_at"] = seen
		}
		if _, err := m.s.executeMCPFactory(context.Background(), m.write, "reet_set_pipeline_stage", args); err == nil || !strings.Contains(err.Error(), "changed since it was read") || !strings.Contains(err.Error(), "Nothing was changed") {
			t.Fatalf("%s: %v", name, err)
		}
		unchanged(t, m, o, name)
	}
	// Once applied, the same call is of a pipeline that has moved on.
	if _, err := m.s.executeMCPFactory(context.Background(), m.write, "reet_set_pipeline_stage", stageArgs(o, "test", nil)); err != nil {
		t.Fatal(err)
	}
	if _, err := m.s.executeMCPFactory(context.Background(), m.write, "reet_set_pipeline_stage", stageArgs(o, "test", map[string]any{"agent": "codex"})); err == nil || !strings.Contains(err.Error(), "changed since it was read") {
		t.Fatalf("the same read again: %v", err)
	}
	// And nothing changes without the user's say-so.
	if _, err := m.s.executeMCPFactory(context.Background(), m.write, "reet_set_pipeline_stage", stageArgs(o, "test", map[string]any{"confirm": false})); err == nil || !strings.Contains(err.Error(), "confirm=true") {
		t.Fatalf("without confirm: %v", err)
	}
}

// The agent, model and effort are checked against what the outcome's project
// machine can take, as a work order's crew is, and nothing is changed if it cannot.
func TestMCPSetPipelineStageIsRefusedWhenTheMachineCannotTakeIt(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	listOpenCodeModels(t, m)
	m.s.gafferProviders.SetSessionStarter(machinesAway{outcomeStarter{m.s}, ""})
	o := stagePipeline(t, m, "c", threeStages(), "following", 0, nil)
	for name, c := range map[string]struct {
		with map[string]any
		said string
	}{
		"an agent it cannot run":      {map[string]any{"agent": "cline"}, "is not an agent this project's machine can run"},
		"a model it does not list":    {map[string]any{"agent": "opencode", "model": "no-such-model"}, "is not in the machine's list for OpenCode"},
		"an effort it does not offer": {map[string]any{"model": "model-03", "effort": "max"}, "does not offer max effort"},
	} {
		_, err := m.s.executeMCPFactory(context.Background(), m.write, "reet_set_pipeline_stage", stageArgs(o, "test", c.with))
		if err == nil || !strings.Contains(err.Error(), c.said) || !strings.Contains(err.Error(), "reet_list_crew_options lists what this machine can run. Nothing was changed.") {
			t.Fatalf("%s: %v", name, err)
		}
		if strings.Contains(err.Error(), "tier") {
			t.Fatalf("%s: a stage is not a tier: %v", name, err)
		}
		unchanged(t, m, o, name)
	}
}

// A stage that has not started takes the agent, model and effort and nothing
// else changes: not the other stages, not the pipeline's place, not the saved
// crew. The answer is the outcome in short and the stage as a read shows it.
func TestMCPSetPipelineStageChangesAPendingStageAndNothingElse(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	o := stagePipeline(t, m, "d", threeStages(), "following", 0, nil)
	crew, _ := m.s.st.GafferCrewFor(m.user.ID)
	out, err := m.s.executeMCPFactory(context.Background(), m.write, "reet_set_pipeline_stage", stageArgs(o, "test", map[string]any{"model": "model-03", "effort": "high"}))
	if err != nil || out["applied"] != true {
		t.Fatalf("change: %v %v", out, err)
	}
	stage := out["stage"].(map[string]any)
	if stage["name"] != "test" || stage["agent"] != "claude" || stage["model"] != "model-03" || stage["effort"] != "high" || stage["state"] != "pending" || stage["effort_not_offered"] != nil {
		t.Fatalf("the stage in the answer: %v", stage)
	}
	if row := out["outcome"].(map[string]any); row["id"] != o.ID || row["pipelines"] == nil {
		t.Fatalf("the outcome in the answer: %v", row)
	}
	now, err := m.s.st.GafferOutcomeFor(m.user.ID, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	got, before := now.Sessions[0], o.Sessions[0]
	if st := got.Stages[1]; st.Tool != "claude" || st.Model != "model-03" || st.Effort != "high" || st.EffortNotOffered != "" || st.FromCrew || st.RequestID != before.Stages[1].RequestID || st.State != "pending" {
		t.Fatalf("the changed stage: %+v", st)
	}
	if !reflect.DeepEqual(got.Stages[0], before.Stages[0]) || !reflect.DeepEqual(got.Stages[2], before.Stages[2]) {
		t.Fatalf("another stage changed: %+v", got.Stages)
	}
	if got.State != before.State || got.Stage != before.Stage || got.SessionID != before.SessionID || now.Tool != o.Tool || now.Model != o.Model {
		t.Fatalf("the pipeline or outcome changed: %+v", now)
	}
	if after, _ := m.s.st.GafferCrewFor(m.user.ID); !reflect.DeepEqual(crew, after) {
		t.Fatalf("the saved crew changed: %+v", after)
	}
	// Activity names the tool, the connection and what the stage was given.
	events, _ := m.s.st.ListEventsFor(m.user.ID, 20, "")
	found := false
	for _, e := range events {
		found = found || e.Action == "mcp-factory-control" && strings.Contains(e.Detail, `"tool":"reet_set_pipeline_stage"`) && strings.Contains(e.Detail, `"connection":"manager"`) && strings.Contains(e.Detail, `"stage":"test"`) && strings.Contains(e.Detail, `"agent":"claude"`)
	}
	if !found {
		t.Fatalf("no Activity event names the change: %+v", events)
	}
}

// The stage in hand takes the change for its next start: the session that is
// running, its conversation and its place are left alone.
func TestMCPSetPipelineStageInHandTakesItForTheNextStartOnly(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	// Store a running session before the pipeline points at it. Otherwise the
	// outcome supervisor can legitimately stop following the missing session.
	caps, err := m.s.st.RemoteCapabilitiesFor(m.user.ID, m.agent)
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := m.s.st.ReserveTerminalCreateFor(m.user.ID, m.agent, strings.Repeat("f", 32), caps.Generation, terminalproto.Create{
		Title: "Code stage", Tool: "opencode", Model: "mid", Dir: "/work/crew", Structured: true, Cols: 80, Rows: 24,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.s.st.ObserveTerminalStateFor(m.user.ID, m.agent, session.ID, caps.Generation, terminalproto.Running, nil); err != nil {
		t.Fatal(err)
	}
	stages := threeStages()
	stages[0].SessionID = session.ID
	o := stagePipeline(t, m, "e", stages, "following", 0, func(o *store.GafferOutcome) {
		o.Sessions[0].SessionID = session.ID
	})
	out, err := m.s.executeMCPFactory(context.Background(), m.write, "reet_set_pipeline_stage", stageArgs(o, "code", map[string]any{"agent": "codex", "effort": "high"}))
	if err != nil || out["applied"] != true || !strings.Contains(out["note"].(string), "next starts") {
		t.Fatalf("change: %v %v", out, err)
	}
	now, _ := m.s.st.GafferOutcomeFor(m.user.ID, o.ID)
	got, before := now.Sessions[0].Stages[0], o.Sessions[0].Stages[0]
	if got.Tool != "codex" || got.Effort != "high" || got.Model != "" {
		t.Fatalf("the worker: %+v", got)
	}
	if got.State != "running" || got.SessionID != before.SessionID || got.ConversationID != before.ConversationID || got.RequestID != before.RequestID || now.Sessions[0].SessionID != o.Sessions[0].SessionID || now.Sessions[0].Stage != 0 {
		t.Fatalf("the running session was touched: %+v", got)
	}
}

// An effort the machine does not list for an agent is kept as asked: the stage
// starts on it, and the launch drops it then if the agent still does not offer
// it, as on the Factory page.
func TestMCPSetPipelineStageKeepsAnEffortTheMachineDoesNotList(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	o := stagePipeline(t, m, "f", threeStages(), "following", 0, nil)
	out, err := m.s.executeMCPFactory(context.Background(), m.write, "reet_set_pipeline_stage", stageArgs(o, "pr", map[string]any{"agent": "opencode", "effort": "high"}))
	if err != nil || out["applied"] != true {
		t.Fatalf("change: %v %v", out, err)
	}
	stage := out["stage"].(map[string]any)
	if stage["agent"] != "opencode" || stage["effort"] != "high" || stage["effort_not_offered"] != nil {
		t.Fatalf("stage %v, note %v", stage, out["note"])
	}
	if now, _ := m.s.st.GafferOutcomeFor(m.user.ID, o.ID); now.Sessions[0].Stages[2].Effort != "high" || now.Sessions[0].Stages[2].EffortNotOffered != "" {
		t.Fatalf("the record: %+v", now.Sessions[0].Stages[2])
	}
}

// What the Factory page refuses, a client is refused in a sentence it can read,
// and nothing is changed.
func TestMCPSetPipelineStageRefusesWhatTheFactoryPageRefuses(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	n := 0
	for name, c := range map[string]struct {
		state  string
		at     int
		stage  string
		change func(*store.GafferOutcome)
		said   string
	}{
		"a stage that is done":       {"following", 1, "code", nil, "A stage that is done cannot be changed."},
		"a stage it does not have":   {"following", 0, "design", nil, "That pipeline has no “design” stage. Its stages are: code, test, pr."},
		"a pipeline on YOLO":         {"following", 0, "test", func(o *store.GafferOutcome) { o.Yolo = true }, "runs on YOLO"},
		"a pathway's stage":          {"following", 0, "test", func(o *store.GafferOutcome) { o.Sessions[0].PathwayID = "careful" }, "come from a pathway"},
		"an archived outcome":        {"done", 2, "pr", func(o *store.GafferOutcome) { o.ArchivedAt = 1 }, "archived"},
		"a pipeline that is done":    {"done", 2, "pr", nil, "is done"},
		"a stage with no name given": {"following", 0, "", nil, "Pass stage"},
	} {
		n++
		o := stagePipeline(t, m, fmt.Sprintf("%x", n), threeStages(), c.state, c.at, c.change)
		_, err := m.s.executeMCPFactory(context.Background(), m.write, "reet_set_pipeline_stage", stageArgs(o, c.stage, nil))
		if err == nil || !strings.Contains(err.Error(), c.said) || !strings.Contains(err.Error(), "Nothing was changed.") {
			t.Fatalf("%s: %v", name, err)
		}
		unchanged(t, m, o, name)
	}
}

// The parts of a split stage share its name, so one is changed by naming its part,
// and only that part changes: this is how a controller replaces a part's model that
// would not start.
func TestMCPSetPipelineStageChangesOnePartOfASplitStage(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	stages := []store.GafferOutcomeStage{
		{Kind: "code", Tool: "opencode", Model: "mid", Part: "First", RequestID: strings.Repeat("1", 32)},
		{Kind: "code", Tool: "opencode", Model: "mid", Part: "Second", RequestID: strings.Repeat("2", 32)},
	}
	o := stagePipeline(t, m, "b", stages, "following", 0, nil)
	_, err := m.s.executeMCPFactory(context.Background(), m.write, "reet_set_pipeline_stage", stageArgs(o, "code", nil))
	if err == nil || !strings.Contains(err.Error(), "Pass part, one of: First, Second") {
		t.Fatalf("no part named: %v", err)
	}
	unchanged(t, m, o, "a split stage with no part")
	if _, err = m.s.executeMCPFactory(context.Background(), m.write, "reet_set_pipeline_stage", stageArgs(o, "code", map[string]any{"part": "Second"})); err != nil {
		t.Fatal(err)
	}
	got, _ := m.s.st.GafferOutcomeFor(m.user.ID, o.ID)
	if got.Sessions[0].Stages[0].Tool != "opencode" || got.Sessions[0].Stages[0].Model != "mid" || got.Sessions[0].Stages[1].Tool != "claude" {
		t.Fatalf("stages: %+v", got.Sessions[0].Stages)
	}
}

// machinesAway has every machine of the account not connected, or with away empty, connected.
type machinesAway struct {
	outcomeStarter
	away string
}

func (m machinesAway) OutcomeMachineAway(int64, string) string { return m.away }

// A machine is judged as the Factory page judges it: not while it is away, and a pipeline in a microVM on what that
// microVM can run, never its host.
func TestMCPSetPipelineStageJudgesTheMachineAsThePageDoes(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	vm, _, err := m.s.st.EnrollSyncAgent(m.user.ID, "crew-vm", "linux")
	if err != nil {
		t.Fatal(err)
	}
	reported, err := m.s.st.RemoteCapabilitiesFor(m.user.ID, m.agent)
	if err != nil {
		t.Fatal(err)
	}
	caps := reported.Capabilities
	caps.Tools, caps.ACPAgents = []string{"cline", "opencode"}, &[]terminalproto.ACPAgent{{Tool: "cline", Adapter: "cline", State: "available", MinimumVersion: "1"}, {Tool: "opencode", Adapter: "opencode", State: "available", MinimumVersion: "1.19.5"}}
	if _, err = m.s.st.BeginRemoteConnectionFor(m.user.ID, vm.ID, strings.Repeat("4", 32), caps); err != nil {
		t.Fatal(err)
	}
	m.s.gafferProviders.SetSessionStarter(machinesAway{outcomeStarter{m.s}, ""})
	inVM := stagePipeline(t, m, "a", threeStages(), "following", 0, func(o *store.GafferOutcome) {
		o.EachInVM = true
		o.Sessions[0].VM = &store.GafferPipelineVM{Host: m.agent, Name: "vm-1", AgentID: vm.ID, ProjectID: "gone", Dir: "/vm/crew", State: "ready"}
	})
	change := func(o store.GafferOutcome, agent string) error {
		_, err := m.s.executeMCPFactory(context.Background(), m.write, "reet_set_pipeline_stage", stageArgs(o, "test", map[string]any{"agent": agent}))
		return err
	}
	if err = change(inVM, "claude"); err == nil || !strings.Contains(err.Error(), "judged on what that microVM can run. Nothing was changed.") {
		t.Fatalf("an agent only the host runs: %v", err)
	}
	unchanged(t, m, inVM, "an agent only the host runs")
	if err = change(inVM, "cline"); err != nil {
		t.Fatalf("an agent only the microVM runs: %v", err)
	}
	onHost := stagePipeline(t, m, "b", threeStages(), "following", 0, nil)
	m.s.gafferProviders.SetSessionStarter(machinesAway{outcomeStarter{m.s}, "crew-machine"})
	if err = change(onHost, "cline"); err != nil {
		t.Fatalf("while the machine is away: %v", err)
	}
}

// A machine, or a microVM, that is judged and can run no agent as a chat is said to be so: there is no crew to leave out
// and no list to choose from.
func TestMCPSetPipelineStageSaysWhenTheMachineRunsNoAgent(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	vm, _, err := m.s.st.EnrollSyncAgent(m.user.ID, "crew-vm", "linux")
	if err != nil {
		t.Fatal(err)
	}
	caps := launchCaps("claude")
	caps.ACP, caps.ACPAgents = false, &[]terminalproto.ACPAgent{{Tool: "claude", Adapter: "claude-agent-acp", State: "missing", MinimumVersion: "1"}}
	for id, connection := range map[string]string{m.agent: "4", vm.ID: "5"} {
		if _, err = m.s.st.BeginRemoteConnectionFor(m.user.ID, id, strings.Repeat(connection, 32), caps); err != nil {
			t.Fatal(err)
		}
	}
	m.s.gafferProviders.SetSessionStarter(machinesAway{outcomeStarter{m.s}, ""})
	onHost := stagePipeline(t, m, "a", threeStages(), "following", 0, nil)
	inVM := stagePipeline(t, m, "b", threeStages(), "following", 0, func(o *store.GafferOutcome) {
		o.EachInVM = true
		o.Sessions[0].VM = &store.GafferPipelineVM{Host: m.agent, Name: "vm-1", AgentID: vm.ID, ProjectID: "gone", Dir: "/vm/crew", State: "ready"}
	})
	for where, o := range map[string]store.GafferOutcome{"This outcome's machine": onHost, "This pipeline's microVM": inVM} {
		_, err = m.s.executeMCPFactory(context.Background(), m.write, "reet_set_pipeline_stage", stageArgs(o, "test", nil))
		if want := where + " can run no agent as a Factory chat now, so the stage cannot be changed to one. Nothing was changed."; err == nil || err.Error() != want {
			t.Fatalf("got %v, want %s", err, want)
		}
		unchanged(t, m, o, where)
	}
}
