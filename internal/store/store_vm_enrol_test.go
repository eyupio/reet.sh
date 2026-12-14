package store_test

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/store/storetest"
)

// vmHostMachine is a store with one machine enrolled by code, as a machine
// that may host VMs is.
func vmHostMachine(t *testing.T) (*store.Store, int64, store.SyncAgent, int64) {
	t.Helper()
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	uid, _ := st.DefaultOwner()
	future := time.Now().Add(15 * time.Minute).UnixMilli()
	if err = st.CreateEnrolCode(uid, "host-code", future, 20); err != nil {
		t.Fatal(err)
	}
	_, host, _, _, err := st.EnrolWithCode("host-code", "studio", "test", "", "")
	if err != nil {
		t.Fatal(err)
	}
	return st, uid, host, future
}

func enrolVM(t *testing.T, st *store.Store, uid int64, host store.SyncAgent, name string, future int64) (store.SyncAgent, string) {
	t.Helper()
	if _, err := st.CreateVMEnrolCode(uid, host.ID, name, "code-"+name, future, 8); err != nil {
		t.Fatal(err)
	}
	_, vm, secret, _, err := st.EnrolWithCode("code-"+name, "guest", "test", "", "")
	if err != nil {
		t.Fatal(err)
	}
	return vm, secret
}

func TestAChildCodeEnrolsOneVMUnderItsHost(t *testing.T) {
	st, uid, host, future := vmHostMachine(t)
	name, err := st.CreateVMEnrolCode(uid, host.ID, "vm-a41f", "child", future, 8)
	if err != nil || name != "vm-a41f.studio" {
		t.Fatalf("child code: %q %v", name, err)
	}
	// Two guests race for one code: exactly one is enrolled.
	var wg sync.WaitGroup
	results := make([]error, 2)
	agents := make([]store.SyncAgent, 2)
	secrets := make([]string, 2)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, agents[i], secrets[i], _, results[i] = st.EnrolWithCode("child", []string{"anything-1", "anything-2"}[i], "test", "", "")
		}(i)
	}
	wg.Wait()
	won := 0
	if results[1] == nil {
		won = 1
	}
	if (results[0] == nil) == (results[1] == nil) || !errors.Is(results[1-won], store.ErrEnrolCodeInvalid) {
		t.Fatalf("the race: %v, %v", results[0], results[1])
	}
	vm := agents[won]
	if vm.Host != "vm-a41f.studio" || vm.ParentID != host.ID || vm.AutoUpdate || vm.SkillPolicy != host.SkillPolicy || vm.EnrolledVia != store.EnrolledByCode {
		t.Fatalf("the VM's record: %+v", vm)
	}
	if vms, err := st.VMsOf(uid, host.ID); err != nil || len(vms) != 1 || vms[0].ID != vm.ID || vms[0].ParentID != host.ID {
		t.Fatalf("the host's VMs: %+v %v", vms, err)
	}
	if vms, err := st.VMsOf(uid, vm.ID); err != nil || len(vms) != 0 {
		t.Fatalf("a VM's VMs: %+v %v", vms, err)
	}
	if _, got, err := st.AuthenticateRemoteAgent(vm.ID, secrets[won], ""); err != nil || got.ParentID != host.ID {
		t.Fatalf("the VM's credential: %+v %v", got, err)
	}
	if _, got, err := st.AuthenticateRemoteAgent(host.ID, "wrong", ""); err == nil || got.ParentID != "" {
		t.Fatalf("a wrong secret: %+v %v", got, err)
	}
	listed, _ := st.SyncAgentsWithVMsFor(uid)
	for _, a := range listed {
		if (a.ID == vm.ID) != (a.ParentID != "") {
			t.Fatalf("listed: %+v", a)
		}
	}
}

func TestAVMTakesItsHostsSkillMode(t *testing.T) {
	st, uid, host, future := vmHostMachine(t)
	if err := st.SetMachineSkillPolicyFor(uid, host.ID, host.SkillPolicy, store.SkillPolicyCore); err != nil {
		t.Fatal(err)
	}
	if vm, _ := enrolVM(t, st, uid, host, "vm-1", future); vm.SkillPolicy != store.SkillPolicyCore {
		t.Fatalf("the VM's skill mode: %q", vm.SkillPolicy)
	}
}

func TestOnlyAMachineThatCanHostMayHaveAChildCode(t *testing.T) {
	st, uid, host, future := vmHostMachine(t)
	other, err := st.CreateUser("other-vms@example.test", "Other", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	theirs, _, _ := st.EnrollSyncAgentVia(other.ID, "theirs", "test", "", store.EnrolledBySession)
	byToken, _, _ := st.EnrollSyncAgentVia(uid, "by-token", "test", "", store.EnrolledByToken)
	open, _, _ := st.EnrollSyncAgentVia(uid, "open", "test", "", store.EnrolledOpen)
	vm, _ := enrolVM(t, st, uid, host, "vm-1", future)
	for what, parent := range map[string]string{"unknown": "nobody", "another account's": theirs.ID, "enrolled with a token": byToken.ID, "enrolled without accounts": open.ID, "a VM": vm.ID} {
		if _, err := st.CreateVMEnrolCode(uid, parent, "vm-x", "code-"+what, future, 8); !errors.Is(err, store.ErrNotAVMHost) {
			t.Fatalf("a parent that is %s: %v", what, err)
		}
	}
	bySession, _, _ := st.EnrollSyncAgentVia(uid, "by-session", "test", "", store.EnrolledBySession)
	if _, err := st.CreateVMEnrolCode(uid, bySession.ID, "vm-x", "session-code", future, 8); err != nil {
		t.Fatalf("a machine enrolled from a browser: %v", err)
	}
	for _, name := range []string{"", "Upper", "a b", "-a", strings.Repeat("a", 32)} {
		if _, err := st.CreateVMEnrolCode(uid, host.ID, name, "code-name", future, 8); !errors.Is(err, store.ErrMachineName) {
			t.Fatalf("the name %q: %v", name, err)
		}
	}
	// Eight live codes for one host, whatever the account or another host holds.
	for i := range 7 {
		if _, err := st.CreateVMEnrolCode(uid, host.ID, "vm-n"+string(rune('a'+i)), "fill-"+string(rune('a'+i)), future, 8); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.CreateVMEnrolCode(uid, host.ID, "vm-ninth", "ninth", future, 8); err != nil {
		t.Fatalf("the eighth live code (one was spent): %v", err)
	}
	if _, err := st.CreateVMEnrolCode(uid, host.ID, "vm-tenth", "tenth", future, 8); !errors.Is(err, store.ErrEnrolCodeLimit) {
		t.Fatalf("a ninth live code: %v", err)
	}
	if _, err := st.CreateVMEnrolCode(uid, bySession.ID, "vm-y", "other-host", future, 8); err != nil {
		t.Fatalf("another host's code: %v", err)
	}
	// The account's own codes and a host's child codes are counted apart.
	for i := range 20 {
		if err := st.CreateEnrolCode(uid, "own-"+string(rune('a'+i)), future, 20); err != nil {
			t.Fatalf("the account's code %d beside child codes: %v", i+1, err)
		}
	}
	if err := st.CreateEnrolCode(uid, "own-over", future, 20); !errors.Is(err, store.ErrEnrolCodeLimit) {
		t.Fatalf("the account's 21st code: %v", err)
	}
}

func TestAChildCodeCannotTakeAMachinesName(t *testing.T) {
	st, uid, host, future := vmHostMachine(t)
	if _, err := st.CreateVMEnrolCode(uid, host.ID, "vm-a41f", "early", future, 8); err != nil {
		t.Fatal(err)
	}
	real, realSecret, err := st.EnrollSyncAgentVia(uid, "VM-A41F.studio", "test", "", store.EnrolledBySession)
	if err != nil {
		t.Fatal(err)
	}
	var taken store.EnrolNameTaken
	if _, err := st.CreateVMEnrolCode(uid, host.ID, "vm-a41f", "late", future, 8); !errors.As(err, &taken) {
		t.Fatalf("a code for a taken name: %v", err)
	}
	// The name was taken after the first code was made: the code enrols nothing, even as a replacement.
	if _, _, _, _, err := st.EnrolWithCode("early", "guest", "test", "", real.ID); !errors.As(err, &taken) {
		t.Fatalf("a child code under a taken name: %v", err)
	}
	if _, _, err := st.AuthenticateRemoteAgent(real.ID, realSecret, "test"); err != nil {
		t.Fatal("the machine of that name was locked out")
	}
}

func TestRemovingAHostRemovesItsVMsAndItsCodes(t *testing.T) {
	st, uid, host, future := vmHostMachine(t)
	vm, secret := enrolVM(t, st, uid, host, "vm-1", future)
	if _, err := st.CreateVMEnrolCode(uid, host.ID, "vm-2", "unspent", future, 8); err != nil {
		t.Fatal(err)
	}
	if err := st.ControlSyncAgent(uid, host.ID, "revoke"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.AuthenticateRemoteAgent(vm.ID, secret, ""); !errors.Is(err, store.ErrUnknownMachine) {
		t.Fatalf("the VM's credential after its host was removed: %v", err)
	}
	if listed, _ := st.SyncAgentsWithVMsFor(uid); len(listed) != 0 {
		t.Fatalf("still listed: %+v", listed)
	}
	if _, _, _, _, err := st.EnrolWithCode("unspent", "guest", "test", "", ""); !errors.Is(err, store.ErrEnrolCodeInvalid) {
		t.Fatalf("a code that outlived its host: %v", err)
	}
}

func TestAVMIsNotOfferedUpdates(t *testing.T) {
	st, uid, host, future := vmHostMachine(t)
	vm, secret := enrolVM(t, st, uid, host, "vm-1", future)
	if err := st.ControlSyncAgent(uid, vm.ID, "auto-update-on"); err == nil {
		t.Fatal("a VM was set to update itself")
	}
	if _, got, _ := st.AuthenticateRemoteAgent(vm.ID, secret, ""); got.AutoUpdate {
		t.Fatal("the VM updates itself")
	}
	if err := st.ControlSyncAgent(uid, host.ID, "auto-update-off"); err != nil {
		t.Fatal(err)
	}
	if err := st.ControlSyncAgent(uid, host.ID, "auto-update-on"); err != nil {
		t.Fatalf("a machine's own updates: %v", err)
	}
	if err := st.ControlSyncAgent(uid, vm.ID, "pause"); err != nil {
		t.Fatal(err)
	}
	if err := st.ControlSyncAgent(uid, vm.ID, "revoke"); err != nil {
		t.Fatal(err)
	}
	if vms, _ := st.VMsOf(uid, host.ID); len(vms) != 0 {
		t.Fatalf("a removed VM is still its host's: %+v", vms)
	}
	if _, _, err := st.AuthenticateRemoteAgent(host.ID, "x", ""); !errors.Is(err, store.ErrUnknownMachine) {
		t.Fatal(err)
	}
	if listed, _ := st.SyncAgentsWithVMsFor(uid); len(listed) != 1 || listed[0].ID != host.ID {
		t.Fatalf("removing a VM touched its host: %+v", listed)
	}
}

// Enrolling a host again is how its secret is changed: codes its old secret
// asked for must not outlive that.
func TestEnrollingAHostAgainDropsItsUnspentChildCodes(t *testing.T) {
	st, uid, host, future := vmHostMachine(t)
	vm, secret := enrolVM(t, st, uid, host, "vm-1", future)
	if _, err := st.CreateVMEnrolCode(uid, host.ID, "vm-2", "unspent", future, 8); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateEnrolCode(uid, "again", future, 20); err != nil {
		t.Fatal(err)
	}
	if _, a, _, replaced, err := st.EnrolWithCode("again", "studio", "test", "", host.ID); err != nil || !replaced || a.ID != host.ID {
		t.Fatalf("again: %+v %v %v", a, replaced, err)
	}
	if _, _, _, _, err := st.EnrolWithCode("unspent", "guest", "test", "", ""); !errors.Is(err, store.ErrEnrolCodeInvalid) {
		t.Fatalf("a code the old secret asked for: %v", err)
	}
	// Its VMs are its owner's to remove: they hold sessions.
	if _, _, err := st.AuthenticateRemoteAgent(vm.ID, secret, ""); err != nil {
		t.Fatalf("the host's VM after the host was enrolled again: %v", err)
	}
}

func TestAHostHasACapOnItsVMs(t *testing.T) {
	st, uid, host, future := vmHostMachine(t)
	old := store.MaxVMsPerHost
	store.MaxVMsPerHost = 3
	t.Cleanup(func() { store.MaxVMsPerHost = old })
	enrolVM(t, st, uid, host, "vm-1", future)
	gone, _ := enrolVM(t, st, uid, host, "vm-2", future)
	if _, err := st.CreateVMEnrolCode(uid, host.ID, "vm-3", "third", future, 8); err != nil {
		t.Fatal(err)
	}
	// Two enrolled and one waiting to enrol: a fourth is one too many.
	if _, err := st.CreateVMEnrolCode(uid, host.ID, "vm-4", "fourth", future, 8); !errors.Is(err, store.ErrVMLimit) {
		t.Fatalf("a fourth VM: %v", err)
	}
	if err := st.ControlSyncAgent(uid, gone.ID, "revoke"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateVMEnrolCode(uid, host.ID, "vm-4", "fourth", future, 8); err != nil {
		t.Fatalf("after one was removed: %v", err)
	}
}

// A name that is already another name for a machine would let removing the VM
// remove that machine.
func TestAChildCodeCannotTakeAnotherNameOfAMachine(t *testing.T) {
	st, uid, host, future := vmHostMachine(t)
	if _, _, err := st.EnrollSyncAgentVia(uid, "laptop", "test", "", store.EnrolledBySession); err != nil {
		t.Fatal(err)
	}
	_ = st.TouchEnvironmentFor(uid, "vm-a.studio", "claude", "", "")
	if err := st.MergeMachinesFor(uid, "vm-a.studio", "laptop"); err != nil {
		t.Fatal(err)
	}
	var taken store.EnrolNameTaken
	if _, err := st.CreateVMEnrolCode(uid, host.ID, "vm-a", "alias", future, 8); !errors.As(err, &taken) {
		t.Fatalf("a code for another name of laptop: %v", err)
	}
	// The name became another name after the code was made.
	if _, err := st.CreateVMEnrolCode(uid, host.ID, "vm-b", "early", future, 8); err != nil {
		t.Fatal(err)
	}
	_ = st.TouchEnvironmentFor(uid, "vm-b.studio", "claude", "", "")
	if err := st.MergeMachinesFor(uid, "vm-b.studio", "laptop"); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := st.EnrolWithCode("early", "guest", "test", "", ""); !errors.As(err, &taken) {
		t.Fatalf("a child code under another name of laptop: %v", err)
	}
}

func TestAVMIsNotGivenAnUpdateJob(t *testing.T) {
	st, uid, host, future := vmHostMachine(t)
	vm, _ := enrolVM(t, st, uid, host, "vm-1", future)
	if _, err := st.QueueAgentUpdate(uid, vm.ID, "latest"); err == nil {
		t.Fatal("a VM was given an update job")
	}
	if _, err := st.QueueAgentUpdate(uid, host.ID, "latest"); err != nil {
		t.Fatalf("its host's update: %v", err)
	}
}

// What cuts live connections after a removal works from this list, not from a
// list read before it: a VM enrolled in between is in this one.
func TestRemovingAHostNamesEveryRecordItRemoved(t *testing.T) {
	st, uid, host, future := vmHostMachine(t)
	vm, _ := enrolVM(t, st, uid, host, "vm-1", future)
	if removed, err := st.RevokeSyncAgent(uid+1, host.ID); err != nil || len(removed) != 0 {
		t.Fatalf("another account's removal: %v %v", removed, err)
	}
	removed, err := st.RevokeSyncAgent(uid, host.ID)
	if err != nil || len(removed) != 2 || !slices.Contains(removed, host.ID) || !slices.Contains(removed, vm.ID) {
		t.Fatalf("revoking the host removed %v (%v), want it and its VM", removed, err)
	}

	st, uid, host, future = vmHostMachine(t)
	vm, _ = enrolVM(t, st, uid, host, "vm-1", future)
	removed, err = st.ForgetMachineFor(uid, "studio")
	if err != nil || len(removed) != 2 || !slices.Contains(removed, host.ID) || !slices.Contains(removed, vm.ID) {
		t.Fatalf("forgetting the host removed %v (%v), want it and its VM", removed, err)
	}
}
