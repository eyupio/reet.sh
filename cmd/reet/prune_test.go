package main

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
)

// REET_EVENTS_KEEP_DAYS sets how long activity is kept: a year unless set,
// for ever at 0, and a value that is not a count of days stops the start.
func TestEventsAreKeptForTheDaysSet(t *testing.T) {
	for v, want := range map[string]int{"": 365, "0": 0, "30": 30} {
		if n, err := eventsKeepDays(v); err != nil || n != want {
			t.Fatalf("REET_EVENTS_KEEP_DAYS=%q: %d, %v, want %d", v, n, err, want)
		}
	}
	for _, v := range []string{"-1", "a year", "1.5"} {
		if _, err := eventsKeepDays(v); err == nil {
			t.Fatalf("REET_EVENTS_KEEP_DAYS=%q was accepted", v)
		}
	}
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.AddEventFor(1, "ui", "old", "", nil); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(st.Dir(), "reet.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`UPDATE events SET at=?`, time.Now().AddDate(0, 0, -40).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	held := func() int {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM events`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	pruneExpired(st, 0)
	pruneExpired(st, 365)
	if held() != 1 {
		t.Fatal("an event 40 days old was dropped while activity is kept for ever, or for a year")
	}
	pruneExpired(st, 30)
	if held() != 0 {
		t.Fatal("an event 40 days old was kept past 30 days")
	}
}

// A session that runs out while the controller is up is dropped without a
// restart.
func TestPruneEveryDropsWhatExpiresWhileRunning(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	user, err := st.CreateUser("prune@example.com", "Prune", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	if err := st.CreateSession("expired", user.ID, now-1, "test"); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateSession("current", user.ID, now+int64(time.Hour/time.Millisecond), "test"); err != nil {
		t.Fatal(err)
	}
	// SessionUser looks past an expiry time of zero, so it sees a row until
	// the row is gone.
	held := func(id string) bool {
		_, ok, err := st.SessionUser(id, 0)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if !held("expired") {
		t.Fatal("the expired session was not stored")
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { pruneEvery(ctx, st, 365, 10*time.Millisecond); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for held("expired") {
		if time.Now().After(deadline) {
			t.Fatal("the expired session was never pruned")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !held("current") {
		t.Fatal("a session still in date was pruned")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("pruneEvery did not stop with its context")
	}
}
