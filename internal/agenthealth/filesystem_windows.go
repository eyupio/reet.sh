package agenthealth

import (
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

func filesystemKey(path string, _ os.FileInfo) string {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return path
	}
	// Drive letters alone would hide a volume mounted inside a directory.
	root := make([]uint16, 32768)
	if err := windows.GetVolumePathName(name, &root[0], uint32(len(root))); err != nil {
		return path
	}
	volume := make([]uint16, 128)
	if err := windows.GetVolumeNameForVolumeMountPoint(&root[0], &volume[0], uint32(len(volume))); err != nil {
		return strings.ToLower(windows.UTF16ToString(root))
	}
	return strings.ToLower(windows.UTF16ToString(volume))
}
