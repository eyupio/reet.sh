//go:build darwin

package scan

import "golang.org/x/sys/unix"

func renameExclSystem(src, dest string) error {
	return unix.RenamexNp(src, dest, unix.RENAME_EXCL)
}

func renameRecoveryAt(fd int, src, dest string) error {
	return unix.RenameatxNp(fd, src, fd, dest, unix.RENAME_EXCL)
}
