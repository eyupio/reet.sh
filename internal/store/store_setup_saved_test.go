package store

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSavedSetupIsKeptReplacedAndDeleted(t *testing.T) {
	s, uid, _, _ := softwareBatchFixture(t)
	src := SetupBatchSource{AgentID: "a", Host: "box", ReadAt: 42}
	saved, err := s.SaveSetupFor(uid, "  work  ", src, []byte(`[{"content":"TEXT"}]`), []byte(`[{"name":"CLAUDE.md"}]`), false)
	if err != nil || saved.Name != "work" || saved.SourceHost != "box" || saved.ReadAt != 42 || saved.ForNewMachines {
		t.Fatalf("save: %+v %v", saved, err)
	}
	if !strings.Contains(string(saved.Items), "CLAUDE.md") || strings.Contains(string(saved.Items), "TEXT") {
		t.Fatalf("the summary is not the text: %s", saved.Items)
	}
	if _, err := s.SaveSetupFor(uid, "Work", src, []byte(`[]`), []byte(`[]`), false); !errors.Is(err, ErrSavedSetupExists) {
		t.Fatalf("name clash: %v", err)
	}
	again, err := s.SaveSetupFor(uid, "work", src, []byte(`[{"content":"NEW"}]`), []byte(`[]`), true)
	if err != nil || again.ID != saved.ID {
		t.Fatalf("replace: %+v %v", again, err)
	}
	_, items, err := s.SavedSetupItemsFor(uid, saved.ID)
	if err != nil || !strings.Contains(string(items), "NEW") || strings.Contains(string(items), "TEXT") {
		t.Fatalf("items: %s %v", items, err)
	}
	if _, _, err := s.SavedSetupItemsFor(uid+1, saved.ID); !errors.Is(err, ErrSavedSetupNotFound) {
		t.Fatalf("another person's read: %v", err)
	}
	if err := s.DeleteSavedSetupFor(uid+1, saved.ID); !errors.Is(err, ErrSavedSetupNotFound) {
		t.Fatalf("another person's delete: %v", err)
	}
	list, err := s.SavedSetupsFor(uid)
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %+v %v", list, err)
	}
	if err := s.DeleteSavedSetupFor(uid, saved.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.SavedSetupsFor(uid); len(list) != 0 {
		t.Fatalf("after delete: %+v", list)
	}
	if err := s.DeleteSavedSetupFor(uid, saved.ID); !errors.Is(err, ErrSavedSetupNotFound) {
		t.Fatalf("second delete: %v", err)
	}
}

func TestSavedSetupNamesAreChecked(t *testing.T) {
	s, uid, _, _ := softwareBatchFixture(t)
	for _, name := range []string{"", "   ", strings.Repeat("a", 65), "two\nlines"} {
		if _, err := s.SaveSetupFor(uid, name, SetupBatchSource{}, []byte(`[]`), []byte(`[]`), false); !errors.Is(err, ErrSavedSetupName) {
			t.Fatalf("name %q: %v", name, err)
		}
	}
	if _, err := s.SaveSetupFor(uid, strings.Repeat("é", 64), SetupBatchSource{}, []byte(`[]`), []byte(`[]`), false); err != nil {
		t.Fatalf("64 characters: %v", err)
	}
}

// backup copy.
func TestBackupCopyHoldsASavedSetupButNotABatchText(t *testing.T) {
	s, uid, a, _ := softwareBatchFixture(t)
	if _, err := s.SaveSetupFor(uid, "kept", SetupBatchSource{Host: "box"}, []byte(`[{"content":"SAVED-SETUP-TEXT-KEPT"}]`), []byte(`[]`), false); err != nil {
		t.Fatal(err)
	}
	setupBatch(t, s, uid, "setup_request_0107", setupMember(0, a))
	dest := filepath.Join(t.TempDir(), "copy.db")
	if err := s.VacuumInto(context.Background(), dest); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte("SAVED-SETUP-TEXT-KEPT")) {
		t.Fatal("the backup copy lost a saved setup")
	}
	if bytes.Contains(raw, []byte(setupSecretText)) {
		t.Fatal("the backup copy holds a batch's setup text")
	}
}
