package vmhost

import (
	"archive/tar"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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
		"an absolute path":           hostileTar(t, plain, reg("/tmp/x")),
		"a path outside work":        hostileTar(t, plain, reg("other/x")),
		"dot dot":                    hostileTar(t, plain, reg("work/../../x")),
		"a file through a link":      hostileTar(t, plain, link("work/out", outside), reg("work/out/x")),
		"a file over a link":         hostileTar(t, plain, link("work/out", filepath.Join(outside, "x")), reg("work/out")),
		"a hard link":                hostileTar(t, plain, &tar.Header{Name: "work/h", Linkname: "/etc/passwd", Typeflag: tar.TypeLink}),
		"a manifest name with a /":   hostileTar(t, WorkManifest{Name: "../site", VM: "vm-ab12"}, reg("work/x")),
		"a manifest with no VM name": hostileTar(t, WorkManifest{Name: "site", VM: "x/y"}, reg("work/x")),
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
	for _, want := range []string{"work/clone/n.txt", "work/bare/m.txt", "work/sub/"} {
		if entries[want] == nil {
			t.Errorf("the tar has no %s", want)
		}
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
	if staged := runTestGit(t, work, "diff", "--cached", "--name-status"); staged != "A\tbare/m.txt\nA\tclone/n.txt" {
		t.Fatalf("staged %q", staged)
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
