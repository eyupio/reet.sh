package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/notify"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// vmOf enrols a VM named vm-1 under host, which must be enrolled by code.
func vmOf(t *testing.T, st *store.Store, uid int64, host store.SyncAgent) store.SyncAgent {
	t.Helper()
	if _, err := st.CreateVMEnrolCode(uid, host.ID, "vm-1", "vm-code-"+host.ID, time.Now().Add(time.Minute).UnixMilli(), 8); err != nil {
		t.Fatal(err)
	}
	_, vm, _, _, err := st.EnrolWithCode("vm-code-"+host.ID, "guest", "test", "", "")
	if err != nil {
		t.Fatal(err)
	}
	return vm
}

// asBrowser sends a signed-in browser's request and returns the status and body.
func asBrowser(srv *Server, cookie, method, path, body string) (int, string) {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://reet.example")
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

// What lists machines leaves a VM out, and what finds one record by its id
// still finds a VM's.
func TestALookupByIdStillFindsAVM(t *testing.T) {
	srv, st, host, _, _ := privateFixture(t, AuthAccounts, "")
	uid, _ := st.DefaultOwner()
	cookie := terminalLogin(t, st, uid)
	vm := vmOf(t, st, uid, host)
	if vm.Host != "vm-1.laptop" {
		t.Fatalf("the VM is named %q", vm.Host)
	}
	if code, body := asBrowser(srv, cookie, "GET", "/api/v2/machines/health", ""); code != 200 || !strings.Contains(body, host.ID) || strings.Contains(body, vm.ID) {
		t.Errorf("health: %d, wants the host and not its VM: %s", code, body)
	}
	// The machines a start may choose from name the host and not its VM, which is listed apart.
	var list struct {
		Machines json.RawMessage `json:"machines"`
	}
	code, body := asBrowser(srv, cookie, "GET", "/api/v2/terminal/machines", "")
	if err := json.Unmarshal([]byte(body), &list); code != 200 || err != nil || !strings.Contains(string(list.Machines), host.ID) || strings.Contains(string(list.Machines), vm.ID) {
		t.Errorf("machines: %d %v, wants the host and not its VM: %s", code, err, body)
	}

	// What names one session's machine still names a VM.
	if got := srv.s.machineHost(uid, vm.ID); got != "vm-1.laptop" {
		t.Errorf("a session's machine: %q", got)
	}
	if got, err := srv.s.resolvedMachineHost(uid, vm.ID); err != nil || got != "vm-1.laptop" {
		t.Errorf("a session's machine, resolved: %q %v", got, err)
	}
	if got, err := srv.s.agentMachine(uid, vm.ID); err != nil || got != "vm-1.laptop" {
		t.Errorf("a skill's machine: %q %v", got, err)
	}

	// A VM that stays away is not reported as a machine offline.
	srv.s.notify = &notify.Service{Store: st}
	if _, err := st.BeginRemoteConnectionFor(uid, vm.ID, terminalbroker.ID(), terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "test", TerminalEnabled: true, TerminalControl: true, HealthEnabled: true, Readiness: terminalproto.Ready}); err != nil {
		t.Fatal(err)
	}
	at := time.Now()
	srv.s.machineDisconnected(uid, vm.ID, at)
	if srv.s.machineStillOffline(uid, vm.ID, at, at.Add(machineOfflineAfter)) {
		t.Error("a VM that stayed away was reported as a machine offline")
	}

	// Removing a VM by its id is recorded with its name.
	if code, body := asBrowser(srv, cookie, "PATCH", "/api/v2/sync/agents", `{"id":"`+vm.ID+`","action":"revoke"}`); code != 200 {
		t.Fatalf("removing the VM: %d %s", code, body)
	}
	events, _ := st.ListEventsFor(uid, 50, "")
	recorded := false
	for _, ev := range events {
		if ev.Action == "sync-agent-control" && strings.Contains(ev.Detail, vm.ID) {
			var detail map[string]string
			_ = json.Unmarshal([]byte(ev.Detail), &detail)
			recorded = detail["host"] == "vm-1.laptop" && detail["action"] == "revoke"
		}
	}
	if !recorded {
		t.Errorf("removing a VM left no record of it: %+v", events)
	}
}

func TestDeletingAnAccountCutsItsVMs(t *testing.T) {
	srv, st, _, _, _ := privateFixture(t, AuthAccounts, "")
	owner, _ := st.DefaultOwner()
	hash, _ := auth.HashPassword("long-enough-password")
	sam, err := st.CreateUser("sam@example.com", "Sam", "member", hash)
	if err != nil {
		t.Fatal(err)
	}
	host, _, err := st.EnrollSyncAgentVia(sam.ID, "sam-box", "test", "", store.EnrolledByCode)
	if err != nil {
		t.Fatal(err)
	}
	vm := vmOf(t, st, sam.ID, host)
	record, _ := st.BeginRemoteConnectionFor(sam.ID, vm.ID, terminalbroker.ID(), worktreeCaps("claude"))
	p, err := srv.s.terminals.Connect(sam.ID, vm.ID, record.Generation, true, func(context.Context, terminalproto.Message) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if code, body := asBrowser(srv, terminalLogin(t, st, owner), "DELETE", "/api/v2/admin/users?id="+strconv.FormatInt(sam.ID, 10), ""); code != 204 {
		t.Fatalf("deleting the account: %d %s", code, body)
	}
	select {
	case <-p.Done():
	default:
		t.Error("the VM's connection outlived its account")
	}
}

func TestAVMIsNotOfferedWhatAMachineIs(t *testing.T) {
	srv, st, host, _, _ := privateFixture(t, AuthAccounts, "")
	uid, _ := st.DefaultOwner()
	cookie := terminalLogin(t, st, uid)
	vm := vmOf(t, st, uid, host)
	policy := `{"agentId":"` + vm.ID + `","expected":"` + string(vm.SkillPolicy) + `","policy":"` + string(store.SkillPolicyBackup) + `"}`
	if code, body := asBrowser(srv, cookie, "PATCH", "/api/v2/sync/skills/policy", policy); code != 409 || !strings.Contains(body, "A VM takes its skill mode from its host.") {
		t.Errorf("a VM's own skill mode: %d %s", code, body)
	}
	if code, body := asBrowser(srv, cookie, "POST", "/api/v2/machines/merge", `{"from":"vm-1.laptop","to":"other"}`); code < 400 || code >= 500 || !strings.Contains(body, "is a VM") {
		t.Errorf("merging a VM's name: %d %s", code, body)
	}
	if code, body := asBrowser(srv, cookie, "POST", "/api/v2/sync/skills/core-add", `{"agentId":"`+vm.ID+`","reportedAt":1,"choices":[]}`); code != 404 {
		t.Errorf("a Core addition for a VM: %d %s", code, body)
	}
	restore := `{"agentId":"` + vm.ID + `","updateId":"AAAAAAAAAAAAAAAAAAAAAAAAAA","name":"helper","revision":"` + strings.Repeat("a", 32) + `","fromRevision":"` + strings.Repeat("b", 32) + `","version":1,"reportedAt":1}`
	if code, body := asBrowser(srv, cookie, "POST", "/api/v2/sync/skills/core-restore", restore); code != 404 {
		t.Errorf("a restore for a VM: %d %s", code, body)
	}
	if code, body := asBrowser(srv, cookie, "GET", "/api/v2/sync/skills/core-restore?agentId="+vm.ID, ""); code != 200 || strings.TrimSpace(body) != "null" {
		t.Errorf("a refused restore left a VM a receipt: %d %s", code, body)
	}
	if all, _ := st.SyncAgentsWithVMsFor(uid); len(all) != 2 || all[0].Host != "laptop" || all[1].Host != "vm-1.laptop" || all[1].SkillPolicy != vm.SkillPolicy {
		t.Errorf("after four refusals: %+v", all)
	}
}

func TestTheSyncStateListsVMsApartFromMachines(t *testing.T) {
	srv, st, host, _, _ := privateFixture(t, AuthAccounts, "")
	uid, _ := st.DefaultOwner()
	cookie := terminalLogin(t, st, uid)
	read := func() (agents, vms []store.SyncAgent) {
		t.Helper()
		code, body := asBrowser(srv, cookie, "GET", "/api/v2/sync", "")
		var out struct {
			Agents []store.SyncAgent `json:"agents"`
			VMs    []store.SyncAgent `json:"vms"`
		}
		if code != 200 || json.Unmarshal([]byte(body), &out) != nil || out.VMs == nil {
			t.Fatalf("the sync state: %d %s", code, body)
		}
		return out.Agents, out.VMs
	}
	if agents, vms := read(); len(agents) != 1 || len(vms) != 0 {
		t.Fatalf("before any VM: %+v %+v", agents, vms)
	}
	vm := vmOf(t, st, uid, host)
	agents, vms := read()
	if len(agents) != 1 || agents[0].ID != host.ID || len(vms) != 1 || vms[0].ID != vm.ID || vms[0].ParentID != host.ID || vms[0].Host != "vm-1.laptop" {
		t.Fatalf("with a VM: machines %+v, VMs %+v", agents, vms)
	}
}

// The pages that name a session's machine read VMs from a list of their own,
// so that nothing that offers machines offers a VM.
func TestTheMachineListNamesVMsApart(t *testing.T) {
	srv, st, host, _, _ := privateFixture(t, AuthAccounts, "")
	uid, _ := st.DefaultOwner()
	cookie := terminalLogin(t, st, uid)
	type item struct {
		AgentID  string `json:"agentId"`
		Host     string `json:"host"`
		ParentID string `json:"parentId"`
		Ready    bool   `json:"ready"`
		Gone     bool   `json:"gone"`
	}
	read := func() (machines, vms []item, body string) {
		t.Helper()
		var got struct {
			Machines []item `json:"machines"`
			VMs      []item `json:"vms"`
		}
		code, body := asBrowser(srv, cookie, "GET", "/api/v2/terminal/machines", "")
		if err := json.Unmarshal([]byte(body), &got); code != 200 || err != nil {
			t.Fatalf("%d %v: %s", code, err, body)
		}
		return got.Machines, got.VMs, body
	}
	if _, _, body := read(); !strings.Contains(body, `"vms":[]`) {
		t.Fatalf("with no VM: %s", body)
	}

	vm := vmOf(t, st, uid, host)
	machines, vms, body := read()
	if len(machines) != 1 || machines[0].AgentID != host.ID {
		t.Errorf("the machines: %s", body)
	}
	if len(vms) != 1 || vms[0] != (item{vm.ID, "vm-1.laptop", host.ID, false, false}) {
		t.Fatalf("the VMs: %s", body)
	}

	// A destroyed VM with a session to read keeps its record, and the list says it is gone.
	c, err := st.BeginRemoteConnectionFor(uid, vm.ID, terminalbroker.ID(), terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "test", TerminalEnabled: true, TerminalControl: true, HealthEnabled: true, Readiness: terminalproto.Ready})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.ReserveTerminalCreateFor(uid, vm.ID, terminalbroker.ID(), c.Generation, terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	if err := st.MarkVMGone(uid, vm.ID); err != nil {
		t.Fatal(err)
	}
	machines, vms, body = read()
	if len(machines) != 1 || len(vms) != 1 || vms[0] != (item{vm.ID, "vm-1.laptop", host.ID, false, true}) {
		t.Fatalf("after the destroy: %s", body)
	}
}

// A destroyed VM's entry names the repository it was made for, so a session that ran there can carry on in a new VM.
// A VM that exists names none.
func TestADestroyedVMsEntryNamesItsRepository(t *testing.T) {
	srv, st, host, _, _ := privateFixture(t, AuthAccounts, "")
	uid, _ := st.DefaultOwner()
	cookie := terminalLogin(t, st, uid)
	vm := vmOf(t, st, uid, host)
	if _, err := st.CreateFolderProjectFor(uid, store.FolderProject{Host: vm.ID, Dir: "/home/ubuntu/reet/repos/acme/site", IsRepo: true, Origin: "acme/site", Cloned: true, Temporary: true}); err != nil {
		t.Fatal(err)
	}
	origin := func() any {
		t.Helper()
		var out struct {
			VMs []map[string]any `json:"vms"`
		}
		code, body := asBrowser(srv, cookie, "GET", "/api/v2/terminal/machines", "")
		if err := json.Unmarshal([]byte(body), &out); code != 200 || err != nil || len(out.VMs) != 1 {
			t.Fatalf("%d %v: %s", code, err, body)
		}
		return out.VMs[0]["origin"]
	}
	if got := origin(); got != nil {
		t.Fatalf("a VM that exists names %v", got)
	}
	c, err := st.BeginRemoteConnectionFor(uid, vm.ID, terminalbroker.ID(), terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "test", TerminalEnabled: true, TerminalControl: true, HealthEnabled: true, Readiness: terminalproto.Ready})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.ReserveTerminalCreateFor(uid, vm.ID, terminalbroker.ID(), c.Generation, terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	if err := st.MarkVMGone(uid, vm.ID); err != nil {
		t.Fatal(err)
	}
	if got := origin(); got != "acme/site" {
		t.Fatalf("a destroyed VM names %v", got)
	}
}
