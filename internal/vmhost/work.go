package vmhost

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"unicode"
)

// MaxCopyBytes caps what a folder copied into a VM may hold: 2 GB.
var MaxCopyBytes int64 = 2 << 30 // a var so a test can lower it

// BlockDevices is where the kernel lists a guest's disks, each with the serial its host gave it, before udev links
// them under /dev/disk/by-id. Tests point it elsewhere.
var BlockDevices = "/sys/block"

// GuestDisk is the device of this guest's disk with serial, asked of the kernel, as a unit early in the boot may
// run before udev has made the disk's link.
func GuestDisk(serial string) (string, bool) {
	files, _ := filepath.Glob(filepath.Join(BlockDevices, "*", "serial"))
	for _, f := range files {
		if b, err := os.ReadFile(f); err == nil && strings.TrimSpace(string(b)) == serial {
			return "/dev/" + filepath.Base(filepath.Dir(f)), true
		}
	}
	return "", false
}

// workManifestName is the tar's first entry; the folder's files follow under workPrefix.
const (
	workManifestName = "reet-work.json"
	workPrefix       = "work/"
)

// WorkManifest opens the tar a host packs for a VM: the folder's name in the guest, the VM's name, and whether the
// tar holds a repository with its .git.
type WorkManifest struct {
	Name, VM string
	Repo     bool
}

// ErrTooLarge says a folder holds more than MaxCopyBytes.
type ErrTooLarge struct{ Bytes int64 }

func (e ErrTooLarge) Error() string {
	return fmt.Sprintf("the folder holds %d bytes, more than the %d a reet microVM may be given", e.Bytes, MaxCopyBytes)
}

// workNameOK is terminalproto.VMWorkName's rule: one plain name, not hidden.
func workNameOK(name string) bool {
	return name != "" && len(name) <= 100 && name[0] != '.' && !strings.ContainsRune(name, '/') &&
		strings.IndexFunc(name, unicode.IsControl) < 0
}

// gitEnvironment is terminalhost's: only HOME, PATH and LANG reach git, so no GIT_* variable steers it.
func gitEnvironment(environ []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, kv := range environ {
		key, _, ok := strings.Cut(kv, "=")
		if !ok || seen[key] || key != "HOME" && key != "PATH" && key != "LANG" {
			continue
		}
		seen[key] = true
		out = append(out, kv)
	}
	return out
}

// workGit runs git in dir with no hooks and no file system monitor, and gives its output.
func workGit(ctx context.Context, dir string, env []string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-C", dir}, args...)...)
	cmd.Env = append(gitEnvironment(os.Environ()), env...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", args[0], err, bytes.TrimSpace(stderr.Bytes()))
	}
	return out, nil
}

type packEntry struct {
	rel  string
	info fs.FileInfo
}

// PackFolder writes dir into tarPath: the manifest, then the files under "work/". A repository gives what
// `git ls-files -z --cached --others --exclude-standard` lists that still exists, plus .git whole. A plain folder
// gives everything, and a repository with no commit gives what git lists, without its .git. Links are stored as links
// (Lstat, never followed). It refuses a .git that is a file, and anything over MaxCopyBytes, before writing
// (ErrTooLarge carries the size).
func PackFolder(ctx context.Context, dir, name, vm, tarPath string) (err error) {
	if !workNameOK(name) || !nameRE.MatchString(vm) {
		return errors.New("the folder or VM name cannot be used in a reet microVM")
	}
	if dir, err = filepath.Abs(dir); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	// The ceiling stops git taking a repository above the folder for the folder's own.
	env := []string{"GIT_CEILING_DIRECTORIES=" + filepath.Dir(dir)}
	m := WorkManifest{Name: name, VM: vm}
	var entries []packEntry
	switch gitInfo, err := root.Lstat(".git"); {
	case errors.Is(err, fs.ErrNotExist):
		if entries, err = walkEntries(root, "."); err != nil {
			return err
		}
	case err != nil:
		return err
	case gitInfo.Mode().Type() == fs.ModeSymlink:
		return fmt.Errorf("%s has a .git that is a link, and cannot be copied into a reet microVM. Copy the repository it points to instead", name)
	case !gitInfo.IsDir():
		return fmt.Errorf("%s is a git worktree or submodule (its .git is a file), and cannot be copied into a reet microVM. Copy the repository it belongs to instead", name)
	default:
		if _, err := workGit(ctx, dir, env, "rev-parse", "--git-dir"); err != nil {
			return fmt.Errorf("%s has a .git folder that git cannot read as a repository, and cannot be copied into a reet microVM. Repair it, or remove it to copy the folder as it is", name)
		}
		if entries, err = listedEntries(ctx, root, dir, env); err != nil {
			return err
		}
		if _, err := workGit(ctx, dir, env, "rev-parse", "--verify", "-q", "HEAD^{commit}"); err == nil {
			m.Repo = true
			gitEntries, err := walkEntries(root, ".git")
			if err != nil {
				return err
			}
			entries = append(entries, gitEntries...)
		}
	}
	var total int64
	for _, e := range entries {
		if e.info.Mode().IsRegular() {
			total += e.info.Size()
		}
	}
	if total > MaxCopyBytes {
		return ErrTooLarge{Bytes: total}
	}

	f, err := os.OpenFile(tarPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(tarPath)
		}
	}()
	tw := tar.NewWriter(f)
	manifest, _ := json.Marshal(m)
	if err := tw.WriteHeader(&tar.Header{Name: workManifestName, Mode: 0o644, Size: int64(len(manifest)), Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	if _, err := tw.Write(manifest); err != nil {
		return err
	}
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := packOne(tw, root, e); err != nil {
			return err
		}
	}
	return tw.Close()
}

// walkEntries lists start and everything under it, without following links. A .git below start is left out, so a
// nested repository arrives as ordinary files: in the guest, git would otherwise record it as a gitlink and lose
// what changed inside it, or refuse it outright when it has no commit.
func walkEntries(root *os.Root, start string) ([]packEntry, error) {
	var entries []packEntry
	err := fs.WalkDir(root.FS(), start, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == "." {
			return err
		}
		if d.Name() == ".git" && p != start {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if t := info.Mode().Type(); t == 0 || t == fs.ModeDir || t == fs.ModeSymlink {
			entries = append(entries, packEntry{p, info})
		}
		return nil
	})
	return entries, err
}

// listedEntries is what git lists that still exists: files and links, with a deleted file left out. git lists an
// untracked nested repository as one "dir/", which is walked like a plain folder. A registered submodule stays a
// gitlink: its folder arrives empty, as git leaves a submodule that was never checked out, so git sees it unchanged
// in the guest, and edits inside it are not carried.
func listedEntries(ctx context.Context, root *os.Root, dir string, env []string) ([]packEntry, error) {
	out, err := workGit(ctx, dir, env, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	var entries []packEntry
	seen := map[string]bool{}
	for _, p := range strings.Split(string(out), "\x00") {
		p, nested := strings.CutSuffix(p, "/")
		if p == "" || seen[p] || !filepath.IsLocal(p) {
			continue
		}
		seen[p] = true
		info, err := root.Lstat(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		switch t := info.Mode().Type(); {
		case t == fs.ModeDir && nested:
			walked, err := walkEntries(root, p)
			if err != nil {
				return nil, err
			}
			entries = append(entries, walked...)
		case t == 0 || t == fs.ModeDir || t == fs.ModeSymlink:
			entries = append(entries, packEntry{p, info})
		}
	}
	return entries, nil
}

func packOne(tw *tar.Writer, root *os.Root, e packEntry) error {
	link := ""
	if e.info.Mode().Type() == fs.ModeSymlink {
		var err error
		if link, err = root.Readlink(e.rel); err != nil {
			return err
		}
	}
	h, err := tar.FileInfoHeader(e.info, link)
	if err != nil {
		return err
	}
	h.Name, h.Uid, h.Gid, h.Uname, h.Gname = workPrefix+e.rel, 0, 0, "", ""
	if e.info.IsDir() {
		h.Name += "/"
	}
	if err := tw.WriteHeader(h); err != nil {
		return err
	}
	if !e.info.Mode().IsRegular() {
		return nil
	}
	f, err := root.Open(e.rel)
	if err != nil {
		return err
	}
	defer f.Close()
	// Exactly the size counted against the cap: a file that grew is cut there, one that shrank fails.
	if _, err := io.CopyN(tw, f, h.Size); err != nil {
		return fmt.Errorf("%s changed while it was copied: %w", e.rel, err)
	}
	return nil
}

// workState is what TakeWork leaves at its state path, for give-work: the folder, the commit the work starts from,
// whether the folder arrived without a repository, and the VM's name.
type workState struct {
	Dir, Base string
	Plain     bool
	VM        string
}

// TakeWork unpacks tarPath (or the device) into root/<manifest.Name>, owned by uid and gid, once: a marker
// /var/lib/reet/work.json {Dir, Base, Plain, VM} says it was done. A plain folder, or a repository with no
// commit, becomes a repository with one commit "What arrived from NAME", and Plain is true.
func TakeWork(src, root, state string, uid, gid int) (err error) {
	if _, err := os.Lstat(state); err == nil {
		return nil
	}
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	tr := tar.NewReader(f)
	h, err := tr.Next()
	if err != nil || h.Name != workManifestName || h.Typeflag != tar.TypeReg || h.Size > 64<<10 {
		return errors.New("what this VM was given does not start with what it holds")
	}
	var m WorkManifest
	if err := json.NewDecoder(tr).Decode(&m); err != nil || !workNameOK(m.Name) || !nameRE.MatchString(m.VM) {
		return errors.New("what this VM was given does not say what it holds")
	}
	final := filepath.Join(root, m.Name)
	if _, err := os.Lstat(final); err == nil {
		return fmt.Errorf("%s already holds something", final)
	}
	if err := mkdirOwned(root, uid, gid); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(root, ".take-")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.RemoveAll(tmp)
		}
	}()
	r, err := os.OpenRoot(tmp)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := unpackWork(tr, r); err != nil {
		return err
	}

	ctx := context.Background()
	// The ceiling stops git looking above the copy for a repository that is not its own.
	env := []string{"GIT_CEILING_DIRECTORIES=" + root}
	s := workState{Dir: final, VM: m.VM}
	if !m.Repo {
		s.Plain = true
		for _, args := range [][]string{
			{"-c", "init.defaultBranch=main", "init", "-q"},
			{"add", "-A"},
			{"-c", "user.name=reet", "-c", "user.email=reet@localhost.invalid", "-c", "commit.gpgsign=false",
				"commit", "-q", "--allow-empty", "-m", "What arrived from " + m.Name},
		} {
			if _, err := workGit(ctx, tmp, env, args...); err != nil {
				return err
			}
		}
	}
	head, err := workGit(ctx, tmp, env, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return err
	}
	s.Base = strings.TrimSpace(string(head))

	if err := fs.WalkDir(r.FS(), ".", func(p string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return r.Lchown(p, uid, gid)
	}); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		return err
	}
	if err := os.Rename(tmp, final); err != nil {
		return err
	}
	data, _ := json.Marshal(s)
	if err := os.MkdirAll(filepath.Dir(state), 0o755); err != nil {
		return err
	}
	next := state + ".new"
	if err := os.WriteFile(next, data, 0o644); err != nil {
		return err
	}
	return os.Rename(next, state)
}

// unpackWork writes every entry under work/ into r. The root refuses whatever would leave it, a link written
// earlier included; an absolute path, "..", another type of entry, or more than MaxCopyBytes is refused here.
func unpackWork(tr *tar.Reader, r *os.Root) error {
	var total int64
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("what this VM was given could not be read: %w", err)
		}
		rel, ok := strings.CutPrefix(h.Name, workPrefix)
		rel = strings.TrimSuffix(rel, "/")
		if !ok || !filepath.IsLocal(rel) {
			return fmt.Errorf("what this VM was given names %q, outside its folder", h.Name)
		}
		if h.Typeflag != tar.TypeDir {
			if err := r.MkdirAll(path.Dir(rel), 0o755); err != nil {
				return err
			}
		}
		switch h.Typeflag {
		case tar.TypeDir:
			err = r.MkdirAll(rel, 0o755)
		case tar.TypeSymlink:
			err = r.Symlink(h.Linkname, rel)
		case tar.TypeReg:
			if total += h.Size; total > MaxCopyBytes {
				return ErrTooLarge{Bytes: total}
			}
			mode := os.FileMode(0o644)
			if h.Mode&0o111 != 0 {
				mode = 0o755
			}
			var f *os.File
			// O_EXCL: never write through a link, nor over an entry written earlier.
			if f, err = r.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode); err == nil {
				_, err = io.Copy(f, tr)
				if cerr := f.Close(); err == nil {
					err = cerr
				}
			}
		default:
			return fmt.Errorf("what this VM was given holds %q, which is not a file, a folder or a link", h.Name)
		}
		if err != nil {
			return err
		}
	}
}

// mkdirOwned makes dir and any missing parent, each owned by uid and gid, so a folder made in a home is its user's.
func mkdirOwned(dir string, uid, gid int) error {
	if _, err := os.Lstat(dir); err == nil {
		return nil
	}
	if err := mkdirOwned(filepath.Dir(dir), uid, gid); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	return os.Lchown(dir, uid, gid)
}
