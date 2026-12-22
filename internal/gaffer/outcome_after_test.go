package gaffer

import (
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
)

func startsAfter(p store.GafferOutcomeSession) bool {
	return p.State == "waiting" && p.Place == "after"
}
func isBlocked(p store.GafferOutcomeSession) bool {
	return startsAfter(p) && strings.HasPrefix(p.Note, "Blocked: ")
}

// inOrder starts an outcome whose second pipeline starts after its first.
func (r *outcomeRig) inOrder(t *testing.T) store.GafferOutcome {
	t.Helper()
	in := r.in
	in.Sessions = []OutcomeSession{{Title: "First", Prompt: "Do the first."}, {Title: "Second", Prompt: "Do the second.", After: "First"}}
	o, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// becomes leaves the pipeline at index i in a state its own work would reach.
func (r *outcomeRig) becomes(t *testing.T, id string, i int, state string) {
	t.Helper()
	if _, err := r.s.outcomeStep(r.p.UserID, id, func(o *store.GafferOutcome) bool { o.Sessions[i].State = state; return true }); err != nil {
		t.Fatal(err)
	}
}

func (r *outcomeRig) unblock(t *testing.T, id, key, choice string) error {
	t.Helper()
	for {
		o := mustOutcome(t, r, id)
		if _, err := r.s.QueuePipeline(r.p.UserID, id, key, o.Revision, choice); err != store.ErrGafferOutcomeBusy {
			return err
		}
	}
}

func TestAPipelineStartsOnceTheOneBeforeItIsDone(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	o := r.inOrder(t)
	r.at(t, o.ID, 0, isFollowed)
	second := r.at(t, o.ID, 1, startsAfter)
	if second.After != "a" || !strings.Contains(second.Note, "“First” to be done") {
		t.Fatalf("a waiting pipeline does not say what for: %+v", second)
	}
	r.restart(t)
	// Waiting for the person is not done.
	r.needsThePerson(t, mustOutcome(t, r, o.ID).Sessions[0].ConversationID)
	r.startsNothingMore(t, 1)
	r.becomes(t, o.ID, 0, "done")
	r.at(t, o.ID, 1, isFollowed)
	r.restart(t)
	r.startsNothingMore(t, 2)
	if err := r.unblock(t, o.ID, "b", "start"); err == nil {
		t.Fatal("a pipeline that has started was unblocked")
	}
}

// One that stops short blocks what follows it, which starts by itself once the
// first is tried again and finishes.
func TestAPipelineStaysBlockedUntilTheFailedOneIsDone(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	o := r.inOrder(t)
	r.at(t, o.ID, 0, isFollowed)
	for _, state := range []string{"failed", "unfollowed", "cancelled"} {
		r.becomes(t, o.ID, 0, state)
		r.at(t, o.ID, 1, isBlocked)
	}
	r.startsNothingMore(t, 1)
	r.becomes(t, o.ID, 0, "following")
	r.at(t, o.ID, 1, func(p store.GafferOutcomeSession) bool { return startsAfter(p) && !isBlocked(p) })
	r.becomes(t, o.ID, 0, "done")
	r.at(t, o.ID, 1, isFollowed)
}

func TestThePersonStartsOrStopsABlockedPipeline(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	for n, start := range []bool{true, false} {
		o := r.inOrder(t)
		r.at(t, o.ID, 0, isFollowed)
		r.becomes(t, o.ID, 0, "failed")
		r.at(t, o.ID, 1, isBlocked)
		if err := r.unblock(t, o.ID, "b", map[bool]string{true: "start", false: "stop"}[start]); err != nil {
			t.Fatal(err)
		}
		if start {
			r.at(t, o.ID, 1, isFollowed)
			continue
		}
		r.at(t, o.ID, 1, func(p store.GafferOutcomeSession) bool { return p.State == "cancelled" && p.Place == "" })
		r.startsNothingMore(t, 2*n+1)
	}
}

// A blocked pipeline is not in line, so it holds back no other for a place.
func TestABlockedPipelineTakesNoPlaceInLine(t *testing.T) {
	r := outcomeFixture(t)
	r.atOnce(t, 1)
	r.s.StartGoalSupervisor()
	o := r.inOrder(t)
	first := r.at(t, o.ID, 0, isFollowed)
	r.at(t, o.ID, 1, startsAfter)
	other := r.one(t, "Other")
	r.needsThePerson(t, first.ConversationID)
	r.at(t, other.ID, 0, isFollowed)
	// Done, it joins the line, and waits for its turn there.
	r.becomes(t, o.ID, 0, "done")
	r.at(t, o.ID, 1, hasNoTurn)
	r.startsNothingMore(t, 2)
}

func TestAPipelineStartsOnlyAfterAnEarlierOneOfItsOutcome(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	in := r.in
	for _, after := range []string{"Second", "Third", "Nothing"} {
		in.Sessions = []OutcomeSession{{Title: "First", Prompt: "Do the first."}, {Title: "Second", Prompt: "Do the second.", After: after}, {Title: "Third", Prompt: "Do the third."}}
		if _, err := r.s.CreateOutcome(r.p.UserID, in); err == nil {
			t.Fatalf("a pipeline was planned after %q", after)
		}
	}
	in.Sessions = in.Sessions[:1]
	o, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	r.at(t, o.ID, 0, isFollowed)
	add := AddPipelinesInput{Revision: 1, Confirmed: true, Sessions: []OutcomeSession{{Title: "Later", Prompt: "Do it later.", After: "First"}}}
	if o, err = r.s.AddPipelines(r.p.UserID, o.ID, add); err != nil || o.Sessions[1].After != o.Sessions[0].Key {
		t.Fatalf("an added pipeline does not start after one already there: %v %+v", err, o.Sessions)
	}
}

// Outcomes with nothing left but blocked pipelines start nothing, so they do
// not count towards the three that may be starting.
func TestBlockedOutcomesLeaveRoomForMore(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	for range 4 {
		o := r.inOrder(t)
		r.at(t, o.ID, 0, isFollowed)
		r.becomes(t, o.ID, 0, "failed")
		r.at(t, o.ID, 1, isBlocked)
	}
}
