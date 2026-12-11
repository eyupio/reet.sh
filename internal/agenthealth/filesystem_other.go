//go:build !linux && !darwin && !freebsd && !windows

package agenthealth

import (
	"os"
	"path/filepath"
	"strings"
)

func filesystemKey(path string, _ os.FileInfo) string {
	if volume := filepath.VolumeName(path); volume != "" {
		return strings.ToLower(volume)
	}
	return path
}
