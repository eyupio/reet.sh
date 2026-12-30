package gaffer

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
)

// A pipeline the person stopped while it had no session is theirs to leave: it is saved as not started, and never takes
// the shape of a stage that could not start, also once another pipeline is set going again.
func TestAPipelineStoppedWithNoSessionStaysCancelledWhenAnotherIsTriedAgain(t *testing.T) {
	const oldNote = "Stopped before its next stage. Its session keeps running; look after it from the floor."
	const refusal = "The merge stage was not started: That machine could not start the session."
	const session = "11111111111111111111111111111111"
	for _, c := range []struct {
		name  string
		row   func(*store.GafferOutcomeSession)
		act   func(r *outcomeRig, id string) error
		state string
		note  string
	}{
		{"sent back", func(p *store.GafferOutcomeSession) { p.State = "ready_to_merge" }, func(r *outcomeRig, id string) error {
			_, err := r.s.SendPipelineBack(r.p.UserID, id, "a", "code", "The export leaks rows.")
			return err
		}, "cancelled", stoppedFirstNote},
		{"merge approved", func(p *store.GafferOutcomeSession) { p.State = "ready_to_merge" }, func(r *outcomeRig, id string) error {
			_, err := r.s.ApproveMerge(r.p.UserID, id, "a", mustOutcome(r.starter.t, r, id).Revision, "")
			return err
		}, "cancelled", stoppedFirstNote},
		// Saved by an older version, which only a person's stop did.
		{"an old row", func(p *store.GafferOutcomeSession) { p.State, p.Note = "unfollowed", oldNote }, nil, "cancelled", stoppedFirstNote},
		{"its session still there", func(p *store.GafferOutcomeSession) { p.State, p.SessionID = "advancing", session }, nil, "unfollowed", oldNote},
		// Refused before the stop, so it still waits for the person.
		{"already refused", func(p *store.GafferOutcomeSession) { p.State, p.Note = "unfollowed", refusal }, nil, "unfollowed", refusal},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := outcomeFixture(t)
			// Ready to start sessions, with nothing carrying the outcome on by itself.
			r.s.goalCancel = func() {}
			in := pipelineInput(r, false)
			in.Sessions[0].Stages = []OutcomeStageInput{{Kind: "code", Tool: "opencode"}, {Kind: "merge", Tool: "opencode"}}
			in.Sessions = append(in.Sessions, r.in.Sessions[1])
			created, err := r.s.CreateOutcome(r.p.UserID, in)
			if err != nil {
				t.Fatal(err)
			}
			r.change(t, created.ID, func(o *store.GafferOutcome) {
				p := &o.Sessions[0]
				p.Stages[0].State, p.Stage = "done", 1
				c.row(p)
			})
			if c.act != nil {
				if err := c.act(r, created.ID); err != nil {
					t.Fatal(err)
				}
			}
			r.stop(t, created.ID)
			view, err := r.s.Outcome(r.p.UserID, created.ID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = r.s.RetryPipeline(r.p.UserID, created.ID, "b", view.Revision); err != nil {
				t.Fatal(err)
			}
			for when, p := range map[string]store.GafferOutcomeSession{"after the stop": view.Sessions[0], "once another was tried again": mustPiece(t, r, created.ID)} {
				if p.State != c.state || p.Note != c.note {
					t.Errorf("%s: %s %q, want %s %q", when, p.State, p.Note, c.state, c.note)
				}
			}
		})
	}
}

// A stop saved by an older version reads as the person's while another pipeline has the outcome starting again.
func TestAnOldStopReadsAsTheirsWhileAnotherPipelineStarts(t *testing.T) {
	o := store.GafferOutcome{State: "starting", Sessions: []store.GafferOutcomeSession{
		{Key: "a", State: "unfollowed", Note: stoppedBeforeNextNote}, {Key: "b", State: "waiting"}, {Key: "c", State: "advancing"}}}
	settleStoppedOutcome(&o)
	for i, want := range []string{"cancelled", "waiting", "advancing"} {
		if o.Sessions[i].State != want {
			t.Errorf("%s: %s, want %s", o.Sessions[i].Key, o.Sessions[i].State, want)
		}
	}
}

// The person stops the outcome while a launch is in flight, and the machine then refuses it. That is their stop, not a
// stage that waits for them: the refusal is kept as its reason, and recorded once.
func TestALaunchRefusedAfterAStopIsCancelledWithItsReason(t *testing.T) {
	const refusal = "That machine could not start the session."
	for _, c := range []struct {
		name   string
		stages []OutcomeStageInput
		stage  string
	}{
		{"first stage", []OutcomeStageInput{{Kind: "code", Tool: "opencode"}, {Kind: "review", Tool: "opencode"}}, "code"},
		{"later stage", []OutcomeStageInput{{Kind: "code", Tool: "opencode"}, {Kind: "review", Tool: "opencode"}}, "review"},
		{"approved merge", []OutcomeStageInput{{Kind: "code", Tool: "opencode"}, {Kind: "merge", Tool: "opencode"}}, "merge"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := outcomeFixture(t)
			log := recordAudit(r.s)
			entered, release := make(chan struct{}), make(chan struct{})
			refused := false
			// Called one launch at a time: this outcome has one pipeline.
			r.starter.refusal = func(_ int, in OutcomeLaunch) error {
				if refused || in.Title != "Export API · "+c.stage {
					return nil
				}
				refused = true
				close(entered)
				<-release
				return errors.New(refusal)
			}
			r.s.StartGoalSupervisor()
			in := pipelineInput(r, false)
			in.Sessions[0].Stages = c.stages
			created, err := r.s.CreateOutcome(r.p.UserID, in)
			if err != nil {
				t.Fatal(err)
			}
			if c.stage != "code" {
				code := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
				r.s.stageHandedOver(r.p.UserID, code.ConversationID, "Done.", "gaffer")
			}
			if c.stage == "merge" {
				r.mergeWaits(t, created.ID, 1)
				r.approveMerge(t, created.ID)
			}
			<-entered
			r.stop(t, created.ID)
			close(release)
			left := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return strings.Contains(p.Note, refusal) })
			if left.State != "cancelled" || left.SessionID != "" || left.UnsureRequest != "" {
				t.Fatalf("refused after the stop: %+v", left)
			}
			r.atRest(t, created.ID)
			var stops []auditRow
			for _, row := range log.all() {
				if row.action == "gaffer-pipeline-stopped" {
					stops = append(stops, row)
				}
			}
			if len(stops) != 1 || stops[0].detail["state"] != "cancelled" || stops[0].detail["stage"] != c.stage || stops[0].detail["reason"] != left.Note {
				t.Fatalf("the refusal in the activity log: %+v", stops)
			}
			launches := len(r.starter.asked())
			r.retry(t, created.ID)
			if c.stage == "merge" {
				if again := r.mergeWaits(t, created.ID, launches); again.MergeApproved {
					t.Fatalf("the approval outlived the stop: %+v", again)
				}
				return
			}
			r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool {
				return p.State == "following" && p.Stages[p.Stage].Kind == c.stage
			})
		})
	}
}

// Stopped while a launch was in flight that was then never answered, the pipeline is still checked. A check that finds
// its session ended leaves it as the person did: stopped.
func TestCheckingAStoppedPipelinesLaunchLeavesItCancelled(t *testing.T) {
	r := outcomeFixture(t)
	r.starter.hold, r.starter.entered = make(chan struct{}), make(chan struct{})
	machine := &lostReply{outcomeStarterFake: r.starter}
	machine.lose.Store(1)
	r.s.SetSessionStarter(machine)
	r.in.Sessions = r.in.Sessions[:1]
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	<-r.starter.entered
	r.stop(t, created.ID)
	close(r.starter.hold)
	unsure := r.piece(t, created.ID, Uncertain)
	op, err := r.st.TerminalOperationFor(r.p.UserID, r.starter.agent, "create", unsure.UnsureRequest)
	if err != nil {
		t.Fatal(err)
	}
	if err = r.starter.EndOutcomeSession(context.Background(), r.p.UserID, op.SessionID); err != nil {
		t.Fatal(err)
	}
	if _, err = r.s.CheckPipelineLaunch(r.p.UserID, created.ID, "a", mustOutcome(t, r, created.ID).Revision); err != nil {
		t.Fatal(err)
	}
	if p := mustPiece(t, r, created.ID); p.State != "cancelled" || p.UnsureRequest != "" || !strings.Contains(p.Note, "ended since") {
		t.Fatalf("after the check: %+v", p)
	}
}
