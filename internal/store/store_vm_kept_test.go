package store

import (
	"errors"
	"testing"
)

func TestAVMIsMarkedKeptAndStartedAgain(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	_, vm := vmUnder(t, s, uid)
	because := "The clone on vm-1.studio is kept: it holds work that isn't on GitHub."
	if err := s.MarkVMKept(uid, vm.ID, because, 1<<30, 1700000000000); err != nil {
		t.Fatal(err)
	}
	if a, _ := recordOf(t, s, uid, vm.ID); a.KeptAt != 1700000000000 || a.KeptBecause != because || a.KeptBytes != 1<<30 {
		t.Fatalf("the kept VM: %+v", a)
	}
	if err := s.ClearVMKept(uid, vm.ID); err != nil {
		t.Fatal(err)
	}
	if a, ok := recordOf(t, s, uid, vm.ID); !ok || a.KeptAt != 0 || a.KeptBecause != "" || a.KeptBytes != 0 {
		t.Fatalf("started again: %+v", a)
	}
}

// Only a VM that is still there is kept: not a machine, and not a VM that
// was destroyed since.
func TestOnlyAVMThatIsStillThereIsKept(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	host, vm := vmUnder(t, s, uid)
	sessionOn(t, s, uid, vm)
	if err := s.MarkVMKept(uid, host.ID, "why", 1, 1); !errors.Is(err, ErrUnknownMachine) {
		t.Fatalf("a machine: %v", err)
	}
	if err := s.MarkVMKept(uid+1, vm.ID, "why", 1, 1); !errors.Is(err, ErrUnknownMachine) {
		t.Fatalf("another account's VM: %v", err)
	}
	if err := s.MarkVMGone(uid, vm.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkVMKept(uid, vm.ID, "why", 1, 1); !errors.Is(err, ErrUnknownMachine) {
		t.Fatalf("a destroyed VM: %v", err)
	}
	if a, _ := recordOf(t, s, uid, vm.ID); a.KeptAt != 0 || a.GoneAt == 0 {
		t.Fatalf("the destroyed VM: %+v", a)
	}
}
