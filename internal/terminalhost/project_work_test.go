//go:build linux || darwin

package terminalhost

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// landedRepo is a repository at home/site on main, with the VM's work on branch reet/vm-vm-a: it changes README
// and adds notes.txt.
func landedRepo(t *testing.T) (home, dir string) {
	t.Helper()
	home = worktreeHome(t)
	dir = newRepo(t, home, "site")
	testGit(t, dir, "switch", "-q", "-c", "reet/vm-vm-a")
	writeFile(t, filepath.Join(dir, "README"), "hello from the VM\n")
	writeFile(t, filepath.Join(dir, "notes.txt"), "notes\n")
	testGit(t, dir, "add", ".")
	testGit(t, dir, "commit", "-q", "-m", "work")
	testGit(t, dir, "switch", "-q", "main")
	return home, dir
}

func landWork(t *testing.T, home string, w terminalproto.ProjectWork) terminalproto.ProjectWorkResult {
	t.Helper()
	r := LandedWork(context.Background(), home, w)
	if _, err := terminalproto.Encode(terminalproto.Message{Version: terminalproto.Version, RequestID: "project-work-00001", Generation: 1, Body: r}); err != nil {
		t.Fatalf("the answer does not encode: %v (%+v)", err, r)
	}
	return r
}

func refusedSaying(t *testing.T, r terminalproto.ProjectWorkResult, sentence string) {
	t.Helper()
	if r.Reason != terminalproto.VMMakeFailed || r.Detail != sentence {
		t.Fatalf("answer %+v, want the refusal %q", r, sentence)
	}
}

// folderState is what a refusal must leave exactly as it was: HEAD, what git says of the working tree, and every
// file's content.
func folderState(t *testing.T, dir string) string {
	t.Helper()
	state := testGit(t, dir, "rev-parse", "HEAD") + "\n" + testGit(t, dir, "status", "--porcelain", "--ignored") + "\n"
	for _, name := range []string{"README", "notes.txt", "local.txt", ".env"} {
		data, _ := os.ReadFile(filepath.Join(dir, name))
		state += name + ":" + string(data) + "\n"
	}
	return state
}

func TestMergeFastForwardsAndKeepsOtherBranches(t *testing.T) {
	home, dir := landedRepo(t)
	testGit(t, dir, "branch", "keep-me")
	tip := testGit(t, dir, "rev-parse", "reet/vm-vm-a")
	// An uncommitted change to a file the work does not touch is carried through.
	writeFile(t, filepath.Join(dir, "local.txt"), "mine\n")
	if r := landWork(t, home, terminalproto.ProjectWork{Action: "merge", Dir: dir, Branch: "reet/vm-vm-a"}); r != (terminalproto.ProjectWorkResult{}) {
		t.Fatalf("merge answered %+v", r)
	}
	if head := testGit(t, dir, "rev-parse", "HEAD"); head != tip {
		t.Fatalf("HEAD is %s, want the work's %s as a fast-forward", head, tip)
	}
	if b := testGit(t, dir, "symbolic-ref", "--short", "HEAD"); b != "main" {
		t.Fatalf("on %s after the merge", b)
	}
	for _, branch := range []string{"keep-me", "reet/vm-vm-a"} {
		testGit(t, dir, "rev-parse", "--verify", "refs/heads/"+branch)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "local.txt")); string(data) != "mine\n" {
		t.Fatalf("the uncommitted file became %q", data)
	}
}

func TestMergeMakesAMergeCommitWhenTheFolderMovedOn(t *testing.T) {
	home, dir := landedRepo(t)
	writeFile(t, filepath.Join(dir, "other.txt"), "x\n")
	testGit(t, dir, "add", "other.txt")
	testGit(t, dir, "commit", "-q", "-m", "meanwhile")
	if r := landWork(t, home, terminalproto.ProjectWork{Action: "merge", Dir: dir, Branch: "reet/vm-vm-a"}); r != (terminalproto.ProjectWorkResult{}) {
		t.Fatalf("merge answered %+v", r)
	}
	if parents := strings.Fields(testGit(t, dir, "rev-list", "--parents", "-n", "1", "HEAD")); len(parents) != 3 {
		t.Fatalf("HEAD is not a merge: %v", parents)
	}
	if subject := testGit(t, dir, "log", "-1", "--format=%s"); subject != "Merge branch 'reet/vm-vm-a'" {
		t.Fatalf("the merge is called %q", subject)
	}
}

func TestMergeRefusesOverlappingEditsAndConflicts(t *testing.T) {
	notCommitted := "Your folder has changes to README that are not committed. Commit or put them aside, then merge."
	conflict := "The work does not merge cleanly into main. Merge reet/vm-vm-a yourself."
	// commitOnWork commits files onto the work's branch, as the VM would have.
	commitOnWork := func(t *testing.T, dir string, files map[string]string) {
		t.Helper()
		testGit(t, dir, "switch", "-q", "reet/vm-vm-a")
		for name, data := range files {
			if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o700); err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(dir, name), data)
		}
		testGit(t, dir, "add", ".")
		testGit(t, dir, "commit", "-q", "-m", "steer")
		testGit(t, dir, "switch", "-q", "main")
	}
	for _, c := range []struct {
		name, sentence string
		set            func(t *testing.T, dir string)
		after          func(t *testing.T, dir string)
	}{
		{"an uncommitted edit to the same file", notCommitted, func(t *testing.T, dir string) {
			writeFile(t, filepath.Join(dir, "README"), "my own edit\n")
			writeFile(t, filepath.Join(dir, "local.txt"), "mine\n")
		}, nil},
		{"a staged edit to the same file", notCommitted, func(t *testing.T, dir string) {
			writeFile(t, filepath.Join(dir, "README"), "my own edit\n")
			testGit(t, dir, "add", "README")
		}, nil},
		{"a commit that conflicts", conflict, func(t *testing.T, dir string) {
			writeFile(t, filepath.Join(dir, "README"), "a committed edit\n")
			testGit(t, dir, "commit", "-q", "-am", "mine")
			writeFile(t, filepath.Join(dir, "local.txt"), "mine\n")
		}, nil},
		{"an untracked file the work would replace", conflict, func(t *testing.T, dir string) {
			writeFile(t, filepath.Join(dir, "notes.txt"), "my own notes\n")
		}, nil},
		{"an ignored file the work would replace", conflict, func(t *testing.T, dir string) {
			testGit(t, dir, "switch", "-q", "reet/vm-vm-a")
			writeFile(t, filepath.Join(dir, ".env"), "from the VM\n")
			testGit(t, dir, "add", ".env")
			testGit(t, dir, "commit", "-q", "-m", "env")
			testGit(t, dir, "switch", "-q", "main")
			writeFile(t, filepath.Join(dir, ".git", "info", "exclude"), ".env\n")
			writeFile(t, filepath.Join(dir, ".env"), "SECRET=mine\n")
		}, nil},
		{"a merge of the person's own in progress", "site is in the middle of a merge, rebase or similar. Finish it, then merge.", func(t *testing.T, dir string) {
			testGit(t, dir, "switch", "-q", "-c", "theirs")
			writeFile(t, filepath.Join(dir, "README"), "theirs\n")
			testGit(t, dir, "commit", "-q", "-am", "theirs")
			testGit(t, dir, "switch", "-q", "main")
			writeFile(t, filepath.Join(dir, "README"), "ours\n")
			testGit(t, dir, "commit", "-q", "-am", "ours")
			if _, err := testGitErr(dir, "merge", "theirs"); err == nil {
				t.Fatal("the setup merge did not conflict")
			}
		}, nil},
		{"a folder on no branch", "site is on no branch. Switch to a branch, then merge.", func(t *testing.T, dir string) {
			testGit(t, dir, "switch", "-q", "--detach", "HEAD")
		}, nil},
		{"work that routes files through the person's filter", "The work changes .gitattributes, so merge reet/vm-vm-a yourself.", func(t *testing.T, dir string) {
			commitOnWork(t, dir, map[string]string{".gitattributes": "*.txt filter=t\n", "x.txt": "x\n"})
			testGit(t, dir, "config", "filter.t.smudge", "touch "+filepath.Join(filepath.Dir(dir), "smudged")+"; cat")
		}, func(t *testing.T, dir string) {
			if _, err := os.Lstat(filepath.Join(filepath.Dir(dir), "smudged")); err == nil {
				t.Fatal("the person's filter ran for the VM's work")
			}
		}},
		{"work that spells .gitattributes as a case-insensitive file system reads it", "The work changes .GitAttributes, so merge reet/vm-vm-a yourself.", func(t *testing.T, dir string) {
			commitOnWork(t, dir, map[string]string{".GitAttributes": "*.txt filter=t\n", "x.txt": "x\n"})
		}, nil},
		{"work that names its own lfs server", "The work changes sub/.lfsconfig, so merge reet/vm-vm-a yourself.", func(t *testing.T, dir string) {
			commitOnWork(t, dir, map[string]string{"sub/.lfsconfig": "[lfs]\n\turl = https://example.invalid/lfs\n"})
		}, nil},
		{"a merge commit with no name to make it with", "git on this machine has no name and email to make the merge commit with. Set them with git config, then merge.", func(t *testing.T, dir string) {
			writeFile(t, filepath.Join(dir, "other.txt"), "x\n")
			testGit(t, dir, "add", "other.txt")
			testGit(t, dir, "commit", "-q", "-m", "meanwhile")
			testGit(t, dir, "config", "--unset", "user.name")
			testGit(t, dir, "config", "--unset", "user.email")
		}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			home, dir := landedRepo(t)
			c.set(t, dir)
			sentence := strings.ReplaceAll(c.sentence, "site is", dir+" is")
			before := folderState(t, dir)
			refusedSaying(t, landWork(t, home, terminalproto.ProjectWork{Action: "merge", Dir: dir, Branch: "reet/vm-vm-a"}), sentence)
			if after := folderState(t, dir); after != before {
				t.Fatalf("the folder changed:\n%s\nbecame\n%s", before, after)
			}
			testGit(t, dir, "rev-parse", "--verify", "refs/heads/reet/vm-vm-a")
			if c.after != nil {
				c.after(t, dir)
			}
		})
	}
}

// failingMerge puts a git on PATH, for the rest of the test, that runs a merge and then does after and fails, as a git
// stopped part way would.
func failingMerge(t *testing.T, after string) {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := "#!/bin/sh\nfor a; do\n\tif [ \"$a\" = merge ]; then\n\t\t'" + real + "' \"$@\"\n\t\t" + after + "\n\t\texit 1\n\tfi\ndone\nexec '" + real + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// A merge git did not finish is put back where nothing of the person's is in the way, and said plainly where it is not.
func TestAMergeGitDidNotFinishIsPutBackOrSaidSo(t *testing.T) {
	merge := terminalproto.ProjectWork{Action: "merge", Dir: "", Branch: "reet/vm-vm-a"}
	partMerged := func(dir string) string {
		return "git did not finish merging reet/vm-vm-a into main, so " + dir + " may be left part-merged. Run git status in " + dir + "."
	}

	home, dir := landedRepo(t)
	merge.Dir = dir
	before := folderState(t, dir)
	failingMerge(t, ":")
	refusedSaying(t, landWork(t, home, merge), "git did not finish merging reet/vm-vm-a into main, so the folder was put back as it was. Merge reet/vm-vm-a yourself.")
	if after := folderState(t, dir); after != before {
		t.Fatalf("the folder was not put back:\n%s\nbecame\n%s", before, after)
	}

	// Something of the person's staged is never reset: the merge is said to be left as it is.
	home, dir = landedRepo(t)
	merge.Dir = dir
	writeFile(t, filepath.Join(dir, "local.txt"), "mine\n")
	testGit(t, dir, "add", "local.txt")
	failingMerge(t, ":")
	refusedSaying(t, landWork(t, home, merge), partMerged(dir))
	if staged := testGit(t, dir, "diff", "--cached", "--name-only"); !strings.Contains(staged, "local.txt") {
		t.Fatalf("the person's staged file was reset: %q", staged)
	}

	// A lock left on the index may be a git still at work: nothing is touched.
	home, dir = landedRepo(t)
	merge.Dir = dir
	tip := testGit(t, dir, "rev-parse", "reet/vm-vm-a")
	failingMerge(t, "touch '"+filepath.Join(dir, ".git", "index.lock")+"'")
	refusedSaying(t, landWork(t, home, merge), partMerged(dir))
	if head := testGit(t, dir, "rev-parse", "HEAD"); head != tip {
		t.Fatalf("HEAD moved to %s with a lock on the index", head)
	}
}

// Only a branch a VM's work landed on is merged or discarded, whatever the request was let through with.
func TestLandedWorkTouchesOnlyAVMBranch(t *testing.T) {
	home, dir := landedRepo(t)
	for _, branch := range []string{"keep-me", "reet-vm-", "reet/vm-Bad", "reet-vm-a/b", "reet/x-vm-a"} {
		testGit(t, dir, "branch", branch)
		refusedSaying(t, landWork(t, home, terminalproto.ProjectWork{Action: "discard", Dir: dir, Branch: branch}),
			branch+" is not work from a reet microVM, so nothing was changed.")
		testGit(t, dir, "rev-parse", "--verify", "refs/heads/"+branch)
	}
}

// Work landed as reet-vm-NAME, where a branch called reet blocked reet/vm-NAME, merges and discards as the other does.
func TestWorkLandedAsReetVMNameMergesAndDiscards(t *testing.T) {
	home, dir := landedRepo(t)
	testGit(t, dir, "branch", "-m", "reet/vm-vm-a", "reet-vm-vm-a")
	testGit(t, dir, "branch", "reet")
	tip := testGit(t, dir, "rev-parse", "reet-vm-vm-a")
	if r := landWork(t, home, terminalproto.ProjectWork{Action: "merge", Dir: dir, Branch: "reet-vm-vm-a"}); r != (terminalproto.ProjectWorkResult{}) {
		t.Fatalf("merge answered %+v", r)
	}
	if head := testGit(t, dir, "rev-parse", "HEAD"); head != tip {
		t.Fatalf("HEAD is %s, want %s", head, tip)
	}
	if r := landWork(t, home, terminalproto.ProjectWork{Action: "discard", Dir: dir, Branch: "reet-vm-vm-a"}); r != (terminalproto.ProjectWorkResult{}) {
		t.Fatalf("discard answered %+v", r)
	}
	if _, err := testGitErr(dir, "rev-parse", "--verify", "refs/heads/reet-vm-vm-a"); err == nil {
		t.Fatal("the work's branch is still there")
	}
	testGit(t, dir, "rev-parse", "--verify", "refs/heads/reet")
}

func TestDiscardDeletesTheBranchOrThePatchOnly(t *testing.T) {
	home, dir := landedRepo(t)
	testGit(t, dir, "branch", "keep-me")
	if r := landWork(t, home, terminalproto.ProjectWork{Action: "discard", Dir: dir, Branch: "reet/vm-vm-a"}); r != (terminalproto.ProjectWorkResult{}) {
		t.Fatalf("discard answered %+v", r)
	}
	if _, err := testGitErr(dir, "rev-parse", "--verify", "refs/heads/reet/vm-vm-a"); err == nil {
		t.Fatal("the work's branch is still there")
	}
	testGit(t, dir, "rev-parse", "--verify", "refs/heads/keep-me")
	// Gone already is discarded.
	if r := landWork(t, home, terminalproto.ProjectWork{Action: "discard", Dir: dir, Branch: "reet/vm-vm-a"}); r != (terminalproto.ProjectWorkResult{}) {
		t.Fatalf("a second discard answered %+v", r)
	}

	// A branch that is checked out is not deleted.
	testGit(t, dir, "switch", "-q", "-c", "reet/vm-vm-b")
	refusedSaying(t, landWork(t, home, terminalproto.ProjectWork{Action: "discard", Dir: dir, Branch: "reet/vm-vm-b"}),
		"reet/vm-vm-b is checked out in "+dir+". Switch to another branch, then discard it.")
	testGit(t, dir, "rev-parse", "--verify", "refs/heads/reet/vm-vm-b")

	patch := dir + ".reet-vm-vm-c.patch"
	writeFile(t, patch, "not applied\n")
	other := dir + ".notes"
	writeFile(t, other, "mine\n")
	if r := landWork(t, home, terminalproto.ProjectWork{Action: "discard", Dir: dir, Patch: patch}); r != (terminalproto.ProjectWorkResult{}) {
		t.Fatalf("discard answered %+v", r)
	}
	if _, err := os.Lstat(patch); !os.IsNotExist(err) {
		t.Fatalf("the patch is still there: %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal(err)
	}
	// Only a patch beside the folder, named for a VM, is ever removed.
	for _, p := range []string{other, filepath.Join(home, "elsewhere.reet-vm-vm-c.patch"), dir + ".reet-vm-../x.patch"} {
		writeFile(t, other, "mine\n")
		if r := LandedWork(context.Background(), home, terminalproto.ProjectWork{Action: "discard", Dir: dir, Patch: p}); r.Reason != terminalproto.VMMakeFailed {
			t.Fatalf("%s: answered %+v", p, r)
		}
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal(err)
	}
}

func TestAPatchMergesIntoAPlainFolder(t *testing.T) {
	home := worktreeHome(t)
	dir := filepath.Join(home, "plain")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "README"), "hello\n")
	patch := dir + ".reet-vm-vm-a.patch"
	writeFile(t, patch, "diff --git a/README b/README\n--- a/README\n+++ b/README\n@@ -1 +1 @@\n-hello\n+hello from the VM\n"+
		"diff --git a/notes.txt b/notes.txt\nnew file mode 100644\n--- /dev/null\n+++ b/notes.txt\n@@ -0,0 +1 @@\n+notes\n")
	if r := landWork(t, home, terminalproto.ProjectWork{Action: "merge", Dir: dir, Patch: patch}); r != (terminalproto.ProjectWorkResult{}) {
		t.Fatalf("merge answered %+v", r)
	}
	for name, want := range map[string]string{"README": "hello from the VM\n", "notes.txt": "notes\n"} {
		if data, _ := os.ReadFile(filepath.Join(dir, name)); string(data) != want {
			t.Fatalf("%s is %q", name, data)
		}
	}
	if _, err := os.Lstat(patch); !os.IsNotExist(err) {
		t.Fatalf("the applied patch is still there: %v", err)
	}

	// A patch that no longer applies changes nothing, and stays.
	writeFile(t, patch, "diff --git a/README b/README\n--- a/README\n+++ b/README\n@@ -1 +1 @@\n-hello\n+again\n"+
		"diff --git a/new.txt b/new.txt\nnew file mode 100644\n--- /dev/null\n+++ b/new.txt\n@@ -0,0 +1 @@\n+new\n")
	refusedSaying(t, landWork(t, home, terminalproto.ProjectWork{Action: "merge", Dir: dir, Patch: patch}),
		"The work does not merge cleanly into "+dir+". Apply "+patch+" yourself.")
	if data, _ := os.ReadFile(filepath.Join(dir, "README")); string(data) != "hello from the VM\n" {
		t.Fatalf("README is %q", data)
	}
	if _, err := os.Lstat(filepath.Join(dir, "new.txt")); !os.IsNotExist(err) {
		t.Fatal("part of a patch that does not apply was applied")
	}
	if _, err := os.Stat(patch); err != nil {
		t.Fatal(err)
	}
}

func TestAPatchThatSteersGitOrCannotBeRemovedIsSaidSo(t *testing.T) {
	home := worktreeHome(t)
	dir := filepath.Join(home, "plain")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "README"), "hello\n")
	patch := dir + ".reet-vm-vm-a.patch"
	writeFile(t, patch, "diff --git a/README b/README\n--- a/README\n+++ b/README\n@@ -1 +1 @@\n-hello\n+changed\n"+
		"diff --git a/sub/.gitattributes b/sub/.gitattributes\nnew file mode 100644\n--- /dev/null\n+++ b/sub/.gitattributes\n@@ -0,0 +1 @@\n+* filter=lfs\n")
	refusedSaying(t, landWork(t, home, terminalproto.ProjectWork{Action: "merge", Dir: dir, Patch: patch}),
		"The work changes sub/.gitattributes, so apply "+patch+" yourself.")
	if data, _ := os.ReadFile(filepath.Join(dir, "README")); string(data) != "hello\n" {
		t.Fatalf("README is %q", data)
	}
	if _, err := os.Stat(patch); err != nil {
		t.Fatal(err)
	}

	writeFile(t, patch, "diff --git a/README b/README\n--- a/README\n+++ b/README\n@@ -1 +1 @@\n-hello\n+changed\n"+
		"diff --git a/sub/.LFSConfig b/sub/.LFSConfig\nnew file mode 100644\n--- /dev/null\n+++ b/sub/.LFSConfig\n@@ -0,0 +1 @@\n+[lfs]\n")
	refusedSaying(t, landWork(t, home, terminalproto.ProjectWork{Action: "merge", Dir: dir, Patch: patch}),
		"The work changes sub/.LFSConfig, so apply "+patch+" yourself.")
	if data, _ := os.ReadFile(filepath.Join(dir, "README")); string(data) != "hello\n" {
		t.Fatalf("README is %q", data)
	}
	if _, err := os.Lstat(filepath.Join(dir, "sub")); !os.IsNotExist(err) {
		t.Fatal("part of a refused patch was applied")
	}

	writeFile(t, patch, "diff --git a/README b/README\n--- a/README\n+++ b/README\n@@ -1 +1 @@\n-hello\n+changed\n")
	removeLandedPatch = func(string) error { return os.ErrPermission }
	t.Cleanup(func() { removeLandedPatch = os.Remove })
	refusedSaying(t, landWork(t, home, terminalproto.ProjectWork{Action: "merge", Dir: dir, Patch: patch}),
		"The work was merged into "+dir+", but "+patch+" could not be removed. Remove it by hand.")
	if data, _ := os.ReadFile(filepath.Join(dir, "README")); string(data) != "changed\n" {
		t.Fatalf("README is %q", data)
	}
}

// The names are read as every file system git runs on reads them.
func TestSteersGitReadsTheNameAsTheFileSystemDoes(t *testing.T) {
	for path, want := range map[string]bool{
		".gitattributes": true, "a/b/.GITATTRIBUTES": true, ".LfsConfig": true, ".gitattributes. ": true,
		".git\u200cattributes": true, "sub/.lfs\ufeffconfig": true,
		"gitattributes": false, ".gitattributes.bak": false, "a.gitattributes/x": false, ".lfsconfig/x": false,
	} {
		if steersGit(path) != want {
			t.Errorf("%q: %v", path, !want)
		}
	}
}
