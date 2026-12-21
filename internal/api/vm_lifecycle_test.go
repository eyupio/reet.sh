package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// A VM that stayed after its work came back is not started again: what is done there next would have nowhere to land.
// One that runs again all the same, started on its host, is brought back before it is destroyed.
func TestAVMWhoseWorkCameBackIsNotStartedAgain(t *testing.T) {
	f, vm, like, _ := copiedVMOn(t, vmAgainCaps(), func(terminalproto.VMEnd) terminalproto.VMEndResult { return terminalproto.VMEndResult{} })
	if err := f.st.PutProjectWorkFor(f.uid, store.WorkItem{ProjectID: like.ID, Host: f.agent, Dir: like.Dir, VM: "vm-1", Branch: "reet/vm-vm-1", Files: 1}); err != nil {
		t.Fatal(err)
	}
	if err := f.st.MarkVMKept(f.uid, vm.ID, "studio could not destroy it", 0, time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	want := "vm-1's work already came back as reet/vm-vm-1, so it is not started again. Destroy it on Machines, and start another from that work."
	if code, out := f.control(t, vm.ID, "start"); code != http.StatusConflict || out["error"] != want {
		t.Fatal(code, out)
	}
	if why := f.srv.s.wakeKeptVM(t.Context(), f.uid, vm.ID); why != want {
		t.Fatalf("a session on it: %q", why)
	}
	if sent := f.vmMakesSent(); len(sent) != 0 {
		t.Fatalf("its host was asked %+v", sent)
	}
	if err := f.st.ClearVMKept(f.uid, vm.ID); err != nil {
		t.Fatal(err)
	}
	if code, out := f.destroy(t, vm.ID); code != http.StatusOK {
		t.Fatal(code, out)
	}
	if sent := f.vmEndsSent(); len(sent) != 1 || sent[0].Bring == nil {
		t.Fatalf("its host was asked %+v, not to bring the work first", sent)
	}
}

// A session is never reserved in what is being removed: the removal would take it away as it starts.
func TestASessionIsNotStartedInWhatIsBeingRemoved(t *testing.T) {
	f, vm, like, p := copiedVM(t, func(terminalproto.VMEnd) terminalproto.VMEndResult { return terminalproto.VMEndResult{} })
	start := func(agent string) error {
		_, _, err := f.srv.s.terminals.CreateSession(t.Context(), f.uid, agent, terminalbroker.ID(), terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24})
		return err
	}
	if !claimTemporary(f.uid, p) {
		t.Fatal("not claimed")
	}
	if err := start(vm.ID); !errors.Is(err, errProjectRemoving) {
		t.Fatalf("a session on the VM: %v", err)
	}
	if live, _ := f.st.LiveTerminalSessionIDsOn(f.uid, []string{vm.ID}); len(live) != 0 {
		t.Fatalf("reserved: %v", live)
	}
	if err := start(f.agent); err != nil {
		t.Fatalf("a session on its host: %v", err)
	}
	releaseTemporary(f.uid, p.ID)
	if err := start(vm.ID); err != nil {
		t.Fatalf("once it is over: %v", err)
	}
	// On a machine it is the folder and the project that count.
	if !claimTemporary(f.uid, like) {
		t.Fatal("not claimed")
	}
	defer releaseTemporary(f.uid, like.ID)
	for dir, refused := range map[string]bool{like.Dir: true, like.Dir + "/web": true, like.Dir + "-2": false, "": false} {
		reserved := false
		err := f.srv.s.startUnlessRemoving(f.uid, f.agent, terminalproto.Create{Dir: dir}, func() { reserved = true })
		if errors.Is(err, errProjectRemoving) != refused || reserved == refused {
			t.Errorf("%q: %v, reserved %v", dir, err, reserved)
		}
	}
}

// Removing a machine takes its VMs with it: while one holds a copy's work, the person is told and chooses.
func TestRemovingAMachineSaysWhichWorkItWouldLose(t *testing.T) {
	remove := func(f *browseAPI, method, path, body string) (int, string) {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "https://reet.example")
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: f.cookie})
		w := httptest.NewRecorder()
		f.srv.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	for name, ask := range map[string]func(f *browseAPI, lose bool) (int, string){
		"revoke": func(f *browseAPI, lose bool) (int, string) {
			return remove(f, "PATCH", "/api/v2/sync/agents", `{"id":"`+f.agent+`","action":"revoke","discard_work":`+map[bool]string{true: "true", false: "false"}[lose]+`}`)
		},
		"forget": func(f *browseAPI, lose bool) (int, string) {
			return remove(f, "DELETE", "/api/v2/machines?host="+url.QueryEscape("studio")+map[bool]string{true: "&discard_work=1", false: ""}[lose], "")
		},
	} {
		t.Run(name, func(t *testing.T) {
			f, vm, like, _ := copiedVM(t, func(terminalproto.VMEnd) terminalproto.VMEndResult { return terminalproto.VMEndResult{} })
			code, out := ask(f, false)
			if code != http.StatusConflict || !strings.Contains(out, "copy_not_brought") || !strings.Contains(out, "vm-1 ("+like.Dir+")") {
				t.Fatal(code, out)
			}
			if got := f.vmRecord(t, vm.ID); got.ID == "" {
				t.Fatal("the VM went")
			}
			if code, out := ask(f, true); code != http.StatusOK {
				t.Fatal(code, out)
			}
			if left := f.enrolled(t); len(left) != 0 {
				t.Fatalf("left: %v", left)
			}
		})
	}
}

// A server that stopped in the middle of a start left its VM with no project, on its host's memory and place. It is
// destroyed at a later look; one that something uses, and one made by hand, is not.
func TestTheSweepEndsAVMWhoseStartNeverFinished(t *testing.T) {
	f := vmDestroyFixture(t, vmEndCaps())
	f.answering(func(terminalproto.Body) terminalproto.Body { return terminalproto.VMEndResult{} })
	left, used, _ := f.addVM(t, f.agent, "vm-left"), f.addVM(t, f.agent, "vm-used"), f.addVM(t, f.agent, "by-hand")
	f.vmProject(t, used)
	for _, name := range []string{"vm-left", "vm-used", "vm-never"} {
		if err := f.st.VMMaking(f.uid, f.agent, name); err != nil {
			t.Fatal(err)
		}
	}
	f.srv.s.sweepUnfinishedVMs(time.Now().Add(vmMakingWait - time.Minute))
	if sent := f.vmEndsSent(); len(sent) != 0 {
		t.Fatalf("ended while it may still be starting: %+v", sent)
	}
	f.srv.s.sweepUnfinishedVMs(time.Now().Add(vmMakingWait + time.Minute))
	if sent := f.vmEndsSent(); len(sent) != 1 || sent[0] != (terminalproto.VMEnd{Name: "vm-left"}) {
		t.Fatalf("its host was asked %+v", sent)
	}
	if vms, _ := f.st.VMsOf(f.uid, f.agent); len(vms) != 2 || vms[0].ID == left.ID || vms[1].ID == left.ID {
		t.Fatalf("left: %+v", vms)
	}
	if making, _ := f.st.VMsMaking(); len(making) != 0 {
		t.Fatalf("still looked for: %+v", making)
	}
}

// A start that ends, either way, leaves nothing for that sweep.
func TestAFinishedStartIsNotSwept(t *testing.T) {
	f := vmCloneFixture(t, vmCloneHost{})
	if out := f.vmClone(t); out["state"] != "done" {
		t.Fatal(out)
	}
	if making, _ := f.st.VMsMaking(); len(making) != 0 {
		t.Fatalf("a VM with its project: %+v", making)
	}
	f = vmCloneFixture(t, vmCloneHost{clone: func() terminalproto.Body {
		return terminalproto.RepoCloneResult{Reason: terminalproto.RepoCloneNoAccess}
	}})
	if out := f.vmClone(t); out["state"] != "failed" {
		t.Fatal(out)
	}
	if making, _ := f.st.VMsMaking(); len(making) != 0 {
		t.Fatalf("a VM that was destroyed: %+v", making)
	}
}

func TestAStartWaitsForItsTurnOnABusyHost(t *testing.T) {
	wait, every := vmBusyWait, vmBusyEvery
	vmBusyWait, vmBusyEvery = time.Minute, time.Millisecond
	t.Cleanup(func() { vmBusyWait, vmBusyEvery = wait, every })
	f := vmCloneFixture(t, vmCloneHost{})
	made := f.answer
	var asked atomic.Int32
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		if _, ok := body.(terminalproto.VMMake); ok && asked.Add(1) < 3 {
			return terminalproto.VMMakeResult{Reason: terminalproto.VMMakeBusy}
		}
		return made(body)
	})
	if out := f.vmClone(t); out["state"] != "done" || asked.Load() != 3 {
		t.Fatal(asked.Load(), out)
	}
}

func TestAKeptVMTakesNoPlaceOnItsHost(t *testing.T) {
	caps := vmEndCaps()
	copying(&caps)
	f := vmDestroyFixture(t, caps)
	vm := f.addVM(t, f.agent, "vm-1")
	places := pipelineVMs{f.srv.s}
	if free, ok := places.Free(f.uid, f.agent); !ok || free != 1 {
		t.Fatal(free, ok)
	}
	if err := f.st.MarkVMKept(f.uid, vm.ID, "", 0, time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if free, ok := places.Free(f.uid, f.agent); !ok || free != 2 {
		t.Fatal(free, ok)
	}
}

// A VM that went down with its machine is not called kept, and can be started again all the same.
func TestAVMThatIsDownIsStartedAgain(t *testing.T) {
	f, vm, _ := vmHoldingWork(t, vmAgainCaps(), terminalproto.VMEndResult{})
	f.peers[vm.ID].Close()
	f.answering(func(terminalproto.Body) terminalproto.Body { return terminalproto.VMMakeResult{} })
	if code, out := f.control(t, vm.ID, "start"); code != http.StatusOK {
		t.Fatal(code, out)
	}
	if sent := f.vmMakesSent(); len(sent) != 1 || sent[0] != (terminalproto.VMMake{Name: "vm-1", Again: true}) {
		t.Fatalf("its host was asked %+v", sent)
	}
}

// A host whose connection went after it was asked may have shut the VM down, as one that ran out of time may have.
func TestAVMWhoseHostWentWhileItWasAskedIsKept(t *testing.T) {
	f, vm, _ := vmHoldingWork(t, vmEndCaps(), terminalproto.VMEndResult{})
	f.srv.s.sweepTemporaryProjects(later())
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		if _, ok := body.(terminalproto.VMEnd); ok {
			go f.peers[f.agent].Close()
			return nil
		}
		return unpushedClone()
	})
	f.srv.s.sweepTemporaryProjects(later().Add(temporaryGrace))
	if got := f.vmRecord(t, vm.ID); got.KeptAt == 0 {
		t.Fatalf("the VM's record: %+v", got)
	}
}

// One machine that takes minutes does not hold up the clean-up of the others.
func TestTheSweepDoesNotWaitForOneMachineToLookAtAnother(t *testing.T) {
	f := browseAPIFixture(t, cloneRemoveCaps())
	f.temporaryProject(t)
	other := f.addMachine(t, "desk", cloneRemoveCaps())
	if _, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: other, Dir: siteCloneDir, IsRepo: true, BaseBranch: "main", Origin: "acme/site", Cloned: true, Temporary: true}); err != nil {
		t.Fatal(err)
	}
	var looking atomic.Int32
	both := make(chan struct{})
	f.answering(func(terminalproto.Body) terminalproto.Body {
		if looking.Add(1) == 2 {
			close(both)
		}
		select {
		case <-both:
		case <-time.After(5 * time.Second):
			t.Error("the second machine was not asked while the first answered")
		}
		return unpushedClone()
	})
	f.srv.s.sweepTemporaryProjects(later())
}

func TestRemovingAClonedVMProjectSaysItsVMStays(t *testing.T) {
	f, _, p := vmHoldingWork(t, vmEndCaps(), terminalproto.VMEndResult{})
	code, out := f.remove(t, f.cookie, p.ID, "", "")
	if code != http.StatusOK || out["message"] != "Project removed. Its reet microVM vm-1 stays on studio with what is in it: destroy it on Machines when you are done with it." {
		t.Fatal(code, out)
	}
}
