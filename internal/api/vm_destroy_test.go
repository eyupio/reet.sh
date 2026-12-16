package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func vmEndCaps() terminalproto.Capabilities {
	caps := browseCaps()
	caps.VMEnd = true
	return caps
}

// vmDestroyFixture is an account whose connected machine, studio, was
// enrolled as a machine that may host VMs is.
func vmDestroyFixture(t *testing.T, caps terminalproto.Capabilities) *browseAPI {
	t.Helper()
	f := browseAPIFixture(t, browseCaps())
	f.peers[f.agent].Close()
	if _, err := f.st.RevokeSyncAgent(f.uid, f.agent); err != nil {
		t.Fatal(err)
	}
	host, _, err := f.st.EnrollSyncAgentVia(f.uid, "studio", "test", "", store.EnrolledBySession)
	if err != nil {
		t.Fatal(err)
	}
	f.agent = host.ID
	f.connect(t, f.agent, caps)
	return f
}

// addVM enrols a VM under one of the fixture's machines.
func (f *browseAPI) addVM(t *testing.T, parent, name string) store.SyncAgent {
	t.Helper()
	code := terminalbroker.ID()
	if _, err := f.st.CreateVMEnrolCode(f.uid, parent, name, code, time.Now().Add(time.Minute).UnixMilli(), 8); err != nil {
		t.Fatal(err)
	}
	_, vm, _, _, err := f.st.EnrolWithCode(code, "the-guest", "test", "", "")
	if err != nil {
		t.Fatal(err)
	}
	return vm
}

// destroy asks, as the signed-in browser does, for a machine's record to be destroyed.
func (f *browseAPI) destroy(t *testing.T, id string) (int, map[string]any) {
	t.Helper()
	return f.control(t, id, "destroy")
}

// control asks, as the signed-in browser does, for action on one machine's record.
func (f *browseAPI) control(t *testing.T, id, action string) (int, map[string]any) {
	t.Helper()
	r := httptest.NewRequest("PATCH", "/api/v2/sync/agents", strings.NewReader(`{"id":"`+id+`","action":"`+action+`"}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://reet.example")
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: f.cookie})
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	out := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func (f *browseAPI) enrolled(t *testing.T) []string {
	t.Helper()
	agents, err := f.st.SyncAgentsWithVMsFor(f.uid)
	if err != nil {
		t.Fatal(err)
	}
	var hosts []string
	for _, a := range agents {
		hosts = append(hosts, a.Host)
	}
	return hosts
}

func TestAVMIsDestroyedOnItsHostAndForgotten(t *testing.T) {
	f := vmDestroyFixture(t, vmEndCaps())
	vm, other := f.addVM(t, f.agent, "vm-1"), f.addVM(t, f.agent, "vm-2")
	record, _ := f.st.BeginRemoteConnectionFor(f.uid, vm.ID, terminalbroker.ID(), worktreeCaps("claude"))
	p, err := f.srv.s.terminals.Connect(f.uid, vm.ID, record.Generation, true, func(context.Context, terminalproto.Message) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	f.answering(func(terminalproto.Body) terminalproto.Body { return terminalproto.VMEndResult{} })
	code, out := f.destroy(t, vm.ID)
	if code != 200 || out["agents"] == nil {
		t.Fatal(code, out)
	}
	// The host is asked for the VM by its own name, and to delete it.
	if sent := f.sentRequests(); !reflect.DeepEqual(sent, []terminalproto.Body{terminalproto.VMEnd{Name: "vm-1"}}) {
		t.Fatalf("the host was asked %+v", sent)
	}
	if got := f.enrolled(t); !reflect.DeepEqual(got, []string{"studio", other.Host}) {
		t.Fatalf("still enrolled: %v", got)
	}
	select {
	case <-p.Done():
	default:
		t.Error("the VM's control connection is still open")
	}
	events := worktreeEvents(t, f.st, f.uid, "vm-destroy")
	if len(events) != 1 || !strings.Contains(events[0].Detail, `"vm":"vm-1"`) || !strings.Contains(events[0].Detail, `"host":"studio"`) {
		t.Fatalf("the record of it: %+v", events)
	}
	// And the name is free for a new VM.
	f.addVM(t, f.agent, "vm-1")
}

func TestAVMIsKeptWhenItsHostCannotDestroyIt(t *testing.T) {
	const byHand = " Run reet agent vm destroy vm-1 --confirm on it."
	answer := func(body terminalproto.Body) func(*browseAPI) {
		return func(f *browseAPI) { f.answering(func(terminalproto.Body) terminalproto.Body { return body }) }
	}
	for name, tc := range map[string]struct {
		caps terminalproto.Capabilities
		edit func(*browseAPI)
		want string
		sent int
	}{
		"not connected": {vmEndCaps(), func(f *browseAPI) { f.peers[f.agent].Close() },
			"studio is not connected, so vm-1 cannot be destroyed from here. Connect it, or run reet agent vm destroy vm-1 --confirm on it.", 0},
		"locked": {vmEndCaps(), answer(terminalproto.Result{Code: terminalproto.Locked}),
			"studio is locked. Unlock it on the machine first.", 1},
		"an older reet, or terminal access off": {browseCaps(), func(*browseAPI) {},
			"studio cannot destroy a VM from here: its reet is from before this, or terminal access is off on it." + byHand, 0},
		"terminal access turned off since": {vmEndCaps(), answer(terminalproto.VMEndResult{Reason: terminalproto.VMMakeDenied}),
			"studio cannot destroy a VM from here: its reet is from before this, or terminal access is off on it." + byHand, 1},
		"busy": {vmEndCaps(), answer(terminalproto.VMEndResult{Reason: terminalproto.VMMakeBusy}),
			"studio is busy with another VM. Try again in a moment.", 1},
		"failed": {vmEndCaps(), answer(terminalproto.VMEndResult{Reason: terminalproto.VMMakeFailed, Detail: "This machine is locked. Run reet agent unlock first."}),
			"studio could not destroy vm-1. This machine is locked. Run reet agent unlock first.", 1},
		"timed out": {vmEndCaps(), answer(terminalproto.VMEndResult{Reason: terminalproto.VMMakeTimedOut}),
			"studio did not answer in time, so vm-1 may or may not be gone. Try again.", 1},
		// Asked, and nothing came back: the VM may be gone, so "not connected" would be untrue.
		"never answers": {vmEndCaps(), func(f *browseAPI) {
			ordinary := terminalbroker.VMEndCallTimeout
			terminalbroker.VMEndCallTimeout = 100 * time.Millisecond
			t.Cleanup(func() { terminalbroker.VMEndCallTimeout = ordinary })
			f.answering(func(terminalproto.Body) terminalproto.Body { return nil })
		}, "studio did not answer in time, so vm-1 may or may not be gone. Try again.", 1},
		// Connected, with terminal access off on it: it is not asked, and is not said to be away.
		"connected with terminal access off": {vmEndCaps(), func(f *browseAPI) {
			f.peers[f.agent].Close()
			off := browseCaps()
			off.TerminalEnabled, off.Readiness = false, terminalproto.DisabledLocally
			record, err := f.st.BeginRemoteConnectionFor(f.uid, f.agent, terminalbroker.ID(), off)
			if err != nil {
				panic(err)
			}
			if _, err := f.srv.s.terminals.Connect(f.uid, f.agent, record.Generation, false, func(context.Context, terminalproto.Message) error { return nil }); err != nil {
				panic(err)
			}
		}, "studio cannot destroy a VM from here: its reet is from before this, or terminal access is off on it." + byHand, 0},
		"an answer to another question": {vmEndCaps(), answer(terminalproto.BranchesResult{Current: "main", Default: "main", Branches: []string{"main"}}),
			"studio did not answer in time, so vm-1 may or may not be gone. Try again.", 1},
	} {
		t.Run(name, func(t *testing.T) {
			f := vmDestroyFixture(t, tc.caps)
			vm := f.addVM(t, f.agent, "vm-1")
			tc.edit(f)
			code, out := f.destroy(t, vm.ID)
			if code != 409 || out["error"] != tc.want {
				t.Fatalf("%d %q", code, out["error"])
			}
			if got := f.enrolled(t); !reflect.DeepEqual(got, []string{"studio", "vm-1.studio"}) {
				t.Fatalf("enrolled after: %v", got)
			}
			if len(f.sentRequests()) != tc.sent || len(worktreeEvents(t, f.st, f.uid, "vm-destroy")) != 0 {
				t.Fatalf("sent %v, recorded %v", f.sentRequests(), worktreeEvents(t, f.st, f.uid, "vm-destroy"))
			}
		})
	}
}

// Destroying is for a VM. A machine is revoked or forgotten, which deletes nothing on it.
func TestOnlyAVMIsDestroyed(t *testing.T) {
	f := vmDestroyFixture(t, vmEndCaps())
	f.addVM(t, f.agent, "vm-1")
	for _, id := range []string{f.agent, "not-a-machine-of-this-account", ""} {
		if code, out := f.destroy(t, id); code != 400 || out["error"] != "Only a VM can be destroyed from here." {
			t.Fatalf("%q: %d %v", id, code, out)
		}
	}
	if len(f.sentRequests()) != 0 || len(f.enrolled(t)) != 2 {
		t.Fatal("something was sent or removed", f.sentRequests(), f.enrolled(t))
	}
}

// A personal API token makes no machine act: it opens no terminal and clones
// nothing, and it deletes no VM's disk either.
func TestAVMIsDestroyedOnlyFromASignedInBrowser(t *testing.T) {
	f := vmDestroyFixture(t, vmEndCaps())
	vm := f.addVM(t, f.agent, "vm-1")
	f.answering(func(terminalproto.Body) terminalproto.Body { return terminalproto.VMEndResult{} })
	for name, dress := range map[string]func(*http.Request){
		"a token": func(r *http.Request) { r.Header.Set("Authorization", "Bearer fixture-owner") },
		"another site": func(r *http.Request) {
			r.Header.Set("Origin", "https://elsewhere.example")
			r.AddCookie(&http.Cookie{Name: sessionCookie, Value: f.cookie})
		},
	} {
		r := httptest.NewRequest("PATCH", "/api/v2/sync/agents", strings.NewReader(`{"id":"`+vm.ID+`","action":"destroy"}`))
		r.Header.Set("Content-Type", "application/json")
		dress(r)
		w := httptest.NewRecorder()
		f.srv.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("the host was asked %+v", sent)
	}
	if got := f.enrolled(t); !reflect.DeepEqual(got, []string{"studio", vm.Host}) {
		t.Fatalf("enrolled: %v", got)
	}
}
