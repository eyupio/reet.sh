package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// start asks, as the signed-in browser does, for a shell on a machine.
func (f *browseAPI) start(t *testing.T, agent string, extra ...map[string]any) (int, map[string]any) {
	t.Helper()
	var more map[string]any
	if len(extra) > 0 {
		more = extra[0]
	}
	body, _ := json.Marshal(launchBody(agent, strings.Repeat("a", 32), more))
	return f.ask(t, "POST", "/api/v2/terminal/sessions", string(body))
}

func (f *browseAPI) ask(t *testing.T, method, path, body string) (int, map[string]any) {
	t.Helper()
	return f.askWithin(t, t.Context(), method, path, body)
}

// askWithin is ask by a browser that gives up when ctx ends.
func (f *browseAPI) askWithin(t *testing.T, ctx context.Context, method, path, body string) (int, map[string]any) {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://reet.example")
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: f.cookie})
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	out := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

// A session asked for on a kept VM starts the VM again first, and goes on once the VM's own agent is back.
func TestAStartOnAKeptVMStartsItAgain(t *testing.T) {
	f, vm, _ := keptVM(t, vmAgainCaps())
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		if _, ok := body.(terminalproto.VMMake); ok {
			f.connect(t, vm.ID, cloneRemoveCaps()) // its own agent comes back as the VM boots
		}
		return terminalproto.VMMakeResult{}
	})
	// The page is told the VM is kept, so it offers to continue a session there though the VM is not connected.
	if _, list := f.ask(t, "GET", "/api/v2/terminal/machines", ""); len(list["vms"].([]any)) != 1 || list["vms"].([]any)[0].(map[string]any)["kept"] != true {
		t.Fatalf("the list: %v", list["vms"])
	}
	code, out := f.start(t, vm.ID)
	if _, list := f.ask(t, "GET", "/api/v2/terminal/machines", ""); list["vms"].([]any)[0].(map[string]any)["kept"] != nil {
		t.Fatalf("the list afterwards: %v", list["vms"])
	}
	// The fixture's VM answers no create, so the session is asked for and no more: that it was is the point.
	if sessions, _ := f.st.TerminalSessionsFor(f.uid); out["code"] == "vm_not_started" || len(sessions) != 1 {
		t.Fatal(code, out, sessions)
	}
	if sent := f.vmMakesSent(); len(sent) != 1 || sent[0] != (terminalproto.VMMake{Name: "vm-1", Again: true}) {
		t.Fatalf("the host was asked %+v", f.sentRequests())
	}
	if got := f.vmRecord(t, vm.ID); got.KeptAt != 0 {
		t.Fatalf("the VM's record: %+v", got)
	}
	if rows := projectEvents(t, f.st, f.uid, "vm-start"); len(rows) != 1 || rows[0]["vm"] != "vm-1" {
		t.Fatalf("the record of it: %v", rows)
	}
	if !f.srv.s.terminals.Ready(f.uid, vm.ID) {
		t.Fatal("the start did not wait for the VM")
	}
}

// A kept VM whose host cannot start it says why, starts nothing and stays kept.
func TestAStartOnAKeptVMThatCannotStartSaysWhy(t *testing.T) {
	f, vm, _ := keptVM(t, vmEndCaps())
	code, out := f.start(t, vm.ID)
	want := "studio cannot start a VM from here: its reet is from before this, VMs are off on it, or terminal access is off. Run reet agent vm start vm-1 on it."
	if code != 409 || out["code"] != "vm_not_started" || out["error"] != want {
		t.Fatal(code, out)
	}
	if f.vmRecord(t, vm.ID).KeptAt == 0 {
		t.Fatal("a VM that was not started is no longer called kept")
	}
	if sessions, _ := f.st.TerminalSessionsFor(f.uid); len(sessions) != 0 {
		t.Fatalf("a refusal started %d sessions", len(sessions))
	}
}

// A machine, and a VM that runs, are asked nothing extra.
func TestAStartElsewhereStartsNoVM(t *testing.T) {
	f, vm, _ := vmHoldingWork(t, vmAgainCaps(), terminalproto.VMEndResult{})
	for _, id := range []string{vm.ID, f.agent} {
		if _, out := f.start(t, id); out["code"] == "vm_not_started" {
			t.Fatal(id, out)
		}
	}
	if len(f.vmMakesSent()) != 0 {
		t.Fatalf("a host was asked %+v", f.sentRequests())
	}
}

// A start that is refused for its project leaves the VM shut down: nothing is booted for a session that cannot be.
func TestAStartRefusedForItsProjectLeavesTheVMKept(t *testing.T) {
	f, vm, p := keptVM(t, vmAgainCaps())
	asked := len(f.sentRequests())
	code, out := f.start(t, vm.ID, map[string]any{"projectId": p.ID, "dir": "/home/tester/elsewhere"})
	if code < 400 || out["code"] == "vm_not_started" {
		t.Fatal(code, out)
	}
	if len(f.sentRequests()) != asked || f.vmRecord(t, vm.ID).KeptAt == 0 {
		t.Fatalf("the VM was started for it: %+v", f.sentRequests()[asked:])
	}
}

// A VM that boots and has not connected when the browser gives up is still called kept, so asking again asks its
// host again and waits again, and Machines still offers to start it.
func TestAKeptVMThatHasNotConnectedYetIsStillKept(t *testing.T) {
	f, vm, _ := keptVM(t, vmAgainCaps())
	// It gives up as the host is asked: any sooner and it might never have asked.
	ctx, giveUp := context.WithCancel(t.Context())
	defer giveUp()
	f.answering(func(terminalproto.Body) terminalproto.Body { giveUp(); return terminalproto.VMMakeResult{} })
	body, _ := json.Marshal(launchBody(vm.ID, strings.Repeat("a", 32), nil))
	code, out := f.askWithin(t, ctx, "POST", "/api/v2/terminal/sessions", string(body))
	if code != 409 || out["error"] != "vm-1 was started again on studio and has not connected yet. Try again in a moment." {
		t.Fatal(code, out)
	}
	if f.vmRecord(t, vm.ID).KeptAt == 0 || len(projectEvents(t, f.st, f.uid, "vm-start")) != 0 {
		t.Fatal("a VM that has not come back is no longer called kept")
	}
	f.connect(t, vm.ID, cloneRemoveCaps())
	if _, out := f.start(t, vm.ID); out["code"] == "vm_not_started" {
		t.Fatal(out)
	}
	if sessions, _ := f.st.TerminalSessionsFor(f.uid); len(sessions) != 1 {
		t.Fatal("the session was not asked for once the VM was back")
	}
	if f.vmRecord(t, vm.ID).KeptAt != 0 || len(f.vmMakesSent()) != 2 {
		t.Fatalf("asked %+v", f.vmMakesSent())
	}
}

// A run whose project is in a kept VM starts the VM again before it sends the member, and starts it once however
// many members ask.
func TestARunInAKeptVMStartsItAgain(t *testing.T) {
	f, vm, p := keptVM(t, vmAgainCaps())
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		if _, ok := body.(terminalproto.VMMake); ok {
			f.connect(t, vm.ID, cloneRemoveCaps())
		}
		return terminalproto.VMMakeResult{}
	})
	second, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: vm.ID, Dir: p.Dir + "-two", IsRepo: true})
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"requestId": terminalbroker.ID(), "projectIds": []string{p.ID, second.ID}, "tool": "claude", "model": "", "effort": "", "prompt": "Say hello", "worktree": false})
	if code, out := f.ask(t, "POST", "/api/v2/folder-projects/runs", string(body)); code != 201 {
		t.Fatal(code, out)
	}
	deadline := time.Now().Add(10 * time.Second)
	for f.vmRecord(t, vm.ID).KeptAt != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("the run did not start the VM: asked %+v", f.sentRequests())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if sent := f.vmMakesSent(); len(sent) != 1 || sent[0] != (terminalproto.VMMake{Name: "vm-1", Again: true}) {
		t.Fatalf("the host was asked %+v", sent)
	}
}

// Two asks to wake one kept VM at once start it once: the second finds it back.
func TestTwoWakesOfOneKeptVMStartItOnce(t *testing.T) {
	f, vm, _ := keptVM(t, vmAgainCaps())
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		if _, ok := body.(terminalproto.VMMake); ok {
			time.Sleep(50 * time.Millisecond)
			f.connect(t, vm.ID, cloneRemoveCaps())
		}
		return terminalproto.VMMakeResult{}
	})
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, sentence := f.srv.s.wakeKeptVM(t.Context(), f.uid, vm.ID); sentence != "" {
				t.Error(sentence)
			}
		}()
	}
	wg.Wait()
	if sent := f.vmMakesSent(); len(sent) != 1 {
		t.Fatalf("the host was asked %+v", sent)
	}
}

// A Factory stage started in a kept VM starts the VM again first, as a session started there does.
func TestAFactoryStageInAKeptVMStartsItAgain(t *testing.T) {
	f, vm, _ := keptVM(t, vmAgainCaps())
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		if _, ok := body.(terminalproto.VMMake); ok {
			f.connect(t, vm.ID, cloneRemoveCaps())
		}
		return terminalproto.VMMakeResult{}
	})
	_, _, _ = outcomeStarter{f.srv.s}.StartOutcomeSession(t.Context(), f.uid, gaffer.OutcomeLaunch{
		AgentID: vm.ID, RequestID: terminalbroker.ID(), Title: "Export API", Tool: "claude", Dir: "/tmp", Prompt: "Add the export.",
	})
	if sent := f.vmMakesSent(); len(sent) != 1 || sent[0] != (terminalproto.VMMake{Name: "vm-1", Again: true}) {
		t.Fatalf("the host was asked %+v", sent)
	}
	if f.vmRecord(t, vm.ID).KeptAt != 0 {
		t.Fatal("the VM is still called kept")
	}
}
