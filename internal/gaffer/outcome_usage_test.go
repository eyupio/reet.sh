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

// A pipeline's stage always starts a session of its own, so it is charged only what that session reports. Another
// session of the account, with a long history before the pipeline began, is in no stage's figures.
func TestAStageIsChargedOnlyWhatItsOwnSessionReported(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	uid := r.p.UserID
	earlier := r.liveSession(t, "9")
	if err := r.st.AddTerminalSessionUsage(uid, earlier, 900_000, 80_000, 700_000, 0, 0); err != nil {
		t.Fatal(err)
	}
	created, err := r.s.CreateOutcome(uid, pipelineInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	code := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	if code.SessionID == earlier {
		t.Fatal("the pipeline took up a session that was already running")
	}
	stage := func(n int) store.GafferOutcomeStage {
		o, err := r.s.Outcome(uid, created.ID)
		if err != nil {
			t.Fatal(err)
		}
		return o.Sessions[0].Stages[n]
	}
	if s := stage(0); s.AgentUsageReported || s.AgentInputTokens != 0 || s.AgentOutputTokens != 0 || s.AgentCachedTokens != 0 {
		t.Fatalf("the first stage was charged before its session reported anything: %+v", s)
	}
	if err = r.st.AddTerminalSessionUsage(uid, code.SessionID, 1000, 200, 300, 0, 0); err != nil {
		t.Fatal(err)
	}
	if s := stage(0); !s.AgentUsageReported || s.AgentInputTokens != 1000 || s.AgentOutputTokens != 200 || s.AgentCachedTokens != 300 {
		t.Fatalf("the first stage is not what its own session reported: %+v", s)
	}

	r.s.stageHandedOver(uid, code.ConversationID, "Committed.", "gaffer")
	review := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 1 })
	if s := stage(1); s.AgentUsageReported || s.AgentInputTokens != 0 {
		t.Fatalf("the second stage was charged before its session reported anything: %+v", s)
	}
	if err = r.st.AddTerminalSessionUsage(uid, review.SessionID, 10, 2, 3, 0, 0); err != nil {
		t.Fatal(err)
	}
	view, err := r.s.Outcome(uid, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if in, out, cached := pipelineTokens(view.Sessions[0]); in != 1010 || out != 202 || cached != 303 {
		t.Fatalf("the pipeline total is %d/%d/%d, want only its own sessions' 1010/202/303", in, out, cached)
	}
	if s := stage(1); s.AgentInputTokens != 10 || s.AgentOutputTokens != 2 || s.AgentCachedTokens != 3 {
		t.Fatalf("the second stage is not what its own session reported: %+v", s)
	}
}
