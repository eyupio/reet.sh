package api

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// pruneMachine answers a session's worktree questions, and keeps branches for each repository.
type pruneMachine struct {
	branches map[string][]string
	plans    chan string   // the folder each plan was asked for
	hold     chan struct{} // when set, a plan waits for it
	asked    atomic.Int32  // how many prune requests are being answered
	overlap  atomic.Bool   // a machine would have refused one of them
}

func (m *pruneMachine) answer(body terminalproto.Body) terminalproto.Body {
	oid := strings.Repeat("a", 40)
	switch body.(type) {
	case terminalproto.BranchSync, terminalproto.BranchPrunePlan, terminalproto.BranchPrune:
		if m.asked.Add(1) > 1 {
			m.overlap.Store(true)
		}
		defer m.asked.Add(-1)
		time.Sleep(time.Millisecond)
	}
	switch b := body.(type) {
	case terminalproto.WorktreeStatus:
		return terminalproto.WorktreeState{Path: map[string]string{"site": worktreeTestPath, "lib": withTestLibPath}[b.Repo], Branch: worktreeTestBranch}
	case terminalproto.WorktreeRemove:
		return terminalproto.WorktreeResult{Code: terminalproto.OK, Path: map[string]string{"site": worktreeTestPath, "lib": withTestLibPath}[b.Repo], Branch: worktreeTestBranch}
	case terminalproto.BranchSync:
		return terminalproto.BranchSyncResult{Status: terminalproto.BranchSyncCurrent, Base: "main"}
	case terminalproto.BranchPrunePlan:
		m.plans <- b.Dir
		if m.hold != nil {
			<-m.hold
		}
		// Two at a time, as a long list is cut.
		names := m.branches[b.Dir]
		out := terminalproto.BranchPrunePlanResult{Default: "main", Base: "main", More: len(names) > 2}
		for _, name := range names[:min(2, len(names))] {
			out.Branches = append(out.Branches, terminalproto.BranchPruneBranch{Name: name, OID: oid})
		}
		return out
	case terminalproto.BranchPrune:
		out := terminalproto.BranchPruneResult{}
		for _, target := range b.Branches {
			m.branches[b.Dir] = slices.DeleteFunc(m.branches[b.Dir], func(name string) bool { return name == target.Name })
			out.Deleted = append(out.Deleted, target.Name)
		}
		return out
	}
	return nil
}

func autoPrunesDone(t *testing.T, s *server) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		s.autoPruneMu.Lock()
		left := len(s.autoPrunes)
		s.autoPruneMu.Unlock()
		if left == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("a clean-up never ended")
		}
	}
}

// A session started on its own, not by a project run, has its repository's merged branches pruned once its worktree
// goes; so does the repository of an extra folder. A long-lived branch is left.
func TestRemovingASessionPrunesTheMergedBranchesOfItsRepositories(t *testing.T) {
	caps := worktreeCaps("claude")
	caps.BranchPrune, caps.BranchSync = true, true
	f := launchAPIFixture(t, caps)
	id := endedWithSession(t, f)
	m := &pruneMachine{plans: make(chan string, 20), branches: map[string][]string{
		"/home/tester/site": {"reet/a", "reet/b", "fix/c", "develop"}, "/home/tester/lib": {"reet/d"}, "/home/tester/docs": {"reet/e"}}}
	f.answer(m.answer)
	sess, err := f.st.TerminalSessionFor(f.uid, id)
	if err != nil {
		t.Fatal(err)
	}
	if hold := f.srv.s.releaseSessionWorktree(context.Background(), f.uid, sess, worktreeConfirm{}); hold != nil {
		t.Fatal(hold)
	}
	autoPrunesDone(t, f.srv.s)
	if m.overlap.Load() {
		t.Fatal("two repositories of one machine were asked about at once")
	}
	if got := fmt.Sprint(m.branches); got != fmt.Sprint(map[string][]string{"/home/tester/site": {"develop"}, "/home/tester/lib": {}, "/home/tester/docs": {"reet/e"}}) {
		t.Fatal("left", got)
	}
	events, err := f.st.ListEventsFor(f.uid, 100, "")
	if err != nil {
		t.Fatal(err)
	}
	audited := map[string]int{}
	for _, e := range events {
		if e.Action != "branches-prune" {
			continue
		}
		var detail struct {
			Dir       string
			Deleted   []string
			Automatic bool
		}
		if err := json.Unmarshal([]byte(e.Detail), &detail); err != nil || !detail.Automatic {
			t.Fatal(e.Detail, err)
		}
		audited[detail.Dir] += len(detail.Deleted)
	}
	if len(audited) != 2 || audited["/home/tester/site"] != 3 || audited["/home/tester/lib"] != 1 {
		t.Fatal("audited", audited)
	}
}

// A folder that only shares its name with the repository is not where the worktree came from.
func TestTheRepositoryOfAWorktreeIsNotAnotherFolderOfTheSameName(t *testing.T) {
	f := launchAPIFixture(t, worktreeCaps("claude"))
	rec, err := f.st.RemoteCapabilitiesFor(f.uid, f.agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := f.st.ReserveTerminalCreateFor(f.uid, f.agent.ID, terminalbroker.ID(), rec.Generation, terminalproto.Create{Title: "Agent", Cols: 80, Rows: 24, Tool: "claude",
		Dir: "/home/tester/lib/site/web", Worktree: worktreeTestRun, Project: worktreeTestProject,
		With: terminalproto.EncodeWith([]terminalproto.WithDir{{Dir: "/home/tester/reference/lib/docs", Label: "reference"}, {Dir: "/home/tester/old/lib", Label: "reference"}, {Dir: "/home/tester/work/lib", Label: "change", Worktree: true}})})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.st.RecordTerminalWorktreeFor(f.uid, f.agent.ID, session.ID, worktreeTestPath, "site"); err != nil {
		t.Fatal(err)
	}
	for repo, want := range map[string]string{"site": "/home/tester/lib/site", "lib": "/home/tester/work/lib", "docs": "", "tester": ""} {
		if dir, ok, err := f.st.WorktreeSourceDir(f.uid, f.agent.ID, repo, worktreeTestRun); err != nil || dir != want || ok != (want != "") {
			t.Errorf("%s came from %q %v %v, want %q", repo, dir, ok, err, want)
		}
	}
	if dir, ok, _ := f.st.WorktreeSourceDir(f.uid+1, f.agent.ID, "site", worktreeTestRun); ok {
		t.Errorf("another account was told %q", dir)
	}
}

// Many worktrees going at once ask for one clean-up after the one under way, not one each.
func TestWorktreesRemovedTogetherShareACleanUp(t *testing.T) {
	caps := worktreeCaps("claude")
	caps.BranchPrune, caps.BranchSync = true, true
	f := launchAPIFixture(t, caps)
	endedWithSession(t, f)
	m := &pruneMachine{plans: make(chan string, 50), hold: make(chan struct{}), branches: map[string][]string{}}
	f.answer(m.answer)
	prune := func() { f.srv.s.autoPruneAfterWorktree(f.uid, f.agent.ID, "site", worktreeTestRun) }
	prune()
	<-m.plans
	for range 20 {
		prune()
	}
	close(m.hold)
	autoPrunesDone(t, f.srv.s)
	if again := len(m.plans); again != 1 {
		t.Fatalf("%d clean-ups after the first, want 1", again)
	}
}
