package gaffer

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
)

// A tell or send-back for the stage a person was shown is refused once the
// pipeline has left it: for the next part of a split stage too, whose name is
// the same, and when it moves after the first read but before the write.
func TestSteeringAsSeenIsRefusedOnceThePipelineMoved(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, partsInput(r))
	if err != nil {
		t.Fatal(err)
	}
	uid := r.p.UserID
	first := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 0 })
	r.s.stageHandedOver(uid, first.ConversationID, "The query is in ledger.sql.", "gaffer")
	second := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool {
		return p.State == "following" && p.Stage == 1 && p.ConversationID != ""
	})

	var moved *SteeringRefused
	wasFirst := &StageSeen{Name: "code", Index: 0}
	_, err = r.s.SendPipelineBackAsSeen(uid, created.ID, "a", "code", "Again.", wasFirst)
	if !errors.As(err, &moved) || !strings.Contains(moved.Message, "it was at the code stage (part “Ledger query”) and is now at the code stage (part “Download button”). Nothing was sent back.") {
		t.Fatalf("send back from the part before: %v", err)
	}
	if _, err = r.s.TellPipelineAgentAsSeen(context.Background(), uid, created.ID, "a", strings.Repeat("7", 32), "Carry on.", wasFirst); !errors.As(err, &moved) || !strings.HasSuffix(moved.Message, "Nothing was told.") {
		t.Fatalf("tell from the part before: %v", err)
	}

	// The pipeline is at the part seen when it is read, and moves before the write.
	r.s.beforeBackWrite = func() { r.s.stageHandedOver(uid, second.ConversationID, "The button is wired.", "gaffer") }
	_, err = r.s.SendPipelineBackAsSeen(uid, created.ID, "a", "code", "Again.", &StageSeen{Name: "code", Index: 1})
	r.s.beforeBackWrite = nil
	if !errors.As(err, &moved) {
		t.Fatalf("a move between the read and the write: %v", err)
	}
	o, err := r.st.GafferOutcomeFor(uid, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p := o.Sessions[0]; p.Stage < 1 || p.Stages[0].SentBack != "" || strings.HasPrefix(p.Note, "Sent back") {
		t.Fatalf("the moved pipeline was sent back: stage %d, note %q", p.Stage, p.Note)
	}
	// The stage it moved to is supervised: the refused send-back stopped no goal.
	now := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool {
		return p.State == "following" && p.Stage == 2 && p.ConversationID != ""
	})
	r.goalSupervised(t, now.ConversationID)

	// The outcome is put on YOLO after the first read: the write refuses it,
	// and the stage in hand keeps its session, its goal and its state.
	r.goalSupervised(t, now.ConversationID)
	now = r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.ConversationID == now.ConversationID })
	r.s.beforeBackWrite = func() {
		// The controller writes too; read again when it wrote in between.
		_, err := r.s.outcomeStep(uid, created.ID, func(o *store.GafferOutcome) bool { o.Yolo = true; return true })
		if err != nil {
			t.Error(err)
		}
	}
	_, err = r.s.SendPipelineBackAsSeen(uid, created.ID, "a", "code", "Again.", &StageSeen{Name: "review", Index: now.Stage})
	r.s.beforeBackWrite = nil
	if !errors.As(err, &moved) || moved.Message != SteerYoloRefusal {
		t.Fatalf("put on YOLO between the read and the write: %v", err)
	}
	if o, _ := r.st.GafferOutcomeFor(uid, created.ID); !o.Yolo || samePlace(o.Sessions[0]) != samePlace(now) || o.Sessions[0].Stages[0].SentBack != "" {
		t.Fatalf("a YOLO outcome was sent back: %+v", o.Sessions[0])
	}
	r.goalSupervised(t, now.ConversationID)
	if _, err = r.s.TellPipelineAgentAsSeen(context.Background(), uid, created.ID, "a", strings.Repeat("8", 32), "Carry on.", &StageSeen{Name: "review", Index: now.Stage}); !errors.As(err, &moved) || moved.Message != SteerYoloRefusal {
		t.Fatalf("tell on YOLO: %v", err)
	}
}

// samePlace is where a pipeline stands: what a refused send-back must leave as it was.
func samePlace(p store.GafferOutcomeSession) [5]string {
	return [5]string{p.State, strconv.Itoa(p.Stage), p.SessionID, p.ConversationID, p.Note}
}

// goalSupervised fails unless Gaffer's goal for the conversation is still
// supervising it, as a goal is until its stage is handed over or stopped.
func (r *outcomeRig) goalSupervised(t *testing.T, conversation string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		g, err := r.st.GafferGoalFor(r.p.UserID, conversation)
		if err == nil && g.State == "stopped" {
			t.Fatalf("the goal was stopped: %+v", g)
		}
		if err == nil && g.State != "" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("no goal: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// The Factory page's own send-back has the same order: a send-back refused in
// its write (the outcome was archived meanwhile) leaves the goal running.
func TestARefusedSendBackLeavesTheGoalRunning(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, pipelineInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	uid := r.p.UserID
	code := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.ConversationID != "" })
	r.goalSupervised(t, code.ConversationID)
	r.s.beforeBackWrite = func() {
		if _, err := r.s.outcomeStep(uid, created.ID, func(o *store.GafferOutcome) bool { o.ArchivedAt = time.Now().UnixMilli(); return true }); err != nil {
			t.Error(err)
		}
	}
	_, err = r.s.SendPipelineBack(uid, created.ID, "a", "code", "Again.")
	r.s.beforeBackWrite = nil
	if err == nil {
		t.Fatal("an archived outcome was sent back")
	}
	o, _ := r.st.GafferOutcomeFor(uid, created.ID)
	if samePlace(o.Sessions[0]) != samePlace(code) || o.Sessions[0].Stages[0].SentBack != "" {
		t.Fatalf("the pipeline changed: %+v", o.Sessions[0])
	}
	r.goalSupervised(t, code.ConversationID)
}
