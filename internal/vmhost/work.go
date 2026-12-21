package vmhost

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"math"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/terminalproto"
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
// ErrNoRoom is a copy refused because the disk that would hold it has Free bytes, and it and the work that may come
// back need Need.
type ErrNoRoom struct{ Need, Free int64 }

func (e ErrNoRoom) Error() string {
	return fmt.Sprintf("the copy needs %d bytes free, and %d are free", e.Need, e.Free)
}

// FreeBytes is how much room a folder's disk has for an unprivileged user; a var so a test can stand for a full disk.
var FreeBytes = func(dir string) (int64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), nil
}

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
	return gitAs(ctx, nil, nil, dir, env, args...)
}

// gitAs is workGit with attr on git's process (another user), and its output written to w where w is given.
func gitAs(ctx context.Context, attr *syscall.SysProcAttr, w io.Writer, dir string, env []string, args ...string) ([]byte, error) {
	return gitFed(ctx, attr, nil, w, dir, env, args...)
}

// gitFed is gitAs with stdin for git to read.
func gitFed(ctx context.Context, attr *syscall.SysProcAttr, stdin io.Reader, w io.Writer, dir string, env []string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-C", dir}, args...)...)
	cmd.Env = append(gitEnvironment(os.Environ()), env...)
	cmd.SysProcAttr = attr
	cmd.Stdin = stdin
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if w != nil {
		cmd.Stdout = w
	}
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", args[0], err, bytes.TrimSpace(stderr.Bytes()))
	}
	return stdout.Bytes(), nil
}

// syncFile puts a file, or a folder's names, on the disk.
func syncFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}

type packEntry struct {
	rel  string
	info fs.FileInfo
	data []byte // what is packed in place of the file, when not nil
}

// PackFolder writes dir into tarPath: the manifest, then the files under "work/". A repository gives what
// `git ls-files -z --cached --others --exclude-standard` lists that still exists, plus .git whole. A plain folder
// gives everything, and a repository with no commit gives what git lists, without its .git. Links are stored as links
// (Lstat, never followed). It refuses a .git that is a file, anything over MaxCopyBytes (ErrTooLarge carries the
// size), and a copy whose disk has no room for it and for an out.raw filled to the cap (ErrNoRoom), before writing.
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
		if entries, err = listedEntries(ctx, root, dir, ".", env); err != nil {
			return err
		}
		if _, err := workGit(ctx, dir, env, "rev-parse", "--verify", "-q", "HEAD^{commit}"); err == nil {
			m.Repo = true
			if from, err := root.ReadFile(".git/objects/info/alternates"); err == nil && len(bytes.TrimSpace(from)) > 0 {
				return fmt.Errorf("%s borrows part of its history from another repository on this machine, which a reet microVM cannot read. In that folder run git repack -a -d, delete .git/objects/info/alternates, then start again", name)
			}
			gitEntries, err := walkEntries(root, ".git")
			if err != nil {
				return err
			}
			entries = append(entries, gitEntries...)
		}
	}
	// No key in the repository's git settings reaches the VM; the folder's own are never changed.
	for i, e := range entries {
		if !strings.HasPrefix(e.rel, ".git/") || !gitSettings(root, e.rel) || e.info.IsDir() {
			continue
		}
		if !e.info.Mode().IsRegular() {
			return fmt.Errorf("%s has git settings, %s, that are a link, and cannot be copied into a reet microVM. Put the file itself there instead", name, e.rel)
		}
		if entries[i].data, err = keylessSettings(ctx, root, name, e.rel, filepath.Dir(tarPath)); err != nil {
			return err
		}
	}
	var total int64
	for _, e := range entries {
		if e.data != nil {
			total += int64(len(e.data))
		} else if e.info.Mode().IsRegular() {
			total += e.info.Size()
		}
	}
	if total > MaxCopyBytes {
		return ErrTooLarge{Bytes: total}
	}
	// The tar, with a header and padding of at most 1 KiB an entry, and out.raw, which the guest may fill to the cap.
	need := total + int64(len(entries)+2)<<10 + MaxCopyBytes
	if free, err := FreeBytes(filepath.Dir(tarPath)); err != nil {
		return err
	} else if free < need {
		return ErrNoRoom{Need: need, Free: free}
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
			entries = append(entries, packEntry{rel: p, info: info})
		}
		return nil
	})
	return entries, err
}

// listedEntries is what git lists under rel that still exists: files and links, with a deleted file left out. git
// lists an untracked nested repository as one "dir/", which is listed by its own git, so its own .gitignore holds back
// what it ignores; one git cannot read is walked like a plain folder. A registered submodule stays a gitlink: its
// folder arrives empty, as git leaves a submodule that was never checked out, so git sees it unchanged in the guest,
// and edits inside it are not carried.
func listedEntries(ctx context.Context, root *os.Root, dir, rel string, env []string) ([]packEntry, error) {
	out, err := workGit(ctx, filepath.Join(dir, rel), env, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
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
		p = path.Join(rel, p)
		info, err := root.Lstat(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		switch t := info.Mode().Type(); {
		case t == fs.ModeDir && nested:
			var inner []packEntry
			if g, err := root.Lstat(path.Join(p, ".git")); err == nil && g.IsDir() {
				inner, err = listedEntries(ctx, root, dir, p, env)
				if err == nil {
					inner = append([]packEntry{{rel: p, info: info}}, inner...)
				}
			}
			if inner == nil {
				if inner, err = walkEntries(root, p); err != nil {
					return nil, err
				}
			}
			entries = append(entries, inner...)
		case t == 0 || t == fs.ModeDir || t == fs.ModeSymlink:
			entries = append(entries, packEntry{rel: p, info: info})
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
	if e.data != nil {
		h.Size = int64(len(e.data))
	}
	if e.info.IsDir() {
		h.Name += "/"
	}
	if err := tw.WriteHeader(h); err != nil {
		return err
	}
	if !e.info.Mode().IsRegular() {
		return nil
	}
	if e.data != nil {
		_, err := tw.Write(e.data)
		return err
	}
	// O_NONBLOCK: a FIFO swapped in since it was listed opens at once, and is refused below rather than waited on.
	f, err := root.OpenFile(e.rel, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("%s changed while it was copied: it is no longer a file", e.rel)
	}
	// Exactly the size counted against the cap: a file that grew is cut there, one that shrank fails.
	if _, err := io.CopyN(tw, f, h.Size); err != nil {
		return fmt.Errorf("%s changed while it was copied: %w", e.rel, err)
	}
	return nil
}

// gitSettings is whether rel, under .git, is a git directory's own settings: config or config.worktree with a HEAD
// of any kind beside it, as in .git itself, a submodule's repository under .git/modules and a worktree's folder under
// .git/worktrees. Nothing under a git directory's refs or logs counts: a branch may be called config, beside a HEAD.
// It errs towards settings: one missed would carry its keys into the VM, one too many only refuses the copy.
func gitSettings(root *os.Root, rel string) bool {
	dir, base := path.Dir(rel), path.Base(rel)
	if base != "config" && base != "config.worktree" {
		return false
	}
	for d := dir; d != "." && d != "/"; d = path.Dir(d) {
		if b := path.Base(d); (b == "refs" || b == "logs") && regular(root, path.Join(path.Dir(d), "HEAD")) {
			return false
		}
	}
	_, err := root.Lstat(path.Join(dir, "HEAD"))
	return err == nil
}

// regular is whether rel is a plain file.
func regular(root *os.Root, rel string) bool {
	info, err := root.Lstat(rel)
	return err == nil && info.Mode().IsRegular()
}

// maxSettingsBytes caps a git settings file that is rewritten for a copy: real ones are a few KiB.
const maxSettingsBytes = 1 << 20

// userinfo is the user name and password of a URL: scheme://user:token@host.
var userinfo = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://)[^/?#\s]*@`)

// keylessSettings is the git settings file rel rewritten with no key in it, as git reads it (comments and includes
// left out): every URL without its user name and password, and without credential settings, the headers http sends
// (extraHeader) or any setting named after a URL that carries a user name. tmp is a folder for git to read a copy in.
// shortcut: a token a tool keeps under a key of its own (github.token and the like) is copied; drop such keys here if
// one turns up.
func keylessSettings(ctx context.Context, root *os.Root, name, rel, tmp string) ([]byte, error) {
	tooLarge := fmt.Errorf("%s has git settings, %s, over 1 MiB, and cannot be copied into a reet microVM. Make them smaller, then try again", name, rel)
	// O_NONBLOCK: a FIFO swapped in since it was listed opens at once, and is refused below rather than waited on.
	in, err := root.OpenFile(rel, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	if info, err := in.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s changed while it was copied: it is no longer a file", rel)
	} else if info.Size() > maxSettingsBytes {
		return nil, tooLarge
	}
	data, err := io.ReadAll(io.LimitReader(in, maxSettingsBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxSettingsBytes {
		return nil, tooLarge
	}
	f, err := os.CreateTemp(tmp, ".settings-")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return nil, err
	}
	out, err := workGit(ctx, tmp, nil, "config", "--file", f.Name(), "--no-includes", "--list", "-z")
	if err != nil {
		return nil, fmt.Errorf("%s has git settings, %s, that git cannot read, and cannot be copied into a reet microVM. Repair them, then try again", name, rel)
	}
	quote := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\t", `\t`, "\b", `\b`)
	quoteName := strings.NewReplacer(`\`, `\\`, `"`, `\"`) // a section's name has only these two escapes
	var b strings.Builder
	last := ""
	for _, kv := range strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		key, value, hasValue := strings.Cut(kv, "\n")
		section, rest, _ := strings.Cut(key, ".")
		header, setting := "["+section+"]", rest
		if i := strings.LastIndex(rest, "."); i >= 0 {
			header, setting = "["+section+` "`+quoteName.Replace(rest[:i])+`"]`, rest[i+1:]
		}
		if key == "" || section == "credential" || section == "include" || section == "includeif" ||
			section == "http" && setting == "extraheader" || userinfo.MatchString(header) {
			continue
		}
		if header != last {
			b.WriteString(header + "\n")
			last = header
		}
		if hasValue {
			b.WriteString("\t" + setting + " = \"" + quote.Replace(userinfo.ReplaceAllString(value, "$1")) + "\"\n")
		} else {
			b.WriteString("\t" + setting + "\n")
		}
	}
	return []byte(b.String()), nil
}

// workState is what TakeWork leaves at its state path, for give-work: the folder, the commit the work starts from,
// whether the folder arrived without a repository, and the VM's name.
type workState struct {
	Dir, Base string
	Plain     bool
	VM        string
	// Refs are the branches and the stash the folder arrived with, each with its commit.
	Refs map[string]string
	// Inner are the commits its submodules arrived with, and those the folder's own commit names.
	Inner []string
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
	m, err := readWorkManifest(tr)
	if err != nil {
		return err
	}
	final := filepath.Join(root, m.Name)
	if _, err := os.Lstat(final); err == nil {
		return fmt.Errorf("%s already holds something", final)
	}
	if err := mkdirOwned(root, uid, gid); err != nil {
		return err
	}
	// A take killed part way leaves its folder; takes run one at a time, so any found now is stale.
	if stale, err := filepath.Glob(filepath.Join(root, ".take-*")); err == nil {
		for _, p := range stale {
			os.RemoveAll(p)
		}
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
			if args[len(args)-1] == "-q" { // the new repository, before anything is added to it
				// The work comes back as a patch, which has to hold each file and not git LFS's pointer to it.
				if err := errors.Join(r.MkdirAll(".git/info", 0o755), r.WriteFile(".git/info/attributes", []byte("* -filter\n"), 0o644)); err != nil {
					return err
				}
			}
		}
	}
	head, err := workGit(ctx, tmp, env, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return err
	}
	s.Base = strings.TrimSpace(string(head))
	refs, err := workGit(ctx, tmp, env, "for-each-ref", "--format=%(objectname) %(refname)", "refs/heads", "refs/stash")
	if err != nil {
		return err
	}
	s.Refs = refsOf(string(refs))
	// Popping one stash makes the one below it the ref.
	if stashes, err := workGit(ctx, tmp, env, "stash", "list", "--format=%H"); err == nil {
		for i, commit := range strings.Fields(string(stashes)) {
			s.Refs["stash "+strconv.Itoa(i)] = commit
		}
	}
	s.Inner = innerCommits(ctx, tmp, env, s.Base)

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

// refsOf reads git for-each-ref's "commit ref" lines.
func refsOf(listed string) map[string]string {
	refs := map[string]string{}
	for line := range strings.Lines(listed) {
		if commit, ref, ok := strings.Cut(strings.TrimSpace(line), " "); ok {
			refs[ref] = commit
		}
	}
	return refs
}

// innerCommits are the commits a folder's submodules hold on any ref, and those base names for them.
func innerCommits(ctx context.Context, dir string, env []string, base string) []string {
	var commits []string
	if files, err := workGit(ctx, dir, env, "ls-tree", "-r", "-z", base); err == nil {
		for entry := range strings.SplitSeq(string(files), "\x00") {
			if commit, ok := strings.CutPrefix(entry, "160000 commit "); ok {
				commit, _, _ = strings.Cut(commit, "\t")
				commits = append(commits, commit)
			}
		}
	}
	_ = filepath.WalkDir(filepath.Join(dir, ".git", "modules"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		if d.Name() == "objects" || d.Name() == "refs" {
			return fs.SkipDir
		}
		if info, err := os.Lstat(filepath.Join(p, "HEAD")); err == nil && info.Mode().IsRegular() {
			for _, args := range [][]string{{"for-each-ref", "--format=%(objectname)"}, {"rev-parse", "--verify", "-q", "HEAD"}} {
				if out, err := workGit(ctx, dir, append(slices.Clone(env), "GIT_DIR="+p), args...); err == nil {
					commits = append(commits, strings.Fields(string(out))...)
				}
			}
		}
		return nil
	})
	return commits
}

// keepManifest cuts a tar PackFolder wrote to its manifest, which is all that is read of it once the guest has the
// folder. One it cannot read is left as it is.
func keepManifest(tarPath string) {
	f, err := os.OpenFile(tarPath, os.O_RDWR, 0)
	if err != nil {
		return
	}
	defer f.Close()
	tr := tar.NewReader(f)
	h, err := tr.Next()
	if err != nil || h.Name != workManifestName {
		return
	}
	if f.Truncate(512+(h.Size+511)/512*512) == nil {
		info, _ := f.Stat()
		f.Truncate(info.Size() + 1024) // a tar ends with two empty blocks
	}
}

// readWorkManifest reads the manifest that opens a tar PackFolder wrote.
func readWorkManifest(tr *tar.Reader) (WorkManifest, error) {
	h, err := tr.Next()
	if err != nil || h.Name != workManifestName || h.Typeflag != tar.TypeReg || h.Size > 64<<10 {
		return WorkManifest{}, errors.New("what this VM was given does not start with what it holds")
	}
	var m WorkManifest
	if err := json.NewDecoder(tr).Decode(&m); err != nil || !workNameOK(m.Name) || !nameRE.MatchString(m.VM) {
		return WorkManifest{}, errors.New("what this VM was given does not say what it holds")
	}
	return m, nil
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

// givenWork is the first entry of what a guest gives back, work.json: how many files changed and the first of their
// names, then the size and SHA-256 of the work.bundle or work.patch that follows it when Files is not 0. The size and
// sum tell the host whether the body is whole, as the disk it is read from never ends where the guest stopped writing.
type givenWork struct {
	Files  int
	Names  []string
	Size   int64
	SHA256 string
	// Left is what the VM holds and this does not bring: see leftBehind.
	Left []string
}

// GiveWork reads the state file, and in the work's folder, as uid and gid: adds everything, commits what is
// uncommitted ("Work left uncommitted in reet microVM <VM>") onto HEAD, points refs/reet-work/vm-<VM> at the result
// (outside refs/heads, where a copied branch called reet would block reet/vm-<VM>), and writes to dst a tar of
// work.json then work.bundle (git bundle create <Base>..refs/reet-work/vm-<VM>), or for Plain, work.patch (git diff
// --binary <Base> refs/reet-work/vm-<VM>). No changes: work.json with Files 0 and nothing else. No state
// file: nothing. Before anything else it zeroes dst's first block, so a give that fails leaves nothing to read.
func GiveWork(state, dst string, uid, gid int) error {
	data, err := os.ReadFile(state)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // a VM given no folder
	}
	if err != nil {
		return err
	}
	f, err := os.OpenFile(dst, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.WriteAt(make([]byte, 512), 0); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	var s workState
	if err := json.Unmarshal(data, &s); err != nil || !nameRE.MatchString(s.VM) || !filepath.IsAbs(s.Dir) {
		return errors.New("this VM's record of the folder it was given cannot be read")
	}
	// git runs as the folder's owner, so nothing the agent wrote in .git runs as root, and reads no one's own config.
	if uid < 0 || uid > math.MaxUint32 || gid < 0 || gid > math.MaxUint32 {
		return fmt.Errorf("the ids %d:%d are not a user in this guest", uid, gid)
	}
	var attr *syscall.SysProcAttr
	if uid != os.Getuid() || gid != os.Getgid() {
		attr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)}}
	}
	env := []string{"GIT_CEILING_DIRECTORIES=" + filepath.Dir(s.Dir), "GIT_CONFIG_GLOBAL=/dev/null", "XDG_CONFIG_HOME=/dev/null"}
	ctx := context.Background()
	git := func(w io.Writer, args ...string) (string, error) {
		out, err := gitAs(ctx, attr, w, s.Dir, env, args...)
		return strings.TrimSpace(string(out)), err
	}
	commit := func(tree, parent, msg string) (string, error) {
		return git(nil, "-c", "user.name=reet", "-c", "user.email=reet@localhost.invalid", "-c", "commit.gpgsign=false",
			"commit-tree", tree, "-p", parent, "-m", msg)
	}
	// Staged in an index of reet's own, copied from the folder's, so a lock the agent left on the folder's index
	// never stops the give, and the folder's index is never changed.
	folderIndex, err := git(nil, "rev-parse", "--git-path", "index")
	if err != nil {
		return err
	}
	if !filepath.IsAbs(folderIndex) {
		folderIndex = filepath.Join(s.Dir, folderIndex)
	}
	index, err := stagingIndex(folderIndex, uid, gid)
	if err != nil {
		return err
	}
	defer os.RemoveAll(filepath.Dir(index))
	plain := slices.Clone(env)
	env = append(env, "GIT_INDEX_FILE="+index)
	// Plumbing rather than commit and switch, so a merge or a rebase left half done still gives its work back as it
	// stands, conflict markers and all.
	if _, err := git(nil, "add", "-A"); err != nil {
		return err
	}
	tree, err := git(nil, "write-tree")
	if err != nil {
		return err
	}
	tip, err := git(nil, "rev-parse", "--verify", "-q", "HEAD^{commit}")
	if err != nil {
		tip = "" // an unborn HEAD, as after git checkout --orphan: the work goes as it stands, below
	} else if headTree, err := git(nil, "rev-parse", "--verify", "HEAD^{tree}"); err != nil {
		return err
	} else if headTree != tree {
		if tip, err = commit(tree, tip, "Work left uncommitted in reet microVM "+s.VM); err != nil {
			return err
		}
	}
	// Work that no longer descends from Base, as after a reset behind it, goes as one commit on Base of how it stands.
	descends := false
	if tip != "" {
		_, err := git(nil, "merge-base", "--is-ancestor", s.Base, tip)
		descends = err == nil
	}
	if !descends {
		if tip, err = commit(tree, s.Base, "Work in reet microVM "+s.VM+", as it stands"); err != nil {
			return err
		}
	}
	branch := workRef(s.VM)
	if _, err := git(nil, "update-ref", branch, tip); err != nil {
		return err
	}
	// Untrimmed: a name may be only spaces.
	changed, err := gitAs(ctx, attr, nil, s.Dir, env, "diff", "--name-only", "--no-renames", "-z", s.Base, tip)
	if err != nil {
		return err
	}
	names := strings.FieldsFunc(string(changed), func(r rune) bool { return r == 0 })
	work := givenWork{Files: len(names), Names: names[:min(len(names), terminalproto.MaxVMWorkNames)]}
	in := func(dir string, args ...string) (string, error) {
		out, err := gitAs(ctx, attr, nil, dir, plain, args...)
		return strings.TrimSpace(string(out)), err
	}
	if work.Left, err = leftBehind(in, s, tip); err != nil {
		return err
	}
	// What git LFS holds beside the repository: a commit has only each file's name for it.
	root, err := os.OpenRoot(s.Dir)
	if err != nil {
		return err
	}
	defer root.Close()
	var large []string
	if !s.Plain {
		large, err = largeFiles(func(stdin io.Reader, args ...string) ([]byte, error) {
			return gitFed(ctx, attr, stdin, nil, s.Dir, plain, args...)
		}, root, s.Base, tip)
		if err != nil {
			return err
		}
	}

	var body *os.File
	bodyName := "work.bundle"
	if work.Files > 0 {
		if body, err = os.CreateTemp("", "reet-work-"); err != nil {
			return err
		}
		defer os.Remove(body.Name())
		defer body.Close()
		if s.Plain {
			bodyName = "work.patch"
			_, err = git(body, "diff", "--binary", s.Base, tip)
		} else {
			_, err = git(body, "bundle", "create", "-q", "-", s.Base+".."+branch)
		}
		if err != nil {
			return err
		}
		sum := sha256.New()
		if _, err := body.Seek(0, io.SeekStart); err != nil {
			return err
		}
		if work.Size, err = io.Copy(sum, body); err != nil {
			return err
		}
		work.SHA256 = hex.EncodeToString(sum.Sum(nil))
		if _, err := body.Seek(0, io.SeekStart); err != nil {
			return err
		}
	}

	tw := tar.NewWriter(f)
	manifest, _ := json.Marshal(work)
	if err := tw.WriteHeader(&tar.Header{Name: "work.json", Mode: 0o644, Size: int64(len(manifest)), Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	if _, err := tw.Write(manifest); err != nil {
		return err
	}
	if body != nil {
		if err := tw.WriteHeader(&tar.Header{Name: bodyName, Mode: 0o644, Size: work.Size, Typeflag: tar.TypeReg}); err != nil {
			return err
		}
		if _, err := io.CopyN(tw, body, work.Size); err != nil {
			return err
		}
		for _, oid := range large {
			if err := packLarge(tw, root, oid); err != nil {
				return err
			}
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	if err := f.Sync(); err != nil { // the VM powers off as soon as this returns
		return err
	}
	return f.Close()
}

// leftBehind names what a guest's folder holds that tip, the work given back, does not: commits on another branch or
// in the stash, work in a linked worktree, and work in a repository inside this one. What a remote has too is not
// lost with the VM, and neither is what the folder arrived with. git runs in the folder it is given.
func leftBehind(git func(dir string, args ...string) (string, error), s workState, tip string) ([]string, error) {
	if s.Refs == nil {
		return nil, nil // taken before this was recorded
	}
	var left []string
	known := []string{tip, s.Base}
	for _, commit := range s.Refs {
		known = append(known, commit)
	}
	// only is whether a commit is in none of those, nor in a remote.
	only := func(dir string, not []string, commits ...string) bool {
		args := append(append([]string{"rev-list", "--ignore-missing", "-n", "1"}, commits...), "--not", "--remotes")
		out, err := git(dir, append(args, not...)...)
		return err != nil || out != ""
	}
	listed, err := git(s.Dir, "for-each-ref", "--format=%(objectname) %(refname)", "refs/heads", "refs/stash")
	if err != nil {
		return nil, err
	}
	refs := refsOf(listed)
	for _, ref := range slices.Sorted(maps.Keys(refs)) {
		if refs[ref] == s.Refs[ref] || !only(s.Dir, known, refs[ref]) {
			continue
		}
		if branch, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
			left = append(left, "the branch "+branch)
		} else {
			left = append(left, "a git stash")
		}
		known = append(known, refs[ref]) // named once, not again for the worktree it is checked out in
	}
	dirty := func(dir string) bool {
		out, err := git(dir, "status", "--porcelain")
		return err != nil || out != ""
	}
	trees, err := git(s.Dir, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	main := true
	for field := range strings.SplitSeq(trees, "\x00") {
		dir, ok := strings.CutPrefix(field, "worktree ")
		if !ok {
			continue
		}
		if main { // the first is the folder itself
			main = false
			continue
		}
		if _, err := os.Lstat(dir); err == nil && (dirty(dir) || only(dir, known, "HEAD")) {
			left = append(left, "the worktree "+dir)
		}
	}
	files, err := git(s.Dir, "ls-tree", "-r", "-z", tip)
	if err != nil {
		return nil, err
	}
	for entry := range strings.SplitSeq(files, "\x00") {
		what, name, _ := strings.Cut(entry, "\t")
		if !strings.HasPrefix(what, "160000 ") {
			continue
		}
		dir := filepath.Join(s.Dir, name)
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil && (dirty(dir) || only(dir, s.Inner, "HEAD", "--branches")) {
			left = append(left, "the repository in "+name)
		}
	}
	return left[:min(len(left), terminalproto.MaxVMWorkNames)], nil
}

// lfsOID is a git LFS pointer's name for the file it stands for: its SHA-256.
var lfsOID = regexp.MustCompile(`(?m)^oid sha256:([0-9a-f]{64})$`)

// lfsObject is where git LFS keeps that file, under a repository.
func lfsObject(oid string) string { return path.Join(".git/lfs/objects", oid[:2], oid[2:4], oid) }

// largeFiles are the git LFS files the commits from base to tip name whose contents are in the guest.
func largeFiles(git func(stdin io.Reader, args ...string) ([]byte, error), root *os.Root, base, tip string) ([]string, error) {
	if _, err := root.Lstat(".git/lfs/objects"); err != nil {
		return nil, nil
	}
	// A pointer is a small file. Every version in the work counts, not only the last: each commit names its own.
	small, err := git(nil, "rev-list", "--objects", "--no-object-names", "--filter=combine:object:type=blob+blob:limit=1024", base+".."+tip)
	if err != nil || len(small) == 0 {
		return nil, err
	}
	held, err := git(bytes.NewReader(small), "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	var oids []string
	for len(held) > 0 {
		header, rest, _ := bytes.Cut(held, []byte("\n"))
		var name, kind string
		var size int
		if _, err := fmt.Sscan(string(header), &name, &kind, &size); err != nil || size < 0 || size >= len(rest) {
			return nil, errors.New("git listed the work's files in a way reet cannot read")
		}
		held = rest[size+1:]
		file := rest[:size]
		if kind != "blob" || !bytes.HasPrefix(file, []byte("version https://git-lfs.github.com/spec/v1\n")) {
			continue
		}
		if m := lfsOID.FindSubmatch(file); m != nil && !slices.Contains(oids, string(m[1])) && regular(root, lfsObject(string(m[1]))) {
			oids = append(oids, string(m[1]))
		}
	}
	return oids, nil
}

// lfsPrefix is where the git LFS files are in what a guest gives back, after its bundle.
const lfsPrefix = "lfs/"

func packLarge(tw *tar.Writer, root *os.Root, oid string) error {
	f, err := root.OpenFile(lfsObject(oid), os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("a git LFS file changed while it was given back")
	}
	if err := tw.WriteHeader(&tar.Header{Name: lfsPrefix + oid, Mode: 0o644, Size: info.Size(), Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	_, err = io.CopyN(tw, f, info.Size())
	return err
}

// landLarge puts the git LFS files that follow a guest's bundle where the folder's own git LFS looks for them. Each is
// taken only when it is what its name says.
func landLarge(ctx context.Context, tr *tar.Reader, dir string, limit int64) error {
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		oid := strings.TrimPrefix(h.Name, lfsPrefix)
		if len(oid) != 64 || !lfsOID.MatchString("oid sha256:"+oid) || !plainEntry(h, lfsPrefix+oid, limit) {
			return errors.New("not a git LFS file")
		}
		to := filepath.Join(dir, lfsObject(oid))
		if _, err := os.Lstat(to); err == nil {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		tmp, err := os.CreateTemp(filepath.Dir(to), ".reet-")
		if err != nil {
			return err
		}
		sum := sha256.New()
		_, err = io.Copy(io.MultiWriter(tmp, sum), ctxReader{ctx, tr})
		err = errors.Join(err, tmp.Chmod(0o644), tmp.Sync(), tmp.Close())
		if err == nil && hex.EncodeToString(sum.Sum(nil)) != oid {
			err = errors.New("not the file it is named for")
		}
		if err == nil {
			err = os.Rename(tmp.Name(), to)
		}
		// The VM goes next, and with it the only other copy: each folder that may be new is put on the disk too.
		for i, folder := 0, filepath.Dir(to); err == nil && i < 4; i, folder = i+1, filepath.Dir(folder) {
			err = syncFile(folder)
		}
		if err != nil {
			os.Remove(tmp.Name())
			return err
		}
	}
}

// stagingIndex is a copy of the folder's index, at src, in a new folder of its own owned by uid and gid, where git
// running as that user can stage the work. A folder with no index yet gives an index that is not there. The copy is
// made only of a plain file the user owns, so nothing the user could not read is copied for them.
func stagingIndex(src string, uid, gid int) (string, error) {
	dir, err := os.MkdirTemp("", "reet-give-")
	if err != nil {
		return "", err
	}
	index := filepath.Join(dir, "index")
	err = func() error {
		in, err := os.OpenFile(src, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		defer in.Close()
		info, err := in.Stat()
		if err != nil {
			return err
		}
		if st, ok := info.Sys().(*syscall.Stat_t); !ok || !info.Mode().IsRegular() || int(st.Uid) != uid {
			return errors.New("this VM's folder has an index that is not its user's own file")
		}
		out, err := os.OpenFile(index, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, in)
		if cerr := out.Chown(uid, gid); err == nil {
			err = cerr
		}
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		return err
	}()
	if err == nil {
		err = os.Chown(dir, uid, gid) // last, so the user has the folder only once the copy is in it
	}
	if err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	return index, nil
}

// Landed is what Land brought back beside a folder: the branch or the patch it made, and what changed.
type Landed struct {
	Branch, Patch string
	Files         int
	Names         []string
}

// Land reads out (the VM's out.raw) and lands it beside dir: git fetch of the bundle into branch reet/vm-<vm> after git
// bundle verify, refusing an existing branch, or into reet-vm-<vm> where another ref blocks that name (a branch called
// reet does); or <dir>.reet-vm-<vm>.patch opened O_EXCL. Which of the two
// it takes is the host's own word, the manifest it packed into the in.tar beside out. It never touches the
// checked-out branch or the working tree. Names from the guest are cleaned, cut to 300 bytes on a rune boundary, and
// capped at 20 (P6). Errors are sentences for the person.
func Land(ctx context.Context, out, dir, vm string) (Landed, error) {
	if !nameRE.MatchString(vm) {
		return Landed{}, errors.New("The VM's name cannot be used for its work.")
	}
	dir = filepath.Clean(dir)
	unread := fmt.Errorf("Nothing came back from reet microVM %s to %s, as the work could not be read. Start the VM again on Machines to give its work back.", vm, dir)
	packed, err := packedManifest(filepath.Join(filepath.Dir(out), "in.tar"))
	if err != nil || packed.VM != vm {
		return Landed{}, fmt.Errorf("reet microVM %s has no record of the folder it was given, so its work was not brought back to %s.", vm, dir)
	}
	f, err := os.Open(out)
	if err != nil {
		return Landed{}, unread
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Landed{}, unread
	}
	// Nothing past out.raw's end, nor past the cap, is read, whatever a header claims.
	limit := min(MaxCopyBytes, info.Size())
	tr := tar.NewReader(io.LimitReader(f, limit))
	h, err := tr.Next()
	if err != nil || !plainEntry(h, "work.json", 64<<10) {
		return Landed{}, unread
	}
	var work givenWork
	if err := json.NewDecoder(io.LimitReader(tr, 64<<10)).Decode(&work); err != nil {
		return Landed{}, unread
	}
	if left := cleanWorkNames(work.Left); len(left) > 0 {
		return Landed{}, fmt.Errorf("reet microVM %s holds work that would not come back to %s and would be lost: %s. "+
			"Start it again on Machines, and commit it to the branch checked out there or push it.", vm, dir, strings.Join(left, ", "))
	}
	if work.Files <= 0 {
		return Landed{}, nil
	}
	landed := Landed{Files: int(min(int64(work.Files), terminalproto.MaxCounter)), Names: cleanWorkNames(work.Names)}

	want := "work.patch"
	if packed.Repo {
		want = "work.bundle"
	}
	h, err = tr.Next()
	if err != nil || !plainEntry(h, want, limit) || h.Size != work.Size {
		return Landed{}, unread
	}
	// The whole entry is read and its sum checked before anything lands, so work cut short lands nothing.
	tmp, err := os.CreateTemp(filepath.Dir(out), "work-")
	if err != nil {
		return Landed{}, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	sum := sha256.New()
	if _, err := io.CopyN(io.MultiWriter(tmp, sum), ctxReader{ctx, tr}, h.Size); err != nil {
		if ctx.Err() != nil {
			return Landed{}, ctx.Err()
		}
		return Landed{}, unread
	}
	if hex.EncodeToString(sum.Sum(nil)) != work.SHA256 {
		return Landed{}, unread
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return Landed{}, fmt.Errorf("%s is no longer there, so the work in reet microVM %s was not brought back.", dir, vm)
	}

	if !packed.Repo {
		landed.Patch = dir + ".reet-vm-" + vm + ".patch"
		p, err := os.OpenFile(landed.Patch, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			return Landed{}, fmt.Errorf("%s already exists, so the work in reet microVM %s was not brought back. Move it away, then try again.", landed.Patch, vm)
		}
		if err != nil {
			return Landed{}, err
		}
		if _, err = tmp.Seek(0, io.SeekStart); err == nil {
			_, err = io.Copy(p, ctxReader{ctx, tmp})
		}
		err = errors.Join(err, p.Sync(), p.Close()) // the VM goes next, and with it the only other copy
		if err == nil {
			err = syncFile(filepath.Dir(landed.Patch))
		}
		if err != nil {
			os.Remove(landed.Patch)
			return Landed{}, err
		}
		return landed, nil
	}

	bundle, err := filepath.Abs(tmp.Name())
	if err != nil {
		return Landed{}, err
	}
	// The ceiling stops git taking a repository above the folder for the folder's own.
	env := []string{"GIT_CEILING_DIRECTORIES=" + filepath.Dir(dir)}
	notRepo := fmt.Errorf("%s is no longer a git repository, so the work in reet microVM %s was not brought back.", dir, vm)
	if info, err := os.Lstat(filepath.Join(dir, ".git")); err != nil || !info.IsDir() {
		return Landed{}, notRepo
	}
	if _, err := workGit(ctx, dir, env, "rev-parse", "--git-dir"); err != nil {
		return Landed{}, notRepo
	}
	landed.Branch = "reet/vm-" + vm
	ref := "refs/heads/" + landed.Branch
	exists := func() error {
		return fmt.Errorf("%s already has a branch %s, so the work in reet microVM %s was not brought back. Rename or delete that branch, then try again.", dir, landed.Branch, vm)
	}
	if _, err := workGit(ctx, dir, env, "rev-parse", "--verify", "-q", ref); err == nil {
		return Landed{}, exists()
	}
	heads, err := workGit(ctx, dir, env, "bundle", "list-heads", bundle)
	if err != nil {
		return Landed{}, unread
	}
	tip := refsOf(string(heads))[workRef(vm)]
	if !hexCommit.MatchString(tip) {
		return Landed{}, unread
	}
	if _, err := workGit(ctx, dir, env, "bundle", "verify", "-q", bundle); err != nil {
		return Landed{}, fmt.Errorf("%s no longer has the commit the work in reet microVM %s started from, so it was not brought back.", dir, vm)
	}
	// git fetch from a bundle checks none of its objects, whatever it is told, so they are checked here as they are
	// added: a guest could make ones that harm whoever checks them out.
	if err := indexBundle(ctx, dir, env, bundle); err != nil {
		if ctx.Err() != nil {
			return Landed{}, ctx.Err()
		}
		return Landed{}, fmt.Errorf("The work in reet microVM %s was not brought back to %s, as git found something wrong in it.", vm, dir)
	}
	if err := landLarge(ctx, tr, dir, limit); err != nil {
		if ctx.Err() != nil {
			return Landed{}, ctx.Err()
		}
		return Landed{}, unread
	}
	// The branch is made only if it still does not exist, so one made meanwhile is never moved.
	failed := fmt.Errorf("The work in reet microVM %s could not be brought back to %s.", vm, dir)
	if kind, err := workGit(ctx, dir, env, "cat-file", "-t", tip); err != nil || strings.TrimSpace(string(kind)) != "commit" {
		return Landed{}, failed
	}
	for _, branch := range []string{landed.Branch, "reet-vm-" + vm} {
		landed.Branch, ref = branch, "refs/heads/"+branch
		if _, err := workGit(ctx, dir, env, "update-ref", ref, tip, ""); err == nil {
			return landed, nil
		}
		if _, err := workGit(ctx, dir, env, "rev-parse", "--verify", "-q", ref); err == nil {
			return Landed{}, exists()
		}
		// Not there, so another ref blocks the name, as a branch called reet blocks reet/vm-<vm>: the next is tried.
	}
	return Landed{}, failed
}

var hexCommit = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

// indexBundle adds the objects of a bundle to the repository in dir, each checked first.
func indexBundle(ctx context.Context, dir string, env []string, bundle string) error {
	f, err := os.Open(bundle)
	if err != nil {
		return err
	}
	defer f.Close()
	// A bundle is its header's lines, an empty line, and a pack.
	r := bufio.NewReader(f)
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return err
		}
		if line == "\n" {
			break
		}
	}
	// The three it lets pass are old tools' harmless slips, found in the history of many public repositories.
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "index-pack", "--stdin", "--fix-thin",
		"--strict=zeroPaddedFilemode=ignore,missingSpaceBeforeDate=ignore,badTimezone=ignore")
	cmd.Env, cmd.Stdin = append(gitEnvironment(os.Environ()), env...), r
	return cmd.Run()
}

// workRef is the ref a guest hands its work over under, in the bundle.
func workRef(vm string) string { return "refs/reet-work/vm-" + vm }

// plainEntry is whether h is a plain file called name of at most max bytes. A sparse entry is refused: the reader
// reports it as a plain file whose size is what it expands to, not what the disk holds. What GiveWork writes never
// needs a PAX record.
func plainEntry(h *tar.Header, name string, max int64) bool {
	return h.Name == name && h.Typeflag == tar.TypeReg && len(h.PAXRecords) == 0 && h.Size >= 0 && h.Size <= max
}

// ctxReader stops a long copy once its context is done.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// packedManifest is the manifest that opens a tar PackFolder wrote.
func packedManifest(tarPath string) (WorkManifest, error) {
	f, err := os.Open(tarPath)
	if err != nil {
		return WorkManifest{}, err
	}
	defer f.Close()
	return readWorkManifest(tar.NewReader(f))
}

// cleanWorkNames makes the guest's file names fit to show: no control characters, valid UTF-8, no way out of the
// folder, at most MaxVMWorkName bytes cut on a rune boundary, and at most MaxVMWorkNames of them.
func cleanWorkNames(names []string) []string {
	var out []string
	for _, name := range names {
		if len(out) == terminalproto.MaxVMWorkNames {
			break
		}
		name = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '\u2028' || r == '\u2029' {
				return -1
			}
			return r
		}, strings.ToValidUTF8(name, ""))
		name = path.Clean("/" + name)[1:]
		if len(name) > terminalproto.MaxVMWorkName {
			name = name[:terminalproto.MaxVMWorkName]
			for !utf8.ValidString(name) {
				name = name[:len(name)-1]
			}
		}
		if name != "" {
			out = append(out, name)
		}
	}
	return out
}
