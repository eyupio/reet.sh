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
	if grant.ID == "" || len(grant.ID) > 64 || strings.Trim(grant.ID, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") != "" {
		return "failed"
	}
	name := grant.Copy.Name
	live := filepath.Join(path, name)
	unchanged := func(root *os.Root, dir, entry, expected string) bool {
		pinned, err := root.Lstat(entry)
		if err != nil || !pinned.IsDir() {
			return false
		}
		digest, err := privateSkillDigest(filepath.Join(dir, entry))
		actual, statErr := os.Lstat(filepath.Join(dir, entry))
		return err == nil && statErr == nil && os.SameFile(pinned, actual) && digest == expected
	}
	exact := func(want int) bool {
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
	sameDir := func() bool {
		if real, err := filepath.EvalSymlinks(dir); err != nil || real != dir {
			return false
		}
		pinned, err := to.Stat()
		current, liveErr := os.Lstat(dir)
		return err == nil && liveErr == nil && os.SameFile(pinned, current)
	}
	move := func(src *os.File, old string, dst *os.File, next string) error {
		for {
			err := renameRecoveryBetween(int(src.Fd()), old, int(dst.Fd()), next)
			if !errors.Is(err, syscall.EINTR) {
				return err
			}
		}
	}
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
	if info, err := os.Lstat(live); err != nil || !info.IsDir() {
		return "check-backup"
	}
	if from.Sync() != nil || to.Sync() != nil {
		return "check-backup"
	}
	return "updated"
}
