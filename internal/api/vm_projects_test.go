package api

import (
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// vmProject saves a temporary project reet cloned on a VM.
func (f *browseAPI) vmProject(t *testing.T, vm store.SyncAgent) store.FolderProject {
	t.Helper()
	p, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: vm.ID, Dir: siteCloneDir, IsRepo: true, BaseBranch: "main", Origin: "acme/site", Cloned: true, Temporary: true})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func (f *browseAPI) listedProjects(t *testing.T) []map[string]any {
	t.Helper()
	code, out, text := f.get(t, f.cookie, "/api/v2/folder-projects")
	if code != 200 {
		t.Fatal(code, text)
	}
	var list []map[string]any
	for _, p := range out["projects"].([]any) {
		list = append(list, p.(map[string]any))
	}
	return list
}

func TestAVMsProjectIsListedUnderItsName(t *testing.T) {
	f := vmDestroyFixture(t, vmEndCaps())
	vm := f.addVM(t, f.agent, "vm-1")
	onVM := f.vmProject(t, vm)
	if list := f.listedProjects(t); len(list) != 1 || list[0]["machine"] != "vm-1.studio" || list[0]["onVm"] != true {
		t.Fatalf("listed %v", list)
	}
	onMachine, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent, Dir: "/home/tester/studio", Name: "Studio"})
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]map[string]any{}
	for _, p := range f.listedProjects(t) {
		byID[p["id"].(string)] = p
	}
	if byID[onVM.ID]["onVm"] != true {
		t.Fatalf("the VM's project is not marked onVm: %v", byID[onVM.ID])
	}
	if _, marked := byID[onMachine.ID]["onVm"]; marked {
		t.Fatalf("the machine's project is marked onVm: %v", byID[onMachine.ID])
	}
}

// vmWithProject is a connected VM on studio with the temporary project reet
// cloned in it. clone is what the VM says of the clone, and end what studio
// answers when asked to destroy a VM.
func vmWithProject(t *testing.T, clone terminalproto.RepoCloneState, end terminalproto.VMEndResult) (*browseAPI, store.SyncAgent, store.FolderProject) {
	t.Helper()
	f := vmDestroyFixture(t, vmEndCaps())
	vm := f.addVM(t, f.agent, "vm-1")
	f.connect(t, vm.ID, cloneRemoveCaps())
	p := f.vmProject(t, vm)
	f.vmAnswers(clone, end)
	return f, vm, p
}

func (f *browseAPI) vmAnswers(clone terminalproto.RepoCloneState, end terminalproto.VMEndResult) {
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		if _, ok := body.(terminalproto.VMEnd); ok {
			return end
		}
		return clone
	})
}

func (f *browseAPI) vmEndsSent() []terminalproto.VMEnd {
	var out []terminalproto.VMEnd
	for _, body := range f.sentRequests() {
		if c, ok := body.(terminalproto.VMEnd); ok {
			out = append(out, c)
		}
	}
	return out
}

// Once nothing has used the project of a VM for two looks, the VM is destroyed on its host, disk and all, whatever its
// clone holds and whether or not the VM itself answers. The clone is not asked about.
func TestTheSweepDestroysAVMOnceItsProjectIsDoneWith(t *testing.T) {
	for name, change := range map[string]func(*browseAPI, store.SyncAgent){
		"all on GitHub":    func(*browseAPI, store.SyncAgent) {},
		"work that is not": func(f *browseAPI, _ store.SyncAgent) { f.vmAnswers(unpushedClone(), terminalproto.VMEndResult{}) },
		"not answering":    func(f *browseAPI, vm store.SyncAgent) { f.peers[vm.ID].Close(); <-f.peers[vm.ID].Done() },
	} {
		t.Run(name, func(t *testing.T) {
			f, vm, p := vmWithProject(t, cleanClone(), terminalproto.VMEndResult{})
			change(f, vm)
			f.idleTwice(t)
			if sent := f.vmEndsSent(); len(sent) != 1 || sent[0] != (terminalproto.VMEnd{Name: "vm-1"}) || len(f.sentRequests()) != 1 {
				t.Fatalf("the machines were asked %+v", f.sentRequests())
			}
			if _, err := f.st.FolderProjectFor(f.uid, p.ID); err == nil {
				t.Fatal("the VM's project is still there")
			}
			if got := f.enrolled(t); len(got) != 1 || got[0] != "studio" {
				t.Fatalf("still enrolled: %v (the VM was %s)", got, vm.Host)
			}
			rows := projectEvents(t, f.st, f.uid, "vm-destroy")
			if len(rows) != 1 || rows[0]["vm"] != "vm-1" || rows[0]["host"] != "studio" || rows[0]["temporary"] != true || rows[0]["project"] != p.ID {
				t.Fatalf("the record of it: %v", rows)
			}
		})
	}
}

// While it is new, or anything else is on the VM, nothing is asked of anyone.
func TestTheSweepLeavesAVMThatIsInUse(t *testing.T) {
	quiet := func(t *testing.T, f *browseAPI, p store.FolderProject) {
		t.Helper()
		if sent := f.sentRequests(); len(sent) != 0 {
			t.Fatalf("asked %+v", sent)
		}
		if _, err := f.st.FolderProjectFor(f.uid, p.ID); err != nil {
			t.Fatal("the VM's project was removed", err)
		}
	}
	t.Run("new", func(t *testing.T) {
		f, _, p := vmWithProject(t, cleanClone(), terminalproto.VMEndResult{})
		f.srv.s.sweepTemporaryProjects(time.Now())
		f.srv.s.sweepTemporaryProjects(time.Now().Add(time5))
		quiet(t, f, p)
	})
	t.Run("a session elsewhere on it", func(t *testing.T) {
		f, vm, p := vmWithProject(t, cleanClone(), terminalproto.VMEndResult{})
		f.openSession(t, vm.ID, browseTestHome+"/elsewhere", terminalproto.Running, "")
		f.idleTwice(t)
		quiet(t, f, p)
	})
	t.Run("a session the account's own list does not show", func(t *testing.T) {
		// A viewer's sessions are left out of the list, and they still run.
		f, vm, p := vmWithProject(t, cleanClone(), terminalproto.VMEndResult{})
		f.openSession(t, vm.ID, siteCloneDir, terminalproto.Running, "")
		if err := f.st.UpdateUserRole(f.uid, "viewer"); err != nil {
			t.Fatal(err)
		}
		f.idleTwice(t)
		quiet(t, f, p)
	})
	t.Run("a session that wakes it", func(t *testing.T) {
		f, vm, p := vmWithProject(t, cleanClone(), terminalproto.VMEndResult{})
		waking := make(chan struct{}, 1)
		waking <- struct{}{}
		f.srv.s.vmWakes.Store(vm.ID, waking)
		f.idleTwice(t)
		quiet(t, f, p)
	})
	t.Run("another project on it", func(t *testing.T) {
		f, vm, p := vmWithProject(t, cleanClone(), terminalproto.VMEndResult{})
		if _, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: vm.ID, Dir: browseTestHome + "/notes", Name: "notes"}); err != nil {
			t.Fatal(err)
		}
		f.idleTwice(t)
		quiet(t, f, p)
	})
}

// A host that will not destroy it now leaves the VM and its project, which
// says why; the next look tries again.
func TestTheSweepSaysWhyAVMCouldNotBeDestroyed(t *testing.T) {
	f, _, p := vmWithProject(t, cleanClone(), terminalproto.VMEndResult{Reason: terminalproto.VMMakeBusy})
	f.idleTwice(t)
	got, err := f.st.FolderProjectFor(f.uid, p.ID)
	if err != nil || got.KeptBecause != "reet could not destroy vm-1 by itself: studio is busy with another VM. Try again in a moment. If vm-1 is still listed on Machines, you can destroy it there." {
		t.Fatalf("kept because %q, %v", got.KeptBecause, err)
	}
	if got := f.enrolled(t); len(got) != 2 {
		t.Fatalf("enrolled: %v", got)
	}
	if rows := projectEvents(t, f.st, f.uid, "vm-destroy"); len(rows) != 0 {
		t.Fatalf("a destroy that did not happen was recorded: %v", rows)
	}
	f.vmAnswers(cleanClone(), terminalproto.VMEndResult{})
	f.srv.s.sweepTemporaryProjects(later().Add(2 * time5))
	if _, err := f.st.FolderProjectFor(f.uid, p.ID); err == nil {
		t.Fatal("still there once the host could destroy it")
	}
}

// What the sweep read is looked at again under the project's mark, right before the VM ends: it is not put back.
func TestTheSweepLooksAgainBeforeItEndsAVM(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*testing.T, *browseAPI, store.SyncAgent, store.FolderProject)
		ends   bool
	}{
		"nothing changed": {func(*testing.T, *browseAPI, store.SyncAgent, store.FolderProject) {}, true},
		"a session started meanwhile": {func(t *testing.T, f *browseAPI, vm store.SyncAgent, _ store.FolderProject) {
			f.openSession(t, vm.ID, browseTestHome+"/elsewhere", terminalproto.Running, "")
		}, false},
		"the controller fenced meanwhile": {func(t *testing.T, f *browseAPI, _ store.SyncAgent, _ store.FolderProject) {
			if _, err := f.st.SetFence(""); err != nil {
				t.Fatal(err)
			}
		}, false},
		"the person kept it meanwhile": {func(t *testing.T, f *browseAPI, _ store.SyncAgent, p store.FolderProject) {
			if _, err := f.st.KeepFolderProjectFor(f.uid, p.ID); err != nil {
				t.Fatal(err)
			}
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			f, vm, p := vmWithProject(t, cleanClone(), terminalproto.VMEndResult{})
			c.change(t, f, vm, p)
			ended := false
			f.srv.s.endIdleVM(f.uid, p, func() { ended = true })
			if ended != c.ends {
				t.Fatalf("ended: %v", ended)
			}
		})
	}
}

// The usual case: the VM had a session, which has ended. The VM goes and the
// session can still be read.
func TestTheSweepLeavesADestroyedVMsSessionsToRead(t *testing.T) {
	f, vm, p := vmWithProject(t, cleanClone(), terminalproto.VMEndResult{})
	f.openSession(t, vm.ID, siteCloneDir, terminalproto.Ended, "")
	f.idleTwice(t)
	if sent := f.vmEndsSent(); len(sent) != 1 {
		t.Fatalf("the host was asked %+v", f.sentRequests())
	}
	if _, err := f.st.FolderProjectFor(f.uid, p.ID); err == nil {
		t.Fatal("the VM's project is still there")
	}
	if sessions, err := f.st.TerminalSessionsFor(f.uid); err != nil || len(sessions) != 1 {
		t.Fatalf("its session: %v, %v", sessions, err)
	}
	agents, _ := f.st.SyncAgentsWithVMsFor(f.uid)
	gone := false
	for _, a := range agents {
		gone = gone || a.ID == vm.ID && a.GoneAt > 0
	}
	if !gone {
		t.Fatalf("the VM's record is not marked gone: %+v", agents)
	}
}

// A project the person kept is theirs: its VM is never destroyed for them.
func TestTheSweepLeavesAKeptVMProject(t *testing.T) {
	f, _, p := vmWithProject(t, cleanClone(), terminalproto.VMEndResult{})
	if _, err := f.st.KeepFolderProjectFor(f.uid, p.ID); err != nil {
		t.Fatal(err)
	}
	f.idleTwice(t)
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("asked %+v", sent)
	}
	if got := f.enrolled(t); len(got) != 2 {
		t.Fatalf("enrolled: %v", got)
	}
}

func TestDestroyingAVMForgetsItsProject(t *testing.T) {
	f := vmDestroyFixture(t, vmEndCaps())
	vm := f.addVM(t, f.agent, "vm-1")
	f.vmProject(t, vm)
	f.answering(func(terminalproto.Body) terminalproto.Body { return terminalproto.VMEndResult{} })
	if code, out := f.destroy(t, vm.ID); code != 200 {
		t.Fatal(code, out)
	}
	if list := f.listedProjects(t); len(list) != 0 {
		t.Fatalf("still listed %v", list)
	}
}
