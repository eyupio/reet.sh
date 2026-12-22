package gaffer

import (
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
)

// The queue's ship gate for stage 5, on one backlog: with one place on the
// machine, it drains through a restart, a failure, a cancellation, a pause and
// a machine that goes away, one pipeline at a time, and starts each task once.
func TestABacklogDrainsOnceThroughEveryFailureOfTheQueue(t *testing.T) {
	r := outcomeFixture(t)
	r.atOnce(t, 1)
	machine := &awayStarter{outcomeStarterFake: r.starter}
	r.starter.refuse = map[string]string{"Fails · code": "The agent is not installed."}
	r.s.SetSessionStarter(machine)
	r.s.StartGoalSupervisor()
	restart := func() {
		t.Helper()
		r.restart(t)
		r.s.SetSessionStarter(machine)
	}
	task := func(title string) OutcomeSession {
		return OutcomeSession{Title: title, Prompt: "Do " + title + ". Do not merge.", Stages: []OutcomeStageInput{{Kind: "code", Tool: "opencode"}}}
	}
	approve := func(sessions ...OutcomeSession) store.GafferOutcome {
		t.Helper()
		in := r.in
		in.Sessions = sessions
		o, err := r.s.CreateOutcome(r.p.UserID, in)
		if err != nil {
			t.Fatal(err)
		}
		// It has asked for its turn before the next is approved.
		r.at(t, o.ID, 0, func(p store.GafferOutcomeSession) bool { return p.State != "waiting" || p.Place == "waiting" })
		return o
	}
	rows := map[string]store.GafferOutcome{}
	for _, title := range []string{"First", "Fails", "Stopped", "Third", "Fourth"} {
		rows[title] = approve(task(title))
	}
	onTop := task("On top")
	onTop.After = "Base"
	pair := approve(task("Base"), onTop)
	// finish ends a pipeline's only session as its reviewed hand-over does.
	finish := func(id string, i int) {
		t.Helper()
		row := r.at(t, id, i, isFollowed)
		r.s.stageHandedOver(r.p.UserID, row.ConversationID, "Done.", "gaffer")
	}
	started := func(titles ...string) {
		t.Helper()
		r.startsNothingMore(t, len(titles))
		for i, launch := range r.starter.asked() {
			if !strings.HasPrefix(launch.Title, titles[i]) {
				t.Fatalf("launch %d was of %q, want %q", i, launch.Title, titles[i])
			}
		}
	}

	r.at(t, rows["First"].ID, 0, isFollowed)
	r.at(t, pair.ID, 0, hasNoTurn)
	started("First")

	// Restart: the backlog is still there, and nothing starts twice.
	restart()
	started("First")

	// Cancellation: one waiting pipeline is taken out.
	if err := r.queue(t, rows["Stopped"].ID, "a", "stop"); err != nil {
		t.Fatal(err)
	}

	// Pause: the place is free and nothing takes it, through another restart.
	if err := r.s.PauseQueue(r.p.UserID, true); err != nil {
		t.Fatal(err)
	}
	finish(rows["First"].ID, 0)
	restart()
	started("First")

	// Failure: the next one fails, gives its place back, and the one after starts.
	if err := r.s.PauseQueue(r.p.UserID, false); err != nil {
		t.Fatal(err)
	}
	r.at(t, rows["Fails"].ID, 0, func(p store.GafferOutcomeSession) bool { return p.State == "failed" })
	r.at(t, rows["Third"].ID, 0, isFollowed)
	started("First", "Fails", "Third")

	// Away: what is left waits for the machine, and carries on when it is back.
	machine.away.Store(true)
	finish(rows["Third"].ID, 0)
	r.at(t, rows["Fourth"].ID, 0, waitsFor("not connected"))
	started("First", "Fails", "Third")
	machine.away.Store(false)
	finish(rows["Fourth"].ID, 0)

	// Dependency: the last one starts only once the one before it is done, not
	// when that one waits for the person and leaves the machine's place free.
	base := r.at(t, pair.ID, 0, isFollowed)
	r.needsThePerson(t, base.ConversationID)
	started("First", "Fails", "Third", "Fourth", "Base")
	finish(pair.ID, 0)
	finish(pair.ID, 1)
	started("First", "Fails", "Third", "Fourth", "Base", "On top")

	// Recovery: the failed one is tried again by itself, and nothing else runs again.
	r.starter.mu.Lock()
	r.starter.refuse = nil
	r.starter.mu.Unlock()
	failed := mustOutcome(t, r, rows["Fails"].ID)
	if _, err := r.s.RetryPipeline(r.p.UserID, failed.ID, "a", failed.Revision); err != nil {
		t.Fatal(err)
	}
	finish(failed.ID, 0)
	restart()
	started("First", "Fails", "Third", "Fourth", "Base", "On top", "Fails")
	want := map[string]string{"Stopped": "cancelled"}
	for title, o := range rows {
		state := want[title]
		if state == "" {
			state = "done"
		}
		if got := mustOutcome(t, r, o.ID).Sessions[0].State; got != state {
			t.Errorf("%s ended as %q, want %q", title, got, state)
		}
	}
	for _, row := range mustOutcome(t, r, pair.ID).Sessions {
		if row.State != "done" {
			t.Errorf("%s ended as %q", row.Title, row.State)
		}
	}
}
