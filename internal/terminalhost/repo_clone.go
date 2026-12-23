package terminalhost

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const (
	// repoCloneTimeout bounds one clone request on the machine: the sign-in
	// check, the clone itself and every other git call it makes.
	repoCloneTimeout = 10 * time.Minute
	// ghTimeout bounds one gh call.
	ghTimeout = 15 * time.Second
	// cloneMarker is the file reet writes into <clone>/.git when it made the
	// clone itself; its content is "owner/repo\n".
	cloneMarker = "reet-clone"
	// leftoverAge is how long a temporary clone folder is left alone: longer
	// than any clone runs (repoCloneTimeout), so it is never one in progress.
	leftoverAge = 15 * time.Minute
)

// cloneRetryAfter is how long a clone that did not reach GitHub, or was cut
// off, waits before each further try. Tests replace it.
var cloneRetryAfter = []time.Duration{2 * time.Second, 5 * time.Second}

var errGHMissing = errors.New("gh is not installed")

// removeLeftover removes a leftover temporary folder; tests replace it.
var removeLeftover = os.RemoveAll

// leftoverGit reads a leftover candidate's origin: the ordinary per-call git
// runner, not the clone's, so a slow candidate cannot hold the clone up for
// long. Tests replace it.
var leftoverGit GitRunner = ExecGit

// GHRunner runs `gh args...` and returns its combined output. The real one
// is ExecGH; tests fake it.
type GHRunner func(ctx context.Context, args ...string) ([]byte, error)

// ExecGH runs gh found by exec.LookPath, only at an absolute path, as an
// argument vector, never through a shell: stdin empty, environment exactly
// HOME, PATH and LANG from this process (as git gets) and, on a VM, the
// GitHub sign-in its host handed it; a 15-second timeout and stdout and
// stderr together capped at 4 KiB.
func ExecGH(ctx context.Context, args ...string) ([]byte, error) {
	path, err := exec.LookPath("gh")
	if err != nil || !filepath.IsAbs(path) {
		return nil, errGHMissing
	}
	ctx, cancel := context.WithTimeout(ctx, ghTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = ghEnvironment()
	out := &truncatingBuffer{limit: gitOutputLimit}
	cmd.Stdout, cmd.Stderr = out, out
	killGroupOnCancel(cmd)
	cmd.WaitDelay = 2 * time.Second
	err = cmd.Run()
	if ctx.Err() != nil && err != nil {
		return out.Bytes(), fmt.Errorf("gh timed out: %w", ctx.Err())
	}
	return out.Bytes(), err
}

// ExecCloneGit is ExecGit with the clone's own bound in place of the usual
// per-call one: a full clone of a large repository takes minutes.
func ExecCloneGit(ctx context.Context, dir string, args ...string) ([]byte, error) {
	return newExecGit(repoCloneTimeout)(ctx, dir, args...)
}

// CloneRepo clones github.com/<owner>/<repo> into <home>/reet/repos/<owner>/<repo>,
// with the machine's own gh sign-in, and answers where it is. It never
// returns a Go error: every outcome is a RepoCloneResult.
//
// The gh sign-in must answer for github.com first; otherwise nothing is made.
// A VM is the exception, because it has only the sign-ins its host hands it:
// with none it still tries, which clones a public repository and answers
// not_signed_in for any other. Every folder from home down to the owner folder
// must be a real directory of this user's (new ones are made 0700), and no
// other spelling of the owner or the repository, differing only in case, may
// be there.
//
// A destination that is already there is adopted, untouched, only when it
// is a clone of the same repository (.git a real directory, origin naming
// it on github.com); anything else answers exists. Otherwise the clone is
// made in a temporary folder next to it, the marker written into it, and the
// folder renamed into place without replacing anything. A clone that fails
// removes its temporary folder, and the owner folder when this call made it
// and it is empty. One that the network failed is tried again first
// (cloneRetryAfter), and one that failed for no reason of its own says what
// git did in Detail. Before cloning or adopting, and before refusing a
// destination that is something else, the temporary folders earlier clones
// of the same repository left behind when cut off are removed, under the
// exact conditions removeLeftovers states; nothing else is ever removed.
//
// The clone is a full, normal one: its remote is named origin whatever the
// person's clone.defaultRemoteName says, and tags are fetched as in any
// clone. A git setting that rewrites github.com to ssh answers ssh_rewrite.
//
// The clone reaches github.com only and runs no LFS filter (cloneFilterArgs).
// Any other smudge filter the person's own git configuration names still runs
// during the clone's checkout, on the paths the repository's .gitattributes
// select, as it would for any `git clone` that person ran.
func CloneRepo(ctx context.Context, home string, req terminalproto.RepoClone, git GitRunner, gh GHRunner) terminalproto.RepoCloneResult {
	refuse := func(reason terminalproto.RepoCloneReason) terminalproto.RepoCloneResult {
		return terminalproto.RepoCloneResult{Reason: reason}
	}
	if !terminalproto.ValidGitHubOwner(req.Owner) || !terminalproto.ValidGitHubRepo(req.Repo) || git == nil || gh == nil {
		return refuse(terminalproto.RepoCloneFailed)
	}
	ctx, cancel := context.WithTimeout(ctx, repoCloneTimeout)
	defer cancel()

	signedOut := false
	if _, err := gh(ctx, "auth", "status", "--hostname", "github.com"); err != nil {
		switch {
		case errors.Is(err, errGHMissing):
			return refuse(terminalproto.RepoCloneFailed)
		case ctx.Err() != nil:
			return refuse(terminalproto.RepoCloneTimedOut)
		case !InVM():
			return refuse(terminalproto.RepoCloneNotSignedIn)
		}
		// A VM's host may hand it no GitHub sign-in, and a public repository needs none.
		signedOut = true
	}

	realHome, err := filepath.EvalSymlinks(home)
	if err != nil || !filepath.IsAbs(realHome) {
		return refuse(terminalproto.RepoCloneFailed)
	}
	repos := filepath.Join(realHome, "reet", "repos")
	if ensureWorktreeDirs(realHome, repos) != nil || hasCaseTwin(repos, req.Owner) {
		return refuse(terminalproto.RepoCloneFailed)
	}
	ownerDir := filepath.Join(repos, req.Owner)
	_, err = os.Lstat(ownerDir)
	madeOwner := os.IsNotExist(err)
	// removeOwner takes away the owner folder this call made, once it is
	// empty again; os.Remove never removes a folder that holds anything.
	removeOwner := func() {
		if madeOwner {
			_ = os.Remove(ownerDir)
		}
	}
	if ensureWorktreeDirs(realHome, ownerDir) != nil {
		return refuse(terminalproto.RepoCloneFailed)
	}
	if hasCaseTwin(ownerDir, req.Repo) {
		removeOwner()
		return refuse(terminalproto.RepoCloneFailed)
	}
	dest := filepath.Join(ownerDir, req.Repo)
	// Leftovers go whether the destination is there or not: a folder that is
	// adopted or refused would otherwise keep them for good.
	removeLeftovers(ctx, ownerDir, req)
	if _, err := os.Lstat(dest); err == nil {
		return adoptClone(ctx, dest, req, git)
	} else if !os.IsNotExist(err) {
		return refuse(terminalproto.RepoCloneFailed)
	}

	// The temporary folder is made here, exclusively, so it is this call's
	// and nobody else's; git clones into an empty folder that exists.
	var suffix [8]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		removeOwner()
		return refuse(terminalproto.RepoCloneFailed)
	}
	temp := filepath.Join(ownerDir, "."+req.Repo+".cloning-"+hex.EncodeToString(suffix[:]))
	if err := os.Mkdir(temp, 0o700); err != nil {
		removeOwner()
		return refuse(terminalproto.RepoCloneFailed)
	}
	// Removing the temporary folder needs no context, so it runs after the
	// request's time is up as well.
	discard := func() {
		_ = os.RemoveAll(temp)
		removeOwner()
	}

	// LANG=C so the messages noAccess matches are git's own English ones;
	// LC_ALL and LC_MESSAGES never reach git (gitEnvironment).
	// GIT_LFS_SKIP_SMUDGE and the empty filter.lfs settings keep git-lfs
	// from running on this checkout at all (see cloneFilterArgs).
	cloneCtx := withGitEnv(ctx, append(networkGitEnv(), "LANG=C", "GIT_LFS_SKIP_SMUDGE=1")...)
	args := append(networkGitArgs(), cloneFilterArgs...)
	args = append(args, "clone", "--origin", "origin", "https://github.com/"+req.Owner+"/"+req.Repo+".git", temp)
	out, err := git(cloneCtx, ownerDir, args...)
	for _, wait := range cloneRetryAfter {
		if err == nil || ctx.Err() != nil || !networkFailed(out) {
			break
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
		if ctx.Err() != nil || os.RemoveAll(temp) != nil || os.Mkdir(temp, 0o700) != nil {
			break
		}
		out, err = git(cloneCtx, ownerDir, args...)
	}
	if err != nil || ctx.Err() != nil {
		discard()
		switch {
		case ctx.Err() != nil:
			return refuse(terminalproto.RepoCloneTimedOut)
		case errors.Is(err, errGitMissing):
			return refuse(terminalproto.RepoCloneFailed)
		case sshRefused(out):
			return refuse(terminalproto.RepoCloneSSHRewrite)
		case signedOut && (noAccess(out) || bytes.Contains(out, []byte("Authentication failed"))):
			// The second is git's word for a handed token GitHub no longer accepts.
			return refuse(terminalproto.RepoCloneNotSignedIn)
		case noAccess(out):
			return refuse(terminalproto.RepoCloneNoAccess)
		}
		return terminalproto.RepoCloneResult{Reason: terminalproto.RepoCloneFailed, Detail: cloneDetail(out)}
	}
	if err := writeCloneMarker(temp, req); err != nil {
		discard()
		return refuse(terminalproto.RepoCloneFailed)
	}
	if err := renameNoReplace(temp, dest); err != nil {
		_ = os.RemoveAll(temp)
		if _, statErr := os.Lstat(dest); statErr == nil {
			// Somebody made the destination while the clone ran.
			return adoptClone(ctx, dest, req, git)
		}
		removeOwner()
		return refuse(terminalproto.RepoCloneFailed)
	}
	return terminalproto.RepoCloneResult{Dir: dest, DefaultBranch: cloneDefaultBranch(ctx, dest, git), Marked: true}
}

// cloneFilterArgs turn off the LFS filter for the clone's own checkout,
// whatever the person's git configuration installs (`git lfs install`):
// git-lfs follows the repository's committed .lfsconfig to any host, over
// ssh too, and asks the machine's credential helpers for it, so a tree nobody
// has looked at yet must not start it. LFS-tracked files stay pointer files
// in this checkout, which is not worked in; each run's worktree is checked out
// later under the person's own configuration. They are for the clone only:
// a fetch checks nothing out.
var cloneFilterArgs = []string{"-c", "filter.lfs.process=", "-c", "filter.lfs.smudge=", "-c", "filter.lfs.required=false"}

// noAccess reports git's own words for a repository that is missing or not
// visible to the sign-in: GitHub answers both the same way.
func noAccess(out []byte) bool {
	return bytes.Contains(out, []byte("Repository not found")) || bytes.Contains(out, []byte("could not read Username"))
}

// networkFailed reports git's and curl's own words for a network, or a GitHub,
// that did not answer or stopped part way: the same clone may work a moment
// later. A full disk ends a download in some of the same words, and will not.
func networkFailed(out []byte) bool {
	return networkWords.Match(out) && !bytes.Contains(out, []byte("No space left on device"))
}

var networkWords = regexp.MustCompile(`(?i)could not resolve|failed to connect|couldn't connect|timed out|connection timeout|connection reset|connection refused|connect aborted|recv failure|send failure|empty reply|ssl_error_syscall|not properly closed|non-properly terminated|early eof|unexpected disconnect|hung up unexpectedly|(error:|response) (429|5\d\d)`)

// cloneDetail is git's own line on why a clone failed, without the user name
// and password a rewritten address may hold, or "" when it gave none.
func cloneDetail(out []byte) string {
	for _, prefix := range []string{"fatal: ", "error: "} {
		if detail, ok := strings.CutPrefix(worktreeDetail(urlUser.ReplaceAll(out, []byte("://"))), prefix); ok {
			return detail
		}
	}
	return ""
}

var urlUser = regexp.MustCompile(`://[^/?#\s]*@`)

// sshRefused reports git's own words for refusing the ssh transport: the
// person's git settings rewrote the github.com URL to ssh (url.<base>.insteadOf),
// which the clone does not allow.
func sshRefused(out []byte) bool {
	return bytes.Contains(out, []byte("transport 'ssh' not allowed"))
}

// removeLeftovers removes the temporary folders earlier clones of req's
// repository left in ownerDir when they were cut off (the connector stopped,
// the machine lost power). A folder is a leftover only when all six hold:
//
//  1. it is directly in ownerDir;
//  2. its name is exactly ".<repo>.cloning-" and 16 lower-case hex
//     characters;
//  3. it is a real directory, not a symlink, owned by this user;
//  4. it last changed more than leftoverAge ago;
//  5. it is not a clone reet made under that name: its marker does not name
//     <owner>/<its own name>;
//  6. there is proof it is a leftover of this repository, one of:
//     (a) it has no .git entry at all; or
//     (b) its .git is a real directory (not a file, not a symlink) whose
//     config is a regular file of its own (not a symlink, not a directory),
//     with no commondir and no config.worktree beside it, and
//     `git config --local --get-all remote.origin.url` (pinned to the
//     folder, no rewrites, the ordinary per-call git bound) exits 0 with
//     exactly one origin, which GitHubRemote parses to <owner>/<repo>, the
//     repository being cloned, ignoring case.
//     Every other outcome keeps the folder, including git's exit 1: git
//     answers 1 both for an origin that is not set and for one it could not
//     see (an unreadable config, an include, a worktree config), so it is
//     never taken as "not set". A clone cut off after git made .git but
//     before it wrote the origin is therefore kept for good: that is the
//     safe side.
//
// Only that folder is removed, and a failure to remove it is ignored.
func removeLeftovers(ctx context.Context, ownerDir string, req terminalproto.RepoClone) {
	list, err := os.ReadDir(ownerDir)
	if err != nil {
		return
	}
	prefix := "." + req.Repo + ".cloning-"
	for _, entry := range list {
		name := entry.Name()
		suffix, ok := strings.CutPrefix(name, prefix)
		if !ok || !lowerHex16(suffix) {
			continue
		}
		path := filepath.Join(ownerDir, name)
		info, err := os.Lstat(path)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || ownedByCurrentUser(info) != nil {
			continue
		}
		if time.Since(info.ModTime()) <= leftoverAge {
			continue
		}
		if origin, marked := cloneMarked(path); marked && strings.EqualFold(origin, req.Owner+"/"+name) {
			continue
		}
		if !originIsLeftover(ctx, path, req) {
			continue
		}
		_ = removeLeftover(path)
	}
}

// originIsLeftover reports whether there is proof the folder at path is a
// leftover of req's repository: it has no .git, or its own plain config
// (ownConfig) names req's repository on github.com as its origin. Anything
// else, including an origin git does not report, is not proof.
func originIsLeftover(ctx context.Context, path string, req terminalproto.RepoClone) bool {
	gitDir := filepath.Join(path, ".git")
	if _, err := os.Lstat(gitDir); os.IsNotExist(err) {
		return true
	} else if err != nil || !ownConfig(gitDir) {
		return false
	}
	// `git config --local --get-all` reads the candidate's own config only
	// and applies no url.<base>.insteadOf rewrite: this is the origin as
	// configured. Only a found origin, exactly one, is an answer.
	out, err := leftoverGit(pinGitDir(ctx, path), path, "config", "--local", "--get-all", "remote.origin.url")
	return err == nil && originNames(out, req)
}

// originNames reports whether out, the answer of `git config --get-all
// remote.origin.url`, is exactly one non-empty origin naming req's repository
// on github.com. Several values are refused: git fetches from the first.
func originNames(out []byte, req terminalproto.RepoClone) bool {
	line, _ := strings.CutSuffix(string(out), "\n")
	if line == "" || strings.Contains(line, "\n") {
		return false
	}
	owner, repo, ok := GitHubRemote(line)
	return ok && sameRepo(owner+"/"+repo, req)
}

// ownConfig reports whether gitDir is a real directory whose config is its
// own and the only one `git config --local` reads: config a regular file
// (not a symlink, not a directory), and no commondir (which would read
// another repository's config) and no config.worktree beside it.
func ownConfig(gitDir string) bool {
	if !realDir(gitDir) {
		return false
	}
	if info, err := os.Lstat(filepath.Join(gitDir, "config")); err != nil || !info.Mode().IsRegular() {
		return false
	}
	for _, name := range []string{"commondir", "config.worktree"} {
		if _, err := os.Lstat(filepath.Join(gitDir, name)); !os.IsNotExist(err) {
			return false
		}
	}
	return true
}

// lowerHex16 reports whether s is exactly 16 lower-case hex characters, the
// suffix CloneRepo gives its temporary folder.
func lowerHex16(s string) bool {
	if len(s) != 16 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// hasCaseTwin reports whether dir holds an entry whose name equals name
// ignoring case but is not name itself, or cannot be read: two spellings
// must never share or shadow one folder on a file system that ignores case.
func hasCaseTwin(dir, name string) bool {
	list, err := os.ReadDir(dir)
	if err != nil {
		return true
	}
	for _, entry := range list {
		if entry.Name() != name && strings.EqualFold(entry.Name(), name) {
			return true
		}
	}
	return false
}

// adoptClone answers for a destination that is already there: adopted when
// it is a clone of the same repository on github.com, exists otherwise. It
// changes nothing in the folder, and never writes a marker into it.
func adoptClone(ctx context.Context, dest string, req terminalproto.RepoClone, git GitRunner) terminalproto.RepoCloneResult {
	exists := terminalproto.RepoCloneResult{Reason: terminalproto.RepoCloneExists}
	if !realDir(dest) || !ownConfig(filepath.Join(dest, ".git")) {
		return exists
	}
	// `git config --local --get-all` reads the folder's own config only
	// (never the person's global or system config) and fails outside a
	// repository git accepts; it applies no url.<base>.insteadOf rewrite:
	// this is the origin as configured. More than one value is refused: git
	// fetches from the first while `--get` would answer the last.
	out, err := git(pinGitDir(ctx, dest), dest, "config", "--local", "--get-all", "remote.origin.url")
	if err != nil {
		return exists
	}
	if !originNames(out, req) {
		return exists
	}
	origin, marked := cloneMarked(dest)
	return terminalproto.RepoCloneResult{
		Dir:           dest,
		DefaultBranch: cloneDefaultBranch(ctx, dest, git),
		Adopted:       true,
		Marked:        marked && sameRepo(origin, req),
	}
}

// sameRepo reports whether origin ("owner/repo") names req's repository;
// GitHub names ignore case.
func sameRepo(origin string, req terminalproto.RepoClone) bool {
	return strings.EqualFold(origin, req.Owner+"/"+req.Repo)
}

// realDir reports whether path is a directory itself, not a symlink to one.
func realDir(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir()
}

// writeCloneMarker writes the marker into the new clone at dir; it refuses
// a .git that is not a real directory and a marker that is already there.
func writeCloneMarker(dir string, req terminalproto.RepoClone) error {
	gitDir := filepath.Join(dir, ".git")
	if !realDir(gitDir) {
		return errors.New("the clone has no .git directory")
	}
	f, err := os.OpenFile(filepath.Join(gitDir, cloneMarker), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(req.Owner + "/" + req.Repo + "\n")
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}

// cloneMarked answers the "owner/repo" the reet marker in dir names, only
// when .git is a real directory, the marker a regular file (not a symlink)
// and its content one valid "owner/repo" line.
func cloneMarked(dir string) (origin string, ok bool) {
	gitDir := filepath.Join(dir, ".git")
	if !realDir(gitDir) {
		return "", false
	}
	path := filepath.Join(gitDir, cloneMarker)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer f.Close()
	// The file opened must be the one looked at, not a symlink swapped in.
	if opened, err := f.Stat(); err != nil || !os.SameFile(info, opened) {
		return "", false
	}
	data, err := io.ReadAll(io.LimitReader(f, 256))
	if err != nil {
		return "", false
	}
	line, found := strings.CutSuffix(string(data), "\n")
	owner, repo, slash := strings.Cut(line, "/")
	if !found || !slash || !terminalproto.ValidGitHubOwner(owner) || !terminalproto.ValidGitHubRepo(repo) {
		return "", false
	}
	return line, true
}

// cloneDefaultBranch is the repository's default branch (syncDefaultBase),
// else the branch its working tree has checked out, else "". A clone whose
// HEAD has no commit (an empty repository) has none: its HEAD names a branch
// that does not exist yet.
func cloneDefaultBranch(ctx context.Context, dir string, git GitRunner) string {
	ctx = pinGitDir(ctx, dir)
	if _, err := git(ctx, dir, "rev-parse", "--verify", "--quiet", "HEAD^{commit}"); err != nil {
		return ""
	}
	if name := syncDefaultBase(ctx, dir, git); name != "" {
		return name
	}
	out, err := git(ctx, dir, "symbolic-ref", "--quiet", "--short", "HEAD")
	if name := strings.TrimSuffix(string(out), "\n"); err == nil && terminalproto.ValidRefName(name) {
		return name
	}
	return ""
}

// renameIfAbsent renames from to to unless to is there, for systems
// without an atomic rename that refuses to replace: the check and the rename
// are two steps, so a folder made between them could still be replaced if
// it is empty.
func renameIfAbsent(from, to string) error {
	if _, err := os.Lstat(to); !os.IsNotExist(err) {
		return os.ErrExist
	}
	return os.Rename(from, to)
}
