package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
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
	// With replace the other machines' answers no longer hold, and have no date.
	if err := s.SetSavedSetupMachinesFor(uid, saved.ID, []SavedSetupMachine{{AgentID: b.ID, State: "same"}}, true); err != nil {
		t.Fatal(err)
	}
	one, _, _ = s.SavedSetupItemsFor(uid, saved.ID)
	if len(one.Machines) != 2 || one.Machines[0].Code != SavedSetupSavedOver || one.Machines[0].CheckedAt != 0 || one.Machines[1].AgentID != b.ID || one.Machines[1].State != "same" || one.Machines[1].Code != "" {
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

// A copy or an undo that may have changed a machine takes away what every
// saved setup of that person remembered of it, dated then. Nothing else does.
func TestACopyThatMayHaveChangedAMachineEndsWhatIsRememberedOfIt(t *testing.T) {
	s, uid, a, b := softwareBatchFixture(t)
	other, err := s.CreateUser("other@example.com", "Other", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	save := func(uid int64, name string) SavedSetup {
		t.Helper()
		saved, err := s.SaveSetupFor(uid, name, SetupBatchSource{Host: "source-host"}, []byte(`[]`), []byte(`[]`), false)
		if err != nil {
			t.Fatal(err)
		}
		return saved
	}
	work, writing, unread, theirs := save(uid, "work"), save(uid, "writing"), save(uid, "never compared"), save(other.ID, "work")
	if err := s.SetSavedSetupForNewMachinesFor(uid, unread.ID, true); err != nil {
		t.Fatal(err)
	}
	batches := 0
	start := func(t *testing.T) SetupBatch {
		t.Helper()
		batches++
		batch := setupBatch(t, s, uid, fmt.Sprintf("setup_request_1%03d", batches), setupMember(0, a), setupMember(1, b))
		if _, err := s.SetupBatchMemberStart(uid, batch.ID, 0); err != nil {
			t.Fatal(err)
		}
		return batch
	}
	end := func(t *testing.T, batch SetupBatch, state, code string) {
		t.Helper()
		journal := ""
		if state == SoftwareMemberApplied {
			journal = "restore-1"
		}
		if err := s.SetSetupBatchMemberState(uid, batch.ID, 0, state, code, journal); err != nil {
			t.Fatal(err)
		}
	}
	abandon := func(t *testing.T, batch SetupBatch) {
		t.Helper()
		if _, err := s.AbandonSetupBatch(uid, batch.ID); err != nil {
			t.Fatal(err)
		}
	}
	// What each case does to machine a before the machines are compared, and after.
	type step func(*testing.T, SetupBatch)
	ends := func(state, code string) step {
		return func(t *testing.T, batch SetupBatch) { end(t, batch, state, code) }
	}
	none := func(*testing.T, SetupBatch) {}
	for _, tc := range []struct {
		name          string
		before, after step
		changed       bool
	}{
		{"applied", none, ends(SoftwareMemberApplied, ""), true},
		{"failed on the machine", none, ends(SoftwareMemberFailed, "write_failed"), true},
		{"failed with its answer lost", none, ends(SoftwareMemberFailed, "connection_lost"), true},
		{"skipped after its answer was lost", ends(SoftwareMemberFailed, "timed_out"), func(t *testing.T, batch SetupBatch) {
			if err := s.SkipSetupBatchMember(uid, batch.ID, 0); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"abandoned after its answer was lost", ends(SoftwareMemberFailed, "connection_lost"), abandon, true},
		{"expired after its answer was lost", ends(SoftwareMemberFailed, "connection_lost"), func(t *testing.T, batch SetupBatch) {
			if _, err := s.PurgeSetupBatchContent(now() + SetupBatchContentTTL + 1); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"undone", ends(SoftwareMemberApplied, ""), func(t *testing.T, batch SetupBatch) {
			if err := s.SetSetupBatchMemberUndone(uid, batch.ID, 0); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"undone in part", ends(SoftwareMemberApplied, ""), func(t *testing.T, batch SetupBatch) {
			if err := s.SetupBatchMemberMayHaveChanged(uid, batch.ID, 0); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"left running when the controller stopped", none, func(t *testing.T, batch SetupBatch) {
			if _, err := s.ResumeSetupBatches(); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"not connected", none, ends(SoftwareMemberSkipped, "offline"), false},
		{"never sent: its text is gone", none, ends(SoftwareMemberFailed, "content_expired"), false},
		{"never sent: an older reet", none, ends(SoftwareMemberFailed, "apply_unsupported"), false},
		{"skipped after a failure that was dealt with", ends(SoftwareMemberFailed, "changed"), func(t *testing.T, batch SetupBatch) {
			if err := s.SkipSetupBatchMember(uid, batch.ID, 0); err != nil {
				t.Fatal(err)
			}
		}, false},
		{"abandoned after a failure that was dealt with", ends(SoftwareMemberFailed, "changed"), abandon, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			batch := start(t)
			tc.before(t, batch)
			rows := []SavedSetupMachine{{AgentID: a.ID, State: "same", CheckedAt: 5}, {AgentID: b.ID, State: "differs", CheckedAt: 5}}
			for _, saved := range []SavedSetup{work, writing, theirs} {
				owner := uid
				if saved.ID == theirs.ID {
					owner = other.ID
				}
				if err := s.SetSavedSetupMachinesFor(owner, saved.ID, rows, true); err != nil {
					t.Fatal(err)
				}
			}
			began := now()
			tc.after(t, batch)
			list, err := s.SavedSetupsFor(uid)
			if err != nil || len(list) != 3 {
				t.Fatalf("list: %+v %v", list, err)
			}
			for _, saved := range list {
				if saved.ID == unread.ID {
					if len(saved.Machines) != 0 || len(saved.NewMachines) != 2 {
						t.Errorf("a setup that was never compared: %+v, new to it %+v", saved.Machines, saved.NewMachines)
					}
					continue
				}
				if len(saved.Machines) != 2 {
					t.Fatalf("%s: %+v", saved.Name, saved.Machines)
				}
				first, second := saved.Machines[0], saved.Machines[1]
				if tc.changed && (first.State != "left_out" || first.Code != SavedSetupFilesChanged || first.CheckedAt < began) {
					t.Errorf("%s still says of the machine the copy went to: %+v", saved.Name, first)
				}
				if !tc.changed && (first.State != "same" || first.CheckedAt != 5) {
					t.Errorf("%s lost its answer for a machine nothing changed: %+v", saved.Name, first)
				}
				if second.State != "differs" || second.CheckedAt != 5 {
					t.Errorf("%s lost its answer for the machine the copy did not reach: %+v", saved.Name, second)
				}
			}
			var kept int
			if err := s.db.QueryRow(`SELECT COUNT(*) FROM setup_saved_machines WHERE user_id=? AND checked_at=5`, other.ID).Scan(&kept); err != nil || kept != 2 {
				t.Errorf("another person's answers: %d of 2 kept, %v", kept, err)
			}
			if got, _ := s.SetupBatchFor(uid, batch.ID); got.State != SoftwareBatchDone && got.State != SoftwareBatchAbandoned {
				if got.Members[0].State == SoftwareMemberRunning {
					end(t, got, SoftwareMemberSkipped, "offline")
				}
				abandon(t, got)
			}
		})
	}
}

// Comparisons and copies overlap. The answer kept is the one that looked last,
// whichever is written last.
func TestALateComparisonDoesNotReplaceANewerAnswer(t *testing.T) {
	s, uid, a, b := softwareBatchFixture(t)
	saved, err := s.SaveSetupFor(uid, "work", SetupBatchSource{Host: "source-host"}, []byte(`[]`), []byte(`[]`), false)
	if err != nil {
		t.Fatal(err)
	}
	answer := func(state string, at int64) {
		t.Helper()
		if err := s.SetSavedSetupMachinesFor(uid, saved.ID, []SavedSetupMachine{{AgentID: a.ID, State: state, CheckedAt: at}}, false); err != nil {
			t.Fatal(err)
		}
	}
	kept := func() SavedSetupMachine {
		t.Helper()
		got, _, err := s.SavedSetupItemsFor(uid, saved.ID)
		if err != nil || len(got.Machines) != 1 {
			t.Fatalf("machines: %+v %v", got.Machines, err)
		}
		return got.Machines[0]
	}
	answer("same", 20)
	answer("differs", 10)
	if m := kept(); m.State != "same" || m.CheckedAt != 20 {
		t.Errorf("a comparison that began first and answered last: %+v", m)
	}
	answer("differs", 20)
	if m := kept(); m.State != "differs" {
		t.Errorf("a comparison as new as the answer kept: %+v", m)
	}

	// A clock that stepped back leaves answers dated later than now. They give way, or nothing would be remembered until
	// the clock caught up.
	answer("same", now()+3_600_000)
	answer("differs", 0)
	if m := kept(); m.State != "differs" || m.CheckedAt > now() {
		t.Errorf("an answer dated later than now was kept over a new one: %+v", m)
	}

	// One that began before a copy finished cannot say how the machine is now.
	began := now()
	batch := setupBatch(t, s, uid, "setup_request_0200", setupMember(0, a), setupMember(1, b))
	if _, err := s.SetupBatchMemberStart(uid, batch.ID, 0); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond) // the dates are in milliseconds
	if err := s.SetSetupBatchMemberState(uid, batch.ID, 0, SoftwareMemberApplied, "", "restore-1"); err != nil {
		t.Fatal(err)
	}
	answer("differs", began)
	if m := kept(); m.State != "left_out" || m.Code != SavedSetupFilesChanged {
		t.Errorf("a comparison from before the copy: %+v", m)
	}
	answer("same", now())
	if m := kept(); m.State != "same" || m.Code != "" {
		t.Errorf("a comparison from after the copy: %+v", m)
	}
}
