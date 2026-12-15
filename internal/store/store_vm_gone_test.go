package store

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// vmNamed enrols one more VM under host and answers it with its secret.
func vmNamed(t *testing.T, s *Store, uid int64, host SyncAgent, name string) (SyncAgent, string) {
	t.Helper()
	code := syncID()
	if _, err := s.CreateVMEnrolCode(uid, host.ID, name, code, time.Now().Add(time.Minute).UnixMilli(), 8); err != nil {
		t.Fatal(err)
	}
	_, vm, secret, _, err := s.EnrolWithCode(code, "guest", "test", "", "")
	if err != nil {
		t.Fatal(err)
	}
	return vm, secret
}

// sessionOn reserves a session on a machine, as a start does, with one line of chat stored for it.
func sessionOn(t *testing.T, s *Store, uid int64, a SyncAgent) TerminalSession {
	t.Helper()
	c, err := s.BeginRemoteConnectionFor(uid, a.ID, syncID(), terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "tester", TerminalEnabled: true, HealthEnabled: true, Readiness: terminalproto.Ready})
	if err != nil {
		t.Fatal(err)
	}
	session := createTerminal(t, s, uid, a, c)
	if err := s.AppendTerminalChatEventFor(uid, session.ID, 1, now(), []byte(`{"kind":"text"}`)); err != nil {
		t.Fatal(err)
	}
	return session
}

func recordOf(t *testing.T, s *Store, uid int64, id string) (SyncAgent, bool) {
	t.Helper()
	all, err := s.SyncAgentsWithVMsFor(uid)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range all {
		if a.ID == id {
			return a, true
		}
	}
	return SyncAgent{}, false
}

func TestADestroyedVMKeepsItsSessionsAndTranscripts(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	host, vm := vmUnder(t, s, uid)
	session := sessionOn(t, s, uid, vm)
	if _, err := s.CreateFolderProjectFor(uid, fp(vm.ID, "/home/ubuntu/site")); err != nil {
		t.Fatal(err)
	}

	if err := s.MarkVMGone(uid, vm.ID); err != nil {
		t.Fatal(err)
	}
	got, err := s.TerminalSessionFor(uid, session.ID)
	if err != nil || got.State != terminalproto.Ended {
		t.Fatalf("the session: %+v %v", got, err)
	}
	if events, err := s.TerminalChatEventsFor(uid, session.ID); err != nil || len(events) != 1 {
		t.Fatalf("its transcript: %v %v", events, err)
	}
	if a, ok := recordOf(t, s, uid, vm.ID); !ok || a.GoneAt == 0 || a.Host != vm.Host {
		t.Fatalf("the record: %+v %v", a, ok)
	}
	if vms, err := s.VMsOf(uid, host.ID); err != nil || len(vms) != 0 {
		t.Fatalf("the host's VMs: %+v %v", vms, err)
	}
	if projects, err := s.ListFolderProjectsFor(uid); err != nil || len(projects) != 0 {
		t.Fatalf("projects on the destroyed disk: %+v %v", projects, err)
	}
	if _, err := s.RemoteCapabilitiesRawFor(uid, vm.ID); !errors.Is(err, ErrRemoteNotFound) {
		t.Fatalf("what it last reported: %v", err)
	}
	// Asked again, as a second destroy would: nothing changes.
	before, _ := recordOf(t, s, uid, vm.ID)
	if err := s.MarkVMGone(uid, vm.ID); err != nil {
		t.Fatal(err)
	}
	if after, ok := recordOf(t, s, uid, vm.ID); !ok || after.GoneAt != before.GoneAt {
		t.Fatalf("marked twice: %+v", after)
	}
}

func TestADestroyedVMCannotSignInAgain(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	host, _ := vmUnder(t, s, uid)
	vm, secret := vmNamed(t, s, uid, host, "vm-2")
	sessionOn(t, s, uid, vm)
	if _, err := s.AuthenticateSyncAgent(uid, vm.ID, secret, "test"); err != nil {
		t.Fatalf("before: %v", err)
	}
	if err := s.MarkVMGone(uid, vm.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AuthenticateSyncAgent(uid, vm.ID, secret, "test"); !errors.Is(err, ErrUnknownMachine) {
		t.Errorf("its old secret: %v", err)
	}
	if _, _, err := s.AuthenticateRemoteAgent(vm.ID, secret, "test"); !errors.Is(err, ErrUnknownMachine) {
		t.Errorf("its old secret on the private connection: %v", err)
	}
	if hash, ok, err := s.AgentSecretHash(vm.ID); err != nil || ok || hash != "" {
		t.Errorf("its secret's hash: %q %v %v", hash, ok, err)
	}
}

func TestADestroyedVMWithNothingToReadIsRemoved(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	host, vm := vmUnder(t, s, uid)
	if err := s.MarkVMGone(uid, vm.ID); err != nil {
		t.Fatal(err)
	}
	if all, _ := s.SyncAgentsWithVMsFor(uid); len(all) != 1 || all[0].ID != host.ID {
		t.Fatalf("records: %+v", all)
	}
}

func TestOnlyAVMIsMarkedGone(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	host, _ := vmUnder(t, s, uid)
	sessionOn(t, s, uid, host)
	if err := s.MarkVMGone(uid, host.ID); !errors.Is(err, ErrUnknownMachine) {
		t.Fatalf("a machine: %v", err)
	}
	if err := s.MarkVMGone(uid, "nothing"); !errors.Is(err, ErrUnknownMachine) {
		t.Fatalf("no record: %v", err)
	}
	if a, ok := recordOf(t, s, uid, host.ID); !ok || a.GoneAt != 0 {
		t.Fatalf("the machine: %+v %v", a, ok)
	}
}

func TestAGoneVMFreesItsPlaceAndItsName(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	old := MaxVMsPerHost
	MaxVMsPerHost = 1
	t.Cleanup(func() { MaxVMsPerHost = old })
	host, vm := vmUnder(t, s, uid)
	session := sessionOn(t, s, uid, vm)
	if _, err := s.CreateVMEnrolCode(uid, host.ID, "vm-2", "another", time.Now().Add(time.Minute).UnixMilli(), 8); !errors.Is(err, ErrVMLimit) {
		t.Fatalf("while it is there: %v", err)
	}
	if err := s.MarkVMGone(uid, vm.ID); err != nil {
		t.Fatal(err)
	}
	// Twice over: the second gone record must not clash with the first.
	for range 2 {
		next, _ := vmNamed(t, s, uid, host, "vm-1")
		if next.Host != vm.Host || next.ID == vm.ID {
			t.Fatalf("the new VM: %+v", next)
		}
		sessionOn(t, s, uid, next)
		if err := s.MarkVMGone(uid, next.ID); err != nil {
			t.Fatal(err)
		}
	}
	gone, ok := recordOf(t, s, uid, vm.ID)
	if !ok || !strings.HasPrefix(gone.Host, "vm-1~") || !strings.HasSuffix(gone.Host, "."+host.Host) {
		t.Fatalf("the gone record: %+v %v", gone, ok)
	}
	if got, err := s.TerminalSessionFor(uid, session.ID); err != nil || got.AgentID != vm.ID {
		t.Fatalf("its session: %+v %v", got, err)
	}
}

func TestAGoneVMGoesWhenItsLastSessionIsArchived(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	_, vm := vmUnder(t, s, uid)
	first, second := sessionOn(t, s, uid, vm), sessionOn(t, s, uid, vm)
	if err := s.MarkVMGone(uid, vm.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.ArchiveTerminalFor(uid, first.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := recordOf(t, s, uid, vm.ID); !ok {
		t.Fatal("the record went while a session could still be opened")
	}
	if err := s.ArchiveTerminalFor(uid, second.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := recordOf(t, s, uid, vm.ID); ok {
		t.Fatal("the record stayed with nothing left to open")
	}
	if events, _ := s.TerminalChatEventsFor(uid, second.ID); len(events) != 0 {
		t.Fatalf("its transcript stayed: %v", events)
	}
}

func TestRemovingAHostRemovesItsGoneVMs(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	host, vm := vmUnder(t, s, uid)
	session := sessionOn(t, s, uid, vm)
	if err := s.MarkVMGone(uid, vm.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RevokeSyncAgent(uid, host.ID); err != nil {
		t.Fatal(err)
	}
	if all, _ := s.SyncAgentsWithVMsFor(uid); len(all) != 0 {
		t.Fatalf("records: %+v", all)
	}
	if events, _ := s.TerminalChatEventsFor(uid, session.ID); len(events) != 0 {
		t.Fatalf("its transcript stayed: %v", events)
	}
}

func TestAGoneVMFollowsItsHostsNewName(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	_, vm := vmUnder(t, s, uid)
	session := sessionOn(t, s, uid, vm)
	if err := s.MarkVMGone(uid, vm.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.MergeMachinesFor(uid, "studio", "workshop"); err != nil {
		t.Fatal(err)
	}
	if a, ok := recordOf(t, s, uid, vm.ID); !ok || a.Host != "vm-1.workshop" || a.GoneAt == 0 {
		t.Fatalf("the gone record: %+v %v", a, ok)
	}
	if _, err := s.TerminalSessionFor(uid, session.ID); err != nil {
		t.Fatalf("its session: %v", err)
	}
}
