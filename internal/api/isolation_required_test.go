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
