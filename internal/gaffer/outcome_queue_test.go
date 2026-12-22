package gaffer

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
)

// atOnce sets how many pipelines the person lets work at once on a machine.
func (r *outcomeRig) atOnce(t *testing.T, n int) {
	t.Helper()
	if _, err := r.s.SaveCrew(r.p.UserID, store.GafferCrew{PipelinesAtOnce: n}); err != nil {
		t.Fatal(err)
	}
}

// at waits for the outcome's pipeline at index i to be as wanted.
func (r *outcomeRig) at(t *testing.T, id string, i int, want func(store.GafferOutcomeSession) bool) store.GafferOutcomeSession {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		row := mustOutcome(t, r, id).Sessions[i]
		if want(row) {
			return row
		}
		if time.Now().After(deadline) {
			t.Fatalf("pipeline %d never got there: %+v", i, row)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func isFollowed(p store.GafferOutcomeSession) bool {
	return p.State == "following" && p.ConversationID != ""
}
func hasNoTurn(p store.GafferOutcomeSession) bool {
	return p.State == "waiting" && p.Place == "waiting"
}

// needsThePerson leaves a followed pipeline waiting for the person, as a question from its agent does.
func (r *outcomeRig) needsThePerson(t *testing.T, conversation string) {
	t.Helper()
	for attempt := 0; ; attempt++ {
		g, err := r.st.GafferGoalFor(r.p.UserID, conversation)
		if err != nil {
			t.Fatal(err)
		}
		if err = r.st.ObserveGafferGoal(g, "needs_user", "Which date format?", time.Now().Add(time.Hour).UnixMilli()); err == nil {
			return
		}
		if attempt > 50 {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (r *outcomeRig) one(t *testing.T, title string) store.GafferOutcome {
	t.Helper()
	in := r.in
	in.Sessions = []OutcomeSession{{Title: title, Prompt: "Do " + title + ". Do not merge."}}
	o, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	// It has asked for its turn before the next is approved.
	r.at(t, o.ID, 0, func(p store.GafferOutcomeSession) bool { return p.State != "waiting" || p.Place == "waiting" })
	return o
}

// The roadmap's words: a second task waits, survives a restart and runs once
// when capacity returns.
func TestASecondPipelineWaitsItsTurnThroughARestartAndRunsOnce(t *testing.T) {
	r := outcomeFixture(t)
	r.atOnce(t, 1)
	r.s.StartGoalSupervisor()
	o, err := r.s.CreateOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	first := r.at(t, o.ID, 0, isFollowed)
	second := r.at(t, o.ID, 1, hasNoTurn)
	if !strings.Contains(second.Note, "one pipeline work at a time") {
		t.Fatalf("a waiting pipeline does not say why: %q", second.Note)
	}
	r.startsNothingMore(t, 1)
	r.restart(t)
	r.startsNothingMore(t, 1)
	r.needsThePerson(t, first.ConversationID)
	if second = r.at(t, o.ID, 1, isFollowed); second.Place != "held" {
		t.Fatalf("a started pipeline has no place: %+v", second)
	}
	r.restart(t)
	r.startsNothingMore(t, 2)
	if asked := r.starter.asked(); asked[0].Title != "Export API" || asked[1].Title != "Export button" {
		t.Fatalf("launches: %+v", asked)
	}
}

// Outcomes are carried on side by side, and still take one place between them.
func TestOutcomesShareAMachinesPlacesInTheOrderTheyWereApproved(t *testing.T) {
	r := outcomeFixture(t)
	r.atOnce(t, 2)
	r.s.StartGoalSupervisor()
	var all []store.GafferOutcome
	for i := range 5 {
		all = append(all, r.one(t, "Task "+strconv.Itoa(i)))
	}
	r.at(t, all[4].ID, 0, hasNoTurn)
	r.startsNothingMore(t, 2)
	for done := 0; done < 3; done++ {
		// The two that work are the oldest two not yet finished with.
		row := r.at(t, all[done].ID, 0, isFollowed)
		r.at(t, all[done+1].ID, 0, isFollowed)
		r.startsNothingMore(t, done+2)
		r.needsThePerson(t, row.ConversationID)
		r.at(t, all[done+2].ID, 0, isFollowed)
	}
}

// Work that has begun is finished before new work starts: a pipeline keeps its
// place from one stage to the next, gives it up at Ready to merge, and goes
// first when it comes back.
func TestAPipelineKeepsItsPlaceBetweenStagesAndGoesFirstWhenItComesBack(t *testing.T) {
	r := outcomeFixture(t)
	r.atOnce(t, 1)
	r.s.StartGoalSupervisor()
	in := r.in
	in.Sessions = []OutcomeSession{{Title: "Long", Prompt: "Do the long one.", Stages: []OutcomeStageInput{{Kind: "code", Tool: "opencode"}, {Kind: "review", Tool: "opencode"}, {Kind: "merge", Tool: "opencode"}}}}
	long, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	code := r.at(t, long.ID, 0, isFollowed)
	next, last := r.one(t, "Next"), r.one(t, "Last")
	r.at(t, next.ID, 0, hasNoTurn)
	r.at(t, last.ID, 0, hasNoTurn)
	r.s.stageHandedOver(r.p.UserID, code.ConversationID, "Coded.", "person")
	review := r.at(t, long.ID, 0, func(p store.GafferOutcomeSession) bool { return isFollowed(p) && p.Stage == 1 })
	r.startsNothingMore(t, 2)
	r.s.stageHandedOver(r.p.UserID, review.ConversationID, "Reviewed.", "person")
	r.at(t, long.ID, 0, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" && p.Place == "" })
	working := r.at(t, next.ID, 0, isFollowed)
	r.approveMerge(t, long.ID)
	r.at(t, long.ID, 0, hasNoTurn)
	r.startsNothingMore(t, 3)
	r.needsThePerson(t, working.ConversationID)
	r.at(t, long.ID, 0, func(p store.GafferOutcomeSession) bool { return isFollowed(p) && p.Stage == 2 })
	r.at(t, last.ID, 0, hasNoTurn)
	r.startsNothingMore(t, 4)
}

// Stopping an outcome takes its waiting pipelines out of the queue.
func TestAStoppedOutcomeLeavesTheQueue(t *testing.T) {
	r := outcomeFixture(t)
	r.atOnce(t, 1)
	r.s.StartGoalSupervisor()
	first, stopped, last := r.one(t, "First"), r.one(t, "Stopped"), r.one(t, "Last")
	working := r.at(t, first.ID, 0, isFollowed)
	r.at(t, stopped.ID, 0, hasNoTurn)
	r.at(t, last.ID, 0, hasNoTurn)
	if o, err := r.s.StopOutcome(r.p.UserID, stopped.ID, mustOutcome(t, r, stopped.ID).Revision); err != nil || o.Sessions[0].State != "cancelled" {
		t.Fatalf("stop: %+v %v", o.Sessions, err)
	}
	r.needsThePerson(t, working.ConversationID)
	r.at(t, last.ID, 0, isFollowed)
	r.startsNothingMore(t, 2)
}

// A launch reet cannot confirm may be running, so it keeps its place.
func TestALaunchThatMayHaveStartedKeepsItsPlace(t *testing.T) {
	r := outcomeFixture(t)
	r.atOnce(t, 1)
	r.starter.unanswered = "First"
	r.s.StartGoalSupervisor()
	first, last := r.one(t, "First"), r.one(t, "Last")
	r.at(t, first.ID, 0, Uncertain)
	r.at(t, last.ID, 0, hasNoTurn)
	r.startsNothingMore(t, 1)
}

// The pipeline that will free a microVM may itself be waiting for its turn, so
// one that waits for a microVM does not keep the machine's place.
func TestAPipelineWaitingForAMicroVMGivesItsPlaceBack(t *testing.T) {
	r := outcomeFixture(t)
	r.atOnce(t, 1)
	vms := &vmsFake{known: true, free: 0}
	inVM := eachInVM(t, r, vms)
	r.at(t, inVM.ID, 0, func(p store.GafferOutcomeSession) bool {
		return strings.Contains(p.Note, "Waiting for a microVM place") && p.Place == ""
	})
	plain := r.one(t, "On the machine")
	r.at(t, plain.ID, 0, isFollowed)
}

func TestNoLimitLeavesTheRecordAsItWas(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	o, err := r.s.CreateOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		if row := r.at(t, o.ID, i, isFollowed); row.Place != "" {
			t.Fatalf("a place with no limit: %+v", row)
		}
	}
	if _, err := r.s.SaveCrew(r.p.UserID, store.GafferCrew{PipelinesAtOnce: store.MaxActiveGafferGoals + 1}); err == nil {
		t.Fatal("a limit past what Gaffer follows was saved")
	}
}

// Outcomes that ask in the same moment never take the last place together.
func TestOutcomesAskingTogetherTakeOnePlaceBetweenThem(t *testing.T) {
	r := outcomeFixture(t)
	r.atOnce(t, 1)
	r.s.StartGoalSupervisor()
	// A fenced controller starts nothing, so all of them ask when it is lifted.
	if _, err := r.st.SetFence(""); err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		in := r.in
		in.Sessions = []OutcomeSession{{Title: "Task " + strconv.Itoa(i), Prompt: "Do it. Do not merge."}}
		if _, err := r.s.CreateOutcome(r.p.UserID, in); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.st.LiftFence(); err != nil {
		t.Fatal(err)
	}
	r.s.wakeOutcomes()
	deadline := time.Now().Add(15 * time.Second)
	for waiting := 0; waiting < 2; {
		if time.Now().After(deadline) {
			t.Fatalf("%d of 2 wait for their turn", waiting)
		}
		time.Sleep(10 * time.Millisecond)
		rows, err := r.st.GafferOutcomesFor(r.p.UserID)
		if err != nil {
			t.Fatal(err)
		}
		waiting = 0
		for _, o := range rows {
			if hasNoTurn(o.Sessions[0]) {
				waiting++
			}
		}
	}
	r.startsNothingMore(t, 1)
}

// An outcome that only waits for its turn starts nothing, so a queue is longer
// than the three outcomes that may be starting at once, up to a limit of its own.
func TestAQueueHoldsMoreOutcomesThanMayStartAtOnce(t *testing.T) {
	r := outcomeFixture(t)
	r.atOnce(t, 1)
	r.s.StartGoalSupervisor()
	r.at(t, r.one(t, "First").ID, 0, isFollowed)
	for i := range 6 {
		r.at(t, r.one(t, "Task "+strconv.Itoa(i)).ID, 0, hasNoTurn)
	}
	r.startsNothingMore(t, 1)
	r.s.Close()
	for i := 6; ; i++ {
		_, err := r.st.CreateGafferOutcomeFor(r.p.UserID, store.GafferOutcome{ID: fmt.Sprintf("%032x", i+1), AgentID: r.project.Host, Sessions: []store.GafferOutcomeSession{{Key: "a", Place: "waiting"}}})
		if i < store.MaxGafferOutcomes && err != nil {
			t.Fatalf("outcome %d of the queue: %v", i, err)
		}
		if i == store.MaxGafferOutcomes {
			if !errors.Is(err, store.ErrGafferQueueFull) {
				t.Fatalf("a queue past its limit: %v", err)
			}
			break
		}
	}
}

// A free place goes to the pipeline first in line, whichever asks first: work
// that has begun, then the older outcome, then the order in the plan.
func TestAFreePlaceGoesToThePipelineFirstInLine(t *testing.T) {
	r := outcomeFixture(t)
	r.atOnce(t, 1)
	add := func(n byte, rows ...store.GafferOutcomeSession) store.GafferOutcome {
		o, err := r.st.CreateGafferOutcomeFor(r.p.UserID, store.GafferOutcome{ID: request(n), AgentID: r.project.Host, Sessions: rows})
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(3 * time.Millisecond)
		return o
	}
	older := add(1, store.GafferOutcomeSession{Key: "a", Place: "waiting"}, store.GafferOutcomeSession{Key: "b", Place: "waiting"})
	begun := add(2, store.GafferOutcomeSession{Key: "a", Place: "waiting", WorkDir: "/work/begun"})
	ask := func(o store.GafferOutcome, i int) bool {
		t.Helper()
		o = mustOutcome(t, r, o.ID)
		placed, _ := r.s.takePlace(context.Background(), o, o.Sessions[i])
		return placed
	}
	finish := func(o store.GafferOutcome, i int) {
		t.Helper()
		if _, err := r.s.outcomeStep(r.p.UserID, o.ID, func(o *store.GafferOutcome) bool { o.Sessions[i].State = "done"; return true }); err != nil {
			t.Fatal(err)
		}
	}
	if ask(older, 1) || ask(older, 0) || !ask(begun, 0) || ask(older, 0) {
		t.Fatal("new work went before work that had begun")
	}
	finish(begun, 0)
	if ask(older, 1) || !ask(older, 0) || ask(older, 1) {
		t.Fatal("the second pipeline went before the first")
	}
	finish(older, 0)
	if !ask(older, 1) {
		t.Fatal("the last in line never got its turn")
	}
}

// The person has a waiting pipeline start next: it goes before older ones, but
// not before work that has begun, and the latest choice goes first.
func TestAPipelineThePersonHasStartNextGoesBeforeOlderOnes(t *testing.T) {
	r := outcomeFixture(t)
	r.atOnce(t, 1)
	r.s.StartGoalSupervisor()
	var all []store.GafferOutcome
	for i := range 4 {
		all = append(all, r.one(t, "Task "+strconv.Itoa(i)))
	}
	r.at(t, all[0].ID, 0, isFollowed)
	for _, i := range []int{2, 3} {
		time.Sleep(3 * time.Millisecond)
		if err := r.queue(t, all[i].ID, "a", "next"); err != nil {
			t.Fatal(err)
		}
		r.at(t, all[i].ID, 0, func(p store.GafferOutcomeSession) bool { return strings.HasPrefix(p.Note, "You had this start next.") })
	}
	begun := store.GafferOutcomeSession{Place: "waiting", WorkDir: "/work"}
	if next := mustOutcome(t, r, all[3].ID); !queuedBefore(store.GafferOutcome{ID: "x", Sessions: []store.GafferOutcomeSession{begun}}, 0, next, next.Sessions[0]) {
		t.Fatal("a pipeline started next went before work that had begun")
	}
	r.startsNothingMore(t, 1)
	for at, i := range []int{0, 3, 2, 1} {
		row := r.at(t, all[i].ID, 0, isFollowed)
		if row.Next != 0 {
			t.Fatalf("a started pipeline is still to start next: %+v", row)
		}
		r.startsNothingMore(t, at+1)
		r.needsThePerson(t, row.ConversationID)
	}
	if err := r.queue(t, all[1].ID, "a", "next"); err == nil {
		t.Fatal("a pipeline that has started was moved in the line")
	}
}

// One waiting pipeline can be stopped on its own, unless its work has begun.
func TestThePersonStopsOneWaitingPipeline(t *testing.T) {
	r := outcomeFixture(t)
	r.atOnce(t, 1)
	r.s.StartGoalSupervisor()
	first, second, third := r.one(t, "First"), r.one(t, "Second"), r.one(t, "Third")
	row := r.at(t, first.ID, 0, isFollowed)
	if err := r.queue(t, second.ID, "a", "stop"); err != nil {
		t.Fatal(err)
	}
	if got := mustOutcome(t, r, second.ID).Sessions[0]; got.State != "cancelled" || got.Place != "" {
		t.Fatalf("a stopped pipeline still waits: %+v", got)
	}
	if _, err := r.s.outcomeStep(r.p.UserID, third.ID, func(o *store.GafferOutcome) bool { o.Sessions[0].WorkDir = "/work"; return true }); err != nil {
		t.Fatal(err)
	}
	if err := r.queue(t, third.ID, "a", "stop"); err == nil {
		t.Fatal("a pipeline whose work had begun was stopped as if it had not")
	}
	r.needsThePerson(t, row.ConversationID)
	r.at(t, third.ID, 0, isFollowed)
	r.startsNothingMore(t, 2)
}

// awayStarter is the fixture's machine, able to lose its connection.
type awayStarter struct {
	*outcomeStarterFake
	away atomic.Bool
}

func (a *awayStarter) OutcomeMachineAway(int64, string) string {
	if a.away.Load() {
		return "Workshop"
	}
	return ""
}

func waitsFor(words string) func(store.GafferOutcomeSession) bool {
	return func(p store.GafferOutcomeSession) bool { return hasNoTurn(p) && strings.Contains(p.Note, words) }
}

// Work queued for a machine that is away waits for it, through a restart, and
// starts once when it is back, with a limit or without one.
func TestQueuedWorkWaitsForAMachineThatIsAway(t *testing.T) {
	for _, limit := range []int{0, 1} {
		t.Run(strconv.Itoa(limit), func(t *testing.T) {
			r := outcomeFixture(t)
			r.atOnce(t, limit)
			machine := &awayStarter{outcomeStarterFake: r.starter}
			machine.away.Store(true)
			r.s.SetSessionStarter(machine)
			r.s.StartGoalSupervisor()
			o := r.one(t, "Task")
			r.at(t, o.ID, 0, waitsFor("Waiting for Workshop, which is not connected"))
			r.startsNothingMore(t, 0)
			r.restart(t)
			r.s.SetSessionStarter(machine)
			r.startsNothingMore(t, 0)
			machine.away.Store(false)
			if row := r.at(t, o.ID, 0, isFollowed); row.Place == "waiting" {
				t.Fatalf("a started pipeline is still in line: %+v", row)
			}
			r.startsNothingMore(t, 1)
		})
	}
}

// A machine that goes away as a stage is about to start has not refused it.
func TestALaunchThatFoundItsMachineGoneWaitsForIt(t *testing.T) {
	r := outcomeFixture(t)
	machine := &awayStarter{outcomeStarterFake: r.starter}
	r.starter.refusal = func(n int, _ OutcomeLaunch) error {
		if n > 0 {
			return nil
		}
		machine.away.Store(true)
		return LaunchUnknown("That machine is offline.")
	}
	r.s.SetSessionStarter(machine)
	r.s.StartGoalSupervisor()
	o := r.one(t, "Task")
	r.at(t, o.ID, 0, waitsFor("Waiting for Workshop"))
	machine.away.Store(false)
	r.at(t, o.ID, 0, isFollowed)
	r.startsNothingMore(t, 2)
}

// A pause starts nothing new, not even the next stage of work that has begun,
// leaves the session at work alone and survives a restart.
func TestAPausedQueueStartsNothingUntilItIsResumed(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	in := r.in
	in.Sessions = []OutcomeSession{{Title: "Long", Prompt: "Do the long one.", Stages: []OutcomeStageInput{{Kind: "code", Tool: "opencode"}, {Kind: "review", Tool: "opencode"}}}}
	long, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	code := r.at(t, long.ID, 0, isFollowed)
	if err := r.s.PauseQueue(r.p.UserID, true); err != nil {
		t.Fatal(err)
	}
	next := r.one(t, "Next")
	r.at(t, next.ID, 0, waitsFor("Paused:"))
	if row := mustOutcome(t, r, long.ID).Sessions[0]; row.State != "following" || len(r.starter.ended) != 0 {
		t.Fatalf("a pause touched the work in hand: %+v", row)
	}
	r.s.stageHandedOver(r.p.UserID, code.ConversationID, "Coded.", "gaffer")
	if row := r.at(t, long.ID, 0, waitsFor("Paused:")); row.Stage != 1 {
		t.Fatalf("the next stage is not the one held: %+v", row)
	}
	r.restart(t)
	r.startsNothingMore(t, 1)
	if err := r.s.PauseQueue(r.p.UserID, false); err != nil {
		t.Fatal(err)
	}
	r.at(t, long.ID, 0, isFollowed)
	r.at(t, next.ID, 0, isFollowed)
	r.startsNothingMore(t, 3)
}
