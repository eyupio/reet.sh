package store

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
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

func TestSavedSetupKeepsWhichMachinesDiffer(t *testing.T) {
	s, uid, a, b := softwareBatchFixture(t)
	saved, err := s.SaveSetupFor(uid, "work", SetupBatchSource{Host: "alpha"}, []byte(`[]`), []byte(`[]`), false)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Machines == nil || len(saved.Machines) != 0 {
		t.Fatalf("a new saved setup has no machines yet, as an empty list: %#v", saved.Machines)
	}
	rows := []SavedSetupMachine{
		{AgentID: b.ID, State: "differs"},
		{AgentID: a.ID, State: "same", CheckedAt: 5},
		{AgentID: "gone", State: "left_out", Code: "offline"},
	}
	if err := s.SetSavedSetupMachinesFor(uid, saved.ID, rows, false); err != nil {
		t.Fatal(err)
	}
	list, err := s.SavedSetupsFor(uid)
	if err != nil || len(list) != 1 || len(list[0].Machines) != 2 {
		t.Fatalf("list: %+v %v", list, err)
	}
	// Enrolled machines only, by host, with the host filled in.
	got := list[0].Machines
	if got[0].AgentID != a.ID || got[0].Host != "alpha" || got[0].State != "same" || got[0].CheckedAt != 5 ||
		got[1].AgentID != b.ID || got[1].Host != "beta" || got[1].State != "differs" || got[1].CheckedAt == 0 {
		t.Fatalf("machines: %+v", got)
	}
	// Without replace a row is updated in place and the others stay.
	if err := s.SetSavedSetupMachinesFor(uid, saved.ID, []SavedSetupMachine{{AgentID: b.ID, State: "left_out", Code: "offline"}}, false); err != nil {
		t.Fatal(err)
	}
	one, _, err := s.SavedSetupItemsFor(uid, saved.ID)
	if err != nil || len(one.Machines) != 2 || one.Machines[0].State != "same" || one.Machines[1].State != "left_out" || one.Machines[1].Code != "offline" {
		t.Fatalf("update: %+v %v", one.Machines, err)
	}
	// With replace the setup's other rows go first.
	if err := s.SetSavedSetupMachinesFor(uid, saved.ID, []SavedSetupMachine{{AgentID: b.ID, State: "same"}}, true); err != nil {
		t.Fatal(err)
	}
	one, _, _ = s.SavedSetupItemsFor(uid, saved.ID)
	if len(one.Machines) != 1 || one.Machines[0].AgentID != b.ID || one.Machines[0].State != "same" || one.Machines[0].Code != "" {
		t.Fatalf("replace: %+v", one.Machines)
	}
	// A state outside the three is refused, another person's saved setup is not found.
	if err := s.SetSavedSetupMachinesFor(uid, saved.ID, []SavedSetupMachine{{AgentID: a.ID, State: "odd"}}, false); err == nil {
		t.Fatal("an unknown state was kept")
	}
	if err := s.SetSavedSetupMachinesFor(uid+1, saved.ID, nil, false); !errors.Is(err, ErrSavedSetupNotFound) {
		t.Fatalf("another person's saved setup: %v", err)
	}
	// Deleting the saved setup takes its rows with it.
	if err := s.DeleteSavedSetupFor(uid, saved.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRow(`SELECT count(*) FROM setup_saved_machines`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows left after delete: %d %v", n, err)
	}
}

func TestSavedSetupOfferedToNewMachinesIsOneAtATime(t *testing.T) {
	s, uid, a, b := softwareBatchFixture(t)
	work, err := s.SaveSetupFor(uid, "work", SetupBatchSource{Host: "alpha"}, []byte(`[]`), []byte(`[]`), false)
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.SaveSetupFor(uid, "other", SetupBatchSource{Host: "alpha"}, []byte(`[]`), []byte(`[]`), false)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetSavedSetupMachinesFor(uid, work.ID, []SavedSetupMachine{{AgentID: a.ID, State: "same"}}, false); err != nil {
		t.Fatal(err)
	}
	find := func(id string) SavedSetup {
		t.Helper()
		list, err := s.SavedSetupsFor(uid)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range list {
			if v.ID == id {
				return v
			}
		}
		t.Fatalf("saved setup %s is not listed", id)
		return SavedSetup{}
	}
	// Not offered: no machine list at all, and the list is empty rather than null.
	if v := find(work.ID); v.ForNewMachines || len(v.NewMachines) != 0 || v.NewMachines == nil {
		t.Fatalf("before: %+v", v)
	}
	if err := s.SetSavedSetupForNewMachinesFor(uid, work.ID, true); err != nil {
		t.Fatal(err)
	}
	// Offered: the enrolled machines with no comparison row (beta), not alpha.
	if v := find(work.ID); !v.ForNewMachines || len(v.NewMachines) != 1 || v.NewMachines[0].AgentID != b.ID || v.NewMachines[0].Host != "beta" {
		t.Fatalf("offered: %+v", v)
	}
	// Turning another on turns this one off.
	if err := s.SetSavedSetupForNewMachinesFor(uid, other.ID, true); err != nil {
		t.Fatal(err)
	}
	if v := find(work.ID); v.ForNewMachines || len(v.NewMachines) != 0 {
		t.Fatalf("work after another was turned on: %+v", v)
	}
	if v := find(other.ID); !v.ForNewMachines || len(v.NewMachines) != 2 {
		t.Fatalf("other: %+v", v)
	}
	// Once compared, a machine is no longer new; one saved setup is read the same way.
	if err := s.SetSavedSetupMachinesFor(uid, other.ID, []SavedSetupMachine{{AgentID: b.ID, State: "differs"}}, false); err != nil {
		t.Fatal(err)
	}
	one, _, err := s.SavedSetupItemsFor(uid, other.ID)
	if err != nil || len(one.NewMachines) != 1 || one.NewMachines[0].AgentID != a.ID {
		t.Fatalf("one: %+v %v", one.NewMachines, err)
	}
	// Turning it off leaves nothing on; nobody else's setup can be touched.
	if err := s.SetSavedSetupForNewMachinesFor(uid, other.ID, false); err != nil {
		t.Fatal(err)
	}
	if v := find(other.ID); v.ForNewMachines || len(v.NewMachines) != 0 {
		t.Fatalf("off: %+v", v)
	}
	if err := s.SetSavedSetupForNewMachinesFor(uid+1, other.ID, true); !errors.Is(err, ErrSavedSetupNotFound) {
		t.Fatalf("another person's saved setup: %v", err)
	}
	if err := s.SetSavedSetupForNewMachinesFor(uid, "nope", true); !errors.Is(err, ErrSavedSetupNotFound) {
		t.Fatalf("unknown id: %v", err)
	}
}

func TestSavedSetupsAreCappedPerAccount(t *testing.T) {
	s, uid, _, _ := softwareBatchFixture(t)
	src := SetupBatchSource{AgentID: "a", Host: "box", ReadAt: 42}
	for i := 0; i < SavedSetupMax; i++ {
		if _, err := s.SaveSetupFor(uid, "setup "+string(rune('A'+i/26))+string(rune('a'+i%26)), src, []byte(`[]`), []byte(`[]`), false); err != nil {
			t.Fatalf("save %d: %v", i, err)
		}
	}
	if _, err := s.SaveSetupFor(uid, "one more", src, []byte(`[]`), []byte(`[]`), false); !errors.Is(err, ErrSavedSetupLimit) {
		t.Fatalf("save past the limit: %v", err)
	}
	if _, err := s.SaveSetupFor(uid, "one more", src, []byte(`[]`), []byte(`[]`), true); !errors.Is(err, ErrSavedSetupLimit) {
		t.Fatalf("a new name with replace set is still a new setup: %v", err)
	}
	// Saving over one that exists is always allowed.
	if _, err := s.SaveSetupFor(uid, "setup Aa", src, []byte(`[{"content":"NEW"}]`), []byte(`[]`), true); err != nil {
		t.Fatalf("replace at the limit: %v", err)
	}
	list, err := s.SavedSetupsFor(uid)
	if err != nil || len(list) != SavedSetupMax {
		t.Fatalf("list: %d %v", len(list), err)
	}
	if err := s.DeleteSavedSetupFor(uid, list[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveSetupFor(uid, "one more", src, []byte(`[]`), []byte(`[]`), false); err != nil {
		t.Fatalf("save after a delete: %v", err)
	}
}

func TestSavedSetupIsRenamed(t *testing.T) {
	s, uid, a, _ := softwareBatchFixture(t)
	save := func(name string) SavedSetup {
		t.Helper()
		v, err := s.SaveSetupFor(uid, name, SetupBatchSource{Host: "box", ReadAt: 42}, []byte(`[{"content":"TEXT"}]`), []byte(`[]`), false)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	work, home := save("work"), save("home")
	// Different dates, so the list has one order a rename could disturb.
	for id, at := range map[string]int64{work.ID: 1000, home.ID: 2000} {
		if _, err := s.db.Exec(`UPDATE setup_saved SET updated_at=? WHERE id=?`, at, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SetSavedSetupMachinesFor(uid, work.ID, []SavedSetupMachine{{AgentID: a.ID, State: "differs"}}, false); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSavedSetupForNewMachinesFor(uid, work.ID, true); err != nil {
		t.Fatal(err)
	}
	before, items, err := s.SavedSetupItemsFor(uid, work.ID)
	if err != nil {
		t.Fatal(err)
	}
	// The exact present name, another case of it, then a new one with spaces around it.
	for _, name := range []string{"work", "Work", "  office "} {
		if err := s.RenameSavedSetupFor(uid, work.ID, name); err != nil {
			t.Fatalf("rename to %q: %v", name, err)
		}
	}
	after, kept, err := s.SavedSetupItemsFor(uid, work.ID)
	if err != nil || after.Name != "office" || after.UpdatedAt != 1000 {
		t.Fatalf("after: %+v %v", after, err)
	}
	list, err := s.SavedSetupsFor(uid)
	if err != nil || len(list) != 2 || list[0].ID != home.ID || list[1].ID != work.ID {
		t.Fatalf("the rename moved it in the list: %+v %v", list, err)
	}
	after.Name = before.Name
	if !reflect.DeepEqual(after, before) || !bytes.Equal(kept, items) {
		t.Fatalf("more than the name changed: %+v, was %+v", after, before)
	}
	for name, want := range map[string]error{"HOME": ErrSavedSetupExists, "  ": ErrSavedSetupName, strings.Repeat("a", 65): ErrSavedSetupName} {
		if err := s.RenameSavedSetupFor(uid, work.ID, name); !errors.Is(err, want) {
			t.Fatalf("rename to %q: %v", name, err)
		}
	}
	if err := s.RenameSavedSetupFor(uid+1, work.ID, "theirs"); !errors.Is(err, ErrSavedSetupNotFound) {
		t.Fatalf("another person's rename: %v", err)
	}
}
