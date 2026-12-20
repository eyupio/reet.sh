package vmhost

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"
)

func needGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
}

func runTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "-c", "protocol.file.allow=always"}, args...)...)
	cmd.Env = append(gitEnvironment(os.Environ()), "GIT_CONFIG_GLOBAL=/dev/null")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// tarEntries reads every header of a tar, and the manifest that opens it.
func tarEntries(t *testing.T, path string) (WorkManifest, map[string]*tar.Header) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	tr := tar.NewReader(f)
	var m WorkManifest
	headers := map[string]*tar.Header{}
	for i := 0; ; i++ {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if h.Name != workManifestName {
				t.Fatalf("the first entry is %q, not the manifest", h.Name)
			}
			if err := json.NewDecoder(tr).Decode(&m); err != nil {
				t.Fatal(err)
			}
			continue
		}
		headers[h.Name] = h
	}
	return m, headers
}

// newWorkRepo is a repository with one commit of a.txt.
func newWorkRepo(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "site")
	writeFile(t, filepath.Join(dir, "a.txt"), "a\n")
	runTestGit(t, dir, "init", "-q")
	runTestGit(t, dir, "add", "a.txt")
	runTestGit(t, dir, "commit", "-q", "-m", "first")
	return dir
}

func TestPackHonoursGitignoreAndKeepsGit(t *testing.T) {
	needGit(t)
	dir := newWorkRepo(t)
	writeFile(t, filepath.Join(dir, ".gitignore"), "node_modules/\n")
	writeFile(t, filepath.Join(dir, "gone.txt"), "gone\n")
	runTestGit(t, dir, "add", ".gitignore", "gone.txt")
	runTestGit(t, dir, "commit", "-q", "-m", "second")
	if err := os.Remove(filepath.Join(dir, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "node_modules", "x"), "big\n")
	writeFile(t, filepath.Join(dir, "new.txt"), "new\n")

	out := filepath.Join(t.TempDir(), "in.tar")
	if err := PackFolder(context.Background(), dir, "site", "vm-ab12", out); err != nil {
		t.Fatal(err)
	}
	m, entries := tarEntries(t, out)
	if m != (WorkManifest{Name: "site", VM: "vm-ab12", Repo: true}) {
		t.Fatalf("manifest = %+v", m)
	}
	for _, want := range []string{"work/a.txt", "work/new.txt", "work/.gitignore", "work/.git/HEAD"} {
		if entries[want] == nil {
			t.Errorf("the tar has no %s", want)
		}
	}
	for _, unwanted := range []string{"work/node_modules/x", "work/gone.txt"} {
		if entries[unwanted] != nil {
			t.Errorf("the tar has %s", unwanted)
		}
	}
}

func TestPackStoresLinksAsLinks(t *testing.T) {
	for _, repo := range []bool{false, true} {
		dir := filepath.Join(t.TempDir(), "site")
		writeFile(t, filepath.Join(dir, "a.txt"), "a\n")
		if err := os.Symlink("/etc/passwd", filepath.Join(dir, "l")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("/etc", filepath.Join(dir, "d")); err != nil {
			t.Fatal(err)
		}
		if repo {
			needGit(t)
			runTestGit(t, dir, "init", "-q")
			runTestGit(t, dir, "add", "-A")
			runTestGit(t, dir, "commit", "-q", "-m", "first")
		}
		out := filepath.Join(t.TempDir(), "in.tar")
		if err := PackFolder(context.Background(), dir, "site", "vm-ab12", out); err != nil {
			t.Fatal(err)
		}
		_, entries := tarEntries(t, out)
		for name, target := range map[string]string{"work/l": "/etc/passwd", "work/d": "/etc"} {
			h := entries[name]
			if h == nil || h.Typeflag != tar.TypeSymlink || h.Linkname != target || h.Size != 0 {
				t.Fatalf("repo %v: %s is %+v, not a link to %s", repo, name, h, target)
			}
		}
		for name := range entries {
			if strings.HasPrefix(name, "work/d/") || strings.Contains(name, "passwd") {
				t.Fatalf("repo %v: the tar followed a link out of the folder: %s", repo, name)
			}
		}
	}
}

func TestPackRefusesOver2GB(t *testing.T) {
	old := MaxCopyBytes
	MaxCopyBytes = 10
	t.Cleanup(func() { MaxCopyBytes = old })
	dir := filepath.Join(t.TempDir(), "site")
	writeFile(t, filepath.Join(dir, "big"), strings.Repeat("x", 20))
	out := filepath.Join(t.TempDir(), "in.tar")
	err := PackFolder(context.Background(), dir, "site", "vm-ab12", out)
	var tooLarge ErrTooLarge
	if !errors.As(err, &tooLarge) || tooLarge.Bytes < 20 {
		t.Fatalf("err = %v, want ErrTooLarge of at least 20 bytes", err)
	}
	if _, err := os.Lstat(out); !os.IsNotExist(err) {
		t.Fatalf("a tar was written: %v", err)
	}
}

func TestPackRefusesAWorktreeAndCopiesAnEmptyRepositoryAsAFolder(t *testing.T) {
	needGit(t)
	worktree := filepath.Join(t.TempDir(), "site")
	writeFile(t, filepath.Join(worktree, ".git"), "gitdir: /somewhere/else/.git/worktrees/site\n")
	writeFile(t, filepath.Join(worktree, "a.txt"), "a\n")
	out := filepath.Join(t.TempDir(), "in.tar")
	err := PackFolder(context.Background(), worktree, "site", "vm-ab12", out)
	if err == nil || !strings.Contains(err.Error(), "worktree") {
		t.Fatalf("a worktree packed: %v", err)
	}
	if _, err := os.Lstat(out); !os.IsNotExist(err) {
		t.Fatalf("a tar was written for a worktree: %v", err)
	}

	empty := filepath.Join(t.TempDir(), "site")
	writeFile(t, filepath.Join(empty, ".gitignore"), "ignored/\n")
	writeFile(t, filepath.Join(empty, "ignored", "x"), "x\n")
	writeFile(t, filepath.Join(empty, "a.txt"), "a\n")
	runTestGit(t, empty, "init", "-q")
	if err := PackFolder(context.Background(), empty, "site", "vm-ab12", out); err != nil {
		t.Fatal(err)
	}
	m, entries := tarEntries(t, out)
	if m.Repo {
		t.Fatal("a repository with no commit was packed as a repository")
	}
	if entries["work/a.txt"] == nil || entries["work/ignored/x"] != nil {
		t.Fatalf("entries = %v, want a.txt and not what .gitignore names", entries)
	}
	for name := range entries {
		if strings.HasPrefix(name, "work/.git/") {
			t.Fatalf("a repository with no commit brought its .git: %s", name)
		}
	}
}

func takeInto(t *testing.T, src string) (root, state string) {
	t.Helper()
	root = filepath.Join(t.TempDir(), "home", "reet", "repos")
	state = filepath.Join(t.TempDir(), "var", "work.json")
	if err := TakeWork(src, root, state, os.Getuid(), os.Getgid()); err != nil {
		t.Fatal(err)
	}
	return root, state
}

func readWorkState(t *testing.T, path string) workState {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var s workState
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestTakeWorkUnpacksOnceAndRecordsTheBase(t *testing.T) {
	needGit(t)
	dir := newWorkRepo(t)
	writeFile(t, filepath.Join(dir, "new.txt"), "new\n")
	if err := os.Symlink("a.txt", filepath.Join(dir, "l")); err != nil {
		t.Fatal(err)
	}
	head := runTestGit(t, dir, "rev-parse", "HEAD")
	in := filepath.Join(t.TempDir(), "in.tar")
	if err := PackFolder(context.Background(), dir, "site", "vm-ab12", in); err != nil {
		t.Fatal(err)
	}
	root, state := takeInto(t, in)
	work := filepath.Join(root, "site")
	for name, want := range map[string]string{"a.txt": "a\n", "new.txt": "new\n"} {
		if got, err := os.ReadFile(filepath.Join(work, name)); err != nil || string(got) != want {
			t.Fatalf("%s = %q, %v", name, got, err)
		}
	}
	if target, err := os.Readlink(filepath.Join(work, "l")); err != nil || target != "a.txt" {
		t.Fatalf("the link came back as %q, %v", target, err)
	}
	if got := runTestGit(t, work, "rev-parse", "HEAD"); got != head {
		t.Fatalf("HEAD = %s, want %s", got, head)
	}
	s := readWorkState(t, state)
	if s != (workState{Dir: work, Base: head, VM: "vm-ab12"}) {
		t.Fatalf("state = %+v", s)
	}

	writeFile(t, filepath.Join(work, "a.txt"), "changed in the guest\n")
	if err := TakeWork(in, root, state, os.Getuid(), os.Getgid()); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(work, "a.txt")); string(got) != "changed in the guest\n" {
		t.Fatalf("a second take changed the folder: %q", got)
	}
	if again := readWorkState(t, state); again != s {
		t.Fatalf("a second take changed the state: %+v", again)
	}
}

func TestTakeWorkMakesAPlainFolderARepository(t *testing.T) {
	needGit(t)
	dir := filepath.Join(t.TempDir(), "notes")
	writeFile(t, filepath.Join(dir, "a.txt"), "a\n")
	writeFile(t, filepath.Join(dir, "sub", "b.txt"), "b\n")
	in := filepath.Join(t.TempDir(), "in.tar")
	if err := PackFolder(context.Background(), dir, "notes", "vm-ab12", in); err != nil {
		t.Fatal(err)
	}
	root, state := takeInto(t, in)
	work := filepath.Join(root, "notes")
	s := readWorkState(t, state)
	if !s.Plain || s.Dir != work {
		t.Fatalf("state = %+v", s)
	}
	if n := runTestGit(t, work, "rev-list", "--count", "HEAD"); n != "1" {
		t.Fatalf("%s commits, want 1", n)
	}
	if got := runTestGit(t, work, "rev-parse", "HEAD"); got != s.Base {
		t.Fatalf("Base %s is not HEAD %s", s.Base, got)
	}
	if msg := runTestGit(t, work, "log", "-1", "--format=%s"); msg != "What arrived from notes" {
		t.Fatalf("message = %q", msg)
	}
	if files := runTestGit(t, work, "ls-files"); files != "a.txt\nsub/b.txt" {
		t.Fatalf("committed %q", files)
	}
}

// hostileTar writes a tar of the manifest then the given entries.
func hostileTar(t *testing.T, m WorkManifest, entries ...*tar.Header) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "in.tar")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	tw := tar.NewWriter(f)
	data, _ := json.Marshal(m)
	if err := tw.WriteHeader(&tar.Header{Name: workManifestName, Mode: 0o644, Size: int64(len(data)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	tw.Write(data)
	for _, h := range entries {
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Size > 0 {
			tw.Write([]byte(strings.Repeat("x", int(h.Size))))
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTakeWorkRefusesWhatWouldLeaveTheFolder(t *testing.T) {
	needGit(t)
	outside := t.TempDir()
	plain := WorkManifest{Name: "site", VM: "vm-ab12"}
	reg := func(name string) *tar.Header {
		return &tar.Header{Name: name, Mode: 0o644, Size: 3, Typeflag: tar.TypeReg}
	}
	link := func(name, target string) *tar.Header {
		return &tar.Header{Name: name, Linkname: target, Typeflag: tar.TypeSymlink}
	}
	for what, src := range map[string]string{
		"an absolute path":               hostileTar(t, plain, reg("/tmp/x")),
		"a path outside work":            hostileTar(t, plain, reg("other/x")),
		"dot dot":                        hostileTar(t, plain, reg("work/../../x")),
		"a file through a link":          hostileTar(t, plain, link("work/out", outside), reg("work/out/x")),
		"a file through a relative link": hostileTar(t, plain, link("work/out", strings.Repeat("../", 40)+strings.TrimPrefix(outside, "/")), reg("work/out/x")),
		"a file over a link":             hostileTar(t, plain, link("work/out", filepath.Join(outside, "x")), reg("work/out")),
		"a hard link":                    hostileTar(t, plain, &tar.Header{Name: "work/h", Linkname: "/etc/passwd", Typeflag: tar.TypeLink}),
		"a manifest name with a /":       hostileTar(t, WorkManifest{Name: "../site", VM: "vm-ab12"}, reg("work/x")),
		"a manifest with no VM name":     hostileTar(t, WorkManifest{Name: "site", VM: "x/y"}, reg("work/x")),
	} {
		root := filepath.Join(t.TempDir(), "repos")
		state := filepath.Join(t.TempDir(), "work.json")
		if err := TakeWork(src, root, state, os.Getuid(), os.Getgid()); err == nil {
			t.Errorf("%s was taken", what)
		}
		if _, err := os.Lstat(state); !os.IsNotExist(err) {
			t.Errorf("%s: a state file was written", what)
		}
		if left, _ := os.ReadDir(root); len(left) != 0 {
			t.Errorf("%s: left %v in the root", what, left)
		}
		if left, _ := os.ReadDir(outside); len(left) != 0 {
			t.Fatalf("%s: wrote %v outside the folder", what, left)
		}
	}
}

func TestTakeWorkRefusesMoreThanTheCap(t *testing.T) {
	old := MaxCopyBytes
	MaxCopyBytes = 10
	t.Cleanup(func() { MaxCopyBytes = old })
	src := hostileTar(t, WorkManifest{Name: "site", VM: "vm-ab12"},
		&tar.Header{Name: "work/a", Mode: 0o644, Size: 6, Typeflag: tar.TypeReg},
		&tar.Header{Name: "work/b", Mode: 0o644, Size: 6, Typeflag: tar.TypeReg})
	root := filepath.Join(t.TempDir(), "repos")
	if err := TakeWork(src, root, filepath.Join(t.TempDir(), "work.json"), os.Getuid(), os.Getgid()); err == nil {
		t.Fatal("a tar over the cap was taken")
	}
	if left, _ := os.ReadDir(root); len(left) != 0 {
		t.Fatalf("left %v in the root", left)
	}
}

func TestPackRefusesABrokenOrLinkedGit(t *testing.T) {
	needGit(t)
	parent := newWorkRepo(t)
	broken := filepath.Join(parent, "inner")
	writeFile(t, filepath.Join(broken, "a.txt"), "a\n")
	if err := os.Mkdir(filepath.Join(broken, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "in.tar")
	if err := PackFolder(context.Background(), broken, "inner", "vm-ab12", out); err == nil || !strings.Contains(err.Error(), "cannot read as a repository") {
		t.Fatalf("an empty .git under a repository packed: %v", err)
	}
	linked := filepath.Join(t.TempDir(), "site")
	writeFile(t, filepath.Join(linked, "a.txt"), "a\n")
	if err := os.Symlink(filepath.Join(parent, ".git"), filepath.Join(linked, ".git")); err != nil {
		t.Fatal(err)
	}
	if err := PackFolder(context.Background(), linked, "site", "vm-ab12", out); err == nil || !strings.Contains(err.Error(), "is a link") {
		t.Fatalf("a .git that is a link packed: %v", err)
	}
	if _, err := os.Lstat(out); !os.IsNotExist(err) {
		t.Fatalf("a tar was written: %v", err)
	}
}

// noGitBelow fails when the tar holds a .git anywhere but at the top.
func noGitBelow(t *testing.T, entries map[string]*tar.Header) {
	t.Helper()
	for name := range entries {
		if strings.Contains(strings.TrimPrefix(name, "work/.git/"), ".git/") || strings.HasSuffix(name, "/.git") {
			t.Fatalf("the tar holds a nested .git: %s", name)
		}
	}
}

func TestAPlainFolderBringsNestedRepositoriesAsFiles(t *testing.T) {
	needGit(t)
	dir := filepath.Join(t.TempDir(), "notes")
	writeFile(t, filepath.Join(dir, "a.txt"), "a\n")
	writeFile(t, filepath.Join(dir, "empty", "x.txt"), "x\n")
	runTestGit(t, filepath.Join(dir, "empty"), "init", "-q")
	writeFile(t, filepath.Join(dir, "full", "y.txt"), "y\n")
	runTestGit(t, filepath.Join(dir, "full"), "init", "-q")
	runTestGit(t, filepath.Join(dir, "full"), "add", "-A")
	runTestGit(t, filepath.Join(dir, "full"), "commit", "-q", "-m", "y")
	in := filepath.Join(t.TempDir(), "in.tar")
	if err := PackFolder(context.Background(), dir, "notes", "vm-ab12", in); err != nil {
		t.Fatal(err)
	}
	_, entries := tarEntries(t, in)
	noGitBelow(t, entries)
	root, _ := takeInto(t, in)
	if files := runTestGit(t, filepath.Join(root, "notes"), "ls-files"); files != "a.txt\nempty/x.txt\nfull/y.txt" {
		t.Fatalf("committed %q", files)
	}
}

func TestARepositoryBringsAnUntrackedNestedCloneAsFilesAndKeepsItsSubmodule(t *testing.T) {
	needGit(t)
	lib := newWorkRepo(t)
	dir := newWorkRepo(t)
	runTestGit(t, dir, "submodule", "add", "-q", lib, "sub")
	runTestGit(t, dir, "commit", "-q", "-m", "sub")
	writeFile(t, filepath.Join(dir, "clone", "n.txt"), "n\n")
	// The clone's own .gitignore holds back what it ignores, as git would in the clone.
	writeFile(t, filepath.Join(dir, "clone", ".gitignore"), "build/\n")
	writeFile(t, filepath.Join(dir, "clone", "build", "huge"), "huge\n")
	runTestGit(t, filepath.Join(dir, "clone"), "init", "-q")
	runTestGit(t, filepath.Join(dir, "clone"), "add", "-A")
	runTestGit(t, filepath.Join(dir, "clone"), "commit", "-q", "-m", "n")
	writeFile(t, filepath.Join(dir, "bare", "m.txt"), "m\n")
	runTestGit(t, filepath.Join(dir, "bare"), "init", "-q")
	in := filepath.Join(t.TempDir(), "in.tar")
	if err := PackFolder(context.Background(), dir, "site", "vm-ab12", in); err != nil {
		t.Fatal(err)
	}
	m, entries := tarEntries(t, in)
	if !m.Repo {
		t.Fatal("not packed as a repository")
	}
	noGitBelow(t, entries)
	for _, want := range []string{"work/clone/n.txt", "work/clone/.gitignore", "work/bare/m.txt", "work/sub/"} {
		if entries[want] == nil {
			t.Errorf("the tar has no %s", want)
		}
	}
	if entries["work/clone/build/huge"] != nil {
		t.Error("the tar has what the clone's .gitignore ignores")
	}
	for name := range entries {
		if strings.HasPrefix(name, "work/sub/") && name != "work/sub/" {
			t.Errorf("the submodule's contents were packed: %s", name)
		}
	}
	root, _ := takeInto(t, in)
	work := filepath.Join(root, "site")
	// What give-work does: everything is added, and the submodule is not deleted.
	runTestGit(t, work, "add", "-A")
	if staged := runTestGit(t, work, "diff", "--cached", "--name-status"); staged != "A\tbare/m.txt\nA\tclone/.gitignore\nA\tclone/n.txt" {
		t.Fatalf("staged %q", staged)
	}
}

// A folder whose copy, and the work that may come back, would not fit on the disk is refused before the tar is written.
func TestPackRefusesWhenTheDiskHasNoRoom(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.txt"), "a\n")
	old := FreeBytes
	t.Cleanup(func() { FreeBytes = old })
	FreeBytes = func(string) (int64, error) { return MaxCopyBytes, nil }
	out := filepath.Join(t.TempDir(), "in.tar")
	var room ErrNoRoom
	if err := PackFolder(context.Background(), dir, "site", "vm-ab12", out); !errors.As(err, &room) || room.Free != MaxCopyBytes || room.Need <= MaxCopyBytes {
		t.Fatalf("packed with no room: %v %+v", err, room)
	}
	if _, err := os.Lstat(out); !os.IsNotExist(err) {
		t.Fatalf("a tar was written: %v", err)
	}
	FreeBytes = func(string) (int64, error) { return MaxCopyBytes + 1<<20, nil }
	if err := PackFolder(context.Background(), dir, "site", "vm-ab12", out); err != nil {
		t.Fatal(err)
	}
}

// A file swapped for a FIFO after it was listed is refused, not opened and waited on for ever.
func TestPackRefusesAFileThatBecameAFIFO(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.txt"), "a\n")
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	info, err := root.Lstat("a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "a.txt")); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(dir, "a.txt"), 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- packOne(tar.NewWriter(io.Discard), root, packEntry{rel: "a.txt", info: info}) }()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "a.txt changed while it was copied") {
			t.Fatalf("a FIFO packed: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("packing waited on a FIFO")
	}
}

// What a take killed part way left behind is cleared by the next take.
func TestTakeWorkClearsWhatAKilledTakeLeft(t *testing.T) {
	needGit(t)
	src := hostileTar(t, WorkManifest{Name: "site", VM: "vm-ab12"}, &tar.Header{Name: "work/a", Mode: 0o644, Size: 3, Typeflag: tar.TypeReg})
	root := filepath.Join(t.TempDir(), "repos")
	writeFile(t, filepath.Join(root, ".take-123", "half"), "x")
	if err := TakeWork(src, root, filepath.Join(t.TempDir(), "work.json"), os.Getuid(), os.Getgid()); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(filepath.Join(root, ".take-*")); len(left) != 0 {
		t.Fatalf("left %v", left)
	}
}

// A guest's disks are found by the serials the kernel lists, whatever udev has linked so far.
func TestGuestDiskIsFoundByItsSerial(t *testing.T) {
	old := BlockDevices
	BlockDevices = t.TempDir()
	t.Cleanup(func() { BlockDevices = old })
	for name, serial := range map[string]string{"vda": "", "vdb": "reet-in\n", "vdc": "reet-out", "vdd": "reet-input"} {
		if err := os.MkdirAll(filepath.Join(BlockDevices, name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(BlockDevices, name, "serial"), []byte(serial), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	os.Mkdir(filepath.Join(BlockDevices, "sda"), 0o755) // a disk with no serial file
	for serial, want := range map[string]string{"reet-in": "/dev/vdb", "reet-out": "/dev/vdc", "reet-work": ""} {
		if got, ok := GuestDisk(serial); got != want || ok != (want != "") {
			t.Errorf("GuestDisk(%q) = %q, %v; want %q", serial, got, ok, want)
		}
	}
}

// giveBack packs src as VM vm-ab12 into a VM folder of its own, takes it into a guest, lets change alter the copy, and
// gives the work back to the out.raw beside the in.tar, as the host leaves them. It gives out.raw and the state file.
func giveBack(t *testing.T, src string, change func(work string)) (string, string) {
	t.Helper()
	vmDir := t.TempDir()
	in := filepath.Join(vmDir, "in.tar")
	if err := PackFolder(context.Background(), src, "site", "vm-ab12", in); err != nil {
		t.Fatal(err)
	}
	root, state := takeInto(t, in)
	change(filepath.Join(root, "site"))
	out := filepath.Join(vmDir, "out.raw")
	if err := os.WriteFile(out, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := GiveWork(state, out, os.Getuid(), os.Getgid()); err != nil {
		t.Fatal(err)
	}
	return out, state
}

// outEntry is one entry of an out.raw a test writes by hand.
type outEntry struct {
	name string
	data []byte
}

// readOut gives the entries of an out.raw.
func readOut(t *testing.T, out string) []outEntry {
	t.Helper()
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var entries []outEntry
	tr := tar.NewReader(f)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return entries
		}
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		entries = append(entries, outEntry{h.Name, data})
	}
}

// writeOut replaces an out.raw with a tar of entries.
func writeOut(t *testing.T, out string, entries ...outEntry) {
	t.Helper()
	w, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	tw := tar.NewWriter(w)
	for _, e := range entries {
		if err := tw.WriteHeader(&tar.Header{Name: e.name, Mode: 0o644, Size: int64(len(e.data)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		tw.Write(e.data)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
}

// workJSON is a work.json that says body is whole.
func workJSON(files int, names []string, body []byte) []byte {
	sum := sha256.Sum256(body)
	data, _ := json.Marshal(map[string]any{"Branch": "main", "Files": files, "Names": names, "Size": len(body), "SHA256": hex.EncodeToString(sum[:])})
	return data
}

// snapshot is what a folder holds outside .git, with the branch it has checked out and its commit.
func snapshot(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		b.WriteString(runTestGit(t, dir, "symbolic-ref", "HEAD") + " " + runTestGit(t, dir, "rev-parse", "HEAD") + "\n")
	}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.Name() == ".git" {
			if err == nil && d.IsDir() {
				return filepath.SkipDir
			}
			return err
		}
		if d.Type().IsRegular() {
			data, err := os.ReadFile(p)
			b.WriteString(p + "=" + string(data) + "\n")
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// noWorkLanded fails when src has a reet/ branch, a ref of reet's own or a patch beside it, or the VM folder holds
// anything but in.tar and out.raw.
func noWorkLanded(t *testing.T, src, out string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(src, ".git")); err == nil {
		if refs := runTestGit(t, src, "for-each-ref", "refs/heads/reet/", "refs/reet/"); refs != "" {
			t.Fatalf("refs landed: %q", refs)
		}
	}
	if _, err := os.Lstat(src + ".reet-vm-vm-ab12.patch"); !os.IsNotExist(err) {
		t.Fatalf("a patch landed: %v", err)
	}
	if left, _ := os.ReadDir(filepath.Dir(out)); len(left) != 2 {
		t.Fatalf("the VM folder holds %v", left)
	}
}

func TestGiveAndLandRoundTripsWork(t *testing.T) {
	needGit(t)
	src := newWorkRepo(t)
	writeFile(t, filepath.Join(src, "b.txt"), "b\n")
	runTestGit(t, src, "add", "b.txt")
	runTestGit(t, src, "commit", "-q", "-m", "second")
	before := snapshot(t, src)
	out, _ := giveBack(t, src, func(work string) {
		writeFile(t, filepath.Join(work, "c.txt"), "c\n")
		runTestGit(t, work, "add", "c.txt")
		runTestGit(t, work, "commit", "-q", "-m", "c in the guest")
		writeFile(t, filepath.Join(work, "new.txt"), "new\n")
		if err := os.Remove(filepath.Join(work, "b.txt")); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(work, "a.txt"), "a, changed in the guest\n")
	})
	landed, err := Land(context.Background(), out, src, "vm-ab12")
	if err != nil {
		t.Fatal(err)
	}
	if landed.Branch != "reet/vm-vm-ab12" || landed.Patch != "" || landed.Files != 4 ||
		strings.Join(landed.Names, " ") != "a.txt b.txt c.txt new.txt" {
		t.Fatalf("landed = %+v", landed)
	}
	if files := runTestGit(t, src, "ls-tree", "-r", "--name-only", "reet/vm-vm-ab12"); files != "a.txt\nc.txt\nnew.txt" {
		t.Fatalf("the branch holds %q", files)
	}
	if a := runTestGit(t, src, "show", "reet/vm-vm-ab12:a.txt"); a != "a, changed in the guest" {
		t.Fatalf("a.txt on the branch is %q", a)
	}
	if msg := runTestGit(t, src, "log", "-1", "--format=%s", "reet/vm-vm-ab12"); msg != "Work left uncommitted in reet microVM vm-ab12" {
		t.Fatalf("the last commit is %q", msg)
	}
	if after := snapshot(t, src); after != before {
		t.Fatalf("the folder changed:\n%s\nwas\n%s", after, before)
	}
	if refs := runTestGit(t, src, "for-each-ref", "refs/reet/"); refs != "" {
		t.Fatalf("the ref the bundle was fetched into is left: %q", refs)
	}
}

func TestGiveAndLandBringsAPlainFolderAsAPatch(t *testing.T) {
	needGit(t)
	src := filepath.Join(t.TempDir(), "notes")
	writeFile(t, filepath.Join(src, "a.txt"), "a\n")
	writeFile(t, filepath.Join(src, "sub", "b.txt"), "b\n")
	before := snapshot(t, src)
	out, _ := giveBack(t, src, func(work string) {
		writeFile(t, filepath.Join(work, "a.txt"), "a, changed\n")
		writeFile(t, filepath.Join(work, "c.bin"), "\x00\x01binary")
		if err := os.Remove(filepath.Join(work, "sub", "b.txt")); err != nil {
			t.Fatal(err)
		}
	})
	landed, err := Land(context.Background(), out, src, "vm-ab12")
	if err != nil {
		t.Fatal(err)
	}
	patch := src + ".reet-vm-vm-ab12.patch"
	if landed.Patch != patch || landed.Branch != "" || landed.Files != 3 {
		t.Fatalf("landed = %+v", landed)
	}
	runTestGit(t, src, "apply", "--check", patch)
	if after := snapshot(t, src); after != before {
		t.Fatalf("the folder changed:\n%s", after)
	}
}

// A host repository with a branch called reet cannot also hold reet/vm-NAME: the guest still gives its work, and the
// host lands it as reet-vm-NAME instead, saying so.
func TestAReetBranchLandsTheWorkAsReetVMName(t *testing.T) {
	needGit(t)
	src := newWorkRepo(t)
	runTestGit(t, src, "branch", "reet") // copied into the guest too
	out, _ := giveBack(t, src, func(work string) { writeFile(t, filepath.Join(work, "new.txt"), "new\n") })
	landed, err := Land(context.Background(), out, src, "vm-ab12")
	if err != nil || landed.Branch != "reet-vm-vm-ab12" || landed.Files != 1 {
		t.Fatalf("landed %+v, %v", landed, err)
	}
	if files := runTestGit(t, src, "ls-tree", "-r", "--name-only", "reet-vm-vm-ab12"); files != "a.txt\nnew.txt" {
		t.Fatalf("the branch holds %q", files)
	}
	if refs := runTestGit(t, src, "for-each-ref", "--format=%(refname)", "refs/reet/", "refs/reet-work/", "refs/heads/reet/"); refs != "" {
		t.Fatalf("refs left: %q", refs)
	}
}

// Only a branch that is there is said to be there: a branch that cannot be made for another reason says only that.
func TestLandSaysABranchIsThereOnlyWhenItIs(t *testing.T) {
	needGit(t)
	src := newWorkRepo(t)
	out, _ := giveBack(t, src, func(work string) { writeFile(t, filepath.Join(work, "new.txt"), "new\n") })
	runTestGit(t, src, "branch", "reet")              // blocks reet/vm-vm-ab12
	runTestGit(t, src, "branch", "reet-vm-vm-ab12/x") // and blocks reet-vm-vm-ab12
	_, err := Land(context.Background(), out, src, "vm-ab12")
	if want := "The work in reet microVM vm-ab12 could not be brought back to " + src + "."; err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}
	runTestGit(t, src, "branch", "-D", "reet-vm-vm-ab12/x")
	runTestGit(t, src, "branch", "reet-vm-vm-ab12")
	_, err = Land(context.Background(), out, src, "vm-ab12")
	if err == nil || !strings.Contains(err.Error(), "already has a branch reet-vm-vm-ab12,") {
		t.Fatalf("err = %v", err)
	}
}

// A file whose name is only a space is still a changed file.
func TestGiveWorkKeepsANameThatIsASpace(t *testing.T) {
	needGit(t)
	out, _ := giveBack(t, newWorkRepo(t), func(work string) { writeFile(t, filepath.Join(work, " "), "space\n") })
	var work givenWork
	if err := json.Unmarshal(readOut(t, out)[0].data, &work); err != nil {
		t.Fatal(err)
	}
	if work.Files != 1 || len(work.Names) != 1 || work.Names[0] != " " {
		t.Fatalf("work.json = %+v", work)
	}
}

// A lock the agent left on the index, or a branch with no commit yet, does not stop the work coming back.
func TestGiveWorkGivesPastAStaleIndexLockAndAnUnbornHead(t *testing.T) {
	needGit(t)
	for what, change := range map[string]func(t *testing.T, work string){
		"a stale index lock": func(t *testing.T, work string) {
			writeFile(t, filepath.Join(work, ".git", "index.lock"), "")
		},
		"an unborn HEAD": func(t *testing.T, work string) {
			runTestGit(t, work, "checkout", "-q", "--orphan", "fresh")
		},
	} {
		src := newWorkRepo(t)
		out, _ := giveBack(t, src, func(work string) {
			writeFile(t, filepath.Join(work, "new.txt"), "new\n")
			change(t, work)
		})
		landed, err := Land(context.Background(), out, src, "vm-ab12")
		if err != nil || landed.Files != 1 {
			t.Fatalf("%s: landed %+v, %v", what, landed, err)
		}
		if files := runTestGit(t, src, "ls-tree", "-r", "--name-only", "reet/vm-vm-ab12"); files != "a.txt\nnew.txt" {
			t.Fatalf("%s: the branch holds %q", what, files)
		}
	}
}

func TestLandRefusesAnExistingBranchOrPatch(t *testing.T) {
	needGit(t)
	src := newWorkRepo(t)
	runTestGit(t, src, "branch", "reet/vm-vm-ab12")
	old := runTestGit(t, src, "rev-parse", "reet/vm-vm-ab12")
	out, _ := giveBack(t, src, func(work string) { writeFile(t, filepath.Join(work, "new.txt"), "new\n") })
	if _, err := Land(context.Background(), out, src, "vm-ab12"); err == nil {
		t.Fatal("work landed over a branch")
	}
	if now := runTestGit(t, src, "rev-parse", "reet/vm-vm-ab12"); now != old {
		t.Fatalf("the branch moved to %s", now)
	}

	plain := filepath.Join(t.TempDir(), "notes")
	writeFile(t, filepath.Join(plain, "a.txt"), "a\n")
	patch := plain + ".reet-vm-vm-ab12.patch"
	writeFile(t, patch, "mine\n")
	out, _ = giveBack(t, plain, func(work string) { writeFile(t, filepath.Join(work, "new.txt"), "new\n") })
	if _, err := Land(context.Background(), out, plain, "vm-ab12"); err == nil {
		t.Fatal("work landed over a patch")
	}
	if got, _ := os.ReadFile(patch); string(got) != "mine\n" {
		t.Fatalf("the patch is now %q", got)
	}
}

// Review Focus 1: a guest killed or stuck while it gave its work back. The disk keeps its length, so what the guest
// did not write reads as zeros, never as the end of the file.
func TestLandRefusesWorkThatIsCutShort(t *testing.T) {
	needGit(t)
	for _, repo := range []bool{true, false} {
		src := filepath.Join(t.TempDir(), "notes")
		writeFile(t, filepath.Join(src, "a.txt"), "a\n")
		if repo {
			src = newWorkRepo(t)
		}
		before := snapshot(t, src)
		out, _ := giveBack(t, src, func(work string) {
			noise := make([]byte, 32<<10)
			for i := range noise {
				noise[i] = byte(i * 7919 >> 3)
			}
			writeFile(t, filepath.Join(work, "big.bin"), string(noise))
		})
		whole, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		cut := append(append([]byte{}, whole[:len(whole)/2]...), make([]byte, len(whole)-len(whole)/2)...)
		for what, data := range map[string][]byte{"zeros": make([]byte, len(whole)), "a tar cut in half": cut} {
			if err := os.WriteFile(out, data, 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := Land(context.Background(), out, src, "vm-ab12")
			if err == nil || !strings.Contains(err.Error(), "the work could not be read") || !strings.Contains(err.Error(), "Machines") {
				t.Errorf("repo %v, %s: err = %v", repo, what, err)
			}
			noWorkLanded(t, src, out)
		}
		if after := snapshot(t, src); after != before {
			t.Fatalf("repo %v: the folder changed:\n%s", repo, after)
		}
	}
}

// A give that fails part way leaves nothing for the host to read, not the tar an earlier give wrote.
func TestAFailedGiveLeavesNothingToRead(t *testing.T) {
	needGit(t)
	src := newWorkRepo(t)
	out, state := giveBack(t, src, func(work string) { writeFile(t, filepath.Join(work, "new.txt"), "new\n") })
	s := readWorkState(t, state)
	s.Base = strings.Repeat("1", len(s.Base))
	data, _ := json.Marshal(s)
	if err := os.WriteFile(state, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := GiveWork(state, out, os.Getuid(), os.Getgid()); err == nil {
		t.Fatal("a give from a base the guest does not have succeeded")
	}
	if _, err := Land(context.Background(), out, src, "vm-ab12"); err == nil || !strings.Contains(err.Error(), "the work could not be read") {
		t.Fatalf("err = %v", err)
	}
	noWorkLanded(t, src, out)
}

// sparseTar is a tar of work.json then a GNU PAX 1.0 sparse work.patch a few blocks long that expands to 1 MiB, built
// by hand as archive/tar cannot write one. work.json gives the expanded size and sum, so a Land that took the entry
// would land it whole: a regression shows as a patch, and copies only 1 MiB.
func sparseTar(t *testing.T, path string) {
	t.Helper()
	header := func(name string, size int64, flag byte) []byte {
		b := make([]byte, 512)
		copy(b, name)
		copy(b[100:], "0000644\x00")
		copy(b[108:], "0000000\x00")
		copy(b[116:], "0000000\x00")
		copy(b[124:], fmt.Sprintf("%011o\x00", size))
		copy(b[136:], "00000000000\x00")
		b[156] = flag
		copy(b[257:], "ustar\x0000")
		copy(b[148:], "        ")
		var sum int64
		for _, c := range b {
			sum += int64(c)
		}
		copy(b[148:], fmt.Sprintf("%06o\x00 ", sum))
		return b
	}
	pad := func(b []byte) []byte { return append(b, make([]byte, (512-len(b)%512)%512)...) }
	record := func(k, v string) string {
		s := " " + k + "=" + v + "\n"
		n := len(s) + 1
		for len(strconv.Itoa(n))+len(s) != n {
			n++
		}
		return strconv.Itoa(n) + s
	}
	const realSize = 1 << 20
	manifest := workJSON(1, []string{"x"}, append(make([]byte, realSize-1), 'x'))
	var b bytes.Buffer
	b.Write(header("work.json", int64(len(manifest)), '0'))
	b.Write(pad(manifest))
	pax := record("GNU.sparse.major", "1") + record("GNU.sparse.minor", "0") + record("GNU.sparse.name", "work.patch") +
		record("GNU.sparse.realsize", strconv.Itoa(realSize))
	b.Write(header("pax", int64(len(pax)), 'x'))
	b.Write(pad([]byte(pax)))
	data := append(pad([]byte(fmt.Sprintf("1\n%d\n1\n", realSize-1))), pad([]byte("x"))...)
	b.Write(header("GNUSparseFile.0/work.patch", int64(len(data)), '0'))
	b.Write(data)
	b.Write(make([]byte, 1024))
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A sparse entry could expand far past what the disk holds; it is refused before anything is copied.
func TestLandRefusesASparseEntry(t *testing.T) {
	needGit(t)
	src := filepath.Join(t.TempDir(), "notes")
	writeFile(t, filepath.Join(src, "a.txt"), "a\n")
	out, _ := giveBack(t, src, func(work string) { writeFile(t, filepath.Join(work, "new.txt"), "new\n") })
	sparseTar(t, out)
	if _, err := Land(context.Background(), out, src, "vm-ab12"); err == nil || !strings.Contains(err.Error(), "the work could not be read") {
		t.Fatalf("err = %v", err)
	}
	noWorkLanded(t, src, out)
}

// The host packed the folder, so it knows whether a branch or a patch comes back; a guest that gives the other is
// refused.
func TestLandTakesOnlyWhatItsFolderGives(t *testing.T) {
	needGit(t)
	src := newWorkRepo(t)
	out, _ := giveBack(t, src, func(work string) { writeFile(t, filepath.Join(work, "new.txt"), "new\n") })
	entries := readOut(t, out)
	writeOut(t, out, entries[0], outEntry{"work.patch", entries[1].data})
	if _, err := Land(context.Background(), out, src, "vm-ab12"); err == nil || !strings.Contains(err.Error(), "the work could not be read") {
		t.Fatalf("err = %v", err)
	}
	noWorkLanded(t, src, out)
}

// A merge left half done, and a HEAD reset behind where the work began, still give the work back as it stands.
func TestGiveWorkGivesAHalfDoneMergeAndWorkBehindItsBase(t *testing.T) {
	needGit(t)
	src := newWorkRepo(t)
	out, _ := giveBack(t, src, func(work string) {
		runTestGit(t, work, "switch", "-q", "-c", "other")
		writeFile(t, filepath.Join(work, "a.txt"), "other\n")
		runTestGit(t, work, "commit", "-q", "-am", "other")
		runTestGit(t, work, "switch", "-q", "-")
		writeFile(t, filepath.Join(work, "a.txt"), "mine\n")
		runTestGit(t, work, "commit", "-q", "-am", "mine")
		if err := exec.Command("git", "-C", work, "-c", "user.name=T", "-c", "user.email=t@example.invalid", "merge", "-q", "other").Run(); err == nil {
			t.Fatal("the merge did not conflict")
		}
	})
	landed, err := Land(context.Background(), out, src, "vm-ab12")
	if err != nil || landed.Files != 1 {
		t.Fatalf("landed = %+v, %v", landed, err)
	}
	if a := runTestGit(t, src, "show", "reet/vm-vm-ab12:a.txt"); !strings.Contains(a, "<<<<<<<") {
		t.Fatalf("a.txt on the branch is %q, not as the merge left it", a)
	}

	src = newWorkRepo(t)
	writeFile(t, filepath.Join(src, "b.txt"), "b\n")
	runTestGit(t, src, "add", "b.txt")
	runTestGit(t, src, "commit", "-q", "-m", "second")
	base := runTestGit(t, src, "rev-parse", "HEAD")
	out, _ = giveBack(t, src, func(work string) {
		runTestGit(t, work, "reset", "-q", "--hard", "HEAD~1")
		writeFile(t, filepath.Join(work, "new.txt"), "new\n")
	})
	landed, err = Land(context.Background(), out, src, "vm-ab12")
	if err != nil || landed.Files != 2 || strings.Join(landed.Names, " ") != "b.txt new.txt" {
		t.Fatalf("landed = %+v, %v", landed, err)
	}
	if parent := runTestGit(t, src, "rev-parse", "reet/vm-vm-ab12^"); parent != base {
		t.Fatalf("the branch starts from %s, not %s", parent, base)
	}
	if files := runTestGit(t, src, "ls-tree", "-r", "--name-only", "reet/vm-vm-ab12"); files != "a.txt\nnew.txt" {
		t.Fatalf("the branch holds %q", files)
	}
}

// Review Focus 2: the folder moved on while the VM worked.
func TestLandRefusesWhenTheBaseIsGone(t *testing.T) {
	needGit(t)
	src := newWorkRepo(t)
	out, _ := giveBack(t, src, func(work string) { writeFile(t, filepath.Join(work, "new.txt"), "new\n") })
	if err := os.RemoveAll(filepath.Join(src, ".git")); err != nil {
		t.Fatal(err)
	}
	if _, err := Land(context.Background(), out, src, "vm-ab12"); err == nil || !strings.Contains(err.Error(), src) {
		t.Fatalf("a folder that is no longer a repository: err = %v", err)
	}
	noWorkLanded(t, src, out)

	runTestGit(t, src, "init", "-q")
	runTestGit(t, src, "add", "-A")
	runTestGit(t, src, "commit", "-q", "-m", "again")
	before := snapshot(t, src)
	if _, err := Land(context.Background(), out, src, "vm-ab12"); err == nil || !strings.Contains(err.Error(), src) {
		t.Fatalf("a repository without the base: err = %v", err)
	}
	noWorkLanded(t, src, out)
	if after := snapshot(t, src); after != before {
		t.Fatalf("the folder changed:\n%s", after)
	}
}

// Review Focus 3: a hostile guest names another branch, paths outside the folder and control characters.
func TestLandIgnoresWhatTheGuestNames(t *testing.T) {
	needGit(t)
	src := newWorkRepo(t)
	branch := runTestGit(t, src, "symbolic-ref", "--short", "HEAD")
	head := runTestGit(t, src, "rev-parse", "HEAD")
	out, _ := giveBack(t, src, func(work string) { writeFile(t, filepath.Join(work, "new.txt"), "new\n") })

	// The same bundle, after a work.json the guest wrote to mislead.
	bundle := readOut(t, out)[1]
	if bundle.name != "work.bundle" {
		t.Fatalf("the second entry is %s", bundle.name)
	}
	long := "x" + strings.Repeat("€", 133) // 400 bytes of mostly 3-byte runes
	names := []string{"a\nb", "../x", "/etc/passwd", "\n", long}
	for i := 0; i < 25; i++ {
		names = append(names, "f"+strings.Repeat("y", i))
	}
	writeOut(t, out, outEntry{"work.json", workJSON(30, names, bundle.data)}, bundle)

	landed, err := Land(context.Background(), out, src, "vm-ab12")
	if err != nil {
		t.Fatal(err)
	}
	if landed.Branch != "reet/vm-vm-ab12" || landed.Files != 30 || len(landed.Names) != 20 {
		t.Fatalf("landed = %+v", landed)
	}
	if got := strings.Join(landed.Names[:3], "|"); got != "ab|x|etc/passwd" {
		t.Fatalf("the first names came back as %q", got)
	}
	cut := landed.Names[3]
	if !strings.HasPrefix(long, cut) || len(cut) > 300 || len(cut) < 298 || !utf8.ValidString(cut) {
		t.Fatalf("the long name came back as %d bytes: %q", len(cut), cut)
	}
	if now := runTestGit(t, src, "rev-parse", branch); now != head {
		t.Fatalf("%s moved to %s", branch, now)
	}
	if files := runTestGit(t, src, "ls-tree", "-r", "--name-only", "reet/vm-vm-ab12"); files != "a.txt\nnew.txt" {
		t.Fatalf("the branch holds %q", files)
	}
}

func TestGiveWorkWithNoChangesSaysNone(t *testing.T) {
	needGit(t)
	src := newWorkRepo(t)
	out, _ := giveBack(t, src, func(string) {})
	landed, err := Land(context.Background(), out, src, "vm-ab12")
	if err != nil || landed.Files != 0 || landed.Branch != "" || landed.Patch != "" {
		t.Fatalf("landed = %+v, %v", landed, err)
	}
	noWorkLanded(t, src, out)

	// A VM given no folder has no state file, and gives nothing.
	empty := filepath.Join(t.TempDir(), "out.raw")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := GiveWork(filepath.Join(t.TempDir(), "work.json"), empty, os.Getuid(), os.Getgid()); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(empty); info.Size() != 0 {
		t.Fatalf("%d bytes were given", info.Size())
	}
}

// A registered submodule arrives as an empty folder; giving the work back neither deletes it nor carries its contents.
func TestGiveWorkLeavesASubmoduleAsItWas(t *testing.T) {
	needGit(t)
	lib := newWorkRepo(t)
	src := newWorkRepo(t)
	runTestGit(t, src, "submodule", "add", "-q", lib, "sub")
	runTestGit(t, src, "commit", "-q", "-m", "sub")
	out, _ := giveBack(t, src, func(work string) { writeFile(t, filepath.Join(work, "new.txt"), "new\n") })
	landed, err := Land(context.Background(), out, src, "vm-ab12")
	if err != nil {
		t.Fatal(err)
	}
	if landed.Files != 1 || strings.Join(landed.Names, " ") != "new.txt" {
		t.Fatalf("landed = %+v", landed)
	}
	if changed := runTestGit(t, src, "diff", "--name-status", "HEAD", "reet/vm-vm-ab12"); changed != "A\tnew.txt" {
		t.Fatalf("the branch changed %q", changed)
	}
}

// The bundle's objects are checked as they are fetched, whatever the folder's own settings say: git is told on its
// command line, and a git that checks a bundle's objects at all never lands a commit with no author.
func TestLandChecksTheObjectsItFetchesWhateverTheFolderSays(t *testing.T) {
	needGit(t)
	src := newWorkRepo(t)
	runTestGit(t, src, "config", "fetch.fsckObjects", "false")
	head := runTestGit(t, src, "rev-parse", "HEAD")
	guest := filepath.Join(t.TempDir(), "guest")
	runTestGit(t, t.TempDir(), "clone", "-q", src, guest)
	commit := "tree " + runTestGit(t, guest, "rev-parse", "HEAD^{tree}") + "\nparent " + head +
		"\ncommitter Test <test@example.invalid> 0 +0000\n\nno author\n"
	writeFile(t, filepath.Join(guest, "bad"), commit)
	bad := runTestGit(t, guest, "hash-object", "-t", "commit", "--literally", "-w", "bad")
	runTestGit(t, guest, "update-ref", workRef("vm-ab12"), bad)
	bundle := filepath.Join(filepath.Dir(guest), "work.bundle")
	runTestGit(t, guest, "bundle", "create", "-q", bundle, workRef("vm-ab12"), "^"+head)
	body, err := os.ReadFile(bundle)
	if err != nil {
		t.Fatal(err)
	}
	// Only a git that checks a bundle's objects when asked (newer than some) can be held to refusing it.
	probe := filepath.Join(t.TempDir(), "probe")
	runTestGit(t, t.TempDir(), "clone", "-q", src, probe)
	checks := exec.Command("git", "-C", probe, "-c", "fetch.fsckObjects=true", "fetch", "-q", bundle, workRef("vm-ab12")+":refs/probe").Run() != nil

	out, _ := giveBack(t, src, func(string) {})
	writeOut(t, out, outEntry{"work.json", workJSON(1, []string{"a.txt"}, body)}, outEntry{"work.bundle", body})
	// A git in front of the real one writes down what it was asked.
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "asked")
	real, _ := exec.LookPath("git")
	writeFile(t, filepath.Join(bin, "git"), "#!/bin/sh\necho \"$*\" >> "+log+"\nexec "+real+" \"$@\"\n")
	if err := os.Chmod(filepath.Join(bin, "git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	_, err = Land(context.Background(), out, src, "vm-ab12")
	asked, _ := os.ReadFile(log)
	fetched := false
	for _, line := range strings.Split(string(asked), "\n") {
		if strings.Contains(line, " fetch ") {
			fetched = strings.Contains(line, "-c transfer.fsckObjects=true") && strings.Contains(line, "-c fetch.fsckObjects=true")
		}
	}
	if !fetched {
		t.Fatalf("the fetch did not ask for its objects to be checked:\n%s", asked)
	}
	if checks && (err == nil || !strings.Contains(err.Error(), "could not be brought back")) {
		t.Fatalf("landed a commit with no author: %v", err)
	}
	if checks {
		noWorkLanded(t, src, out)
	}
}

// tarFile is the content of the entry name in a tar.
func tarFile(t *testing.T, path, name string) string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	tr := tar.NewReader(f)
	for {
		h, err := tr.Next()
		if err != nil {
			t.Fatalf("the tar has no %s: %v", name, err)
		}
		if h.Name == name {
			data, err := io.ReadAll(tr)
			if err != nil {
				t.Fatal(err)
			}
			return string(data)
		}
	}
}

// No key in a repository's git settings reaches the VM: a token in a URL, a header sent with every request, a
// credential helper or a rewrite to a URL with a token in it. The rest of the settings arrive, and the folder's own
// settings are never changed.
func TestPackLeavesTheKeysInGitSettingsBehind(t *testing.T) {
	needGit(t)
	dir := newWorkRepo(t)
	set := func(repo string, kv ...string) {
		for i := 0; i < len(kv); i += 2 {
			runTestGit(t, repo, "config", "--add", kv[i], kv[i+1])
		}
	}
	set(dir,
		"remote.origin.url", "https://someone:example-token@git.example.com/acme/site.git",
		"remote.origin.pushurl", "https://example-token@git.example.com/acme/site.git",
		"remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*",
		"http.extraheader", "Authorization: Bearer example-token",
		"http.https://git.example.com/.extraHeader", "Authorization: Basic example-token",
		"credential.helper", "store",
		"credential.https://git.example.com.username", "someone",
		"url.https://someone:example-token@git.example.com/.insteadOf", "https://git.example.com/",
		"alias.say", "!echo \"a \\\\ quoted\ttab\"",
		"branch.main.description", "two\nlines",
	)
	// A submodule's own repository lives inside .git, with settings of its own.
	sub := newWorkRepo(t)
	runTestGit(t, dir, "submodule", "add", "-q", sub, "lib")
	runTestGit(t, dir, "commit", "-q", "-m", "lib")
	modules := filepath.Join(dir, ".git", "modules", "lib")
	set(modules, "remote.origin.url", "https://someone:example-token@git.example.com/acme/lib.git")
	// An untracked clone inside the folder arrives as files only.
	nested := filepath.Join(dir, "vendor", "tool")
	runTestGit(t, dir, "clone", "-q", sub, nested)
	set(nested, "remote.origin.url", "https://someone:example-token@git.example.com/acme/tool.git")
	own := map[string][]byte{}
	for _, repo := range []string{dir, modules, nested} {
		data, err := os.ReadFile(filepath.Join(repo, "config"))
		if repo != modules {
			data, err = os.ReadFile(filepath.Join(repo, ".git", "config"))
		}
		if err != nil {
			t.Fatal(err)
		}
		own[repo] = data
	}

	out := filepath.Join(t.TempDir(), "in.tar")
	if err := PackFolder(context.Background(), dir, "site", "vm-ab12", out); err != nil {
		t.Fatal(err)
	}
	_, entries := tarEntries(t, out)
	noGitBelow(t, entries)
	for _, name := range []string{"work/.git/config", "work/.git/modules/lib/config"} {
		packed := tarFile(t, out, name)
		if strings.Contains(packed, "example-token") || strings.Contains(packed, "someone") || strings.Contains(strings.ToLower(packed), "extraheader") ||
			strings.Contains(packed, "credential") || strings.Contains(packed, "insteadOf") {
			t.Errorf("%s holds a key:\n%s", name, packed)
		}
		if entries[name].Size != int64(len(packed)) {
			t.Errorf("%s says it holds %d bytes, and holds %d", name, entries[name].Size, len(packed))
		}
	}
	// What is left reads back as it was, but for the token.
	settings := filepath.Join(t.TempDir(), "config")
	writeFile(t, settings, tarFile(t, out, "work/.git/config"))
	for key, want := range map[string]string{
		"remote.origin.url":       "https://git.example.com/acme/site.git",
		"remote.origin.pushurl":   "https://git.example.com/acme/site.git",
		"remote.origin.fetch":     "+refs/heads/*:refs/remotes/origin/*",
		"alias.say":               "!echo \"a \\\\ quoted\ttab\"",
		"branch.main.description": "two\nlines",
		"submodule.lib.url":       sub,
		"core.bare":               "false",
	} {
		if got := runTestGit(t, dir, "config", "--file", settings, "--get-all", key); got != strings.TrimSpace(want) {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	for repo, data := range own {
		path := filepath.Join(repo, ".git", "config")
		if repo == modules {
			path = filepath.Join(repo, "config")
		}
		if now, err := os.ReadFile(path); err != nil || !bytes.Equal(now, data) {
			t.Errorf("the folder's own %s changed: %v", path, err)
		}
	}
	// The VM's repository still works with what arrived.
	root, _ := takeInto(t, out)
	if got := runTestGit(t, filepath.Join(root, "site"), "remote", "get-url", "origin"); got != "https://git.example.com/acme/site.git" {
		t.Fatalf("origin in the VM is %q", got)
	}
}

// Settings that are a link would carry whatever they point to, so a copy of them is refused.
func TestPackRefusesGitSettingsThatAreALink(t *testing.T) {
	needGit(t)
	dir := newWorkRepo(t)
	settings := filepath.Join(dir, ".git", "config")
	if err := os.Rename(settings, filepath.Join(dir, "settings")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../settings", settings); err != nil {
		t.Fatal(err)
	}
	err := PackFolder(context.Background(), dir, "site", "vm-ab12", filepath.Join(t.TempDir(), "in.tar"))
	if err == nil || err.Error() != "site has git settings, .git/config, that are a link, and cannot be copied into a reet microVM. Put the file itself there instead" {
		t.Fatal(err)
	}
}

// A branch called config is a ref, not settings, wherever it sits beside a HEAD: local or remote-tracking, packed or
// loose, and in the reflogs. The copy is made, with those refs as they are.
func TestPackCopiesABranchCalledConfigAsItIs(t *testing.T) {
	needGit(t)
	upstream := newWorkRepo(t)
	runTestGit(t, upstream, "branch", "config")
	dir := filepath.Join(t.TempDir(), "site")
	runTestGit(t, t.TempDir(), "clone", "-q", upstream, dir)
	runTestGit(t, dir, "branch", "config", "origin/config")
	runTestGit(t, dir, "pack-refs", "--all")
	// The fetch writes loose refs and reflogs over the packed ones.
	writeFile(t, filepath.Join(upstream, "b.txt"), "b\n")
	runTestGit(t, upstream, "checkout", "-q", "config")
	runTestGit(t, upstream, "add", "b.txt")
	runTestGit(t, upstream, "commit", "-q", "-m", "on config")
	runTestGit(t, dir, "fetch", "-q")
	runTestGit(t, dir, "update-ref", "-m", "move", "refs/heads/config", "origin/config")
	refs := []string{".git/refs/heads/config", ".git/refs/remotes/origin/config", ".git/logs/refs/heads/config",
		".git/logs/refs/remotes/origin/config", ".git/packed-refs"}
	for _, ref := range refs {
		if _, err := os.Stat(filepath.Join(dir, ref)); err != nil {
			t.Fatalf("the repository has no %s to copy: %v", ref, err)
		}
	}
	out := filepath.Join(t.TempDir(), "in.tar")
	if err := PackFolder(context.Background(), dir, "site", "vm-ab12", out); err != nil {
		t.Fatal(err)
	}
	for _, ref := range refs {
		own, err := os.ReadFile(filepath.Join(dir, ref))
		if err != nil {
			t.Fatal(err)
		}
		if packed := tarFile(t, out, "work/"+ref); packed != string(own) {
			t.Errorf("%s arrived as %q, not %q", ref, packed, own)
		}
	}
}

// Settings that became a FIFO are refused at once rather than waited on.
func TestKeylessSettingsRefusesAFIFO(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(dir, ".git", "config"), 0o600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	done := make(chan error, 1)
	go func() {
		_, err := keylessSettings(context.Background(), root, "site", ".git/config", t.TempDir())
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil || err.Error() != ".git/config changed while it was copied: it is no longer a file" {
			t.Fatalf("a FIFO read as settings: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("reading settings waited on a FIFO")
	}
}

// Settings over 1 MiB are refused before they are read.
func TestPackRefusesGitSettingsOver1MiB(t *testing.T) {
	needGit(t)
	dir := newWorkRepo(t)
	f, err := os.OpenFile(filepath.Join(dir, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteString("# " + strings.Repeat("x", 1<<20) + "\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		t.Fatal(err)
	}
	err = PackFolder(context.Background(), dir, "site", "vm-ab12", filepath.Join(t.TempDir(), "in.tar"))
	if err == nil || err.Error() != "site has git settings, .git/config, over 1 MiB, and cannot be copied into a reet microVM. Make them smaller, then try again" {
		t.Fatal(err)
	}
}

// A git directory whose objects, refs or HEAD is a link still has its settings rewritten: a missed settings file would
// carry its keys into the VM.
func TestPackLeavesTheKeysBehindWhenPartsOfGitAreLinks(t *testing.T) {
	needGit(t)
	for _, part := range []string{"objects", "refs", "HEAD"} {
		t.Run(part, func(t *testing.T) {
			dir := newWorkRepo(t)
			runTestGit(t, dir, "config", "remote.origin.url", "https://someone:example-token@git.example.com/acme/site.git")
			runTestGit(t, dir, "config", "http.extraheader", "Authorization: Bearer example-token")
			own := filepath.Join(dir, ".git", part)
			if part == "HEAD" {
				// The old way of pointing HEAD at its branch.
				branch := runTestGit(t, dir, "symbolic-ref", "HEAD")
				if err := os.Remove(own); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(branch, own); err != nil {
					t.Fatal(err)
				}
			} else {
				elsewhere := filepath.Join(t.TempDir(), part)
				if err := os.Rename(own, elsewhere); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(elsewhere, own); err != nil {
					t.Fatal(err)
				}
			}
			out := filepath.Join(t.TempDir(), "in.tar")
			if err := PackFolder(context.Background(), dir, "site", "vm-ab12", out); err != nil {
				t.Fatal(err)
			}
			if packed := tarFile(t, out, "work/.git/config"); strings.Contains(packed, "example-token") {
				t.Fatalf("the settings arrived with a key:\n%s", packed)
			}
		})
	}
}
