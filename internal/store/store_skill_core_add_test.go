package store

import (
	"testing"
	"time"
)

func TestCoreAddMigrationKeepsReceiptsWithoutReplayingWork(t *testing.T) {
	s, uid, agent, _ := observationFixture(t)
	now := time.Now()
	agents := []string{agent.ID}
	for _, name := range []string{"legacy-waiting", "legacy-claimed"} {
		a, _, err := s.EnrollSyncAgent(uid, name, "test")
		if err != nil {
			t.Fatal(err)
		}
		agents = append(agents, a.ID)
	}
	if _, err := s.db.Exec(`CREATE TABLE skill_core_adds
		(agent_id TEXT PRIMARY KEY,user_id INTEGER,id TEXT,version INTEGER,reported_at INTEGER,name TEXT,
		revision TEXT,state TEXT,expires_at INTEGER)`); err != nil {
		t.Fatal(err)
	}
	for i, state := range []string{"added", "waiting", "claimed"} {
		if _, err := s.db.Exec(`INSERT INTO skill_core_adds VALUES(?,?,?,?,?,?,?,?,?)`,
			agents[i], uid, state, 1, now.UnixMilli(), "fixture", "saved", state, now.Add(time.Minute).UnixMilli()); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := s.migrateCoreAdds(); err != nil {
			t.Fatal(err)
		}
	}
	for i, want := range []string{"added", "changed", "unconfirmed"} {
		got, err := s.CoreAddReceiptFor(uid, agents[i], now)
		if err != nil || got == nil || len(got.Items) != 1 || got.State != want {
			t.Fatalf("receipt %d: %+v / %v", i, got, err)
		}
		id, err := s.NextCoreAddFor(uid, agents[i], now, false)
		if err != nil || id != "" {
			t.Fatalf("an earlier grant was replayed: %q / %v", id, err)
		}
	}
}

func TestCoreAddQueueMovesPastUnconfirmedClaim(t *testing.T) {
	now := time.Now()
	rows := []coreAddRow{
		{receipt: CoreAddReceipt{ID: "first", State: "claimed", ExpiresAt: now.Add(10 * time.Minute).UnixMilli()}, claimUntil: now.Add(time.Second).UnixMilli()},
		{receipt: CoreAddReceipt{ID: "second", State: "waiting", ExpiresAt: now.Add(10 * time.Minute).UnixMilli()}},
	}
	if _, ok := nextCoreAdd(rows, now); ok {
		t.Fatal("sent another grant before the live one expired")
	}
	after := now.Add(time.Second)
	r, ok := nextCoreAdd(rows, after)
	if !ok || r.receipt.ID != "second" {
		t.Fatal("a missing receipt blocked the rest of the queue")
	}
	summary := coreAddSummary(rows, after)
	if summary.State != "waiting" || summary.Items[0].State != "unconfirmed" {
		t.Fatalf("uncertain receipt: %+v", summary)
	}
}
