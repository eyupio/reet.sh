//go:build linux

package scan

import "golang.org/x/sys/unix"

func renameExclSystem(src, dest string) error {
	return unix.Renameat2(unix.AT_FDCWD, src, unix.AT_FDCWD, dest, unix.RENAME_NOREPLACE)
}

func renameRecoveryAt(fd int, src, dest string) error {
	return renameRecoveryBetween(fd, src, fd, dest)
}

func renameRecoveryBetween(from int, src string, to int, dest string) error {
	return unix.Renameat2(from, src, to, dest, unix.RENAME_NOREPLACE)
}
