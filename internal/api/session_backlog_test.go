package api

import (
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func TestSessionBacklogPreservesStructuredModelAndEffortThroughStart(t *testing.T) {
	caps := chatCaps()
	caps.ACPLiveControls = true
	caps.ACPStartOptions = true
	f := launchAPIFixture(t, caps)
	in := map[string]any{"title": "Chosen options", "prompt": "Review the changes", "agentId": f.agent.ID, "dir": "/tmp", "tool": "opencode", "model": "provider/model", "effort": "ultra", "chat": true, "trust": true, "images": []any{}, "version": 0}
	code, out, raw := f.do(t, f.cookie, "POST", "/api/v2/session-backlog", in)
	if code != 201 {
		t.Fatalf("save %d %s", code, raw)
	}
	id := out["id"].(string)
	code, out, raw = f.do(t, f.cookie, "GET", "/api/v2/session-backlog/"+id, nil)
	if code != 200 || out["effort"] != "ultra" || out["model"] != "provider/model" {
		t.Fatalf("read %d %s", code, raw)
	}
	if code, _, raw := f.do(t, f.cookie, "POST", "/api/v2/session-backlog/"+id+"/start", map[string]any{"version": out["version"], "prompt": out["prompt"]}); code != 200 {
		t.Fatalf("start %d %s", code, raw)
	}
	sent := f.sent()
	if len(sent) != 1 || sent[0].Effort != "ultra" || sent[0].Model != "provider/model" || !sent[0].Structured {
		t.Fatalf("launch choices lost: %+v", sent)
	}
}

func TestSessionBacklogAPIAuthorizationAndValidation(t *testing.T) {
	f := projectFixture(t)
	path := "/api/v2/session-backlog"
	input := map[string]any{"title": "Polish the board", "prompt": "Make the filters clearer", "agentId": f.agent.ID, "projectId": "", "dir": "/home/tester/site", "tool": "claude", "model": "sonnet", "effort": "", "images": []any{}, "version": 0}
	code, out, raw := f.do(t, f.cookie, "POST", path, input)
	if code != 201 {
		t.Fatalf("create: %d %s", code, raw)
	}
	id := out["id"].(string)
	if code, _, raw = f.do(t, f.cookie, "GET", path, nil); code != 200 || !strings.Contains(raw, id) {
		t.Fatalf("list: %d %s", code, raw)
	}
	if code, _, raw = f.do(t, "", "GET", path, nil); code != 401 {
		t.Fatalf("signed out: %d %s", code, raw)
	}
	viewer, err := f.st.CreateUser("backlog-viewer@example.test", "Backlog viewer", "viewer", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if code, _, raw = f.do(t, terminalLogin(t, f.st, viewer.ID), "GET", path, nil); code != 403 {
		t.Fatalf("viewer: %d %s", code, raw)
	}
	other, err := f.st.CreateUser("other-backlog@example.test", "Other backlog", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if code, _, raw = f.do(t, terminalLogin(t, f.st, other.ID), "GET", path+"/"+id, nil); code != 404 {
		t.Fatalf("cross account: %d %s", code, raw)
	}
	if code, raw = f.raw(t, "POST", path, `{}`, f.cookie, "https://other.example", ""); code != 403 {
		t.Fatalf("origin: %d %s", code, raw)
	}
	for _, change := range []map[string]any{
		{"agentId": "not-my-machine"}, {"model": "-bad"}, {"effort": "extreme"}, {"dir": "relative"}, {"tool": "unknown"}, {"prompt": strings.Repeat("a", terminalproto.MaxPromptBytes+1)},
		{"images": []store.DraftImage{{Name: "fake.png", Data: "data:image/png;base64,aGVsbG8="}}}, {"projectId": "not-my-project"},
		{"base": "main"}, {"worktree": true, "base": "bad branch"}, {"chat": true, "tool": "vim"}, {"trust": true, "chat": true},
	} {
		bad := map[string]any{}
		for k, v := range input {
			bad[k] = v
		}
		for k, v := range change {
			bad[k] = v
		}
		if code, _, raw = f.do(t, f.cookie, "POST", path, bad); code != 422 {
			t.Fatalf("%v: %d %s", change, code, raw)
		}
	}
	if code, _, raw = f.do(t, f.cookie, "POST", path, `{"unexpected":true}`); code != 400 {
		t.Fatalf("unknown fields: %d %s", code, raw)
	}
	input["version"] = 1
	if code, _, raw = f.do(t, f.cookie, "PUT", path+"/"+id, input); code != 200 {
		t.Fatalf("update: %d %s", code, raw)
	}
	if code, _, raw = f.do(t, f.cookie, "PUT", path+"/"+id, input); code != 409 {
		t.Fatalf("stale update: %d %s", code, raw)
	}
	if code, _, raw = f.do(t, f.cookie, "DELETE", path+"/"+id, map[string]int{"version": 2}); code != 200 {
		t.Fatalf("delete: %d %s", code, raw)
	}
}

func TestSessionBacklogStartUsesOneFrozenTerminalRequest(t *testing.T) {
	f := launchAPIFixture(t, launchCaps("claude"))
	d, err := f.st.SaveSessionDraftFor(f.uid, store.SessionDraft{Title: "Polish the board", Prompt: "Make the filters clearer", AgentID: f.agent.ID, Dir: "/home/tester/site", Tool: "claude", Model: "sonnet"}, true)
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/v2/session-backlog/" + d.ID + "/start"
	input := map[string]any{"version": d.Version, "prompt": d.Prompt}
	code, first, raw := f.do(t, f.cookie, "POST", path, input)
	if code != 200 {
		t.Fatalf("start: %d %s", code, raw)
	}
	input["prompt"] = "A different retry prompt"
	code, second, raw := f.do(t, f.cookie, "POST", path, input)
	if code != 200 || first["id"] != second["id"] {
		t.Fatalf("retry: %d %s", code, raw)
	}
	if sent := f.sent(); len(sent) != 1 || sent[0].Prompt != d.Prompt || sent[0].Model != "sonnet" || sent[0].Dir != d.Dir {
		t.Fatalf("dispatches: %+v", sent)
	}
	list, err := f.st.SessionDraftsFor(f.uid)
	if err != nil || len(list) != 1 || list[0].SessionID != first["id"] {
		t.Fatalf("link to actual session: %+v %v", list, err)
	}
	if len(launchEvents(t, f.st, f.uid)) != 1 {
		t.Fatal("retry audited twice")
	}
}

func TestSessionBacklogRefusedStartCanBeEditedAgain(t *testing.T) {
	f := launchAPIFixture(t, launchCaps("codex"))
	d, err := f.st.SaveSessionDraftFor(f.uid, store.SessionDraft{Title: "Polish the board", Prompt: "Make the filters clearer", AgentID: f.agent.ID, Tool: "claude"}, true)
	if err != nil {
		t.Fatal(err)
	}
	code, _, raw := f.do(t, f.cookie, "POST", "/api/v2/session-backlog/"+d.ID+"/start", map[string]any{"version": d.Version, "prompt": d.Prompt})
	if code != 422 {
		t.Fatalf("refusal: %d %s", code, raw)
	}
	reloaded, err := f.st.SessionDraftFor(f.uid, d.ID)
	if err != nil || reloaded.PreparedPrompt != "" {
		t.Fatalf("remained frozen after refusal: %+v %v", reloaded, err)
	}
	reloaded.Tool = "codex"
	if _, err := f.st.SaveSessionDraftFor(f.uid, reloaded, false); err != nil {
		t.Fatal("cannot correct refused draft", err)
	}
}

func TestSessionBacklogYoloIsConfirmedAndGatedAtStart(t *testing.T) {
	f := launchAPIFixture(t, launchCaps("claude"))
	input := map[string]any{"title": "Risky", "prompt": "Make the filters clearer", "agentId": f.agent.ID, "dir": "/home/tester/site", "tool": "claude", "yolo": true, "version": 0}
	code, out, raw := f.do(t, f.cookie, "POST", "/api/v2/session-backlog", input)
	if code != 201 || out["yolo"] != true {
		t.Fatalf("save keeps the intent without a gate: %d %s", code, raw)
	}
	id := out["id"].(string)
	code, _, raw = f.do(t, f.cookie, "POST", "/api/v2/session-backlog/"+id+"/start", map[string]any{"version": 1, "prompt": "Make the filters clearer"})
	if code != 403 || !strings.Contains(raw, "yolo_not_allowed") {
		t.Fatalf("start must hit the account YOLO gate: %d %s", code, raw)
	}
	if len(f.sent()) != 0 {
		t.Fatal("nothing may be dispatched when YOLO is refused")
	}
	d, err := f.st.SessionDraftFor(f.uid, id)
	if err != nil || d.PreparedPrompt != "" || !d.Yolo {
		t.Fatalf("refused start stays editable with its choice: %+v %v", d, err)
	}
}

func TestSessionBacklogIdeaIsAPlaceholderThatCannotStart(t *testing.T) {
	f := launchAPIFixture(t, launchCaps("claude"))
	path := "/api/v2/session-backlog"
	idea := func(over map[string]any) map[string]any {
		in := map[string]any{"title": "Faster filters", "prompt": "", "agentId": f.agent.ID, "dir": "/home/tester/site", "tool": "claude", "idea": true, "version": 0}
		for k, v := range over {
			in[k] = v
		}
		return in
	}
	// A title alone is enough, and so is a note alone (the title is the client's to derive).
	code, out, raw := f.do(t, f.cookie, "POST", path, idea(nil))
	if code != 201 || out["idea"] != true || out["prompt"] != "" {
		t.Fatalf("idea with a title only: %d %s", code, raw)
	}
	id := out["id"].(string)
	for _, bad := range []map[string]any{
		{"title": ""},                 // no title and no note
		{"agentId": "not-my-machine"}, // still against one of this account's machines
		{"idea": false},               // a normal item still needs a prompt
		{"prompt": "-leading dash"},   // a note that is given is still validated
	} {
		if code, _, raw = f.do(t, f.cookie, "POST", path, idea(bad)); code != 422 {
			t.Fatalf("%v: %d %s", bad, code, raw)
		}
	}
	code, _, raw = f.do(t, f.cookie, "POST", path+"/"+id+"/start", map[string]any{"version": 1, "prompt": "Make the filters clearer"})
	if code != 422 || !strings.Contains(raw, "idea_not_startable") {
		t.Fatalf("an idea must not start: %d %s", code, raw)
	}
	if len(f.sent()) != 0 {
		t.Fatal("nothing may be dispatched for an idea")
	}
	d, err := f.st.SessionDraftFor(f.uid, id)
	if err != nil || d.PreparedPrompt != "" || !d.Idea {
		t.Fatalf("a refused idea stays an editable idea: %+v %v", d, err)
	}
	// Promoting it: add a prompt, switch the flag off, and it starts.
	code, _, raw = f.do(t, f.cookie, "PUT", path+"/"+id, idea(map[string]any{"prompt": "Make the filters clearer", "idea": false, "version": 1}))
	if code != 200 {
		t.Fatalf("promote: %d %s", code, raw)
	}
	if code, _, raw = f.do(t, f.cookie, "POST", path+"/"+id+"/start", map[string]any{"version": 2, "prompt": "Make the filters clearer"}); code != 200 {
		t.Fatalf("promoted start: %d %s", code, raw)
	}
}

func TestBacklogItemTakesAProviderOnlyForAClineChat(t *testing.T) {
	f := launchAPIFixture(t, clineProviderCaps(true))
	item := func(extra map[string]any) map[string]any {
		in := map[string]any{"title": "Source", "prompt": "Review the changes", "agentId": f.agent.ID, "dir": "/tmp", "tool": "cline", "chat": true, "images": []any{}, "version": 0}
		for k, v := range extra {
			in[k] = v
		}
		return in
	}
	for name, in := range map[string]map[string]any{
		"not a chat":      item(map[string]any{"chat": false, "provider": "cline-pass"}),
		"not Cline":       item(map[string]any{"tool": "codex", "provider": "cline-pass"}),
		"not a valid one": item(map[string]any{"provider": "bad source"}),
	} {
		code, out, raw := f.do(t, f.cookie, "POST", "/api/v2/session-backlog", in)
		if code != 422 || out["field"] != "provider" {
			t.Fatalf("%s: %d %s", name, code, raw)
		}
	}
	code, out, raw := f.do(t, f.cookie, "POST", "/api/v2/session-backlog", item(map[string]any{"provider": "cline-pass"}))
	if code != 201 || out["provider"] != "cline-pass" {
		t.Fatalf("save: %d %s", code, raw)
	}
	if code, _, raw := f.do(t, f.cookie, "POST", "/api/v2/session-backlog/"+out["id"].(string)+"/start", map[string]any{"version": out["version"], "prompt": out["prompt"]}); code != 200 {
		t.Fatalf("start: %d %s", code, raw)
	}
	if sent := f.sent(); len(sent) != 1 || sent[0].Provider != "cline-pass" {
		t.Fatalf("the source did not reach the launch: %+v", sent)
	}
}

func TestBacklogClineChatCarriesNoEffort(t *testing.T) {
	f := launchAPIFixture(t, clineProviderCaps(false))
	in := map[string]any{"title": "Cline", "prompt": "Review the changes", "agentId": f.agent.ID, "dir": "/tmp", "tool": "cline", "chat": true, "effort": "high", "images": []any{}, "version": 0}
	code, out, raw := f.do(t, f.cookie, "POST", "/api/v2/session-backlog", in)
	if code != 201 || out["effort"] != "" {
		t.Fatalf("save %d %s", code, raw)
	}
	// An item saved before this held an effort still starts, without it.
	old, err := f.st.SaveSessionDraftFor(f.uid, store.SessionDraft{Title: "Old", Prompt: "Review the changes", AgentID: f.agent.ID, Dir: "/tmp", Tool: "cline", Effort: "high", Chat: true, Version: 0}, true)
	if err != nil {
		t.Fatal(err)
	}
	if code, _, raw := f.do(t, f.cookie, "POST", "/api/v2/session-backlog/"+old.ID+"/start", map[string]any{"version": old.Version, "prompt": old.Prompt}); code != 200 {
		t.Fatalf("start %d %s", code, raw)
	}
	if sent := f.sent(); len(sent) != 1 || sent[0].Effort != "" || !sent[0].Structured {
		t.Fatalf("the effort reached the launch: %+v", sent)
	}
}

func TestBacklogRefusesAnEffortTheAgentHasNoMappingFor(t *testing.T) {
	f := launchAPIFixture(t, clineProviderCaps(false))
	item := func(tool, effort string, chat bool) map[string]any {
		return map[string]any{"title": "Effort", "prompt": "Review the changes", "agentId": f.agent.ID, "dir": "/tmp", "tool": tool, "effort": effort, "chat": chat, "images": []any{}, "version": 0}
	}
	code, out, raw := f.do(t, f.cookie, "POST", "/api/v2/session-backlog", item("opencode", "high", false))
	if code != 422 || out["field"] != "effort" {
		t.Fatalf("opencode terminal with high: %d %s", code, raw)
	}
	for name, in := range map[string]map[string]any{
		"no effort":        item("opencode", "", false),
		"an effort it has": item("claude", "high", false),
		"a chat":           item("opencode", "high", true),
	} {
		if code, _, raw := f.do(t, f.cookie, "POST", "/api/v2/session-backlog", in); code != 201 {
			t.Fatalf("%s: %d %s", name, code, raw)
		}
	}
}

func TestABacklogItemKeepsWhereItRuns(t *testing.T) {
	f := launchAPIFixture(t, launchCaps("claude"))
	in := map[string]any{"title": "In a VM", "prompt": "Fix it", "agentId": f.agent.ID, "dir": "/home/tester/site", "tool": "claude", "vm": true, "vmFrom": "folder", "version": 0}
	code, out, raw := f.do(t, f.cookie, "POST", "/api/v2/session-backlog", in)
	if code != 201 {
		t.Fatalf("save %d %s", code, raw)
	}
	code, out, raw = f.do(t, f.cookie, "GET", "/api/v2/session-backlog/"+out["id"].(string), nil)
	if code != 200 || out["vm"] != true || out["vmFrom"] != "folder" {
		t.Fatalf("read %d %s", code, raw)
	}
	in["vm"], in["vmFrom"] = false, "folder"
	if code, _, raw = f.do(t, f.cookie, "POST", "/api/v2/session-backlog", in); code != 422 {
		t.Fatalf("a source with no VM: %d %s", code, raw)
	}
}

// vmBacklogItem saves a backlog item on f's machine and a temporary project on one of that machine's VMs.
func vmBacklogItem(t *testing.T, f *launchAPI, parent store.SyncAgent) (store.SessionDraft, store.FolderProject) {
	t.Helper()
	vm := vmOf(t, f.st, f.uid, parent)
	f.connect(t, vm, launchCaps("claude"))
	d, err := f.st.SaveSessionDraftFor(f.uid, store.SessionDraft{Title: "In a VM", Prompt: "Fix it", AgentID: f.agent.ID, Tool: "claude", VM: true, VMFrom: "github"}, true)
	if err != nil {
		t.Fatal(err)
	}
	p, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: vm.ID, Dir: "/home/ubuntu/reet/repos/site", Name: "site", Origin: "acme/site", Temporary: true, Cloned: true})
	if err != nil {
		t.Fatal(err)
	}
	return d, p
}

func TestABacklogStartInAVMUsesTheVMProject(t *testing.T) {
	f := launchAPIFixture(t, launchCaps("claude"))
	d, p := vmBacklogItem(t, f, f.agent)
	code, _, raw := f.do(t, f.cookie, "POST", "/api/v2/session-backlog/"+d.ID+"/start", map[string]any{"version": d.Version, "prompt": d.Prompt, "vmProjectId": p.ID})
	if code != 200 {
		t.Fatalf("start %d %s", code, raw)
	}
	if sent := f.sent(); len(sent) != 1 || sent[0].Dir != p.Dir {
		t.Fatalf("the VM agent was sent %+v", sent)
	}
	if ops, err := f.st.TerminalSessionsFor(f.uid); err != nil || len(ops) != 1 || ops[0].AgentID != p.Host || ops[0].ProjectID == nil || *ops[0].ProjectID != p.ID {
		t.Fatalf("the session is not on the VM: %+v %v", ops, err)
	}
}

func TestABacklogStartRefusesAnotherMachinesVM(t *testing.T) {
	f := launchAPIFixture(t, launchCaps("claude"))
	other, _, err := f.st.EnrollSyncAgentVia(f.uid, "desktop", "test", "", store.EnrolledByCode)
	if err != nil {
		t.Fatal(err)
	}
	d, p := vmBacklogItem(t, f, other)
	code, out, raw := f.do(t, f.cookie, "POST", "/api/v2/session-backlog/"+d.ID+"/start", map[string]any{"version": d.Version, "prompt": d.Prompt, "vmProjectId": p.ID})
	if code != 422 || out["code"] != "vm_project_mismatch" || len(f.sent()) != 0 {
		t.Fatalf("%d %s %+v", code, raw, f.sent())
	}
}

// An item switched back to the machine after its VM was made never starts in that VM.
func TestABacklogStartRefusesAVMForAnItemNoLongerInOne(t *testing.T) {
	f := launchAPIFixture(t, launchCaps("claude"))
	d, p := vmBacklogItem(t, f, f.agent)
	d.VM, d.VMFrom = false, ""
	d, err := f.st.SaveSessionDraftFor(f.uid, d, false)
	if err != nil {
		t.Fatal(err)
	}
	code, out, raw := f.do(t, f.cookie, "POST", "/api/v2/session-backlog/"+d.ID+"/start", map[string]any{"version": d.Version, "prompt": d.Prompt, "vmProjectId": p.ID})
	if code != 422 || out["code"] != "vm_project_mismatch" || len(f.sent()) != 0 {
		t.Fatalf("%d %s %+v", code, raw, f.sent())
	}
}

func TestABacklogStartInAVMNeedsItsVMProject(t *testing.T) {
	f := launchAPIFixture(t, launchCaps("claude"))
	d, _ := vmBacklogItem(t, f, f.agent)
	code, out, raw := f.do(t, f.cookie, "POST", "/api/v2/session-backlog/"+d.ID+"/start", map[string]any{"version": d.Version, "prompt": d.Prompt})
	if code != 422 || out["code"] != "vm_project_required" || len(f.sent()) != 0 {
		t.Fatalf("%d %s %+v", code, raw, f.sent())
	}
}

// A copied project's sessions start in the copy itself, so its work is the work that comes back (ruling 8).
func TestABacklogStartInACopiedVMHasNoWorktree(t *testing.T) {
	f := launchAPIFixture(t, launchCaps("claude"))
	vm := vmOf(t, f.st, f.uid, f.agent)
	caps := launchCaps("claude")
	caps.Worktree = true
	f.connect(t, vm, caps)
	like, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent.ID, Dir: "/home/u/site", Name: "site", IsRepo: true})
	if err != nil {
		t.Fatal(err)
	}
	d, err := f.st.SaveSessionDraftFor(f.uid, store.SessionDraft{Title: "In a VM", Prompt: "Fix it", AgentID: f.agent.ID, ProjectID: like.ID, Dir: like.Dir, Tool: "claude", Worktree: true, VM: true, VMFrom: "folder"}, true)
	if err != nil {
		t.Fatal(err)
	}
	p, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: vm.ID, Dir: "/home/ubuntu/reet/repos/site", Name: "site copy", IsRepo: true, CopiedFrom: like.ID, Temporary: true})
	if err != nil {
		t.Fatal(err)
	}
	code, _, raw := f.do(t, f.cookie, "POST", "/api/v2/session-backlog/"+d.ID+"/start", map[string]any{"version": d.Version, "prompt": d.Prompt, "vmProjectId": p.ID})
	if code != 200 {
		t.Fatalf("start %d %s", code, raw)
	}
	if sent := f.sent(); len(sent) != 1 || sent[0].Dir != p.Dir || sent[0].Worktree != "" {
		t.Fatalf("the VM agent was sent %+v", sent)
	}
}
