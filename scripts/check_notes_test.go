package scripts

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// check-notes.sh runs in a scratch repository with the real scripts, a handoff entry and one changelog fragment.
func runCheckNotes(t *testing.T, fragment string) (string, error) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the shell script targets Linux and macOS")
	}
	for _, dependency := range []string{"sh", "git", "python3"} {
		if _, err := exec.LookPath(dependency); err != nil {
			t.Skipf("%s unavailable", dependency)
		}
	}
	root := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0755); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) {
		t.Helper()
		identity := []string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}
		cmd := exec.Command("git", append(identity, args...)...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	for _, name := range []string{"check-notes.sh", "changelog_collect.py"} {
		script, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		write("scripts/"+name, string(script))
	}
	write("CHANGELOG.md", "# Changelog\n\n## Unreleased\n")
	git("init", "-q", "-b", "main")
	git("add", ".")
	git("commit", "-q", "-m", "Base")
	git("checkout", "-q", "-b", "change")
	write("docs/handoffs/log/TEST-1.md", "## TEST-1: a change\n")
	write("changelog.d/change.md", fragment)
	git("add", ".")
	git("commit", "-q", "-m", "Change")
	cmd := exec.Command("sh", "scripts/check-notes.sh", "main")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestCheckNotesPassesAOneBulletFragment(t *testing.T) {
	if out, err := runCheckNotes(t, "- **A change**: what a person running reet sees.\n"); err != nil {
		t.Fatalf("check-notes.sh failed a well-formed fragment: %v\n%s", err, out)
	}
}

func TestCheckNotesFailsAFragmentThatIsNotABullet(t *testing.T) {
	out, err := runCheckNotes(t, "What a person running reet sees.\n")
	if err == nil {
		t.Fatalf("check-notes.sh passed a fragment that the release script stops on:\n%s", out)
	}
	if !strings.Contains(out, "changelog.d/change.md") {
		t.Fatalf("the failure does not name the fragment:\n%s", out)
	}
}
