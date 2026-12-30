package gaffer

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/skillbuddy"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// stageOutcome is a saved pipeline under way, at stage at, with a session
// state the stage editor reads.
func stageOutcome(t *testing.T, stages []store.GafferOutcomeStage, state string, at int) (*outcomeRig, store.GafferOutcome) {
	t.Helper()
	r := outcomeFixture(t)
	r.alsoRuns(t, effortCaps(true), "claude", "codex")
	o, err := r.st.CreateGafferOutcomeFor(r.p.UserID, store.GafferOutcome{
		ID: strings.Repeat("a", 32), Objective: "Ship CSV export.", State: "following",
		AgentID: r.project.Host, ProjectID: r.project.ID, Dir: r.project.Dir, Tool: "opencode", Trust: true,
		Sessions: []store.GafferOutcomeSession{{Key: "a", Title: "Export API", Prompt: "Do it.", RequestID: strings.Repeat("c", 32), WorkDir: "/work/wt", Stages: stages}},
	})
	if err != nil {
		t.Fatal(err)
	}
	o, err = r.st.UpdateGafferOutcomeFor(r.p.UserID, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
		row := &o.Sessions[0]
		o.State, row.State, row.Stage = "following", state, at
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
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	return r, o
}

func stageAt(t *testing.T, o store.GafferOutcome, index int) store.GafferOutcomeStage {
	t.Helper()
	if index >= len(o.Sessions[0].Stages) {
		t.Fatalf("stage %d outside %+v", index, o.Sessions[0].Stages)
	}
	return o.Sessions[0].Stages[index]
}

// A stage still to come takes the person's agent, model and effort, loses the
// crew and the tier reason that chose its old worker, and keeps its session
// and read-back fields.
func TestSetPipelineStageChangesAStageStillToCome(t *testing.T) {
	r, o := stageOutcome(t, []store.GafferOutcomeStage{
		{Kind: "code", Tool: "opencode", Model: "cheap/coder", State: "running", SessionID: strings.Repeat("d", 48), ConversationID: "conv", RequestID: strings.Repeat("1", 32)},
		{Kind: "review", Tool: "opencode", Model: "old/reviewer", SessionID: "kept", ConversationID: "kept-conv", RequestID: strings.Repeat("2", 32), Tier: "heavy", TierWhy: "deep", TierWhyFrom: "work-order", TierFrom: "standard", FromCrew: true, AppliedModel: "read/back", ChoiceCheck: "applied", First: &store.GafferStageAgent{Tool: "opencode", Model: "old/reviewer"}, Balanced: "old plan low"},
	}, "following", 0)
	got, err := r.s.SetPipelineStage(r.p.UserID, o.ID, "a", 1, StageWorker{Tool: "codex", Model: "new/model", Effort: "low"}, o.Revision)
	if err != nil {
		t.Fatal(err)
	}
	stage := stageAt(t, got, 1)
	if stage.Tool != "codex" || stage.Model != "new/model" || stage.Effort != "low" || stage.Provider != "" {
		t.Fatalf("worker: %+v", stage)
	}
	if stage.SessionID != "kept" || stage.ConversationID != "kept-conv" || stage.RequestID != strings.Repeat("2", 32) || stage.AppliedModel != "read/back" || stage.ChoiceCheck != "applied" {
		t.Fatalf("session or read-back changed: %+v", stage)
	}
	if stage.FromCrew || stage.TierFrom != "" || stage.TierWhy != "" || stage.TierWhyFrom != "" {
		t.Fatalf("tier reason left behind: %+v", stage)
	}
	if stage.First != nil || stage.Balanced != "" {
		t.Fatalf("old balance choice left behind: %+v", stage)
	}
	if before := stageAt(t, got, 0); before.Model != "cheap/coder" || before.SessionID != strings.Repeat("d", 48) {
		t.Fatalf("another stage changed: %+v", before)
	}
}

// The stage in hand takes the change for its next start: its running session,
// goal and request are left as they are, and nothing starts now.
func TestSetPipelineStageInHandLeavesTheRunningSessionAlone(t *testing.T) {
	r, o := stageOutcome(t, []store.GafferOutcomeStage{
		{Kind: "code", Tool: "opencode", Model: "cheap/coder", State: "running", SessionID: strings.Repeat("d", 48), ConversationID: "conv", RequestID: strings.Repeat("1", 32)},
	}, "following", 0)
	got, err := r.s.SetPipelineStage(r.p.UserID, o.ID, "a", 0, StageWorker{Tool: "claude", Model: "strong/model", Effort: "high"}, o.Revision)
	if err != nil {
		t.Fatal(err)
	}
	stage := stageAt(t, got, 0)
	if stage.Tool != "claude" || stage.Model != "strong/model" || stage.Effort != "high" {
		t.Fatalf("worker: %+v", stage)
	}
	if stage.SessionID != strings.Repeat("d", 48) || stage.ConversationID != "conv" || stage.RequestID != strings.Repeat("1", 32) || stage.State != "running" {
		t.Fatalf("running stage touched: %+v", stage)
	}
	if launches := len(r.starter.asked()); launches != 0 {
		t.Fatalf("a change started %d sessions", launches)
	}
}

// An effort the machine's last report does not list is kept as chosen: the
// stage starts on it, and the launch drops it then if the agent still does not
// offer it.
func TestSetPipelineStageKeepsAnEffortUntilTheStageStarts(t *testing.T) {
	r, o := stageOutcome(t, []store.GafferOutcomeStage{
		{Kind: "code", Tool: "opencode", State: "running", SessionID: "s"},
		{Kind: "review", Tool: "opencode", Model: "old/reviewer", State: "pending"},
	}, "following", 0)
	r.reconnect(t, effortCaps(true, terminalproto.ACPAgentOption{ID: "effort", Category: terminalproto.AgentOptionThoughtLevel, Values: []string{"low", "medium"}}))
	got, err := r.s.SetPipelineStage(r.p.UserID, o.ID, "a", 1, StageWorker{Tool: "opencode", Model: "new/reviewer", Effort: "high"}, o.Revision)
	if err != nil {
		t.Fatal(err)
	}
	stage := stageAt(t, got, 1)
	if stage.Effort != "high" || stage.EffortNotOffered != "" {
		t.Fatalf("effort: %+v", stage)
	}
}

// One part of a split stage is changed on its own: the others keep their worker.
func TestSetPipelineStageChangesOnePartOfASplitStage(t *testing.T) {
	r, o := stageOutcome(t, []store.GafferOutcomeStage{
		{Kind: "code", Tool: "opencode", Model: "a/one", Part: "one", State: "running", SessionID: strings.Repeat("d", 48), RequestID: strings.Repeat("1", 32)},
		{Kind: "code", Tool: "opencode", Model: "a/two", Part: "two", RequestID: strings.Repeat("2", 32)},
		{Kind: "code", Tool: "opencode", Model: "a/three", Part: "three", RequestID: strings.Repeat("3", 32)},
	}, "following", 0)
	got, err := r.s.SetPipelineStage(r.p.UserID, o.ID, "a", 1, StageWorker{Tool: "codex", Model: "new/model"}, o.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if two := stageAt(t, got, 1); two.Tool != "codex" || two.Model != "new/model" || two.Part != "two" {
		t.Fatalf("part two: %+v", two)
	}
	if one, three := stageAt(t, got, 0), stageAt(t, got, 2); one.Model != "a/one" || three.Model != "a/three" || three.Tool != "opencode" {
		t.Fatalf("another part changed: %+v %+v", one, three)
	}
}

func TestSetPipelineStageRefusesWhatItCannotChange(t *testing.T) {
	custom := store.GafferOutcomeStage{Kind: "custom", Name: "Audit", Tool: "opencode", State: "pending"}
	for name, tc := range map[string]struct {
		stages []store.GafferOutcomeStage
		state  string
		at     int
		index  int
		tweak  func(*store.GafferOutcome)
		worker StageWorker
		want   string
	}{
		"done stage": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "done"}, {Kind: "review", Tool: "opencode", State: "running", SessionID: "s"}},
			state:  "following", at: 1, index: 0, worker: StageWorker{Tool: "codex"}, want: "done",
		},
		"archived outcome": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "running", SessionID: "s"}, {Kind: "review", Tool: "opencode", State: "pending"}},
			state:  "following", at: 0, index: 1, worker: StageWorker{Tool: "codex"}, want: "archived",
			tweak: func(o *store.GafferOutcome) { o.ArchivedAt = 1 },
		},
		"archived pipeline": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "running", SessionID: "s"}, {Kind: "review", Tool: "opencode", State: "pending"}},
			state:  "following", at: 0, index: 1, worker: StageWorker{Tool: "codex"}, want: "archived",
			tweak: func(o *store.GafferOutcome) { o.Sessions[0].ArchivedAt = 1 },
		},
		"done pipeline": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "done"}},
			state:  "done", at: 1, index: 0, worker: StageWorker{Tool: "codex"}, want: "done",
		},
		"custom stage": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "running", SessionID: "s"}, custom},
			state:  "following", at: 0, index: 1, worker: StageWorker{Tool: "codex"}, want: "custom",
		},
		"pathway pipeline": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "running", SessionID: "s"}, {Kind: "review", Tool: "opencode", State: "pending"}},
			state:  "following", at: 0, index: 1, worker: StageWorker{Tool: "codex"}, want: "pathway",
			tweak: func(o *store.GafferOutcome) { o.Sessions[0].PathwayID, o.Sessions[0].PathwayName = "pw1", "Careful" },
		},
		"antigravity without trust": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "running", SessionID: "s"}, {Kind: "review", Tool: "opencode", State: "pending"}},
			state:  "following", at: 0, index: 1, worker: StageWorker{Tool: "antigravity"}, want: "trust",
			tweak: func(o *store.GafferOutcome) { o.Trust = false },
		},
		"unknown stage": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "running", SessionID: "s"}},
			state:  "following", at: 0, index: 3, worker: StageWorker{Tool: "codex"}, want: "not part",
		},
		"invalid agent": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "running", SessionID: "s"}, {Kind: "review", Tool: "opencode", State: "pending"}},
			state:  "following", at: 0, index: 1, worker: StageWorker{Tool: "gemini"}, want: "agent",
		},
	} {
		t.Run(name, func(t *testing.T) {
			r, o := stageOutcome(t, tc.stages, tc.state, tc.at)
			if tc.tweak != nil {
				var err error
				o, err = r.st.UpdateGafferOutcomeFor(r.p.UserID, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
					tc.tweak(o)
					return true
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			_, err := r.s.SetPipelineStage(r.p.UserID, o.ID, "a", tc.index, tc.worker, o.Revision)
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), tc.want) {
				t.Fatalf("%s: %v", name, err)
			}
		})
	}
}

func TestSetPipelineStageRefusesAStaleRevision(t *testing.T) {
	r, o := stageOutcome(t, []store.GafferOutcomeStage{
		{Kind: "code", Tool: "opencode", State: "running", SessionID: "s"},
		{Kind: "review", Tool: "opencode", State: "pending"},
	}, "following", 0)
	_, err := r.s.SetPipelineStage(r.p.UserID, o.ID, "a", 1, StageWorker{Tool: "codex"}, o.Revision-1)
	if !errors.Is(err, store.ErrGafferOutcomeBusy) {
		t.Fatalf("stale revision: %v", err)
	}
}

// The YOLO gate is the outcome's own approval mode applied to the chosen
// agent, whatever the catalogue currently offers.
func TestStageWorkerRefusalRefusesAnAgentThatCannotTakeYolo(t *testing.T) {
	o := store.GafferOutcome{Yolo: true}
	if err := stageWorkerRefusal(o, "gemini"); err == nil || !strings.Contains(err.Error(), "YOLO") {
		t.Fatalf("yolo refusal: %v", err)
	}
	if err := stageWorkerRefusal(store.GafferOutcome{Yolo: true}, "opencode"); err != nil {
		t.Fatalf("a YOLO agent was refused: %v", err)
	}
}

// A new stage goes in pipeline order, pending, on its kind's default tier,
// with no parts, brief, backups or read-back.
func TestAddPipelineStageInsertsInPipelineOrder(t *testing.T) {
	r, o := stageOutcome(t, []store.GafferOutcomeStage{
		{Kind: "code", Tool: "opencode", State: "running", SessionID: "s"},
		{Kind: "pr", Tool: "opencode", State: "pending"},
	}, "following", 0)
	scope := func(i int) string { return "factory:" + o.ID + ":a:" + strconv.Itoa(i) }
	if err := r.st.RecordSkillBuddyFor(r.p.UserID, scope(1), "", "pr", skillbuddy.Skill{ID: "builtin:review", Name: "Review", Source: "builtin", State: "selected"}); err != nil {
		t.Fatal(err)
	}
	got, err := r.s.AddPipelineStage(r.p.UserID, o.ID, "a", "review", StageWorker{Tool: "codex", Model: "reviewer/model"}, o.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if rows, e := r.st.SkillBuddyRecordsFor(r.p.UserID, scope(2)); e != nil || len(rows) != 1 || rows[0].Skill.ID != "builtin:review" {
		t.Fatalf("skill receipt did not follow the pr stage: %+v %v", rows, e)
	}
	stages := got.Sessions[0].Stages
	if len(stages) != 3 || stages[0].Kind != "code" || stages[1].Kind != "review" || stages[2].Kind != "pr" {
		t.Fatalf("order: %+v", stages)
	}
	next := stages[1]
	if next.State != "pending" || next.Tier != DefaultStageTier("review") || next.Tool != "codex" || next.Model != "reviewer/model" || next.FromCrew {
		t.Fatalf("new stage: %+v", next)
	}
	if next.Name != "" || next.Prompt != "" || next.Part != "" || next.Brief != "" || next.SessionID != "" || next.Backup != nil || next.AppliedModel != "" || next.ChoiceCheck != "" {
		t.Fatalf("new stage carried old fields: %+v", next)
	}
	if next.RequestID == "" {
		t.Fatal("new stage has no request")
	}
}

// A first stage added to a pipeline that has not started takes the pipeline's
// own request, and the old first stage asks for its own.
func TestAddPipelineStageAtTheStartSwapsThePipelineRequest(t *testing.T) {
	r, o := stageOutcome(t, []store.GafferOutcomeStage{
		{Kind: "code", Tool: "opencode", State: "pending", RequestID: strings.Repeat("5", 32)},
		{Kind: "pr", Tool: "opencode", State: "pending"},
	}, "waiting", 0)
	pipelineRequest := o.Sessions[0].RequestID
	got, err := r.s.AddPipelineStage(r.p.UserID, o.ID, "a", "plan", StageWorker{Tool: "opencode"}, o.Revision)
	if err != nil {
		t.Fatal(err)
	}
	row := got.Sessions[0]
	if row.Stages[0].Kind != "plan" || row.Stages[0].RequestID != pipelineRequest || row.RequestID != pipelineRequest {
		t.Fatalf("new first stage: %+v request %q", row.Stages, row.RequestID)
	}
	if row.Stages[1].RequestID == pipelineRequest || row.Stages[1].RequestID == "" {
		t.Fatalf("old first stage kept the pipeline request: %+v", row.Stages[1])
	}
	if row.Stage != 0 {
		t.Fatalf("stage in hand moved: %d", row.Stage)
	}
}

// With no pipeline request saved, the new first stage supplies it.
func TestAddPipelineStageAtTheStartSuppliesAnEmptyPipelineRequest(t *testing.T) {
	r, o := stageOutcome(t, []store.GafferOutcomeStage{
		{Kind: "code", Tool: "opencode", State: "pending"},
	}, "waiting", 0)
	got, err := r.s.AddPipelineStage(r.p.UserID, o.ID, "a", "plan", StageWorker{Tool: "opencode"}, o.Revision)
	if err != nil {
		t.Fatal(err)
	}
	row := got.Sessions[0]
	if row.RequestID == "" || row.Stages[0].RequestID != row.RequestID {
		t.Fatalf("request: %q first %q", row.RequestID, row.Stages[0].RequestID)
	}
	if row.Stages[1].RequestID == "" || row.Stages[1].RequestID == row.RequestID {
		t.Fatalf("old first stage request: %+v", row.Stages[1])
	}
}

func TestAddPipelineStageRefusesWhatItCannotAdd(t *testing.T) {
	many := make([]store.GafferOutcomeStage, MaxPipelineStages)
	for i := range many {
		many[i] = store.GafferOutcomeStage{Kind: "code", Tool: "opencode", State: "pending"}
	}
	for name, tc := range map[string]struct {
		stages []store.GafferOutcomeStage
		state  string
		at     int
		kind   string
		tweak  func(*store.GafferOutcome)
		want   string
	}{
		"before a started stage": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "running", SessionID: "s"}, {Kind: "pr", Tool: "opencode", State: "pending"}},
			state:  "following", at: 0, kind: "plan", want: "already started",
		},
		"unknown kind": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "pending"}},
			state:  "waiting", at: 0, kind: "deploy", want: "knows",
		},
		"duplicate kind": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "pending"}},
			state:  "waiting", at: 0, kind: "code", want: "already has",
		},
		"verify without criteria": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "pending"}},
			state:  "waiting", at: 0, kind: "verify", want: "has none",
		},
		"done pipeline": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "done"}},
			state:  "done", at: 1, kind: "pr", want: "done",
		},
		"custom pipeline": {
			stages: []store.GafferOutcomeStage{{Kind: "custom", Name: "Audit", Tool: "opencode", State: "pending"}},
			state:  "waiting", at: 0, kind: "pr", want: "custom",
		},
		"pathway pipeline": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "pending"}},
			state:  "waiting", at: 0, kind: "pr", want: "pathway",
			tweak: func(o *store.GafferOutcome) { o.Sessions[0].PathwayID, o.Sessions[0].PathwayName = "pw1", "Careful" },
		},
		"archived outcome": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "pending"}},
			state:  "waiting", at: 0, kind: "pr", want: "archived",
			tweak: func(o *store.GafferOutcome) { o.ArchivedAt = 1 },
		},
		"archived pipeline": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "pending"}},
			state:  "waiting", at: 0, kind: "pr", want: "archived",
			tweak: func(o *store.GafferOutcome) { o.Sessions[0].ArchivedAt = 1 },
		},
		"too many stages": {
			stages: many,
			state:  "waiting", at: 0, kind: "review", want: "at most",
		},
	} {
		t.Run(name, func(t *testing.T) {
			r, o := stageOutcome(t, tc.stages, tc.state, tc.at)
			if tc.tweak != nil {
				var err error
				o, err = r.st.UpdateGafferOutcomeFor(r.p.UserID, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
					tc.tweak(o)
					return true
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			_, err := r.s.AddPipelineStage(r.p.UserID, o.ID, "a", tc.kind, StageWorker{Tool: "opencode"}, o.Revision)
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), tc.want) {
				t.Fatalf("%s: %v", name, err)
			}
		})
	}
}

func TestAddPipelineStageRefusesAStaleRevision(t *testing.T) {
	r, o := stageOutcome(t, []store.GafferOutcomeStage{
		{Kind: "code", Tool: "opencode", State: "pending"},
	}, "waiting", 0)
	_, err := r.s.AddPipelineStage(r.p.UserID, o.ID, "a", "pr", StageWorker{Tool: "opencode"}, o.Revision-1)
	if !errors.Is(err, store.ErrGafferOutcomeBusy) {
		t.Fatalf("stale revision: %v", err)
	}
}

// A stage that has not started is removed, and the stages around it keep
// their order and requests.
func TestRemovePipelineStageRemovesAStageStillToCome(t *testing.T) {
	r, o := stageOutcome(t, []store.GafferOutcomeStage{
		{Kind: "code", Tool: "opencode", State: "running", SessionID: "s"},
		{Kind: "review", Tool: "opencode", State: "pending", RequestID: strings.Repeat("2", 32)},
		{Kind: "pr", Tool: "opencode", State: "pending", RequestID: strings.Repeat("3", 32)},
	}, "following", 0)
	scope := func(i int) string { return "factory:" + o.ID + ":a:" + strconv.Itoa(i) }
	if err := r.st.RecordSkillBuddyFor(r.p.UserID, scope(1), "", "review", skillbuddy.Skill{ID: "builtin:review", Name: "Review", Source: "builtin", State: "selected"}); err != nil {
		t.Fatal(err)
	}
	if err := r.st.RecordSkillBuddyFor(r.p.UserID, scope(2), "", "pr", skillbuddy.Skill{ID: "builtin:pr", Name: "PR", Source: "builtin", State: "selected"}); err != nil {
		t.Fatal(err)
	}
	got, err := r.s.RemovePipelineStage(r.p.UserID, o.ID, "a", 1, o.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if rows, e := r.st.SkillBuddyRecordsFor(r.p.UserID, scope(1)); e != nil || len(rows) != 1 || rows[0].Skill.ID != "builtin:pr" {
		t.Fatalf("skill receipt did not follow the pr stage: %+v %v", rows, e)
	}
	if rows, e := r.st.SkillBuddyRecordsFor(r.p.UserID, scope(2)); e != nil || len(rows) != 0 {
		t.Fatalf("removed stage left receipts behind: %+v %v", rows, e)
	}
	row := got.Sessions[0]
	if len(row.Stages) != 2 || row.Stages[0].Kind != "code" || row.Stages[1].Kind != "pr" || row.Stages[1].RequestID != strings.Repeat("3", 32) {
		t.Fatalf("stages: %+v", row.Stages)
	}
	if row.Stage != 0 {
		t.Fatalf("stage in hand moved: %d", row.Stage)
	}
}

func TestRemovePipelineStageRefusesWhatItCannotRemove(t *testing.T) {
	for name, tc := range map[string]struct {
		stages []store.GafferOutcomeStage
		state  string
		at     int
		index  int
		tweak  func(*store.GafferOutcome)
		want   string
	}{
		"stage in hand": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "running", SessionID: "s"}, {Kind: "pr", Tool: "opencode", State: "pending"}},
			state:  "following", at: 0, index: 0, want: "in hand",
		},
		"first stage of an unstarted pipeline": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "pending"}, {Kind: "pr", Tool: "opencode", State: "pending"}},
			state:  "waiting", at: 0, index: 0, want: "in hand",
		},
		"done stage": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "done"}, {Kind: "review", Tool: "opencode", State: "running", SessionID: "s"}},
			state:  "following", at: 1, index: 0, want: "done",
		},
		"started stage": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "running", SessionID: "s"}, {Kind: "review", Tool: "opencode", State: "running", SessionID: "other"}},
			state:  "following", at: 0, index: 1, want: "started",
		},
		"split part": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "running", SessionID: "s"}, {Kind: "review", Tool: "opencode", State: "pending", Part: "one"}},
			state:  "following", at: 0, index: 1, want: "part",
		},
		"custom stage": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "running", SessionID: "s"}, {Kind: "custom", Name: "Audit", Tool: "opencode", State: "pending"}},
			state:  "following", at: 0, index: 1, want: "custom",
		},
		"unknown stage": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "running", SessionID: "s"}},
			state:  "following", at: 0, index: 4, want: "not part",
		},
		"archived outcome": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "running", SessionID: "s"}, {Kind: "pr", Tool: "opencode", State: "pending"}},
			state:  "following", at: 0, index: 1, want: "archived",
			tweak: func(o *store.GafferOutcome) { o.ArchivedAt = 1 },
		},
		"done pipeline": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "done"}},
			state:  "done", at: 1, index: 0, want: "done",
		},
		"pathway pipeline": {
			stages: []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "running", SessionID: "s"}, {Kind: "pr", Tool: "opencode", State: "pending"}},
			state:  "following", at: 0, index: 1, want: "pathway",
			tweak: func(o *store.GafferOutcome) { o.Sessions[0].PathwayID, o.Sessions[0].PathwayName = "pw1", "Careful" },
		},
	} {
		t.Run(name, func(t *testing.T) {
			r, o := stageOutcome(t, tc.stages, tc.state, tc.at)
			if tc.tweak != nil {
				var err error
				o, err = r.st.UpdateGafferOutcomeFor(r.p.UserID, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
					tc.tweak(o)
					return true
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			_, err := r.s.RemovePipelineStage(r.p.UserID, o.ID, "a", tc.index, o.Revision)
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), tc.want) {
				t.Fatalf("%s: %v", name, err)
			}
		})
	}
}

func TestRemovePipelineStageRefusesAStaleRevision(t *testing.T) {
	r, o := stageOutcome(t, []store.GafferOutcomeStage{
		{Kind: "code", Tool: "opencode", State: "running", SessionID: "s"},
		{Kind: "pr", Tool: "opencode", State: "pending"},
	}, "following", 0)
	_, err := r.s.RemovePipelineStage(r.p.UserID, o.ID, "a", 1, o.Revision-1)
	if !errors.Is(err, store.ErrGafferOutcomeBusy) {
		t.Fatalf("stale revision: %v", err)
	}
}
