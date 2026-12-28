package terminalhost

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// branchPruneTimeout bounds one plan or prune: every git call it makes.
// branchProofTimeout is the part of it a plan may spend looking for squash
// merges, which takes several calls a branch. A prune checks again only what it
// was asked to delete, so what fitted in a plan leaves it time to delete.
const (
	branchPruneTimeout = 20 * time.Second
	branchProofTimeout = 10 * time.Second
)

// PlanBranchPrune lists the local branches of the repository whose working
// tree top is req.Dir and says whether each is safe to delete, compared
// against req.Base (or the repository's default when Base is empty).
//
// It follows the same hostile-controller rules as ListBranches: the folder is
// resolved under home and must be a repository root, git runs as an argument
// vector with the hardened environment pinned to that repository, and only
// plain branch names the protocol can carry are answered.
//
// A branch is safe only when its work is in the base, as the folder has it or
// as origin was last seen to (branchProof), it is not the current branch, the
// default, the base, checked out in any worktree or being rebased or bisected
// in one, and, where its commits are not themselves in the base, its upstream
// has every one of them or is gone. Anything that cannot be proven is skipped,
// never deleted.
//
// The branches that can go come first, so that a long list of kept ones never
// crowds them out of an answer. More says that some are not in it.
func PlanBranchPrune(ctx context.Context, home string, req terminalproto.BranchPrunePlan, git GitRunner) terminalproto.BranchPrunePlanResult {
	ctx, cancel := context.WithTimeout(ctx, branchPruneTimeout)
	defer cancel()
	dir, reason := branchesRepo(home, req.Dir)
	if reason != "" {
		return terminalproto.BranchPrunePlanResult{Reason: reason}
	}
	if git == nil {
		return terminalproto.BranchPrunePlanResult{Reason: terminalproto.BranchesGitFailed}
	}
	result := planBranches(pinGitDir(ctx, dir), dir, req.Base, nil, branchProofTimeout, git)
	if result.Reason != "" {
		return result
	}
	all := result.Branches
	slices.SortStableFunc(all, func(a, b terminalproto.BranchPruneBranch) int {
		return cmp.Or(cmp.Compare(prunePlace(a), prunePlace(b)), strings.Compare(a.Name, b.Name))
	})
	result.Branches = nil
	// The encoded answer must fit the protocol's reply limit, or the machine
	// could not send it: stop adding branches when the budget is spent.
	size := branchPrunePlanBaseSize(result)
	for _, entry := range all {
		data, _ := json.Marshal(entry)
		if len(result.Branches) == terminalproto.MaxBranchPruneList || size+len(data)+1 > terminalproto.MaxBrowseReplyBytes {
			result.More = true
			break
		}
		size += len(data) + 1
		result.Branches = append(result.Branches, entry)
	}
	return result
}

// prunePlace is where a branch goes in a plan: those that can go, then those
// that can but only a person prunes, then those that are kept.
func prunePlace(b terminalproto.BranchPruneBranch) int {
	switch {
	case b.Skip != "":
		return 2
	case terminalproto.LongLivedBranch(b.Name):
		return 1
	}
	return 0
}

type localBranch struct{ name, oid, upstream string }

// planBranches is the whole plan, in git's order and not yet cut to fit an
// answer. only, when set, names the branches to look at. Proving squash merges
// stops after proof: branches not reached are left out, and More is set.
func planBranches(ctx context.Context, dir, base string, only map[string]bool, proof time.Duration, git GitRunner) terminalproto.BranchPrunePlanResult {
	failed := terminalproto.BranchPrunePlanResult{Reason: terminalproto.BranchesGitFailed}
	refs, err := git(ctx, dir, "for-each-ref", "--sort=-committerdate", "--format=%(refname) %(objectname) %(upstream) %(symref)", "refs/heads")
	if err != nil || ctx.Err() != nil {
		return failed
	}
	// Cut short, the last line may name the wrong branch or commit: it is dropped with what followed it.
	more := len(refs) >= gitListLimit
	lines := strings.Split(string(refs), "\n")
	if more {
		lines = lines[:len(lines)-1]
	}
	local := map[string]bool{}
	var branches []localBranch
	for _, line := range lines {
		fields := strings.Split(line, " ")
		if len(fields) != 4 {
			continue
		}
		name, ok := strings.CutPrefix(fields[0], "refs/heads/")
		// An alias (a symbolic ref) is another branch under a second name, and is never offered.
		if !ok || !terminalproto.ValidRefName(name) || !isOID(fields[1]) || fields[3] != "" || local[name] {
			continue
		}
		local[name] = true
		branches = append(branches, localBranch{name, fields[1], fields[2]})
	}

	current := ""
	if out, err := git(ctx, dir, "symbolic-ref", "--quiet", "--short", "HEAD"); err == nil {
		current = strings.TrimSuffix(string(out), "\n")
		if !terminalproto.ValidRefName(current) {
			current = ""
		}
	}
	deflt := ""
	if out, err := git(ctx, dir, "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD"); err == nil {
		if name, ok := strings.CutPrefix(strings.TrimSuffix(string(out), "\n"), "origin/"); ok && terminalproto.ValidRefName(name) {
			deflt = name
		}
	}
	inUse, ok := branchesInUse(ctx, dir, git)
	if !ok {
		// Without the list no branch can be shown to be free of a worktree:
		// nothing is planned, so nothing is pruned.
		return failed
	}

	if base == "" {
		base = deflt
		if base == "" {
			if local["main"] {
				base = "main"
			} else if local["master"] {
				base = "master"
			}
		}
	}
	// The folder's own copy of the base is behind whenever something else is
	// checked out there, so what origin was last seen to have counts too.
	var baseRefs []string
	if base != "" {
		for _, ref := range []string{"refs/heads/" + base, "refs/remotes/origin/" + base} {
			if _, err := git(ctx, dir, "rev-parse", "--verify", "--quiet", ref+"^{commit}"); err == nil && ctx.Err() == nil {
				baseRefs = append(baseRefs, ref)
			}
		}
		if len(baseRefs) == 0 {
			base = "" // A base that names no ref proves nothing: nothing is called merged.
		}
	}
	contained := map[string]bool{}
	for _, ref := range baseRefs {
		out, err := git(ctx, dir, "for-each-ref", "--merged="+ref, "--format=%(refname)", "refs/heads")
		if err != nil || ctx.Err() != nil || len(out) >= gitListLimit {
			return failed
		}
		for _, line := range strings.Split(string(out), "\n") {
			contained[strings.TrimPrefix(line, "refs/heads/")] = true
		}
	}

	result := terminalproto.BranchPrunePlanResult{Current: current, Default: deflt, Base: base, More: more}
	proofCtx, cancel := context.WithTimeout(ctx, proof)
	defer cancel()
	for _, b := range branches {
		if only != nil && !only[b.name] {
			continue
		}
		skip := terminalproto.BranchPruneSkip("")
		switch {
		case b.name == current:
			skip = terminalproto.BranchPruneCurrent
		case b.name == deflt:
			skip = terminalproto.BranchPruneDefault
		case b.name == base:
			skip = terminalproto.BranchPruneBase
		case inUse[b.name]:
			skip = terminalproto.BranchPruneCheckedOut
		case contained[b.name]:
		case len(baseRefs) == 0:
			skip = terminalproto.BranchPruneNotMerged
		default:
			merged := slices.ContainsFunc(baseRefs, func(ref string) bool { return branchProof(proofCtx, dir, ref, b.oid, git) })
			switch {
			case merged && proofCtx.Err() == nil:
				skip = branchUnpushed(ctx, dir, b, git)
			case proofCtx.Err() != nil:
				result.More = true
				continue
			default:
				skip = terminalproto.BranchPruneNotMerged
			}
		}
		result.Branches = append(result.Branches, terminalproto.BranchPruneBranch{Name: b.name, OID: b.oid, Skip: skip})
	}
	return result
}

// branchPrunePlanBaseSize is an upper bound on the encoded answer without
// branches: More set and the branches' brackets.
func branchPrunePlanBaseSize(r terminalproto.BranchPrunePlanResult) int {
	r.More, r.Branches = true, nil
	data, _ := json.Marshal(r)
	return len(data) + len(`,"branches":[]`)
}

// branchesInUse names the branches a worktree has checked out, or is in the
// middle of rebasing or bisecting: git detaches HEAD for those, so the list of
// worktrees does not name them, and it puts the branch back when they end.
func branchesInUse(ctx context.Context, dir string, git GitRunner) (map[string]bool, bool) {
	out, err := git(ctx, dir, "worktree", "list", "--porcelain")
	if err != nil || ctx.Err() != nil || len(out) >= gitListLimit {
		return nil, false
	}
	inUse := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		if name, ok := strings.CutPrefix(line, "branch refs/heads/"); ok {
			inUse[name] = true
		}
	}
	gitDirs := []string{filepath.Join(dir, ".git")}
	linked, err := os.ReadDir(filepath.Join(dir, ".git", "worktrees"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, false
	}
	for _, entry := range linked {
		gitDirs = append(gitDirs, filepath.Join(dir, ".git", "worktrees", entry.Name()))
	}
	for _, gitDir := range gitDirs {
		for _, file := range []string{"rebase-merge/head-name", "rebase-apply/head-name", "BISECT_START"} {
			path := filepath.Join(gitDir, file)
			info, err := os.Lstat(path)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
				return nil, false
			}
			name, err := os.ReadFile(path)
			if err != nil {
				return nil, false
			}
			inUse[strings.TrimPrefix(strings.TrimSpace(string(name)), "refs/heads/")] = true
		}
	}
	return inUse, true
}

// branchProof reports whether the work of tip, which base does not contain, is
// in base under other commits: all of it as one commit, as a squash merge makes
// it, or each of its commits as one, as a rebase merge does. A comparison is of
// the exact lines, spaces included. Anything unknown is not proven.
func branchProof(ctx context.Context, dir, base, tip string, git GitRunner) bool {
	out, err := git(ctx, dir, "merge-base", base, tip)
	from := strings.TrimSpace(string(out))
	if err != nil || !isOID(from) {
		return false
	}
	if patchInBase(ctx, dir, base, from, from, tip, git) {
		return true
	}
	// A merge commit only this branch has could carry work (a conflict
	// resolution) that comparing its commits one by one never looks at.
	commits, err := git(ctx, dir, "rev-list", "--min-parents=2", "--count", from+".."+tip)
	if err != nil || strings.TrimSpace(string(commits)) != "0" {
		return false
	}
	commits, err = git(ctx, dir, "rev-list", "--count", from+".."+tip)
	want, convErr := strconv.Atoi(strings.TrimSpace(string(commits)))
	if err != nil || convErr != nil || want < 2 { // one commit is what was compared above
		return false
	}
	// git cherry is quick to rule a branch out, but it ignores spaces, so each
	// commit it calls equal is then compared exactly.
	cherry, err := git(ctx, dir, "cherry", base, tip)
	if err != nil {
		return false
	}
	// ExecGit cuts long output without an error. Every commit must be
	// accounted for: a list shorter than the commit count is incomplete and
	// proves nothing, whatever it shows.
	var listed []string
	for _, line := range strings.Split(strings.TrimSuffix(string(cherry), "\n"), "\n") {
		commit, same := strings.CutPrefix(line, "- ")
		if !same || !isOID(commit) {
			return false
		}
		listed = append(listed, commit)
	}
	if len(listed) != want {
		return false
	}
	for _, commit := range listed {
		if !patchInBase(ctx, dir, base, from, commit+"^", commit, git) {
			return false
		}
	}
	return true
}

// patchArgs shows a change in full and the same way whatever the repository or
// the person has configured.
var patchArgs = append(slices.Clone(readOnlyGitArgs), "diff", "--full-index", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", "--ignore-submodules=none", "-U3")

// maxPatchCandidates bounds the commits of the base looked at for one change.
const maxPatchCandidates = 1000

// patchInBase reports whether one commit base has gained since the fork makes
// exactly the change between two commits. A change of nothing is not proven.
func patchInBase(ctx context.Context, dir, base, fork, from, to string, git GitRunner) bool {
	quiet := append(slices.Clone(readOnlyGitArgs), "-c", "core.quotePath=false")
	out, err := git(ctx, dir, append(slices.Clone(quiet), "diff", "--name-only", "--no-renames", "--ignore-submodules=none", from, to)...)
	if err != nil || len(out) == 0 || len(out) >= gitListLimit {
		return false
	}
	files := strings.TrimSuffix(string(out), "\n")
	first, _, _ := strings.Cut(files, "\n")
	if strings.HasPrefix(first, `"`) {
		return false // a name git has to quote cannot be asked about as it is shown
	}
	// The commits that touch the first file, each with every file it touches.
	out, err = git(ctx, dir, append(slices.Clone(quiet), "log", "--no-merges", "--full-diff", "--name-only", "--no-renames", "--ignore-submodules=none", "--no-color",
		"--no-show-signature", "--max-count="+strconv.Itoa(maxPatchCandidates), "--format=%x00%H", fork+".."+base, "--", ":(literal)"+first)...)
	if err != nil || len(out) >= gitListLimit {
		return false
	}
	patch := ""
	for _, entry := range strings.Split(string(out), "\x00") {
		commit, touched, _ := strings.Cut(strings.TrimSpace(entry), "\n")
		if !isOID(commit) || strings.TrimSpace(touched) != files {
			continue
		}
		if patch == "" {
			if patch = exactPatch(ctx, dir, from, to, git); patch == "" {
				return false
			}
		}
		if exactPatch(ctx, dir, commit+"^", commit, git) == patch {
			return ctx.Err() == nil
		}
	}
	return false
}

// exactPatch is the change between two commits without where in each file it
// is, which moves as other work goes in around it. The ids of the files' whole
// contents are left out too, except where a binary file shows nothing else. It
// is empty when it cannot be read whole.
func exactPatch(ctx context.Context, dir, from, to string, git GitRunner) string {
	out, err := git(ctx, dir, append(slices.Clone(patchArgs), from, to, "--")...)
	if err != nil || ctx.Err() != nil || len(out) >= gitListLimit {
		return ""
	}
	var b strings.Builder
	ids := ""
	for _, line := range strings.Split(string(out), "\n") {
		// Lines of the files themselves start with a space, + or -.
		switch {
		case strings.HasPrefix(line, "index "):
			ids = line
			continue
		case strings.HasPrefix(line, "@@ "):
			line = "@@"
		case strings.HasPrefix(line, "Binary files "):
			line += ids
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

// branchUnpushed says why a branch whose work is in the base under other
// commits is kept: its upstream lacks some of them. With no upstream, or one
// that is gone, as after a pull request is merged and its branch deleted,
// there is nothing to compare and the proof stands.
func branchUnpushed(ctx context.Context, dir string, b localBranch, git GitRunner) terminalproto.BranchPruneSkip {
	if b.upstream == "" {
		return ""
	}
	out, err := git(ctx, dir, "for-each-ref", "--format=%(refname)", b.upstream)
	if err != nil {
		return terminalproto.BranchPruneGitFailed
	}
	if strings.TrimSpace(string(out)) != b.upstream {
		return ""
	}
	out, err = git(ctx, dir, "rev-list", "--count", b.upstream+".."+b.oid)
	if err != nil {
		return terminalproto.BranchPruneGitFailed
	}
	if strings.TrimSpace(string(out)) != "0" {
		return terminalproto.BranchPruneUnpushed
	}
	return ""
}

// PruneBranches deletes the requested branches when each is still safe by the
// same rules as PlanBranchPrune and still points at the tip the person was
// shown. It deletes a ref with `git update-ref --no-deref -d refs/heads/<name>
// <oid>`, so a branch that moved is skipped rather than force-deleted and an
// alias never takes the branch it stands for with it. Hooks are off, and it
// never checks out or touches a working tree. The branch's own settings (its
// upstream) go with it, or a later branch of that name would inherit them.
func PruneBranches(ctx context.Context, home string, req terminalproto.BranchPrune, git GitRunner) terminalproto.BranchPruneResult {
	ctx, cancel := context.WithTimeout(ctx, branchPruneTimeout)
	defer cancel()
	dir, reason := branchesRepo(home, req.Dir)
	if reason != "" {
		return terminalproto.BranchPruneResult{Reason: reason}
	}
	if git == nil {
		return terminalproto.BranchPruneResult{Reason: terminalproto.BranchesGitFailed}
	}
	ctx = pinGitDir(ctx, dir)
	only := make(map[string]bool, len(req.Branches))
	for _, target := range req.Branches {
		only[target.Name] = true
	}
	plan := planBranches(ctx, dir, req.Base, only, branchPruneTimeout, git)
	if plan.Reason != "" {
		return terminalproto.BranchPruneResult{Reason: plan.Reason}
	}
	byName := make(map[string]terminalproto.BranchPruneBranch, len(plan.Branches))
	for _, b := range plan.Branches {
		byName[b.Name] = b
	}
	// Asked again last of all: a worktree may have been made while the branches were being checked.
	inUse, ok := branchesInUse(ctx, dir, git)
	if !ok {
		return terminalproto.BranchPruneResult{Reason: terminalproto.BranchesGitFailed}
	}
	result := terminalproto.BranchPruneResult{}
	for _, target := range req.Branches {
		planned, found := byName[target.Name]
		skip := planned.Skip
		switch {
		case ctx.Err() != nil:
			skip = terminalproto.BranchPruneGitFailed
		case !found || planned.OID != target.OID:
			skip = terminalproto.BranchPruneMoved
		case skip == "" && inUse[target.Name]:
			skip = terminalproto.BranchPruneCheckedOut
		}
		if skip == "" {
			if _, err := git(ctx, dir, "-c", "core.hooksPath=/dev/null", "update-ref", "--no-deref", "-d", "refs/heads/"+target.Name, target.OID); err != nil {
				skip = terminalproto.BranchPruneGitFailed
			}
		}
		if skip != "" {
			result.Skipped = append(result.Skipped, terminalproto.BranchPruneSkipped{Name: target.Name, Skip: skip})
			continue
		}
		result.Deleted = append(result.Deleted, target.Name)
		_, _ = git(ctx, dir, "config", "--local", "--remove-section", "branch."+target.Name) // most have none
	}
	return result
}

// isOID reports whether s is a full git object id: 40 or 64 lower-case hex.
func isOID(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for i := range s {
		b := s[i]
		if !(b >= '0' && b <= '9' || b >= 'a' && b <= 'f') {
			return false
		}
	}
	return true
}
