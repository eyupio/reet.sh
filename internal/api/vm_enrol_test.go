package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/softwaremirror"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const (
	vmCodeRoute   = "/api/v2/sync/vm-enrolments"
	wantVMRefusal = "A VM's enrolment does not open this."
)

// machineCred is a machine's own id and secret, as its agent sends them.
type machineCred struct{ id, secret string }

func (m machineCred) headers() []string {
	return []string{"X-Reet-Agent", m.id, "X-Reet-Agent-Key", m.secret}
}

// enrolHost enrols a machine with a code, as a machine that may host VMs is.
func (e enrolAccounts) enrolHost(t *testing.T, host string) machineCred {
	t.Helper()
	return e.enrolled(t, host, e.newCode(t))
}

func (e enrolAccounts) enrolled(t *testing.T, host, code string) machineCred {
	t.Helper()
	status, body := e.enrol(t, host, "X-Reet-Token", code)
	var got struct {
		Agent  store.SyncAgent `json:"agent"`
		Secret string          `json:"secret"`
	}
	if status != 201 || json.Unmarshal([]byte(body), &got) != nil || got.Secret == "" {
		t.Fatalf("enrolling %s: %d %s", host, status, body)
	}
	return machineCred{got.Agent.ID, got.Secret}
}

// vmCode asks for a child code with a machine's own credential.
func (e enrolAccounts) vmCode(t *testing.T, host machineCred, name string) (int, map[string]any, string) {
	t.Helper()
	status, body := do(t, e.ts, "POST", vmCodeRoute, `{"name":"`+name+`"}`, host.headers()...)
	var got map[string]any
	_ = json.Unmarshal([]byte(body), &got)
	return status, got, body
}

func (e enrolAccounts) enrolVM(t *testing.T, host machineCred, name string) machineCred {
	t.Helper()
	status, got, body := e.vmCode(t, host, name)
	if status != 201 {
		t.Fatalf("a code for %s: %d %s", name, status, body)
	}
	return e.enrolled(t, "the-guest", got["code"].(string))
}

func TestAHostEnrolsAVMAsItsChild(t *testing.T) {
	e := newEnrolAccounts(t)
	host := e.enrolHost(t, "studio")
	status, got, body := e.vmCode(t, host, "vm-a41f")
	code, _ := got["code"].(string)
	expires, _ := got["expiresAt"].(float64)
	if status != 201 || !strings.HasPrefix(code, "reet_enrol_") || got["host"] != "vm-a41f.studio" || len(got) != 3 {
		t.Fatalf("child code: %d %s", status, body)
	}
	if left := time.Until(time.Unix(int64(expires), 0)); left < 14*time.Minute || left > 15*time.Minute+time.Second {
		t.Fatalf("the code lives %s", left)
	}
	status, body = e.enrol(t, "not-this", "X-Reet-Token", code)
	var vm struct {
		Agent  store.SyncAgent `json:"agent"`
		Secret string          `json:"secret"`
	}
	if status != 201 || json.Unmarshal([]byte(body), &vm) != nil || vm.Agent.Host != "vm-a41f.studio" || vm.Agent.ParentID != host.id || vm.Agent.AutoUpdate || vm.Secret == "" {
		t.Fatalf("the VM's enrolment: %d %s", status, body)
	}
	if status, body := e.enrol(t, "again", "X-Reet-Token", code); status != 401 || !strings.Contains(body, badCodeMessage) {
		t.Fatalf("the code a second time: %d %s", status, body)
	}
	events, _ := e.st.ListEventsFor(e.uid, 50, "")
	asked, enrolledUnder := false, false
	for _, ev := range events {
		if strings.Contains(ev.Detail, "reet_enrol_") || strings.Contains(ev.Detail, vm.Secret) || strings.Contains(ev.Detail, host.secret) {
			t.Fatalf("an event holds a credential: %s %s", ev.Action, ev.Detail)
		}
		asked = asked || ev.Action == "vm-enrol-code-create" && strings.Contains(ev.Detail, host.id) && strings.Contains(ev.Detail, "vm-a41f.studio")
		enrolledUnder = enrolledUnder || ev.Action == "machine-enrol" && strings.Contains(ev.Detail, `"parent":"`+host.id+`"`)
	}
	if !asked || !enrolledUnder {
		t.Fatalf("events: asked %v, enrolled under its host %v", asked, enrolledUnder)
	}
}

func TestOnlyAMachinesOwnCredentialAsksForAChildCode(t *testing.T) {
	e := newEnrolAccounts(t)
	host := e.enrolHost(t, "studio")
	vm := e.enrolVM(t, host, "vm-1")
	if status, text := doClient(t, e.browser, e.ts, "POST", vmCodeRoute, `{"name":"vm-x"}`, "Content-Type", "application/json", "Origin", e.ts.URL); status != 403 || !strings.Contains(text, "Only an enrolled machine can enrol a VM") {
		t.Fatalf("a browser session: %d %s", status, text)
	}
	for name, hdr := range map[string][]string{
		"a personal token":                    {"X-Reet-Token", e.token},
		"a personal token beside the machine": append([]string{"X-Reet-Token", e.token}, host.headers()...),
	} {
		if status, text := do(t, e.ts, "POST", vmCodeRoute, `{"name":"vm-x"}`, hdr...); status != 403 || !strings.Contains(text, "Only an enrolled machine can enrol a VM") {
			t.Fatalf("%s: %d %s", name, status, text)
		}
	}
	if status, text := do(t, e.ts, "POST", vmCodeRoute, `{"name":"vm-x"}`, "Authorization", "Bearer "+e.mcpToken); status != 403 {
		t.Fatalf("an MCP credential: %d %s", status, text)
	}
	if status, text := do(t, e.ts, "POST", vmCodeRoute, `{"name":"vm-x"}`, "X-Reet-Agent", host.id, "X-Reet-Agent-Key", "wrong"); status != 401 {
		t.Fatalf("a wrong secret: %d %s", status, text)
	}
	if status, _, text := e.vmCode(t, vm, "vm-x"); status != 403 || !strings.Contains(text, wantVMRefusal) {
		t.Fatalf("a VM asking for a VM: %d %s", status, text)
	}
	for _, name := range []string{"", "Upper", "a b"} {
		if status, _, text := e.vmCode(t, host, name); status != 400 {
			t.Fatalf("the name %q: %d %s", name, status, text)
		}
	}
	if status, _, text := e.vmCode(t, host, "vm-1"); status != 409 || !strings.Contains(text, "vm-1.studio is already enrolled") {
		t.Fatalf("a taken name: %d %s", status, text)
	}
	for i := range 8 {
		if status, _, text := e.vmCode(t, host, "vm-live-"+string(rune('a'+i))); status != 201 {
			t.Fatalf("live code %d: %d %s", i+1, status, text)
		}
	}
	if status, _, text := e.vmCode(t, host, "vm-ninth"); status != 429 {
		t.Fatalf("a ninth live code: %d %s", status, text)
	}
}

// refusedForAVM is every machine route a VM's credential does not open. With
// vmRoutes it must be exactly machineRoutes: a machine route added later
// fails this test until someone decides it here.
var refusedForAVM = []string{
	"POST /api/v2/sync/agents/update/stage",
	"POST /api/v2/sync/skills/core-add/claim",
	"POST /api/v2/sync/skills/core-add/validate",
	"POST /api/v2/sync/skills/core-add/result",
	"POST /api/v2/sync/content-observations/prepare",
	"POST /api/v2/sync/content-observations",
	"GET /api/v2/sync/skill-import",
	"POST /api/v2/sync/skill-import",
	"POST /api/v2/sync/skill-import/work",
	"POST /api/v2/sync/skill-import/preview",
	"POST /api/v2/sync/skill-import/transfer",
	"POST /api/v2/sync/skill-import/failure",
	"POST /api/import",
	"POST /api/v2/sync/skills/own-copy-files",
	"POST /api/v2/sync/vm-enrolments",
	"POST /api/v2/sync/sessions",
	"POST /api/v2/sync/sessions/list",
	"POST /api/v2/sync/sessions/end",
}

func TestAVMsCredentialOpensOnlyWhatASessionNeeds(t *testing.T) {
	want := []string{
		"POST /api/v2/sync/identity",
		"POST /api/v2/sync/poll",
		"POST /api/v2/sync/result",
		"POST /api/v2/sync/private",
		"POST /api/v2/sync/skills/report",
		"GET /api/v2/skill-bundles/{bundle}/revisions/{revision}",
	}
	if !slices.Equal(vmRoutes, want) {
		t.Fatalf("what a VM's credential opens changed: %v", vmRoutes)
	}
	decided := append(slices.Clone(vmRoutes), refusedForAVM...)
	slices.Sort(decided)
	all := slices.Clone(machineRoutes)
	slices.Sort(all)
	if !slices.Equal(decided, all) {
		t.Fatalf("every machine route is allowed or refused for a VM, once:\n decided %v\n machine routes %v", decided, all)
	}
	e := newEnrolAccounts(t)
	host := e.enrolHost(t, "studio")
	vm := e.enrolVM(t, host, "vm-1")
	ask := func(route string, who machineCred) (int, string) {
		method, path, _ := strings.Cut(route, " ")
		path = strings.NewReplacer("{bundle}", "b", "{revision}", "r").Replace(path)
		body := ""
		if method != "GET" {
			body = `{}`
		}
		return do(t, e.ts, method, path, body, who.headers()...)
	}
	for _, route := range refusedForAVM {
		if status, text := ask(route, vm); status != 403 || !strings.Contains(text, wantVMRefusal) {
			t.Fatalf("%s with a VM's credential: %d %s", route, status, text)
		}
		if status, text := ask(route, host); status == 401 || strings.Contains(text, wantVMRefusal) {
			t.Fatalf("%s with its host's credential: %d %s", route, status, text)
		}
	}
	for _, route := range vmRoutes {
		if status, text := ask(route, vm); status == 401 || strings.Contains(text, wantVMRefusal) {
			t.Fatalf("%s with a VM's credential: %d %s", route, status, text)
		}
	}
	// A route no machine opens is not opened by a VM either.
	if status, _ := do(t, e.ts, "GET", "/api/v2/sync", "", vm.headers()...); status != 401 {
		t.Fatalf("the machine list with a VM's credential: %d", status)
	}
}

func TestAVMIsNotServedTheSoftwareArchive(t *testing.T) {
	srv, st, _, _, _ := privateFixture(t, AuthAccounts, "")
	artifact, _ := mirrorTestArtifact(t)
	srv.s.mirror = softwaremirror.New(t.TempDir(), artifact)
	if err := st.SetSetting(softwareMirrorKey, "1"); err != nil {
		t.Fatal(err)
	}
	uid, _ := st.DefaultOwner()
	future := time.Now().Add(time.Minute).UnixMilli()
	if err := st.CreateEnrolCode(uid, "host-code", future, 20); err != nil {
		t.Fatal(err)
	}
	_, host, hostSecret, _, err := st.EnrolWithCode("host-code", "studio", "test", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateVMEnrolCode(uid, host.ID, "vm-1", "vm-code", future, 8); err != nil {
		t.Fatal(err)
	}
	_, vm, vmSecret, _, err := st.EnrolWithCode("vm-code", "guest", "test", "", "")
	if err != nil {
		t.Fatal(err)
	}
	handler := srv.s.privateHandler()
	path := "/private/v1/software/artifact/" + artifact.ArchiveSHA256
	if rec := privateRequest(t, handler, http.MethodGet, path, "", host.ID, hostSecret, true); rec.Code != http.StatusOK {
		t.Fatalf("the host: %d %s", rec.Code, rec.Body.String())
	}
	if rec := privateRequest(t, handler, http.MethodGet, path, "", vm.ID, vmSecret, true); rec.Code != http.StatusForbidden || rec.Body.Len() > 200 {
		t.Fatalf("a VM: %d, %d bytes", rec.Code, rec.Body.Len())
	}
}

func TestRemovingAHostCutsItsVMs(t *testing.T) {
	for name, remove := range map[string]func(e enrolAccounts, host machineCred){
		"revoking its enrolment": func(e enrolAccounts, host machineCred) {
			mcpJSON(t, e.browser, e.ts, "PATCH", "/api/v2/sync/agents", map[string]any{"id": host.id, "action": "revoke"}, 200)
		},
		"forgetting the machine": func(e enrolAccounts, host machineCred) {
			mcpJSON(t, e.browser, e.ts, "DELETE", "/api/v2/machines?host=studio", map[string]any{}, 200)
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnrolAccounts(t)
			host := e.enrolHost(t, "studio")
			vm := e.enrolVM(t, host, "vm-1")
			if status, text := do(t, e.ts, "POST", "/api/v2/sync/identity", `{}`, vm.headers()...); status != 200 {
				t.Fatalf("the VM before: %d %s", status, text)
			}
			remove(e, host)
			if status, text := do(t, e.ts, "POST", "/api/v2/sync/identity", `{}`, vm.headers()...); status != 401 {
				t.Fatalf("the VM after its host was removed: %d %s", status, text)
			}
			if agents, _ := e.st.SyncAgentsWithVMsFor(e.uid); len(agents) != 0 {
				t.Fatalf("still enrolled: %+v", agents)
			}
		})
	}
}

// A machine of a read-only account is refused here as it is on every other
// machine route.
func TestAReadOnlyAccountsMachineCannotEnrolAVM(t *testing.T) {
	e := newEnrolAccounts(t)
	other, err := e.st.CreateUser("reader@example.test", "Reader", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.st.CreateEnrolCode(other.ID, auth.HashToken("reet_enrol_reader"), time.Now().Add(time.Minute).UnixMilli(), 20); err != nil {
		t.Fatal(err)
	}
	host := e.enrolled(t, "reading-room", "reet_enrol_reader")
	if status, _, text := e.vmCode(t, host, "vm-1"); status != 201 {
		t.Fatalf("while a member: %d %s", status, text)
	}
	if err := e.st.UpdateUserRole(other.ID, "viewer"); err != nil {
		t.Fatal(err)
	}
	if status, _, text := e.vmCode(t, host, "vm-2"); status != 403 {
		t.Fatalf("a read-only account's machine: %d %s", status, text)
	}
}

func TestRemovingAHostClosesItsVMsLiveConnections(t *testing.T) {
	for name, request := range map[string]func(host store.SyncAgent) *http.Request{
		"forgetting the machine": func(host store.SyncAgent) *http.Request {
			return httptest.NewRequest("DELETE", "/api/v2/machines?host="+host.Host, nil)
		},
		"revoking its enrolment": func(host store.SyncAgent) *http.Request {
			r := httptest.NewRequest("PATCH", "/api/v2/sync/agents", strings.NewReader(`{"id":"`+host.ID+`","action":"revoke"}`))
			r.Header.Set("Content-Type", "application/json")
			return r
		},
	} {
		t.Run(name, func(t *testing.T) {
			srv, st, host, _, _ := privateFixture(t, AuthAccounts, "")
			uid, _ := st.DefaultOwner()
			if _, err := st.CreateVMEnrolCode(uid, host.ID, "vm-1", "vm-code", time.Now().Add(time.Minute).UnixMilli(), 8); err != nil {
				t.Fatal(err)
			}
			_, vm, _, _, err := st.EnrolWithCode("vm-code", "guest", "test", "", "")
			if err != nil {
				t.Fatal(err)
			}
			record, _ := st.BeginRemoteConnectionFor(uid, vm.ID, terminalbroker.ID(), worktreeCaps("claude"))
			p, err := srv.s.terminals.Connect(uid, vm.ID, record.Generation, true, func(context.Context, terminalproto.Message) error { return nil })
			if err != nil {
				t.Fatal(err)
			}
			r := request(host)
			r.Header.Set("Origin", "https://reet.example")
			r.AddCookie(&http.Cookie{Name: sessionCookie, Value: terminalLogin(t, st, uid)})
			w := httptest.NewRecorder()
			srv.ServeHTTP(w, r)
			select {
			case <-p.Done():
			default:
				t.Errorf("%d: the VM's control connection is still open", w.Code)
			}
		})
	}
}
