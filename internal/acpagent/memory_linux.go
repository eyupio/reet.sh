//go:build linux

package acpagent

import "syscall"

// memoryBacked reports whether path is on a tmpfs.
func memoryBacked(path string) bool {
	var fs syscall.Statfs_t
	return syscall.Statfs(path, &fs) == nil && fs.Type == 0x01021994 // TMPFS_MAGIC
}
