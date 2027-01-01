package store

import (
	"database/sql"
	"github.com/eyupio/reet.sh/internal/terminalproto"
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

// asks records a request for the VM with the project's names, and gives its time.
func (f *vmVars) asks(t *testing.T, project, names string, at int64) int64 {
	t.Helper()
	asked, err := f.VMStartingWithFor(f.uid, f.host, "vm-1", project, names, minutes(at))
	if err != nil {
		t.Fatal(err)
	}
	return asked
}

func (f *vmVars) start(t *testing.T, at int64) {
	t.Helper()
	project, names, err := f.VMVariablesProjectFor(f.uid, f.host, f.site.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	f.asks(t, project, names, at)
}

// down is the host's word that it shut the VM down, which it was asked for at at.
func (f *vmVars) down(t *testing.T, at int64) {
	t.Helper()
	if err := f.VMDownFor(f.uid, f.vm, minutes(at)); err != nil {
		t.Fatal(err)
	}
}

func (f *vmVars) connects(t *testing.T) {
	t.Helper()
	if _, err := f.BeginRemoteConnectionFor(f.uid, f.vm, syncID(), gatedStoreCaps()); err != nil {
		t.Fatal(err)
	}
}

// holds fails unless exactly the VM want, or with "" none, is listed.
func (f *vmVars) holds(t *testing.T, what, want string) {
	t.Helper()
	held, err := f.VMsHoldingOldVariablesFor(f.uid, f.site.ID)
	if err != nil {
		t.Fatal(err)
	}
	if want == "" && len(held) == 0 || want != "" && len(held) == 1 && held[0] == (VMHolding{want, "vm-1"}) {
		return
	}
	t.Errorf("%s: %+v, want %q", what, held, want)
}

func TestAVMIsListedForWhatItWasStartedWith(t *testing.T) {
	f := newVMVars(t)
	f.start(t, 10)
	f.holds(t, "with what there is now", "")
	f.set(t, "ADDED", 20)
	f.holds(t, "without one that was added since", "")
	f.set(t, "TOKEN", 20)
	f.holds(t, "with one that was replaced", f.vm)
	// Its host answers alike for one that ran all along, which still has the old value.
	f.start(t, 30)
	f.connects(t)
	f.holds(t, "asked for again", f.vm)
	f.down(t, 40)
	f.holds(t, "shut down", "")
	f.start(t, 41)
	f.connects(t)
	f.holds(t, "started again", "")
	if err := f.RemovingProjectVariablesFor(f.uid, f.site.ID, "", "TOKEN"); err != nil {
		t.Fatal(err)
	}
	f.holds(t, "with one that is being removed", f.vm)
	if err := f.ForgetProjectVariableFor(f.uid, f.site.ID, f.host, ""); err != nil {
		t.Fatal(err)
	}
	f.holds(t, "with one that is removed", f.vm)
	if err := f.RemovingProjectVariablesFor(f.uid, f.site.ID, "", ""); err != nil {
		t.Fatal(err)
	}
	f.start(t, 50)
	f.holds(t, "asked for again with none", f.vm)
	if err := f.ForgetProjectVariableFor(f.uid, f.site.ID, f.host, ""); err != nil {
		t.Fatal(err)
	}
	f.down(t, 60)
	f.start(t, 61)
	f.connects(t)
	f.holds(t, "started again with none", "")
	// The names it was asked for with before are those a start by hand gives.
	f.down(t, 70)
	f.set(t, "TOKEN", 71)
	f.connects(t)
	f.set(t, "TOKEN", 72)
	f.holds(t, "started by hand with one that was back", f.vm)
}

// Two requests may come in one millisecond, and the clock may step back: each is its own, and the later is the later.
func TestEachRequestForAVMIsItsOwn(t *testing.T) {
	f := newVMVars(t)
	first := f.asks(t, f.site.ID, "TOKEN", 10)
	second := f.asks(t, f.site.ID, "TOKEN", 10)
	third := f.asks(t, f.site.ID, "TOKEN", 9)
	if first >= second || second >= third {
		t.Fatal(first, second, third)
	}
	for _, at := range []int64{second, third} {
		if err := f.VMNotStartedFor(f.uid, f.host, "vm-1", at); err != nil {
			t.Fatal(err)
		}
	}
	f.set(t, "TOKEN", 20)
	f.holds(t, "the one that is left", f.vm)
}

// The host's word that it booted the VM ends what was asked for before, and nothing that was asked for since.
func TestABootEndsWhatAVMHeldBefore(t *testing.T) {
	f := newVMVars(t)
	f.asks(t, f.site.ID, "TOKEN", 10)
	f.set(t, "TOKEN", 20)
	booted := f.asks(t, f.site.ID, "TOKEN", 30)
	boots := func() {
		t.Helper()
		if err := f.VMBootedFor(f.uid, f.host, "vm-1", booted); err != nil {
			t.Fatal(err)
		}
	}
	boots()
	f.holds(t, "booted", "")
	// Replaced between the request and the boot: the host gave it the old one or the new.
	booted = f.asks(t, f.site.ID, "TOKEN", 40)
	f.set(t, "TOKEN", 41)
	boots()
	f.holds(t, "replaced before it booted", f.vm)
	// Another that was asked for meanwhile found it running, or has yet to be answered.
	booted = f.asks(t, f.site.ID, "TOKEN", 50)
	f.asks(t, f.site.ID, "TOKEN", 51)
	boots()
	f.holds(t, "asked for twice", "")
	f.set(t, "TOKEN", 60)
	f.holds(t, "and replaced", f.vm)
}

// reet hears nothing of a start by hand but the VM's connection, which stays known once it drops.
func TestAKeptVMStartedByHandIsListed(t *testing.T) {
	f := newVMVars(t)
	f.start(t, 10)
	if err := f.MarkVMKept(f.uid, f.vm, "idle", 0, minutes(20)); err != nil {
		t.Fatal(err)
	}
	f.set(t, "TOKEN", 21)
	f.holds(t, "kept, and its host did not say that it is down", f.vm)
	f.down(t, 30)
	f.holds(t, "down", "")
	f.connects(t)
	f.holds(t, "started by hand with what there is", "")
	f.set(t, "TOKEN", 40)
	f.holds(t, "replaced since", f.vm)
}

// One that is replaced while the VM is shut down may have been given to it before.
func TestAVariableReplacedDuringAShutdownStaysListed(t *testing.T) {
	f := newVMVars(t)
	f.start(t, 10)
	f.set(t, "TOKEN", 31)
	f.down(t, 30)
	f.connects(t)
	f.holds(t, "back", f.vm)
}

func TestAStartThatDidNotHappenIsTakenBack(t *testing.T) {
	f := newVMVars(t)
	f.start(t, 10)
	f.set(t, "ADDED", 20)
	f.start(t, 30)
	if err := f.VMNotStartedFor(f.uid, f.host, "vm-1", minutes(30)); err != nil {
		t.Fatal(err)
	}
	f.set(t, "ADDED", 40)
	f.holds(t, "one it never had", "")
	f.set(t, "TOKEN", 40)
	f.holds(t, "one it has", f.vm)
}

func TestAVMOfARepositoryIsHeldToEachProjectItMayHoldValuesOf(t *testing.T) {
	f := newVMVars(t)
	other := mustFP(t, f.Store, f.uid, FolderProject{Host: f.host, Dir: "/again", Name: "Again", Origin: "acme/site", IsRepo: true})
	f.exec(t, `UPDATE sync_agents SET source_repo='acme/site' WHERE id='`+f.vm+`'`)
	if err := f.SaveProjectVariableFor(f.uid, ProjectVariable{ProjectID: other.ID, Host: f.host, Name: "TOKEN", Real: true, SetAt: 1}); err != nil {
		t.Fatal(err)
	}
	is := func(what string, want bool) {
		t.Helper()
		if got, err := f.VMOfAnotherProjectFor(f.uid, f.vm); err != nil || got != want {
			t.Errorf("%s: %v %v", what, got, err)
		}
	}
	is("never asked for with any", false)
	f.asks(t, f.site.ID, "TOKEN", 10)
	is("asked for with Site's", true)
	f.asks(t, "", "", 20)
	is("and with none since", true)
	own := f.asks(t, other.ID, "TOKEN", 30)
	is("and with its own since", true)
	if err := f.VMBootedFor(f.uid, f.host, "vm-1", own); err != nil {
		t.Fatal(err)
	}
	is("booted with its own", false)
	f.asks(t, f.site.ID, "TOKEN", 40)
	if err := f.VMBootedFor(f.uid, f.host, "vm-1", f.asks(t, "", "", 50)); err != nil {
		t.Fatal(err)
	}
	is("booted with none", false)
	if got, err := f.VMOfAnotherProjectFor(f.uid, f.host); err != nil || got {
		t.Error("a machine:", got, err)
	}
}

// A new VM has no record of its own until it enrols, and one that is gone holds nothing.
func TestANewVMIsListedWhileItStarts(t *testing.T) {
	f := newVMVars(t)
	f.exec(t, `UPDATE sync_agents SET host='vm-0.studio' WHERE id='`+f.vm+`'`)
	if err := f.VMMaking(f.uid, f.host, "vm-1", f.site.ID, ""); err != nil {
		t.Fatal(err)
	}
	f.start(t, 10)
	f.set(t, "TOKEN", 20)
	f.holds(t, "still starting", f.host+"/vm-1")
	f.exec(t, `UPDATE sync_agents SET host='vm-1.studio' WHERE id='`+f.vm+`'`)
	f.holds(t, "enrolled", f.vm)
	if err := f.VMMade(f.uid, f.host, "vm-1"); err != nil {
		t.Fatal(err)
	}
	f.holds(t, "in use", f.vm)
	if err := f.MarkVMGone(f.uid, f.vm); err != nil {
		t.Fatal(err)
	}
	f.holds(t, "gone", "")
	var left int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM vm_variables`).Scan(&left); err != nil || left != 0 {
		t.Error("left on record:", left, err)
	}
	// One of its name that somebody else's account has is not it.
	if held, err := f.VMsHoldingOldVariablesFor(f.uid+1, f.site.ID); err != nil || len(held) != 0 {
		t.Error(held, err)
	}
}

func TestAVMThatWasNeverMadeLeavesNothing(t *testing.T) {
	f := newVMVars(t)
	left := func() (rows int) {
		t.Helper()
		if err := f.db.QueryRow(`SELECT (SELECT COUNT(*) FROM vm_variables)+(SELECT COUNT(*) FROM vm_making)`).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		return rows
	}
	f.start(t, 10)
	asked := left()
	if err := f.VMNeverMadeFor(f.uid, f.host, "vm-1"); err != nil || left() != asked {
		t.Errorf("one that has enrolled: %d rows of %d, %v", left(), asked, err)
	}
	f.exec(t, `UPDATE sync_agents SET host='vm-0.studio' WHERE id='`+f.vm+`'`)
	if err := f.VMMaking(f.uid, f.host, "vm-1", f.site.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := f.VMNeverMadeFor(f.uid, f.host, "vm-1"); err != nil || left() != 0 {
		t.Errorf("%d rows, %v", left(), err)
	}
}

// It may run without them: the request that says so may have failed for that.
func TestAKeptVMFromBeforeItsProjectHadVariablesMayLackThem(t *testing.T) {
	f := newVMVars(t)
	lacks := func(what string, want int) {
		t.Helper()
		got, old, err := f.VMVariablesInDoubtFor(f.uid, f.vm, []string{"TOKEN"})
		if err != nil || old || len(got) != want {
			t.Errorf("%s: %v %v %v", what, got, old, err)
		}
	}
	lacks("never asked for", 1)
	asked := f.asks(t, f.site.ID, "TOKEN", 10)
	lacks("started again, and refused", 1)
	if err := f.VMBootedFor(f.uid, f.host, "vm-1", asked); err != nil {
		t.Fatal(err)
	}
	lacks("booted for it", 0)
}

func TestSharedVMVariablesRecordOnlyInheritedNames(t *testing.T) {
	f := newVMVars(t)
	scope := terminalproto.SharedVMVarsPrefix + f.host
	save := func(name string, at int64) {
		if err := f.SaveProjectVariableFor(f.uid, ProjectVariable{ProjectID: scope, Host: f.host, Name: name, Real: true, SetAt: minutes(at)}); err != nil {
			t.Fatal(err)
		}
	}
	save("TOKEN", 1)
	save("REGION", 1)
	f.asks(t, f.site.ID, "TOKEN", 2)
	save("TOKEN", 3)
	if old, err := f.VMsHoldingOldVariablesFor(f.uid, scope); err != nil || len(old) != 0 {
		t.Fatal(old, err)
	}
	save("REGION", 4)
	if old, err := f.VMsHoldingOldVariablesFor(f.uid, scope); err != nil || len(old) != 1 || old[0].ID != f.vm {
		t.Fatal(old, err)
	}
}

func TestSharedVMVariablesSurviveMigrationAndRestore(t *testing.T) {
	f := newVMVars(t)
	scope := terminalproto.SharedVMVarsPrefix + f.host
	for name, sealed := range map[string]string{"REGION": "readable", "TOKEN": "unreadable"} {
		if err := f.SaveSharedVMVar(f.uid, SharedVMVar{Name: name, Sealed: sealed, Real: true, SetAt: 1}); err != nil {
			t.Fatal(err)
		}
		if err := f.SaveProjectVariableFor(f.uid, ProjectVariable{ProjectID: scope, Host: f.host, Name: name, Real: true, SetAt: 1}); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.migrateProjectVariables(); err != nil {
		t.Fatal(err)
	}
	check := func(id string, count int, removed string) {
		t.Helper()
		rows, err := f.ProjectVariablesFor(f.uid, id)
		if err != nil || len(rows) != count {
			t.Fatal(rows, err)
		}
		for _, r := range rows {
			if r.Removing != (r.Name == removed) {
				t.Errorf("%s %s removing=%t", id, r.Name, r.Removing)
			}
		}
	}
	check(scope, 2, "")
	if err := f.withTx(func(tx *sql.Tx) error {
		cleared, err := clearUnreadable(t.Context(), tx, func(v string) bool { return v == "unreadable" })
		if len(cleared) != 1 {
			t.Errorf("restore warnings: %v", cleared)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	check(scope, 2, "TOKEN")
	check(f.site.ID, 1, "")
	vars, err := f.SharedVMVarsFor(f.uid)
	if err != nil || len(vars) != 1 || vars[0].Name != "REGION" {
		t.Errorf("expected only readable default, count=%d err=%v", len(vars), err)
	}
}
