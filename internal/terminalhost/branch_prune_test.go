//go:build linux || darwin

package terminalhost

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func planPrune(t *testing.T, home, repo string) terminalproto.BranchPrunePlanResult {
	t.Helper()
	plan := PlanBranchPrune(context.Background(), home, terminalproto.BranchPrunePlan{Dir: repo}, ExecGit)
	if plan.Reason != "" {
		t.Fatalf("plan refused: %+v", plan)
	}
	if _, err := terminalproto.Encode(terminalproto.Message{Version: terminalproto.Version, RequestID: "branch-prune-test-0001", Generation: 1, Body: plan}); err != nil {
		t.Fatalf("plan does not encode: %v (%+v)", err, plan)
	}
	return plan
}

func pruneTip(t *testing.T, plan terminalproto.BranchPrunePlanResult, name string) string {
	t.Helper()
	for _, b := range plan.Branches {
		if b.Name == name {
			return b.OID
		}
	}
	t.Fatalf("branch %q missing from plan", name)
	return ""
}

func TestPlanBranchPruneSortsSafeFromRisky(t *testing.T) {
	home := worktreeHome(t)
	repo := newRepo(t, home, "prune")
	testGit(t, repo, "branch", "merged")
	testGit(t, repo, "checkout", "-q", "-b", "unmerged")
	writeFile(t, filepath.Join(repo, "work"), "x\n")
	testGit(t, repo, "add", "work")
	testGit(t, repo, "commit", "-q", "-m", "work")
	testGit(t, repo, "checkout", "-q", "main")
	testGit(t, repo, "worktree", "add", "-q", "-b", "checkedout", filepath.Join(home, "co"))

	plan := planPrune(t, home, repo)
	if plan.Base != "main" || plan.Current != "main" {
		t.Fatalf("base/current = %q/%q, want main/main", plan.Base, plan.Current)
	}
	got := map[string]terminalproto.BranchPruneSkip{}
	for _, b := range plan.Branches {
		if b.OID == "" {
			t.Fatalf("branch %q has no tip", b.Name)
		}
		got[b.Name] = b.Skip
	}
	want := map[string]terminalproto.BranchPruneSkip{
		"main":       terminalproto.BranchPruneCurrent,
		"merged":     "",
		"unmerged":   terminalproto.BranchPruneNotMerged,
		"checkedout": terminalproto.BranchPruneCheckedOut,
	}
	for name, skip := range want {
		if got[name] != skip {
			t.Errorf("%s skip = %q, want %q", name, got[name], skip)
		}
	}
}

func TestPruneBranchesDeletesOnlySafeAtShownTip(t *testing.T) {
	home := worktreeHome(t)
	repo := newRepo(t, home, "prune-apply")
	testGit(t, repo, "branch", "merged")
	testGit(t, repo, "checkout", "-q", "-b", "unmerged")
	writeFile(t, filepath.Join(repo, "work"), "x\n")
	testGit(t, repo, "add", "work")
	testGit(t, repo, "commit", "-q", "-m", "work")
	testGit(t, repo, "checkout", "-q", "main")

	plan := planPrune(t, home, repo)
	result := PruneBranches(context.Background(), home, terminalproto.BranchPrune{
		Dir: repo, Base: "main",
		Branches: []terminalproto.BranchPruneTarget{
			{Name: "merged", OID: pruneTip(t, plan, "merged")},
			{Name: "unmerged", OID: pruneTip(t, plan, "unmerged")},
			{Name: "main", OID: pruneTip(t, plan, "main")},
		},
	}, ExecGit)
	if result.Reason != "" {
		t.Fatalf("prune refused: %+v", result)
	}
	if len(result.Deleted) != 1 || result.Deleted[0] != "merged" {
		t.Fatalf("deleted = %v, want [merged]", result.Deleted)
	}
	skipped := map[string]terminalproto.BranchPruneSkip{}
	for _, s := range result.Skipped {
		skipped[s.Name] = s.Skip
	}
	if skipped["unmerged"] != terminalproto.BranchPruneNotMerged || skipped["main"] != terminalproto.BranchPruneCurrent {
		t.Fatalf("skipped = %v", result.Skipped)
	}
	if _, err := testGitErr(repo, "rev-parse", "--verify", "--quiet", "refs/heads/merged"); err == nil {
		t.Fatal("merged was not deleted")
	}
	if _, err := testGitErr(repo, "rev-parse", "--verify", "--quiet", "refs/heads/unmerged"); err != nil {
		t.Fatal("unmerged was deleted")
	}
}

func TestPruneBranchesDeletesNothingWhenWorktreesCannotBeListed(t *testing.T) {
	home := worktreeHome(t)
	repo := newRepo(t, home, "prune-closed")
	testGit(t, repo, "worktree", "add", "-q", "-b", "checkedout", filepath.Join(home, "co-closed"))
	tip := pruneTip(t, planPrune(t, home, repo), "checkedout")
	git := func(ctx context.Context, dir string, args ...string) ([]byte, error) {
		if len(args) > 1 && args[0] == "worktree" && args[1] == "list" {
			return nil, errors.New("git worktree list failed")
		}
		return ExecGit(ctx, dir, args...)
	}
	result := PruneBranches(context.Background(), home, terminalproto.BranchPrune{Dir: repo, Branches: []terminalproto.BranchPruneTarget{{Name: "checkedout", OID: tip}}}, git)
	if result.Reason != terminalproto.BranchesGitFailed || len(result.Deleted) != 0 {
		t.Fatalf("pruned without the worktree list: %+v", result)
	}
	if out := testGit(t, repo, "branch", "--list", "checkedout"); !strings.Contains(out, "checkedout") {
		t.Fatal("a branch a worktree has checked out was deleted")
	}
}

func TestPruneBranchesSkipsABranchThatMoved(t *testing.T) {
	home := worktreeHome(t)
	repo := newRepo(t, home, "prune-moved")
	testGit(t, repo, "branch", "safe")
	plan := planPrune(t, home, repo)
	_ = pruneTip(t, plan, "safe")

	result := PruneBranches(context.Background(), home, terminalproto.BranchPrune{
		Dir: repo, Base: "main",
		Branches: []terminalproto.BranchPruneTarget{{Name: "safe", OID: strings.Repeat("0", 40)}},
	}, ExecGit)
	if result.Reason != "" || len(result.Deleted) != 0 || len(result.Skipped) != 1 || result.Skipped[0].Skip != terminalproto.BranchPruneMoved {
		t.Fatalf("prune of a moved branch = %+v", result)
	}
	if _, err := testGitErr(repo, "rev-parse", "--verify", "--quiet", "refs/heads/safe"); err != nil {
		t.Fatal("moved branch was deleted")
	}
}

func TestPlanBranchPruneRefusals(t *testing.T) {
	home := worktreeHome(t)
	mkdirs(t, home, "plain")
	if r := PlanBranchPrune(context.Background(), home, terminalproto.BranchPrunePlan{Dir: filepath.Join(home, "plain")}, ExecGit); r.Reason != terminalproto.BranchesNotRepoRoot {
		t.Fatalf("plain folder = %+v, want not_repo_root", r)
	}
	if r := PlanBranchPrune(context.Background(), home, terminalproto.BranchPrunePlan{Dir: t.TempDir()}, ExecGit); r.Reason != terminalproto.BranchesOutsideHome {
		t.Fatalf("outside home = %+v, want outside_home", r)
	}
	repo := newRepo(t, home, "prune-nil")
	if r := PlanBranchPrune(context.Background(), home, terminalproto.BranchPrunePlan{Dir: repo}, nil); r.Reason != terminalproto.BranchesGitFailed {
		t.Fatalf("no git = %+v, want git_failed", r)
	}
}

// A branch with many patch-equivalent commits and one of its own: git cherry's
// output is cut by ExecGit before the "+" line, so the list is incomplete and
// the branch must not be called merged.
func TestPlanBranchPruneLongEquivalentHistoryWithUniqueCommitIsNotMerged(t *testing.T) {
	home := worktreeHome(t)
	repo := newRepo(t, home, "prune-long")
	testGit(t, repo, "branch", "eq")
	for i := 0; i < 100; i++ {
		name := "f" + strings.Repeat("x", i%7) + string(rune('a'+i%26)) + strings.Repeat("y", i/26)
		writeFile(t, filepath.Join(repo, name), "x\n")
		testGit(t, repo, "add", name)
		testGit(t, repo, "commit", "-q", "-m", name)
	}
	testGit(t, repo, "checkout", "-q", "eq")
	testGit(t, repo, "cherry-pick", "main~99..main")
	writeFile(t, filepath.Join(repo, "unique"), "mine\n")
	testGit(t, repo, "add", "unique")
	testGit(t, repo, "commit", "-q", "-m", "unique work")
	testGit(t, repo, "checkout", "-q", "main")

	for _, b := range planPrune(t, home, repo).Branches {
		if b.Name == "eq" && b.Skip != terminalproto.BranchPruneNotMerged {
			t.Fatalf("eq skip = %q, want not_merged", b.Skip)
		}
	}
}

// A merge commit only this branch has can hold a conflict resolution that
// git cherry never looks at.
func TestPlanBranchPruneUniqueMergeCommitIsNotMerged(t *testing.T) {
	home := worktreeHome(t)
	repo := newRepo(t, home, "prune-merge")
	writeFile(t, filepath.Join(repo, "a"), "a\n")
	testGit(t, repo, "add", "a")
	testGit(t, repo, "commit", "-q", "-m", "a")
	testGit(t, repo, "checkout", "-q", "-b", "m", "main~1")
	testGit(t, repo, "merge", "--no-ff", "--no-commit", "main")
	writeFile(t, filepath.Join(repo, "resolution"), "only here\n")
	testGit(t, repo, "add", "resolution")
	testGit(t, repo, "commit", "-q", "-m", "merge with extra work")
	testGit(t, repo, "checkout", "-q", "main")

	for _, b := range planPrune(t, home, repo).Branches {
		if b.Name == "m" && b.Skip != terminalproto.BranchPruneNotMerged {
			t.Fatalf("m skip = %q, want not_merged", b.Skip)
		}
	}
}

// Two hundred safe branches with long names do not fit one reply: the plan
// stops at the byte budget and says there is more, and it still encodes.
func TestPlanBranchPruneStaysWithinReplyBudget(t *testing.T) {
	home := worktreeHome(t)
	repo := newRepo(t, home, "prune-many")
	for i := 0; i < terminalproto.MaxBranchPruneList; i++ {
		testGit(t, repo, "branch", strings.Repeat("n", 90)+strings.Repeat("a", i/26)+string(rune('a'+i%26)))
	}
	plan := planPrune(t, home, repo)
	if !plan.More || len(plan.Branches) == 0 || len(plan.Branches) >= terminalproto.MaxBranchPruneList {
		t.Fatalf("got %d branches, More %t", len(plan.Branches), plan.More)
	}
}

// commitFile writes a file and commits it on the branch checked out in repo.
func commitFile(t *testing.T, repo, name, data string) {
	t.Helper()
	writeFile(t, filepath.Join(repo, name), data)
	testGit(t, repo, "add", name)
	testGit(t, repo, "commit", "-q", "-m", name)
}

func pruneSkips(plan terminalproto.BranchPrunePlanResult) map[string]terminalproto.BranchPruneSkip {
	skips := map[string]terminalproto.BranchPruneSkip{}
	for _, b := range plan.Branches {
		skips[b.Name] = b.Skip
	}
	return skips
}

// squash merges a branch into main as GitHub's squash does, and goes back to main.
func squash(t *testing.T, repo, branch string) {
	t.Helper()
	testGit(t, repo, "checkout", "-q", "main")
	testGit(t, repo, "merge", "-q", "--squash", branch)
	testGit(t, repo, "commit", "-q", "-m", "squash "+branch)
}

func TestPlanBranchPruneFindsSquashAndRebaseMerges(t *testing.T) {
	home := worktreeHome(t)
	repo := newRepo(t, home, "prune-squash")
	lines := strings.Repeat("line\n", 30)
	commitFile(t, repo, "code", "top\n"+lines+"end\n")

	testGit(t, repo, "checkout", "-q", "-b", "squashed")
	commitFile(t, repo, "code", "top\n"+lines+"end\nmine\n")
	commitFile(t, repo, "picture", "\x00\x01binary")
	// One with main merged into it part way, and a branch of the same work with more on top.
	testGit(t, repo, "checkout", "-q", "main")
	commitFile(t, repo, "code", "moved\ntop\n"+lines+"end\n")
	testGit(t, repo, "checkout", "-q", "squashed")
	testGit(t, repo, "merge", "-q", "--no-edit", "main")
	testGit(t, repo, "branch", "more")
	squash(t, repo, "squashed")
	commitFile(t, repo, "code", "again\nmoved\ntop\n"+lines+"end\nmine\n")
	testGit(t, repo, "checkout", "-q", "more")
	commitFile(t, repo, "extra", "not in main\n")

	testGit(t, repo, "checkout", "-q", "-b", "rebased", "main")
	commitFile(t, repo, "r1", "1\n")
	commitFile(t, repo, "r2", "2\n")
	testGit(t, repo, "checkout", "-q", "main")
	commitFile(t, repo, "between", "x\n")
	testGit(t, repo, "cherry-pick", "rebased~1", "rebased")

	// A change taken back leaves nothing to find in main: it is kept.
	testGit(t, repo, "checkout", "-q", "-b", "undone")
	commitFile(t, repo, "idea", "x\n")
	testGit(t, repo, "revert", "--no-edit", "HEAD")
	testGit(t, repo, "checkout", "-q", "main")

	skips := pruneSkips(planPrune(t, home, repo))
	for name, want := range map[string]terminalproto.BranchPruneSkip{"squashed": "", "rebased": "", "more": terminalproto.BranchPruneNotMerged, "undone": terminalproto.BranchPruneNotMerged} {
		if got, ok := skips[name]; !ok || got != want {
			t.Errorf("%s skip = %q (listed %v), want %q", name, got, ok, want)
		}
	}
}

// git's own comparison ignores spaces, so work that only moves code in or out would be called merged.
func TestPlanBranchPruneComparesSpacesToo(t *testing.T) {
	home := worktreeHome(t)
	repo := newRepo(t, home, "prune-space")
	commitFile(t, repo, "p.py", "def f():\n  a\n")
	for _, branch := range []string{"indented", "indented-twice"} {
		testGit(t, repo, "checkout", "-q", "-b", branch, "main")
		commitFile(t, repo, "p.py", "def f():\n  a\n    b\n")
		if branch == "indented-twice" {
			commitFile(t, repo, "q.py", "x\n")
		}
		testGit(t, repo, "checkout", "-q", "main")
	}
	commitFile(t, repo, "p.py", "def f():\n  a\n  b\n")
	commitFile(t, repo, "q.py", "x\n")
	if out := testGit(t, repo, "cherry", "main", "indented"); !strings.HasPrefix(out, "- ") {
		t.Fatalf("git cherry tells them apart now (%q): this test proves nothing", out)
	}
	for name, skip := range pruneSkips(planPrune(t, home, repo)) {
		if name != "main" && skip != terminalproto.BranchPruneNotMerged {
			t.Errorf("%s skip = %q, want not_merged", name, skip)
		}
	}
}

// Merged on the remote, its branch there deleted, and the folder on another branch so that its own main is behind.
func TestPruneBranchesAfterAMergeOnTheRemote(t *testing.T) {
	f := newSyncFixture(t)
	for _, name := range []string{"done", "ahead"} {
		testGit(t, f.repo, "checkout", "-q", "-b", name, "main")
		commitFile(t, f.repo, name, "1\n")
		commitFile(t, f.repo, name, "1\n2\n")
		testGit(t, f.repo, "push", "-q", "-u", "origin", name)
	}
	commitFile(t, f.repo, "later", "x\n") // on ahead, and never pushed
	testGit(t, f.repo, "checkout", "-q", "-b", "elsewhere", "main")
	for _, name := range []string{"done", "ahead"} {
		testGit(t, f.other, "fetch", "-q")
		testGit(t, f.other, "merge", "-q", "--squash", "origin/"+name)
		testGit(t, f.other, "commit", "-q", "-m", name)
	}
	testGit(t, f.other, "push", "-q", "origin", "main", ":done")
	testGit(t, f.repo, "fetch", "-q", "--prune")

	plan := planPrune(t, f.home, f.repo)
	if skips := pruneSkips(plan); plan.Base != "main" || skips["done"] != "" || skips["ahead"] != terminalproto.BranchPruneNotMerged || skips["elsewhere"] != terminalproto.BranchPruneCurrent {
		t.Fatalf("plan = %+v", plan)
	}
	result := PruneBranches(context.Background(), f.home, terminalproto.BranchPrune{Dir: f.repo, Base: plan.Base,
		Branches: []terminalproto.BranchPruneTarget{{Name: "done", OID: pruneTip(t, plan, "done")}}}, ExecGit)
	if len(result.Deleted) != 1 {
		t.Fatalf("prune = %+v", result)
	}
	if out, err := testGitErr(f.repo, "config", "--get-regexp", `^branch\.done\.`); err == nil {
		t.Fatalf("a new branch called done would inherit %q", out)
	}
	if testGit(t, f.repo, "config", "branch.ahead.merge") == "" {
		t.Fatal("another branch lost its settings")
	}
}

// Deleting an alias would take the branch it stands for, and git detaches HEAD while it rebases or bisects a branch.
func TestPruneBranchesLeavesAliasesAndBranchesBeingWorkedOn(t *testing.T) {
	home := worktreeHome(t)
	repo := newRepo(t, home, "prune-busy")
	testGit(t, repo, "branch", "real")
	testGit(t, repo, "symbolic-ref", "refs/heads/alias", "refs/heads/real")
	testGit(t, repo, "branch", "rebasing")
	testGit(t, repo, "branch", "bisecting")
	tree := filepath.Join(home, "linked")
	testGit(t, repo, "worktree", "add", "-q", "--detach", tree)
	tip := testGit(t, repo, "rev-parse", "main")
	writeFile(t, filepath.Join(repo, ".git", "worktrees", "linked", "BISECT_START"), "bisecting\n")
	if err := os.MkdirAll(filepath.Join(repo, ".git", "rebase-merge"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(repo, ".git", "rebase-merge", "head-name"), "refs/heads/rebasing\n")
	hook := filepath.Join(home, "hook-ran")
	writeFile(t, filepath.Join(repo, ".git", "hooks", "reference-transaction"), "#!/bin/sh\ntouch '"+hook+"'\n")
	if err := os.Chmod(filepath.Join(repo, ".git", "hooks", "reference-transaction"), 0o700); err != nil {
		t.Fatal(err)
	}

	skips := pruneSkips(planPrune(t, home, repo))
	if _, listed := skips["alias"]; listed || skips["rebasing"] != terminalproto.BranchPruneCheckedOut || skips["bisecting"] != terminalproto.BranchPruneCheckedOut {
		t.Fatalf("skips = %v", skips)
	}
	var targets []terminalproto.BranchPruneTarget
	for _, name := range []string{"alias", "rebasing", "bisecting"} {
		targets = append(targets, terminalproto.BranchPruneTarget{Name: name, OID: tip})
	}
	if r := PruneBranches(context.Background(), home, terminalproto.BranchPrune{Dir: repo, Base: "main", Branches: targets}, ExecGit); len(r.Deleted) != 0 || len(r.Skipped) != 3 {
		t.Fatalf("prune = %+v", r)
	}
	testGit(t, repo, "rev-parse", "--verify", "refs/heads/real")
	if r := PruneBranches(context.Background(), home, terminalproto.BranchPrune{Dir: repo, Base: "main", Branches: []terminalproto.BranchPruneTarget{{Name: "real", OID: tip}}}, ExecGit); len(r.Deleted) != 1 {
		t.Fatalf("prune = %+v", r)
	}
	if _, err := os.Stat(hook); err == nil {
		t.Fatal("the repository's hook ran")
	}
}

// A worktree made while the branches were being checked is seen before anything is deleted.
func TestPruneBranchesLooksForNewWorktreesLastOfAll(t *testing.T) {
	home := worktreeHome(t)
	repo := newRepo(t, home, "prune-race")
	testGit(t, repo, "branch", "starting")
	tip := testGit(t, repo, "rev-parse", "starting")
	lists := 0
	git := func(ctx context.Context, dir string, args ...string) ([]byte, error) {
		out, err := ExecGit(ctx, dir, args...)
		if len(args) > 1 && args[0] == "worktree" && args[1] == "list" {
			if lists++; lists == 1 {
				testGit(t, repo, "worktree", "add", "-q", filepath.Join(home, "started"), "starting")
			}
		}
		return out, err
	}
	r := PruneBranches(context.Background(), home, terminalproto.BranchPrune{Dir: repo, Base: "main", Branches: []terminalproto.BranchPruneTarget{{Name: "starting", OID: tip}}}, git)
	if len(r.Deleted) != 0 || len(r.Skipped) != 1 || r.Skipped[0].Skip != terminalproto.BranchPruneCheckedOut {
		t.Fatalf("prune = %+v", r)
	}
}

// More kept branches than fit an answer must not hide the one that can go.
func TestPlanBranchPrunePutsWhatCanGoFirst(t *testing.T) {
	home := worktreeHome(t)
	repo := newRepo(t, home, "prune-crowd")
	testGit(t, repo, "branch", "zz-merged")
	testGit(t, repo, "checkout", "-q", "-b", "wip")
	commitFile(t, repo, "wip", "x\n")
	refs, wip, merged := "", testGit(t, repo, "rev-parse", "wip"), testGit(t, repo, "rev-parse", "main")
	for i := range 230 {
		refs += "update refs/heads/keep/" + strings.Repeat("k", 40) + strconv.Itoa(i) + " " + wip + "\n"
		// Merged, but nothing prunes these by itself.
		refs += "update refs/heads/release/" + strings.Repeat("r", 40) + strconv.Itoa(i) + " " + merged + "\n"
	}
	cmd := exec.Command("git", "-C", repo, "update-ref", "--stdin")
	cmd.Stdin = strings.NewReader(refs)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	testGit(t, repo, "checkout", "-q", "main")
	plan := planPrune(t, home, repo)
	if !plan.More || len(plan.Branches) == 0 || plan.Branches[0].Name != "zz-merged" || plan.Branches[0].Skip != "" {
		t.Fatalf("more=%v, first of %d = %+v", plan.More, len(plan.Branches), plan.Branches[:min(1, len(plan.Branches))])
	}
}
