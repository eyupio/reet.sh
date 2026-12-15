package store

import (
	"testing"
	"time"
)

func projectDirs(t *testing.T, s *Store, uid int64) []string {
	t.Helper()
	list, err := s.ListFolderProjectsFor(uid)
	if err != nil {
		t.Fatal(err)
	}
	dirs := []string{}
	for _, p := range list {
		dirs = append(dirs, p.Dir)
	}
	return dirs
}

// A VM's projects are folders on its disk: they go when the VM does, alone
// or with its host. A machine's own stay when it is revoked, as before.
func TestAVMsProjectsGoWithIt(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	host, vm := vmUnder(t, s, uid)
	mustFP(t, s, uid, fp(host.ID, "/on/host"))
	mustFP(t, s, uid, fp(vm.ID, "/on/vm-1"))
	if _, err := s.RevokeSyncAgent(uid, vm.ID); err != nil {
		t.Fatal(err)
	}
	if got := projectDirs(t, s, uid); len(got) != 1 || got[0] != "/on/host" {
		t.Fatalf("after the VM went: %v", got)
	}

	if _, err := s.CreateVMEnrolCode(uid, host.ID, "vm-2", "vm-code-2", time.Now().Add(time.Minute).UnixMilli(), 8); err != nil {
		t.Fatal(err)
	}
	_, second, _, _, err := s.EnrolWithCode("vm-code-2", "guest", "test", "", "")
	if err != nil {
		t.Fatal(err)
	}
	mustFP(t, s, uid, fp(second.ID, "/on/vm-2"))
	if _, err := s.RevokeSyncAgent(uid, host.ID); err != nil {
		t.Fatal(err)
	}
	if got := projectDirs(t, s, uid); len(got) != 1 || got[0] != "/on/host" {
		t.Fatalf("after the host went: %v", got)
	}
}

func TestSkillReportedFor(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	host, vm := vmUnder(t, s, uid)
	if got, err := s.SkillReportedFor(uid, vm.ID); err != nil || got {
		t.Fatal(got, err)
	}
	reportOf(t, s, uid, vm.ID, reportT0)
	if got, err := s.SkillReportedFor(uid, vm.ID); err != nil || !got {
		t.Fatal(got, err)
	}
	if got, err := s.SkillReportedFor(uid, host.ID); err != nil || got {
		t.Fatal("the host has reported nothing", got, err)
	}
	if got, _ := s.SkillReportedFor(uid+1, vm.ID); got {
		t.Fatal("another account's question was answered")
	}
}

// A machine from before skill modes, enrolled again by code so it may host
// VMs, keeps following the library, and so do its VMs.
func TestALongStandingHostsVMFollowsTheLibrary(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	old, _, err := s.EnrollSyncAgent(uid, "studio", "test")
	if err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(15 * time.Minute).UnixMilli()
	if err := s.CreateEnrolCode(uid, "again-code", future, 20); err != nil {
		t.Fatal(err)
	}
	_, again, _, _, err := s.EnrolWithCode("again-code", "studio", "test", "", old.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateVMEnrolCode(uid, again.ID, "vm-1", "vm-code-1", future, 8); err != nil {
		t.Fatal(err)
	}
	_, vm, _, _, err := s.EnrolWithCode("vm-code-1", "guest", "test", "", "")
	if err != nil || vm.SkillPolicy != SkillPolicyLegacy {
		t.Fatal(err, vm.SkillPolicy)
	}
}
