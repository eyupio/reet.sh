package agenthealth

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func TestFilesystemReadingsDeduplicateAndDoNotGuessMissingMount(t *testing.T) {
	home := t.TempDir()
	project := filepath.Join(home, "project")
	if err := os.Mkdir(project, 0700); err != nil {
		t.Fatal(err)
	}
	rows := LocalFilesystems(context.Background(), home, project, []terminalproto.FilesystemTarget{{Path: project, Kind: "projects"}, {Path: filepath.Join(home, "missing"), Kind: "worktrees"}})
	if len(rows) != 1 || !rows[0].Home || !rows[0].Data || !rows[0].Projects || rows[0].Worktrees || rows[0].Path != project || rows[0].Bytes.Available.Value == nil {
		t.Fatalf("filesystems: %+v", rows)
	}
}

func TestFilesystemReadingsAcrossTwoMounts(t *testing.T) {
	if _, err := os.Stat("/dev/shm"); err != nil {
		t.Skip("requires a separate shared memory mount")
	}
	home := t.TempDir()
	rows := LocalFilesystems(context.Background(), home, "", []terminalproto.FilesystemTarget{{Path: "/dev/shm", Kind: "projects"}})
	if len(rows) != 2 || rows[0].ID == rows[1].ID || !rows[0].Home || !rows[1].Projects {
		t.Fatalf("separate mounts: %+v", rows)
	}
}
