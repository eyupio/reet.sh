package api

import (
	"context"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
)

func factoryArchived(t *testing.T, s *server, uid int64, id string) bool {
	t.Helper()
	o, err := s.st.GafferOutcomeFor(uid, id)
	if err != nil {
		t.Fatal(err)
	}
	return o.ArchivedAt > 0
}

// A client puts a finished outcome away and brings it back, as the Factory
// page does. Each call says whether it changed anything.
func TestFactoryMCPPutsAFinishedOutcomeAwayAndBringsItBack(t *testing.T) {
	t.Parallel()
	s, user, write := factoryMCPFixture(t)
	ctx := context.Background()
	o := factoryRecord(t, s, user.ID, "e", "done", nil)
	call := func(archive bool) map[string]any {
		t.Helper()
		out, err := s.executeMCPFactory(ctx, write, "reet_archive_outcome", map[string]any{"outcome_id": o.ID, "archive": archive, "confirm": true})
		if err != nil {
			t.Fatalf("archive=%v: %v", archive, err)
		}
		return out
	}
	listed := func(includeArchived bool) int {
		t.Helper()
		out, err := s.executeMCPFactory(ctx, write, "reet_list_factory", map[string]any{"include_archived": includeArchived})
		if err != nil {
			t.Fatal(err)
		}
		return len(out["items"].([]any))
	}
	if out := call(false); out["applied"] != false {
		t.Fatalf("bringing back an outcome that was not put away: %v", out)
	}
	if out := call(true); out["applied"] != true || !factoryArchived(t, s, user.ID, o.ID) {
		t.Fatalf("putting it away: %v", out)
	}
	if listed(false) != 0 || listed(true) != 1 {
		t.Fatalf("an archived outcome is listed only when asked for: %d %d", listed(false), listed(true))
	}
	if out := call(true); out["applied"] != false {
		t.Fatalf("putting it away twice: %v", out)
	}
	if out := call(false); out["applied"] != true || factoryArchived(t, s, user.ID, o.ID) || listed(false) != 1 {
		t.Fatalf("bringing it back: %v", out)
	}
}

// An outcome that is still moving is not put away. Stopping it first is how a
// client finishes one: its sessions keep running, but it is no longer followed.
func TestFactoryMCPAnOutcomeStillMovingIsPutAwayOnlyOnceItIsStopped(t *testing.T) {
	t.Parallel()
	s, user, write := factoryMCPFixture(t)
	ctx := context.Background()
	// The session is a real one: the outcome supervisor stops following a pipeline whose session does not exist,
	// every ten seconds, and the outcome would then be finished before the first archive is tried.
	session, conversation := operatorGoal(t, s, user.ID, "Which database should this use?")
	o := factoryRecord(t, s, user.ID, "f", "following", func(p *store.GafferOutcomeSession) {
		p.SessionID, p.ConversationID = session, conversation
	})
	args := map[string]any{"outcome_id": o.ID, "confirm": true}
	_, err := s.executeMCPFactory(ctx, write, "reet_archive_outcome", args)
	if err == nil || !strings.Contains(err.Error(), "still moving") || !strings.Contains(err.Error(), "reet_stop_outcome") || !strings.Contains(err.Error(), "Nothing was changed") {
		t.Fatalf("archiving an outcome that is still moving: %v", err)
	}
	if factoryArchived(t, s, user.ID, o.ID) {
		t.Fatal("a refused archive changed the outcome")
	}
	if _, err := s.executeMCPFactory(ctx, write, "reet_stop_outcome", args); err != nil {
		t.Fatal(err)
	}
	if out, err := s.executeMCPFactory(ctx, write, "reet_archive_outcome", args); err != nil || out["applied"] != true || !factoryArchived(t, s, user.ID, o.ID) {
		t.Fatalf("archiving the stopped outcome: %v %v", out, err)
	}
}

// Putting an outcome away starts nothing, so a controller with remote
// sessions off still does it, as it still stops one.
func TestFactoryMCPPutsAnOutcomeAwayWithRemoteSessionsOff(t *testing.T) {
	t.Parallel()
	s, user, write := factoryMCPFixture(t)
	off := false
	s.terminalOverride.Store(&off)
	o := factoryRecord(t, s, user.ID, "a", "done", nil)
	if out, err := s.executeMCPFactory(context.Background(), write, "reet_archive_outcome", map[string]any{"outcome_id": o.ID, "confirm": true}); err != nil || out["applied"] != true {
		t.Fatalf("archive with remote sessions off: %v %v", out, err)
	}
}
