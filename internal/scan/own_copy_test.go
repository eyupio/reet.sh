package scan

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/skillbundle"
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
	if len(outcomes) != 1 || outcomes[0].Detail != errOwnCopyDiffers.Error() || outcomes[0].Reason != "differs" {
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

// Remove anyway removes a differing copy, and still refuses links and names
// that are not one plain path element.
func TestForceRemoveOwnCopyRemovesADifferingCopy(t *testing.T) {
	home := t.TempDir()
	_, files := skillBundle(t, "alpha", "first")
	dir := filepath.Join(home, ".codex", "skills")
	placeFiles(t, filepath.Join(dir, "alpha"), files)
	writeOutput(t, filepath.Join(dir, "alpha"), "mine")

	if err := forceRemoveOwnCopy(home, "~/.codex/skills", "alpha"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "alpha")); !os.IsNotExist(err) {
		t.Fatalf("the differing copy is still there: %v", err)
	}
	if err := forceRemoveOwnCopy(home, "~/.codex/skills", "../alpha"); err == nil {
		t.Fatal("a traversal name was accepted")
	}
	outside := filepath.Join(t.TempDir(), "alpha")
	placeFiles(t, outside, files)
	symlink(t, outside, filepath.Join(dir, "linked"))
	if err := forceRemoveOwnCopy(home, "~/.codex/skills", "linked"); err == nil {
		t.Fatal("a link was removed")
	}
	if _, err := os.Stat(filepath.Join(outside, "SKILL.md")); err != nil {
		t.Fatalf("the link's target was touched: %v", err)
	}
}

// Read returns the copy's files and digest, bounded to 2 MB, and refuses
// anything unsafe.
func TestReadOwnCopyIsBoundedAndRefusesUnsafeCopies(t *testing.T) {
	home := t.TempDir()
	a, files := skillBundle(t, "alpha", "first")
	dir := filepath.Join(home, ".pi", "agent", "skills")
	placeFiles(t, filepath.Join(dir, "alpha"), files)
	writeOutput(t, filepath.Join(dir, "alpha"), "mine")
	gotFiles, digest, err := readOwnCopy(home, "~/.pi/agent/skills", "alpha")
	if err != nil {
		t.Fatal(err)
	}
	if digest == "" || digest == a.Digest || len(gotFiles) != len(files)+1 {
		t.Fatalf("read: digest %q, %d files", digest, len(gotFiles))
	}
	// Over 2 MB is a plain refusal, not a truncated comparison.
	big := filepath.Join(home, ".copilot", "skills", "big")
	placeFiles(t, big, files)
	if err := os.WriteFile(filepath.Join(big, "big.bin"), make([]byte, 2<<20), 0644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := readOwnCopy(home, "~/.copilot/skills", "big"); err == nil || !strings.Contains(err.Error(), "larger than 2 MB") {
		t.Fatalf("over 2 MB: %v", err)
	}
	// A link, a traversal name and a hidden name are refused.
	outside := filepath.Join(t.TempDir(), "alpha")
	placeFiles(t, outside, files)
	symlink(t, outside, filepath.Join(dir, "linked"))
	for _, r := range []struct{ folder, name string }{
		{"~/.pi/agent/skills", "linked"},
		{"~/.pi/agent/skills", "../alpha"},
		{"~/.pi/agent/skills", "a/b"},
		{"~/.pi/agent/skills", ".hidden"},
		{"~/.claude/skills", "alpha"},
	} {
		if _, _, err := readOwnCopy(home, r.folder, r.name); err == nil {
			t.Fatalf("read accepted %+v", r)
		}
	}
}

// A differing own copy is reported with its digest and reason differs, while a
// matching copy has no differs reason.
func TestReconcileReportsOwnCopyDigestAndDiffersReason(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	home := t.TempDir()
	a, aFiles := skillBundle(t, "alpha", "first")
	placeFiles(t, filepath.Join(home, ".codex", "skills", "alpha"), aFiles)
	writeOutput(t, filepath.Join(home, ".codex", "skills", "alpha"), "mine")
	placeFiles(t, filepath.Join(home, ".pi", "agent", "skills", "alpha"), aFiles)
	stub := &stubBundles{files: map[string][]skillbundle.ContentFile{"alpha": aFiles}}
	rep, _ := reconcileSkills(context.Background(), home, store.DesiredState{Version: "v1", Active: []store.DesiredSkill{a}}, map[string]string{}, stub.fetch, reconcileNow)
	if e := entryOf(t, rep, "~/.codex/skills", "alpha"); e.Reason != "differs" || e.Digest == "" || e.Digest == a.Digest {
		t.Fatalf("differing copy: %+v", e)
	}
	if e := entryOf(t, rep, "~/.pi/agent/skills", "alpha"); e.Reason != "" || e.Digest != a.Digest {
		t.Fatalf("matching copy: %+v", e)
	}
}

// Read requests upload the copy's files, or a plain refusal when over 2 MB,
// and the poll advertises the new capability without changing Remove copy.
func TestProcessOwnCopyReadsUploadsFilesOrRefusal(t *testing.T) {
	home := t.TempDir()
	a, files := skillBundle(t, "alpha", "first")
	dir := filepath.Join(home, ".codex", "skills")
	placeFiles(t, filepath.Join(dir, "alpha"), files)
	writeOutput(t, filepath.Join(dir, "alpha"), "mine")
	big := filepath.Join(home, ".pi", "agent", "skills", "big")
	placeFiles(t, big, files)
	if err := os.WriteFile(filepath.Join(big, "big.bin"), make([]byte, 2<<20), 0644); err != nil {
		t.Fatal(err)
	}
	var got []store.OwnCopyReadResult
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/sync/poll" {
			if r.Header.Get("X-Reet-Own-Copy-Actions") != "1" || r.Header.Get("X-Reet-Remove-Copies") != "1" {
				t.Errorf("poll headers: own-copy %q remove %q", r.Header.Get("X-Reet-Own-Copy-Actions"), r.Header.Get("X-Reet-Remove-Copies"))
			}
			w.Write([]byte(`{}`))
			return
		}
		if r.URL.Path != "/api/v2/sync/skills/own-copy-files" {
			t.Errorf("path %s", r.URL.Path)
		}
		var res store.OwnCopyReadResult
		if err := json.NewDecoder(r.Body).Decode(&res); err != nil {
			t.Error(err)
		}
		got = append(got, res)
		w.Write([]byte(`{"recorded":true}`))
	}))
	defer srv.Close()
	c := agentConfig{Server: srv.URL, Token: "token", ID: "agent0123456789abcdef", Secret: "secret0123456789abcdef", Home: home}
	if err := agentRequestContext(context.Background(), c, "/api/v2/sync/poll", map[string]string{}, nil, "test"); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	errs := processOwnCopyReads(context.Background(), c, home, []store.OwnCopyReadRequest{
		{Folder: "~/.codex/skills", Name: "alpha"},
		{Folder: "~/.pi/agent/skills", Name: "big"},
	}, "test", &out)
	if len(errs) != 0 {
		t.Fatalf("upload errors: %v", errs)
	}
	if len(got) != 2 {
		t.Fatalf("uploads: %+v", got)
	}
	if got[0].Error != "" || got[0].Digest == "" || got[0].Digest == a.Digest || len(got[0].Files) == 0 {
		t.Fatalf("files upload: %+v", got[0])
	}
	if !strings.Contains(got[1].Error, "larger than 2 MB") {
		t.Fatalf("over 2 MB upload: %+v", got[1])
	}
}

// Remove anyway through processOwnCopyRemovals removes a differing copy and
// reports no failure.
func TestProcessOwnCopyRemovalsForceRemovesDifferingCopy(t *testing.T) {
	home := t.TempDir()
	a, files := skillBundle(t, "alpha", "first")
	dir := filepath.Join(home, ".codex", "skills")
	placeFiles(t, filepath.Join(dir, "alpha"), files)
	writeOutput(t, filepath.Join(dir, "alpha"), "mine")
	d := &store.DesiredState{Version: "v1", Active: []store.DesiredSkill{a}}
	var out bytes.Buffer
	outcomes := processOwnCopyRemovals(home, []store.OwnCopyRemoval{{Folder: "~/.codex/skills", Name: "alpha", Force: true}}, d, &out)
	if len(outcomes) != 1 || outcomes[0].Detail != "" {
		t.Fatalf("outcomes: %+v", outcomes)
	}
	if _, err := os.Lstat(filepath.Join(dir, "alpha")); !os.IsNotExist(err) {
		t.Fatalf("the differing copy is still there: %v", err)
	}
}
