//go:build linux || darwin

package terminalhost

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// agedRegistry rewrites one session's times, as if it last changed age ago.
func agedRegistry(t *testing.T, m *Manager, id string, age time.Duration) {
	t.Helper()
	r, err := m.loadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	s := r.Sessions[id]
	s.CreatedAt = time.Now().Add(-age).UnixMilli()
	s.UpdatedAt = s.CreatedAt
	r.Sessions[id] = s
	if err := m.saveRegistry(r); err != nil {
		t.Fatal(err)
	}
}

func TestRegistryDropsOldEndedSessionsAndKeepsRecentReceipts(t *testing.T) {
	m, _ := managerFixture(t)
	ctx := context.Background()
	for n := 1; n <= 3; n++ {
		createManaged(t, m, n)
	}
	for n := 1; n <= 2; n++ {
		if s, err := m.End(ctx, testRequestID(100+n), testSessionID(n)); err != nil || s.State != terminalproto.Ended {
			t.Fatal(s, err)
		}
	}
	// Session 1 ended long ago, session 2 just now, session 3 is old but runs.
	agedRegistry(t, m, testSessionID(3), 30*24*time.Hour)
	agedRegistry(t, m, testSessionID(1), registryKeep+time.Hour)
	r, err := m.loadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if _, kept := r.Sessions[testSessionID(1)]; kept || len(r.Sessions) != 2 || len(r.Operations) != 3 {
		t.Fatalf("old ended session was kept, or more was dropped: %d sessions, %d receipts", len(r.Sessions), len(r.Operations))
	}
	if r.Sessions[testSessionID(3)].State != terminalproto.Running {
		t.Fatal("an old running session was dropped")
	}
	// A retried end and a retried create of the recent session are still answered.
	if s, err := m.End(ctx, testRequestID(102), testSessionID(2)); err != nil || s.State != terminalproto.Ended {
		t.Fatal("retried end", s, err)
	}
	if s, err := m.Create(ctx, testRequestID(2), testSessionID(2), terminalproto.Create{Title: "Build", Cols: 80, Rows: 24}); err != nil || s.State != terminalproto.Ended {
		t.Fatal("retried create", s, err)
	}
}

func TestCreateIsRefusedAtSessionCapacity(t *testing.T) {
	m, _ := managerFixture(t)
	ctx := context.Background()
	in := terminalproto.Create{Title: "Build", Cols: 80, Rows: 24}
	r, err := m.loadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now().UnixMilli()
	for n := 1; n <= MaxLiveSessions; n++ {
		r.Sessions[testSessionID(n)] = ManagedSession{ID: testSessionID(n), Title: "Build", State: terminalproto.Running, CreatedAt: at, UpdatedAt: at, CreateRequestID: testRequestID(n)}
		r.Operations[receiptKey("create", testRequestID(n))] = operationReceipt{RequestID: testRequestID(n), SessionID: testSessionID(n), Kind: "create", Create: &in, Complete: true}
	}
	if err := m.saveRegistry(r); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Create(ctx, testRequestID(99), testSessionID(99), in); !errors.Is(err, ErrSessionCapacity) {
		t.Fatalf("create past capacity: %v", err)
	}
	if r, _ := m.loadRegistry(); len(r.Sessions) != MaxLiveSessions {
		t.Fatal("a refused create left a session behind")
	}
}

// The cap is one number for the machine: a chat kept outside the manager takes
// a slot too, and a session changing kind keeps the slot it has.
func TestCreateCountsLiveSessionsKeptOutsideTheManager(t *testing.T) {
	m, _ := managerFixture(t)
	ctx := context.Background()
	in := terminalproto.Create{Title: "Build", Cols: 80, Rows: 24}
	m.otherLive = func(id string) (int, bool, []string) { return MaxLiveSessions, id == testSessionID(2), nil }
	if _, err := m.Create(ctx, testRequestID(1), testSessionID(1), in); !errors.Is(err, ErrSessionCapacity) {
		t.Fatalf("a create with %d live chats: %v", MaxLiveSessions, err)
	}
	if s, err := m.Create(ctx, testRequestID(2), testSessionID(2), in); err != nil || s.State != terminalproto.Running {
		t.Fatalf("a session changing kind lost its slot: %v %v", s.State, err)
	}
	if n, err := m.LiveSessions(ctx); err != nil || n != 1 {
		t.Fatalf("live terminals: %d %v", n, err)
	}
	// A session in the middle of changing kind, live nowhere for a moment,
	// keeps its slot: another create cannot take it. One that is still a live
	// terminal is counted once.
	moving := []string{testSessionID(9)}
	m.otherLive = func(string) (int, bool, []string) { return MaxLiveSessions - 2, false, moving }
	if _, err := m.Create(ctx, testRequestID(3), testSessionID(3), in); !errors.Is(err, ErrSessionCapacity) {
		t.Fatalf("a create took the slot of a session changing kind: %v", err)
	}
	moving = []string{testSessionID(2)}
	if _, err := m.Create(ctx, testRequestID(3), testSessionID(3), in); err != nil {
		t.Fatalf("a session changing kind was counted twice: %v", err)
	}
}

func TestWorktreeGitRunsWithoutTheManagerLock(t *testing.T) {
	m, _, _, _, repo, _ := worktreeManager(t)
	ctx := context.Background()
	inGit, release := make(chan struct{}), make(chan struct{})
	m.git = func(ctx context.Context, dir string, args ...string) ([]byte, error) {
		if strings.Contains(strings.Join(args, " "), "worktree add") {
			close(inGit)
			<-release
		}
		return ExecGit(ctx, dir, args...)
	}
	created := make(chan error, 1)
	go func() {
		_, err := m.Create(ctx, testRequestID(1), testSessionID(1), worktreeCreate(repo, testRun))
		created <- err
	}()
	<-inGit
	// While git works, the rest of the manager answers.
	listed := make(chan error, 1)
	go func() { _, err := m.List(ctx); listed <- err }()
	select {
	case err := <-listed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("List waited for git worktree add")
	}
	if err := m.RenewAttachment(testSessionID(9), "attachment0123456789", 1, time.Second); !errors.Is(err, ErrAttachmentStale) {
		t.Fatal(err)
	}
	// A remove of the same worktree still waits for the create.
	removed := make(chan error, 1)
	go func() {
		_, err := m.WorktreeRemove(ctx, terminalproto.WorktreeRemove{Project: "p", Repo: "site", Run: testRun})
		removed <- err
	}()
	select {
	case err := <-removed:
		t.Fatal("remove ran beside the create", err)
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	if err := <-created; err != nil {
		t.Fatal(err)
	}
	<-removed
	if r, _ := m.loadRegistry(); r.Sessions[testSessionID(1)].State != terminalproto.Running {
		t.Fatal("the session was not registered after the worktree was made")
	}
}
