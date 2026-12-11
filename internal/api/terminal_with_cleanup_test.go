package api

import (
	"context"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const withTestLibPath = "/home/tester/.reet/worktrees/my-project/lib/" + worktreeTestRun

// endedWithSession is endedWorktreeSession for a session that also had a
// worktree made for an extra folder, /home/tester/lib.
func endedWithSession(t *testing.T, f *launchAPI) string {
	t.Helper()
	rec, err := f.st.RemoteCapabilitiesFor(f.uid, f.agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	create := terminalproto.Create{Title: "Agent", Cols: 80, Rows: 24, Tool: "claude", Dir: "/home/tester/site", Worktree: worktreeTestRun, Project: worktreeTestProject,
		With: terminalproto.EncodeWith([]terminalproto.WithDir{{Dir: "/home/tester/lib", Label: "change", Worktree: true}, {Dir: "/home/tester/docs", Label: "reference"}})}
	session, _, err := f.st.ReserveTerminalCreateFor(f.uid, f.agent.ID, terminalbroker.ID(), rec.Generation, create)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.st.RecordTerminalWorktreeFor(f.uid, f.agent.ID, session.ID, worktreeTestPath, "site"); err != nil {
		t.Fatal(err)
	}
	zero := 0
	for _, step := range []struct {
		state terminalproto.SessionState
		exit  *int
	}{{terminalproto.Running, nil}, {terminalproto.Exited, &zero}} {
		if err := f.st.ObserveTerminalStateFor(f.uid, f.agent.ID, session.ID, rec.Generation, step.state, step.exit); err != nil {
			t.Fatal(err)
		}
	}
	return session.ID
}

// answerByRepo answers each worktree question from its repository's state.
func answerByRepo(f *launchAPI, states map[string]*terminalproto.WorktreeState) {
	f.answer(func(body terminalproto.Body) terminalproto.Body {
		switch b := body.(type) {
		case terminalproto.WorktreeStatus:
			return *states[b.Repo]
		case terminalproto.WorktreeRemove:
			return terminalproto.WorktreeResult{Code: terminalproto.OK, Path: states[b.Repo].Path, Branch: worktreeTestBranch}
		}
		return nil
	})
}

func TestMaintenanceListsAndCleansAnExtraFoldersWorktreeOnItsOwn(t *testing.T) {
	f := launchAPIFixture(t, worktreeCaps("claude"))
	endedWithSession(t, f)
	answerByRepo(f, map[string]*terminalproto.WorktreeState{
		"site": {Path: worktreeTestPath, Branch: worktreeTestBranch},
		"lib":  {Path: withTestLibPath, Branch: worktreeTestBranch},
	})
	scan := func() []any {
		code, out, raw := f.do(t, f.cookie, "POST", "/api/v2/maintenance/worktrees/scan", map[string]any{"minAgeDays": 0})
		if code != 200 {
			t.Fatal(code, raw)
		}
		items, _ := out["items"].([]any)
		return items
	}
	items := scan()
	if len(items) != 2 || items[1].(map[string]any)["repo"] != "lib" || items[1].(map[string]any)["extra"] != true || items[0].(map[string]any)["extra"] != nil {
		t.Fatal("scan", items)
	}
	clean := func(repo string) {
		t.Helper()
		req := map[string]any{"items": []map[string]any{{"agentId": f.agent.ID, "project": worktreeTestProject, "repo": repo, "run": worktreeTestRun}}}
		if code, _, raw := f.do(t, f.cookie, "POST", "/api/v2/maintenance/worktrees/clean", req); code != 200 {
			t.Fatal(code, raw)
		}
	}
	// Removing the extra folder's worktree does not mark the session's own as gone.
	clean("lib")
	if items := scan(); len(items) != 1 || items[0].(map[string]any)["repo"] != "site" {
		t.Fatal("after cleaning the extra", items)
	}
	clean("site")
	if items := scan(); len(items) != 0 {
		t.Fatal("everything is removed but still listed", items)
	}
}

func TestRemovingASessionRemovesItsExtraWorktreesFirstAndKeepsUnsavedOnes(t *testing.T) {
	f := launchAPIFixture(t, worktreeCaps("claude"))
	id := endedWithSession(t, f)
	site := &terminalproto.WorktreeState{Path: worktreeTestPath, Branch: worktreeTestBranch}
	lib := &terminalproto.WorktreeState{Path: withTestLibPath, Branch: worktreeTestBranch, Changed: 1}
	answerByRepo(f, map[string]*terminalproto.WorktreeState{"site": site, "lib": lib})
	sess, err := f.st.TerminalSessionFor(f.uid, id)
	if err != nil {
		t.Fatal(err)
	}
	removed := func() (repos []string) {
		for _, b := range f.worktreeSent() {
			if r, ok := b.(terminalproto.WorktreeRemove); ok {
				repos = append(repos, r.Repo)
			}
		}
		return
	}
	hold := f.srv.s.releaseSessionWorktree(context.Background(), f.uid, sess, worktreeConfirm{})
	if hold == nil || hold.Code != "worktree_extra_unsaved" || len(removed()) != 0 {
		t.Fatal("unsaved work in an extra folder must hold the removal, removing nothing", hold, removed())
	}
	lib.Changed = 0
	if hold := f.srv.s.releaseSessionWorktree(context.Background(), f.uid, sess, worktreeConfirm{}); hold != nil {
		t.Fatal(hold)
	}
	if got := removed(); len(got) != 2 || got[0] != "lib" || got[1] != "site" {
		t.Fatal("removed", got)
	}
}
