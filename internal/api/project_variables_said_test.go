package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// sheet is what Start an agent is told of the variables of a start on agent, as JSON: "null" for nothing.
func (f *varsMachine) sheet(t *testing.T, agent string, q url.Values) string {
	t.Helper()
	q.Set("tool", "claude")
	code, out, raw := f.do(t, "GET", "/api/v2/machines/"+agent+"/skills?"+q.Encode(), "")
	if code != 200 {
		t.Fatal(code, raw)
	}
	return asJSON(t, out["variables"])
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// page is what the session's page is told, as JSON.
func (f *varsMachine) page(t *testing.T, session any) string {
	t.Helper()
	code, out, raw := f.do(t, "GET", fmt.Sprintf("/api/v2/terminal/sessions/%v/variables", session), "")
	if code != 200 {
		t.Fatal(code, raw)
	}
	return asJSON(t, out["variables"])
}

// gone forgets a variable, as its machine's answer to a removal does.
func (f *varsMachine) gone(t *testing.T, name string) {
	t.Helper()
	if code, _, raw := f.do(t, "DELETE", f.path(name), ""); code != 200 {
		t.Fatal(code, raw)
	}
}

func TestTheStartSheetSaysWhatTheStartWillGet(t *testing.T) {
	f := varsStartFixture(t)
	at := func(more ...string) url.Values {
		q := url.Values{"start": {"1"}, "project": {f.project.ID}, "dir": {f.project.Dir}}
		for i := 0; i < len(more); i += 2 {
			q.Set(more[i], more[i+1])
		}
		return q
	}
	check := func(what string, q url.Values, want string) {
		t.Helper()
		if got := f.sheet(t, f.agent, q); got != want {
			t.Errorf("%s: %s, want %s", what, got, want)
		}
	}
	check("a project with none", at(), "null")
	f.put(t, "OWTON_TOKEN")
	f.put(t, "CI_TOKEN")
	both := `{"names":["CI_TOKEN","OWTON_TOKEN"],"project":"` + f.project.Name + `"}`
	check("its folder", at(), both)
	check("its folder, typed", at("project", ""), both)
	check("a folder within it", at("project", "", "dir", f.project.Dir+"/web"), both)
	check("another folder", at("project", "", "dir", "/home/tester/other"), "null")
	check("not asked about a start", url.Values{"dir": {f.project.Dir}}, "null")
	check("a worktree nobody knows the origin of", at("project", "", "dir", "/home/tester/.reet/worktrees/p/site/run1"),
		`{"why":"reet is not certain which project its worktree was made from"}`)
	asked := len(f.sentRequests())
	check("again", at(), both)
	if len(f.sentRequests()) != asked {
		t.Error("the sheet asked the machine")
	}

	old := varsCaps()
	old.Launch, old.ShellDir, old.Tools, old.ProjectVarsStart = true, true, []string{"claude"}, false
	f.connect(t, f.agent, old)
	refused := f.sheet(t, f.agent, at())
	_, out, raw := f.start(t, "One", "claude")
	if want := asJSON(t, map[string]any{"refused": out["error"]}); refused != want || !strings.Contains(refused, "too old") {
		t.Errorf("the sheet says %s and the start %s", refused, raw)
	}
	f.gone(t, "CI_TOKEN")
	f.gone(t, "OWTON_TOKEN")
	check("once they are removed", at(), "null")
}

// The same lookup as each way to ask for a VM uses, without asking its host for anything.
func TestTheStartSheetSaysWhatANewVMWillGet(t *testing.T) {
	b, like := vmHost(t, vmCloneHost{caps: copyingVars})
	f := &varsMachine{browseAPI: b, project: like}
	vm := func(more ...string) url.Values {
		q := url.Values{"start": {"1"}, "vm": {"new"}}
		for i := 0; i < len(more); i += 2 {
			q.Set(more[i], more[i+1])
		}
		return q
	}
	asked, gets := len(f.sentRequests()), `{"names":["TOKEN"],"project":"site"}`
	for what, q := range map[string]url.Values{"the project": vm("project", like.ID), "its repository": vm("repo", "Acme/site")} {
		if got := f.sheet(t, f.agent, q); got != gets {
			t.Error(what, got)
		}
	}
	if _, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent, Dir: browseTestHome + "/again", Name: "again", IsRepo: true, Origin: "acme/site"}); err != nil {
		t.Fatal(err)
	}
	if got := f.sheet(t, f.agent, vm("repo", "acme/site")); got != `{"why":"more than one project on studio is of acme/site"}` {
		t.Error("two projects of it", got)
	}
	if got := f.sheet(t, f.agent, vm("project", like.ID)); got != gets {
		t.Error("the project, one of two", got)
	}
	if got := f.sheet(t, f.agent, vm("repo", "acme/else")); got != "null" {
		t.Error("another repository", got)
	}
	if len(f.sentRequests()) != asked {
		t.Error("the sheet asked the machine")
	}
}

func TestTheStartSheetSaysWhatAKeptVMWillGet(t *testing.T) {
	b, vm, p, source := keptWithVars(t, givesVars)
	f := &varsMachine{browseAPI: b, project: source}
	q := url.Values{"start": {"1"}, "vm": {vm.ID}, "project": {p.ID}}
	if got := f.sheet(t, f.agent, q); got != `{"names":["TOKEN"],"project":"source"}` {
		t.Error("shut down", got)
	}
	if said := wakes["a session continued on it"](t, b, vm, p); said != "" {
		t.Fatal(said)
	}
	if got := f.sheet(t, f.agent, q); got != `{"names":["TOKEN"],"project":"source"}` {
		t.Error("running", got)
	}
	sessions, err := f.st.TerminalSessionsFor(f.uid)
	if err != nil || len(sessions) == 0 {
		t.Fatal(sessions, err)
	}
	if got := f.page(t, sessions[0].ID); got != `{"names":["TOKEN"],"project":"source"}` {
		t.Error("its session's page", got)
	}

	// Only the VM knows what it was handed, so what it may lack, or have from before, is said as that and no more.
	says := func(what, sheet, page string) {
		t.Helper()
		if got := f.sheet(t, f.agent, q); got != sheet {
			t.Errorf("%s, the sheet: %s, want %s", what, got, sheet)
		}
		if got := f.page(t, sessions[0].ID); got != page {
			t.Errorf("%s, the page: %s, want %s", what, got, page)
		}
	}
	const lacks = "This microVM may not have ADDED yet. Stop it and start it on Machines, or start in a new one."
	const old = "This microVM may still hold variables that were removed or replaced. Stop it if it runs, then start it on Machines to clear them."
	both, had := `"names":["ADDED","TOKEN"],"project":"source"}`, `"names":["TOKEN"],"project":"source"}`
	f.setVariable(t, source, "ADDED", 2)
	says("one added", `{"doubt":"`+lacks+`",`+both, "{"+had)
	// Asked for again with both, as by another start, while it ran: that gives it nothing.
	if _, err := f.st.VMStartingWithFor(f.uid, f.agent, "vm-1", source.ID, "ADDED,TOKEN", time.Now().UnixMilli()+1000); err != nil {
		t.Fatal(err)
	}
	says("one added, and asked for since", `{"doubt":"`+lacks+`",`+both, "{"+had)
	f.setVariable(t, source, "TOKEN", 3)
	says("one replaced", `{"doubt":"`+lacks+" "+old+`",`+both, `{"doubt":"`+old+`",`+had)
	for _, name := range []string{"ADDED", "TOKEN"} {
		if err := errors.Join(f.st.RemovingProjectVariablesFor(f.uid, source.ID, "", name), f.st.ForgetProjectVariableFor(f.uid, source.ID, f.agent, name)); err != nil {
			t.Fatal(err)
		}
	}
	says("all removed", `{"doubt":"`+old+`"}`, `{"doubt":"`+old+`",`+had)
	f.inDatabase(t, `UPDATE terminal_sessions SET variables_said=''`)
	says("and nothing on record", `{"doubt":"`+old+`"}`, `{"doubt":"`+old+`"}`)
	if code, _, raw := f.do(t, "DELETE", "/api/v2/folder-projects/"+source.ID, ""); code != 200 {
		t.Fatal(code, raw)
	}
	says("its project removed", `{"doubt":"`+old+`"}`, `{"doubt":"`+old+`"}`)
	if err := f.st.VMDownFor(f.uid, vm.ID, time.Now().UnixMilli()+2000); err != nil {
		t.Fatal(err)
	}
	says("shut down", "null", "null")
}

// A machine that is away is not one that is too old.
func TestTheStartSheetSaysThatAHostIsAway(t *testing.T) {
	b, like := vmHost(t, vmCloneHost{caps: copyingVars})
	f := &varsMachine{browseAPI: b, project: like}
	f.peers[f.agent].Close()
	<-f.peers[f.agent].Done()
	if got := f.sheet(t, f.agent, url.Values{"start": {"1"}, "vm": {"new"}, "project": {like.ID}}); got != `{"refused":"studio is not connected."}` {
		t.Error(got)
	}
}

// Nothing to say, and nothing that could be read, are not the same.
func TestTheStartSheetSaysThatItCouldNotBeRead(t *testing.T) {
	b, vm, p, source := keptWithVars(t, givesVars)
	f := &varsMachine{browseAPI: b, project: source}
	if said := wakes["a session continued on it"](t, b, vm, p); said != "" {
		t.Fatal(said)
	}
	f.inDatabase(t, `ALTER TABLE vm_making RENAME TO vm_making_gone`)
	if got := f.sheet(t, f.agent, url.Values{"start": {"1"}, "vm": {vm.ID}, "project": {p.ID}}); !strings.Contains(got, "could not read") {
		t.Error(got)
	}
}

// What the page says is what that start gave, whatever becomes of the project.
func TestASessionsPageSaysWhatItWasStartedWith(t *testing.T) {
	f := varsStartFixture(t)
	code, none, raw := f.start(t, "None", "claude")
	if code != 200 {
		t.Fatal(code, raw)
	}
	f.put(t, "OWTON_TOKEN")
	code, had, raw := f.start(t, "One", "claude")
	if code != 200 {
		t.Fatal(code, raw)
	}
	gets := `{"names":["OWTON_TOKEN"],"project":"` + f.project.Name + `"}`
	check := func(what string) {
		t.Helper()
		if got := f.page(t, had["id"]); got != gets {
			t.Errorf("%s: %s", what, got)
		}
		if got := f.page(t, none["id"]); got != "null" {
			t.Errorf("%s: one that got none says %s", what, got)
		}
	}
	check("at once")
	f.put(t, "LATER")
	check("one added")
	f.gone(t, "OWTON_TOKEN")
	check("its own removed")
	if code, _, raw := f.do(t, "DELETE", "/api/v2/folder-projects/"+f.project.ID, ""); code != 200 {
		t.Fatal(code, raw)
	}
	check("its project removed")
	// One started before reet kept this.
	f.inDatabase(t, fmt.Sprintf(`UPDATE terminal_sessions SET variables_said='' WHERE id='%v'`, had["id"]))
	if got := f.page(t, had["id"]); got != "null" {
		t.Error("nothing on record", got)
	}
}

// Only the account's own browser is given the names, on the two routes made for it.
func TestTheNamesAStartGotAreTheOwnersBrowsersOnly(t *testing.T) {
	f := varsStartFixture(t)
	f.setVariable(t, f.project, "OWTON_TOKEN", 1) // not by its route, whose event has the name already
	code, session, raw := f.start(t, "One", "claude")
	if code != 200 || strings.Contains(raw, "OWTON_TOKEN") {
		t.Fatal(code, raw)
	}
	mcp := "reet_mcp_" + terminalbroker.ID()
	if _, err := f.st.CreateMCPConnection(f.uid, "Desk", "write", auth.HashToken(mcp), time.Now().Add(time.Hour).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	stranger, err := f.st.CreateUser("other@example.test", "Other", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	viewer, err := f.st.CreateUser("viewer@example.test", "Viewer", "viewer", "hash")
	if err != nil {
		t.Fatal(err)
	}
	page := fmt.Sprintf("/api/v2/terminal/sessions/%v/variables", session["id"])
	sheet := "/api/v2/machines/" + f.agent + "/skills?tool=claude&start=1&project=" + f.project.ID + "&dir=" + url.QueryEscape(f.project.Dir)
	owner := f.cookie
	for _, path := range []string{page, sheet} {
		if code, _, raw := f.do(t, "GET", path, ""); code != 200 || !strings.Contains(raw, "OWTON_TOKEN") {
			t.Fatal("the owner", path, code, raw)
		}
		for _, tc := range []struct {
			what, cookie string
			headers      []string
		}{
			{"an API token", owner, []string{"Authorization", "Bearer fixture-owner"}},
			{"an API token alone", "", []string{"X-Reet-Token", "fixture-owner"}},
			{"an MCP token", owner, []string{"Authorization", "Bearer " + mcp}},
			{"an MCP token alone", "", []string{"Authorization", "Bearer " + mcp}},
			{"nobody", "", nil},
			{"another account", terminalLogin(t, f.st, stranger.ID), nil},
			{"a read-only account", terminalLogin(t, f.st, viewer.ID), nil},
			{"another site", owner, []string{"Sec-Fetch-Site", "cross-site"}},
		} {
			f.cookie = tc.cookie
			if code, _, raw := f.do(t, "GET", path, "", tc.headers...); code < 400 || strings.Contains(raw, "OWTON_TOKEN") {
				t.Errorf("%s, %s: %d %s", tc.what, path, code, raw)
			}
		}
		f.cookie = owner
	}

	// What else tells of a session, or of everything: none of it has a name.
	for _, path := range []string{"/api/v2/terminal/sessions", "/api/v2/terminal/machines", "/api/v2/folder-projects", "/api/export", fmt.Sprintf("/api/v2/terminal/sessions/%v/prompt", session["id"])} {
		if code, _, raw := f.do(t, "GET", path, ""); code != 200 || strings.Contains(raw, "OWTON_TOKEN") {
			t.Errorf("%s: %d %s", path, code, raw)
		}
	}
	for _, token := range []string{"fixture-owner", mcp} {
		f.cookie = ""
		for _, path := range []string{"/api/v2/terminal/sessions", "/api/export", "/api/v2/folder-projects"} {
			if _, _, raw := f.do(t, "GET", path, "", "Authorization", "Bearer "+token); strings.Contains(raw, "OWTON_TOKEN") {
				t.Errorf("%s by a token: %s", path, raw)
			}
		}
	}
	f.cookie = owner
	s, err := f.st.TerminalSessionFor(f.uid, fmt.Sprint(session["id"]))
	if err != nil || strings.Contains(asJSON(t, s), "OWTON_TOKEN") {
		t.Error("a session itself, which events and agents are given", asJSON(t, s), err)
	}
}

// An agent that an MCP connection starts gets them, and the connection is not told which.
func TestAnAgentStartedOverMCPGetsItsProjectsVariablesAndTheConnectionNoNames(t *testing.T) {
	b, like := vmHost(t, vmCloneHost{caps: copyingVars, guest: givesVars})
	f := &varsMachine{browseAPI: b, project: like}
	args := map[string]any{"machine": f.agent, "agent": "opencode", "project_id": like.ID, "prompt": "Hi", "request_id": cloneID(), "confirm": true}
	out := f.mcpStartAndWait(t, f.mcpAccess(t, "write"), args)
	if out["state"] != "started" || strings.Contains(asJSON(t, out), "TOKEN") {
		t.Fatal(asJSON(t, out))
	}
	sessions, err := f.st.TerminalSessionsFor(f.uid)
	if err != nil || len(sessions) != 1 {
		t.Fatal(sessions, err)
	}
	if got := f.page(t, sessions[0].ID); got != `{"names":["TOKEN"],"project":"site"}` {
		t.Error("its page", got)
	}
	for _, body := range f.sentRequests() {
		if c, ok := body.(terminalproto.Create); ok && c.VarNames != "TOKEN" {
			t.Errorf("sent %+v", c)
		}
	}
}

// The MCP access page and the guides say that Activity has a variable's name and sites, for each connection and token.
func TestActivityTellsAConnectionAVariablesNameAndSitesAndNeverItsValue(t *testing.T) {
	f := varsStartFixture(t)
	f.put(t, "OWTON_TOKEN")
	access := f.mcpAccess(t, "read")
	out, err := f.srv.s.executeMCP(t.Context(), f.srv.s.mcpAPI, access, "", "reet_list_events", map[string]any{"limit": float64(20)})
	if err != nil {
		t.Fatal(err)
	}
	if said := asJSON(t, out); !strings.Contains(said, "OWTON_TOKEN") || !strings.Contains(said, "owton.io") || strings.Contains(said, varMarker) {
		t.Error(said)
	}
}
