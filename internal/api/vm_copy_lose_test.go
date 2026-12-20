package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
	f, _, like, _ := copiedVM(t, func(terminalproto.VMEnd) terminalproto.VMEndResult { return terminalproto.VMEndResult{} })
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
	// Once the work has come back, the project is the person's to remove.
	if err := f.st.PutProjectWorkFor(f.uid, store.WorkItem{ProjectID: like.ID, Host: f.agent, Dir: like.Dir, VM: "vm-1", Branch: "reet/vm-vm-1", Files: 1}); err != nil {
		t.Fatal(err)
	}
	if code, out := f.remove(t, f.cookie, like.ID, "", ""); code != http.StatusOK {
		t.Fatal("remove after the work came back", code, out)
	}
}
