package gaffer

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// A Factory worker that reached its usage limit waits for the person. What the person can click then is checked again
// at the click: only a worker that is still stopped, on the stage and session the card was drawn for, is replaced, and
// only by a backup its machine can start. Each refusal starts nothing and leaves the stopped session as it was.

type limitedStage struct {
	r       *outcomeRig
	id      string
	first   store.GafferOutcomeSession
	stopped int64
}

// limitedStageOn stops the first stage's worker at its usage limit with `standard` as the saved crew and returns the rig.
func limitedStageOn(t *testing.T, standard store.GafferCrewTier) limitedStage {
	t.Helper()
	r := outcomeFixture(t)
	standard.Tool, standard.Model = "opencode", "opencode/primary"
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
	goal, err := r.st.GafferGoalFor(r.p.UserID, first.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	stopped := time.Now().Add(-7 * time.Minute).UnixMilli()
	if err = r.st.AppendTerminalChatEventFor(r.p.UserID, first.SessionID, 1, stopped, []byte(`{"kind":"status","state":"error","detail":"Free usage limit reached. Free models work in OpenCode."}`)); err != nil {
		t.Fatal(err)
	}
	r.s.reviewGoal(t.Context(), goal)
	return limitedStage{r: r, id: created.ID, first: first, stopped: stopped}
}

func (l limitedStage) outcome(t *testing.T) store.GafferOutcome {
	t.Helper()
	o, err := l.r.s.Outcome(l.r.p.UserID, l.id)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// untouched fails when anything started or ended: the choice was refused and the stopped worker is as it was.
func (l limitedStage) untouched(t *testing.T) {
	t.Helper()
	if n := len(l.r.starter.asked()); n != 1 {
		t.Fatalf("a refused choice started a session: %d launches", n)
	}
	if row, err := l.r.st.TerminalSessionFor(l.r.p.UserID, l.first.SessionID); err != nil || row.State != terminalproto.Running {
		t.Fatalf("a refused choice ended the stopped session: %+v, %v", row, err)
	}
	if piece := l.outcome(t).Sessions[0]; piece.SessionID != l.first.SessionID || piece.State != "following" {
		t.Fatalf("a refused choice moved the pipeline: %+v", piece)
	}
}

func TestAWorkerThatIsWorkingAgainIsNotReplacedByAStaleCard(t *testing.T) {
	l := limitedStageOn(t, store.GafferCrewTier{Backup: &store.GafferStageAgent{Tool: "opencode", Model: "paid/backup"}})
	// The person sent the worker a message from another tab and it is running again; the card on screen is still the old one.
	if err := l.r.st.AppendTerminalChatEventFor(l.r.p.UserID, l.first.SessionID, 2, time.Now().UnixMilli(), []byte(`{"kind":"status","state":"running"}`)); err != nil {
		t.Fatal(err)
	}
	l.r.settle(t, l.id)
	o := l.outcome(t)
	_, err := l.r.s.RecoverPipelineWorker(l.r.p.UserID, o.ID, l.first.Key, l.first.SessionID, o.Revision, nil)
	if err == nil || !strings.Contains(err.Error(), "working again") {
		t.Fatalf("a worker that is working again was replaced from a stale card: %v", err)
	}
	l.untouched(t)
	replacement := &WorkerReplacement{Tool: "opencode", Model: "paid/other"}
	if _, err = l.r.s.RecoverPipelineWorker(l.r.p.UserID, o.ID, l.first.Key, l.first.SessionID, o.Revision, replacement); err == nil || !strings.Contains(err.Error(), "working again") {
		t.Fatalf("another model was started over a worker that is working again: %v", err)
	}
	l.untouched(t)
}

// The card names the first backup the machine can run and what it passed over. Only the backup the person's card named is
// started: a card that named none, or one the machine lacks, starts nothing.
func TestTheCardOffersTheNextBackupTheMachineCanRunByName(t *testing.T) {
	// Codex is the saved backup, but the machine lists no Codex.
	l := limitedStageOn(t, store.GafferCrewTier{Backup: &store.GafferStageAgent{Tool: "codex", Model: "gpt-backup"}, More: []store.GafferStageAgent{{Tool: "opencode", Model: "paid/second"}}})
	o := l.outcome(t)
	stage := o.Sessions[0].Stages[0]
	if stage.NextUsageBackup != "OpenCode (paid/second)" || stage.NextUsageBackupState != "available" || !slices.Equal(stage.NextUsageBackupLacks, []string{"Codex (gpt-backup)"}) {
		t.Fatalf("the card would offer %q, %q, passing over %q", stage.NextUsageBackup, stage.NextUsageBackupState, stage.NextUsageBackupLacks)
	}
	_, err := l.r.s.RecoverPipelineWorker(l.r.p.UserID, o.ID, l.first.Key, l.first.SessionID, o.Revision, nil)
	if err == nil || !strings.Contains(err.Error(), "not available") {
		t.Fatalf("an unavailable backup was started or its refusal was not said: %v", err)
	}
	for named, want := range map[string]string{"Codex (gpt-backup)": "Codex (gpt-backup) is not available", "OpenCode (never/saved)": "moved on since that card was drawn"} {
		if _, err = l.r.s.ContinueOnBackup(l.r.p.UserID, o.ID, l.first.Key, l.first.SessionID, o.Revision, named); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: %v", named, err)
		}
	}
	l.untouched(t)
	if _, err = l.r.s.ContinueOnBackup(l.r.p.UserID, o.ID, l.first.Key, l.first.SessionID, o.Revision, stage.NextUsageBackup); err != nil {
		t.Fatal(err)
	}
	l.r.piece(t, l.id, func(p store.GafferOutcomeSession) bool {
		return p.State == "following" && p.Stages[0].Model == "paid/second"
	})
}

func TestABackupTheMachineCanRunIsSaidToBeAvailable(t *testing.T) {
	l := limitedStageOn(t, store.GafferCrewTier{Backup: &store.GafferStageAgent{Tool: "opencode", Model: "paid/backup"}})
	if stage := l.outcome(t).Sessions[0].Stages[0]; stage.NextUsageBackupState != "available" {
		t.Fatalf("a listed backup agent was not said to be available: %q", stage.NextUsageBackupState)
	}
}

func TestABackupOnAMachineThatCannotBeReadIsNotSaidToBeAvailable(t *testing.T) {
	l := limitedStageOn(t, store.GafferCrewTier{Backup: &store.GafferStageAgent{Tool: "opencode", Model: "paid/backup"}})
	caps := effortCaps(false)
	caps.Readiness = terminalproto.Reconnecting
	l.r.reconnect(t, caps)
	o := l.outcome(t)
	if state := o.Sessions[0].Stages[0].NextUsageBackupState; state == "available" {
		t.Fatalf("a machine that is offline was said to have its backup available")
	}
	if _, err := l.r.s.RecoverPipelineWorker(l.r.p.UserID, o.ID, l.first.Key, l.first.SessionID, o.Revision, nil); err == nil {
		t.Fatal("a backup was started on a machine whose agents could not be read")
	}
	l.untouched(t)
}

func TestAChoiceOnAStageThatMovedOnIsDeclinedAndSaysSo(t *testing.T) {
	l := limitedStageOn(t, store.GafferCrewTier{Backup: &store.GafferStageAgent{Tool: "opencode", Model: "paid/backup"}})
	o := l.outcome(t)
	_, err := l.r.s.RecoverPipelineWorker(l.r.p.UserID, o.ID, l.first.Key, "an-earlier-session", o.Revision, nil)
	if err == nil || !strings.Contains(err.Error(), "moved on") {
		t.Fatalf("a card for a session the stage left was not declined as stale: %v", err)
	}
	l.untouched(t)
}

func TestTwoPressesOnContinueWithTheBackupStartOneSession(t *testing.T) {
	l := limitedStageOn(t, store.GafferCrewTier{Backup: &store.GafferStageAgent{Tool: "opencode", Model: "paid/backup"}})
	o := l.outcome(t)
	if _, err := l.r.s.RecoverPipelineWorker(l.r.p.UserID, o.ID, l.first.Key, l.first.SessionID, o.Revision, nil); err != nil {
		t.Fatal(err)
	}
	l.r.piece(t, o.ID, func(p store.GafferOutcomeSession) bool {
		return p.State == "following" && p.SessionID != l.first.SessionID
	})
	// The second press carries the same revision and session: it must not launch a second backup.
	if _, err := l.r.s.RecoverPipelineWorker(l.r.p.UserID, o.ID, l.first.Key, l.first.SessionID, o.Revision, nil); err == nil {
		t.Fatal("a second press on the same card was accepted")
	}
	if n := len(l.r.starter.asked()); n != 2 {
		t.Fatalf("two presses launched %d sessions", n)
	}
}

func TestTheUsageLimitSaysWhenTheWorkerReportedIt(t *testing.T) {
	l := limitedStageOn(t, store.GafferCrewTier{Backup: &store.GafferStageAgent{Tool: "opencode", Model: "paid/backup"}})
	view, err := l.r.s.Goals(l.r.p.UserID)
	if err != nil || len(view.Goals) != 1 || !view.Goals[0].WorkerUsageLimited {
		t.Fatalf("the limit is not on the goal: %+v, %v", view, err)
	}
	if got := view.Goals[0].WorkerUsageLimitedAt; got != l.stopped {
		t.Fatalf("the limit carries %d, not the time the worker reported it (%d)", got, l.stopped)
	}
}
