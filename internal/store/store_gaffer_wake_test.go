package store

import (
	"testing"
	"time"
)

// A worker's turn ending, or a question being answered, must not wait out the 15 second look the goal last chose.
// QuickenGafferGoals makes only the goals that are still following that one session due, and moves nothing else.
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
		n, err := s.QuickenGafferGoals(uid, g.SessionID, at)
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
		if n, err := s.QuickenGafferGoals(uid, g.SessionID, at); err != nil || n != 0 {
			t.Fatal("a goal that is not following the worker was woken", g.State, n, err)
		}
		if after, _ := s.GafferGoalFor(uid, g.ConversationID); after.NextAt != later {
			t.Fatal("a goal that is not following the worker moved", g.State, after.NextAt)
		}
	}
	if after, _ := s.GafferGoalFor(uid, other.ConversationID); after.NextAt != later {
		t.Fatal("another session's goal was woken", after.NextAt)
	}
	// Already due: nothing to change, nothing counted.
	if n, err := s.QuickenGafferGoals(uid, active.SessionID, at+1); err != nil || n != 0 {
		t.Fatal("a due goal was counted again", n, err)
	}
	// The supervisor's own query now finds exactly the two that were woken.
	due, err := s.DueGafferGoals(at)
	if err != nil || len(due) != 2 {
		t.Fatal("due goals", len(due), err)
	}
}
