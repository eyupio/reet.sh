//go:build !linux && !darwin

package scan

import "syscall"

// renameExclSystem: no rename here refuses to replace, so renameNoReplace
// checks first.
func renameExclSystem(src, dest string) error {
	return syscall.ENOSYS
}

func renameRecoveryAt(fd int, src, dest string) error {
	return renameRecoveryBetween(fd, src, fd, dest)
}

func renameRecoveryBetween(from int, src string, to int, dest string) error {
	return syscall.ENOSYS
}
