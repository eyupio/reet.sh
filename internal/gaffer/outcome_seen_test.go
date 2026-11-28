package gaffer

import (
	"context"
	"errors"
	"strings"
	"testing"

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

	// The outcome is put on YOLO after the first read: the write refuses it.
	now := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool {
		return p.State == "following" && p.Stage == 2 && p.ConversationID != ""
	})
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
	if o, _ := r.st.GafferOutcomeFor(uid, created.ID); o.Sessions[0].Stages[0].SentBack != "" {
		t.Fatal("a YOLO outcome was sent back")
	}
	if _, err = r.s.TellPipelineAgentAsSeen(context.Background(), uid, created.ID, "a", strings.Repeat("8", 32), "Carry on.", &StageSeen{Name: "review", Index: now.Stage}); !errors.As(err, &moved) || moved.Message != SteerYoloRefusal {
		t.Fatalf("tell on YOLO: %v", err)
	}
}
