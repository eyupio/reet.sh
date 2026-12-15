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
