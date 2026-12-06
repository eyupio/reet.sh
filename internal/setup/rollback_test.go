package setup

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func rollbackFixture(t *testing.T) (SnapshotSelection, Report, string, string) {
	t.Helper()
	e := fixture(t)
	writeConfig(t, filepath.Join(e.home, ".claude.json"), `{"model":"SOURCE-CLAUDE"}`)
	writeConfig(t, filepath.Join(e.home, ".codex", "config.toml"), "model = 'SOURCE-CODEX'\n")
	source, err := discover(e)
	if err != nil {
		t.Fatal(err)
	}
	selection, err := BuildSnapshotSelection(source)
	if err != nil {
		t.Fatal(err)
	}
	destination := fixture(t)
	claude := filepath.Join(destination.home, ".claude.json")
	writeConfig(t, claude, `{"model":"KEEP-CLAUDE"}`)
	report, err := discover(destination)
	if err != nil {
		t.Fatal(err)
	}
	return selection, report, destination.home, claude
}

func TestRollbackRestoreReversesCreateAndReplace(t *testing.T) {
	selection, report, home, claude := rollbackFixture(t)
	plan := planForSelection(t, selection, report)
	result, err := ApplyRestorePlan(plan, RestoreApplyOptions{JournalDir: t.TempDir(), Conflict: "replace"})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Replaced) != 1 || len(result.Created) != 1 || len(result.Backups) != 1 {
		t.Fatalf("wrong apply result: %+v", result)
	}
	codex := filepath.Join(home, ".codex", "config.toml")
	if _, err := os.Stat(codex); err != nil {
		t.Fatal(err)
	}
	updated, err := discover(fixtureWithHome(t, home))
	if err != nil {
		t.Fatal(err)
	}
	rollback, err := RollbackRestore(result.JournalPath, BuildSetupSnapshot(selection), testManifest("setup-plan"), updated, RestoreRollbackOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rollback.Restored) != 1 || rollback.Restored[0] != claude || len(rollback.Removed) != 1 || rollback.Removed[0] != codex {
		t.Fatalf("wrong rollback result: %+v", rollback)
	}
	data, err := os.ReadFile(claude)
	if err != nil || string(data) != `{"model":"KEEP-CLAUDE"}` {
		t.Fatalf("original destination not restored: %q %v", data, err)
	}
	if _, err := os.Stat(codex); !os.IsNotExist(err) {
		t.Fatal("created file was not removed")
	}
	var record restoreJournal
	journalData, err := os.ReadFile(result.JournalPath)
	if err != nil || json.Unmarshal(journalData, &record) != nil || record.State != "rolled_back" {
		t.Fatalf("journal state wrong: %+v %v", record, err)
	}
	// Rerunning a rolled-back journal is a no-op.
	again, err := RollbackRestore(result.JournalPath, BuildSetupSnapshot(selection), testManifest("setup-plan"), updated, RestoreRollbackOptions{})
	if err != nil || len(again.Removed) != 0 || len(again.Restored) != 0 {
		t.Fatalf("rollback rerun was not idempotent: %+v %v", again, err)
	}
}

func TestRollbackRestoreRefusesChangedDestinations(t *testing.T) {
	selection, report, home, _ := rollbackFixture(t)
	plan := planForSelection(t, selection, report)
	result, err := ApplyRestorePlan(plan, RestoreApplyOptions{JournalDir: t.TempDir(), Conflict: "replace"})
	if err != nil {
		t.Fatal(err)
	}
	codex := filepath.Join(home, ".codex", "config.toml")
	writeConfig(t, codex, "model = 'USER-CHANGED'\n")
	updated, err := discover(fixtureWithHome(t, home))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RollbackRestore(result.JournalPath, BuildSetupSnapshot(selection), testManifest("setup-plan"), updated, RestoreRollbackOptions{}); err == nil {
		t.Fatal("changed destination was rolled back")
	}
	after, err := os.ReadFile(codex)
	if err != nil || string(after) != "model = 'USER-CHANGED'\n" {
		t.Fatal("refused rollback changed the destination")
	}
	// The replaced file must not be restored when any preflight check fails.
	if _, err := os.Stat(result.Backups[0]); err != nil {
		t.Fatal(err)
	}
}

func TestRollbackRestoreRefusesWrongSnapshotAndJournalShape(t *testing.T) {
	selection, report, home, _ := rollbackFixture(t)
	plan := planForSelection(t, selection, report)
	result, err := ApplyRestorePlan(plan, RestoreApplyOptions{JournalDir: t.TempDir(), Conflict: "replace"})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := discover(fixtureWithHome(t, home))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RollbackRestore(result.JournalPath, BuildSetupSnapshot(selection), testManifest("other-snapshot"), updated, RestoreRollbackOptions{}); err == nil {
		t.Fatal("journal for another snapshot was accepted")
	}
	invalid := filepath.Join(t.TempDir(), "invalid.json")
	writeConfig(t, invalid, `{"schema_version":2,"state":"completed"}`)
	if _, err := RollbackRestore(invalid, BuildSetupSnapshot(selection), testManifest("setup-plan"), updated, RestoreRollbackOptions{}); err == nil {
		t.Fatal("journal without actions was accepted")
	}
}

func TestRollbackRestoreCLI(t *testing.T) {
	sourceHome := isolatedCLI(t)
	writeConfig(t, filepath.Join(sourceHome, ".claude.json"), `{"model":"SOURCE-MODEL"}`)
	dir := t.TempDir()
	passFile := writePassphrase(t, t.TempDir(), testSetupPassphrase)
	var written bytes.Buffer
	if err := Run([]string{"backup", "--password-file", passFile, "--dir", dir, "--json"}, &written); err != nil {
		t.Fatal(err)
	}
	var snapshot SetupWriteResult
	if err := json.Unmarshal(written.Bytes(), &snapshot); err != nil {
		t.Fatal(err)
	}
	destination := t.TempDir()
	path := filepath.Join(destination, ".claude.json")
	writeConfig(t, path, `{"model":"KEEP-MODEL"}`)
	t.Setenv("HOME", destination)
	t.Setenv("USERPROFILE", destination)
	var applied bytes.Buffer
	if err := Run([]string{"restore", "--apply", "--on-conflict", "replace", "--password-file", passFile, "--dir", dir, "--json", snapshot.ID}, &applied); err != nil {
		t.Fatal(err)
	}
	var result RestoreApplyResult
	if err := json.Unmarshal(applied.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	var rolled bytes.Buffer
	if err := Run([]string{"rollback", "--journal", result.JournalPath, "--password-file", passFile, "--dir", dir, "--json", snapshot.ID}, &rolled); err != nil {
		t.Fatal(err)
	}
	var rollback RestoreRollbackResult
	if err := json.Unmarshal(rolled.Bytes(), &rollback); err != nil {
		t.Fatal(err)
	}
	if len(rollback.Restored) != 1 || strings.Contains(rolled.String(), "SOURCE-MODEL") || strings.Contains(rolled.String(), testSetupPassphrase) {
		t.Fatalf("bad rollback result: %+v", rollback)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != `{"model":"KEEP-MODEL"}` {
		t.Fatalf("CLI rollback did not restore: %q %v", data, err)
	}
	var text bytes.Buffer
	if err := Run([]string{"rollback", "--journal", result.JournalPath, "--password-file", passFile, "--dir", dir, snapshot.ID}, &text); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.String(), "Nothing needed changing") {
		t.Fatalf("idempotent text rollback missing: %s", text.String())
	}
	if err := Run([]string{"rollback", "--password-file", passFile, "--dir", dir, snapshot.ID}, &bytes.Buffer{}); err == nil {
		t.Fatal("rollback without a journal was accepted")
	}
}

func TestRollbackCanBeFinishedAfterItFailedPartWay(t *testing.T) {
	selection, report, home, claude := rollbackFixture(t)
	codex := filepath.Join(home, ".codex", "config.toml")
	writeConfig(t, codex, "model = 'KEEP-CODEX'\n")
	report, err := discover(fixtureWithHome(t, home))
	if err != nil {
		t.Fatal(err)
	}
	plan := planForSelection(t, selection, report)
	result, err := ApplyRestorePlan(plan, RestoreApplyOptions{JournalDir: t.TempDir(), Conflict: "replace"})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Replaced) != 2 {
		t.Fatalf("both files should be replaced: %+v", result)
	}
	journal, _, err := loadRestoreJournal(result.JournalPath)
	if err != nil {
		t.Fatal(err)
	}
	// The undo works from the last action backwards, so break the first action's directory: the rest is put back
	// first and the undo stops part way. A symlinked directory stops a write even for root.
	broken := filepath.Dir(journal.Actions[0].Destination)
	aside := broken + ".aside"
	if err := os.Rename(broken, aside); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(aside, broken); err != nil {
		t.Fatal(err)
	}
	if _, err := RollbackJournal(result.JournalPath, RestoreRollbackOptions{}); err == nil {
		t.Fatal("the undo should fail while a directory cannot be written")
	}
	failed, _, err := loadRestoreJournal(result.JournalPath)
	if err != nil || failed.State != "rollback_failed" {
		t.Fatalf("journal state after the failure: %+v %v", failed, err)
	}
	if failed.Actions[0].State != "replaced" || failed.Actions[0].Error == "" || failed.Actions[1].State != "rolled_back" {
		t.Fatalf("the failure should keep the failed action's own state and the finished one: %+v", failed.Actions)
	}
	if err := os.Remove(broken); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(aside, broken); err != nil {
		t.Fatal(err)
	}
	finished, err := RollbackJournal(result.JournalPath, RestoreRollbackOptions{})
	if err != nil {
		t.Fatalf("the undo could not be finished: %v", err)
	}
	if len(finished.Restored) != 1 {
		t.Fatalf("only the file left over should be put back this time: %+v", finished)
	}
	for path, want := range map[string]string{claude: `{"model":"KEEP-CLAUDE"}`, codex: "model = 'KEEP-CODEX'\n"} {
		if data, err := os.ReadFile(path); err != nil || string(data) != want {
			t.Fatalf("%s holds %q (%v), want %q", path, data, err, want)
		}
	}
	done, _, err := loadRestoreJournal(result.JournalPath)
	if err != nil || done.State != "rolled_back" {
		t.Fatalf("journal state after finishing: %+v %v", done, err)
	}
}

// A merged file holds the destination's fields beside the snapshot's, so it never equals the snapshot's own content.
// The undo with a snapshot must still put the original bytes back.
func TestRollbackRestoreUndoesAMergedRestore(t *testing.T) {
	selection, _, home := applyFixture(t)
	path := filepath.Join(home, ".claude.json")
	const original = `{"model":"KEEP","oauthAccount":{"emailAddress":"someone@example.test"},"numStartups":41}`
	writeConfig(t, path, original)
	before, err := discover(fixtureWithHome(t, home))
	if err != nil {
		t.Fatal(err)
	}
	result, err := ApplyRestorePlan(planForSelection(t, selection, before), RestoreApplyOptions{JournalDir: t.TempDir(), Conflict: "merge"})
	if err != nil {
		t.Fatal(err)
	}
	if string(mustRead(t, path)) == original {
		t.Fatal("the merge changed nothing")
	}
	journal, _, err := loadRestoreJournal(result.JournalPath)
	if err != nil {
		t.Fatal(err)
	}
	merged := 0
	for _, action := range journal.Actions {
		if action.Destination == path && action.Merged {
			merged++
		}
	}
	if merged != 1 {
		t.Fatalf("the journal should say the file was merged: %+v", journal.Actions)
	}
	after, err := discover(fixtureWithHome(t, home))
	if err != nil {
		t.Fatal(err)
	}
	rollback, err := RollbackRestore(result.JournalPath, BuildSetupSnapshot(selection), testManifest("setup-plan"), after, RestoreRollbackOptions{})
	if err != nil {
		t.Fatalf("a merged restore could not be undone with its snapshot: %v", err)
	}
	if len(rollback.Restored) != 1 || rollback.Restored[0] != path {
		t.Fatalf("wrong rollback result: %+v", rollback)
	}
	if got := string(mustRead(t, path)); got != original {
		t.Fatalf("the original bytes were not put back: %q", got)
	}
}

// An undo stopped after it put a file back but before it wrote that down leaves the journal behind the files. The
// next undo sees the file already as it was before the apply and carries on.
func TestRollbackCarriesOnWhenAFileIsAlreadyPutBack(t *testing.T) {
	selection, report, home, claude := rollbackFixture(t)
	codex := filepath.Join(home, ".codex", "config.toml")
	result, err := ApplyRestorePlan(planForSelection(t, selection, report), RestoreApplyOptions{JournalDir: t.TempDir(), Conflict: "replace"})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Replaced) != 1 || len(result.Created) != 1 {
		t.Fatalf("wrong apply result: %+v", result)
	}
	// What a stopped undo leaves: the files put back, the journal still saying replaced and created.
	writeConfig(t, claude, `{"model":"KEEP-CLAUDE"}`)
	if err := os.Remove(codex); err != nil {
		t.Fatal(err)
	}
	stopped, _, err := loadRestoreJournal(result.JournalPath)
	if err != nil {
		t.Fatal(err)
	}
	stopped.State = "rollback_failed"
	if err := writeRestoreJournal(result.JournalPath, stopped); err != nil {
		t.Fatal(err)
	}
	rollback, err := RollbackJournal(result.JournalPath, RestoreRollbackOptions{})
	if err != nil {
		t.Fatalf("the undo refused files that were already put back: %v", err)
	}
	if len(rollback.Restored) != 0 || len(rollback.Removed) != 0 {
		t.Fatalf("nothing was left to write: %+v", rollback)
	}
	if got := string(mustRead(t, claude)); got != `{"model":"KEEP-CLAUDE"}` {
		t.Fatalf("the file was changed: %q", got)
	}
	done, _, err := loadRestoreJournal(result.JournalPath)
	if err != nil || done.State != "rolled_back" {
		t.Fatalf("journal state after finishing: %+v %v", done, err)
	}
	for _, action := range done.Actions {
		if action.State != "rolled_back" {
			t.Fatalf("every action should be put back: %+v", done.Actions)
		}
	}
	// A file that is neither what the apply wrote nor what was there before is still refused.
	selection, report, _, claude = rollbackFixture(t)
	result, err = ApplyRestorePlan(planForSelection(t, selection, report), RestoreApplyOptions{JournalDir: t.TempDir(), Conflict: "replace"})
	if err != nil {
		t.Fatal(err)
	}
	writeConfig(t, claude, `{"model":"SOMETHING-ELSE"}`)
	if _, err := RollbackJournal(result.JournalPath, RestoreRollbackOptions{}); err == nil || !strings.Contains(err.Error(), "changed after the apply") {
		t.Fatalf("a file changed to something else was not refused: %v", err)
	}
}

// reet setup rollback --last finds a journal whose undo stopped part way, so it can be finished.
func TestRollbackLastFindsAnUndoThatStoppedPartWay(t *testing.T) {
	selection, report, _, _ := rollbackFixture(t)
	journalDir := t.TempDir()
	result, err := ApplyRestorePlan(planForSelection(t, selection, report), RestoreApplyOptions{JournalDir: journalDir, Conflict: "replace"})
	if err != nil {
		t.Fatal(err)
	}
	journal, _, err := loadRestoreJournal(result.JournalPath)
	if err != nil {
		t.Fatal(err)
	}
	journal.State = "rollback_failed"
	if err := writeRestoreJournal(result.JournalPath, journal); err != nil {
		t.Fatal(err)
	}
	found, err := latestCompletedJournal(journalDir, "setup-plan")
	if err != nil || found != result.JournalPath {
		t.Fatalf("the stopped undo was not found: %q %v", found, err)
	}
}
