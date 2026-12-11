package terminalproto

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const FilesystemFeature = "filesystem-health-v1"
const MaxFilesystems = 12

// FilesystemTarget names a directory already known to this controller for this
// machine. It is not a remotely callable path probe.
type FilesystemTarget struct {
	Path string `json:"path"`
	Kind string `json:"kind"`
}

func validFilesystemPath(value string) bool {
	return value != "" && len(value) <= 1024 && utf8.ValidString(value) && strings.IndexFunc(value, unicode.IsControl) < 0
}

func (t FilesystemTarget) Valid() bool {
	return (t.Kind == "projects" || t.Kind == "worktrees") && validFilesystemPath(t.Path)
}

// FilesystemReading is one readable filesystem in the connector's namespace.
// Keys are opaque and comparable only on the same machine.
type FilesystemReading struct {
	ID        string           `json:"id"`
	Path      string           `json:"path,omitempty"`
	Home      bool             `json:"home,omitempty"`
	Data      bool             `json:"data,omitempty"`
	Projects  bool             `json:"projects,omitempty"`
	Worktrees bool             `json:"worktrees,omitempty"`
	Bytes     CapacityReading  `json:"bytes"`
	Inodes    *CapacityReading `json:"inodes,omitempty"`
}

func (f FilesystemReading) valid() bool {
	return ValidID(f.ID) && (f.Path == "" || validFilesystemPath(f.Path)) &&
		(f.Home || f.Data || f.Projects || f.Worktrees) && f.Bytes.valid() &&
		(f.Inodes == nil || f.Inodes.valid())
}

func validFilesystemTargets(targets []FilesystemTarget) bool {
	if len(targets) > MaxFilesystems {
		return false
	}
	for _, target := range targets {
		if !target.Valid() {
			return false
		}
	}
	return true
}
