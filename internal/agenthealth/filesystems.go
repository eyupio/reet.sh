package agenthealth

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/eyupio/reet.sh/internal/terminalproto"
	"github.com/shirou/gopsutil/v4/disk"
)

type filesystemPathsKey struct{}
type filesystemPaths struct {
	data    string
	targets []terminalproto.FilesystemTarget
}

// LocalFilesystems reads only the specified directories, never their contents.
// Unreadable paths do not get replaced with readings from a parent mount.
func LocalFilesystems(ctx context.Context, home, data string, targets []terminalproto.FilesystemTarget) []terminalproto.FilesystemReading {
	type pathKind struct{ path, kind string }
	paths := []pathKind{{home, "home"}, {data, "data"}}
	for _, target := range targets {
		if target.Valid() {
			paths = append(paths, pathKind{target.Path, target.Kind})
		}
	}
	var rows []terminalproto.FilesystemReading
	index := make(map[string]int)
	for _, target := range paths {
		if ctx.Err() != nil {
			break
		}
		if !filepath.IsAbs(target.path) || strings.HasPrefix(filepath.ToSlash(target.path), "//") {
			// Don't open Windows UNC or device paths supplied by the controller.
			continue
		}
		path := filepath.Clean(target.path)
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() {
			continue
		}
		key := filesystemKey(path, info)
		i, known := index[key]
		if !known {
			if len(rows) >= terminalproto.MaxFilesystems {
				continue
			}
			usage, err := disk.UsageWithContext(ctx, path)
			if err != nil || usage == nil || usage.Total == 0 || usage.Total > uint64(terminalproto.MaxCounter) {
				continue
			}
			id := fmt.Sprintf("%x", sha256.Sum256([]byte(key)))[:32]
			row := terminalproto.FilesystemReading{ID: id, Bytes: capacity(usage.Total, usage.Free)}
			if usage.InodesTotal > 0 && usage.InodesTotal <= uint64(terminalproto.MaxCounter) {
				inodes := capacity(usage.InodesTotal, usage.InodesFree)
				row.Inodes = &inodes
			}
			i = len(rows)
			index[key] = i
			rows = append(rows, row)
		}
		row := &rows[i]
		switch target.kind {
		case "home":
			row.Home = true
		case "data":
			row.Data = true
		case "projects":
			row.Projects = true
		case "worktrees":
			row.Worktrees = true
		}
		// Only show an already-known project or worktree path to the owner.
		if (row.Projects || row.Worktrees) && row.Path == "" && len(path) <= 1024 && strings.IndexFunc(path, unicode.IsControl) < 0 {
			row.Path = path
		}
	}
	return rows
}

func LocalFilesystemScope() string { return scope() }
