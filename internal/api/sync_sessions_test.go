package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const syncSessionsPath = "/api/v2/sync/sessions"

// codeEnrolled enrols host with a code, as a machine is today, and returns its own credential. With replaces, that
// machine is enrolled again in place.
func (f *browseAPI) codeEnrolled(t *testing.T, host, replaces string) machineCred {
	t.Helper()
	code := terminalbroker.ID()
	if err := f.st.CreateEnrolCode(f.uid, code, time.Now().Add(time.Minute).UnixMilli(), 8); err != nil {
		t.Fatal(err)
	}
	_, a, secret, _, err := f.st.EnrolWithCode(code, host, "test", "", replaces)
	if err != nil {
		t.Fatal(err)
	}
	return machineCred{a.ID, secret}
}

// vmCred enrols a VM under parent and returns its own credential.
func (f *browseAPI) vmCred(t *testing.T, parent, name string) machineCred {
	t.Helper()
	code := terminalbroker.ID()
	if _, err := f.st.CreateVMEnrolCode(f.uid, parent, name, code, time.Now().Add(time.Minute).UnixMilli(), 8); err != nil {
		t.Fatal(err)
	}
	_, vm, secret, _, err := f.st.EnrolWithCode(code, "the-guest", "test", "", "")
	if err != nil {
		t.Fatal(err)
	}
	return machineCred{vm.ID, secret}
}

// machineStart posts body to the route as the machine whose credential who is, as reet agent session start does.
func (f *browseAPI) machineStart(t *testing.T, who machineCred, body map[string]any) (int, map[string]any) {
	t.Helper()
	return f.machinePost(t, who, syncSessionsPath, body)
}

// machinePost posts body to path as the machine whose credential who is.
func (f *browseAPI) machinePost(t *testing.T, who machineCred, path string, body map[string]any) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	r := httptest.NewRequest("POST", path, strings.NewReader(string(raw)))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Reet-Version", "test")
	for h := who.headers(); len(h) > 1; h = h[2:] {
		r.Header.Set(h[0], h[1])
	}
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	out := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

// machineStartAndWait posts body until its start has started or failed.
func (f *browseAPI) machineStartAndWait(t *testing.T, who machineCred, body map[string]any) map[string]any {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		code, got := f.machineStart(t, who, body)
		if code != 200 {
			t.Fatal(code, got)
		}
		if got["state"] != "starting" {
			return got
		}
		if time.Now().After(deadline) {
			t.Fatalf("the start never ended: %v", got)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestAMachineStartsASessionInItsOwnVM(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady})
	f.savedLike(t, "acme/site")
	studio := f.codeEnrolled(t, "studio", f.agent)
	// The project's name is matched whatever its case.
	got := f.machineStartAndWait(t, studio, map[string]any{"requestId": strings.Repeat("7", 32), "project": " SITE ", "agent": "opencode", "prompt": "Tidy the README"})
	if got["state"] != "started" || got["where"] != "vm" || got["from"] != "github" || got["request_id"] != strings.Repeat("7", 32) {
		t.Fatalf("the start: %v", got)
	}
	vms, _ := f.st.VMsOf(f.uid, f.agent)
	session, _ := got["session"].(map[string]any)
	if len(vms) != 1 || len(f.vmMakesSent()) != 1 || session["agent_id"] != vms[0].ID || got["href"] != "https://reet.example/sessions?agent="+vms[0].ID+"&session="+session["id"].(string) {
		t.Fatalf("the VMs %+v, the answer %v", vms, got)
	}
	if creates := f.createsSent(); len(creates) != 1 || creates[0].Prompt != "Tidy the README" {
		t.Fatalf("the creates %+v", creates)
	}
}

func TestAMachineCannotStartOnAnotherMachinesProject(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady})
	f.savedLike(t, "acme/site")
	desktop := f.codeEnrolled(t, "desktop", "")
	for project, sentence := range map[string]string{
		"site":    "site is on studio, not on desktop. Nothing was started.",
		"nowhere": "No project of yours is called nowhere. Nothing was started.",
	} {
		body := map[string]any{"requestId": strings.Repeat("8", 32), "project": project, "agent": "opencode", "prompt": "Hi"}
		if code, got := f.machineStart(t, desktop, body); code != http.StatusUnprocessableEntity || got["error"] != sentence {
			t.Fatalf("project %q: %d %v", project, code, got)
		}
	}
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("the machines were asked %+v", sent)
	}
}

func TestAVMCredentialCannotStartSessions(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady})
	f.savedLike(t, "acme/site")
	vm := f.vmCred(t, f.agent, "vm-1")
	code, got := f.machineStart(t, vm, map[string]any{"requestId": strings.Repeat("9", 32), "project": "site", "agent": "opencode", "prompt": "Hi"})
	if code != http.StatusForbidden || got["error"] != vmRefusal {
		t.Fatalf("a VM's start: %d %v", code, got)
	}
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("the machines were asked %+v", sent)
	}
}

func TestAFolderThatIsNotAProjectNeedsOnMachine(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: copying})
	studio := f.codeEnrolled(t, "studio", f.agent)
	body := map[string]any{"requestId": strings.Repeat("a", 32), "folder": browseTestHome + "/elsewhere", "agent": "opencode", "prompt": "Hi"}
	if code, got := f.machineStart(t, studio, body); code != http.StatusUnprocessableEntity || got["error"] != notAProject+" Nothing was started." {
		t.Fatalf("without onMachine: %d %v", code, got)
	}
	body["onMachine"] = true
	got := f.machineStartAndWait(t, studio, body)
	if got["state"] != "started" || got["where"] != "machine" {
		t.Fatalf("the start: %v", got)
	}
	if creates := f.createsSent(); len(creates) != 1 || creates[0].Dir != browseTestHome+"/elsewhere" || len(f.vmMakesSent()) != 0 {
		t.Fatalf("the machines were asked %+v", f.sentRequests())
	}
}

func TestAMachineThatCannotRunVMsIsRefusedAndToldAboutOnMachine(t *testing.T) {
	f := serverStarts(t, vmCloneHost{})
	f.savedLike(t, "acme/site")
	studio := f.codeEnrolled(t, "studio", f.agent)
	code, got := f.machineStart(t, studio, map[string]any{"requestId": strings.Repeat("b", 32), "project": "site", "agent": "opencode", "prompt": "Hi"})
	if code != http.StatusUnprocessableEntity || got["error"] != "VMs are off on studio. Turn them on there with reet agent vm on to start in a reet microVM. To start on studio itself, run the command again with --on-machine. Nothing was started." {
		t.Fatalf("%d %v", code, got)
	}
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("studio was asked %+v", sent)
	}
}

func TestAnAskAgainForAStartReetNoLongerHoldsStartsNothing(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady})
	f.savedLike(t, "acme/site")
	studio := f.codeEnrolled(t, "studio", f.agent)
	body := map[string]any{"requestId": strings.Repeat("c", 32), "project": "site", "agent": "opencode", "prompt": "Hi", "again": true}
	if code, got := f.machineStart(t, studio, body); code != http.StatusUnprocessableEntity ||
		got["error"] != "reet restarted while the session was starting. Look for it under Sessions, or run the command again." {
		t.Fatalf("an ask again: %d %v", code, got)
	}
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("the machines were asked %+v", sent)
	}
	// A start it holds is read, whatever the project's name now is.
	body["again"] = false
	if code, got := f.machineStart(t, studio, body); code != 200 || got["state"] != "starting" {
		t.Fatalf("the first post: %d %v", code, got)
	}
	body["again"], body["project"] = true, "renamed"
	if code, got := f.machineStart(t, studio, body); code != 200 || got["request_id"] != strings.Repeat("c", 32) {
		t.Fatalf("an ask again: %d %v", code, got)
	}
}

func TestAPersonalTokenCannotStartSessionsThisWay(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady})
	f.savedLike(t, "acme/site")
	r := httptest.NewRequest("POST", syncSessionsPath, strings.NewReader(`{"requestId":"`+strings.Repeat("d", 32)+`","project":"site","agent":"opencode"}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Reet-Token", "fixture-owner")
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	want := "Only an enrolled machine can start a session this way, with its own id and secret."
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), want) {
		t.Fatalf("a personal token: %d %s", w.Code, w.Body.String())
	}
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("the machines were asked %+v", sent)
	}
}

func TestAMachineListsAndEndsItsOwnSessions(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady})
	f.savedLike(t, "acme/site")
	studio := f.codeEnrolled(t, "studio", f.agent)
	desktop := f.codeEnrolled(t, "desktop", "")
	started := f.machineStartAndWait(t, studio, map[string]any{"requestId": strings.Repeat("e", 32), "project": "site", "agent": "opencode", "prompt": "Hi"})
	id := started["session"].(map[string]any)["id"].(string)
	vms, _ := f.st.VMsOf(f.uid, f.agent)
	// A session in one of its VMs is the machine's, with the VM's name; another machine sees none of it.
	code, got := f.machinePost(t, studio, syncSessionsPath+"/list", map[string]any{})
	list, _ := got["sessions"].([]any)
	if code != 200 || len(list) != 1 {
		t.Fatalf("studio's list: %d %v", code, got)
	}
	one := list[0].(map[string]any)
	if one["id"] != id || one["host"] != vms[0].Host || one["vm"] != true || one["agent"] != "opencode" || one["state"] != "running" {
		t.Fatalf("the session: %v", one)
	}
	if code, got := f.machinePost(t, desktop, syncSessionsPath+"/list", map[string]any{}); code != 200 || len(got["sessions"].([]any)) != 0 {
		t.Fatalf("desktop's list: %d %v", code, got)
	}
	if code, got := f.machinePost(t, desktop, syncSessionsPath+"/end", map[string]any{"id": id}); code != http.StatusNotFound ||
		got["error"] != "No session that has not ended on desktop or its reet microVMs has the id "+id+". reet agent session list shows them." {
		t.Fatalf("desktop's end: %d %v", code, got)
	}
	// The start of an id is enough.
	if code, got := f.machinePost(t, studio, syncSessionsPath+"/end", map[string]any{"id": id[:8]}); code != 200 || got["id"] != id || got["host"] != vms[0].Host {
		t.Fatalf("studio's end: %d %v", code, got)
	}
	if session, err := f.st.TerminalSessionFor(f.uid, id); err != nil || session.State == "running" {
		t.Fatalf("after the end: %+v %v", session, err)
	}
}

// VMs turned off since the machine last reported: the controller asks for a VM, the machine refuses it, and the
// start says what a refusal at planning says.
func TestAVMTheMachineRefusesSaysHowToStartOnItAndThatNothingStarted(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body {
		return terminalproto.VMMakeResult{Reason: terminalproto.VMMakeDenied}
	}})
	f.savedLike(t, "acme/site")
	studio := f.codeEnrolled(t, "studio", f.agent)
	got := f.machineStartAndWait(t, studio, map[string]any{"requestId": strings.Repeat("f", 32), "project": "site", "agent": "opencode", "prompt": "Hi"})
	want := sentenceNoVMs("studio") + " To start on studio itself, run the command again with --on-machine. Nothing was started."
	if got["state"] != "failed" || got["sentence"] != want {
		t.Fatalf("the start: %v\nwant %q", got, want)
	}
	if creates := f.createsSent(); len(creates) != 0 {
		t.Fatalf("a refused start created %+v", creates)
	}
}
