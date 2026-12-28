package gaffer

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
)

// controlledFixture is a goal following the stage in hand of an outcome that
// a write connection allowed to control Factory outcomes runs.
func controlledFixture(t *testing.T) (*Service, *store.Store, Principal, store.GafferGoal, store.GafferOutcome, store.MCPConnection, *auditLog, *atomic.Int32) {
	t.Helper()
	s, st, p := settingsFixture(t)
	log := recordAudit(s)
	s.SetWorker(&goalWorker{fakeWorker: fakeWorker{st: st}, accept: true})
	calls := &atomic.Int32{}
	fake := advancingGoalProvider(calls)
	t.Cleanup(fake.Close)
	_, g := goalFixture(t, s, st, p, fake.URL, 12)
	conn, err := st.CreateMCPConnection(p.UserID, "Night agent", "write", "controller-hash", time.Now().Add(time.Hour).UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	if err = st.SetMCPFactoryAccess(p.UserID, store.FactoryAccess{ControlFactory: true}); err != nil {
		t.Fatal(err)
	}
	o, err := st.CreateGafferOutcomeFor(p.UserID, store.GafferOutcome{ID: strings.Repeat("c", 32), Objective: "Ship it.", ControllerID: conn.ID, Sessions: []store.GafferOutcomeSession{{Key: "a", Title: "Part", Prompt: "Do it.", Stages: []store.GafferOutcomeStage{{Kind: "code"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	o, err = st.UpdateGafferOutcomeFor(p.UserID, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
		o.Sessions[0].State, o.Sessions[0].ConversationID, o.Sessions[0].SessionID = "following", g.ConversationID, g.SessionID
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	return s, st, p, g, o, conn, log, calls
}

func review(t *testing.T, s *Service, st *store.Store, g store.GafferGoal) store.GafferGoal {
	t.Helper()
	g, err := st.GafferGoalFor(g.OwnerID, g.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	s.reviewGoal(context.Background(), g)
	g, _ = st.GafferGoalFor(g.OwnerID, g.ConversationID)
	return g
}

func pipelineA(t *testing.T, st *store.Store, uid int64, id string) (store.GafferOutcome, store.GafferOutcomeSession) {
	t.Helper()
	o, err := st.GafferOutcomeFor(uid, id)
	if err != nil {
		t.Fatal(err)
	}
	return o, o.Sessions[0]
}

func (l *auditLog) count(action string) int {
	n := 0
	for _, r := range l.all() {
		if r.action == action {
			n++
		}
	}
	return n
}

// New progress on a controlled outcome's stage makes no Gaffer model request:
// the pipeline waits on the controller, announced once.
func TestControlledStageMakesNoGafferTurn(t *testing.T) {
	s, st, p, g, o, _, log, calls := controlledFixture(t)
	workerProgress(t, st, g, 1)
	row := review(t, s, st, g)
	_, piece := pipelineA(t, st, p.UserID, o.ID)
	if calls.Load() != 0 || row.ActiveTurnID != "" || piece.ControllerWait == 0 || row.State != "active" || piece.ControllerNote != "Night agent is up: the working agent has stopped with new progress." || row.Note != piece.ControllerNote {
		t.Fatalf("calls=%d piece=%+v goal=%+v", calls.Load(), piece, row)
	}
	if log.count("gaffer-goal-controller") != 1 {
		t.Fatalf("audit: %v", log.lines())
	}
	review(t, s, st, g)
	if log.count("gaffer-goal-controller") != 1 || calls.Load() != 0 {
		t.Fatalf("announced again: %v calls=%d", log.lines(), calls.Load())
	}
}

// A stop that would have needed the person is the controller's to handle.
func TestControlledStageStopGoesToController(t *testing.T) {
	s, st, p, g, o, _, log, _ := controlledFixture(t)
	if err := st.AppendTerminalChatEventFor(p.UserID, g.SessionID, 1, time.Now().UnixMilli(), []byte(`{"kind":"status","state":"failed"}`)); err != nil {
		t.Fatal(err)
	}
	row := review(t, s, st, g)
	_, piece := pipelineA(t, st, p.UserID, o.ID)
	if row.State != "active" || !strings.HasPrefix(piece.ControllerNote, "Night agent is up: the working model stopped or failed") || log.count("gaffer-goal-needs-you") != 0 {
		t.Fatalf("goal=%+v piece=%+v audit=%v", row, piece, log.lines())
	}
}

// A controller that has not acted for 30 minutes brings the goal to the
// person; one that called a minute ago is still waited on.
func TestQuietControllerFlagsThePerson(t *testing.T) {
	for _, tc := range []struct {
		seen  time.Duration
		state string
	}{{31 * time.Minute, "needs_user"}, {time.Minute, "active"}} {
		s, st, p, g, o, _, _, calls := controlledFixture(t)
		long := time.Now().Add(-31 * time.Minute).UnixMilli()
		if _, err := st.UpdateGafferOutcomeFor(p.UserID, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
			o.Sessions[0].ControllerWait, o.ControllerSeenAt = long, time.Now().Add(-tc.seen).UnixMilli()
			return true
		}); err != nil {
			t.Fatal(err)
		}
		workerProgress(t, st, g, 1)
		row := review(t, s, st, g)
		if row.State != tc.state || calls.Load() != 0 {
			t.Fatalf("seen %v ago: %+v calls=%d", tc.seen, row, calls.Load())
		}
		if tc.state == "needs_user" && row.Note != "Night agent has not acted for 30 minutes. Take control, or wake your agent with the controller prompt." {
			t.Fatalf("note %q", row.Note)
		}
	}
}

// A goal brought to the person because its controller went quiet stays with
// them on later looks: the progress the controller has not judged does not
// release it.
func TestQuietControllerGoalStaysStopped(t *testing.T) {
	s, st, p, g, o, _, log, _ := controlledFixture(t)
	if _, err := st.UpdateGafferOutcomeFor(p.UserID, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
		o.Sessions[0].ControllerWait = time.Now().Add(-31 * time.Minute).UnixMilli()
		return true
	}); err != nil {
		t.Fatal(err)
	}
	workerProgress(t, st, g, 1)
	for pass := 0; pass < 3; pass++ {
		if row := review(t, s, st, g); row.State != "needs_user" {
			t.Fatalf("pass %d: %+v", pass, row)
		}
	}
	if log.count("gaffer-goal-released") != 0 || log.count("gaffer-goal-needs-you") != 1 {
		t.Fatalf("flapped: %v", log.lines())
	}
}

// A controlling connection that can no longer control hands the outcome back
// to the person, and its stage stops as an uncontrolled one would.
func TestLostControllerFallsBackToYou(t *testing.T) {
	past := time.Now().Add(-time.Minute).UnixMilli()
	for name, lose := range map[string]func(*store.Store, int64, int64) error{
		"revoked": func(st *store.Store, uid, id int64) error { return st.RevokeMCPConnection(uid, id) },
		"paused": func(st *store.Store, uid, id int64) error {
			return st.UpdateMCPConnection(uid, id, "Night agent", "write", false, time.Now().Add(time.Hour).UnixMilli())
		},
		"expired": func(st *store.Store, uid, id int64) error {
			return st.UpdateMCPConnection(uid, id, "Night agent", "write", true, past)
		},
		"read-only": func(st *store.Store, uid, id int64) error {
			return st.UpdateMCPConnection(uid, id, "Night agent", "read", true, time.Now().Add(time.Hour).UnixMilli())
		},
		"no switch": func(st *store.Store, uid, id int64) error { return st.SetMCPFactoryAccess(uid, store.FactoryAccess{}) },
	} {
		t.Run(name, func(t *testing.T) {
			s, st, p, g, o, conn, log, _ := controlledFixture(t)
			if err := lose(st, p.UserID, conn.ID); err != nil {
				t.Fatal(err)
			}
			lostFallsBack(t, s, st, p, g, o, log)
		})
	}
}

func lostFallsBack(t *testing.T, s *Service, st *store.Store, p Principal, g store.GafferGoal, o store.GafferOutcome, log *auditLog) {
	t.Helper()
	if _, err := st.UpdateGafferOutcomeFor(p.UserID, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
		o.Sessions[0].ControllerWait, o.Sessions[0].ControllerNote = time.Now().UnixMilli(), "Night agent is up: something."
		return true
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.AppendTerminalChatEventFor(p.UserID, g.SessionID, 1, time.Now().UnixMilli(), []byte(`{"kind":"status","state":"failed"}`)); err != nil {
		t.Fatal(err)
	}
	row := review(t, s, st, g)
	after, piece := pipelineA(t, st, p.UserID, o.ID)
	if after.ControllerID != 0 || piece.ControllerWait != 0 || piece.ControllerNote != "" || log.count("gaffer-outcome-controller-lost") != 1 {
		t.Fatalf("outcome %+v audit %v", after, log.lines())
	}
	if row.State != "needs_user" || !strings.HasPrefix(row.Note, "The working model stopped or failed.") {
		t.Fatalf("goal %+v", row)
	}
}

// Gaffer takes no decision on an outcome its controller runs.
func TestControlledOutcomeTakesNoAutoDecision(t *testing.T) {
	yes := store.GafferOutcomeStage{Mode: "yolo"}
	if !stageAutomation(store.GafferOutcome{}, yes) || stageAutomation(store.GafferOutcome{ControllerID: 1}, yes) || stageAutomation(store.GafferOutcome{ControllerID: 1, Automation: true}, store.GafferOutcomeStage{}) {
		t.Fatal("a controlled outcome took an automatic decision")
	}
}

// The controller acting on a pipeline whose goal came to the person because
// it went quiet has the goal follow the controller again. Another
// connection's action does not.
func TestControllerActingReleasesTheQuietGoal(t *testing.T) {
	s, st, p, g, o, conn, _, _ := controlledFixture(t)
	if _, err := st.UpdateGafferOutcomeFor(p.UserID, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
		o.Sessions[0].ControllerWait = time.Now().Add(-31 * time.Minute).UnixMilli()
		return true
	}); err != nil {
		t.Fatal(err)
	}
	workerProgress(t, st, g, 1)
	if row := review(t, s, st, g); row.State != "needs_user" {
		t.Fatalf("not flagged: %+v", row)
	}
	s.ControllerActed(p.UserID, o.ID, "a", conn.ID+1)
	if row, _ := st.GafferGoalFor(p.UserID, g.ConversationID); row.State != "needs_user" {
		t.Fatalf("another connection released it: %+v", row)
	}
	s.ControllerActed(p.UserID, o.ID, "a", conn.ID)
	row, _ := st.GafferGoalFor(p.UserID, g.ConversationID)
	after, piece := pipelineA(t, st, p.UserID, o.ID)
	if row.State != "active" || piece.ControllerWait != 0 || piece.ControllerNote != "" || after.ControllerSeenAt == 0 {
		t.Fatalf("goal %+v piece %+v", row, piece)
	}
}

// A pipeline that has left its stage in hand is not marked as waiting on the controller.
func TestAwaitControllerWritesOnlyAFollowingPipeline(t *testing.T) {
	s, st, p, g, o, _, _, _ := controlledFixture(t)
	o, err := st.UpdateGafferOutcomeFor(p.UserID, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
		o.Sessions[0].State = "advancing"
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	s.awaitController(g, o, "a", "Night agent", "Something.")
	if _, piece := pipelineA(t, st, p.UserID, o.ID); piece.ControllerWait != 0 || piece.ControllerNote != "" {
		t.Fatalf("piece %+v", piece)
	}
}

// Taking an outcome back ends the controller's hold, clears the wait, and
// frees a goal that had gone quiet so it is due now.
func TestTakeControlClearsTheWait(t *testing.T) {
	for _, on := range []bool{false, true} {
		s, st, p, g, o, conn, log, _ := controlledFixture(t)
		if _, err := st.UpdateGafferOutcomeFor(p.UserID, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
			o.Sessions[0].ControllerWait = time.Now().Add(-31 * time.Minute).UnixMilli()
			return true
		}); err != nil {
			t.Fatal(err)
		}
		workerProgress(t, st, g, 1)
		if row := review(t, s, st, g); row.State != "needs_user" {
			t.Fatalf("not flagged: %+v", row)
		}
		cur, _ := st.GafferOutcomeFor(p.UserID, o.ID)
		if _, err := s.SetOutcomeAutomation(p.UserID, o.ID, cur.Revision, on); err != nil {
			t.Fatal(err)
		}
		after, piece := pipelineA(t, st, p.UserID, o.ID)
		row, _ := st.GafferGoalFor(p.UserID, g.ConversationID)
		if after.ControllerID != 0 || piece.ControllerWait != 0 || piece.ControllerNote != "" || after.Automation != on || row.State != "active" || log.count("gaffer-outcome-controller-taken") != 1 {
			t.Fatalf("on=%v conn=%d outcome %+v piece %+v goal %+v", on, conn.ID, after, piece, row)
		}
	}
}

// The person's view names the controlling connection, and the name is never
// saved with the outcome.
func TestOutcomeViewNamesTheControllerWithoutSavingIt(t *testing.T) {
	s, st, p, _, o, _, _, _ := controlledFixture(t)
	got, err := s.Outcome(p.UserID, o.ID)
	if err != nil || got.ControllerName != "Night agent" {
		t.Fatalf("Outcome = %q, %v; want the connection's name", got.ControllerName, err)
	}
	if _, err = st.UpdateGafferOutcomeFor(p.UserID, o.ID, got.Revision, func(o *store.GafferOutcome) bool { *o = got; return true }); err != nil {
		t.Fatal(err)
	}
	if saved, _ := pipelineA(t, st, p.UserID, o.ID); saved.ControllerName != "" {
		t.Fatalf("saved ControllerName = %q, want none", saved.ControllerName)
	}
}

// A wait the controller never ended is over once anyone moves the pipeline
// on: the next stage's stop wakes the controller again and is not taken for
// a quiet one.
func TestMovingOnEndsAStandingWait(t *testing.T) {
	s, st, p, g, o, _, log, _ := controlledFixture(t)
	o, err := st.UpdateGafferOutcomeFor(p.UserID, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
		o.Sessions[0].ControllerWait, o.Sessions[0].ControllerNote = time.Now().Add(-31*time.Minute).UnixMilli(), "Night agent is up: something."
		o.Sessions[0].State = "advancing"
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	if piece := o.Sessions[0]; piece.ControllerWait != 0 || piece.ControllerNote != "" {
		t.Fatalf("moved on and still waiting: %+v", piece)
	}
	if _, err = st.UpdateGafferOutcomeFor(p.UserID, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
		o.Sessions[0].State = "following"
		return true
	}); err != nil {
		t.Fatal(err)
	}
	workerProgress(t, st, g, 1)
	row := review(t, s, st, g)
	if _, piece := pipelineA(t, st, p.UserID, o.ID); row.State != "active" || piece.ControllerWait == 0 || log.count("gaffer-goal-controller") != 1 {
		t.Fatalf("goal %+v piece %+v audit %v", row, piece, log.lines())
	}
}

// YOLO hands a stage's decisions to Gaffer, so it waits until the person has
// taken control back from their agent; taking YOLO off does not.
func TestYoloOnAControlledOutcomeIsRefused(t *testing.T) {
	s, st, p, _, o, _, _, _ := controlledFixture(t)
	cur, _ := st.GafferOutcomeFor(p.UserID, o.ID)
	_, _, err := s.SetOutcomeYolo(context.Background(), p.UserID, o.ID, cur.Revision, true, false)
	var refused *SteeringRefused
	if !errors.As(err, &refused) || refused.Message != "Take control first: your agent controls this outcome." {
		t.Fatalf("err %v", err)
	}
	if after, _ := st.GafferOutcomeFor(p.UserID, o.ID); after.Yolo || after.ControllerID == 0 {
		t.Fatalf("outcome %+v", after)
	}
}
