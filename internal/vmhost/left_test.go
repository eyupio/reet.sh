package vmhost

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Work a VM holds that its landing would not bring stops the landing, by name, so nobody destroys the VM believing
// everything came back. What the folder arrived with, and what a remote has too, is not lost with it.
func TestLandRefusesWorkThatWouldBeLeftBehind(t *testing.T) {
	needGit(t)
	commit := func(dir, file string) {
		writeFile(t, filepath.Join(dir, file), file+"\n")
		runTestGit(t, dir, "add", file)
		runTestGit(t, dir, "commit", "-q", "-m", file)
	}
	for name, c := range map[string]struct {
		change func(work string)
		left   string // empty where nothing is
	}{
		"a branch of its own": {func(work string) {
			runTestGit(t, work, "switch", "-q", "-c", "side")
			commit(work, "side.txt")
			runTestGit(t, work, "switch", "-q", "-")
		}, "the branch side"},
		"a branch that arrived and grew": {func(work string) {
			runTestGit(t, work, "switch", "-q", "earlier")
			commit(work, "more.txt")
			runTestGit(t, work, "switch", "-q", "-")
		}, "the branch earlier"},
		"a stash": {func(work string) {
			writeFile(t, filepath.Join(work, "a.txt"), "stashed\n")
			runTestGit(t, work, "stash", "-q")
		}, "a git stash"},
		"a worktree with a commit on no branch": {func(work string) {
			runTestGit(t, work, "worktree", "add", "-q", "--detach", work+"-wt")
			commit(work+"-wt", "wt.txt")
		}, "the worktree "},
		"a worktree with a file not committed": {func(work string) {
			runTestGit(t, work, "worktree", "add", "-q", "-b", "wt", work+"-wt")
			writeFile(t, filepath.Join(work+"-wt", "new.txt"), "new\n")
		}, "the worktree "},
		"a repository inside": {func(work string) {
			runTestGit(t, work, "init", "-q", "inner")
			commit(filepath.Join(work, "inner"), "inner.txt")
		}, "the repository in inner"},
		"branches that hold nothing new": {func(work string) {
			runTestGit(t, work, "branch", "same")
			runTestGit(t, work, "switch", "-q", "-c", "merged")
			commit(work, "merged.txt")
			runTestGit(t, work, "switch", "-q", "-")
			runTestGit(t, work, "merge", "-q", "merged")
			runTestGit(t, work, "worktree", "add", "-q", work+"-wt", "merged")
		}, ""},
		"a branch that was pushed": {func(work string) {
			remote := filepath.Join(t.TempDir(), "remote.git")
			runTestGit(t, work, "init", "-q", "--bare", remote)
			runTestGit(t, work, "remote", "add", "origin", remote)
			runTestGit(t, work, "switch", "-q", "-c", "pushed")
			commit(work, "pushed.txt")
			runTestGit(t, work, "push", "-q", "origin", "pushed")
			runTestGit(t, work, "switch", "-q", "-")
		}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			src := newWorkRepo(t)
			// The folder arrives with a branch and a stash of its own.
			runTestGit(t, src, "switch", "-q", "-c", "earlier")
			commit(src, "earlier.txt")
			runTestGit(t, src, "switch", "-q", "-")
			writeFile(t, filepath.Join(src, "a.txt"), "its own stash\n")
			runTestGit(t, src, "stash", "-q")
			out, _ := giveBack(t, src, func(work string) {
				c.change(work)
				writeFile(t, filepath.Join(work, "new.txt"), "new\n")
			})
			_, err := Land(context.Background(), out, src, "vm-ab12")
			if c.left == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "would be lost: "+c.left) {
				t.Fatalf("Land = %v, want it to name %s", err, c.left)
			}
			noWorkLanded(t, src, out)
		})
	}
}

// A file git LFS keeps comes back with the commit that names it; one that is not what its name says does not.
func TestLandBringsTheLargeFilesOfGitLFS(t *testing.T) {
	needGit(t)
	const oid = "ef537f25c895bfa782526529a9b63d97aa631564d5d789c2b765448c8635fb6c" // "The quick brown fox jumps over the lazy dog."
	content := "The quick brown fox jumps over the lazy dog."
	pointer := "version https://git-lfs.github.com/spec/v1\noid sha256:" + oid + "\nsize 44\n"
	guest := func(content string) func(string) {
		return func(work string) {
			writeFile(t, filepath.Join(work, "big.bin"), pointer)
			writeFile(t, filepath.Join(work, lfsObject(oid)), content)
			// One nothing names stays behind.
			other := strings.Repeat("ab", 32)
			writeFile(t, filepath.Join(work, lfsObject(other)), "other")
		}
	}
	src := newWorkRepo(t)
	out, _ := giveBack(t, src, guest(content))
	if entries := readOut(t, out); len(entries) != 3 || entries[2].name != "lfs/"+oid {
		t.Fatalf("the guest gave %d entries", len(entries))
	}
	if _, err := Land(context.Background(), out, src, "vm-ab12"); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(src, lfsObject(oid))); err != nil || string(b) != content {
		t.Fatalf("the large file: %q, %v", b, err)
	}

	src = newWorkRepo(t)
	out, _ = giveBack(t, src, guest("something else"))
	if _, err := Land(context.Background(), out, src, "vm-ab12"); err == nil {
		t.Fatal("a large file that is not what its name says was brought back")
	}
	noWorkLanded(t, src, out)
	if left := entries(t, filepath.Dir(filepath.Join(src, lfsObject(oid)))); len(left) != 0 {
		t.Fatalf("it left %v", left)
	}

	// A name that would leave the folder is no large file's.
	entries := readOut(t, out)
	entries[2].name = "lfs/../../../../" + strings.Repeat("a", 40)
	writeOut(t, out, entries...)
	if _, err := Land(context.Background(), out, src, "vm-ab12"); err == nil {
		t.Fatal("a large file with a path for a name was taken")
	}
}

// Once the guest has its folder the tar is cut to its manifest, and the work still lands by it.
func TestWorkLandsAfterTheTarIsCutToItsManifest(t *testing.T) {
	needGit(t)
	src := newWorkRepo(t)
	out, _ := giveBack(t, src, func(work string) { writeFile(t, filepath.Join(work, "new.txt"), "new\n") })
	in := filepath.Join(filepath.Dir(out), "in.tar")
	keepManifest(in)
	if info, _ := os.Stat(in); info.Size() != 2048 {
		t.Fatalf("the tar still takes %d bytes", info.Size())
	}
	if m, entries := tarEntries(t, in); m.VM != "vm-ab12" || !m.Repo || len(entries) != 0 {
		t.Fatalf("the tar holds %+v and %d files", m, len(entries))
	}
	if landed, err := Land(context.Background(), out, src, "vm-ab12"); err != nil || landed.Files != 1 {
		t.Fatalf("landed = %+v, %v", landed, err)
	}
}

func TestPackRefusesARepositoryThatBorrowsItsHistory(t *testing.T) {
	needGit(t)
	src := newWorkRepo(t)
	shared := filepath.Join(t.TempDir(), "site")
	if out, err := exec.Command("git", "clone", "-q", "--shared", src, shared).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	err := PackFolder(context.Background(), shared, "site", "vm-ab12", filepath.Join(t.TempDir(), "in.tar"))
	if err == nil || !strings.Contains(err.Error(), "borrows part of its history") {
		t.Fatalf("PackFolder = %v", err)
	}
	// What the refusal says to do works.
	runTestGit(t, shared, "repack", "-q", "-a", "-d")
	if err := os.Remove(filepath.Join(shared, ".git/objects/info/alternates")); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, shared, "fsck", "--strict")
	if err := PackFolder(context.Background(), shared, "site", "vm-ab12", filepath.Join(t.TempDir(), "in.tar")); err != nil {
		t.Fatal(err)
	}
}
