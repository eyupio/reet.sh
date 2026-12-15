package scan

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/eyupio/reet.sh/internal/store"
	"golang.org/x/text/unicode/norm"
)

// placeCoreUpdate sets the real original aside on the same filesystem and checks
// it again before installing anything. If another process occupies the path,
// never replace it, including during rollback. The backup stays recoverable.
func placeCoreUpdate(path string, shared *os.Root, grant *store.CoreAddGrant, approved, stillOwned func() bool) string {
	if !store.ValidCoreReceiptID(grant.ID) {
		return "failed"
	}
	name := grant.Copy.Name
	unchanged := coreFolderUnchanged
	exact := func(want int) bool { return coreNameCount(shared, name, want) }
	if !exact(1) || !unchanged(shared, path, name, grant.FromDigest) {
		return "local-changed"
	}
	container, err := mkdirCoreParent(shared, ".reet-core-backups")
	if err != nil {
		return "failed"
	}
	defer container.Close()
	// Never reuse a path from an interrupted or replayed grant.
	if err := container.Mkdir(grant.ID, 0o700); err != nil {
		return "check-backup"
	}
	backup, err := openCoreParent(container, grant.ID)
	if err != nil {
		return "failed"
	}
	defer backup.Close()
	dir := filepath.Join(path, ".reet-core-backups", grant.ID)
	if err := recoverSkill(grant.Copy, filepath.Join(dir, "next"), "", io.Discard, func() error {
		if !approved() {
			return errCoreAddBlocked
		}
		return nil
	}); err != nil {
		if errors.Is(err, errCoreAddBlocked) {
			return "blocked"
		}
		return "failed"
	}
	from, err := shared.Open(".")
	if err != nil {
		return "failed"
	}
	defer from.Close()
	to, err := backup.Open(".")
	if err != nil {
		return "failed"
	}
	defer to.Close()
	sameDir := func() bool { return pinnedCoreDir(dir, to) }
	move := moveCoreFolder
	if !approved() || !sameDir() {
		return "blocked"
	}
	if !exact(1) || !unchanged(shared, path, name, grant.FromDigest) {
		return "local-changed"
	}
	if err := move(from, name, to, "previous"); err != nil {
		return "failed"
	}
	rollback := func(state string) string {
		if !exact(0) || move(to, "previous", from, name) != nil {
			return "check-backup"
		}
		return state
	}
	if !sameDir() || !unchanged(backup, dir, "previous", grant.FromDigest) {
		return rollback("local-changed")
	}
	if err := to.Sync(); err != nil {
		return rollback("failed")
	}
	if !stillOwned() || !sameDir() || !unchanged(backup, dir, "next", grant.Copy.Digest) {
		return rollback("blocked")
	}
	// No network round-trip in the interval where the live name is vacant.
	if !exact(0) || move(to, "next", from, name) != nil {
		return rollback("occupied")
	}
	if info, err := os.Lstat(filepath.Join(path, name)); err != nil || !info.IsDir() {
		return "check-backup"
	}
	if from.Sync() != nil || to.Sync() != nil {
		return "check-backup"
	}
	return "updated"
}

// coreFolderUnchanged reports whether entry, under the already opened root at
// dir, is still one real folder with exactly the expected content and modes.
func coreFolderUnchanged(root *os.Root, dir, entry, expected string) bool {
	pinned, err := root.Lstat(entry)
	if err != nil || !pinned.IsDir() {
		return false
	}
	digest, err := privateSkillDigest(filepath.Join(dir, entry))
	actual, statErr := os.Lstat(filepath.Join(dir, entry))
	return err == nil && statErr == nil && os.SameFile(pinned, actual) && digest == expected
}

// coreNameCount reports whether the shared folder holds name exactly want
// times, and no other spelling of it.
func coreNameCount(shared *os.Root, name string, want int) bool {
	rows, err := fs.ReadDir(shared.FS(), ".")
	if err != nil {
		return false
	}
	folded := strings.ToLower(norm.NFC.String(name))
	got := 0
	for _, row := range rows {
		if strings.ToLower(norm.NFC.String(row.Name())) == folded {
			if row.Name() != name {
				return false
			}
			got++
		}
	}
	return got == want
}

// pinnedCoreDir reports whether dir is still the real folder f was opened as.
func pinnedCoreDir(dir string, f *os.File) bool {
	if real, err := filepath.EvalSymlinks(dir); err != nil || real != dir {
		return false
	}
	pinned, err := f.Stat()
	current, liveErr := os.Lstat(dir)
	return err == nil && liveErr == nil && os.SameFile(pinned, current)
}

// moveCoreFolder renames without ever replacing what is at the new name.
func moveCoreFolder(src *os.File, old string, dst *os.File, next string) error {
	for {
		err := renameRecoveryBetween(int(src.Fd()), old, int(dst.Fd()), next)
		if !errors.Is(err, syscall.EINTR) {
			return err
		}
	}
}

// placeCoreRestore puts back the folder a confirmed update set aside. The
// current folder is first moved, whole, into a folder of this restore's own;
// neither it nor a competing path is ever replaced, and no file is written.
func placeCoreRestore(path string, shared *os.Root, grant *store.CoreRestoreGrant, approved, stillOwned func() bool) string {
	if !store.ValidCoreReceiptID(grant.ID) || !store.ValidCoreReceiptID(grant.UpdateID) || grant.ID == grant.UpdateID {
		return "failed"
	}
	name := grant.Name
	exact := func(want int) bool { return coreNameCount(shared, name, want) }
	current := func() bool { return exact(1) && coreFolderUnchanged(shared, path, name, grant.FromDigest) }
	if !current() {
		return "local-changed"
	}
	open := func(root *os.Root, entry string) (*os.Root, *os.File, error) {
		dir, err := openCoreParent(root, entry)
		if err != nil {
			return nil, nil, err
		}
		f, err := dir.Open(".")
		if err != nil {
			dir.Close()
		}
		return dir, f, err
	}
	backups := filepath.Join(path, ".reet-core-backups")
	container, err := openCoreParent(shared, ".reet-core-backups")
	if err != nil {
		return "backup-changed"
	}
	defer container.Close()
	source, src, err := open(container, grant.UpdateID)
	if err != nil {
		return "backup-changed"
	}
	defer source.Close()
	defer src.Close()
	sourceDir := filepath.Join(backups, grant.UpdateID)
	kept := func() bool {
		return pinnedCoreDir(sourceDir, src) && coreFolderUnchanged(source, sourceDir, "previous", grant.Digest)
	}
	if !kept() {
		return "backup-changed"
	}
	// Never reuse a path from an interrupted or replayed grant.
	if err := container.Mkdir(grant.ID, 0o700); err != nil {
		return "check-backup"
	}
	backup, to, err := open(container, grant.ID)
	if err != nil {
		return "failed"
	}
	defer backup.Close()
	defer to.Close()
	dir := filepath.Join(backups, grant.ID)
	from, err := shared.Open(".")
	if err != nil {
		return "failed"
	}
	defer from.Close()
	if !approved() || !pinnedCoreDir(dir, to) {
		return "blocked"
	}
	if !current() {
		return "local-changed"
	}
	if !kept() {
		return "backup-changed"
	}
	if err := moveCoreFolder(from, name, to, "previous"); err != nil {
		return "failed"
	}
	rollback := func(state string) string {
		if !exact(0) || moveCoreFolder(to, "previous", from, name) != nil {
			return "check-backup"
		}
		return state
	}
	if !pinnedCoreDir(dir, to) || !coreFolderUnchanged(backup, dir, "previous", grant.FromDigest) {
		return rollback("local-changed")
	}
	if err := to.Sync(); err != nil {
		return rollback("failed")
	}
	if !stillOwned() {
		return rollback("blocked")
	}
	if !kept() {
		return rollback("backup-changed")
	}
	// No network round-trip in the interval where the live name is vacant.
	if !exact(0) || moveCoreFolder(src, "previous", from, name) != nil {
		return rollback("occupied")
	}
	// What was checked a moment ago is what must now be installed; the current copy is kept either way.
	if !exact(1) || !coreFolderUnchanged(shared, path, name, grant.Digest) || from.Sync() != nil || to.Sync() != nil || src.Sync() != nil {
		return "check-backup"
	}
	return "restored"
}
