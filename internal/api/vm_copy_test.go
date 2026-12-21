package api

import (
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// copying is a host whose template can take a copy of a folder and bring its work back.
func copying(caps *terminalproto.Capabilities) {
	caps.VMHost = &terminalproto.VMHost{MaxVMs: 2, CPUs: 2, MemoryMiB: 4096, DiskGiB: 20, Copy: true}
}

func TestAProjectFolderIsCopiedIntoANewVM(t *testing.T) {
	f := vmCloneFixture(t, vmCloneHost{caps: copying})
	like := f.savedLike(t, "")
	// The machine and the folder are the project's own, whatever is sent, and no repository is needed.
	code, out := f.postLike(t, map[string]any{"like": like.ID, "vm": true, "from": "folder", "host": "another-machine", "repo": ""})
	if code != http.StatusAccepted {
		t.Fatal(code, out)
	}
	out = f.waitClone(t, out["cloneId"].(string))
	if out["state"] != "done" {
		t.Fatal(out)
	}
	want := []terminalproto.Body{terminalproto.VMMake{Name: f.vmAsked(t), Copy: &terminalproto.VMCopy{Dir: like.Dir, Name: "site", NoRemote: true}}}
	if sent := f.sentRequests(); !reflect.DeepEqual(sent, want) {
		t.Fatalf("the machines were asked %+v", sent)
	}
	shown := out["project"].(map[string]any)
	if shown["copiedFrom"] != like.ID {
		t.Fatalf("the project as shown: %v", shown)
	}
	p, err := f.st.FolderProjectFor(f.uid, shown["id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	vms, _ := f.st.VMsOf(f.uid, f.agent)
	if len(vms) != 1 || p.Host != vms[0].ID || p.Dir != "/home/ubuntu/reet/repos/site" || p.CopiedFrom != like.ID || !p.Temporary || p.Origin != "" || !p.IsRepo || p.BaseBranch != "develop" {
		t.Fatalf("the VM's project: %+v", p)
	}
}

func TestACopyIsRefusedForATemplateThatCannot(t *testing.T) {
	for _, c := range []struct {
		name     string
		caps     func(*terminalproto.Capabilities)
		sentence string
	}{
		{"a template made before copies", func(caps *terminalproto.Capabilities) {
			caps.VMHost, caps.ProjectWork = &terminalproto.VMHost{MaxVMs: 2, CPUs: 2, MemoryMiB: 4096, DiskGiB: 20}, true
		}, "Run reet agent vm prepare on studio again to copy folders into VMs."},
		{"an older reet", nil, "Update reet on studio to copy folders into VMs."},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := vmCloneFixture(t, vmCloneHost{caps: c.caps})
			code, out := f.postLike(t, map[string]any{"like": f.savedLike(t, "acme/site").ID, "vm": true, "from": "folder"})
			if code != http.StatusConflict || out["code"] != "vm_copy_unsupported" || out["error"] != c.sentence {
				t.Fatal(code, out)
			}
			if sent := f.sentRequests(); len(sent) != 0 {
				t.Fatalf("the machines were asked %+v", sent)
			}
		})
	}
	t.Run("code from somewhere unknown", func(t *testing.T) {
		f := vmCloneFixture(t, vmCloneHost{caps: copying})
		code, out := f.postLike(t, map[string]any{"like": f.savedLike(t, "acme/site").ID, "vm": true, "from": "gitlab"})
		if code != http.StatusUnprocessableEntity || out["code"] != "from_unknown" || out["error"] != "Choose where a reet microVM gets its code: github or folder." || len(f.sentRequests()) != 0 {
			t.Fatal(code, out)
		}
	})
	t.Run("a copy of no saved project", func(t *testing.T) {
		f := vmCloneFixture(t, vmCloneHost{caps: copying})
		code, out := f.postLike(t, map[string]any{"host": f.agent, "vm": true, "from": "folder"})
		if code != http.StatusUnprocessableEntity || out["code"] != "copy_needs_project" || len(f.sentRequests()) != 0 {
			t.Fatal(code, out)
		}
	})
}

// copiedVM is a connected VM, vm-1, on a studio that copies, with the temporary project copied into it from the
// saved project site. end is what studio answers each time it is asked to end a VM.
func copiedVM(t *testing.T, end func(terminalproto.VMEnd) terminalproto.VMEndResult) (f *browseAPI, vm store.SyncAgent, like, p store.FolderProject) {
	t.Helper()
	return copiedVMOn(t, vmEndCaps(), end)
}

// copiedVMOn is copiedVM on a studio with caps, which copies as well.
func copiedVMOn(t *testing.T, caps terminalproto.Capabilities, end func(terminalproto.VMEnd) terminalproto.VMEndResult) (f *browseAPI, vm store.SyncAgent, like, p store.FolderProject) {
	t.Helper()
	copying(&caps)
	f = vmDestroyFixture(t, caps)
	like = f.savedLike(t, "")
	vm = f.addVM(t, f.agent, "vm-1")
	f.connect(t, vm.ID, cloneRemoveCaps())
	p, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: vm.ID, Dir: "/home/ubuntu/reet/repos/site", IsRepo: true, BaseBranch: "develop", CopiedFrom: like.ID, Temporary: true})
	if err != nil {
		t.Fatal(err)
	}
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		if op, ok := body.(terminalproto.VMEnd); ok {
			return end(op)
		}
		return nil
	})
	return f, vm, like, p
}

// idleTwice is two looks five minutes apart with nothing using the VM: the first only starts the wait.
func (f *browseAPI) idleTwice(t *testing.T) {
	t.Helper()
	f.srv.s.sweepTemporaryProjects(later())
	if sent := f.vmEndsSent(); len(sent) != 0 {
		t.Fatalf("asked at the first look: %+v", sent)
	}
	f.srv.s.sweepTemporaryProjects(later().Add(time5))
}

func (f *browseAPI) work(t *testing.T) []store.WorkItem {
	t.Helper()
	items, err := f.st.ProjectWorkFor(f.uid)
	if err != nil {
		t.Fatal(err)
	}
	return items
}

func bringing(like store.FolderProject) terminalproto.VMEnd {
	return terminalproto.VMEnd{Name: "vm-1", Bring: &terminalproto.VMBring{Dir: like.Dir}}
}

func TestTheSweepBringsACopiedVMsWorkBack(t *testing.T) {
	f, vm, like, p := copiedVM(t, func(terminalproto.VMEnd) terminalproto.VMEndResult {
		return terminalproto.VMEndResult{Work: &terminalproto.VMWork{Branch: "reet/vm-vm-1", Files: 2, Names: []string{"README.md", "main.go"}}}
	})
	f.idleTwice(t)
	if sent := f.vmEndsSent(); len(sent) != 1 || !reflect.DeepEqual(sent[0], bringing(like)) {
		t.Fatalf("the host was asked %+v", f.sentRequests())
	}
	items := f.work(t)
	want := store.WorkItem{ID: f.agent + "/vm-1", ProjectID: like.ID, Host: f.agent, Dir: like.Dir, VM: "vm-1", Branch: "reet/vm-vm-1", Files: 2, Names: []string{"README.md", "main.go"}}
	if len(items) == 1 {
		want.CreatedAt = items[0].CreatedAt
	}
	if len(items) != 1 || !reflect.DeepEqual(items[0], want) {
		t.Fatalf("the work waiting: %+v", items)
	}
	if got := f.enrolled(t); len(got) != 1 || got[0] != "studio" {
		t.Fatalf("still enrolled: %v (the VM was %s)", got, vm.Host)
	}
	if _, err := f.st.FolderProjectFor(f.uid, p.ID); err == nil {
		t.Fatal("the VM's project is still there")
	}
	rows := projectEvents(t, f.st, f.uid, "vm-bring")
	if len(rows) != 1 || rows[0]["vm"] != "vm-1" || rows[0]["host"] != "studio" || rows[0]["branch"] != "reet/vm-vm-1" || rows[0]["files"] != float64(2) {
		t.Fatalf("the record of it: %v", rows)
	}
}

func TestTheSweepDestroysACopiedVMWithNoChangesAndAddsNothing(t *testing.T) {
	f, _, like, _ := copiedVM(t, func(terminalproto.VMEnd) terminalproto.VMEndResult {
		return terminalproto.VMEndResult{Work: &terminalproto.VMWork{}}
	})
	f.idleTwice(t)
	if sent := f.vmEndsSent(); len(sent) != 1 || !reflect.DeepEqual(sent[0], bringing(like)) {
		t.Fatalf("the host was asked %+v", f.sentRequests())
	}
	if items := f.work(t); len(items) != 0 {
		t.Fatalf("the work waiting: %+v", items)
	}
	if got := f.enrolled(t); len(got) != 1 {
		t.Fatalf("still enrolled: %v", got)
	}
}

func TestABringThatFailsKeepsTheVMAndSaysWhy(t *testing.T) {
	const why = "Nothing came back from reet microVM vm-1 to /home/u/site, as the work could not be read. The VM is kept: start it again on Machines."
	f, vm, like, _ := copiedVM(t, func(terminalproto.VMEnd) terminalproto.VMEndResult {
		return terminalproto.VMEndResult{Reason: terminalproto.VMMakeFailed, Detail: why}
	})
	f.idleTwice(t)
	if sent := f.vmEndsSent(); len(sent) != 1 || !reflect.DeepEqual(sent[0], bringing(like)) {
		t.Fatalf("the host was asked %+v", f.sentRequests())
	}
	if got := f.vmRecord(t, vm.ID); got.KeptAt == 0 || got.KeptBecause != why || got.GoneAt != 0 {
		t.Fatalf("the VM's record: %+v", got)
	}
	if items := f.work(t); len(items) != 1 || items[0].Failure != why || items[0].Branch != "" || items[0].ProjectID != like.ID {
		t.Fatalf("the work waiting: %+v", items)
	}
	// Kept, it is left alone until someone starts it again.
	f.peers[vm.ID].Close()
	f.srv.s.sweepTemporaryProjects(later().Add(2 * time5))
	f.srv.s.sweepTemporaryProjects(later().Add(3 * time5))
	if sent := f.vmEndsSent(); len(sent) != 1 {
		t.Fatalf("a kept VM was asked again: %+v", sent)
	}
}

// Ruling 1: the work landed but the VM stayed. The work is recorded at once, and the VM is then destroyed plainly:
// nothing in it is lost.
func TestABringThatLandedButLeftTheVMRecordsTheWorkThenDestroysIt(t *testing.T) {
	f, _, like, _ := copiedVM(t, func(op terminalproto.VMEnd) terminalproto.VMEndResult {
		if op.Bring != nil {
			return terminalproto.VMEndResult{Reason: terminalproto.VMMakeFailed, Detail: "The work of reet microVM vm-1 came back as " + op.Bring.Dir + ".reet-vm-vm-1.patch, and the VM could not be removed: it is busy"}
		}
		return terminalproto.VMEndResult{}
	})
	f.idleTwice(t)
	if sent := f.vmEndsSent(); len(sent) != 2 || !reflect.DeepEqual(sent[0], bringing(like)) || !reflect.DeepEqual(sent[1], terminalproto.VMEnd{Name: "vm-1"}) {
		t.Fatalf("the host was asked %+v", f.sentRequests())
	}
	if items := f.work(t); len(items) != 1 || items[0].Patch != like.Dir+".reet-vm-vm-1.patch" || items[0].Failure != "" {
		t.Fatalf("the work waiting: %+v", items)
	}
	if got := f.enrolled(t); len(got) != 1 {
		t.Fatalf("still enrolled: %v", got)
	}
}

// Ruling 2: a host that cannot bring work back now, or that runs out of time, keeps the VM as it is and is asked again
// later. A copied VM is never destroyed with its work still in it. Ruling 4: a timed-out bring may have landed and
// destroyed the VM, so it is not recorded as kept either.
func TestABringThatCannotBeAskedOrTimesOutIsAskedAgainLater(t *testing.T) {
	for _, c := range []struct {
		name string
		caps func(*terminalproto.Capabilities)
		end  terminalproto.VMEndResult
		sent int
		says string
	}{
		{"VMs off", func(caps *terminalproto.Capabilities) { caps.VMHost = nil }, terminalproto.VMEndResult{}, 0,
			"studio cannot bring vm-1's work back now: VMs or terminal access are off there. reet asks again once they are on."},
		{"denied", copying, terminalproto.VMEndResult{Reason: terminalproto.VMMakeDenied}, 1,
			"studio cannot bring vm-1's work back now: VMs or terminal access are off there. reet asks again once they are on."},
		{"timed out", copying, terminalproto.VMEndResult{Reason: terminalproto.VMMakeTimedOut}, 1,
			"reet could not hear whether vm-1's work came back. It asks studio again later."},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, vm, _, p := copiedVM(t, func(terminalproto.VMEnd) terminalproto.VMEndResult { return c.end })
			caps := vmEndCaps()
			c.caps(&caps)
			f.connect(t, f.agent, caps)
			f.idleTwice(t)
			if sent := f.vmEndsSent(); len(sent) != c.sent || len(sent) == 1 && sent[0].Bring == nil {
				t.Fatalf("the host was asked %+v", f.sentRequests())
			}
			if got := f.vmRecord(t, vm.ID); got.KeptAt != 0 || got.GoneAt != 0 || got.ID == "" {
				t.Fatalf("the VM's record: %+v", got)
			}
			got, err := f.st.FolderProjectFor(f.uid, p.ID)
			if err != nil || got.KeptBecause != c.says {
				t.Fatalf("the project says %q, %v", got.KeptBecause, err)
			}
			if items := f.work(t); len(items) != 0 {
				t.Fatalf("the work waiting: %+v", items)
			}
			f.srv.s.sweepTemporaryProjects(later().Add(2 * time5))
			if sent := f.vmEndsSent(); len(sent) != 2*c.sent || len(sent) == 2 && sent[1].Bring == nil {
				t.Fatalf("not asked again with a bring: %+v", sent)
			}
		})
	}
}

// Ruling 3: a host with no such VM any more (a bring that timed out may have landed and destroyed it). The VM is gone,
// and the item says where its work would be.
func TestABringOfAVMTheHostNoLongerHasSaysWhereToLook(t *testing.T) {
	f, _, like, _ := copiedVM(t, func(terminalproto.VMEnd) terminalproto.VMEndResult {
		return terminalproto.VMEndResult{Reason: terminalproto.VMMakeFailed, Detail: "This machine has no VM called vm-1, so no work came back from it."}
	})
	f.idleTwice(t)
	want := "reet lost track of vm-1's answer, so it cannot say whether its work came back. Look for the branch reet/vm-vm-1 or reet-vm-vm-1 in " +
		like.Dir + ", or for " + like.Dir + ".reet-vm-vm-1.patch beside it."
	if items := f.work(t); len(items) != 1 || items[0].Failure != want {
		t.Fatalf("the work waiting: %+v", items)
	}
	if got := f.enrolled(t); len(got) != 1 {
		t.Fatalf("still enrolled: %v", got)
	}
}

// A copy whose project is gone, or now on another machine, has nowhere to bring its work: the VM is shut down with its
// disk, and the item says why.
func TestACopiedVMWhoseProjectIsGoneIsKept(t *testing.T) {
	for _, c := range []struct {
		name, why string
		change    func(f *browseAPI, like store.FolderProject) error
	}{
		{"removed", "The project vm-1 was copied from is gone.", func(f *browseAPI, like store.FolderProject) error {
			return f.st.DeleteFolderProjectFor(f.uid, like.ID, 0)
		}},
		{"moved to another machine", "The project vm-1 was copied from is on another machine now.", func(f *browseAPI, like store.FolderProject) error {
			like.Host = "elsewhere"
			_, err := f.st.UpdateFolderProjectFor(f.uid, like, 0)
			return err
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, vm, like, _ := copiedVM(t, func(terminalproto.VMEnd) terminalproto.VMEndResult { return terminalproto.VMEndResult{} })
			if err := c.change(f, like); err != nil {
				t.Fatal(err)
			}
			f.idleTwice(t)
			if sent := f.vmEndsSent(); len(sent) != 1 || sent[0] != (terminalproto.VMEnd{Name: "vm-1", Keep: true}) {
				t.Fatalf("the host was asked %+v", f.sentRequests())
			}
			if got := f.vmRecord(t, vm.ID); got.KeptAt == 0 || got.KeptBecause != c.why {
				t.Fatalf("the VM's record: %+v", got)
			}
			if items := f.work(t); len(items) != 1 || items[0].Failure != c.why {
				t.Fatalf("the work waiting: %+v", items)
			}
		})
	}
}

func TestACopiedProjectStartsWithoutAWorktree(t *testing.T) {
	f, vm, _, p := copiedVM(t, func(terminalproto.VMEnd) terminalproto.VMEndResult { return terminalproto.VMEndResult{} })
	c := terminalproto.Create{Tool: "claude", Dir: p.Dir}
	if f.srv.s.isolateWorktree(f.uid, vm.ID, terminalbroker.ID(), &c) || c.Worktree != "" {
		t.Fatalf("a copied project started in a worktree: %+v", c)
	}
}

// A VM that holds a copy is ended by bringing its work back, so Destroy on Machines refuses it while its session
// runs, and asks the host nothing.
func TestDestroyRefusesACopiedVMWhileItsSessionRuns(t *testing.T) {
	f, vm, like, p := copiedVM(t, func(terminalproto.VMEnd) terminalproto.VMEndResult { return terminalproto.VMEndResult{} })
	f.openSession(t, vm.ID, p.Dir, terminalproto.Running, "")
	code, out := f.destroy(t, vm.ID)
	if code != http.StatusConflict || out["error"] != "End its session first: reet brings the work back to "+like.Dir+", then removes the VM." {
		t.Fatal(code, out)
	}
	if sent := f.vmEndsSent(); len(sent) != 0 {
		t.Fatalf("the host was asked %+v", sent)
	}
	if got := f.vmRecord(t, vm.ID); got.GoneAt != 0 {
		t.Fatalf("the VM's record: %+v", got)
	}
}

// Destroy works as before for a copy whose work already landed (its host could not remove it), and for one whose
// project is gone, as there is nowhere to bring that work.
func TestDestroyEndsACopiedVMWithNowhereLeftToBringItsWork(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(f *browseAPI, vm store.SyncAgent, like store.FolderProject) error
	}{
		{"its work landed", func(f *browseAPI, vm store.SyncAgent, like store.FolderProject) error {
			if err := f.st.MarkVMKept(f.uid, vm.ID, "studio could not destroy it", 0, time.Now().UnixMilli()); err != nil {
				return err
			}
			return f.st.PutProjectWorkFor(f.uid, store.WorkItem{ProjectID: like.ID, Host: f.agent, Dir: like.Dir, VM: "vm-1", Branch: "reet/vm-vm-1", Files: 1})
		}},
		{"its project is gone", func(f *browseAPI, _ store.SyncAgent, like store.FolderProject) error {
			return f.st.DeleteFolderProjectFor(f.uid, like.ID, 0)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, vm, like, _ := copiedVM(t, func(terminalproto.VMEnd) terminalproto.VMEndResult { return terminalproto.VMEndResult{} })
			if err := c.change(f, vm, like); err != nil {
				t.Fatal(err)
			}
			if code, out := f.destroy(t, vm.ID); code != http.StatusOK {
				t.Fatal(code, out)
			}
			if sent := f.vmEndsSent(); len(sent) != 1 || sent[0] != (terminalproto.VMEnd{Name: "vm-1"}) {
				t.Fatalf("the host was asked %+v", sent)
			}
		})
	}
}

// Remove from reet on a copy would leave its VM with no project, so no sweep would ever bring its work back. Once the
// VM is gone, the copy is removed as any project is.
func TestRemovingACopiedProjectWaitsForItsVM(t *testing.T) {
	f, vm, like, p := copiedVM(t, func(terminalproto.VMEnd) terminalproto.VMEndResult { return terminalproto.VMEndResult{} })
	f.openSession(t, vm.ID, p.Dir, terminalproto.Running, "")
	code, out := f.remove(t, f.cookie, p.ID, "", "")
	if code != http.StatusConflict || out["code"] != "copy_vm_running" ||
		out["error"] != p.Name+" still has its reet microVM. End its session first, so reet brings the work back to "+like.Dir+"." {
		t.Fatal(code, out)
	}
	if _, err := f.st.FolderProjectFor(f.uid, p.ID); err != nil {
		t.Fatal("the copy was removed:", err)
	}
	// Its VM's record going takes the copy with it, so a copy left on a VM that is gone is made by hand.
	if err := f.st.MarkVMGone(f.uid, vm.ID); err != nil {
		t.Fatal(err)
	}
	p, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: vm.ID, Dir: p.Dir, IsRepo: true, CopiedFrom: like.ID, Temporary: true})
	if err != nil {
		t.Fatal(err)
	}
	if code, out := f.remove(t, f.cookie, p.ID, "", ""); code != http.StatusOK {
		t.Fatal(code, out)
	}
	if _, err := f.st.FolderProjectFor(f.uid, p.ID); err == nil {
		t.Fatal("the copy is still there")
	}
}

// Ruling 1 with a branch: the work is recorded as the branch it landed as.
// Either form a host lands a branch as counts: reet-vm-NAME is where a branch called reet blocked reet/vm-NAME.
func TestABringThatLandedAsABranchButLeftTheVMRecordsTheBranch(t *testing.T) {
	for _, branch := range []string{"reet/vm-vm-1", "reet-vm-vm-1"} {
		f, _, _, _ := copiedVM(t, func(op terminalproto.VMEnd) terminalproto.VMEndResult {
			if op.Bring != nil {
				return terminalproto.VMEndResult{Reason: terminalproto.VMMakeFailed, Detail: "The work of reet microVM vm-1 came back as " + branch + ", and the VM could not be removed: it is busy"}
			}
			return terminalproto.VMEndResult{}
		})
		f.idleTwice(t)
		if items := f.work(t); len(items) != 1 || items[0].Branch != branch || items[0].Patch != "" || items[0].Failure != "" {
			t.Fatalf("%s: the work waiting: %+v", branch, items)
		}
		if got := f.enrolled(t); len(got) != 1 {
			t.Fatalf("%s: still enrolled: %v", branch, got)
		}
	}
}

// Ruling 1 when the plain destroy fails too: the work is recorded, and the VM is called kept with why. As its work
// has landed, Destroy on Machines may end it.
func TestABringThatLandedButCannotDestroyTheVMKeepsItAndSaysSo(t *testing.T) {
	f, vm, like, p := copiedVM(t, func(op terminalproto.VMEnd) terminalproto.VMEndResult {
		if op.Bring != nil {
			return terminalproto.VMEndResult{Reason: terminalproto.VMMakeFailed, Detail: "The work of reet microVM vm-1 came back as " + op.Bring.Dir + ".reet-vm-vm-1.patch, and the VM could not be removed: it is busy"}
		}
		return terminalproto.VMEndResult{Reason: terminalproto.VMMakeFailed, Detail: "Its disk is in use."}
	})
	f.idleTwice(t)
	const because = "reet brought vm-1's work back but could not destroy vm-1 by itself: studio could not destroy vm-1. Its disk is in use. You can destroy it on Machines."
	if got := f.vmRecord(t, vm.ID); got.KeptAt == 0 || got.KeptBecause != because || got.GoneAt != 0 {
		t.Fatalf("the VM's record: %+v", got)
	}
	if got, err := f.st.FolderProjectFor(f.uid, p.ID); err != nil || got.KeptBecause != because {
		t.Fatalf("the project says %q, %v", got.KeptBecause, err)
	}
	if items := f.work(t); len(items) != 1 || items[0].Patch != like.Dir+".reet-vm-vm-1.patch" || items[0].Failure != "" {
		t.Fatalf("the work waiting: %+v", items)
	}
	f.answering(func(terminalproto.Body) terminalproto.Body { return terminalproto.VMEndResult{} })
	if code, out := f.destroy(t, vm.ID); code != http.StatusOK {
		t.Fatal(code, out)
	}
}

// Ruling 1 counts only the branch reet/vm-NAME or the patch beside the folder: a sentence naming anywhere else is a
// failure, and the VM is kept with nothing recorded as landed.
func TestABringThatSaysItLandedSomewhereElseKeepsTheVM(t *testing.T) {
	const why = "The work of reet microVM vm-1 came back as /tmp/elsewhere.patch, and the VM could not be removed: it is busy"
	f, vm, _, _ := copiedVM(t, func(terminalproto.VMEnd) terminalproto.VMEndResult {
		return terminalproto.VMEndResult{Reason: terminalproto.VMMakeFailed, Detail: why}
	})
	f.idleTwice(t)
	if sent := f.vmEndsSent(); len(sent) != 1 {
		t.Fatalf("the host was asked %+v", sent)
	}
	if got := f.vmRecord(t, vm.ID); got.KeptAt == 0 || got.KeptBecause != why {
		t.Fatalf("the VM's record: %+v", got)
	}
	if items := f.work(t); len(items) != 1 || items[0].Failure != why || items[0].Patch != "" || items[0].Branch != "" {
		t.Fatalf("the work waiting: %+v", items)
	}
}

// Ruling 3 never hides work already recorded: when the VM's record could not be marked gone after its work landed,
// the next bring finds no VM, and the item still says where the work is.
func TestALostTrackBringKeepsTheWorkAlreadyRecorded(t *testing.T) {
	f, _, like, _ := copiedVM(t, func(terminalproto.VMEnd) terminalproto.VMEndResult {
		return terminalproto.VMEndResult{Reason: terminalproto.VMMakeFailed, Detail: "This machine has no VM called vm-1, so no work came back from it."}
	})
	landed := store.WorkItem{ProjectID: like.ID, Host: f.agent, Dir: like.Dir, VM: "vm-1", Branch: "reet/vm-vm-1", Files: 3, Names: []string{"a", "b", "c"}}
	if err := f.st.PutProjectWorkFor(f.uid, landed); err != nil {
		t.Fatal(err)
	}
	f.idleTwice(t)
	if items := f.work(t); len(items) != 1 || items[0].Branch != "reet/vm-vm-1" || items[0].Files != 3 || items[0].Failure != "" {
		t.Fatalf("the work waiting: %+v", items)
	}
	if got := f.enrolled(t); len(got) != 1 {
		t.Fatalf("still enrolled: %v", got)
	}
}

// A copy whose bring failed is kept with its disk, and nothing would bring it again. Destroy and Remove from reet try
// the bring once themselves: when the work comes back they go ahead, and otherwise they refuse with the bring's reason.
// Work that has not come back is never destroyed.
func TestEndingAKeptCopyByHandBringsItsWorkBackFirst(t *testing.T) {
	const why = "Nothing came back from reet microVM vm-1 to /home/u/site, as the work could not be read. The VM is kept: start it again on Machines."
	for _, c := range []struct {
		name  string
		end   func(f *browseAPI, vm store.SyncAgent, p store.FolderProject) (int, map[string]any)
		again bool // the second bring works
	}{
		{"Destroy, the bring works", func(f *browseAPI, vm store.SyncAgent, _ store.FolderProject) (int, map[string]any) {
			return f.destroy(t, vm.ID)
		}, true},
		{"Destroy, the bring fails again", func(f *browseAPI, vm store.SyncAgent, _ store.FolderProject) (int, map[string]any) {
			return f.destroy(t, vm.ID)
		}, false},
		{"Remove, the bring works", func(f *browseAPI, _ store.SyncAgent, p store.FolderProject) (int, map[string]any) {
			return f.remove(t, f.cookie, p.ID, "", "")
		}, true},
		{"Remove, the bring fails again", func(f *browseAPI, _ store.SyncAgent, p store.FolderProject) (int, map[string]any) {
			return f.remove(t, f.cookie, p.ID, "", "")
		}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			var works atomic.Bool
			f, vm, like, p := copiedVM(t, func(op terminalproto.VMEnd) terminalproto.VMEndResult {
				if works.Load() {
					return terminalproto.VMEndResult{Work: &terminalproto.VMWork{Branch: "reet/vm-vm-1", Files: 1, Names: []string{"README.md"}}}
				}
				return terminalproto.VMEndResult{Reason: terminalproto.VMMakeFailed, Detail: why}
			})
			f.idleTwice(t)
			if got := f.vmRecord(t, vm.ID); got.KeptAt == 0 {
				t.Fatalf("the VM's record: %+v", got)
			}
			works.Store(c.again)
			code, out := c.end(f, vm, p)
			sent := f.vmEndsSent()
			if len(sent) != 2 || sent[1].Bring == nil {
				t.Fatalf("the host was asked %+v", sent)
			}
			_, projectErr := f.st.FolderProjectFor(f.uid, p.ID)
			if c.again {
				if code != http.StatusOK || f.vmRecord(t, vm.ID).ID != "" || projectErr == nil {
					t.Fatal(code, out, projectErr)
				}
				if items := f.work(t); len(items) != 1 || items[0].Branch != "reet/vm-vm-1" {
					t.Fatalf("the work waiting: %+v", items)
				}
				return
			}
			want := "reet could not bring the work back to " + like.Dir + ": Nothing came back from reet microVM vm-1 to /home/u/site, as the work could not be read. Fix that, then try again."
			if code != http.StatusConflict || out["error"] != want || f.vmRecord(t, vm.ID).GoneAt != 0 || projectErr != nil {
				t.Fatal(code, out, projectErr)
			}
			if out["code"] != "copy_bring_failed" || out["folder"] != like.Dir {
				t.Fatalf("code %v", out["code"])
			}
		})
	}
}

// A VM whose project was cloned from GitHub, not copied, is destroyed and removed as before.
func TestAClonedVMProjectIsDestroyedAndRemovedAsBefore(t *testing.T) {
	setup := func(t *testing.T) (*browseAPI, store.SyncAgent, store.FolderProject) {
		f := vmDestroyFixture(t, vmEndCaps())
		vm := f.addVM(t, f.agent, "vm-1")
		f.connect(t, vm.ID, cloneRemoveCaps())
		p, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: vm.ID, Dir: "/home/ubuntu/reet/repos/acme/site", IsRepo: true, BaseBranch: "main", Origin: "acme/site", Cloned: true, Temporary: true})
		if err != nil {
			t.Fatal(err)
		}
		f.answering(func(body terminalproto.Body) terminalproto.Body {
			if _, ok := body.(terminalproto.VMEnd); ok {
				return terminalproto.VMEndResult{}
			}
			return nil
		})
		return f, vm, p
	}
	t.Run("Destroy", func(t *testing.T) {
		f, vm, _ := setup(t)
		if code, out := f.destroy(t, vm.ID); code != http.StatusOK {
			t.Fatal(code, out)
		}
		if sent := f.vmEndsSent(); len(sent) != 1 || sent[0] != (terminalproto.VMEnd{Name: "vm-1"}) {
			t.Fatalf("the host was asked %+v", sent)
		}
	})
	t.Run("Remove", func(t *testing.T) {
		f, _, p := setup(t)
		if code, out := f.remove(t, f.cookie, p.ID, "", ""); code != http.StatusOK {
			t.Fatal(code, out)
		}
		if _, err := f.st.FolderProjectFor(f.uid, p.ID); err == nil {
			t.Fatal("the project is still there")
		}
		if sent := f.vmEndsSent(); len(sent) != 0 {
			t.Fatalf("the host was asked %+v", sent)
		}
	})
}

// Ruling 1 under a symlinked folder: the host lands the patch beside the folder as it resolved it, which is not the
// saved path, and that patch is recorded.
func TestABringBesideASymlinkedFolderRecordsThePatch(t *testing.T) {
	real := filepath.Join(t.TempDir(), "site")
	link := filepath.Join(t.TempDir(), "site")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	f, _, like, _ := copiedVM(t, func(op terminalproto.VMEnd) terminalproto.VMEndResult {
		if op.Bring == nil {
			return terminalproto.VMEndResult{}
		}
		resolved, err := filepath.EvalSymlinks(op.Bring.Dir)
		if err != nil {
			return terminalproto.VMEndResult{Reason: terminalproto.VMMakeFailed, Detail: err.Error()}
		}
		return terminalproto.VMEndResult{Reason: terminalproto.VMMakeFailed, Detail: "The work of reet microVM vm-1 came back as " + resolved + ".reet-vm-vm-1.patch, and the VM could not be removed: it is busy"}
	})
	like.Dir = link
	if _, err := f.st.UpdateFolderProjectFor(f.uid, like, 0); err != nil {
		t.Fatal(err)
	}
	f.idleTwice(t)
	resolved, _ := filepath.EvalSymlinks(link)
	if items := f.work(t); len(items) != 1 || items[0].Patch != resolved+".reet-vm-vm-1.patch" || items[0].Failure != "" || resolved == link {
		t.Fatalf("the work waiting: %+v (resolved %s)", items, resolved)
	}
	if got := f.enrolled(t); len(got) != 1 {
		t.Fatalf("still enrolled: %v", got)
	}
}
