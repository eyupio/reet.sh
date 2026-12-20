package api

import (
	"net/http"
	"reflect"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// A plain terminal in a reet microVM with no project: the VM is made and nothing is cloned or copied into it, even by a
// template that cannot clone. Its project is its home folder, temporary, so the sweep ends it.
func TestAnEmptyVMIsMadeForATerminal(t *testing.T) {
	f := vmCloneFixture(t, vmCloneHost{guest: func(caps *terminalproto.Capabilities) { caps.RepoClone = false }})
	code, out := f.postLike(t, map[string]any{"host": f.agent, "vm": true, "empty": true})
	if code != http.StatusAccepted || out["dir"] != terminalproto.VMGuestHome {
		t.Fatal(code, out)
	}
	out = f.waitClone(t, out["cloneId"].(string))
	if out["state"] != "done" {
		t.Fatal(out)
	}
	if sent, want := f.sentRequests(), []terminalproto.Body{terminalproto.VMMake{Name: f.vmAsked(t)}}; !reflect.DeepEqual(sent, want) {
		t.Fatalf("the machines were asked %+v", sent)
	}
	vms, _ := f.st.VMsOf(f.uid, f.agent)
	p, err := f.st.FolderProjectFor(f.uid, out["project"].(map[string]any)["id"].(string))
	if err != nil || len(vms) != 1 {
		t.Fatal(err, vms)
	}
	if p.Host != vms[0].ID || p.Dir != terminalproto.VMGuestHome || !p.Temporary || p.IsRepo || p.Origin != "" || p.Cloned || p.CopiedFrom != "" {
		t.Fatalf("the VM's project: %+v", p)
	}
}

func TestAnEmptyVMIsOnlyAVMWithNothingInIt(t *testing.T) {
	f := vmCloneFixture(t, vmCloneHost{caps: copying})
	like := f.savedLike(t, "acme/site")
	for _, body := range []map[string]any{
		{"host": f.agent, "empty": true},
		{"host": f.agent, "vm": true, "empty": true, "repo": "acme/site"},
		{"vm": true, "empty": true, "like": like.ID},
		{"host": f.agent, "vm": true, "empty": true, "from": "github"},
	} {
		code, out := f.postLike(t, body)
		if code != http.StatusUnprocessableEntity || out["code"] != "empty_needs_vm" || out["error"] != "Only a reet microVM can start empty, with no project or repository." {
			t.Fatal(body, code, out)
		}
	}
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("the machines were asked %+v", sent)
	}
}

// emptyVM is a connected VM, vm-1, on studio with the temporary project of an empty VM in its home folder.
func emptyVM(t *testing.T) (*browseAPI, store.SyncAgent, store.FolderProject) {
	t.Helper()
	f := vmDestroyFixture(t, vmEndCaps())
	vm := f.addVM(t, f.agent, "vm-1")
	f.connect(t, vm.ID, cloneRemoveCaps())
	p, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: vm.ID, Dir: terminalproto.VMGuestHome, Temporary: true})
	if err != nil || !p.Temporary {
		t.Fatal(err, p)
	}
	f.vmAnswers(terminalproto.RepoCloneState{}, terminalproto.VMEndResult{})
	return f, vm, p
}

// Once its terminal is done an empty VM is destroyed: nothing is asked about a clone, and nothing comes back.
func TestTheSweepDestroysAnEmptyVMOnceItsTerminalIsDone(t *testing.T) {
	running, vm, _ := emptyVM(t)
	running.openSession(t, vm.ID, terminalproto.VMGuestHome, terminalproto.Running, "")
	running.srv.s.sweepTemporaryProjects(later())
	if sent := running.sentRequests(); len(sent) != 0 {
		t.Fatalf("asked while its terminal runs: %+v", sent)
	}
	f, vm, p := emptyVM(t)
	f.openSession(t, vm.ID, terminalproto.VMGuestHome, terminalproto.Exited, "")
	f.srv.s.sweepTemporaryProjects(later())
	if sent := f.vmEndsSent(); len(sent) != 1 || sent[0] != (terminalproto.VMEnd{Name: "vm-1"}) {
		t.Fatalf("the host was asked %+v", f.sentRequests())
	}
	if len(f.statusesSent()) != 0 {
		t.Fatal("an empty VM was asked about a clone")
	}
	if _, err := f.st.FolderProjectFor(f.uid, p.ID); err == nil {
		t.Fatal("the VM's project is still there")
	}
	if items := f.work(t); len(items) != 0 {
		t.Fatalf("the work waiting: %+v", items)
	}
	if rows := projectEvents(t, f.st, f.uid, "vm-destroy"); len(rows) != 1 || rows[0]["vm"] != "vm-1" || rows[0]["project"] != p.ID {
		t.Fatalf("the record of it: %v", rows)
	}
}
