package scan

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
)

// A copy that matches the library is removed, and only that copy.
func TestRemoveOwnCopyRemovesAMatchingCopy(t *testing.T) {
	home := t.TempDir()
	a, files := skillBundle(t, "alpha", "first")
	dir := filepath.Join(home, ".codex", "skills")
	placeFiles(t, filepath.Join(dir, "alpha"), files)
	writeSkill(t, filepath.Join(dir, "beta"))

	if err := removeOwnCopy(home, "~/.codex/skills", "alpha", a.Digest); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "alpha")); !os.IsNotExist(err) {
		t.Fatalf("the copy is still there: %v", err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("the folder was removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "beta")); err != nil {
		t.Fatalf("another skill went with it: %v", err)
	}
}

// A copy whose folder name differs only in case is still the one the report
// named, so it is found and removed.
func TestRemoveOwnCopyFindsACopyNamedInAnotherCase(t *testing.T) {
	home := t.TempDir()
	a, files := skillBundle(t, "alpha", "first")
	dir := filepath.Join(home, ".pi", "agent", "skills")
	placeFiles(t, filepath.Join(dir, "Alpha"), files)

	if err := removeOwnCopy(home, "~/.pi/agent/skills", "alpha", a.Digest); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "Alpha")); !os.IsNotExist(err) {
		t.Fatalf("the copy is still there: %v", err)
	}
}

// A refused removal keeps the copy and gives the report a detail saying why.
func TestProcessOwnCopyRemovalsReportsARefusedCopy(t *testing.T) {
	home := t.TempDir()
	a, files := skillBundle(t, "alpha", "first")
	dir := filepath.Join(home, ".codex", "skills")
	placeFiles(t, filepath.Join(dir, "Alpha"), files)
	writeOutput(t, filepath.Join(dir, "Alpha"), "mine")
	d := &store.DesiredState{Version: "v1", Active: []store.DesiredSkill{a}}

	var out bytes.Buffer
	outcomes := processOwnCopyRemovals(home, []store.OwnCopyRemoval{{Folder: "~/.codex/skills", Name: "alpha"}}, d, &out)
	if len(outcomes) != 1 || outcomes[0].Detail != errOwnCopyDiffers.Error() {
		t.Fatalf("outcomes: %+v", outcomes)
	}
	if _, err := os.Stat(filepath.Join(dir, "Alpha", "output", "result.json")); err != nil {
		t.Fatalf("the edited copy was removed: %v", err)
	}
}

// A copy that differs from the library is kept, so edited local work is not
// lost.
func TestRemoveOwnCopyRefusesADifferingCopy(t *testing.T) {
	home := t.TempDir()
	a, files := skillBundle(t, "alpha", "first")
	dir := filepath.Join(home, ".pi", "agent", "skills")
	placeFiles(t, filepath.Join(dir, "alpha"), files)
	writeOutput(t, filepath.Join(dir, "alpha"), "mine")

	err := removeOwnCopy(home, "~/.pi/agent/skills", "alpha", a.Digest)
	if !errors.Is(err, errOwnCopyDiffers) {
		t.Fatalf("want a differing copy refused, got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "alpha", "output", "result.json")); statErr != nil {
		t.Fatalf("the edited copy was removed: %v", statErr)
	}
}

// A name that is not one path element is refused, so nothing outside the
// folder can be named.
func TestRemoveOwnCopyRefusesATraversalName(t *testing.T) {
	home := t.TempDir()
	a, _ := skillBundle(t, "alpha", "first")
	dir := filepath.Join(home, ".copilot", "skills")
	mkdirs(t, home, ".copilot/skills")
	outside := filepath.Join(home, ".copilot", "escape")
	writeSkill(t, outside)

	for _, name := range []string{"../escape", "a/b", `a\\b`, "..", "", ".hidden"} {
		if err := removeOwnCopy(home, "~/.copilot/skills", name, a.Digest); err == nil {
			t.Fatalf("the name %q was accepted", name)
		}
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("a traversal removed something outside the folder: %v", err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("the folder was removed: %v", err)
	}
}

// A link is refused, so a copy cannot lead reet outside the folder it removes
// from.
func TestRemoveOwnCopyRefusesALink(t *testing.T) {
	home := t.TempDir()
	a, files := skillBundle(t, "alpha", "first")
	outside := filepath.Join(t.TempDir(), "alpha")
	placeFiles(t, outside, files)
	dir := filepath.Join(home, ".gemini", "config", "skills")
	symlink(t, outside, filepath.Join(dir, "alpha"))

	if err := removeOwnCopy(home, "~/.gemini/config/skills", "alpha", a.Digest); err == nil {
		t.Fatal("a link was removed")
	}
	if _, err := os.Stat(filepath.Join(outside, "SKILL.md")); err != nil {
		t.Fatalf("the link's target was touched: %v", err)
	}
}
