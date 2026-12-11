package terminalhost

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func cleanupFixture(t *testing.T) (home, dir string, now time.Time) {
	t.Helper()
	if runtime.GOARCH != "amd64" {
		t.Skip("only Linux x64 manages this package")
	}
	home = t.TempDir()
	dir = filepath.Join(home, ".reet", "software", "opencode", "tmp")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	return home, dir, time.Now().Truncate(time.Second)
}
func partialFixture(t *testing.T, dir, name string, modified time.Time) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("unfinished"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, modified, modified); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDiskCleanupOnlyDeletesReviewedExpiredFragments(t *testing.T) {
	home, dir, now := cleanupFixture(t)
	allowed := func() bool { return true }
	expired := partialFixture(t, dir, ".opencode-abcdef0123456789.part", now.Add(-48*time.Hour))
	recent := partialFixture(t, dir, ".opencode-abcdef0123456788.part", now)
	unrelated := partialFixture(t, dir, "notes.part", now.Add(-48*time.Hour))
	symlink := filepath.Join(dir, ".opencode-abcdef0123456777.part")
	if err := os.Symlink(unrelated, symlink); err != nil {
		t.Fatal(err)
	}
	hardlink := filepath.Join(dir, ".opencode-abcdef0123456778.part")
	if err := os.Link(unrelated, hardlink); err != nil {
		t.Fatal(err)
	}
	view := ReviewDiskCleanup(t.Context(), home, "", now, allowed)
	if view.State != "preview" || len(view.Candidates) != 1 || view.Token == "" || view.RetainedBytes == 0 {
		t.Fatalf("%+v", view)
	}
	if _, err := os.Stat(expired); err != nil {
		t.Fatal("preview removed a file", err)
	}
	out := ReviewDiskCleanup(t.Context(), home, view.Token, now, allowed)
	if out.State != "applied" || out.Removed != 1 || out.RemovedBytes != view.Candidates[0].Bytes {
		t.Fatalf("%+v", out)
	}
	if out.FreeBefore == nil || out.FreeAfter == nil {
		t.Fatalf("missing before/after: %+v", out)
	}
	if _, err := os.Stat(expired); !os.IsNotExist(err) {
		t.Fatal("expired file was not removed", err)
	}
	for _, path := range []string{recent, unrelated, symlink, hardlink} {
		if _, err := os.Lstat(path); err != nil {
			t.Fatal("removed an unapproved file", path, err)
		}
	}
	if got := ReviewDiskCleanup(t.Context(), home, view.Token, now, allowed); got.State != "changed" {
		t.Fatalf("replay: %+v", got)
	}
}
func TestDiskCleanupRefusesChangedExpiredOrBusyApproval(t *testing.T) {
	home, dir, now := cleanupFixture(t)
	allowed := func() bool { return true }
	name := ".opencode-abcdef0123456789.part"
	path := partialFixture(t, dir, name, now.Add(-48*time.Hour))
	view := ReviewDiskCleanup(t.Context(), home, "", now, allowed)
	if view.Token == "" {
		t.Fatalf("%+v", view)
	}
	permit := view.Token
	if got := ReviewDiskCleanup(t.Context(), home, permit, now.Add(6*time.Minute), allowed); got.State != "expired" {
		t.Fatalf("%+v", got)
	}
	if got := ReviewDiskCleanup(t.Context(), home, permit, now, func() bool { return false }); got.State != "denied" {
		t.Fatalf("%+v", got)
	}
	unlock, err := lockStagingDirectory(func() (*os.File, error) { return os.Open(dir) })
	if err != nil {
		t.Fatal(err)
	}
	got := ReviewDiskCleanup(t.Context(), home, permit, now, allowed)
	unlock()
	if got.State != "busy" {
		t.Fatalf("%+v", got)
	}
	// Renewed or replaced fragments can never be deleted with an old permit.
	pending := partialFixture(t, dir, "replacement", now.Add(-48*time.Hour))
	if err := os.Rename(pending, path); err != nil {
		t.Fatal(err)
	}
	if got := ReviewDiskCleanup(t.Context(), home, permit, now, allowed); got.State != "changed" {
		t.Fatalf("%+v", got)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

func TestDiskCleanupRejectsSymlinkedStagingDirectory(t *testing.T) {
	home, dir, now := cleanupFixture(t)
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	path := partialFixture(t, other, ".opencode-abcdef0123456789.part", now.Add(-48*time.Hour))
	if err := os.Symlink(other, dir); err != nil {
		t.Fatal(err)
	}
	got := ReviewDiskCleanup(t.Context(), home, "", now, func() bool { return true })
	if got.State != "unavailable" || got.Token != "" {
		t.Fatalf("%+v", got)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

func TestDiskCleanupPermitCannotChangeRetention(t *testing.T) {
	home, dir, now := cleanupFixture(t)
	path := partialFixture(t, dir, ".opencode-abcdef0123456789.part", now.Add(-14*24*time.Hour))
	allowed := func() bool { return true }
	plan := ReviewDiskCleanupWithRetention(t.Context(), home, "", now, 7*24*time.Hour, allowed, nil)
	if plan.State != "preview" || len(plan.Candidates) != 1 {
		t.Fatalf("%+v", plan)
	}
	if got := ReviewDiskCleanupWithRetention(t.Context(), home, plan.Token, now, 24*time.Hour, allowed, nil); got.State != "changed" {
		t.Fatalf("changed retention with same candidate set: %+v", got)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}
