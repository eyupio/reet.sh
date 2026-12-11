//go:build linux || darwin || freebsd

package agenthealth

import (
	"fmt"
	"os"
	"syscall"
)

func filesystemKey(path string, info os.FileInfo) string {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		return fmt.Sprintf("device:%d", stat.Dev)
	}
	return path
}
