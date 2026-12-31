package store

import (
	"testing"
	"time"
)

// vmVars is a host with the project Site, which has TOKEN, and its VM vm-1. Times are in minutes.
type vmVars struct {
	*Store
	uid      int64
	host, vm string
	site     FolderProject
}

func newVMVars(t *testing.T) *vmVars {
	t.Helper()
	s := newStore(t)
	uid, err := s.DefaultOwner()
	if err != nil {
		t.Fatal(err)
	}
	host, _, err := s.EnrollSyncAgent(uid, "studio", "test")
	if err != nil {
		t.Fatal(err)
	}
	vm, _, err := s.EnrollSyncAgent(uid, "vm-1.studio", "test")
	if err != nil {
		t.Fatal(err)
	}
	f := &vmVars{s, uid, host.ID, vm.ID, mustFP(t, s, uid, FolderProject{Host: host.ID, Dir: "/site", Name: "Site"})}
	f.exec(t, `UPDATE sync_agents SET parent_id='`+host.ID+`' WHERE id='`+vm.ID+`'`)
	f.set(t, "TOKEN", 1)
	return f
}

func minutes(n int64) int64 { return n * time.Minute.Milliseconds() }

func (f *vmVars) exec(t *testing.T, q string) {
	t.Helper()
	if _, err := f.db.Exec(q); err != nil {
		t.Fatal(err)
	}
}

func (f *vmVars) set(t *testing.T, name string, at int64) {
	t.Helper()
	if err := f.SaveProjectVariableFor(f.uid, ProjectVariable{ProjectID: f.site.ID, Host: f.host, Name: name, Real: true, SetAt: minutes(at)}); err != nil {
		t.Fatal(err)
	}
}

func (f *vmVars) start(t *testing.T, vm string, again bool, at int64) {
	t.Helper()
	project, names, err := f.VMVariablesProjectFor(f.uid, f.host, f.site.ID, "")
	if err == nil {
		err = f.VMStartingWithFor(f.uid, f.host, vm, project, names, again, minutes(at))
	}
	if err != nil {
		t.Fatal(err)
	}
}

func (f *vmVars) booted(t *testing.T, at int64) {
	t.Helper()
	if err := f.VMBootedFor(f.uid, f.vm, minutes(at)); err != nil {
		t.Fatal(err)
	}
}

// holds fails unless exactly the VM want, or with "" none, is listed. down is whether reet has it as shut down.
func (f *vmVars) holds(t *testing.T, what, want string, down bool) {
	t.Helper()
	held, err := f.VMsHoldingOldVariablesFor(f.uid, f.site.ID)
	if err != nil {
		t.Fatal(err)
	}
	if want == "" && len(held) == 0 || want != "" && len(held) == 1 && held[0] == (VMHolding{want, "vm-1", down}) {
		return
	}
	t.Errorf("%s: %+v, want %q", what, held, want)
}

func TestAVMIsListedForWhatItWasStartedWith(t *testing.T) {
	f := newVMVars(t)
	f.start(t, "vm-1", false, 10)
	f.booted(t, 10)
	f.holds(t, "with what there is now", "", false)
	f.set(t, "ADDED", 20)
	f.holds(t, "without one that was added since", "", false)
	f.set(t, "TOKEN", 20)
	f.holds(t, "with one that was replaced", f.vm, false)
	// Asked again while it ran: its boot is still the old one, so it still has the old value.
	f.start(t, "vm-1", true, 30)
	f.holds(t, "asked again", f.vm, false)
	f.booted(t, 10)
	f.holds(t, "ran all along", f.vm, false)
	f.start(t, "vm-1", true, 40)
	f.booted(t, 40)
	f.holds(t, "started again", "", false)
	if err := f.RemovingProjectVariablesFor(f.uid, f.site.ID, "", "TOKEN"); err != nil {
		t.Fatal(err)
	}
	f.holds(t, "with one that is being removed", f.vm, false)
	if err := f.ForgetProjectVariableFor(f.uid, f.site.ID, f.host, ""); err != nil {
		t.Fatal(err)
	}
	f.holds(t, "with one that is removed", f.vm, false)
	if err := f.RemovingProjectVariablesFor(f.uid, f.site.ID, "", ""); err != nil {
		t.Fatal(err)
	}
	f.start(t, "vm-1", true, 50)
	f.booted(t, 50)
	f.holds(t, "started again with none", "", false)
}

// reet hears nothing of a start by hand but the VM's own word of when it booted.
func TestAVMStartedByHandHasWhatThereWasThen(t *testing.T) {
	f := newVMVars(t)
	f.start(t, "vm-1", false, 10)
	f.booted(t, 10)
	f.set(t, "TOKEN", 20)
	f.booted(t, 30)
	f.holds(t, "booted after the change", "", false)
	f.set(t, "TOKEN", 40)
	f.booted(t, 40)
	f.holds(t, "booted as it was changed", f.vm, false)
}

func TestAStartThatDidNotHappenIsTakenBack(t *testing.T) {
	f := newVMVars(t)
	f.start(t, "vm-1", false, 10)
	f.booted(t, 10)
	f.set(t, "ADDED", 20)
	f.start(t, "vm-1", true, 30)
	if err := f.VMNotStartedFor(f.uid, f.host, "vm-1", minutes(30)); err != nil {
		t.Fatal(err)
	}
	f.set(t, "ADDED", 40)
	f.holds(t, "one it never had", "", false)
	f.set(t, "TOKEN", 40)
	f.holds(t, "one it has", f.vm, false)
}

func TestAVMThatIsDownIsSaidToBe(t *testing.T) {
	f := newVMVars(t)
	f.start(t, "vm-1", false, 10)
	f.set(t, "TOKEN", 20)
	if err := f.MarkVMKept(f.uid, f.vm, "idle", 0, minutes(30)); err != nil {
		t.Fatal(err)
	}
	f.holds(t, "shut down", f.vm, true)
	f.start(t, "vm-1", true, 40)
	f.set(t, "TOKEN", 41)
	f.holds(t, "asked for since, and not heard from", f.vm, false)
}

// A new VM has no record of its own until it enrols, and one that is gone holds nothing.
func TestANewVMIsListedWhileItStarts(t *testing.T) {
	f := newVMVars(t)
	f.exec(t, `UPDATE sync_agents SET host='vm-0.studio' WHERE id='`+f.vm+`'`)
	if err := f.VMMaking(f.uid, f.host, "vm-1", f.site.ID, ""); err != nil {
		t.Fatal(err)
	}
	f.start(t, "vm-1", false, 10)
	f.set(t, "TOKEN", 20)
	f.holds(t, "still starting", f.host+"/vm-1", false)
	f.exec(t, `UPDATE sync_agents SET host='vm-1.studio' WHERE id='`+f.vm+`'`)
	f.holds(t, "enrolled", f.vm, false)
	if err := f.VMMade(f.uid, f.host, "vm-1"); err != nil {
		t.Fatal(err)
	}
	f.holds(t, "in use", f.vm, false)
	if err := f.MarkVMGone(f.uid, f.vm); err != nil {
		t.Fatal(err)
	}
	f.holds(t, "gone", "", false)
	var left int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM vm_variables`).Scan(&left); err != nil || left != 0 {
		t.Error("left on record:", left, err)
	}
	// One of its name that somebody else's account has is not it.
	if held, err := f.VMsHoldingOldVariablesFor(f.uid+1, f.site.ID); err != nil || len(held) != 0 {
		t.Error(held, err)
	}
}
