package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/sealed"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func terminalFixture(t *testing.T) (*Store, int64, SyncAgent, RemoteAgentCapabilities) {
	t.Helper()
	s := newStore(t)
	uid, err := s.DefaultOwner()
	if err != nil {
		t.Fatal(err)
	}
	a, c := terminalAgent(t, s, uid, "laptop")
	return s, uid, a, c
}
func terminalAgent(t *testing.T, s *Store, uid int64, host string) (SyncAgent, RemoteAgentCapabilities) {
	t.Helper()
	a, _, err := s.EnrollSyncAgent(uid, host, "test")
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.BeginRemoteConnectionFor(uid, a.ID, syncID(), terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "tester", TerminalEnabled: true, HealthEnabled: true, Readiness: terminalproto.Ready})
	if err != nil {
		t.Fatal(err)
	}
	return a, c
}
func createTerminal(t *testing.T, s *Store, uid int64, a SyncAgent, c RemoteAgentCapabilities) TerminalSession {
	t.Helper()
	got, created, err := s.ReserveTerminalCreateFor(uid, a.ID, syncID(), c.Generation, terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24})
	if err != nil || !created {
		t.Fatalf("reserve: created=%v err=%v", created, err)
	}
	return got
}
func TestTerminalIdempotencyRestartAndGenerationFencing(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	request := syncID()
	in := terminalproto.Create{Title: "Build", Cols: 80, Rows: 24}
	first, created, err := s.ReserveTerminalCreateFor(uid, a.ID, request, c.Generation, in)
	if err != nil || !created {
		t.Fatal(err)
	}
	// Rename changes display metadata but not the original creation parameters.
	if err := s.RenameTerminalFor(uid, first.ID, "Renamed"); err != nil {
		t.Fatal(err)
	}
	other, err := Open(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	again, created, err := other.ReserveTerminalCreateFor(uid, a.ID, request, c.Generation, in)
	if err != nil || created || again.ID != first.ID || again.Title != "Renamed" {
		t.Fatalf("lost acknowledgment created another session: %+v %v %v", again, created, err)
	}
	changed := in
	changed.Cols++
	if _, _, err := s.ReserveTerminalCreateFor(uid, a.ID, request, c.Generation, changed); !errors.Is(err, ErrTerminalConflict) {
		t.Fatal("changed request accepted", err)
	}
	c2, err := s.BeginRemoteConnectionFor(uid, a.ID, syncID(), c.Capabilities)
	if err != nil || c2.Generation != c.Generation+1 {
		t.Fatal(err)
	}
	if err := s.ObserveTerminalStateFor(uid, a.ID, first.ID, c.Generation, terminalproto.Running, nil); !errors.Is(err, ErrTerminalConflict) {
		t.Fatal("stale generation accepted", err)
	}
	if _, _, err := s.ReserveTerminalCreateFor(uid, a.ID, request, c.Generation, in); err != nil {
		t.Fatal("metadata retry depends on obsolete transport", err)
	}
	if err := s.ObserveTerminalStateFor(uid, a.ID, first.ID, c2.Generation, terminalproto.Running, nil); err != nil {
		t.Fatal(err)
	}
	endID := syncID()
	pending, err := s.RequestTerminalEndFor(uid, a.ID, first.ID, endID)
	if err != nil || pending.State != terminalproto.EndRequested {
		t.Fatal(err)
	}
	// A delayed create ACK cannot erase a durable end request.
	if err := s.ObserveTerminalStateFor(uid, a.ID, first.ID, c2.Generation, terminalproto.Running, nil); err != nil {
		t.Fatal(err)
	}
	got, _ := s.TerminalSessionFor(uid, first.ID)
	if got.State != terminalproto.EndRequested {
		t.Fatal("end request lost")
	}
	if err := s.ObserveTerminalStateFor(uid, a.ID, first.ID, c2.Generation, terminalproto.Ended, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RequestTerminalEndFor(uid, a.ID, first.ID, endID); err != nil {
		t.Fatal("end retry", err)
	}
	if err := s.ObserveTerminalStateFor(uid, a.ID, first.ID, c2.Generation, terminalproto.Running, nil); !errors.Is(err, ErrTerminalConflict) {
		t.Fatal("resurrected final session", err)
	}
	ops, err := s.PendingTerminalOperationsFor(uid, a.ID, c2.Generation)
	if err != nil || len(ops) != 0 {
		t.Fatalf("completed work still pending: %+v %v", ops, err)
	}
	var sessions, operations int
	s.db.QueryRow(`SELECT COUNT(*) FROM terminal_sessions`).Scan(&sessions)
	s.db.QueryRow(`SELECT COUNT(*) FROM terminal_operations`).Scan(&operations)
	if sessions != 1 || operations != 2 {
		t.Fatalf("records: sessions=%d operations=%d", sessions, operations)
	}
}
func TestTerminalConcurrentReservationAcrossDatabaseHandles(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	other, err := Open(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	// Same logical request races through independent handles: exactly one row.
	var wg sync.WaitGroup
	results := make(chan error, 40)
	ids := make(chan string, 40)
	request := syncID()
	in := terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24}
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			target := s
			if i%2 == 1 {
				target = other
			}
			got, _, err := target.ReserveTerminalCreateFor(uid, a.ID, request, c.Generation, in)
			results <- err
			ids <- got.ID
		}(i)
	}
	wg.Wait()
	var id string
	for i := 0; i < 20; i++ {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
		got := <-ids
		if id != "" && got != id {
			t.Fatal("duplicate shell reservation")
		}
		id = got
	}
	// Distinct requests race through independent handles: each creates its own
	// session, with no cap on how many one machine or account may hold.
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			target := s
			if i%2 == 1 {
				target = other
			}
			_, _, err := target.ReserveTerminalCreateFor(uid, a.ID, syncID(), c.Generation, in)
			results <- err
		}(i)
	}
	wg.Wait()
	for i := 0; i < 20; i++ {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	// A pending offline end does not block a new session either.
	if _, err := s.RequestTerminalEndFor(uid, a.ID, id, syncID()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.ReserveTerminalCreateFor(uid, a.ID, syncID(), c.Generation, in); err != nil {
		t.Fatal("pending end blocked a new session", err)
	}
	if err := s.ObserveTerminalStateFor(uid, a.ID, id, c.Generation, terminalproto.Lost, nil); err != nil {
		t.Fatal(err)
	}
	createTerminal(t, s, uid, a, c)
	var count int
	s.db.QueryRow(`SELECT COUNT(*) FROM terminal_sessions WHERE state IN ('creating','running','end_requested')`).Scan(&count)
	if count != 22 {
		t.Fatal(count)
	}
}

func TestEndDuringCreationSuppressesCreateDispatch(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	first := createTerminal(t, s, uid, a, c)
	second := createTerminal(t, s, uid, a, c)
	endRequest := syncID()
	if _, err := s.RequestTerminalEndFor(uid, a.ID, first.ID, endRequest); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RequestTerminalEndFor(uid, a.ID, second.ID, endRequest); !errors.Is(err, ErrTerminalConflict) {
		t.Fatal("end key rebound to another session", err)
	}
	ops, err := s.PendingTerminalOperationsFor(uid, a.ID, c.Generation)
	if err != nil || len(ops) != 2 || ops[0].Kind != "end" || ops[0].SessionID != first.ID || ops[1].Kind != "create" || ops[1].SessionID != second.ID || ops[1].Create == nil {
		t.Fatalf("unsafe dispatch order: %+v %v", ops, err)
	}
	if err := s.ObserveTerminalStateFor(uid, a.ID, first.ID, c.Generation, terminalproto.Ended, nil); err != nil {
		t.Fatal(err)
	}
	var state, code string
	if err := s.db.QueryRow(`SELECT state,result_code FROM terminal_operations WHERE session_id=? AND kind='create'`, first.ID).Scan(&state, &code); err != nil || state != "failed" || code != "not_found" {
		t.Fatal("never-created shell incorrectly acknowledged", state, code, err)
	}
	if err := s.ObserveTerminalStateFor(uid, a.ID, second.ID, c.Generation, terminalproto.Exited, new(int)); err != nil {
		t.Fatal(err)
	}
	one := 1
	if err := s.ObserveTerminalStateFor(uid, a.ID, second.ID, c.Generation, terminalproto.Exited, &one); !errors.Is(err, ErrTerminalConflict) {
		t.Fatal("conflicting exit result accepted", err)
	}
}
func TestTerminalAccountHasNoSessionCapAndRequestScope(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	request := syncID()
	in := terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24}
	for i := 0; i < 4; i++ {
		agent, caps := a, c
		if i > 0 {
			agent, caps = terminalAgent(t, s, uid, fmt.Sprintf("host-%d", i))
		}
		for j := 0; j < 8; j++ {
			key := syncID()
			if j == 0 {
				key = request
			}
			if _, created, err := s.ReserveTerminalCreateFor(uid, agent.ID, key, caps.Generation, in); err != nil || !created {
				t.Fatal(err)
			}
		}
	}
	last, lastCaps := terminalAgent(t, s, uid, "last")
	if _, created, err := s.ReserveTerminalCreateFor(uid, last.ID, request, lastCaps.Generation, in); err != nil || !created {
		t.Fatalf("a live session cap still applies: %v", err)
	}
	member, err := s.CreateUser("separate@example.com", "Separate", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	ma, mc := terminalAgent(t, s, member.ID, "last")
	if _, created, err := s.ReserveTerminalCreateFor(member.ID, ma.ID, request, mc.Generation, in); err != nil || !created {
		t.Fatal("another account shared request scope", err)
	}
}

func TestDefinitiveCreateFailureIsDurableAndNotRetried(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	request := syncID()
	in := terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24}
	first, _, err := s.ReserveTerminalCreateFor(uid, a.ID, request, c.Generation, in)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.FailTerminalCreateFor(uid, a.ID, request, c.Generation, terminalproto.Capacity); err != nil {
		t.Fatal(err)
	}
	stored, err := s.TerminalOperationFor(uid, a.ID, "create", request)
	if err != nil || stored.Code != terminalproto.Capacity || stored.State != "failed" || stored.SessionID != first.ID {
		t.Fatal("failure outcome missing", err)
	}
	if err := s.FailTerminalCreateFor(uid, a.ID, request, c.Generation, terminalproto.Capacity); err != nil {
		t.Fatal("duplicate failure", err)
	}
	if err := s.FailTerminalCreateFor(uid, a.ID, request, c.Generation, terminalproto.Denied); !errors.Is(err, ErrTerminalConflict) {
		t.Fatal("failure receipt changed", err)
	}
	again, created, err := s.ReserveTerminalCreateFor(uid, a.ID, request, c.Generation, in)
	if err != nil || created || again.ID != first.ID || again.State != terminalproto.Lost {
		t.Fatal("failed request replayed", err)
	}
	if pending, err := s.PendingTerminalOperationsFor(uid, a.ID, c.Generation); err != nil || len(pending) != 0 {
		t.Fatal("failed operation dispatched", err)
	}
	if err := s.ObserveTerminalStateFor(uid, a.ID, first.ID, c.Generation, terminalproto.Running, nil); !errors.Is(err, ErrTerminalConflict) {
		t.Fatal("failed session resurrected", err)
	}
	for i := 0; i < 8; i++ {
		createTerminal(t, s, uid, a, c)
	}
}
func TestTerminalOwnershipConsentAndRevocation(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	session := createTerminal(t, s, uid, a, c)
	admin, err := s.CreateUser("admin@example.com", "Admin", "admin", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.ReserveTerminalCreateFor(admin.ID, a.ID, syncID(), c.Generation, terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24}); !errors.Is(err, ErrRemoteNotFound) {
		t.Fatal("admin inherited shell", err)
	}
	if _, err := s.TerminalSessionFor(admin.ID, session.ID); !errors.Is(err, ErrRemoteNotFound) {
		t.Fatal("session leaked", err)
	}
	if err := s.RenameTerminalFor(admin.ID, session.ID, "Stolen"); !errors.Is(err, ErrRemoteNotFound) {
		t.Fatal(err)
	}
	if _, err := s.RequestTerminalEndFor(admin.ID, a.ID, session.ID, syncID()); !errors.Is(err, ErrRemoteNotFound) {
		t.Fatal(err)
	}
	if _, err := s.BeginRemoteConnectionFor(admin.ID, a.ID, syncID(), c.Capabilities); !errors.Is(err, ErrRemoteNotFound) {
		t.Fatal(err)
	}
	// Same-owner SQL cannot accidentally link a session to somebody else's agent.
	if _, err := s.db.Exec(`INSERT INTO terminal_sessions(id,user_id,agent_id,title,state,created_at,updated_at) VALUES(?,?,?,'Bad','creating',1,1)`, syncID(), admin.ID, a.ID); err == nil {
		t.Fatal("mismatched FK binding accepted")
	}
	disabled := c.Capabilities
	disabled.TerminalEnabled = false
	disabled.Readiness = terminalproto.DisabledLocally
	next, err := s.BeginRemoteConnectionFor(uid, a.ID, syncID(), disabled)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.ReserveTerminalCreateFor(uid, a.ID, syncID(), next.Generation, terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24}); !errors.Is(err, ErrTerminalNotReady) {
		t.Fatal("local opt-out ignored", err)
	}
	// Disabling access cannot prevent an already requested end from being durable.
	if _, err := s.RequestTerminalEndFor(uid, a.ID, session.ID, syncID()); err != nil {
		t.Fatal(err)
	}
	if err := s.ControlSyncAgent(uid, a.ID, "revoke"); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"remote_agent_capabilities", "terminal_sessions", "terminal_operations"} {
		var n int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil || n != 0 {
			t.Fatalf("revocation left %s rows=%d err=%v", table, n, err)
		}
	}
	replacement, _ := terminalAgent(t, s, uid, "laptop")
	if replacement.ID == a.ID {
		t.Fatal("enrollment identity reused")
	}
	if _, err := s.TerminalSessionFor(uid, session.ID); !errors.Is(err, ErrRemoteNotFound) {
		t.Fatal("old enrollment adopted", err)
	}
}
func TestTerminalDisabledUsersAndViewers(t *testing.T) {
	s := newStore(t)
	s.DefaultOwner()
	user, err := s.CreateUser("member@example.com", "Member", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	a, c := terminalAgent(t, s, user.ID, "host")
	session := createTerminal(t, s, user.ID, a, c)
	if err := s.UpdateUserRole(user.ID, "viewer"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.TerminalSessionFor(user.ID, session.ID); !errors.Is(err, ErrRemoteNotFound) {
		t.Fatal("viewer read terminal")
	}
	if _, _, err := s.ReserveTerminalCreateFor(user.ID, a.ID, syncID(), c.Generation, terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24}); !errors.Is(err, ErrRemoteNotFound) {
		t.Fatal("viewer created terminal", err)
	}
	if err := s.SetUserDisabled(user.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RemoteCapabilitiesFor(user.ID, a.ID); !errors.Is(err, ErrRemoteNotFound) {
		t.Fatal("disabled user read capabilities", err)
	}
	if err := s.DeleteUser(user.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	s.db.QueryRow(`SELECT COUNT(*) FROM terminal_sessions`).Scan(&n)
	if n != 0 {
		t.Fatal("account deletion left terminal metadata")
	}
}

func TestCapabilityRefreshCannotReenableFromStaleProcess(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	disabled := c.Capabilities
	disabled.TerminalEnabled = false
	disabled.Readiness = terminalproto.DisabledLocally
	if err := s.UpdateRemoteCapabilitiesFor(uid, a.ID, c.InstanceID, c.Generation, disabled); err != nil {
		t.Fatal(err)
	}
	got, err := s.RemoteCapabilitiesFor(uid, a.ID)
	if err != nil || got.Generation != c.Generation || got.Capabilities.TerminalEnabled {
		t.Fatal("capability refresh failed", err)
	}
	if _, _, err := s.ReserveTerminalCreateFor(uid, a.ID, syncID(), c.Generation, terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24}); !errors.Is(err, ErrTerminalNotReady) {
		t.Fatal("local disable ignored", err)
	}
	if err := s.UpdateRemoteCapabilitiesFor(uid, a.ID, syncID(), c.Generation, c.Capabilities); !errors.Is(err, ErrTerminalConflict) {
		t.Fatal("wrong process enabled access", err)
	}
	if err := s.UpdateRemoteCapabilitiesFor(uid, a.ID, c.InstanceID, c.Generation, c.Capabilities); err != nil {
		t.Fatal(err)
	}
	createTerminal(t, s, uid, a, c)
	next, err := s.BeginRemoteConnectionFor(uid, a.ID, syncID(), disabled)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateRemoteCapabilitiesFor(uid, a.ID, c.InstanceID, c.Generation, c.Capabilities); !errors.Is(err, ErrTerminalConflict) {
		t.Fatal("stale connection enabled access", err)
	}
	got, err = s.RemoteCapabilitiesFor(uid, a.ID)
	if err != nil || got.Generation != next.Generation || got.Capabilities.TerminalEnabled {
		t.Fatal("new process overwritten", err)
	}
}
func TestPrivateIdentityAndAdditiveMigration(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	uid, _ := s.DefaultOwner()
	a, secret, err := s.EnrollSyncAgent(uid, "existing", "old-version")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting("migration-preserved", "yes"); err != nil {
		t.Fatal(err)
	}
	// Simulate a database predating this stage, retaining all existing records.
	for _, table := range []string{"remote_health_summaries", "terminal_operations", "terminal_sessions", "remote_agent_capabilities", "private_transport_identity"} {
		if _, err := s.db.Exec(`DROP TABLE ` + table); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.AuthenticateSyncAgent(uid, a.ID, secret, "new-version"); err != nil {
		t.Fatal("enrollment migration", err)
	}
	if v, _ := s.GetSetting("migration-preserved"); v != "yes" {
		t.Fatal("setting lost")
	}
	if _, err := s.RemoteCapabilitiesFor(uid, a.ID); !errors.Is(err, ErrRemoteNotFound) {
		t.Fatal("existing enrollment implicitly enabled")
	}
	if _, found, err := s.PrivateIdentity(); err != nil || found {
		t.Fatal("identity silently generated")
	}
	key, _ := sealed.NewSealer(strings.Repeat("a", 32), "test")
	cipher, err := key.SealSecret(`{"format":"reet-tailcat-v1","private":"capability-secret"}`)
	if err != nil {
		t.Fatal(err)
	}
	record := PrivateIdentityRecord{1, cipher}
	if err := s.SavePrivateIdentityIfAbsent(record); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePrivateIdentityIfAbsent(record); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePrivateIdentityIfAbsent(PrivateIdentityRecord{1, strings.Repeat("A", 64)}); !errors.Is(err, ErrTerminalConflict) {
		t.Fatal("identity was overwritten", err)
	}
	if err := s.SavePrivateIdentityIfAbsent(PrivateIdentityRecord{1, "plaintext-secret"}); err == nil {
		t.Fatal("plaintext accepted")
	}
	got, found, err := s.PrivateIdentity()
	if err != nil || !found || got != record {
		t.Fatal("identity restore", err)
	}
	wrong, _ := sealed.NewSealer(strings.Repeat("b", 32), "test")
	if _, err := wrong.OpenSecret(got.Ciphertext); err == nil {
		t.Fatal("wrong sealing key opened identity")
	}
	encoded, _ := json.Marshal(got)
	if string(encoded) != "{}" || strings.Contains(fmt.Sprintf("%+v %#v", got, got), cipher) {
		t.Fatal("identity exposed by formatting/JSON")
	}
}

func TestStructuredSessionPersistsAndReadsBack(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	in := terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", Dir: "/home/tester/site", Structured: true, Trust: true}
	got, created, err := s.ReserveTerminalCreateFor(uid, a.ID, syncID(), c.Generation, in)
	if err != nil || !created || !got.Structured {
		t.Fatalf("reserve: %+v created=%v err=%v", got, created, err)
	}
	back, err := s.TerminalSessionFor(uid, got.ID)
	if err != nil || !back.Structured || back.Tool != "opencode" || back.Dir != in.Dir {
		t.Fatalf("read back: %+v %v", back, err)
	}
	list, err := s.TerminalSessionsFor(uid)
	if err != nil || len(list) != 1 || !list[0].Structured {
		t.Fatalf("list: %+v %v", list, err)
	}
}

func TestStructuredClineSessionIDRecordsAndResumes(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	id := "1793848855723_8zvJS_cli"
	dir := "/home/tester/site"
	got, _, err := s.ReserveTerminalCreateFor(uid, a.ID, syncID(), c.Generation, terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "cline", Structured: true, Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RecordTerminalACPSessionFor(uid, a.ID, got.ID, id); err != nil {
		t.Fatal(err)
	}
	// A handle from another adapter's namespace, and an OpenCode handle, are
	// refused for a Cline session.
	for _, wrong := range []string{"0b9f6a1c-3d2e-4f5a-8b7c-1234567890ab", "ses_other0000000000000000000001", "1793848303972_xxmw4"} {
		if err := s.RecordTerminalACPSessionFor(uid, a.ID, got.ID, wrong); !errors.Is(err, terminalproto.ErrInvalid) && !errors.Is(err, ErrTerminalConflict) {
			t.Fatalf("%s: %v", wrong, err)
		}
	}
	ok, err := s.CanResumeACPToolSessionFor(uid, a.ID, "cline", id, dir)
	if err != nil || ok {
		t.Fatalf("running chat resumable: %v %v", ok, err)
	}
	if err := s.ObserveTerminalStateFor(uid, a.ID, got.ID, c.Generation, terminalproto.Exited, nil); err != nil {
		t.Fatal(err)
	}
	ok, err = s.CanResumeACPToolSessionFor(uid, a.ID, "cline", id, dir)
	if err != nil || !ok {
		t.Fatalf("closed chat not resumable: %v %v", ok, err)
	}
	// The same handle is not a handle for another tool; the shape itself is
	// refused there, so the answer is invalid rather than a stale yes.
	if ok, err := s.CanResumeACPToolSessionFor(uid, a.ID, "opencode", id, dir); ok || !errors.Is(err, terminalproto.ErrInvalid) {
		t.Fatalf("cline handle resumed as opencode: %v %v", ok, err)
	}
}

func TestContinueFindsAChatThatEndedAsATerminal(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	id := "1793848855723_8zvJS_cli"
	dir := "/home/tester/site"
	got, _, err := s.ReserveTerminalCreateFor(uid, a.ID, syncID(), c.Generation, terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "cline", Structured: true, Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RecordTerminalACPSessionFor(uid, a.ID, got.ID, id); err != nil {
		t.Fatal(err)
	}
	if err := s.ObserveTerminalStateFor(uid, a.ID, got.ID, c.Generation, terminalproto.Running, nil); err != nil {
		t.Fatal(err)
	}
	// Switched to its TUI, then ended there.
	if err := s.SetTerminalStructuredFor(uid, got.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := s.ObserveTerminalStateFor(uid, a.ID, got.ID, c.Generation, terminalproto.Exited, nil); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.CanResumeACPToolSessionFor(uid, a.ID, "cline", id, dir); err != nil || !ok {
		t.Fatalf("chat that ended as a terminal not resumable: %v %v", ok, err)
	}
}

func TestStructuredACPSessionIDRecordsAndResumesOnlyClosed(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	id := "ses_fake000000000000000000000001"
	dir := "/home/tester/site"
	got, _, err := s.ReserveTerminalCreateFor(uid, a.ID, syncID(), c.Generation, terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", Structured: true, Trust: true, Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if got.ACPSessionID != "" {
		t.Fatal("new chat had an ACP id before the machine reported one")
	}
	if err := s.RecordTerminalACPSessionFor(uid, a.ID, got.ID, id); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordTerminalACPSessionFor(uid, a.ID, got.ID, id); err != nil {
		t.Fatal("same id was not idempotent")
	}
	if err := s.RecordTerminalACPSessionFor(uid, a.ID, got.ID, "ses_other0000000000000000000001"); !errors.Is(err, ErrTerminalConflict) {
		t.Fatalf("different id: %v", err)
	}
	ok, err := s.CanResumeACPSessionFor(uid, a.ID, id, dir)
	if err != nil || ok {
		t.Fatalf("running chat resumable: %v %v", ok, err)
	}
	if err := s.ObserveTerminalStateFor(uid, a.ID, got.ID, c.Generation, terminalproto.Exited, nil); err != nil {
		t.Fatal(err)
	}
	ok, err = s.CanResumeACPSessionFor(uid, a.ID, id, dir)
	if err != nil || !ok {
		t.Fatalf("closed chat not resumable: %v %v", ok, err)
	}
}

func TestSetTerminalYoloForStructuredSessionOnly(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	chat, created, err := s.ReserveTerminalCreateFor(uid, a.ID, syncID(), c.Generation, terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", Structured: true, Trust: true, Dir: "/tmp"})
	if err != nil || !created {
		t.Fatalf("reserve chat: %v %v", created, err)
	}
	if err := s.SetTerminalYoloFor(uid, chat.ID, true); err != nil {
		t.Fatal(err)
	}
	got, err := s.TerminalSessionFor(uid, chat.ID)
	if err != nil || !got.Yolo {
		t.Fatalf("yolo after set: %+v %v", got, err)
	}
	if err := s.SetTerminalYoloFor(uid, chat.ID, false); err != nil {
		t.Fatal(err)
	}
	got, _ = s.TerminalSessionFor(uid, chat.ID)
	if got.Yolo {
		t.Fatal("yolo did not clear")
	}
	shell := createTerminal(t, s, uid, a, c)
	if err := s.SetTerminalYoloFor(uid, shell.ID, true); !errors.Is(err, ErrRemoteNotFound) {
		t.Fatalf("plain shell accepted: %v", err)
	}
}

func TestACPResumeIsBoundToStoredToolAndFolder(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	id := "ses_toolbound000000000001"
	dir := "/home/tester/site"
	got, _, err := s.ReserveTerminalCreateFor(uid, a.ID, syncID(), c.Generation, terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", Structured: true, Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.RecordTerminalACPSessionFor(uid, a.ID, got.ID, id); err != nil {
		t.Fatal(err)
	}
	if err = s.ObserveTerminalStateFor(uid, a.ID, got.ID, c.Generation, terminalproto.Exited, nil); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		uid              int64
		agent, tool, dir string
		want             bool
	}{
		{uid, a.ID, "opencode", dir, true},
		{uid, a.ID, "opencode", dir + "/other", false},
		{uid + 1, a.ID, "opencode", dir, false},
		{uid, syncID(), "opencode", dir, false},
	} {
		ok, err := s.CanResumeACPToolSessionFor(tc.uid, tc.agent, tc.tool, id, tc.dir)
		if err != nil || ok != tc.want {
			t.Fatalf("%+v: %v %v", tc, ok, err)
		}
	}
	if _, err = s.db.Exec(`UPDATE terminal_sessions SET tool='codex' WHERE id=?`, got.ID); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.CanResumeACPToolSessionFor(uid, a.ID, "opencode", id, dir); err != nil || ok {
		t.Fatalf("another tool's history matched: %v %v", ok, err)
	}
}

func runningChat(t *testing.T, s *Store, uid int64, a SyncAgent, c RemoteAgentCapabilities, withACP bool) TerminalSession {
	t.Helper()
	chat, created, err := s.ReserveTerminalCreateFor(uid, a.ID, syncID(), c.Generation, terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", Structured: true, Trust: true, Dir: "/tmp"})
	if err != nil || !created {
		t.Fatalf("reserve chat: %v %v", created, err)
	}
	if withACP {
		if err := s.RecordTerminalACPSessionFor(uid, a.ID, chat.ID, "ses_fake000000000000000000000001"); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.ObserveTerminalStateFor(uid, a.ID, chat.ID, c.Generation, terminalproto.Running, nil); err != nil {
		t.Fatal(err)
	}
	return chat
}

func TestSetTerminalStructuredForFlipsRunningRow(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	chat := runningChat(t, s, uid, a, c, true)
	before, err := s.TerminalSessionFor(uid, chat.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []bool{false, false, true, true} {
		if err := s.SetTerminalStructuredFor(uid, chat.ID, want); err != nil {
			t.Fatalf("set %v: %v", want, err)
		}
		got, err := s.TerminalSessionFor(uid, chat.ID)
		if err != nil || got.Structured != want {
			t.Fatalf("structured after set %v: %+v %v", want, got, err)
		}
		if got.ACPSessionID != before.ACPSessionID || got.State != before.State || got.Model != before.Model || got.Yolo != before.Yolo || got.Dir != before.Dir {
			t.Fatalf("other columns changed: %+v vs %+v", got, before)
		}
	}
}

func TestSetTerminalStructuredForRefusesWithoutACPSessionID(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	chat := runningChat(t, s, uid, a, c, false)
	if err := s.SetTerminalStructuredFor(uid, chat.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTerminalStructuredFor(uid, chat.ID, true); !errors.Is(err, ErrTerminalConflict) {
		t.Fatalf("enable without acp id: %v", err)
	}
	got, _ := s.TerminalSessionFor(uid, chat.ID)
	if got.Structured {
		t.Fatal("structured flipped despite refusal")
	}
}

func TestSetTerminalStructuredForRefusesClosedRow(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	chat := runningChat(t, s, uid, a, c, true)
	if err := s.ObserveTerminalStateFor(uid, a.ID, chat.ID, c.Generation, terminalproto.Exited, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTerminalStructuredFor(uid, chat.ID, false); !errors.Is(err, ErrTerminalConflict) {
		t.Fatalf("closed row: %v", err)
	}
	got, _ := s.TerminalSessionFor(uid, chat.ID)
	if !got.Structured {
		t.Fatal("closed row changed")
	}
	// Even the value it already has is a conflict once the row is closed.
	if err := s.SetTerminalStructuredFor(uid, chat.ID, true); !errors.Is(err, ErrTerminalConflict) {
		t.Fatalf("closed row at the requested value: %v", err)
	}
	if got, _ := s.TerminalSessionFor(uid, chat.ID); !got.Structured || got.State == terminalproto.Running {
		t.Fatalf("closed row changed: %+v", got)
	}
}

func TestSetTerminalStructuredForOtherAccount(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	chat := runningChat(t, s, uid, a, c, true)
	member, err := s.CreateUser("separate@example.com", "Separate", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetTerminalStructuredFor(member.ID, chat.ID, false); !errors.Is(err, ErrRemoteNotFound) {
		t.Fatalf("other account: %v", err)
	}
	if err := s.SetTerminalStructuredFor(uid, "nope", false); !errors.Is(err, terminalproto.ErrInvalid) {
		t.Fatalf("malformed id: %v", err)
	}
	if err := s.SetTerminalStructuredFor(uid, syncID(), false); !errors.Is(err, ErrRemoteNotFound) {
		t.Fatalf("well-formed unknown id: %v", err)
	}
	got, _ := s.TerminalSessionFor(uid, chat.ID)
	if !got.Structured {
		t.Fatal("other account changed the row")
	}
}

func TestStructuredChatMayBeRestoredFromLost(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	in := terminalproto.Create{Title: "Chat", Cols: 80, Rows: 24, Tool: "opencode", Structured: true, Dir: "/tmp"}
	session, created, err := s.ReserveTerminalCreateFor(uid, a.ID, syncID(), c.Generation, in)
	if err != nil || !created {
		t.Fatal(err)
	}
	if err := s.ObserveTerminalStateFor(uid, a.ID, session.ID, c.Generation, terminalproto.Running, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.ObserveTerminalStateFor(uid, a.ID, session.ID, c.Generation, terminalproto.Lost, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.ObserveTerminalStateFor(uid, a.ID, session.ID, c.Generation, terminalproto.Running, nil); err != nil {
		t.Fatal("structured chat was not restored", err)
	}
}

func reserveChatRow(t *testing.T, s *Store, uid int64, a SyncAgent, c RemoteAgentCapabilities, structured bool, acpID string) TerminalSession {
	t.Helper()
	in := terminalproto.Create{Title: "Chat", Cols: 80, Rows: 24, Dir: "/tmp"}
	if structured {
		in.Tool, in.Structured = "opencode", true
	}
	row, created, err := s.ReserveTerminalCreateFor(uid, a.ID, syncID(), c.Generation, in)
	if err != nil || !created {
		t.Fatalf("reserve: created=%v err=%v", created, err)
	}
	if acpID != "" {
		if err := s.RecordTerminalACPSessionFor(uid, a.ID, row.ID, acpID); err != nil {
			t.Fatal(err)
		}
	}
	return row
}

func observeAll(t *testing.T, s *Store, uid int64, a SyncAgent, c RemoteAgentCapabilities, id string, states ...terminalproto.SessionState) {
	t.Helper()
	for _, st := range states {
		if err := s.ObserveTerminalStateFor(uid, a.ID, id, c.Generation, st, nil); err != nil {
			t.Fatalf("observe %s: %v", st, err)
		}
	}
}

func TestObserveRunningReopensExitedStructuredChat(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	row := reserveChatRow(t, s, uid, a, c, true, "")
	observeAll(t, s, uid, a, c, row.ID, terminalproto.Running, terminalproto.Exited)
	observeAll(t, s, uid, a, c, row.ID, terminalproto.Running)
	got, err := s.TerminalSessionFor(uid, row.ID)
	if err != nil || got.State != terminalproto.Running {
		t.Fatalf("state=%v err=%v", got.State, err)
	}
}

func TestObserveRunningNeverReopensExitedShell(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	row := reserveChatRow(t, s, uid, a, c, false, "")
	observeAll(t, s, uid, a, c, row.ID, terminalproto.Running, terminalproto.Exited)
	if err := s.ObserveTerminalStateFor(uid, a.ID, row.ID, c.Generation, terminalproto.Running, nil); !errors.Is(err, ErrTerminalConflict) {
		t.Fatalf("exited shell: %v", err)
	}
	lost := reserveChatRow(t, s, uid, a, c, false, "")
	observeAll(t, s, uid, a, c, lost.ID, terminalproto.Running, terminalproto.Lost)
	if err := s.ObserveTerminalStateFor(uid, a.ID, lost.ID, c.Generation, terminalproto.Running, nil); !errors.Is(err, ErrTerminalConflict) {
		t.Fatalf("lost shell: %v", err)
	}
}

func TestObserveRunningNeverReopensEndedChat(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	row := reserveChatRow(t, s, uid, a, c, true, "")
	observeAll(t, s, uid, a, c, row.ID, terminalproto.Running, terminalproto.EndRequested, terminalproto.Ended)
	if err := s.ObserveTerminalStateFor(uid, a.ID, row.ID, c.Generation, terminalproto.Running, nil); !errors.Is(err, ErrTerminalConflict) {
		t.Fatalf("ended chat: %v", err)
	}
}

func TestCannotResumeFromFailedContinuationRow(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	id := "ses_fake000000000000000000000002"
	good := reserveChatRow(t, s, uid, a, c, true, id)
	observeAll(t, s, uid, a, c, good.ID, terminalproto.Running, terminalproto.Exited)
	if ok, err := s.CanResumeACPSessionFor(uid, a.ID, id, "/tmp"); err != nil || !ok {
		t.Fatalf("succeeded row: %v %v", ok, err)
	}
	// A separate account-scoped handle owned only by a never-started row.
	id2 := "ses_fake000000000000000000000003"
	bad := reserveChatRow(t, s, uid, a, c, true, id2)
	observeAll(t, s, uid, a, c, bad.ID, terminalproto.Lost)
	if ok, err := s.CanResumeACPSessionFor(uid, a.ID, id2, "/tmp"); err != nil || ok {
		t.Fatalf("failed continuation resumable: %v %v", ok, err)
	}
}

func TestObserveRunningReopensExitedStructuredChatWithExitCode(t *testing.T) {
	for _, code := range []int{0, 1} {
		s, uid, a, c := terminalFixture(t)
		row := reserveChatRow(t, s, uid, a, c, true, "")
		observeAll(t, s, uid, a, c, row.ID, terminalproto.Running)
		if err := s.ObserveTerminalStateFor(uid, a.ID, row.ID, c.Generation, terminalproto.Exited, &code); err != nil {
			t.Fatal(err)
		}
		if err := s.ObserveTerminalStateFor(uid, a.ID, row.ID, c.Generation, terminalproto.Running, nil); err != nil {
			t.Fatalf("code %d: %v", code, err)
		}
		got, err := s.TerminalSessionFor(uid, row.ID)
		if err != nil || got.State != terminalproto.Running || got.ExitCode != nil {
			t.Fatalf("code %d: state=%v exit=%v err=%v", code, got.State, got.ExitCode, err)
		}
	}
}

func TestObserveExitedShellWithCodeStillConflicts(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	code := 0
	row := reserveChatRow(t, s, uid, a, c, false, "")
	observeAll(t, s, uid, a, c, row.ID, terminalproto.Running)
	if err := s.ObserveTerminalStateFor(uid, a.ID, row.ID, c.Generation, terminalproto.Exited, &code); err != nil {
		t.Fatal(err)
	}
	if err := s.ObserveTerminalStateFor(uid, a.ID, row.ID, c.Generation, terminalproto.Running, nil); !errors.Is(err, ErrTerminalConflict) {
		t.Fatalf("shell reopen: %v", err)
	}
	// A different exit code or a nil one for the same closed row keeps conflicting.
	other := 2
	if err := s.ObserveTerminalStateFor(uid, a.ID, row.ID, c.Generation, terminalproto.Exited, &other); !errors.Is(err, ErrTerminalConflict) {
		t.Fatalf("different code: %v", err)
	}
	chat := reserveChatRow(t, s, uid, a, c, true, "")
	observeAll(t, s, uid, a, c, chat.ID, terminalproto.Running)
	if err := s.ObserveTerminalStateFor(uid, a.ID, chat.ID, c.Generation, terminalproto.Exited, &code); err != nil {
		t.Fatal(err)
	}
	if err := s.ObserveTerminalStateFor(uid, a.ID, chat.ID, c.Generation, terminalproto.Exited, &other); !errors.Is(err, ErrTerminalConflict) {
		t.Fatalf("chat different exit code: %v", err)
	}
}

// A person ending a Gaffer chat is answered by the machine with exited (code
// 0): the row records that as ended, so it is never reconnected in place.
func TestObserveExitedAfterEndRequestOnChatRecordsEnded(t *testing.T) {
	for _, remove := range []bool{false, true} {
		s, uid, a, c := terminalFixture(t)
		chat := reserveChatRow(t, s, uid, a, c, true, "")
		observeAll(t, s, uid, a, c, chat.ID, terminalproto.Running)
		request := syncID()
		if _, err := s.RequestTerminalEndFor(uid, a.ID, chat.ID, request, remove); err != nil {
			t.Fatal(err)
		}
		zero := 0
		if err := s.ObserveTerminalStateFor(uid, a.ID, chat.ID, c.Generation, terminalproto.Exited, &zero); err != nil {
			t.Fatal(err)
		}
		got, err := s.TerminalSessionFor(uid, chat.ID)
		if err != nil || got.State != terminalproto.Ended || got.ExitCode != nil {
			t.Fatalf("remove=%v: state=%v exit=%v err=%v", remove, got.State, got.ExitCode, err)
		}
		op, err := s.TerminalOperationFor(uid, a.ID, "end", request)
		if err != nil || op.State != "succeeded" {
			t.Fatalf("remove=%v: end op %+v %v", remove, op, err)
		}
		rows, err := s.TerminalSessionsFor(uid)
		want := 1
		if remove {
			want = 0
		}
		if err != nil || len(rows) != want {
			t.Fatalf("remove=%v: visible rows %d %v", remove, len(rows), err)
		}
		// The same receipt again is idempotent, never a conflict.
		if err := s.ObserveTerminalStateFor(uid, a.ID, chat.ID, c.Generation, terminalproto.Exited, &zero); err != nil {
			t.Fatalf("remove=%v: repeated exit: %v", remove, err)
		}
		if err := s.ObserveTerminalStateFor(uid, a.ID, chat.ID, c.Generation, terminalproto.Running, nil); !errors.Is(err, ErrTerminalConflict) {
			t.Fatalf("remove=%v: ended chat reopened: %v", remove, err)
		}
	}
}

func TestObserveExitedAfterEndRequestOnShellStaysExited(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	shell := reserveChatRow(t, s, uid, a, c, false, "")
	observeAll(t, s, uid, a, c, shell.ID, terminalproto.Running)
	if _, err := s.RequestTerminalEndFor(uid, a.ID, shell.ID, syncID()); err != nil {
		t.Fatal(err)
	}
	zero := 0
	if err := s.ObserveTerminalStateFor(uid, a.ID, shell.ID, c.Generation, terminalproto.Exited, &zero); err != nil {
		t.Fatal(err)
	}
	got, err := s.TerminalSessionFor(uid, shell.ID)
	if err != nil || got.State != terminalproto.Exited || got.ExitCode == nil || *got.ExitCode != 0 {
		t.Fatalf("state=%v exit=%v err=%v", got.State, got.ExitCode, err)
	}
}

func TestObserveExitedWhileRunningChatStaysExited(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	chat := reserveChatRow(t, s, uid, a, c, true, "")
	observeAll(t, s, uid, a, c, chat.ID, terminalproto.Running)
	zero := 0
	if err := s.ObserveTerminalStateFor(uid, a.ID, chat.ID, c.Generation, terminalproto.Exited, &zero); err != nil {
		t.Fatal(err)
	}
	got, err := s.TerminalSessionFor(uid, chat.ID)
	if err != nil || got.State != terminalproto.Exited || got.ExitCode == nil || *got.ExitCode != 0 {
		t.Fatalf("state=%v exit=%v err=%v", got.State, got.ExitCode, err)
	}
	if ended, err := s.TerminalEndRequestedFor(uid, a.ID, chat.ID); err != nil || ended {
		t.Fatalf("crash read as ended: %v %v", ended, err)
	}
}

func TestTerminalEndRequestedForIsScoped(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	chat := reserveChatRow(t, s, uid, a, c, true, "")
	observeAll(t, s, uid, a, c, chat.ID, terminalproto.Running)
	code := 1
	if err := s.ObserveTerminalStateFor(uid, a.ID, chat.ID, c.Generation, terminalproto.Exited, &code); err != nil {
		t.Fatal(err)
	}
	if ended, err := s.TerminalEndRequestedFor(uid, a.ID, chat.ID); err != nil || ended {
		t.Fatalf("before end: %v %v", ended, err)
	}
	if _, err := s.RequestTerminalEndFor(uid, a.ID, chat.ID, syncID()); err != nil {
		t.Fatal(err)
	}
	if ended, err := s.TerminalEndRequestedFor(uid, a.ID, chat.ID); err != nil || !ended {
		t.Fatalf("after end: %v %v", ended, err)
	}
	if ended, err := s.TerminalEndRequestedFor(uid+1000, a.ID, chat.ID); err != nil || ended {
		t.Fatalf("other account: %v %v", ended, err)
	}
	if ended, err := s.TerminalEndRequestedFor(uid, syncID(), chat.ID); err != nil || ended {
		t.Fatalf("other machine: %v %v", ended, err)
	}
	if _, err := s.TerminalEndRequestedFor(uid, a.ID, "bad"); !errors.Is(err, terminalproto.ErrInvalid) {
		t.Fatalf("malformed id: %v", err)
	}
}

// reserveWithPrompt starts an agent session that carries an opening prompt.
func reserveWithPrompt(t *testing.T, s *Store, uid int64, a SyncAgent, c RemoteAgentCapabilities, prompt string) TerminalSession {
	t.Helper()
	in := terminalproto.Create{Title: "Agent", Cols: 80, Rows: 24, Tool: "claude", Prompt: prompt}
	got, created, err := s.ReserveTerminalCreateFor(uid, a.ID, syncID(), c.Generation, in)
	if err != nil || !created {
		t.Fatalf("reserve: created=%v err=%v", created, err)
	}
	return got
}

func TestReserveStoresTheOpeningPromptAndTheListCarriesOnlyAnExcerpt(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	long := strings.Repeat("abcdefghi ", 100)
	if utf8.RuneCountInString(long) != 1000 {
		t.Fatal("the fixture prompt is not 1,000 characters")
	}
	got := reserveWithPrompt(t, s, uid, a, c, long)
	if got.PromptExcerpt != long[:300] || !got.PromptMore {
		t.Fatalf("reserved a long prompt: %d characters, more=%v", utf8.RuneCountInString(got.PromptExcerpt), got.PromptMore)
	}
	listedLong, raw := listed(t, s, uid, got.ID)
	if listedLong.PromptExcerpt != long[:300] || !listedLong.PromptMore {
		t.Fatalf("listed a long prompt: %d characters, more=%v", utf8.RuneCountInString(listedLong.PromptExcerpt), listedLong.PromptMore)
	}
	// The list is sent to every open tab and rides the event stream, so the whole
	// prompt must be reachable only through TerminalPromptFor.
	if strings.Contains(raw, long[:301]) {
		t.Fatal("the session list carries more than the excerpt", raw)
	}
	if full, err := s.TerminalPromptFor(uid, got.ID); err != nil || full != long {
		t.Fatalf("the whole prompt: %d characters, %v", len(full), err)
	}

	short := strings.Repeat("abcdefghi ", 12)
	if utf8.RuneCountInString(short) != 120 {
		t.Fatal("the fixture prompt is not 120 characters")
	}
	brief := reserveWithPrompt(t, s, uid, a, c, short)
	listedShort, _ := listed(t, s, uid, brief.ID)
	if brief.PromptExcerpt != short || brief.PromptMore || listedShort.PromptExcerpt != short || listedShort.PromptMore {
		t.Fatalf("a short prompt is its own excerpt: reserved %q more=%v, listed %q more=%v", brief.PromptExcerpt, brief.PromptMore, listedShort.PromptExcerpt, listedShort.PromptMore)
	}
	if full, err := s.TerminalPromptFor(uid, brief.ID); err != nil || full != short {
		t.Fatalf("the short prompt: %q, %v", full, err)
	}

	// A plain shell has no prompt, and says nothing about one.
	plain := createTerminal(t, s, uid, a, c)
	x, _ := listed(t, s, uid, plain.ID)
	own, _ := json.Marshal(x)
	if x.PromptExcerpt != "" || x.PromptMore || strings.Contains(string(own), "prompt") {
		t.Fatalf("a shell lists a prompt: %+v %s", x, own)
	}
	if full, err := s.TerminalPromptFor(uid, plain.ID); err != nil || full != "" {
		t.Fatalf("a shell's prompt: %q, %v", full, err)
	}
}

// SQLite counts characters in substr, so the cut can fall between two emoji but
// never inside one. A broken last character would make the whole list invalid
// UTF-8 for the browser.
func TestAnExcerptNeverSplitsAMultibyteCharacter(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	got := reserveWithPrompt(t, s, uid, a, c, strings.Repeat("a", 299)+"😀😀")
	for name, excerpt := range map[string]string{"reserved": got.PromptExcerpt, "listed": func() string { x, _ := listed(t, s, uid, got.ID); return x.PromptExcerpt }()} {
		if !utf8.ValidString(excerpt) || utf8.RuneCountInString(excerpt) != 300 {
			t.Fatalf("%s excerpt: valid=%v, %d characters", name, utf8.ValidString(excerpt), utf8.RuneCountInString(excerpt))
		}
	}
	if !got.PromptMore {
		t.Fatal("a 301-character prompt has more than its excerpt")
	}
	if full, err := s.TerminalPromptFor(uid, got.ID); err != nil || full != strings.Repeat("a", 299)+"😀😀" {
		t.Fatalf("the whole prompt: %q, %v", full, err)
	}
}

// The create's stored parameters already refuse a retry that changes anything,
// so the prompt written at INSERT time is the only one a session ever has.
func TestARetriedCreateKeepsTheFirstPrompt(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	request := syncID()
	in := terminalproto.Create{Title: "Agent", Cols: 80, Rows: 24, Tool: "claude", Prompt: "fix the first thing"}
	first, created, err := s.ReserveTerminalCreateFor(uid, a.ID, request, c.Generation, in)
	if err != nil || !created {
		t.Fatal(created, err)
	}
	changed := in
	changed.Prompt = "fix a different thing"
	if _, _, err := s.ReserveTerminalCreateFor(uid, a.ID, request, c.Generation, changed); !errors.Is(err, ErrTerminalConflict) {
		t.Fatal("a retry that changes the prompt", err)
	}
	if got, err := s.TerminalPromptFor(uid, first.ID); err != nil || got != "fix the first thing" {
		t.Fatalf("after a changed retry: %q, %v", got, err)
	}
	again, created, err := s.ReserveTerminalCreateFor(uid, a.ID, request, c.Generation, in)
	if err != nil || created || again.ID != first.ID || again.PromptExcerpt != "fix the first thing" {
		t.Fatalf("an identical retry: %+v created=%v %v", again, created, err)
	}
	if got, err := s.TerminalPromptFor(uid, first.ID); err != nil || got != "fix the first thing" {
		t.Fatalf("after an identical retry: %q, %v", got, err)
	}
}

// Sessions are never deleted, only hidden, so archiving is the one moment the
// controller can stop holding what the person typed. Both ways a session gets
// archived must do it.
func TestArchivingClearsThePromptOnBothPaths(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	const prompt = "rewrite the invoice export and keep it quiet"
	running := func() TerminalSession {
		session := reserveWithPrompt(t, s, uid, a, c, prompt)
		if err := s.ObserveTerminalStateFor(uid, a.ID, session.ID, c.Generation, terminalproto.Running, nil); err != nil {
			t.Fatal(err)
		}
		return session
	}
	byHand, onClose, kept := running(), running(), running()
	for _, session := range []TerminalSession{byHand, onClose, kept} {
		if got, err := s.TerminalPromptFor(uid, session.ID); err != nil || got != prompt {
			t.Fatalf("before closing %s: %q, %v", session.ID, got, err)
		}
	}

	// ArchiveTerminalFor: the person hides a session whose end is requested.
	if _, err := s.RequestTerminalEndFor(uid, a.ID, byHand.ID, syncID()); err != nil {
		t.Fatal(err)
	}
	if err := s.ArchiveTerminalFor(uid, byHand.ID); err != nil {
		t.Fatal(err)
	}

	// archiveTerminalOnClose: the machine confirms a close that asked for the
	// history to be removed.
	if _, err := s.RequestTerminalEndFor(uid, a.ID, onClose.ID, syncID(), true); err != nil {
		t.Fatal(err)
	}
	if err := s.ObserveTerminalStateFor(uid, a.ID, onClose.ID, c.Generation, terminalproto.Ended, nil); err != nil {
		t.Fatal(err)
	}
	if archived, err := s.TerminalArchivedFor(uid, onClose.ID); err != nil || !archived {
		t.Fatal("the close did not archive the session", archived, err)
	}

	for name, session := range map[string]TerminalSession{"ArchiveTerminalFor": byHand, "archiveTerminalOnClose": onClose} {
		if got, err := s.TerminalPromptFor(uid, session.ID); err != nil || got != "" {
			t.Fatalf("%s kept the prompt: %q, %v", name, got, err)
		}
		row, err := s.TerminalSessionFor(uid, session.ID)
		if err != nil || row.PromptExcerpt != "" || row.PromptMore {
			t.Fatalf("%s kept an excerpt: %+v %v", name, row, err)
		}
		var stored int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM terminal_sessions WHERE id=? AND prompt<>''`, session.ID).Scan(&stored); err != nil || stored != 0 {
			t.Fatalf("%s left the column filled: %d %v", name, stored, err)
		}
		if params := createParameters(t, s, session.ID); strings.Contains(params, `"prompt"`) || !strings.Contains(params, `"tool":"claude"`) {
			t.Fatalf("%s left the prompt in the stored create, or dropped the rest of it: %s", name, params)
		}
	}

	// A session that ended but stays in history is not archived, so the person
	// can still open its Overview and read what they asked for.
	if _, err := s.RequestTerminalEndFor(uid, a.ID, kept.ID, syncID()); err != nil {
		t.Fatal(err)
	}
	if err := s.ObserveTerminalStateFor(uid, a.ID, kept.ID, c.Generation, terminalproto.Ended, nil); err != nil {
		t.Fatal(err)
	}
	if got, err := s.TerminalPromptFor(uid, kept.ID); err != nil || got != prompt {
		t.Fatalf("a closed session still in history lost its prompt: %q, %v", got, err)
	}
	if params := createParameters(t, s, kept.ID); !strings.Contains(params, `"prompt"`) {
		t.Fatalf("a session still in history lost its stored create's prompt: %s", params)
	}
}

func createParameters(t *testing.T, s *Store, sessionID string) string {
	t.Helper()
	var params string
	if err := s.db.QueryRow(`SELECT parameters FROM terminal_operations WHERE session_id=? AND kind='create'`, sessionID).Scan(&params); err != nil {
		t.Fatal(err)
	}
	return params
}

// The stored create is also what a retry is compared with. Once a session is
// archived its prompt is gone from that copy, so a retry that still carries the
// prompt is a conflict rather than a replay; a create that had none still replays.
func TestARetryOfAnArchivedCreateWithAPromptIsAConflict(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	archive := func(id string) {
		if _, err := s.RequestTerminalEndFor(uid, a.ID, id, syncID()); err != nil {
			t.Fatal(err)
		}
		if err := s.ArchiveTerminalFor(uid, id); err != nil {
			t.Fatal(err)
		}
	}
	withPrompt := terminalproto.Create{Title: "Agent", Cols: 80, Rows: 24, Tool: "claude", Prompt: "fix the invoice export"}
	plain := terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24}
	promptRequest, plainRequest := syncID(), syncID()
	first, _, err := s.ReserveTerminalCreateFor(uid, a.ID, promptRequest, c.Generation, withPrompt)
	if err != nil {
		t.Fatal(err)
	}
	shell, _, err := s.ReserveTerminalCreateFor(uid, a.ID, plainRequest, c.Generation, plain)
	if err != nil {
		t.Fatal(err)
	}
	// Before archiving, the identical retry replays.
	if again, created, err := s.ReserveTerminalCreateFor(uid, a.ID, promptRequest, c.Generation, withPrompt); err != nil || created || again.ID != first.ID {
		t.Fatal("retry before archive", again.ID, created, err)
	}
	archive(first.ID)
	archive(shell.ID)
	if _, _, err := s.ReserveTerminalCreateFor(uid, a.ID, promptRequest, c.Generation, withPrompt); !errors.Is(err, ErrTerminalConflict) {
		t.Fatal("retry of an archived create that had a prompt", err)
	}
	if again, created, err := s.ReserveTerminalCreateFor(uid, a.ID, plainRequest, c.Generation, plain); err != nil || created || again.ID != shell.ID {
		t.Fatal("retry of an archived create with no prompt", again.ID, created, err)
	}
}

func TestAnotherAccountCannotReadAPrompt(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	session := reserveWithPrompt(t, s, uid, a, c, "rewrite the invoice export")
	other, err := s.CreateUser("prompt-other@example.test", "Other", "admin", "hash")
	if err != nil {
		t.Fatal(err)
	}
	// Another account's session and a session that does not exist answer alike.
	for _, id := range []string{session.ID, syncID()} {
		if got, err := s.TerminalPromptFor(other.ID, id); !errors.Is(err, ErrRemoteNotFound) || got != "" {
			t.Fatalf("%s for another account: %q, %v", id, got, err)
		}
	}
	if _, err := s.TerminalPromptFor(uid, "bad id"); !errors.Is(err, terminalproto.ErrInvalid) {
		t.Fatal("a malformed id", err)
	}
}

// TerminalSessionFor refuses a viewer and a disabled account, and the prompt is
// the more private half of the same record.
func TestAViewerOrADisabledAccountCannotReadAPrompt(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	session := reserveWithPrompt(t, s, uid, a, c, "rewrite the invoice export")
	if _, err := s.db.Exec(`UPDATE users SET role='viewer' WHERE id=?`, uid); err != nil {
		t.Fatal(err)
	}
	if got, err := s.TerminalPromptFor(uid, session.ID); !errors.Is(err, ErrRemoteNotFound) || got != "" {
		t.Fatalf("a viewer: %q, %v", got, err)
	}
	if _, err := s.db.Exec(`UPDATE users SET role='owner',disabled_at=1 WHERE id=?`, uid); err != nil {
		t.Fatal(err)
	}
	if got, err := s.TerminalPromptFor(uid, session.ID); !errors.Is(err, ErrRemoteNotFound) || got != "" {
		t.Fatalf("a disabled account: %q, %v", got, err)
	}
	if _, err := s.db.Exec(`UPDATE users SET disabled_at=0 WHERE id=?`, uid); err != nil {
		t.Fatal(err)
	}
	if got, err := s.TerminalPromptFor(uid, session.ID); err != nil || got != "rewrite the invoice export" {
		t.Fatalf("the owner again: %q, %v", got, err)
	}
}

// A database from before the prompt was kept: opening it adds the column, its
// rows read as having no prompt, and opening it again changes nothing.
func TestAnOlderDatabaseGainsThePromptColumn(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	uid, _ := s.DefaultOwner()
	a, c := terminalAgent(t, s, uid, "laptop")
	old := reserveWithPrompt(t, s, uid, a, c, "an opening prompt from before")
	if _, err := s.db.Exec(`ALTER TABLE terminal_sessions DROP COLUMN prompt`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	for i := 0; i < 2; i++ {
		s, err = Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		if ok, err := hasColumn(s.db, "terminal_sessions", "prompt"); err != nil || !ok {
			t.Fatalf("open %d: no prompt column: %v", i, err)
		}
		row, _ := listed(t, s, uid, old.ID)
		if row.PromptExcerpt != "" || row.PromptMore {
			t.Fatalf("open %d: an old row lists a prompt: %+v", i, row)
		}
		if got, err := s.TerminalPromptFor(uid, old.ID); err != nil || got != "" {
			t.Fatalf("open %d: an old row's prompt: %q, %v", i, got, err)
		}
		s.Close()
	}
	// The column is usable straight away.
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a, c = terminalAgent(t, s, uid, "desktop")
	fresh := reserveWithPrompt(t, s, uid, a, c, "an opening prompt after")
	if got, err := s.TerminalPromptFor(uid, fresh.ID); err != nil || got != "an opening prompt after" {
		t.Fatalf("a new row's prompt: %q, %v", got, err)
	}
}

// Sessions go with their account (the machine they ran on cascades from the
// user), so the prompt is not kept past an account's deletion.
func TestDeletingAnAccountRemovesItsSessionRowsAndPrompts(t *testing.T) {
	s := newStore(t)
	s.DefaultOwner()
	user, err := s.CreateUser("prompt-member@example.com", "Member", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	a, c := terminalAgent(t, s, user.ID, "host")
	reserveWithPrompt(t, s, user.ID, a, c, "rewrite the invoice export")
	var held int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM terminal_sessions WHERE prompt<>''`).Scan(&held); err != nil || held != 1 {
		t.Fatal("the prompt was not stored before the deletion", held, err)
	}
	if err := s.DeleteUser(user.ID); err != nil {
		t.Fatal(err)
	}
	var rows, prompts int
	if err := s.db.QueryRow(`SELECT COUNT(*),COALESCE(SUM(prompt<>''),0) FROM terminal_sessions`).Scan(&rows, &prompts); err != nil {
		t.Fatal(err)
	}
	if rows != 0 || prompts != 0 {
		t.Fatalf("account deletion left %d session rows and %d prompts", rows, prompts)
	}
}

// A capability record stored by a connector from before Gemini CLI was retired may describe it in acpAgents. It must
// keep reading back, or every operation on that machine fails until the connector is updated.
func TestStoredCapabilitiesWithARetiredAgentDescriptorStillRead(t *testing.T) {
	s, uid, a, _ := terminalFixture(t)
	described := []terminalproto.ACPAgent{{Tool: "gemini", Adapter: "gemini", State: "missing"}}
	caps := terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "tester", TerminalEnabled: true, HealthEnabled: true, TerminalControl: true, Readiness: terminalproto.Ready, ACPAgents: &described}
	if _, err := s.BeginRemoteConnectionFor(uid, a.ID, syncID(), caps); err != nil {
		t.Fatal(err)
	}
	got, err := s.RemoteCapabilitiesFor(uid, a.ID)
	if err != nil || got.Capabilities.ACPAgents == nil || len(*got.Capabilities.ACPAgents) != 1 {
		t.Fatalf("stored record: %+v %v", got, err)
	}
}
