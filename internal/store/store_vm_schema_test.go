package store

import (
	"errors"
	"testing"
	"time"
)

// A reet from before VMs would read a VM as a full machine, so a database is
// marked as newer than it reads from the moment a host asks to enrol one, and
// not before: a controller that never has VMs can still be rolled back.
func TestADatabaseIsMarkedNewerOnceAHostAsksToEnrolAVM(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	version := func() int {
		t.Helper()
		var have int
		if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&have); err != nil {
			t.Fatal(err)
		}
		return have
	}
	if SchemaVersion != schemaWithoutVMs+1 || version() != schemaWithoutVMs {
		t.Fatalf("a new database is at %d; without VMs it is %d and this build reads up to %d", version(), schemaWithoutVMs, SchemaVersion)
	}
	uid, _ := s.DefaultOwner()
	future := time.Now().Add(time.Minute).UnixMilli()
	if err := s.CreateEnrolCode(uid, "host-code", future, 20); err != nil {
		t.Fatal(err)
	}
	_, host, _, _, err := s.EnrolWithCode("host-code", "studio", "test", "", "")
	if err != nil {
		t.Fatal(err)
	}
	// A refused ask changes nothing.
	if _, err := s.CreateVMEnrolCode(uid, "nobody", "vm-1", "refused", future, 8); !errors.Is(err, ErrNotAVMHost) || version() != schemaWithoutVMs {
		t.Fatalf("a refused ask: %v, version %d", err, version())
	}
	if _, err := s.CreateVMEnrolCode(uid, host.ID, "vm-1", "child", future, 8); err != nil || version() != SchemaVersion {
		t.Fatalf("the first child code: %v, version %d", err, version())
	}
	s.Close()
	// This build opens it again and leaves the mark.
	if s, err = Open(dir); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if version() != SchemaVersion {
		t.Fatalf("after opening it again: %d", version())
	}
}
