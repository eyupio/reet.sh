//go:build linux || darwin

package scan

import (
	"fmt"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

func recoveryDirectoryIdentity(info os.FileInfo) (string, error) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", fmt.Errorf("could not identify the destination parent")
	}
	return fmt.Sprintf("%d:%d", st.Dev, st.Ino), nil
}

func openRecoveryFile(path string) (*os.File, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(fd), path), nil
}
