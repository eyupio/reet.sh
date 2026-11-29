package backup

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
)

func lowerLimit(t *testing.T, limit int64) {
	t.Helper()
	was := maxObjectBytes
	maxObjectBytes = limit
	t.Cleanup(func() { maxObjectBytes = was })
}

// A database past the limit must not stop being backed up in silence: the
// scheduled run fails before the snapshot is read into memory, says the size
// and the limit, is recorded as failed, and the administrators are told.
func TestAScheduledCopyOverTheLimitFailsWithTheSizeAndIsTold(t *testing.T) {
	svc, st, _ := testService(t, nil)
	if _, err := svc.SaveSettings(0, SettingsInput{EverySeconds: 3600, Keep: 5, Destination: store.DestinationLocal}); err != nil {
		t.Fatal(err)
	}
	size, err := st.Size()
	if err != nil {
		t.Fatal(err)
	}
	lowerLimit(t, 1024)
	var told []string
	svc.OnScheduledFailure(func(ownerID int64, reason string) {
		if ownerID == 0 {
			told = append(told, reason)
		}
	})
	_, err = svc.RunInstance(context.Background(), "schedule")
	if err == nil {
		t.Fatalf("a %d-byte database was copied past a 1024-byte limit", size)
	}
	if !strings.Contains(err.Error(), "the database snapshot is ") || !strings.Contains(err.Error(), "MiB, larger than this build's 0 MiB limit") {
		t.Fatalf("error = %q, want the size and the limit", err)
	}
	settings, err2 := st.BackupSettingsFor(0)
	if err2 != nil {
		t.Fatal(err2)
	}
	if settings.LastState != "failed" || settings.LastError != err.Error() {
		t.Fatalf("last run = %q %q, want the failure and its sentence", settings.LastState, settings.LastError)
	}
	runs, err2 := st.ListBackupRuns(0, 5)
	if err2 != nil || len(runs) != 1 || runs[0].State != "failed" || runs[0].Error != err.Error() {
		t.Fatalf("runs = %+v, %v, want one failed run with the sentence", runs, err2)
	}
	if len(told) != 1 || told[0] != err.Error() {
		t.Fatalf("told = %q, want the one failure", told)
	}
	left, err2 := os.ReadDir(svc.cfg.Dir)
	if err2 != nil || len(left) != 0 {
		t.Fatalf("the backup directory holds %v, %v; want nothing left behind", left, err2)
	}
}

// Sealing adds a header, so a copy that does not compress can fit the limit
// before it is sealed and pass it after. A restore, an import and a fetch
// from a destination all refuse such a copy, so it must not be taken.
func TestACopyTooLargeToRestoreOnceSealedIsNotTaken(t *testing.T) {
	svc, st, user := testService(t, nil)
	if _, err := svc.SaveSettings(user.ID, SettingsInput{Keep: 5, Destination: store.DestinationLocal, Compression: CompressionNone}); err != nil {
		t.Fatal(err)
	}
	addSkill(t, st, user.ID, "owner/repo/one")
	first, err := svc.RunUser(context.Background(), user.ID, "manual")
	if err != nil {
		t.Fatal(err)
	}
	// One byte under the sealed size: the plain copy, which is smaller by the header, still fits.
	lowerLimit(t, first.Bytes-1)
	_, err = svc.RunUser(context.Background(), user.ID, "manual")
	if err == nil || !strings.Contains(err.Error(), "once sealed") {
		t.Fatalf("error = %v, want the copy refused for its sealed size", err)
	}
	items, _, err := svc.Items(context.Background(), user.ID)
	if err != nil || len(items) != 1 || items[0].ID != first.ID {
		t.Fatalf("items = %+v, %v, want only the first copy", items, err)
	}
}

// The Backups page warns while there is still time: once the database is
// over four fifths of the limit, and only for the instance, whose copy is a
// snapshot of it.
func TestStatusWarnsBeforeTheDatabasePassesTheLimit(t *testing.T) {
	svc, st, user := testService(t, nil)
	size, err := st.Size()
	if err != nil || size == 0 {
		t.Fatalf("database size = %d, %v", size, err)
	}
	near := func(ownerID int64) []Finding {
		t.Helper()
		status, err := svc.Status(context.Background(), ownerID)
		if err != nil {
			t.Fatal(err)
		}
		if status.MaxCopyBytes != maxObjectBytes {
			t.Fatalf("maxCopyBytes = %d, want %d", status.MaxCopyBytes, maxObjectBytes)
		}
		var found []Finding
		for _, f := range status.Findings {
			if f.Code == "backup.near_limit" {
				found = append(found, f)
			}
		}
		return found
	}
	if found := near(0); len(found) != 0 {
		t.Fatalf("a small database is warned about: %+v", found)
	}
	// The database is nine tenths of this limit.
	lowerLimit(t, size/9*10)
	found := near(0)
	want := fmt.Sprintf("The database is %d MiB and a copy of it cannot be larger than %d MiB in this build.", size>>20, maxObjectBytes>>20)
	if len(found) != 1 || found[0].Severity != "warning" || !strings.HasPrefix(found[0].Message, want) {
		t.Fatalf("findings = %+v, want one warning starting %q", found, want)
	}
	if found := near(user.ID); len(found) != 0 {
		t.Fatalf("a person's page is warned about the instance's database: %+v", found)
	}
	// At exactly four fifths it is not yet said.
	maxObjectBytes = size / 4 * 5
	if size%4 == 0 && len(near(0)) != 0 {
		t.Fatal("warned at four fifths, want only past it")
	}
}
