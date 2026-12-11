package store

import (
	"testing"
	"time"
)

func TestFilesystemTargetsAreOnlyFromOwningAccountAndMachine(t *testing.T) {
	s := newStore(t)
	owner, other := projectUser(t, s, "owner"), projectUser(t, s, "other")
	mustFP(t, s, owner, fp("studio", "/project"))
	mustFP(t, s, owner, fp("staging", "/elsewhere"))
	mustFP(t, s, other, fp("studio", "/not-yours"))
	rows, err := s.FilesystemTargetsFor(owner, "connector", "STUDIO")
	if err != nil || len(rows) != 1 || rows[0].Path != "/project" || rows[0].Kind != "projects" {
		t.Fatalf("rows %+v, %v", rows, err)
	}
}

func TestFilesystemPressureStatesIgnoreLateWrite(t *testing.T) {
	s := newStore(t)
	at := time.Now()
	for _, row := range []struct {
		level int
		at    time.Time
	}{{2, at}, {0, at.Add(-time.Second)}} {
		if err := s.ObserveFilesystemPressure(1, "connector", "host", "filesystem", row.level, row.at); err != nil {
			t.Fatal(err)
		}
	}
	if got := s.LastFilesystemPressure(1, "connector", "host", "filesystem"); got != 2 {
		t.Fatalf("got %d", got)
	}
}
