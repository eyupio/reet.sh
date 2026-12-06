//go:build unix

package scan

import (
	"io/fs"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// dateTree dates dir and everything in it at at; a link is dated itself, not
// what it leads to.
func dateTree(tb testing.TB, dir string, at time.Time) {
	tb.Helper()
	tv := unix.NsecToTimeval(at.UnixNano())
	err := filepath.WalkDir(dir, func(p string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return unix.Lutimes(p, []unix.Timeval{tv, tv})
	})
	if err != nil {
		tb.Fatal(err)
	}
}
