package api

import (
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// workWaiting is studio, which merges a VM's work, with the work of vm-1 waiting beside the saved project site as
// branch reet/vm-vm-1. answer is what studio says each time it is asked about it.
func workWaiting(t *testing.T, answer terminalproto.ProjectWorkResult) (f *browseAPI, item store.WorkItem) {
	t.Helper()
	caps := vmEndCaps()
	caps.ProjectWork = true
	f = vmDestroyFixture(t, caps)
	like := f.savedLike(t, "")
	item = store.WorkItem{ProjectID: like.ID, Host: f.agent, Dir: like.Dir, VM: "vm-1", Branch: "reet/vm-vm-1", Files: 2, Names: []string{"README.md", "main.go"}}
	if err := f.st.PutProjectWorkFor(f.uid, item); err != nil {
		t.Fatal(err)
	}
	item.ID = f.agent + "/vm-1"
	f.answering(func(terminalproto.Body) terminalproto.Body { return answer })
	return f, item
}

// actOn posts an action on an item, its id escaped as the web escapes it.
func (f *browseAPI) actOn(t *testing.T, id, action string) (int, map[string]any) {
	t.Helper()
	return f.post(t, f.cookie, "/api/v2/project-work/"+url.PathEscape(id)+"/"+action, "")
}

func TestTheWorkWaitingIsListedWithItsProjectAndMachine(t *testing.T) {
	f, item := workWaiting(t, terminalproto.ProjectWorkResult{})
	code, out, _ := f.get(t, f.cookie, "/api/v2/project-work")
	if code != http.StatusOK {
		t.Fatal(code, out)
	}
	items := out["items"].([]any)
	if len(items) != 1 {
		t.Fatal(out)
	}
	got := items[0].(map[string]any)
	want := map[string]any{"id": item.ID, "projectId": item.ProjectID, "projectName": "site", "host": f.agent, "machine": "studio",
		"dir": item.Dir, "vm": "vm-1", "branch": "reet/vm-vm-1", "patch": "", "files": float64(2), "names": []any{"README.md", "main.go"},
		"failure": "", "createdAt": got["createdAt"]}
	if !reflect.DeepEqual(got, want) || got["createdAt"].(float64) <= 0 {
		t.Fatalf("listed %v", got)
	}
}

func TestMergeAsksTheMachineAndTheWorkLeaves(t *testing.T) {
	f, item := workWaiting(t, terminalproto.ProjectWorkResult{})
	code, out := f.actOn(t, item.ID, "merge")
	if code != http.StatusOK || len(out["items"].([]any)) != 0 {
		t.Fatal(code, out)
	}
	want := []terminalproto.Body{terminalproto.ProjectWork{Action: "merge", Dir: item.Dir, Branch: "reet/vm-vm-1"}}
	if sent := f.sentRequests(); !reflect.DeepEqual(sent, want) {
		t.Fatalf("the machine was asked %+v", sent)
	}
	if left := f.work(t); len(left) != 0 {
		t.Fatalf("still waiting: %+v", left)
	}
	rows := projectEvents(t, f.st, f.uid, "project-work-merge")
	if len(rows) != 1 || rows[0]["id"] != item.ID || rows[0]["branch"] != "reet/vm-vm-1" || rows[0]["host"] != "studio" || rows[0]["folder"] != item.Dir {
		t.Fatalf("the record of it: %v", rows)
	}
}

func TestARefusalKeepsTheWorkWithTheMachinesSentence(t *testing.T) {
	sentence := "Your folder has changes to README.md that are not committed. Commit or put them aside, then merge."
	f, item := workWaiting(t, terminalproto.ProjectWorkResult{Reason: terminalproto.VMMakeFailed, Detail: sentence})
	for _, action := range []string{"merge", "discard"} {
		code, out := f.actOn(t, item.ID, action)
		if code != http.StatusConflict || out["error"] != sentence {
			t.Fatal(action, code, out)
		}
	}
	if left := f.work(t); len(left) != 1 {
		t.Fatalf("waiting: %+v", left)
	}
	if rows := projectEvents(t, f.st, f.uid, "project-work-merge"); len(rows) != 0 {
		t.Fatalf("a refusal was recorded as a merge: %v", rows)
	}
}

func TestKeepNeedsNoMachine(t *testing.T) {
	f, item := workWaiting(t, terminalproto.ProjectWorkResult{})
	f.peers[f.agent].Close()
	code, out := f.actOn(t, item.ID, "keep")
	if code != http.StatusOK || len(out["items"].([]any)) != 0 {
		t.Fatal(code, out)
	}
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("the machine was asked %+v", sent)
	}
	if rows := projectEvents(t, f.st, f.uid, "project-work-keep"); len(rows) != 1 || rows[0]["vm"] != "vm-1" {
		t.Fatalf("the record of it: %v", rows)
	}
	if code, out := f.actOn(t, item.ID, "keep"); code != http.StatusNotFound {
		t.Fatal(code, out)
	}
}

func TestMergeAndDiscardRefuseAnItemWithNoBranchOrPatch(t *testing.T) {
	f, item := workWaiting(t, terminalproto.ProjectWorkResult{})
	failed := store.WorkItem{ProjectID: item.ProjectID, Host: item.Host, Dir: item.Dir, VM: "vm-2", Failure: "The project vm-2 was copied from is gone."}
	if err := f.st.PutProjectWorkFor(f.uid, failed); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"merge", "discard"} {
		code, out := f.actOn(t, f.agent+"/vm-2", action)
		if code != http.StatusConflict || out["code"] != "nothing_to_merge" {
			t.Fatal(action, code, out)
		}
	}
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("the machine was asked %+v", sent)
	}
	if left := f.work(t); len(left) != 2 {
		t.Fatalf("waiting: %+v", left)
	}
}

func TestProjectWorkThatCannotBeAskedIsKept(t *testing.T) {
	f, item := workWaiting(t, terminalproto.ProjectWorkResult{})
	f.peers[f.agent].Close()
	if code, out := f.actOn(t, item.ID, "discard"); code != http.StatusConflict || out["error"] != "studio is not connected. Connect it, then try again." {
		t.Fatal(code, out)
	}
	older, item := workWaiting(t, terminalproto.ProjectWorkResult{})
	older.connect(t, older.agent, vmEndCaps())
	if code, out := older.actOn(t, item.ID, "merge"); code != http.StatusConflict || out["error"] != "Update reet on studio to merge or discard a reet microVM's work from here, and check terminal access is on there." {
		t.Fatal(code, out)
	}
	if len(f.work(t)) != 1 || len(older.work(t)) != 1 || len(older.sentRequests()) != 0 {
		t.Fatal("the work was not kept")
	}
}

// A machine that went after it was asked may have done it.
func TestWorkWhoseMachineWentAfterItWasAskedMayBeDone(t *testing.T) {
	f, item := workWaiting(t, terminalproto.ProjectWorkResult{})
	f.answering(func(terminalproto.Body) terminalproto.Body {
		go f.peers[f.agent].Close()
		return nil
	})
	if code, out := f.actOn(t, item.ID, "merge"); code != http.StatusConflict || !strings.Contains(out["error"].(string), "the work may or may not be done") {
		t.Fatal(code, out)
	}
}

func TestAnotherAccountsWorkIsNotFound(t *testing.T) {
	f, item := workWaiting(t, terminalproto.ProjectWorkResult{})
	other, err := f.st.CreateUser("work-other@example.test", "Other", "owner", "hash")
	if err != nil {
		t.Fatal(err)
	}
	cookie := terminalLogin(t, f.st, other.ID)
	for _, action := range []string{"merge", "keep", "discard"} {
		code, out := f.post(t, cookie, "/api/v2/project-work/"+url.PathEscape(item.ID)+"/"+action, "")
		if code != http.StatusNotFound || out["code"] != "project_work_not_found" {
			t.Fatal(action, code, out)
		}
	}
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("the machine was asked %+v", sent)
	}
	if left := f.work(t); len(left) != 1 {
		t.Fatalf("waiting: %+v", left)
	}
}

// Only a machine that is not connected is called not connected.
func TestAnUnexpectedErrorIsNotCalledNotConnected(t *testing.T) {
	f, item := workWaiting(t, terminalproto.ProjectWorkResult{})
	both := store.WorkItem{ProjectID: item.ProjectID, Host: item.Host, Dir: item.Dir, VM: "vm-2", Branch: "reet/vm-vm-2", Patch: item.Dir + ".reet-vm-vm-2.patch"}
	if err := f.st.PutProjectWorkFor(f.uid, both); err != nil {
		t.Fatal(err)
	}
	if code, out := f.actOn(t, f.agent+"/vm-2", "merge"); code != http.StatusConflict || out["error"] != "reet could not ask studio about this work, so nothing was changed." {
		t.Fatal(code, out)
	}
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("the machine was asked %+v", sent)
	}
}
