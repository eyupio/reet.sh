package api

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/projectrun"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// isolatedFixture is a machine with a project at /home/tester/site that keeps agents to a worktree, and one at
// /home/tester/docs that does not.
func isolatedFixture(t *testing.T) (f *launchAPI, site, docs store.FolderProject) {
	t.Helper()
	caps := chatCaps()
	caps.AgentsV2, caps.Worktree, caps.ACPWorktree, caps.BaseFresh, caps.With = true, true, true, true, true
	f = launchAPIFixture(t, caps)
	f.reply = reportsItsWorktree(nil)
	save := func(p store.FolderProject) store.FolderProject {
		p.Host, p.IsRepo = f.agent.ID, true
		saved, err := f.st.CreateFolderProjectFor(f.uid, p)
		if err != nil {
			t.Fatal(err)
		}
		return saved
	}
	return f, save(store.FolderProject{Dir: "/home/tester/site", Name: "Site", Isolation: store.IsolationWorktree}), save(store.FolderProject{Dir: "/home/tester/docs", Name: "Docs"})
}

func TestAProjectThatRequiresAWorktreeRefusesAnAgentInItsFolder(t *testing.T) {
	f, site, docs := isolatedFixture(t)
	launch := func(dir string, extra map[string]any) map[string]any {
		body := map[string]any{"tool": "opencode", "dir": dir, "prompt": launchTestPrompt}
		for k, v := range extra {
			body[k] = v
		}
		return launchBody(f.agent.ID, terminalbroker.ID(), body)
	}
	for name, body := range map[string]map[string]any{
		"a folder inside it":     launch("/home/tester/site/web", nil),
		"beside a worktree":      launch("/home/tester/notes", map[string]any{"with": []map[string]any{{"projectId": site.ID, "label": "change"}}}),
		"continued where it was": launch("/home/tester/site", map[string]any{"prompt": "", "resume": true}),
	} {
		code, out, raw := f.create(t, body)
		if code != http.StatusConflict || out["code"] != "isolation_required" || !strings.HasPrefix(out["error"].(string), "Site only lets agents work in a worktree or a microVM. ") {
			t.Errorf("%s: %d %s", name, code, raw)
		}
	}
	if sent := f.sent(); len(sent) != 0 {
		t.Fatalf("the machine was asked: %+v", sent)
	}
	if sessions, _ := f.st.TerminalSessionsFor(f.uid); len(sessions) != 0 {
		t.Fatalf("a refusal left %d sessions", len(sessions))
	}
	// In its folder it is given a worktree, as any saved repository is; one of reet's worktrees is not its folder; a
	// folder that only starts with the same letters is another; a terminal is not an agent; and Docs asks for nothing.
	for name, body := range map[string]map[string]any{
		"its folder":     launch("/home/tester/site", nil),
		"a worktree":     launch("/home/tester/.reet/worktrees/site/site/0123456789abcdef", nil),
		"a near name":    launch("/home/tester/site-two", nil),
		"a terminal":     launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"dir": "/home/tester/site"}),
		"inside another": launch(docs.Dir+"/guides", nil),
	} {
		if code, _, raw := f.create(t, body); code != http.StatusOK {
			t.Errorf("%s: %d %s", name, code, raw)
		}
	}
	for _, c := range f.sent() {
		if c.Tool != "" && c.Dir == site.Dir && c.Worktree == "" {
			t.Fatalf("an agent was sent to the project's folder: %+v", c)
		}
	}
}

// A start whose reply was lost is answered with the session it made, though the project has asked for a worktree since.
func TestAStartMadeBeforeAWorktreeWasRequiredIsStillAnswered(t *testing.T) {
	f, _, docs := isolatedFixture(t)
	body := launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "opencode", "dir": docs.Dir + "/guides", "prompt": launchTestPrompt})
	code, first, raw := f.create(t, body)
	if code != http.StatusOK {
		t.Fatal(code, raw)
	}
	docs.Isolation = store.IsolationWorktree
	if _, err := f.st.UpdateFolderProjectFor(f.uid, docs, docs.Version); err != nil {
		t.Fatal(err)
	}
	if code, again, raw := f.create(t, body); code != http.StatusOK || again["id"] != first["id"] || len(f.sent()) != 1 {
		t.Fatal(code, raw, len(f.sent()))
	}
}

// Factory's own start, and the gate every session is reserved through, refuse it too.
func TestFactoryAndTheStartGateKeepTheProjectsRule(t *testing.T) {
	f, site, _ := isolatedFixture(t)
	start := func(dir string) error {
		_, _, err := (outcomeStarter{f.srv.s}).StartOutcomeSession(t.Context(), f.uid, gaffer.OutcomeLaunch{
			AgentID: f.agent.ID, RequestID: terminalbroker.ID(), Title: "Export API", Tool: "opencode", Dir: dir, Trust: true, Prompt: "Add the CSV export endpoint."})
		return err
	}
	if err := start(site.Dir + "/web"); err == nil || !strings.Contains(err.Error(), "Site only lets agents work in a worktree") {
		t.Fatal(err)
	}
	if err := start(site.Dir); err != nil {
		t.Fatal(err)
	}
	_, _, err := f.srv.s.terminals.CreateSession(t.Context(), f.uid, f.agent.ID, terminalbroker.ID(), terminalproto.Create{Dir: site.Dir, Tool: "opencode", Cols: 80, Rows: 24, Title: "Direct"})
	if err == nil || !strings.Contains(err.Error(), "Site only lets agents work in a worktree") || len(f.sent()) != 1 {
		t.Fatal(err, len(f.sent()))
	}
}

// Starting in several projects with worktrees off is refused as a whole; a member that comes to need one after that
// fails in words, and is known to have started nothing.
func TestAStartInSeveralProjectsKeepsTheProjectsRule(t *testing.T) {
	f := runMachineFixture(t)
	ids := f.folders(t, "/home/tester/site", "/home/tester/api")
	require := func(isolation string) {
		t.Helper()
		p, err := f.st.FolderProjectFor(f.uid, ids[1])
		if err != nil {
			t.Fatal(err)
		}
		p.Isolation = isolation
		if _, err := f.st.UpdateFolderProjectFor(f.uid, p, p.Version); err != nil {
			t.Fatal(err)
		}
	}
	require(store.IsolationWorktree)
	body := selectionBody(terminalbroker.ID(), ids)
	body["worktree"] = false
	if code, out, raw := f.do(t, f.cookie, "POST", "/api/v2/folder-projects/runs", body); code != http.StatusConflict || out["code"] != "isolation_required" {
		t.Fatal(code, raw)
	}
	require("")
	f.decide = func(in terminalproto.Create) terminalproto.Body {
		if strings.HasSuffix(in.Dir, "/api") {
			return terminalproto.Result{Code: terminalproto.Capacity}
		}
		return nil
	}
	code, out, raw := f.do(t, f.cookie, "POST", "/api/v2/folder-projects/runs", body)
	if code != http.StatusCreated {
		t.Fatal(code, raw)
	}
	runID := out["id"].(string)
	f.settled(t, runID, notRunning)
	require(store.IsolationWorktree)
	f.decide = nil
	if code, _, raw := f.do(t, f.cookie, "POST", "/api/v2/folder-projects/runs/"+runID+"/members/1/retry", map[string]any{}); code >= 300 {
		t.Fatal(code, raw)
	}
	if run := f.settled(t, runID, notRunning); run.Members[1].Code != projectrun.CodeIsolationRequired {
		t.Fatalf("%+v", run.Members)
	}
	if runMemberSentences[projectrun.CodeIsolationRequired] == "" {
		t.Fatal("the refusal has no words")
	}
}

func TestIsolationIsAProjectSettingForARepository(t *testing.T) {
	f, _, docs := isolatedFixture(t)
	path := "/api/v2/folder-projects/" + docs.ID
	patch := func(body map[string]any) (int, map[string]any, string) {
		t.Helper()
		return f.do(t, f.cookie, "PATCH", path, body)
	}
	if code, out, raw := patch(map[string]any{"isolation": "worktree"}); code != http.StatusOK || out["isolation"] != "worktree" {
		t.Fatal(code, raw)
	}
	if code, out, raw := patch(map[string]any{"isolation": "sandbox"}); code != 422 || out["code"] != "invalid_isolation" {
		t.Fatal(code, raw)
	}
	// It is never dropped for the person when the folder stops being a repository.
	if code, out, raw := patch(map[string]any{"isRepo": false}); code != 422 || out["code"] != "isolation_needs_git" {
		t.Fatal(code, raw)
	}
	if code, out, raw := patch(map[string]any{"name": "Guides"}); code != http.StatusOK || out["isolation"] != "worktree" {
		t.Fatal(code, raw)
	}
	if code, out, raw := patch(map[string]any{"isolation": ""}); code != http.StatusOK || out["isolation"] != nil {
		t.Fatal(code, raw)
	}
}

// Bringing back a chat that ended in the project's folder would start its agent there again.
func TestAChatInTheProjectsFolderIsNotBroughtBack(t *testing.T) {
	f := launchAPIFixture(t, reattachCaps())
	session := lostChat(t, f)
	row, err := f.st.TerminalSessionFor(f.uid, session)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent.ID, Dir: row.Dir, Name: "Site", IsRepo: true, Isolation: store.IsolationWorktree}); err != nil {
		t.Fatal(err)
	}
	code, out, raw := f.do(t, f.cookie, "POST", reattachPath(session), nil)
	f.mu.Lock()
	asked := len(f.reattaches)
	f.mu.Unlock()
	if code != http.StatusConflict || out["code"] != "isolation_required" || !strings.Contains(raw, "cannot continue there") || asked != 0 {
		t.Fatal(code, raw, asked)
	}
}

// Switching a chat between Gaffer and the TUI starts its agent again in the project's folder.
func TestASessionInTheProjectsFolderIsNotSwitched(t *testing.T) {
	f := launchAPIFixture(t, modeCaps())
	session := modeChat(t, f)
	row, err := f.st.TerminalSessionFor(f.uid, session)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent.ID, Dir: row.Dir, Name: "Site", IsRepo: true, Isolation: store.IsolationWorktree}); err != nil {
		t.Fatal(err)
	}
	code, out, raw := f.do(t, f.cookie, "POST", modePath(session), map[string]any{"mode": "terminal"})
	f.mu.Lock()
	asked := len(f.modes)
	f.mu.Unlock()
	if code != http.StatusConflict || out["code"] != "isolation_required" || !strings.Contains(raw, "cannot continue there") || asked != 0 {
		t.Fatal(code, raw, asked)
	}
}

// A machine starts an agent given no folder in its home, which can be the project.
func TestAnAgentGivenNoFolderIsKeptOutOfAProjectAtHome(t *testing.T) {
	f, _, _ := isolatedFixture(t)
	start := func() (int, map[string]any, string) {
		return f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "opencode", "dir": "", "prompt": launchTestPrompt}))
	}
	if code, _, raw := start(); code != http.StatusOK {
		t.Fatal("no project is at home", code, raw)
	}
	if _, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent.ID, Dir: "/home/tester", Name: "Dotfiles", IsRepo: true, Isolation: store.IsolationWorktree}); err != nil {
		t.Fatal(err)
	}
	if code, out, raw := start(); code != http.StatusConflict || out["code"] != "isolation_required" || len(f.sent()) != 1 {
		t.Fatal(code, raw)
	}
}

// A chat that is running is answered as before: the rule speaks only for one that would be started again.
func TestARunningChatIsNotToldItCannotContinue(t *testing.T) {
	f := launchAPIFixture(t, reattachCaps())
	session := modeChat(t, f)
	row, err := f.st.TerminalSessionFor(f.uid, session)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent.ID, Dir: row.Dir, Name: "Site", IsRepo: true, Isolation: store.IsolationWorktree}); err != nil {
		t.Fatal(err)
	}
	if code, out, raw := f.do(t, f.cookie, "POST", reattachPath(session), nil); code != http.StatusConflict || out["code"] != "chat_reattach_not_closed" {
		t.Fatal(code, raw)
	}
}

// When the rule cannot be read nothing starts, and the answer does not claim that the project has one.
func TestAnUnreadableRuleStartsNothing(t *testing.T) {
	f, _, docs := isolatedFixture(t)
	if err := f.st.Close(); err != nil {
		t.Fatal(err)
	}
	var held *terminalbroker.IsolationRequiredError
	err := f.srv.s.isolationRefusal(f.uid, f.agent.ID, terminalbroker.ID(), terminalproto.Create{Tool: "opencode", Dir: docs.Dir + "/guides"})
	if !errors.As(err, &held) || !held.Unread || isolationCode(held) != "isolation_unread" {
		t.Fatal(err)
	}
}

// onlyInVMs has a project keep its agents to microVMs.
func onlyInVMs(t *testing.T, st *store.Store, uid int64, id string) {
	t.Helper()
	p, err := st.FolderProjectFor(uid, id)
	if err != nil {
		t.Fatal(err)
	}
	p.Isolation = store.IsolationVM
	if _, err := st.UpdateFolderProjectFor(uid, p, p.Version); err != nil {
		t.Fatal(err)
	}
}

// A project that keeps agents to microVMs refuses one on the machine wherever it would work: in the folder, in a new
// worktree of it, in one made before, as another session's folder, or as Factory's or a direct start.
func TestAProjectThatRequiresAMicroVMRefusesAnAgentOnTheMachine(t *testing.T) {
	f, site, docs := isolatedFixture(t)
	launch := func(dir string, extra map[string]any) map[string]any {
		body := map[string]any{"tool": "opencode", "dir": dir, "prompt": launchTestPrompt}
		for k, v := range extra {
			body[k] = v
		}
		return launchBody(f.agent.ID, terminalbroker.ID(), body)
	}
	// A worktree made while one was enough: reet remembers what it was made from.
	code, out, raw := f.create(t, launch(site.Dir, nil))
	if code != http.StatusOK || out["worktreePath"] == nil {
		t.Fatal(code, raw)
	}
	made := out["worktreePath"].(string)
	onlyInVMs(t, f.st, f.uid, site.ID)
	before := len(f.sent())
	const unrecorded = "/home/tester/.reet/worktrees/old/site/0123456789abcdef"
	for name, c := range map[string]struct {
		body map[string]any
		says string
	}{
		"its folder, given a worktree":  {launch(site.Dir, nil), "in a microVM instead"},
		"a folder inside it":            {launch(site.Dir+"/web", nil), "in a microVM instead"},
		"a worktree made of it":         {launch(made, nil), "in a microVM instead"},
		"a folder within that worktree": {launch(made+"/web", nil), "in a microVM instead"},
		"a worktree nobody recorded":    {launch(unrecorded, nil), "in a microVM instead"},
		"beside another folder":         {launch(docs.Dir, map[string]any{"with": []map[string]any{{"projectId": site.ID, "label": "change"}}}), "Leave it out"},
		"continued in its worktree":     {launch(made, map[string]any{"prompt": "", "resume": true}), "cannot continue"},
	} {
		code, out, raw := f.create(t, c.body)
		if code != http.StatusConflict || out["code"] != "isolation_required" || !strings.HasPrefix(out["error"].(string), "Site only lets agents work in a microVM. ") || !strings.Contains(raw, c.says) {
			t.Errorf("%s: %d %s", name, code, raw)
		}
	}
	_, _, err := (outcomeStarter{f.srv.s}).StartOutcomeSession(t.Context(), f.uid, gaffer.OutcomeLaunch{
		AgentID: f.agent.ID, RequestID: terminalbroker.ID(), Title: "Review", Tool: "opencode", Dir: made, Trust: true, Prompt: "Review it."})
	if err == nil || !strings.Contains(err.Error(), "Site only lets agents work in a microVM") {
		t.Error("a later stage of an outcome on the machine:", err)
	}
	_, _, err = f.srv.s.terminals.CreateSession(t.Context(), f.uid, f.agent.ID, terminalbroker.ID(), terminalproto.Create{Dir: site.Dir, Worktree: "0123456789abcdef", Project: "site", Tool: "opencode", Cols: 80, Rows: 24, Title: "Direct"})
	if err == nil || !strings.Contains(err.Error(), "Site only lets agents work in a microVM") {
		t.Error("the start gate:", err)
	}
	if len(f.sent()) != before {
		t.Fatalf("the machine was asked: %+v", f.sent()[before:])
	}
	// Another repository's worktree is not Site's, though made on the same machine; and a terminal is not an agent.
	for name, body := range map[string]map[string]any{
		"another worktree":            launch("/home/tester/.reet/worktrees/old/docs/0123456789abcdef", nil),
		"a terminal in Site's folder": launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"dir": site.Dir}),
	} {
		if code, _, raw := f.create(t, body); code != http.StatusOK {
			t.Errorf("%s: %d %s", name, code, raw)
		}
	}
}

// Where one project's folder is inside another's, the stricter rule is the one kept.
func TestTheStricterOfTwoNestedProjectsIsKept(t *testing.T) {
	f, site, _ := isolatedFixture(t)
	if _, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent.ID, Dir: site.Dir + "/web", Name: "Web", IsRepo: true, Isolation: store.IsolationVM}); err != nil {
		t.Fatal(err)
	}
	held, err := f.srv.s.isolatedProjectAt(f.uid, f.agent.ID, site.Dir+"/web", false)
	if err != nil || held == nil || held.Name != "Web" {
		t.Fatal(held, err)
	}
}

// A chat that worked in a worktree on the machine is not brought back there once the project asks for a microVM.
func TestAChatInAWorktreeIsNotBroughtBackWhereAMicroVMIsRequired(t *testing.T) {
	f := launchAPIFixture(t, reattachCaps())
	session := lostChat(t, f)
	row, err := f.st.TerminalSessionFor(f.uid, session)
	if err != nil {
		t.Fatal(err)
	}
	project, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent.ID, Dir: "/home/tester/site", Name: "Site", IsRepo: true, Isolation: store.IsolationWorktree})
	if err != nil {
		t.Fatal(err)
	}
	row.Dir, row.WorktreePath = "/home/tester/.reet/worktrees/x/site/0123456789abcdef", "/home/tester/.reet/worktrees/x/site/0123456789abcdef"
	if err := f.srv.s.reattachIsolationRefusal(f.uid, row); err != nil {
		t.Fatal("a worktree was enough:", err)
	}
	onlyInVMs(t, f.st, f.uid, project.ID)
	if err := f.srv.s.reattachIsolationRefusal(f.uid, row); err == nil || !strings.Contains(err.Error(), "cannot continue") {
		t.Fatal(err)
	}
}

// Worktrees do not make a start in several projects one that such a project takes.
func TestAStartInSeveralProjectsIsRefusedWhereAMicroVMIsRequired(t *testing.T) {
	f := runMachineFixture(t)
	ids := f.folders(t, "/home/tester/site", "/home/tester/api")
	onlyInVMs(t, f.st, f.uid, ids[1])
	body := selectionBody(terminalbroker.ID(), ids)
	body["worktree"] = true
	if code, out, raw := f.do(t, f.cookie, "POST", "/api/v2/folder-projects/runs", body); code != http.StatusConflict || out["code"] != "isolation_required" || !strings.Contains(raw, "only lets agents work in a microVM. Leave it out") {
		t.Fatal(code, raw)
	}
}

// The machine names a worktree after the folder a link leads to, so its name says nothing of a project saved at the link.
// And a project saved at a worktree is kept to its own setting, whatever the project the worktree came from asks.
func TestAWorktreeOfALinkedProjectAndAProjectAtAWorktreeKeepTheRule(t *testing.T) {
	f, site, _ := isolatedFixture(t)
	save := func(dir, name, isolation string) store.FolderProject {
		t.Helper()
		p, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent.ID, Dir: dir, Name: name, IsRepo: true, Isolation: isolation})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	made := func(dir string, with ...map[string]any) string {
		t.Helper()
		body := map[string]any{"tool": "opencode", "dir": dir, "prompt": launchTestPrompt}
		if len(with) > 0 {
			body["with"] = with
		}
		code, out, raw := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), body))
		if code != http.StatusOK || out["worktreePath"] == nil {
			t.Fatal(code, raw)
		}
		return out["worktreePath"].(string)
	}
	linked := save("/home/tester/www", "WWW", "")
	// Here the link is in a folder with the repository's own name, which is not where the worktree came from.
	nested := save("/home/tester/deploy/site/current", "Current", "")
	// And a session that only read a project's folder says nothing about whose worktree it had.
	free, read := save("/home/tester/free", "Free", ""), save("/home/tester/read", "Read", "")
	ofLinked, ofSite, ofNested := made(linked.Dir), made(site.Dir), made(nested.Dir)
	ofFree := made(free.Dir, map[string]any{"projectId": read.ID, "label": "reference"})
	onlyInVMs(t, f.st, f.uid, linked.ID)
	onlyInVMs(t, f.st, f.uid, nested.ID)
	onlyInVMs(t, f.st, f.uid, read.ID)
	save(ofSite, "Trial", store.IsolationVM)
	if held, err := f.srv.s.isolatedProjectAt(f.uid, f.agent.ID, ofFree, false); err != nil || held != nil {
		t.Errorf("another project's worktree is held: %+v %v", held, err)
	}
	for dir, want := range map[string]string{ofLinked: "WWW", ofNested: "Current", ofSite: "Trial", ofSite + "/web": "Trial"} {
		held, err := f.srv.s.isolatedProjectAt(f.uid, f.agent.ID, dir, false)
		if err != nil || held == nil || held.Name != want {
			t.Errorf("%s: %+v %v", dir, held, err)
		}
	}
}

func TestAProjectOnAMicroVMIsNotToldToUseOne(t *testing.T) {
	f, _, p := emptyVM(t)
	if code, out := f.patchProject(t, p.ID, map[string]any{"isRepo": true, "isolation": "vm"}); code != 422 || out["code"] != "isolation_in_vm" {
		t.Fatal(code, out)
	}
}

func TestOnlyARepositoryCanRequireAMicroVM(t *testing.T) {
	f, _, docs := isolatedFixture(t)
	path := "/api/v2/folder-projects/" + docs.ID
	if code, out, raw := f.do(t, f.cookie, "PATCH", path, map[string]any{"isolation": "vm"}); code != http.StatusOK || out["isolation"] != "vm" {
		t.Fatal(code, raw)
	}
	if code, out, raw := f.do(t, f.cookie, "PATCH", path, map[string]any{"isRepo": false}); code != 422 || out["code"] != "isolation_needs_git" {
		t.Fatal(code, raw)
	}
}

// A session asked for over MCP, by the command or by Gaffer starts in a microVM, and is refused on the machine or where
// the machine cannot make one, with no word of starting on the machine instead.
func TestAServerStartInAProjectThatRequiresAMicroVM(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady})
	like := f.savedLike(t, "acme/site")
	onlyInVMs(t, f.st, f.uid, like.ID)
	if vm := f.startAndWait(t, sessionStartInput{RequestID: strings.Repeat("1", 32), Machine: "STUDIO", ProjectID: like.ID, Tool: "opencode", Prompt: "Tidy", By: "mcp"}); vm.State != "started" || vm.Where != "vm" {
		t.Fatalf("%+v", vm)
	}
	sent := len(f.sentRequests())
	_, err := f.srv.s.startAgentSession(f.uid, sessionStartInput{RequestID: strings.Repeat("2", 32), Machine: f.agent, ProjectID: like.ID, Tool: "opencode", Prompt: "Hi", Where: "machine", By: "mcp"})
	refusedWith(t, err, like.Name+" only lets agents work in a microVM, so a session cannot start on the machine itself.")
	if len(f.sentRequests()) != sent {
		t.Fatal("the machine was asked")
	}
	f = serverStarts(t, vmCloneHost{})
	like = f.savedLike(t, "acme/site")
	onlyInVMs(t, f.st, f.uid, like.ID)
	_, err = f.srv.s.startAgentSession(f.uid, sessionStartInput{RequestID: strings.Repeat("3", 32), Machine: f.agent, ProjectID: like.ID, Tool: "opencode", Prompt: "Hi", By: "mcp"})
	if err == nil || !strings.HasPrefix(err.Error(), like.Name+" only lets agents work in a microVM") || strings.Contains(err.Error(), "where") {
		t.Fatal(err)
	}
}

func TestAnMCPOutcomeInAProjectThatRequiresAMicroVM(t *testing.T) {
	s, user, write, project := vmFactory(t, 1, false)
	onlyInVMs(t, s.st, user.ID, project)
	for want, args := range map[string]map[string]any{
		"site only lets agents work in a microVM, so these pipelines cannot run on the machine itself. ":            vmStartArgs(project, 1, false),
		"site only lets agents work in a microVM, and studio has room for 1, and this plan has 2 pipelines. Remove": vmStartArgs(project, 2, nil),
	} {
		if _, err := s.executeMCPFactory(t.Context(), write, "reet_start_outcome", args); err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Fatalf("want %q, got %v", want, err)
		}
	}
	if rows, _ := s.st.GafferOutcomesFor(user.ID); len(rows) != 0 {
		t.Fatalf("an outcome was saved: %+v", rows)
	}
	// The machine's own agents are not judged: none of the pipelines runs there.
	host := mustProject(t, s, user.ID, project).Host
	rec, err := s.st.RemoteCapabilitiesFor(user.ID, host)
	if err != nil {
		t.Fatal(err)
	}
	rec.Capabilities.ACPAgents = &[]terminalproto.ACPAgent{{Tool: "opencode", Adapter: "opencode", State: "missing"}}
	if _, err := s.st.BeginRemoteConnectionFor(user.ID, host, strings.Repeat("2", 32), rec.Capabilities); err != nil {
		t.Fatal(err)
	}
	if out, err := s.executeMCPFactory(t.Context(), write, "reet_start_outcome", vmStartArgs(project, 1, nil)); err != nil || out["each_in_vm"] != true {
		t.Fatal(out, err)
	}
}

// The browser's outcome is not judged by the agents of a machine none of its pipelines will run on.
func TestAnOutcomeThatRequiresAMicroVMIsNotJudgedByTheMachinesAgents(t *testing.T) {
	caps := chatCaps()
	caps.ACPAgents = &[]terminalproto.ACPAgent{{Tool: "opencode", Adapter: "opencode", State: "missing"}}
	f := launchAPIFixture(t, caps)
	p, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent.ID, Dir: "/home/tester/site", Name: "Site", IsRepo: true})
	if err != nil {
		t.Fatal(err)
	}
	in := gaffer.OutcomeInput{ProjectID: p.ID, Tool: "opencode"}
	if missing := f.srv.s.outcomeAgentMissing(f.uid, in); missing != "opencode" {
		t.Fatalf("on the machine: %q", missing)
	}
	onlyInVMs(t, f.st, f.uid, p.ID)
	if missing := f.srv.s.outcomeAgentMissing(f.uid, in); missing != "" {
		t.Fatalf("in a microVM: %q", missing)
	}
}
