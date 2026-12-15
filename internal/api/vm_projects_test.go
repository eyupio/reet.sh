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
	f.vmProject(t, vm)
	if list := f.listedProjects(t); len(list) != 1 || list[0]["machine"] != "vm-1.studio" {
		t.Fatalf("listed %v", list)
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

// Once nothing uses a VM's temporary project and its clone holds nothing
// that is not on GitHub, the VM is destroyed on its host, disk and all, in
// place of deleting the clone inside it.
func TestTheSweepDestroysAVMOnceItsProjectIsDoneWith(t *testing.T) {
	f, vm, p := vmWithProject(t, cleanClone(), terminalproto.VMEndResult{})
	f.srv.s.sweepTemporaryProjects(later())
	if sent := f.vmEndsSent(); len(sent) != 1 || sent[0] != (terminalproto.VMEnd{Name: "vm-1"}) {
		t.Fatalf("the host was asked %+v", f.sentRequests())
	}
	if got := f.statusesSent(); len(got) != 1 || got[0].Dir != siteCloneDir || got[0].Origin != "acme/site" {
		t.Fatalf("the VM was asked about its clone %+v", got)
	}
	if len(f.removesSent()) != 0 {
		t.Fatal("the clone was deleted inside a VM that is destroyed whole")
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
}

func TestTheSweepKeepsAVMWhoseCloneHoldsWork(t *testing.T) {
	f, _, p := vmWithProject(t, terminalproto.RepoCloneState{Marked: true, Unpushed: 1, Fingerprint: cloneFingerprint}, terminalproto.VMEndResult{})
	f.srv.s.sweepTemporaryProjects(later())
	if sent := f.vmEndsSent(); len(sent) != 0 {
		t.Fatalf("a VM with work in it was destroyed: %+v", sent)
	}
	got, err := f.st.FolderProjectFor(f.uid, p.ID)
	if err != nil || got.KeptBecause != "The clone on vm-1.studio is kept: it holds work that isn't on GitHub." {
		t.Fatalf("kept because %q, %v", got.KeptBecause, err)
	}
	if got := f.enrolled(t); len(got) != 2 {
		t.Fatalf("enrolled: %v", got)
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
		quiet(t, f, p)
	})
	t.Run("a session elsewhere on it", func(t *testing.T) {
		f, vm, p := vmWithProject(t, cleanClone(), terminalproto.VMEndResult{})
		f.openSession(t, vm.ID, browseTestHome+"/elsewhere", terminalproto.Running, "")
		f.srv.s.sweepTemporaryProjects(later())
		quiet(t, f, p)
	})
	t.Run("a session the account's own list does not show", func(t *testing.T) {
		// A viewer's sessions are left out of the list, and they still run.
		f, vm, p := vmWithProject(t, cleanClone(), terminalproto.VMEndResult{})
		f.openSession(t, vm.ID, siteCloneDir, terminalproto.Running, "")
		if err := f.st.UpdateUserRole(f.uid, "viewer"); err != nil {
			t.Fatal(err)
		}
		f.srv.s.sweepTemporaryProjects(later())
		quiet(t, f, p)
	})
	t.Run("its own agent is not connected", func(t *testing.T) {
		f, vm, p := vmWithProject(t, cleanClone(), terminalproto.VMEndResult{})
		f.peers[vm.ID].Close()
		f.srv.s.sweepTemporaryProjects(later())
		quiet(t, f, p)
	})
	t.Run("another project on it", func(t *testing.T) {
		f, vm, p := vmWithProject(t, cleanClone(), terminalproto.VMEndResult{})
		if _, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: vm.ID, Dir: browseTestHome + "/notes", Name: "notes"}); err != nil {
			t.Fatal(err)
		}
		f.srv.s.sweepTemporaryProjects(later())
		quiet(t, f, p)
	})
}

// A host that will not destroy it now leaves the VM and its project, which
// says why; the next look tries again.
func TestTheSweepSaysWhyAVMCouldNotBeDestroyed(t *testing.T) {
	f, _, p := vmWithProject(t, cleanClone(), terminalproto.VMEndResult{Reason: terminalproto.VMMakeBusy})
	f.srv.s.sweepTemporaryProjects(later())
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
	f.srv.s.sweepTemporaryProjects(later())
	if _, err := f.st.FolderProjectFor(f.uid, p.ID); err == nil {
		t.Fatal("still there once the host could destroy it")
	}
}

// What uses the VM is looked at again after the VM has answered about its
// clone, and so is the fence: a VM is not put back.
func TestTheSweepLooksAgainBeforeItDestroysAVM(t *testing.T) {
	during := func(t *testing.T, change func(f *browseAPI, vm store.SyncAgent)) {
		t.Helper()
		f, vm, p := vmWithProject(t, cleanClone(), terminalproto.VMEndResult{})
		done := false
		f.answering(func(body terminalproto.Body) terminalproto.Body {
			if _, ok := body.(terminalproto.VMEnd); ok {
				return terminalproto.VMEndResult{}
			}
			if !done {
				done = true
				change(f, vm)
			}
			return cleanClone()
		})
		f.srv.s.sweepTemporaryProjects(later())
		if sent := f.vmEndsSent(); len(sent) != 0 {
			t.Fatalf("the VM was destroyed: %+v", sent)
		}
		if _, err := f.st.FolderProjectFor(f.uid, p.ID); err != nil {
			t.Fatal("the VM's project was removed", err)
		}
	}
	t.Run("a session started meanwhile", func(t *testing.T) {
		during(t, func(f *browseAPI, vm store.SyncAgent) {
			f.openSession(t, vm.ID, browseTestHome+"/elsewhere", terminalproto.Running, "")
		})
	})
	t.Run("the controller fenced meanwhile", func(t *testing.T) {
		during(t, func(f *browseAPI, _ store.SyncAgent) {
			if _, err := f.st.SetFence(""); err != nil {
				t.Fatal(err)
			}
		})
	})
}

// The usual case: the VM had a session, which has ended. The VM goes and the
// session can still be read.
func TestTheSweepLeavesADestroyedVMsSessionsToRead(t *testing.T) {
	f, vm, p := vmWithProject(t, cleanClone(), terminalproto.VMEndResult{})
	f.openSession(t, vm.ID, siteCloneDir, terminalproto.Ended, "")
	f.srv.s.sweepTemporaryProjects(later())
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
	f.srv.s.sweepTemporaryProjects(later())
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
