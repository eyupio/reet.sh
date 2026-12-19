package api

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// destroyedVM is a VM that ran one session, in a worktree, and was then destroyed on its host.
func destroyedVM(t *testing.T) (f *browseAPI, vm store.SyncAgent, session store.TerminalSession, page map[string]any) {
	t.Helper()
	f = vmDestroyFixture(t, vmEndCaps())
	vm = f.addVM(t, f.agent, "vm-1")
	record, _ := f.st.BeginRemoteConnectionFor(f.uid, vm.ID, terminalbroker.ID(), worktreeCaps("claude"))
	if _, err := f.srv.s.terminals.Connect(f.uid, vm.ID, record.Generation, true, func(context.Context, terminalproto.Message) error { return nil }); err != nil {
		t.Fatal(err)
	}
	f.openSession(t, vm.ID, "/home/ubuntu/site", terminalproto.Running, worktreeTestPath)
	sessions, err := f.st.TerminalSessionsFor(f.uid)
	if err != nil || len(sessions) != 1 {
		t.Fatal(sessions, err)
	}
	session = sessions[0]
	if err := f.st.AppendTerminalChatEventFor(f.uid, session.ID, 1, 1, []byte(`{"kind":"text"}`)); err != nil {
		t.Fatal(err)
	}
	f.answering(func(terminalproto.Body) terminalproto.Body { return terminalproto.VMEndResult{} })
	code, page := f.destroy(t, vm.ID)
	if code != 200 {
		t.Fatal(code, page)
	}
	return f, vm, session, page
}

func TestDestroyingAVMKeepsWhatItsSessionsSaid(t *testing.T) {
	f, vm, session, page := destroyedVM(t)
	got, err := f.st.TerminalSessionFor(f.uid, session.ID)
	if err != nil || got.State != terminalproto.Ended {
		t.Fatalf("the session: %+v %v", got, err)
	}
	if events, err := f.st.TerminalChatEventsFor(f.uid, session.ID); err != nil || len(events) != 1 {
		t.Fatalf("its transcript: %v %v", events, err)
	}
	// It is no longer one of the host's VMs, and no machine either.
	if !reflect.DeepEqual(page["vms"], []any{}) || len(page["agents"].([]any)) != 1 {
		t.Fatalf("the machines page: %v", page)
	}
	if f.srv.s.terminals.Ready(f.uid, vm.ID) {
		t.Error("the VM's connection is still open")
	}
	if events := worktreeEvents(t, f.st, f.uid, "vm-destroy"); len(events) != 1 {
		t.Fatalf("the record of it: %+v", events)
	}
	// Asked again, it is not a VM any more, and its host is not asked.
	if code, out := f.destroy(t, vm.ID); code != 400 || out["error"] != "Only a VM can be destroyed from here." {
		t.Fatal(code, out)
	}
	if sent := f.sentRequests(); len(sent) != 1 {
		t.Fatalf("the host was asked %+v", sent)
	}
}

func TestNothingStartsOnADestroyedVM(t *testing.T) {
	f, vm, session, _ := destroyedVM(t)
	want := "vm-1.studio was destroyed, so nothing can start on it. What its sessions said is still here to read."
	code, out := f.post(t, f.cookie, "/api/v2/terminal/sessions", `{"agentId":"`+vm.ID+`","requestId":"`+terminalbroker.ID()+`","cols":80,"rows":24,"tool":"claude","dir":"/home/ubuntu/site"}`)
	if code != 409 || out["code"] != "vm_destroyed" || out["error"] != want {
		t.Errorf("a new session: %d %v", code, out)
	}
	code, out = f.post(t, f.cookie, "/api/v2/terminal/sessions/"+session.ID+"/reattach", `{}`)
	if code != 409 || out["code"] != "vm_destroyed" || out["error"] != want {
		t.Errorf("continuing its chat: %d %v", code, out)
	}
	// A machine that is only offline is not told it was destroyed.
	f.peers[f.agent].Close()
	code, out = f.post(t, f.cookie, "/api/v2/terminal/sessions", `{"agentId":"`+f.agent+`","requestId":"`+terminalbroker.ID()+`","cols":80,"rows":24}`)
	if out["code"] == "vm_destroyed" || strings.Contains(out["error"].(string), "destroyed") {
		t.Errorf("an offline machine: %d %v", code, out)
	}
}

// Its worktree went with its disk, so nothing is left to ask the VM for before the session can go.
func TestASessionOfADestroyedVMCanBeArchived(t *testing.T) {
	f, vm, session, _ := destroyedVM(t)
	if code, out := f.post(t, f.cookie, "/api/v2/terminal/sessions/"+session.ID+"/archive", `{}`); code != 200 {
		t.Fatal(code, out)
	}
	for _, a := range f.enrolled(t) {
		if a == vm.Host {
			t.Fatalf("the VM's record stayed with nothing left to open: %v", f.enrolled(t))
		}
	}
}

// Gaffer's tool refuses a destroyed VM with the reason, by id or by name, and sends nothing.
func TestGafferCannotStartOnADestroyedVM(t *testing.T) {
	f, vm, _, _ := destroyedVM(t)
	for _, machine := range []string{vm.ID, vm.Host} {
		_, err := f.srv.s.gafferStartAgentSession(context.Background(), f.uid, map[string]any{"machine": machine, "agent": "claude", "prompt": "Hello"})
		if err == nil || !strings.Contains(err.Error(), "was destroyed") || !strings.Contains(err.Error(), "Nothing was started.") {
			t.Fatalf("starting on %s: %v", machine, err)
		}
	}
}

// A Factory stage on a destroyed VM is refused with the reason, as a start that
// surely did not happen, not as a machine that did not answer.
func TestAFactoryStageCannotStartOnADestroyedVM(t *testing.T) {
	f, vm, _, _ := destroyedVM(t)
	_, _, err := outcomeStarter{s: f.srv.s}.StartOutcomeSession(context.Background(), f.uid, gaffer.OutcomeLaunch{AgentID: vm.ID, RequestID: terminalbroker.ID(), Title: "Export API · Code", Tool: "claude", Prompt: "Add the export."})
	if err == nil || !strings.Contains(err.Error(), "was destroyed") || errors.Is(err, gaffer.ErrLaunchUnknown) {
		t.Fatalf("a stage on a destroyed VM: %v", err)
	}
}
