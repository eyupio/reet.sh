package api

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
)

func enrolTestVM(t *testing.T, st *store.Store, uid int64, parent string) store.SyncAgent {
	t.Helper()
	if _, err := st.CreateVMEnrolCode(uid, parent, "vm-1", "vm-code", time.Now().Add(time.Minute).UnixMilli(), 8); err != nil {
		t.Fatal(err)
	}
	_, vm, _, _, err := st.EnrolWithCode("vm-code", "guest", "test", "", "")
	if err != nil {
		t.Fatal(err)
	}
	return vm
}

// Gaffer finds a VM by its id as it finds a machine, until the VM is destroyed.
func TestGafferFindsAVMUntilItIsDestroyed(t *testing.T) {
	t.Parallel()
	s, srv, owner, user := factoryMCPServer(t)
	if code, body := gafferClient(t, owner, srv, "PUT", "/api/v2/gaffer/tools", `{"modes":{"`+gafferStartSessionTool+`":"ask"}}`); code != 200 {
		t.Fatalf("choose the tool: %d %s", code, body)
	}
	if err := s.st.CreateEnrolCode(user.ID, "host-code", time.Now().Add(time.Minute).UnixMilli(), 20); err != nil {
		t.Fatal(err)
	}
	_, parent, _, _, err := s.st.EnrolWithCode("host-code", "workbench", "test", "", "")
	if err != nil {
		t.Fatal(err)
	}
	vm := enrolTestVM(t, s.st, user.ID, parent.ID)
	args := json.RawMessage(`{"machine":"` + vm.ID + `","agent":"opencode","prompt":"Hi","request_id":"` + strings.Repeat("e", 32) + `"}`)
	host := gafferToolHost{s}
	// A VM is found, and refused with the machine to start on instead: a session in a VM is started from its machine.
	if _, err := host.CallGafferTool(context.Background(), user.ID, gafferStartSessionTool, args); err == nil || !strings.Contains(err.Error(), "is a reet microVM. Start on workbench instead.") {
		t.Fatalf("a VM: %v", err)
	}
	if err := s.st.MarkVMGone(user.ID, vm.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := host.CallGafferTool(context.Background(), user.ID, gafferStartSessionTool, args); err == nil || !strings.Contains(err.Error(), "No machine of yours") {
		t.Fatalf("a destroyed VM: %v", err)
	}
}

// A backlog item can be written for a folder in a VM, and not for a VM that was destroyed.
func TestABacklogItemCanNameAVMUntilItIsDestroyed(t *testing.T) {
	f := projectFixture(t)
	vm := enrolTestVM(t, f.st, f.uid, f.agent.ID)
	input := map[string]any{"title": "Polish the board", "prompt": "Make the filters clearer", "agentId": vm.ID, "projectId": "", "dir": "/home/tester/site", "tool": "claude", "model": "sonnet", "effort": "", "images": []any{}, "version": 0}
	if code, _, raw := f.do(t, f.cookie, "POST", "/api/v2/session-backlog", input); code != 201 {
		t.Fatalf("a VM: %d %s", code, raw)
	}
	if err := f.st.MarkVMGone(f.uid, vm.ID); err != nil {
		t.Fatal(err)
	}
	if code, _, raw := f.do(t, f.cookie, "POST", "/api/v2/session-backlog", input); code != 400 && code != 422 {
		t.Fatalf("a destroyed VM: %d %s", code, raw)
	}
}
