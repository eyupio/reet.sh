package api

import (
	"github.com/eyupio/reet.sh/internal/auth"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// time5 is the time between two looks.
const time5 = 5 * time.Minute

const (
	vmKeptBecause   = "The clone on vm-1.studio is kept: it holds work that isn't on GitHub."
	vmKeptOnProject = vmKeptBecause + " reet shut vm-1 down and kept its disk. Start it again on Machines."
)

// unpushedClone is a clone with a commit that is on GitHub nowhere.
func unpushedClone() terminalproto.RepoCloneState {
	return terminalproto.RepoCloneState{Marked: true, Unpushed: 1, Fingerprint: cloneFingerprint}
}

// vmAgainCaps is a host that keeps a VM and starts it again for its controller.
func vmAgainCaps() terminalproto.Capabilities {
	caps := vmEndCaps()
	caps.VMMake, caps.VMAgain = true, true
	return caps
}

// vmHoldingWork is a connected VM on studio whose clone holds work, with
// nothing using it. end is what studio answers when asked to shut it down.
func vmHoldingWork(t *testing.T, host terminalproto.Capabilities, end terminalproto.VMEndResult) (*browseAPI, store.SyncAgent, store.FolderProject) {
	t.Helper()
	f := vmDestroyFixture(t, host)
	vm := f.addVM(t, f.agent, "vm-1")
	f.connect(t, vm.ID, cloneRemoveCaps())
	p := f.vmProject(t, vm)
	f.vmAnswers(unpushedClone(), end)
	return f, vm, p
}

// keptVM is that VM once its host has shut it down: its own agent went with it.
func keptVM(t *testing.T, host terminalproto.Capabilities) (*browseAPI, store.SyncAgent, store.FolderProject) {
	t.Helper()
	f, vm, p := vmHoldingWork(t, host, terminalproto.VMEndResult{DiskBytes: 1 << 30})
	f.srv.s.sweepTemporaryProjects(later())
	f.srv.s.sweepTemporaryProjects(later().Add(temporaryGrace))
	if got := f.vmRecord(t, vm.ID); got.KeptAt == 0 {
		t.Fatalf("the VM was not kept: %+v, asked %+v", got, f.sentRequests())
	}
	f.peers[vm.ID].Close()
	return f, vm, p
}

func (f *browseAPI) vmRecord(t *testing.T, id string) store.SyncAgent {
	t.Helper()
	all, err := f.st.SyncAgentsWithVMsFor(f.uid)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range all {
		if a.ID == id {
			return a
		}
	}
	return store.SyncAgent{}
}

func (f *browseAPI) vmMakesSent() []terminalproto.VMMake {
	var out []terminalproto.VMMake
	for _, body := range f.sentRequests() {
		if c, ok := body.(terminalproto.VMMake); ok {
			out = append(out, c)
		}
	}
	return out
}

// A VM nothing has used for a while, whose clone holds work, is shut down on
// its host with its disk kept: it gives its place back and loses nothing.
func TestTheSweepShutsDownAndKeepsAVMWhoseCloneHoldsWork(t *testing.T) {
	f, vm, p := vmHoldingWork(t, vmEndCaps(), terminalproto.VMEndResult{DiskBytes: 1 << 30})
	f.srv.s.sweepTemporaryProjects(later())
	// The first look only starts the wait: someone who stopped to think still has their VM.
	if sent := f.vmEndsSent(); len(sent) != 0 || f.vmRecord(t, vm.ID).KeptAt != 0 {
		t.Fatalf("shut down at the first look: %+v", sent)
	}
	f.srv.s.sweepTemporaryProjects(later().Add(temporaryGrace))
	if sent := f.vmEndsSent(); len(sent) != 1 || sent[0] != (terminalproto.VMEnd{Name: "vm-1", Keep: true}) {
		t.Fatalf("the host was asked %+v", f.sentRequests())
	}
	if got := f.vmRecord(t, vm.ID); got.KeptAt == 0 || got.KeptBecause != vmKeptBecause || got.KeptBytes != 1<<30 || got.GoneAt != 0 {
		t.Fatalf("the VM's record: %+v", got)
	}
	if got, err := f.st.FolderProjectFor(f.uid, p.ID); err != nil || got.KeptBecause != vmKeptOnProject {
		t.Fatalf("the project says %q, %v", got.KeptBecause, err)
	}
	rows := projectEvents(t, f.st, f.uid, "vm-keep")
	if len(rows) != 1 || rows[0]["vm"] != "vm-1" || rows[0]["host"] != "studio" || rows[0]["agent"] != vm.ID || rows[0]["because"] != vmKeptBecause {
		t.Fatalf("the record of it: %v", rows)
	}
	if len(projectEvents(t, f.st, f.uid, "vm-destroy")) != 0 || len(f.enrolled(t)) != 2 {
		t.Fatal("a VM that holds work was destroyed")
	}
}

// Busy, timed out, failed, denied: the VM did not say what its clone holds,
// so it is left running and asked again.
func TestTheSweepLeavesAVMRunningWhenItCannotAskAboutItsClone(t *testing.T) {
	for _, reason := range []terminalproto.RepoCloneReason{terminalproto.RepoCloneBusy, terminalproto.RepoCloneTimedOut, terminalproto.RepoCloneFailed, terminalproto.RepoCloneDenied} {
		f, vm, _ := vmHoldingWork(t, vmEndCaps(), terminalproto.VMEndResult{})
		f.vmAnswers(terminalproto.RepoCloneState{Reason: reason}, terminalproto.VMEndResult{})
		f.srv.s.sweepTemporaryProjects(later())
		f.srv.s.sweepTemporaryProjects(later().Add(temporaryGrace))
		if sent := f.vmEndsSent(); len(sent) != 0 || f.vmRecord(t, vm.ID).KeptAt != 0 {
			t.Fatalf("%s: the host was asked %+v", reason, sent)
		}
	}
}

// The wait is from when the VM was last seen in use, not from when it was made.
func TestTheSweepDoesNotKeepAVMThatWasJustUsed(t *testing.T) {
	f, vm, _ := vmHoldingWork(t, vmEndCaps(), terminalproto.VMEndResult{})
	f.srv.s.sweepTemporaryProjects(later())
	other, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: vm.ID, Dir: browseTestHome + "/elsewhere"})
	if err != nil {
		t.Fatal(err)
	}
	f.srv.s.sweepTemporaryProjects(later().Add(temporaryGrace))
	if err := f.st.DeleteFolderProjectFor(f.uid, other.ID, other.Version); err != nil {
		t.Fatal(err)
	}
	f.srv.s.sweepTemporaryProjects(later().Add(temporaryGrace + time5))
	if sent := f.vmEndsSent(); len(sent) != 0 {
		t.Fatalf("shut down %s after it was last used: %+v", time5, sent)
	}
	f.srv.s.sweepTemporaryProjects(later().Add(2*temporaryGrace + time5))
	if sent := f.vmEndsSent(); len(sent) != 1 {
		t.Fatalf("never shut down: %+v", f.sentRequests())
	}
}

// A session started while the VM was asked about its clone keeps its VM.
func TestTheSweepLooksAgainBeforeItShutsAVMDown(t *testing.T) {
	f, vm, _ := vmHoldingWork(t, vmEndCaps(), terminalproto.VMEndResult{})
	f.srv.s.sweepTemporaryProjects(later())
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		if _, ok := body.(terminalproto.VMEnd); ok {
			return terminalproto.VMEndResult{}
		}
		f.openSession(t, vm.ID, browseTestHome+"/elsewhere", terminalproto.Running, "")
		return unpushedClone()
	})
	f.srv.s.sweepTemporaryProjects(later().Add(temporaryGrace))
	if sent := f.vmEndsSent(); len(sent) != 0 || f.vmRecord(t, vm.ID).KeptAt != 0 {
		t.Fatalf("a VM with a session on it was shut down: %+v", sent)
	}
}

func TestAVMStaysAsItIsWhenItsHostDoesNotShutItDown(t *testing.T) {
	for _, end := range []terminalproto.VMEndResult{{Reason: terminalproto.VMMakeBusy}, {Reason: terminalproto.VMMakeDenied}, {Reason: terminalproto.VMMakeFailed, Detail: "vm-1 would not stop."}} {
		f, vm, p := vmHoldingWork(t, vmEndCaps(), end)
		f.srv.s.sweepTemporaryProjects(later())
		f.srv.s.sweepTemporaryProjects(later().Add(temporaryGrace))
		if sent := f.vmEndsSent(); len(sent) != 1 {
			t.Fatalf("%s: asked %+v", end.Reason, sent)
		}
		if got := f.vmRecord(t, vm.ID); got.KeptAt != 0 {
			t.Fatalf("%s: called kept: %+v", end.Reason, got)
		}
		if got, _ := f.st.FolderProjectFor(f.uid, p.ID); got.KeptBecause != vmKeptBecause {
			t.Fatalf("%s: the project says %q", end.Reason, got.KeptBecause)
		}
	}
}

// A host that was asked and not heard from may have shut the VM down. It is
// recorded as kept, so that it can be started again; one that turns out to
// run is no longer called kept at the next look.
func TestAVMWhoseHostDidNotSayIsKeptUntilItIsSeenRunning(t *testing.T) {
	f, vm, _ := vmHoldingWork(t, vmEndCaps(), terminalproto.VMEndResult{Reason: terminalproto.VMMakeTimedOut})
	f.srv.s.sweepTemporaryProjects(later())
	f.srv.s.sweepTemporaryProjects(later().Add(temporaryGrace))
	if got := f.vmRecord(t, vm.ID); got.KeptAt == 0 || got.KeptBytes != 0 {
		t.Fatalf("the VM's record: %+v", got)
	}
	f.srv.s.sweepTemporaryProjects(later().Add(temporaryGrace + time5))
	if got := f.vmRecord(t, vm.ID); got.KeptAt != 0 {
		t.Fatalf("a VM that answers is still called kept: %+v", got)
	}
}

func TestAKeptVMIsStartedAgain(t *testing.T) {
	f, vm, _ := keptVM(t, vmAgainCaps())
	f.answering(func(terminalproto.Body) terminalproto.Body { return terminalproto.VMMakeResult{} })
	code, out := f.control(t, vm.ID, "start")
	if code != 200 {
		t.Fatal(code, out)
	}
	if sent := f.vmMakesSent(); len(sent) != 1 || sent[0] != (terminalproto.VMMake{Name: "vm-1", Again: true}) {
		t.Fatalf("the host was asked %+v", f.sentRequests())
	}
	if got := f.vmRecord(t, vm.ID); got.KeptAt != 0 || got.KeptBecause != "" || got.KeptBytes != 0 || got.GoneAt != 0 {
		t.Fatalf("the VM's record: %+v", got)
	}
	rows := projectEvents(t, f.st, f.uid, "vm-start")
	if len(rows) != 1 || rows[0]["vm"] != "vm-1" || rows[0]["host"] != "studio" || rows[0]["agent"] != vm.ID {
		t.Fatalf("the record of it: %v", rows)
	}
	// Started again, it has the whole wait before it is shut down again.
	f.connect(t, vm.ID, cloneRemoveCaps())
	f.vmAnswers(unpushedClone(), terminalproto.VMEndResult{})
	before := len(f.vmEndsSent())
	f.srv.s.sweepTemporaryProjects(later().Add(temporaryGrace + time5))
	if len(f.vmEndsSent()) != before {
		t.Fatal("shut down again at the next look")
	}
}

func TestAVMThatAnswersIsNotStartedAgain(t *testing.T) {
	f, vm, _ := vmHoldingWork(t, vmAgainCaps(), terminalproto.VMEndResult{})
	for _, id := range []string{vm.ID, f.agent, "no-such-machine"} {
		code, out := f.control(t, id, "start")
		if code != 400 || out["error"] != "Only a VM that is shut down can be started again from here." {
			t.Fatal(id, code, out)
		}
	}
	if len(f.sentRequests()) != 0 {
		t.Fatalf("a machine was asked %+v", f.sentRequests())
	}
}

func TestAKeptVMThatCannotBeStartedSaysWhy(t *testing.T) {
	// A host whose reet keeps a VM and is from before it could start one again.
	f, vm, _ := keptVM(t, vmEndCaps())
	asked := len(f.sentRequests())
	code, out := f.control(t, vm.ID, "start")
	want := "studio cannot start a VM from here: its reet is from before this, VMs are off on it, or terminal access is off. Run reet agent vm start vm-1 on it."
	if code != 409 || out["error"] != want || len(f.sentRequests()) != asked {
		t.Fatal(code, out)
	}
	if f.vmRecord(t, vm.ID).KeptAt == 0 {
		t.Fatal("a VM that was not started is no longer called kept")
	}
	f, vm, _ = keptVM(t, vmAgainCaps())
	for result, want := range map[terminalproto.VMMakeResult]string{
		{Reason: terminalproto.VMMakeBusy}:                                                  "studio is busy with another VM. Try again in a moment.",
		{Reason: terminalproto.VMMakeDenied}:                                                want,
		{Reason: terminalproto.VMMakeTimedOut}:                                              "studio did not answer in time, so vm-1 may or may not be running. Try again.",
		{Reason: terminalproto.VMMakeFailed, Detail: "This machine has no VM called vm-1."}: "studio could not start vm-1. This machine has no VM called vm-1.",
	} {
		f.answering(func(terminalproto.Body) terminalproto.Body { return result })
		if code, out := f.control(t, vm.ID, "start"); code != 409 || out["error"] != want {
			t.Fatal(result, code, out)
		}
		if f.vmRecord(t, vm.ID).KeptAt == 0 || len(projectEvents(t, f.st, f.uid, "vm-start")) != 0 {
			t.Fatal(result, "a VM that was not started is no longer called kept")
		}
	}
	f.peers[f.agent].Close()
	if code, out := f.control(t, vm.ID, "start"); code != 409 || out["error"] != "studio is not connected, so vm-1 cannot be started from here. Connect it, or run reet agent vm start vm-1 on it." {
		t.Fatal(code, out)
	}
}

// Only the person destroys a kept VM, and they still can.
func TestAKeptVMIsStillDestroyedByAPerson(t *testing.T) {
	f, vm, _ := keptVM(t, vmAgainCaps())
	f.srv.s.sweepTemporaryProjects(later().Add(3 * temporaryGrace))
	if len(projectEvents(t, f.st, f.uid, "vm-destroy")) != 0 || f.vmRecord(t, vm.ID).ID == "" {
		t.Fatal("reet destroyed a kept VM by itself")
	}
	f.answering(func(terminalproto.Body) terminalproto.Body { return terminalproto.VMEndResult{} })
	if code, out := f.destroy(t, vm.ID); code != 200 {
		t.Fatal(code, out)
	}
	sent := f.vmEndsSent()
	if last := sent[len(sent)-1]; last != (terminalproto.VMEnd{Name: "vm-1"}) {
		t.Fatalf("the host was asked %+v", last)
	}
	if got := f.enrolled(t); len(got) != 1 {
		t.Fatalf("still enrolled: %v", got)
	}
}

// A session that came and went between two looks was use all the same: the wait starts again.
func TestASessionBetweenTwoLooksStartsTheWaitAgain(t *testing.T) {
	f, vm, _ := vmHoldingWork(t, vmEndCaps(), terminalproto.VMEndResult{})
	f.srv.s.sweepTemporaryProjects(later())
	f.openSession(t, vm.ID, browseTestHome+"/elsewhere", terminalproto.Ended, "")
	f.srv.s.sweepTemporaryProjects(later().Add(temporaryGrace))
	if sent := f.vmEndsSent(); len(sent) != 0 {
		t.Fatalf("shut down straight after a session on it: %+v", sent)
	}
	f.srv.s.sweepTemporaryProjects(later().Add(2 * temporaryGrace))
	if sent := f.vmEndsSent(); len(sent) != 1 {
		t.Fatalf("never shut down: %+v", f.sentRequests())
	}
}

// A VM that was away is not idle for the time it was away: started again by hand, it has the whole wait.
func TestAVMThatWasAwayHasTheWholeWaitWhenItIsBack(t *testing.T) {
	f, vm, _ := vmHoldingWork(t, vmEndCaps(), terminalproto.VMEndResult{})
	f.srv.s.sweepTemporaryProjects(later())
	f.peers[vm.ID].Close()
	<-f.peers[vm.ID].Done()
	f.srv.s.sweepTemporaryProjects(later().Add(time5))
	f.connect(t, vm.ID, cloneRemoveCaps())
	f.srv.s.sweepTemporaryProjects(later().Add(temporaryGrace + time5))
	if sent := f.vmEndsSent(); len(sent) != 0 {
		t.Fatalf("shut down as soon as it was back: %+v", sent)
	}
	f.srv.s.sweepTemporaryProjects(later().Add(2*temporaryGrace + time5))
	if sent := f.vmEndsSent(); len(sent) != 1 {
		t.Fatalf("never shut down: %+v", f.sentRequests())
	}
}

// Starting and destroying a VM are for a person signed in through the browser, on reet's own address.
func TestStartingAndDestroyingAVMNeedABrowserSession(t *testing.T) {
	f, vm, _ := keptVM(t, vmAgainCaps())
	token := "vm-personal-token"
	if _, err := f.st.CreateAPIToken(f.uid, "test", auth.HashToken(token)); err != nil {
		t.Fatal(err)
	}
	before := len(f.sentRequests())
	for _, action := range []string{"start", "destroy"} {
		for name, set := range map[string]func(*http.Request){
			"accounts_required": func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) },
			"origin_refused": func(r *http.Request) {
				r.Header.Set("Origin", "https://elsewhere.example")
				r.AddCookie(&http.Cookie{Name: sessionCookie, Value: f.cookie})
			},
		} {
			r := httptest.NewRequest("PATCH", "/api/v2/sync/agents", strings.NewReader(`{"id":"`+vm.ID+`","action":"`+action+`"}`))
			r.Header.Set("Content-Type", "application/json")
			set(r)
			w := httptest.NewRecorder()
			f.srv.ServeHTTP(w, r)
			if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), name) {
				t.Errorf("%s, %s: %d %s", action, name, w.Code, w.Body)
			}
		}
	}
	if after := len(f.sentRequests()); after != before {
		t.Fatalf("a machine was asked: %+v", f.sentRequests()[before:])
	}
	if got := f.vmRecord(t, vm.ID); got.KeptAt == 0 || got.GoneAt != 0 {
		t.Fatalf("the VM changed: %+v", got)
	}
}
