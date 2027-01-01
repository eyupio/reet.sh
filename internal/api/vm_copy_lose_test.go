package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const workUnreadable = "Nothing came back from reet microVM vm-1 to /home/u/site, as the work could not be read. The VM is kept: start it again on Machines."

// destroyLosingWork is Destroy with the person's explicit choice to lose the work that never came back.
func (f *browseAPI) destroyLosingWork(t *testing.T, id string) (int, map[string]any) {
	t.Helper()
	r := httptest.NewRequest("PATCH", "/api/v2/sync/agents", strings.NewReader(`{"id":"`+id+`","action":"destroy","discard_work":true}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://reet.example")
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: f.cookie})
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	out := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

// failingBring is a host whose every bring fails as the work could not be read, and which destroys a VM plainly.
func failingBring(op terminalproto.VMEnd) terminalproto.VMEndResult {
	if op.Bring == nil {
		return terminalproto.VMEndResult{}
	}
	return terminalproto.VMEndResult{Reason: terminalproto.VMMakeFailed, Detail: workUnreadable}
}

// A bring that was tried and failed is said with its own code and the folder, so the web can offer to lose the work.
func TestABringByHandThatFailsSaysSoWithTheFolder(t *testing.T) {
	for _, end := range []string{"Destroy", "Remove"} {
		t.Run(end, func(t *testing.T) {
			f, vm, like, p := copiedVM(t, failingBring)
			var code int
			var out map[string]any
			if end == "Destroy" {
				code, out = f.destroy(t, vm.ID)
			} else {
				code, out = f.remove(t, f.cookie, p.ID, "", "")
			}
			if code != http.StatusConflict || out["code"] != "copy_bring_failed" || out["folder"] != like.Dir {
				t.Fatal(code, out)
			}
		})
	}
}

// Before a bring was tried, and while a session runs, nothing is lost whatever the browser asks.
func TestLosingACopiedVMsWorkIsRefusedUntilABringFailed(t *testing.T) {
	for _, end := range []string{"Destroy", "Remove"} {
		t.Run(end+", no bring tried", func(t *testing.T) {
			f, vm, like, p := copiedVM(t, failingBring)
			code, out := f.losing(t, end, vm, p)
			want := "reet has not tried to bring vm-1's work back to " + like.Dir + " yet, so it will not lose it. Try again without losing the work: reet brings it back first."
			if code != http.StatusConflict || out["error"] != want {
				t.Fatal(code, out)
			}
			f.stillThere(t, vm, p)
		})
		t.Run(end+", a session runs", func(t *testing.T) {
			f, vm, _, p := copiedVM(t, failingBring)
			f.idleTwice(t)
			f.openSession(t, vm.ID, p.Dir, terminalproto.Running, "")
			before := len(f.vmEndsSent())
			code, out := f.losing(t, end, vm, p)
			if code != http.StatusConflict || !strings.Contains(out["error"].(string), "End its session first") {
				t.Fatal(code, out)
			}
			if len(f.vmEndsSent()) != before {
				t.Fatalf("the host was asked %+v", f.vmEndsSent())
			}
			f.stillThere(t, vm, p)
		})
	}
}

// After a bring failed, the person may choose to lose the work: the VM is destroyed plainly, with no bring, and what
// was lost is recorded.
func TestLosingACopiedVMsWorkAfterAFailedBring(t *testing.T) {
	for _, end := range []string{"Destroy", "Remove"} {
		t.Run(end, func(t *testing.T) {
			f, vm, like, p := copiedVM(t, failingBring)
			f.idleTwice(t)
			code, out := f.losing(t, end, vm, p)
			if code != http.StatusOK {
				t.Fatal(code, out)
			}
			if sent := f.vmEndsSent(); len(sent) != 2 || sent[1] != (terminalproto.VMEnd{Name: "vm-1"}) {
				t.Fatalf("the host was asked %+v", sent)
			}
			if got := f.vmRecord(t, vm.ID); got.ID != "" && got.GoneAt == 0 {
				t.Fatalf("the VM's record: %+v", got)
			}
			if _, err := f.st.FolderProjectFor(f.uid, p.ID); err == nil {
				t.Fatal("the copy is still there")
			}
			if items := f.work(t); len(items) != 0 {
				t.Fatalf("the work waiting still says the VM is kept: %+v", items)
			}
			action := map[string]string{"Destroy": "vm-destroy", "Remove": "project-remove"}[end]
			if rows := projectEvents(t, f.st, f.uid, action); len(rows) != 1 || rows[0]["lostWork"] != like.Dir {
				t.Fatalf("recorded %+v", rows)
			}
		})
	}
}

func (f *browseAPI) losing(t *testing.T, end string, vm store.SyncAgent, p store.FolderProject) (int, map[string]any) {
	t.Helper()
	if end == "Destroy" {
		return f.destroyLosingWork(t, vm.ID)
	}
	return f.remove(t, f.cookie, p.ID, `{"discard_work":true}`, "")
}

func (f *browseAPI) stillThere(t *testing.T, vm store.SyncAgent, p store.FolderProject) {
	t.Helper()
	for _, sent := range f.vmEndsSent() {
		if sent.Bring == nil {
			t.Fatalf("the VM was destroyed: %+v", f.vmEndsSent())
		}
	}
	if got := f.vmRecord(t, vm.ID); got.GoneAt != 0 {
		t.Fatalf("the VM's record: %+v", got)
	}
	if _, err := f.st.FolderProjectFor(f.uid, p.ID); err != nil {
		t.Fatal("the copy was removed:", err)
	}
}

// patchProject asks, as the signed-in browser does, for a change to a saved project.
func (f *browseAPI) patchProject(t *testing.T, id string, body map[string]any) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	r := httptest.NewRequest("PATCH", "/api/v2/folder-projects/"+id, strings.NewReader(string(raw)))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://reet.example")
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: f.cookie})
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	out := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

// The project a running copy was made from is where its work comes back to: it is neither removed nor moved until
// the work has come back. Anything else about it may change.
func TestAProjectWithACopyAwayIsNeitherRemovedNorMoved(t *testing.T) {
	f, vm, like, _ := copiedVM(t, func(terminalproto.VMEnd) terminalproto.VMEndResult { return terminalproto.VMEndResult{} })
	desk := f.addMachine(t, "desk", cloneRemoveCaps())
	want := like.Name + " has a copy in a reet microVM. End its session first, so reet brings the work back here."
	refused := func(what string, code int, out map[string]any) {
		t.Helper()
		if code != http.StatusConflict || out["code"] != "project_has_copy" || out["error"] != want {
			t.Fatal(what, code, out)
		}
	}
	code, out := f.remove(t, f.cookie, like.ID, "", "")
	refused("remove", code, out)
	code, out = f.patchProject(t, like.ID, map[string]any{"host": desk, "dir": "/home/tester/site"})
	refused("move to another machine", code, out)
	code, out = f.patchProject(t, like.ID, map[string]any{"dir": browseTestHome + "/elsewhere"})
	refused("move to another folder", code, out)
	if saved, err := f.st.FolderProjectFor(f.uid, like.ID); err != nil || saved.Host != like.Host || saved.Dir != like.Dir {
		t.Fatal("the project changed", saved, err)
	}
	if code, out := f.patchProject(t, like.ID, map[string]any{"name": "Site"}); code != http.StatusOK {
		t.Fatal("rename", code, out)
	}
	// Once the work has come back, the project is the person's to remove. A VM it came from that is still there is kept.
	if err := f.st.MarkVMKept(f.uid, vm.ID, "studio could not destroy it", 0, time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if err := f.st.PutProjectWorkFor(f.uid, store.WorkItem{ProjectID: like.ID, Host: f.agent, Dir: like.Dir, VM: "vm-1", Branch: "reet/vm-vm-1", Files: 1}); err != nil {
		t.Fatal(err)
	}
	if code, out := f.remove(t, f.cookie, like.ID, "", ""); code != http.StatusOK {
		t.Fatal("remove after the work came back", code, out)
	}
}

// keptAfterAFailedBring is a copied VM, vm-1, that a bring failed to bring the work of back, so it is kept; its host
// can start it again, and answers a bring by hand with bring.
func keptAfterAFailedBring(t *testing.T, bring terminalproto.VMEndResult) (*browseAPI, store.SyncAgent, store.FolderProject) {
	t.Helper()
	f, vm, _, p := copiedVMOn(t, vmAgainCaps(), failingBring)
	f.idleTwice(t)
	if f.vmRecord(t, vm.ID).KeptAt == 0 || len(f.work(t)) != 1 {
		t.Fatalf("the bring did not fail: %+v, %+v", f.vmRecord(t, vm.ID), f.work(t))
	}
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		if _, ok := body.(terminalproto.VMMake); ok {
			return terminalproto.VMMakeResult{}
		}
		return bring
	})
	return f, vm, p
}

// startedAgain are the ways a kept VM is started again: by the person on Machines, by a session asked for on it, and
// by the sweep finding it running.
var startedAgain = map[string]func(t *testing.T, f *browseAPI, vm store.SyncAgent){
	"on Machines": func(t *testing.T, f *browseAPI, vm store.SyncAgent) {
		if code, out := f.control(t, vm.ID, "start"); code != http.StatusOK {
			t.Fatal(code, out)
		}
	},
	"for a session": func(t *testing.T, f *browseAPI, vm store.SyncAgent) {
		if _, sentence := f.srv.s.wakeKeptVM(t.Context(), f.uid, vm.ID); sentence != "" {
			t.Fatal(sentence)
		}
	},
	"found running": func(t *testing.T, f *browseAPI, vm store.SyncAgent) {
		f.srv.s.sweepTemporaryProjects(later().Add(2 * time5))
	},
}

// A VM started again is not the VM a bring failed for: its work may be lost only once a bring of it fails again.
func TestLosingACopiedVMsWorkIsRefusedOnceItIsStartedAgain(t *testing.T) {
	for how, start := range startedAgain {
		for _, end := range []string{"Destroy", "Remove"} {
			t.Run(how+", "+end, func(t *testing.T) {
				f, vm, p := keptAfterAFailedBring(t, terminalproto.VMEndResult{})
				start(t, f, vm)
				if got := f.vmRecord(t, vm.ID); got.KeptAt != 0 {
					t.Fatalf("not started again: %+v", got)
				}
				if items := f.work(t); len(items) != 0 {
					t.Fatalf("the failed bring is still said: %+v", items)
				}
				code, out := f.losing(t, end, vm, p)
				if code != http.StatusConflict || !strings.Contains(out["error"].(string), "has not tried to bring vm-1's work back") {
					t.Fatal(code, out)
				}
				f.stillThere(t, vm, p)
			})
		}
	}
}

// A bring refused for a passing reason after the VM was started again does not offer to lose the work.
func TestABringRefusedForAPassingReasonAfterARestartDoesNotOfferToLoseTheWork(t *testing.T) {
	for _, end := range []string{"Destroy", "Remove"} {
		t.Run(end, func(t *testing.T) {
			f, vm, p := keptAfterAFailedBring(t, terminalproto.VMEndResult{Reason: terminalproto.VMMakeBusy})
			startedAgain["on Machines"](t, f, vm)
			var code int
			var out map[string]any
			if end == "Destroy" {
				code, out = f.destroy(t, vm.ID)
			} else {
				code, out = f.remove(t, f.cookie, p.ID, "", "")
			}
			if code != http.StatusConflict || out["code"] != "copy_not_brought" {
				t.Fatal(code, out)
			}
		})
	}
}

// What a bring of an earlier VM of the same name said is not about this one, kept or not.
func TestAFailedBringOfAnEarlierVMOfTheSameNameDoesNotCount(t *testing.T) {
	for _, kept := range []bool{false, true} {
		for _, end := range []string{"Destroy", "Remove"} {
			t.Run(fmt.Sprintf("kept %v, %s", kept, end), func(t *testing.T) {
				f, vm, like, p := copiedVM(t, func(terminalproto.VMEnd) terminalproto.VMEndResult {
					return terminalproto.VMEndResult{Reason: terminalproto.VMMakeBusy}
				})
				earlier := store.WorkItem{ProjectID: like.ID, Host: f.agent, Dir: like.Dir, VM: "vm-1", Failure: workUnreadable}
				if err := f.st.PutProjectWorkFor(f.uid, earlier); err != nil {
					t.Fatal(err)
				}
				if kept {
					// This vm-1 was shut down later, for a reason of its own.
					if err := f.st.MarkVMKept(f.uid, vm.ID, "studio needed the room.", 0, time.Now().Add(time.Second).UnixMilli()); err != nil {
						t.Fatal(err)
					}
				}
				code, out := f.losing(t, end, vm, p)
				if code != http.StatusConflict || !strings.Contains(out["error"].(string), "has not tried to bring vm-1's work back") {
					t.Fatal(code, out)
				}
				f.stillThere(t, vm, p)
				if end == "Destroy" {
					code, out = f.destroy(t, vm.ID)
				} else {
					code, out = f.remove(t, f.cookie, p.ID, "", "")
				}
				if code != http.StatusConflict || out["code"] != "copy_not_brought" {
					t.Fatal(code, out)
				}
			})
		}
	}
}

// A temporary project can be copied into a VM too, and the copy's work comes back to its folder: the sweep keeps it
// while that work is away, and removes it as usual once the work is back.
func TestTheSweepKeepsATemporaryProjectWhileACopyOfItIsAway(t *testing.T) {
	caps := cloneRemoveCaps()
	caps.VMEnd = true
	f := vmDestroyFixture(t, caps)
	like := f.temporaryProject(t)
	vm := f.addVM(t, f.agent, "vm-1")
	if _, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: vm.ID, Dir: "/home/ubuntu/reet/repos/site", IsRepo: true, CopiedFrom: like.ID, Temporary: true}); err != nil {
		t.Fatal(err)
	}
	f.machineClone(cleanClone(), terminalproto.RepoCloneRemoved{Dir: siteCloneDir})
	f.srv.s.sweepTemporaryProjects(later())
	if sent := f.removesSent(); len(sent) != 0 {
		t.Fatalf("its clone was removed: %+v", sent)
	}
	f.projectKept(t, like.ID)
	if err := f.st.MarkVMKept(f.uid, vm.ID, "studio could not destroy it", 0, time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if err := f.st.PutProjectWorkFor(f.uid, store.WorkItem{ProjectID: like.ID, Host: f.agent, Dir: like.Dir, VM: "vm-1", Branch: "reet/vm-vm-1", Files: 1}); err != nil {
		t.Fatal(err)
	}
	f.srv.s.sweepTemporaryProjects(later())
	if _, err := f.st.FolderProjectFor(f.uid, like.ID); err == nil {
		t.Fatal("still there once the work came back")
	}
}
