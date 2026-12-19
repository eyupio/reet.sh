package terminalhost

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// landedNameRE is a VM's name, as it ends a patch's file name.
var landedNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,30}$`)

// landedGitArgs keep git, while it changes a person's folder, from running anything the folder names (hooks, a file
// system monitor), from making up who commits, and from reaching into submodules.
var landedGitArgs = []string{"-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "user.useConfigOnly=true", "-c", "submodule.recurse=false"}

// inProgress are what git leaves in .git while a merge, rebase, cherry-pick, revert or bisect is under way.
var inProgress = []string{"MERGE_HEAD", "rebase-merge", "rebase-apply", "CHERRY_PICK_HEAD", "REVERT_HEAD", "BISECT_LOG", "sequencer"}

// LandedWork merges into its folder, or discards, the work a reet microVM brought back beside it: branch
// reet/vm-<VM> in the folder, or the patch <folder>.reet-vm-<VM>.patch beside it. It never loses what the person has
// not committed: a merge that would touch it, that conflicts, or that git refuses, leaves the folder exactly as it
// was, and the answer is a refusal with a sentence for the person. A merged branch stays (a discard deletes it); an
// applied patch is removed. Work that is gone already is discarded.
func LandedWork(ctx context.Context, home string, w terminalproto.ProjectWork) terminalproto.ProjectWorkResult {
	dir, err := ResolveDir(home, w.Dir)
	if realHome, _ := filepath.EvalSymlinks(home); err == nil && dir == realHome {
		err = errors.New("home") // nothing of a VM's lands beside home
	}
	if err != nil {
		return refuseWork("%s is no longer a folder in this machine's home, so nothing was changed.", w.Dir)
	}
	ctx = withGitEnv(ctx, "GIT_TERMINAL_PROMPT=0", "GIT_CEILING_DIRECTORIES="+filepath.Dir(dir))
	if w.Patch != "" {
		return landedPatch(ctx, dir, w)
	}
	if info, err := os.Lstat(filepath.Join(dir, ".git")); err != nil || !info.IsDir() {
		return refuseWork("%s is no longer a git repository, so nothing was changed.", w.Dir)
	}
	git := func(ctx context.Context, args ...string) (string, error) {
		out, err := ExecGit(pinGitDir(ctx, dir), dir, append(slices.Clone(landedGitArgs), args...)...)
		return string(out), err
	}
	ref := "refs/heads/" + w.Branch
	if _, err := git(ctx, "rev-parse", "--verify", "-q", ref+"^{commit}"); err != nil {
		if w.Action == "discard" {
			return terminalproto.ProjectWorkResult{}
		}
		return refuseWork("%s is no longer in %s, so there is nothing to merge.", w.Branch, w.Dir)
	}
	current, err := git(ctx, "symbolic-ref", "--quiet", "--short", "HEAD")
	into := strings.TrimSpace(current)
	if err != nil {
		into = "HEAD" // on no branch
	}
	// A change to the folder cannot be stopped half way, so it is not tied to the request.
	change := context.WithoutCancel(ctx)
	if w.Action == "discard" {
		if into == w.Branch {
			return refuseWork("%s is checked out in %s. Switch to another branch, then discard it.", w.Branch, w.Dir)
		}
		if _, err := git(change, "branch", "-D", w.Branch); err != nil {
			return refuseWork("%s could not be deleted from %s.", w.Branch, w.Dir)
		}
		return terminalproto.ProjectWorkResult{}
	}

	conflict := refuseWork("The work does not merge cleanly into %s. Merge %s yourself.", into, w.Branch)
	for _, name := range inProgress {
		if _, err := os.Lstat(filepath.Join(dir, ".git", name)); err == nil {
			return refuseWork("%s is in the middle of a merge, rebase or similar. Finish it, then merge.", w.Dir)
		}
	}
	if into == "HEAD" {
		return conflict
	}
	mine, err := git(ctx, "diff", "--name-only", "--no-renames", "-z", "HEAD")
	theirs, err2 := git(ctx, "diff", "--name-only", "--no-renames", "-z", "HEAD..."+ref)
	if err != nil || err2 != nil || len(mine) >= gitListLimit || len(theirs) >= gitListLimit {
		return refuseWork("The work in %s could not be compared with %s, so nothing was changed.", w.Branch, w.Dir)
	}
	touched := strings.Split(theirs, "\x00")
	for _, name := range strings.Split(mine, "\x00") {
		if name != "" && slices.Contains(touched, name) {
			return refuseWork("Your folder has changes to %s that are not committed. Commit or put them aside, then merge.", name)
		}
	}
	// Only a merge that is not a fast-forward makes a commit, and it is never made as somebody git made up.
	if _, err := git(ctx, "merge-base", "--is-ancestor", "HEAD", ref); err != nil {
		if _, err := git(ctx, "var", "GIT_COMMITTER_IDENT"); err != nil {
			return refuseWork("git on this machine has no name and email to make the merge commit with. Set them with git config, then merge.")
		}
	}
	// No stash of the person's changes, and no ignored file of theirs overwritten: git refuses then, changing nothing.
	if _, err := git(change, "merge", "--no-edit", "--ff", "--no-autostash", "--no-overwrite-ignore", "-q", ref); err != nil {
		if _, mid := os.Lstat(filepath.Join(dir, ".git", "MERGE_HEAD")); mid == nil {
			_, _ = git(change, "merge", "--abort")
		}
		return conflict
	}
	return terminalproto.ProjectWorkResult{}
}

// landedPatch applies or removes the patch beside dir. Only a file named for a VM, beside the folder, is touched.
func landedPatch(ctx context.Context, dir string, w terminalproto.ProjectWork) terminalproto.ProjectWorkResult {
	name, named := strings.CutPrefix(w.Patch, dir+".reet-vm-")
	name, named = strings.CutSuffix(name, ".patch")
	info, err := os.Lstat(w.Patch)
	if !named || !landedNameRE.MatchString(name) || err == nil && !info.Mode().IsRegular() {
		return refuseWork("%s is not work from a reet microVM beside %s, so nothing was changed.", w.Patch, w.Dir)
	}
	if errors.Is(err, os.ErrNotExist) {
		if w.Action == "discard" {
			return terminalproto.ProjectWorkResult{}
		}
		return refuseWork("%s is no longer there, so there is nothing to merge.", w.Patch)
	}
	if w.Action == "merge" {
		// git apply changes every file or none.
		apply := func(ctx context.Context, args ...string) error {
			_, err := ExecGit(ctx, dir, append(slices.Clone(landedGitArgs), append([]string{"apply"}, args...)...)...)
			return err
		}
		if apply(ctx, "--check", w.Patch) != nil || apply(context.WithoutCancel(ctx), w.Patch) != nil {
			return refuseWork("The work does not merge cleanly into %s. Apply %s yourself.", w.Dir, w.Patch)
		}
	}
	if err := os.Remove(w.Patch); err != nil && w.Action == "discard" {
		return refuseWork("%s could not be removed.", w.Patch)
	}
	return terminalproto.ProjectWorkResult{}
}

// refuseWork is a refusal in the machine's own words, made fit to send: one line, bounded.
func refuseWork(format string, a ...any) terminalproto.ProjectWorkResult {
	detail := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(fmt.Sprintf(format, a...), ""))
	if r := []rune(detail); len(r) > terminalproto.MaxVMMakeDetail {
		detail = string(r[:terminalproto.MaxVMMakeDetail])
	}
	return terminalproto.ProjectWorkResult{Reason: terminalproto.VMMakeFailed, Detail: detail}
}
