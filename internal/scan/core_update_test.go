//go:build linux || darwin

package scan

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"

	"github.com/eyupio/reet.sh/internal/skillbackup"
	"github.com/eyupio/reet.sh/internal/store"
)

func TestCoreUpdatePreservesLateLocalChanges(t *testing.T) {
	const name = "fixture"
	for _, scenario := range []string{"edit during review", "occupied during placement", "local lock during placement"} {
		t.Run(scenario, func(t *testing.T) {
			path, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			shared, err := os.OpenRoot(path)
			if err != nil {
				t.Fatal(err)
			}
			defer shared.Close()
			old, oldFiles := skillBundle(t, name, "Original")
			next, newFiles := skillBundle(t, name, "Next")
			live := filepath.Join(path, name)
			placeFiles(t, live, oldFiles)
			grant := &store.CoreAddGrant{ID: rand.Text(), FromDigest: old.Digest, Copy: skillbackup.Copy{
				Version: 1, Name: name, Revision: next.Revision, SavedAt: 1, Digest: next.Digest, Files: newFiles,
			}}
			approved := func() bool {
				if scenario == "edit during review" {
					if err := os.WriteFile(filepath.Join(live, "SKILL.md"), []byte("keep the edit"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				return true
			}
			stillOwned := func() bool {
				if scenario == "occupied during placement" {
					if err := os.WriteFile(live, []byte("other writer"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				return scenario != "local lock during placement"
			}
			want := map[string]string{"edit during review": "local-changed", "occupied during placement": "check-backup", "local lock during placement": "blocked"}[scenario]
			if got := placeCoreUpdate(path, shared, grant, approved, stillOwned); got != want {
				t.Fatalf("state = %q, want %q", got, want)
			}
			switch scenario {
			case "edit during review":
				if b, err := os.ReadFile(filepath.Join(live, "SKILL.md")); err != nil || string(b) != "keep the edit" {
					t.Fatalf("late edit lost: %q / %v", b, err)
				}
			case "occupied during placement":
				if b, err := os.ReadFile(live); err != nil || string(b) != "other writer" {
					t.Fatalf("occupied path changed: %q / %v", b, err)
				}
				backup := filepath.Join(path, ".reet-core-backups", grant.ID, "previous")
				if digest, err := privateSkillDigest(backup); err != nil || digest != old.Digest {
					t.Fatal("previous files not backed up", err)
				}
			case "local lock during placement":
				if digest, err := privateSkillDigest(live); err != nil || digest != old.Digest {
					t.Fatal("previous files not restored", err)
				}
			}
		})
	}
}
