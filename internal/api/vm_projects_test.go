package api

import (
	"testing"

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

// Removing the clone would leave a VM with nothing in it, so a VM's project
// waits for its VM.
func TestTheSweepLeavesAVMsProject(t *testing.T) {
	f := vmDestroyFixture(t, vmEndCaps())
	vm := f.addVM(t, f.agent, "vm-1")
	f.connect(t, vm.ID, cloneRemoveCaps())
	p := f.vmProject(t, vm)
	f.machineClone(cleanClone(), terminalproto.RepoCloneRemoved{Dir: siteCloneDir})
	f.srv.s.sweepTemporaryProjects(later())
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("the VM was asked %+v", sent)
	}
	if _, err := f.st.FolderProjectFor(f.uid, p.ID); err != nil {
		t.Fatal("the VM's project was removed", err)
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
