package store

import (
	"database/sql"
	"testing"
	"time"
)

// A worker's turn ending, or a question being answered, must not wait out the 15 second look the goal last chose.
// QuickenGafferGoals makes only the goals that are still following that one session due, and moves nothing else.
// A change that is not the end of a turn (a wait ending, a turn starting) gives an active goal nothing to do, so it
// moves only a goal held for the person.
func TestAWorkersChangeMakesOnlyItsFollowingGoalsDueAtOnce(t *testing.T) {
	s := newStore(t)
	uid := limitUser(t, s, "wake@example.test")
	later := time.Now().Add(time.Hour).UnixMilli()
	far := func(g *GafferGoal) { g.NextAt = later }
	active := limitGoal(t, s, uid, 1, "active", far)
	other := limitGoal(t, s, uid, 2, "active", far)
	held := limitGoal(t, s, uid, 3, "needs_user", func(g *GafferGoal) { g.NextAt, g.WaitingOnWorker = later, true })
	needsYou := limitGoal(t, s, uid, 4, "needs_user", far)
	reviewing := limitGoal(t, s, uid, 5, "active", func(g *GafferGoal) { g.NextAt, g.ActiveTurnID = later, "turn" })
	stopped := limitGoal(t, s, uid, 6, "stopped", far)

	at := time.Now().UnixMilli()
	for _, g := range []GafferGoal{active, held} {
		n, err := s.QuickenGafferGoals(uid, g.SessionID, at, true)
		if err != nil || n != 1 {
			t.Fatal("goal not made due", g.SessionID, n, err)
		}
		after, _ := s.GafferGoalFor(uid, g.ConversationID)
		// Only the next look moves: the goal does not look freshly updated and no pinned revision changes.
		if after.NextAt != at || after.Revision != g.Revision || after.UpdatedAt != g.UpdatedAt || after.Note != g.Note {
			t.Fatal("more than the next look changed", g, after)
		}
	}
	for _, g := range []GafferGoal{needsYou, reviewing, stopped} {
		if n, err := s.QuickenGafferGoals(uid, g.SessionID, at, true); err != nil || n != 0 {
			t.Fatal("a goal that is not following the worker was woken", g.State, n, err)
		}
		if after, _ := s.GafferGoalFor(uid, g.ConversationID); after.NextAt != later {
			t.Fatal("a goal that is not following the worker moved", g.State, after.NextAt)
		}
	}
	if after, _ := s.GafferGoalFor(uid, other.ConversationID); after.NextAt != later {
		t.Fatal("another session's goal was woken", after.NextAt)
	}
	// Already due: still counted, so the supervisor is woken to take it at once and not at its next tick, and its look
	// is not put later than it was.
	if n, err := s.QuickenGafferGoals(uid, active.SessionID, at+1000, true); err != nil || n != 1 {
		t.Fatal("a due goal was not counted", n, err)
	}
	if after, _ := s.GafferGoalFor(uid, active.ConversationID); after.NextAt != at {
		t.Fatal("a due goal's look was moved", after.NextAt, at)
	}
	// The supervisor's own query now finds exactly the two that were woken.
	due, err := s.DueGafferGoals(at)
	if err != nil || len(due) != 2 {
		t.Fatal("due goals", len(due), err)
	}
	// A change that does not end a turn leaves an active goal alone and still moves a held one.
	again := time.Now().Add(time.Hour).UnixMilli()
	for _, g := range []GafferGoal{active, held} {
		if err := s.withTx(func(tx *sql.Tx) error { g.NextAt = again; return setGoalNextLook(tx, g, again) }); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := s.QuickenGafferGoals(uid, active.SessionID, at, false); err != nil || n != 0 {
		t.Fatal("a turn that has not ended woke an active goal", n, err)
	}
	if n, err := s.QuickenGafferGoals(uid, held.SessionID, at, false); err != nil || n != 1 {
		t.Fatal("a wait that ended did not wake the held goal", n, err)
	}
}
