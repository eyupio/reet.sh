package vmhost

import (
	"context"
	"crypto/sha256"
	"fmt"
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
		"an older stash, popped": {func(work string) {
			runTestGit(t, work, "stash", "drop", "-q")
		}, ""},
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
			writeFile(t, filepath.Join(src, "a.txt"), "another stash\n")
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

// needLFS sets git LFS's filter up for this test alone, as the template does for its guests.
func needLFS(t *testing.T) {
	t.Helper()
	needGit(t)
	if _, err := exec.LookPath("git-lfs"); err != nil {
		t.Skip("no git-lfs here")
	}
	config := filepath.Join(t.TempDir(), "gitconfig")
	t.Setenv("GIT_CONFIG_SYSTEM", config)
	t.Setenv("HOME", t.TempDir())
	if out, err := exec.Command("git", "config", "-f", config, "filter.lfs.clean", "git-lfs clean -- %f").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if out, err := exec.Command("git", "config", "-f", config, "filter.lfs.smudge", "git-lfs smudge -- %f").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

// Each commit names its own version of a large file, and one marked binary is as large as any.
func TestLandBringsEveryVersionOfALargeFile(t *testing.T) {
	needGit(t)
	src := newWorkRepo(t)
	writeFile(t, filepath.Join(src, ".gitattributes"), "*.zip filter=lfs diff=lfs merge=lfs binary\n")
	runTestGit(t, src, "add", ".gitattributes")
	runTestGit(t, src, "commit", "-q", "-m", "attributes")
	versions := []string{"first", "second"}
	oidOf := func(content string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(content))) }
	out, _ := giveBack(t, src, func(work string) {
		for _, content := range versions {
			writeFile(t, filepath.Join(work, "a.zip"), fmt.Sprintf("version https://git-lfs.github.com/spec/v1\noid sha256:%s\nsize %d\n", oidOf(content), len(content)))
			writeFile(t, filepath.Join(work, lfsObject(oidOf(content))), content)
			runTestGit(t, work, "-c", "filter.lfs.clean=cat", "add", "a.zip")
			runTestGit(t, work, "commit", "-q", "-m", content)
		}
	})
	if _, err := Land(context.Background(), out, src, "vm-ab12"); err != nil {
		t.Fatal(err)
	}
	for _, content := range versions {
		if b, err := os.ReadFile(filepath.Join(src, lfsObject(oidOf(content)))); err != nil || string(b) != content {
			t.Errorf("%s: %q, %v", content, b, err)
		}
	}
}

// A folder that is not a repository comes back as a patch, which has to hold what a large file says.
func TestAPlainFoldersPatchHoldsItsLargeFiles(t *testing.T) {
	needLFS(t)
	src := filepath.Join(t.TempDir(), "site")
	writeFile(t, filepath.Join(src, ".gitattributes"), "*.psd filter=lfs diff=lfs merge=lfs -text\n")
	out, _ := giveBack(t, src, func(work string) { writeFile(t, filepath.Join(work, "new.psd"), "PRECIOUS\n") })
	landed, err := Land(context.Background(), out, src, "vm-ab12")
	if err != nil {
		t.Fatal(err)
	}
	if patch, err := os.ReadFile(landed.Patch); err != nil || !strings.Contains(string(patch), "PRECIOUS") {
		t.Fatalf("the patch: %v\n%s", err, patch)
	}
}

// A submodule nobody changed holds nothing that would be lost, whatever its commits hang from.
func TestLandDoesNotNameASubmoduleNobodyChanged(t *testing.T) {
	needGit(t)
	lib := newWorkRepo(t)
	runTestGit(t, lib, "commit", "-q", "--allow-empty", "-m", "released")
	runTestGit(t, lib, "tag", "v1")
	runTestGit(t, lib, "reset", "-q", "--hard", "HEAD~1") // now only the tag has it
	src := newWorkRepo(t)
	runTestGit(t, src, "-c", "protocol.file.allow=always", "submodule", "add", "-q", lib, "lib")
	runTestGit(t, filepath.Join(src, "lib"), "checkout", "-q", "v1")
	runTestGit(t, src, "add", "lib")
	runTestGit(t, src, "commit", "-q", "-m", "lib at v1")
	// The owner has a branch of their own in it that is nowhere else.
	runTestGit(t, filepath.Join(src, "lib"), "branch", "mine")
	runTestGit(t, filepath.Join(src, "lib"), "commit", "-q", "--allow-empty", "-m", "more")
	runTestGit(t, filepath.Join(src, "lib"), "branch", "-f", "mine", "HEAD")
	runTestGit(t, filepath.Join(src, "lib"), "checkout", "-q", "v1")
	out, _ := giveBack(t, src, func(work string) {
		runTestGit(t, work, "-c", "protocol.file.allow=always", "submodule", "update", "-q", "--init")
		writeFile(t, filepath.Join(work, "new.txt"), "new\n")
	})
	if _, err := Land(context.Background(), out, src, "vm-ab12"); err != nil {
		t.Fatal(err)
	}
	// Work done in it is still named.
	out, _ = giveBack(t, src, func(work string) {
		runTestGit(t, work, "-c", "protocol.file.allow=always", "submodule", "update", "-q", "--init")
		runTestGit(t, filepath.Join(work, "lib"), "commit", "-q", "--allow-empty", "-m", "the agent's")
	})
	if _, err := Land(context.Background(), out, src, "vm-ab12"); err == nil || !strings.Contains(err.Error(), "the repository in lib") {
		t.Fatalf("Land = %v", err)
	}
}
