package api

import (
	"github.com/eyupio/reet.sh/internal/auth"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// time5 is the time between two looks.
const time5 = 5 * time.Minute

// What a controller from before finished VMs were destroyed said of one that held work.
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

// keptVM is that VM shut down with its work, as a controller from before finished VMs were destroyed left it.
func keptVM(t *testing.T, host terminalproto.Capabilities) (*browseAPI, store.SyncAgent, store.FolderProject) {
	t.Helper()
	f, vm, p := vmHoldingWork(t, host, terminalproto.VMEndResult{DiskBytes: 1 << 30})
	if err := f.st.MarkVMKept(f.uid, vm.ID, vmKeptBecause, 1<<30, time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if err := f.st.SetFolderProjectKeptFor(f.uid, p.ID, vmKeptOnProject); err != nil {
		t.Fatal(err)
	}
	f.peers[vm.ID].Close()
	<-f.peers[vm.ID].Done()
	return f, vm, p
}

// stoppedPipeline saves an outcome whose one pipeline worked in p's VM and stopped, so it can be tried again there.
func (f *browseAPI) stoppedPipeline(t *testing.T, p store.FolderProject) store.GafferOutcome {
	t.Helper()
	// The controller's own pass would follow it, and this one is to stay as it is.
	f.srv.s.gafferProviders.Close()
	o, err := f.st.CreateGafferOutcomeFor(f.uid, store.GafferOutcome{Objective: "Ship it", EachInVM: true, ProjectID: "elsewhere", AgentID: f.agent,
		Sessions: []store.GafferOutcomeSession{{Key: "a", Title: "Part", Prompt: "Do it.", VM: &store.GafferPipelineVM{ProjectID: p.ID, State: "ready"}}}})
	if err != nil {
		t.Fatal(err)
	}
	o, err = f.st.UpdateGafferOutcomeFor(f.uid, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
		o.State, o.Sessions[0].State = "started", "failed"
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// vmToRetry is a connected VM on studio whose pipeline stopped, with nothing using it.
func vmToRetry(t *testing.T, end terminalproto.VMEndResult) (*browseAPI, store.SyncAgent, store.FolderProject, store.GafferOutcome) {
	t.Helper()
	f, vm, p := vmHoldingWork(t, vmEndCaps(), end)
	return f, vm, p, f.stoppedPipeline(t, p)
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

// A VM whose pipeline can still be tried again gives its place back and keeps its disk; once the outcome is put away,
// nothing can start in it again and it is destroyed.
func TestTheSweepKeepsAStoppedPipelinesVMUntilItsOutcomeIsPutAway(t *testing.T) {
	f, vm, p, o := vmToRetry(t, terminalproto.VMEndResult{DiskBytes: 1 << 30})
	f.srv.s.sweepTemporaryProjects(later())
	f.srv.s.sweepTemporaryProjects(later().Add(time5))
	// Someone who stopped to think still has their VM.
	if sent := f.vmEndsSent(); len(sent) != 0 || f.vmRecord(t, vm.ID).KeptAt != 0 {
		t.Fatalf("shut down before the whole wait: %+v", sent)
	}
	f.srv.s.sweepTemporaryProjects(later().Add(temporaryGrace))
	if sent := f.vmEndsSent(); len(sent) != 1 || sent[0] != (terminalproto.VMEnd{Name: "vm-1", Keep: true}) {
		t.Fatalf("the host was asked %+v", f.sentRequests())
	}
	if got := f.vmRecord(t, vm.ID); got.KeptAt == 0 || got.KeptBecause != vmKeptToRetry || got.KeptBytes != 1<<30 || got.GoneAt != 0 {
		t.Fatalf("the VM's record: %+v", got)
	}
	if got, err := f.st.FolderProjectFor(f.uid, p.ID); err != nil || got.KeptBecause != vmKeptToRetry+" reet shut vm-1 down and kept its disk for that." {
		t.Fatalf("the project says %q, %v", got.KeptBecause, err)
	}
	rows := projectEvents(t, f.st, f.uid, "vm-keep")
	if len(rows) != 1 || rows[0]["vm"] != "vm-1" || rows[0]["host"] != "studio" || rows[0]["agent"] != vm.ID || rows[0]["because"] != vmKeptToRetry {
		t.Fatalf("the record of it: %v", rows)
	}
	f.peers[vm.ID].Close()
	<-f.peers[vm.ID].Done()
	f.srv.s.sweepTemporaryProjects(later().Add(3 * temporaryGrace))
	if len(projectEvents(t, f.st, f.uid, "vm-destroy")) != 0 {
		t.Fatal("destroyed while its pipeline can still be tried again")
	}
	if _, err := f.st.UpdateGafferOutcomeFor(f.uid, o.ID, o.Revision, func(o *store.GafferOutcome) bool { o.ArchivedAt = 1; return true }); err != nil {
		t.Fatal(err)
	}
	f.srv.s.sweepTemporaryProjects(later().Add(3*temporaryGrace + time5))
	if sent := f.vmEndsSent(); len(sent) != 2 || sent[1] != (terminalproto.VMEnd{Name: "vm-1"}) || len(f.enrolled(t)) != 1 {
		t.Fatalf("once it was put away the host was asked %+v", sent)
	}
}

// The wait is from when the VM was last seen in use, not from when it was made.
func TestTheSweepDoesNotEndAVMThatWasJustUsed(t *testing.T) {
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
		t.Fatalf("destroyed at the first look after it was last used: %+v", sent)
	}
	f.srv.s.sweepTemporaryProjects(later().Add(temporaryGrace + 2*time5))
	if sent := f.vmEndsSent(); len(sent) != 1 {
		t.Fatalf("never destroyed: %+v", f.sentRequests())
	}
}

func TestAVMStaysAsItIsWhenItsHostDoesNotShutItDown(t *testing.T) {
	for _, end := range []terminalproto.VMEndResult{{Reason: terminalproto.VMMakeBusy}, {Reason: terminalproto.VMMakeDenied}, {Reason: terminalproto.VMMakeFailed, Detail: "vm-1 would not stop."}} {
		f, vm, p, _ := vmToRetry(t, end)
		f.srv.s.sweepTemporaryProjects(later())
		f.srv.s.sweepTemporaryProjects(later().Add(temporaryGrace))
		if sent := f.vmEndsSent(); len(sent) != 1 {
			t.Fatalf("%s: asked %+v", end.Reason, sent)
		}
		if got := f.vmRecord(t, vm.ID); got.KeptAt != 0 {
			t.Fatalf("%s: called kept: %+v", end.Reason, got)
		}
		if got, _ := f.st.FolderProjectFor(f.uid, p.ID); got.KeptBecause != "" {
			t.Fatalf("%s: the project says %q", end.Reason, got.KeptBecause)
		}
	}
}

// A host that was asked and not heard from may have shut the VM down. It is
// recorded as kept, so that it can be started again; one that turns out to
// run is no longer called kept at the next look.
func TestAVMWhoseHostDidNotSayIsKeptUntilItIsSeenRunning(t *testing.T) {
	f, vm, _, _ := vmToRetry(t, terminalproto.VMEndResult{Reason: terminalproto.VMMakeTimedOut})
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
	// The session it was started for may be a while in coming, and what the VM holds goes with it: it has the wait of a
	// new VM, and is then finished with like any other.
	f.connect(t, vm.ID, cloneRemoveCaps())
	f.vmAnswers(unpushedClone(), terminalproto.VMEndResult{})
	f.writes(t, `UPDATE folder_projects SET created_at=1`)
	for _, after := range []time.Duration{time5, 2 * time5, temporaryGrace - time.Minute} {
		f.srv.s.sweepTemporaryProjects(time.Now().Add(after))
	}
	if sent := f.vmEndsSent(); len(sent) != 0 {
		t.Fatalf("ended before a session could start in it: %+v", sent)
	}
	f.srv.s.sweepTemporaryProjects(time.Now().Add(temporaryGrace + time.Minute))
	if sent := f.vmEndsSent(); len(sent) != 1 || sent[0] != (terminalproto.VMEnd{Name: "vm-1"}) {
		t.Fatalf("never destroyed: %+v", sent)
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

// A VM kept before finished ones were destroyed was promised its disk: the five-minute look leaves it, and a person can
// destroy it.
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
		t.Fatalf("destroyed straight after a session on it: %+v", sent)
	}
	f.srv.s.sweepTemporaryProjects(later().Add(temporaryGrace + time5))
	if sent := f.vmEndsSent(); len(sent) != 1 {
		t.Fatalf("never destroyed: %+v", f.sentRequests())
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

// A stop writes only its outcome's state. A pipeline that nothing was sent for still says waiting or starting then, and
// is done with its VM all the same, as one that failed is.
func TestTheSweepEndsTheVMOfAPipelineThatAStopLeftUnstarted(t *testing.T) {
	for name, c := range map[string]struct {
		outcome string
		piece   store.GafferOutcomeSession
		inUse   bool
	}{
		"waiting":                      {"stopped", store.GafferOutcomeSession{State: "waiting"}, false},
		"starting":                     {"stopped", store.GafferOutcomeSession{State: "starting"}, false},
		"with a request in flight":     {"stopped", store.GafferOutcomeSession{State: "starting", UnsureRequest: "sent"}, true},
		"with a session":               {"stopped", store.GafferOutcomeSession{State: "starting", SessionID: "begun"}, true},
		"between two stages":           {"stopped", store.GafferOutcomeSession{State: "advancing"}, true},
		"in an outcome still starting": {"starting", store.GafferOutcomeSession{State: "waiting"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			f, vm, _, o := vmToRetry(t, terminalproto.VMEndResult{DiskBytes: 1 << 30})
			o, err := f.st.UpdateGafferOutcomeFor(f.uid, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
				piece := &o.Sessions[0]
				o.State, piece.State, piece.SessionID, piece.UnsureRequest = c.outcome, c.piece.State, c.piece.SessionID, c.piece.UnsureRequest
				return true
			})
			if err != nil {
				t.Fatal(err)
			}
			f.srv.s.sweepTemporaryProjects(later())
			f.srv.s.sweepTemporaryProjects(later().Add(temporaryGrace))
			if c.inUse {
				if sent := f.vmEndsSent(); len(sent) != 0 {
					t.Fatalf("ended while in use: %+v", sent)
				}
				return
			}
			if sent := f.vmEndsSent(); len(sent) != 1 || sent[0] != (terminalproto.VMEnd{Name: "vm-1", Keep: true}) || f.vmRecord(t, vm.ID).KeptBecause != vmKeptToRetry {
				t.Fatalf("the host was asked %+v", sent)
			}
			f.peers[vm.ID].Close()
			<-f.peers[vm.ID].Done()
			f.srv.s.sweepTemporaryProjects(later().Add(3 * temporaryGrace))
			if sent := f.vmEndsSent(); len(sent) != 1 {
				t.Fatalf("destroyed while its pipeline can still be tried again: %+v", sent)
			}
			if _, err := f.srv.s.gafferProviders.ArchiveOutcome(f.uid, o.ID, o.Revision, true); err != nil {
				t.Fatal(err)
			}
			f.srv.s.sweepTemporaryProjects(later().Add(3*temporaryGrace + time5))
			if sent := f.vmEndsSent(); len(sent) != 2 || sent[1] != (terminalproto.VMEnd{Name: "vm-1"}) {
				t.Fatalf("once it was put away the host was asked %+v", sent)
			}
		})
	}
}

// vmOfAStoppedOutcome is a VM whose outcome was stopped while it was made, and so has no session. tryAgain is the person's
// press, and until waits for what comes of it.
func vmOfAStoppedOutcome(t *testing.T) (f *browseAPI, tryAgain func(), until func(string, func() bool)) {
	t.Helper()
	cloning, finish := make(chan struct{}), make(chan struct{})
	clones, cloneEnds := sync.OnceFunc(func() { close(cloning) }), sync.OnceFunc(func() { close(finish) })
	t.Cleanup(cloneEnds)
	f = vmCloneFixture(t, vmCloneHost{caps: func(c *terminalproto.Capabilities) { c.VMAgain = true }, guest: chatting, clone: func() terminalproto.Body {
		clones()
		<-finish
		return cloned("acme", "site")
	}})
	like, factory := f.savedLike(t, "acme/site"), f.srv.s.gafferProviders
	o, err := f.st.CreateGafferOutcomeFor(f.uid, store.GafferOutcome{ID: terminalbroker.ID(), Objective: "Ship it", EachInVM: true, ProjectID: like.ID, AgentID: f.agent, Dir: like.Dir, Tool: "opencode", Trust: true,
		Sessions: []store.GafferOutcomeSession{{Key: "a", Title: "Part", Prompt: "Do it.", RequestID: terminalbroker.ID()}}})
	if err != nil {
		t.Fatal(err)
	}
	read := func() store.GafferOutcome {
		t.Helper()
		o, err := f.st.GafferOutcomeFor(f.uid, o.ID)
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	stop := func() {
		t.Helper()
		if _, err := factory.StopOutcome(f.uid, o.ID, read().Revision); err != nil {
			t.Fatal(err)
		}
	}
	tryAgain = func() {
		t.Helper()
		if _, err := factory.RetryPipeline(f.uid, o.ID, "a", read().Revision); err != nil {
			t.Fatal(err)
		}
	}
	until = func(what string, there func() bool) {
		t.Helper()
		for deadline := time.Now().Add(15 * time.Second); !there(); time.Sleep(5 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("no %s: %+v", what, read().Sessions[0])
			}
		}
	}
	// Another try wakes the controller, which looks at a new outcome only every ten seconds.
	stop()
	tryAgain()
	select {
	case <-cloning:
	case <-time.After(15 * time.Second):
		t.Fatalf("no clone: %+v", read().Sessions[0])
	}
	stop()
	cloneEnds()
	until("microVM", func() bool { return read().Sessions[0].VM.State == "ready" })
	return f, tryAgain, until
}

func TestAVMMadeForAStoppedOutcomeIsKeptForAnotherTry(t *testing.T) {
	f, tryAgain, until := vmOfAStoppedOutcome(t)
	vm := f.onlyVM(t)
	name := f.vmAsked(t)
	f.srv.s.sweepTemporaryProjects(later())
	f.srv.s.sweepTemporaryProjects(later().Add(temporaryGrace))
	if ended := f.ended(); len(ended) != 1 || ended[0] != (terminalproto.VMEnd{Name: name, Keep: true}) || f.vmRecord(t, vm.ID).KeptBecause != vmKeptToRetry {
		t.Fatalf("the host was asked %+v, and the VM is %+v", ended, f.vmRecord(t, vm.ID))
	}
	f.peers[vm.ID].Close()
	<-f.peers[vm.ID].Done()
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		if op, ok := body.(terminalproto.VMMake); ok && op.Again {
			caps := repoCloneCaps()
			chatting(&caps)
			f.connect(t, vm.ID, caps)
		}
		return terminalproto.VMMakeResult{}
	})
	if len(f.createsSent()) != 0 {
		t.Fatalf("a session was started after the stop: %+v", f.createsSent())
	}
	tryAgain()
	until("session", func() bool { return len(f.createsSent()) > 0 })
	if sent := f.vmMakesSent(); len(sent) != 2 || sent[1] != (terminalproto.VMMake{Name: name, Again: true}) {
		t.Fatalf("the host was asked %+v", sent)
	}
	if sessions, err := f.st.TerminalSessionsFor(f.uid); err != nil || len(sessions) != 1 || sessions[0].AgentID != vm.ID {
		t.Fatalf("the sessions: %+v %v", sessions, err)
	}
}

// Destroyed since, by a person or by the scheduled clean-up, its VM is not there to go back to.
func TestAStoppedPipelineWhoseVMWentGetsAnother(t *testing.T) {
	f, tryAgain, until := vmOfAStoppedOutcome(t)
	gone := f.onlyVM(t)
	if why := f.srv.s.removeVM(f.uid, gone.ID, f.vmAsked(t), store.SyncAgent{ID: f.agent, Host: "studio"}); why != "" {
		t.Fatal(why)
	}
	tryAgain()
	until("session", func() bool { return len(f.createsSent()) > 0 })
	if sent := f.vmMakesSent(); len(sent) != 2 || sent[1].Again || sent[1].Name == sent[0].Name {
		t.Fatalf("the host was asked %+v", sent)
	}
	if sessions, err := f.st.TerminalSessionsFor(f.uid); err != nil || len(sessions) != 1 || sessions[0].AgentID != f.onlyVM(t).ID || sessions[0].AgentID == gone.ID {
		t.Fatalf("the sessions: %+v %v", sessions, err)
	}
}
