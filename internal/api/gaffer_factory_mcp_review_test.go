package api

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
)

// setGoalReview gives a goal the summary Gaffer's last review left, as a finished review does.
func setGoalReview(t *testing.T, st *store.Store, conversation, text string) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(st.Dir(), "reet.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`UPDATE gaffer_goals SET data=json_set(data,'$.summary',?) WHERE conversation_id=?`, text, conversation); err != nil {
		t.Fatal(err)
	}
}

// A pipeline whose goal needs the person says "read its latest review", so the outcome's read carries that review,
// clipped, for a connection that may read session text.
func TestFactoryMCPReadCarriesGaffersLatestReview(t *testing.T) {
	t.Parallel()
	s, user, write := factoryMCPFixture(t)
	ctx := context.Background()
	session, conversation := operatorGoal(t, s, user.ID, "Gaffer needs your decision. Read its latest review.")
	o := factoryRecord(t, s, user.ID, "c", "following", func(p *store.GafferOutcomeSession) { p.SessionID, p.ConversationID = session, conversation })
	read := func() map[string]any {
		out, err := s.executeMCPFactory(ctx, write, "reet_get_factory_outcome", map[string]any{"outcome_id": o.ID})
		if err != nil {
			t.Fatal(err)
		}
		goal, _ := pipelinesOf(t, out["outcome"])[0]["goal"].(map[string]any)
		return goal
	}
	// A goal that has not been reviewed has no review to show.
	if goal := read(); goal["review"] != nil {
		t.Fatalf("a goal with no review: %v", goal)
	}
	setGoalReview(t, s.st, conversation, "The file is written but not committed. "+strings.Repeat("More detail. ", 300)+"Tail.")
	got, _ := read()["review"].(string)
	if !strings.HasPrefix(got, "The file is written but not committed.") || len(got) > mcpReviewBytes+3 || strings.Contains(got, "Tail.") {
		t.Fatalf("the goal's review: %d bytes, %.80q", len(got), got)
	}
	// The store keeps 2,000 bytes of a review, and the part that says what the person must decide comes last.
	whole := strings.Repeat("x", 1990) + "decide me"
	setGoalReview(t, s.st, conversation, whole)
	if got, _ := read()["review"].(string); got != whole {
		t.Fatalf("a review the store keeps whole: %d of %d bytes", len(got), len(whole))
	}
}
