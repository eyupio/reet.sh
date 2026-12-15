//go:build linux || darwin

package scan

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
)

func TestCoreRestorePutsBackOnlyTheVerifiedPreviousFolder(t *testing.T) {
	const name = "fixture"
	for scenario, want := range map[string]string{
		"clean":                       "restored",
		"local edit":                  "local-changed",
		"edit after approval":         "local-changed",
		"tampered backup":             "backup-changed",
		"backup mode changed":         "backup-changed",
		"missing backup":              "backup-changed",
		"backup is a link":            "backup-changed",
		"receipt folder is a link":    "backup-changed",
		"backup edited while placing": "backup-changed",
		"occupied while placing":      "check-backup",
		"local lock while placing":    "blocked",
		"replayed grant":              "check-backup",
		"escaping update id":          "failed",
		"escaping restore id":         "failed",
	} {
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
			grant := &store.CoreRestoreGrant{ID: rand.Text(), UpdateID: rand.Text(), Name: name, Digest: old.Digest, FromDigest: next.Digest}
			live := filepath.Join(path, name)
			receipt := filepath.Join(path, ".reet-core-backups", grant.UpdateID)
			previous := filepath.Join(receipt, "previous")
			kept := filepath.Join(path, ".reet-core-backups", grant.ID, "previous")
			placeFiles(t, live, newFiles)
			placeFiles(t, previous, oldFiles)
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			write := func(file, body string) { must(os.WriteFile(file, []byte(body), 0o600)) }
			elsewhere := filepath.Join(t.TempDir(), "elsewhere")
			switch scenario {
			case "local edit":
				write(filepath.Join(live, "SKILL.md"), "keep the edit")
			case "tampered backup":
				write(filepath.Join(previous, "SKILL.md"), "not the previous version")
			case "backup mode changed":
				must(os.Chmod(filepath.Join(previous, "scripts", "run.sh"), 0o644))
			case "missing backup":
				must(os.RemoveAll(previous))
			case "backup is a link":
				must(os.Rename(previous, elsewhere))
				must(os.Symlink(elsewhere, previous))
			case "receipt folder is a link":
				must(os.Rename(receipt, elsewhere))
				must(os.Symlink(elsewhere, receipt))
			case "replayed grant":
				must(os.Mkdir(filepath.Dir(kept), 0o700))
			case "escaping update id":
				grant.UpdateID = "../" + name
			case "escaping restore id":
				grant.ID = ".."
			}
			approved := func() bool {
				if scenario == "edit after approval" {
					write(filepath.Join(live, "SKILL.md"), "keep the edit")
				}
				return true
			}
			stillOwned := func() bool { // the live name is vacant here
				switch scenario {
				case "occupied while placing":
					write(live, "other writer")
				case "backup edited while placing":
					write(filepath.Join(previous, "SKILL.md"), "edited in the gap")
				}
				return scenario != "local lock while placing"
			}
			if got := placeCoreRestore(path, shared, grant, approved, stillOwned); got != want {
				t.Fatalf("state = %q, want %q", got, want)
			}
			holds := func(folder, digest string) bool {
				got, err := privateSkillDigest(folder)
				return err == nil && got == digest
			}
			read := func(file string) string {
				b, _ := os.ReadFile(file)
				return string(b)
			}
			switch {
			case want == "restored":
				if !holds(live, old.Digest) || !holds(kept, next.Digest) {
					t.Fatal("the previous version is not installed with the current copy kept")
				}
				if _, err := os.Lstat(previous); !os.IsNotExist(err) {
					t.Fatal("the restored folder was copied, not moved", err)
				}
			case scenario == "occupied while placing":
				if read(live) != "other writer" || !holds(kept, next.Digest) || !holds(previous, old.Digest) {
					t.Fatal("a competing path was replaced, or a copy was lost")
				}
			case scenario == "local edit" || scenario == "edit after approval":
				if read(filepath.Join(live, "SKILL.md")) != "keep the edit" {
					t.Fatal("a local edit was lost")
				}
			default:
				// Refused or rolled back: the installation is exactly as it was.
				if !holds(live, next.Digest) {
					t.Fatal("a refused restore changed the installation")
				}
			}
			if scenario == "backup edited while placing" && read(filepath.Join(previous, "SKILL.md")) != "edited in the gap" {
				t.Fatal("a changed backup was moved or rewritten")
			}
			if (scenario == "backup is a link" || scenario == "receipt folder is a link") && !holds(filepath.Join(elsewhere, map[string]string{"backup is a link": "", "receipt folder is a link": "previous"}[scenario]), old.Digest) {
				t.Fatal("a folder outside the skills folder was changed")
			}
		})
	}
}
