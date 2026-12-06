package setup

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func pruneFixture(t *testing.T) (string, []SetupWriteResult) {
	t.Helper()
	e := fixture(t)
	writeConfig(t, filepath.Join(e.home, ".claude.json"), `{"model":"PRUNE-MODEL"}`)
	r, err := discover(e)
	if err != nil {
		t.Fatal(err)
	}
	selection, err := BuildSnapshotSelection(r)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	var snapshots []SetupWriteResult
	for i := 0; i < 5; i++ {
		result, err := WriteSetupSnapshot(selection, SetupWriteOptions{
			Dir: dir, Password: testSetupPassphrase,
			Now: func() time.Time { return time.Date(2026, 10, 22, 10+i, 0, 0, 0, time.UTC) },
		})
		if err != nil {
			t.Fatal(err)
		}
		snapshots = append(snapshots, result)
	}
	return dir, snapshots
}

func TestPruneSetupSnapshotsProtectsProfilesAndJournals(t *testing.T) {
	dir, snapshots := pruneFixture(t)
	if _, _, err := SaveSetupProfile("old", testSetupPassphrase, snapshots[1].ID, dir, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	journal := restoreJournal{
		SchemaVersion: restoreJournalSchemaVersion, SnapshotID: snapshots[2].ID,
		PlanFingerprint: "test", State: "completed", StartedAt: time.Now().UTC(),
		Actions: []restoreJournalAction{{Destination: "/tmp/protected", State: "created"}},
	}
	if err := writeRestoreJournal(filepath.Join(dir, "restore-protect.json"), journal); err != nil {
		t.Fatal(err)
	}
	dry, err := PruneSetupSnapshots(dir, 2, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(dry.WouldRemove) != 1 || dry.WouldRemove[0] != snapshots[0].Path || len(dry.Removed) != 0 {
		t.Fatalf("dry run wrong: %+v", dry)
	}
	if len(dry.Protected) != 2 {
		t.Fatalf("protected snapshots wrong: %+v", dry.Protected)
	}
	if _, err := os.Stat(snapshots[0].Path); err != nil {
		t.Fatal("dry run deleted a snapshot")
	}
	applied, err := PruneSetupSnapshots(dir, 2, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(applied.Removed) != 1 || applied.Removed[0] != snapshots[0].Path {
		t.Fatalf("applied prune wrong: %+v", applied)
	}
	if _, err := os.Stat(snapshots[0].Path); !os.IsNotExist(err) {
		t.Fatal("old unprotected snapshot still exists")
	}
	for _, index := range []int{1, 2, 3, 4} {
		if _, err := os.Stat(snapshots[index].Path); err != nil {
			t.Fatalf("protected/new snapshot %d removed", index)
		}
	}
	if _, err := PruneSetupSnapshots(dir, 0, false); err == nil {
		t.Fatal("zero keep accepted")
	}
}

func TestSetupPruneCLI(t *testing.T) {
	dir, snapshots := pruneFixture(t)
	var out bytes.Buffer
	if err := Run([]string{"prune", "--keep", "2", "--dir", dir, "--json"}, &out); err != nil {
		t.Fatal(err)
	}
	var dry SetupPruneResult
	if err := json.Unmarshal(out.Bytes(), &dry); err != nil || len(dry.WouldRemove) != 3 || len(dry.Removed) != 0 {
		t.Fatalf("CLI dry run: %+v %v", dry, err)
	}
	var applied bytes.Buffer
	if err := Run([]string{"prune", "--keep", "2", "--apply", "--dir", dir, "--json"}, &applied); err != nil {
		t.Fatal(err)
	}
	var result SetupPruneResult
	if err := json.Unmarshal(applied.Bytes(), &result); err != nil || len(result.Removed) != 3 {
		t.Fatalf("CLI apply: %+v %v", result, err)
	}
	if _, err := os.Stat(snapshots[0].Path); !os.IsNotExist(err) {
		t.Fatal("CLI prune did not remove oldest")
	}
}

func TestPruneRestoreJournalsRemovesUndoneAndOldOnes(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().UTC()
	mk := func(name, state string, finished time.Time) (string, string) {
		path := filepath.Join(dir, "restore-"+name+".json")
		journal := restoreJournal{
			SchemaVersion: restoreJournalSchemaVersion, SnapshotID: name, PlanFingerprint: "test", State: state,
			StartedAt: finished, FinishedAt: &finished,
			Actions: []restoreJournalAction{{Destination: "/tmp/" + name, State: "replaced", Backup: restoreBackupPath(path, 0)}},
		}
		if err := writeRestoreJournal(path, journal); err != nil {
			t.Fatal(err)
		}
		bak := restoreBackupPath(path, 0)
		if err := os.WriteFile(bak, []byte("copy"), 0o600); err != nil {
			t.Fatal(err)
		}
		return path, bak
	}
	undone, undoneBak := mk("undone", "rolled_back", now.Add(-24*time.Hour))
	old, oldBak := mk("old", "completed", now.Add(-100*24*time.Hour))
	fresh, freshBak := mk("fresh", "completed", now)
	// Not a journal state to clear: a failed undo still holds the only way back.
	stuck, stuckBak := mk("stuck", "rollback_failed", now.Add(-200*24*time.Hour))

	dry, err := PruneRestoreJournals(dir, 90*24*time.Hour, false, "")
	if err != nil || len(dry) != 2 {
		t.Fatalf("a dry run should name two journals: %v %v", dry, err)
	}
	for _, p := range []string{undone, undoneBak, old, oldBak} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("a dry run removed %s", p)
		}
	}
	removed, err := PruneRestoreJournals(dir, 90*24*time.Hour, true, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 2 {
		t.Fatalf("removed %v", removed)
	}
	for _, p := range []string{undone, undoneBak, old, oldBak} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("%s should be gone (%v)", p, err)
		}
	}
	for _, p := range []string{fresh, freshBak, stuck, stuckBak} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("%s should remain: %v", p, err)
		}
	}
}

// A machine's own housekeeping names the journals it may clear by the start of their label. A journal of a failed
// apply that could not put a file back is kept whatever its age: it is the only record of what is left to do.
func TestPruneRestoreJournalsKeepsOtherLabelsAndUnfinishedFailures(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().UTC().Add(-100 * 24 * time.Hour)
	mk := func(label, state, actionState string) string {
		path := filepath.Join(dir, "restore-"+label+".json")
		journal := restoreJournal{
			SchemaVersion: restoreJournalSchemaVersion, SnapshotID: label, PlanFingerprint: "test", State: state,
			StartedAt: old, FinishedAt: &old,
			Actions: []restoreJournalAction{{Destination: "/tmp/" + label, State: actionState}},
		}
		if err := writeRestoreJournal(path, journal); err != nil {
			t.Fatal(err)
		}
		return path
	}
	own := mk("setup-mine", "completed", "replaced")
	fleet := mk("fleet-b1", "completed", "replaced")
	failed := mk("fleet-b2", "failed", "rolled_back")
	stuck := mk("fleet-b3", "failed", "rollback_failed")
	removed, err := PruneRestoreJournals(dir, 90*24*time.Hour, true, "fleet-")
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 2 {
		t.Fatalf("removed %v", removed)
	}
	for _, p := range []string{fleet, failed} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("%s should be gone (%v)", p, err)
		}
	}
	for _, p := range []string{own, stuck} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("%s should remain: %v", p, err)
		}
	}
	// With no label named, every journal is covered, as reet setup prune --journals-older-than says.
	removed, err = PruneRestoreJournals(dir, 90*24*time.Hour, true, "")
	if err != nil || len(removed) != 1 || removed[0] != own {
		t.Fatalf("removed %v %v", removed, err)
	}
	if _, err := os.Stat(stuck); err != nil {
		t.Fatalf("%s should remain: %v", stuck, err)
	}
}
