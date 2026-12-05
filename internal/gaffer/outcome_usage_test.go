package gaffer

import (
	"context"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// pipelineTokens is what a pipeline's agents have used across every attempt of
// its stages, as the pipeline total adds it up.
func pipelineTokens(piece store.GafferOutcomeSession) (in, out, cached int64) {
	for _, stage := range piece.Stages {
		i, o, c := stage.AgentTotals()
		in, out, cached = in+i, out+o, cached+c
	}
	return
}

func wantFirstAttempt(t *testing.T, stage store.GafferOutcomeStage, piece store.GafferOutcomeSession) {
	t.Helper()
	if stage.EarlierInputTokens != 1000 || stage.EarlierOutputTokens != 200 || stage.EarlierCachedTokens != 300 || !stage.AgentUsageReported {
		t.Fatalf("earlier usage = %+v", stage)
	}
	if in, out, cached := pipelineTokens(piece); in != 1000 || out != 200 || cached != 300 {
		t.Fatalf("pipeline total = %d/%d/%d, want the first attempt's", in, out, cached)
	}
}

func TestSendingAStageBackKeepsWhatItAlreadyUsed(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, pipelineInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	first := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	if err = r.st.AddTerminalSessionUsage(r.p.UserID, first.SessionID, 1000, 200, 300, 0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err = r.s.SendPipelineBack(r.p.UserID, created.ID, first.Key, "code", "Again."); err != nil {
		t.Fatal(err)
	}
	got := mustOutcome(t, r, created.ID).Sessions[0]
	wantFirstAttempt(t, got.Stages[0], got)
}

func TestBackupRetryKeepsWhatTheFirstTryUsed(t *testing.T) {
	r := outcomeFixture(t)
	now := time.Now()
	plenty := []terminalproto.AgentAccount{planAccount("opencode", now, window("week", 30, ""), window("week", 40, "cheap"))}
	if err := r.st.SaveMachineAccountsFor(r.p.UserID, r.project.Host, plenty, now.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	in := r.in
	in.Sessions = []OutcomeSession{{Title: "Export API", Prompt: "Add the CSV export endpoint.", Stages: []OutcomeStageInput{
		{Kind: "code", Tool: "opencode", Model: "cheap/coder", Backup: &store.GafferStageAgent{Tool: "opencode", Model: "other/coder"}},
	}}}
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	first := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	if err = r.st.AddTerminalSessionUsage(r.p.UserID, first.SessionID, 1000, 200, 300, 0, 0); err != nil {
		t.Fatal(err)
	}
	low := []terminalproto.AgentAccount{planAccount("opencode", now, window("week", 30, ""), window("week", 97, "cheap"))}
	if err = r.st.SaveMachineAccountsFor(r.p.UserID, r.project.Host, low, now.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if err = r.starter.EndOutcomeSession(context.Background(), r.p.UserID, first.SessionID); err != nil {
		t.Fatal(err)
	}
	r.s.rebalanceStopped(context.Background())
	again := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool {
		return p.State == "following" && p.SessionID != first.SessionID
	})
	if again.Stages[0].Model != "other/coder" {
		t.Fatalf("not run again on its backup: %+v", again.Stages[0])
	}
	wantFirstAttempt(t, again.Stages[0], again)
}

func TestFailoverKeepsWhatTheFirstTryUsed(t *testing.T) {
	r := outcomeFixture(t)
	standard := store.GafferCrewTier{Tool: "opencode", Model: "opencode/primary", Backup: &store.GafferStageAgent{Tool: "opencode", Model: "paid/backup"}}
	if _, err := r.s.SaveCrew(r.p.UserID, store.GafferCrew{Standard: standard}); err != nil {
		t.Fatal(err)
	}
	in := pipelineInput(r, false)
	in.Sessions[0].Stages[0] = OutcomeStageInput{Kind: "code"}
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	first := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	r.settle(t, created.ID)
	if err = r.st.AddTerminalSessionUsage(r.p.UserID, first.SessionID, 1000, 200, 300, 0, 0); err != nil {
		t.Fatal(err)
	}
	goal, err := r.st.GafferGoalFor(r.p.UserID, first.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	if err = r.st.AppendTerminalChatEventFor(r.p.UserID, first.SessionID, 1, time.Now().UnixMilli(), []byte(`{"kind":"status","state":"error","detail":"Free usage limit reached. Free models work in OpenCode."}`)); err != nil {
		t.Fatal(err)
	}
	r.s.reviewGoal(t.Context(), goal)
	o := mustOutcome(t, r, created.ID)
	if _, err = r.s.RecoverPipelineWorker(r.p.UserID, o.ID, first.Key, first.SessionID, o.Revision, nil); err != nil {
		t.Fatal(err)
	}
	again := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool {
		return p.State == "following" && p.SessionID != first.SessionID
	})
	wantFirstAttempt(t, again.Stages[0], again)
}

func TestASecondSendBackStillHoldsTheFirstAttempt(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, pipelineInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	first := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	if err = r.st.AddTerminalSessionUsage(r.p.UserID, first.SessionID, 1000, 200, 300, 0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err = r.s.SendPipelineBack(r.p.UserID, created.ID, first.Key, "code", "Again."); err != nil {
		t.Fatal(err)
	}
	second := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool {
		return p.State == "following" && p.SessionID != "" && p.SessionID != first.SessionID
	})
	if err = r.st.AddTerminalSessionUsage(r.p.UserID, second.SessionID, 10, 2, 3, 0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err = r.s.SendPipelineBack(r.p.UserID, created.ID, second.Key, "code", "Once more."); err != nil {
		t.Fatal(err)
	}
	got := mustOutcome(t, r, created.ID).Sessions[0].Stages[0]
	if got.EarlierInputTokens != 1010 || got.EarlierOutputTokens != 202 || got.EarlierCachedTokens != 303 {
		t.Fatalf("earlier usage after two send-backs = %+v", got)
	}
}
