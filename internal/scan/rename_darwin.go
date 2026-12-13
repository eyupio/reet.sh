//go:build darwin

package scan

import "golang.org/x/sys/unix"

func renameExclSystem(src, dest string) error {
	return unix.RenamexNp(src, dest, unix.RENAME_EXCL)
}

func renameRecoveryAt(fd int, src, dest string) error {
	return renameRecoveryBetween(fd, src, fd, dest)
}

func renameRecoveryBetween(from int, src string, to int, dest string) error {
	return unix.RenameatxNp(from, src, to, dest, unix.RENAME_EXCL)
}
