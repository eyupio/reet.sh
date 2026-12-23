package store

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/ref"
)

// A list's Add all puts every skill it holds into the library with the status
// the person chose, Active or Archived.
func TestAddListToShelfUsesStatus(t *testing.T) {
	for _, status := range []string{SkillActive, SkillArchived} {
		t.Run(status, func(t *testing.T) {
			s := newStore(t)
			ownerUser, err := s.CreateUser("lists-owner@example.com", "owner", "owner", "hash")
			if err != nil {
				t.Fatal(err)
			}
			readerUser, err := s.CreateUser("lists-reader@example.com", "reader", "member", "hash")
			if err != nil {
				t.Fatal(err)
			}
			owner, reader := ownerUser.ID, readerUser.ID
			list, err := s.CreateList(owner, "Picks", "", "private")
			if err != nil {
				t.Fatal(err)
			}
			for _, id := range []string{"a/b/one", "a/b/two"} {
				r, err := ref.Parse(id)
				if err != nil {
					t.Fatal(err)
				}
				if _, err = s.UpsertFor(owner, r, Patch{}); err != nil {
					t.Fatal(err)
				}
				if err = s.AddListSkill(list.ID, id, "", owner); err != nil {
					t.Fatal(err)
				}
			}
			n, err := s.AddListToShelf(reader, list.ID, status)
			if err != nil || n != 2 {
				t.Fatalf("added %d: %v", n, err)
			}
			items, err := s.LibraryFor(reader)
			if err != nil {
				t.Fatal(err)
			}
			if len(items) != 2 {
				t.Fatalf("library: %+v", items)
			}
			for _, it := range items {
				if it.Status != status {
					t.Fatalf("%s landed %s, want %s", it.Name, it.Status, status)
				}
			}
		})
	}
	s := newStore(t)
	owner, err := s.DefaultOwner()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddListToShelf(owner, 1, "to_test"); err == nil {
		t.Fatal("an unknown status was accepted")
	}
}

// A skill added straight into Archived is made Archived in the transaction
// that adds it: if archiving fails, nothing is left behind, Active or
// otherwise, and a skill added Archived never has a grace period in which
// machines would be sent it as Active.
func TestAddArchivedIsOneTransaction(t *testing.T) {
	s := newStore(t)
	ownerUser, err := s.CreateUser("atomic-owner@example.com", "owner", "owner", "hash")
	if err != nil {
		t.Fatal(err)
	}
	readerUser, err := s.CreateUser("atomic-reader@example.com", "reader", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	owner, reader := ownerUser.ID, readerUser.ID
	list, err := s.CreateList(owner, "Picks", "", "private")
	if err != nil {
		t.Fatal(err)
	}
	r, err := ref.Parse("a/b/fresh")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.UpsertFor(owner, r, Patch{}); err != nil {
		t.Fatal(err)
	}
	if err = s.AddListSkill(list.ID, r.ID, "", owner); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`CREATE TRIGGER test_refuse_archive BEFORE UPDATE OF status ON library_items WHEN NEW.status='archived' BEGIN SELECT RAISE(ABORT,'refused'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err = s.AddListToShelf(reader, list.ID, SkillArchived); err == nil {
		t.Fatal("the refused archive was not reported")
	}
	if items, err := s.LibraryFor(reader); err != nil || len(items) != 0 {
		t.Fatalf("a half-added skill was left behind: %+v %v", items, err)
	}
	if _, err = s.db.Exec(`DROP TRIGGER test_refuse_archive`); err != nil {
		t.Fatal(err)
	}
	if n, err := s.AddListToShelf(reader, list.ID, SkillArchived); err != nil || n != 1 {
		t.Fatalf("added %d: %v", n, err)
	}
	var status, prev string
	if err = s.db.QueryRow(`SELECT i.status,i.prev_status FROM library_items i JOIN library_aliases a ON a.user_id=i.user_id AND a.item_id=i.id WHERE a.user_id=? AND a.kind='shelf' AND a.reference=?`, reader, r.ID).Scan(&status, &prev); err != nil {
		t.Fatal(err)
	}
	if status != SkillArchived || prev != "" {
		t.Fatalf("status %q, previous %q", status, prev)
	}
}

// AddRefsToShelf is the loop Add all uses, for refs that are not on a list here: it adds each one the library does not
// have, counts the ones whose name the library already has under another source as skipped, and says nothing of those
// already on the shelf.
func TestListImportAddRefsToShelfCountsAddedAndSkipped(t *testing.T) {
	s := newStore(t)
	u, err := s.CreateUser("refs@example.com", "refs", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	parse := func(id string) ref.Ref {
		t.Helper()
		r, err := ref.Parse(id)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	have := parse("a/b/have")
	if _, err = s.UpsertFor(u.ID, have, Patch{}); err != nil {
		t.Fatal(err)
	}
	items := []ref.Ref{have, parse("a/b/new"), parse("c/d/new-two"), parse("c/d/have")}
	added, skipped, err := s.AddRefsToShelf(u.ID, items, SkillArchived)
	if err != nil || added != 2 || skipped != 1 {
		t.Fatalf("added %d, skipped %d: %v", added, skipped, err)
	}
	lib, err := s.LibraryFor(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	status := map[string]string{}
	for _, it := range lib {
		status[it.Name] = it.Status
	}
	if len(status) != 3 || status["new"] != SkillArchived || status["new-two"] != SkillArchived {
		t.Fatalf("library: %v", status)
	}
	// Again: everything that could be added is on the shelf, and the name that was taken still is.
	if added, skipped, err = s.AddRefsToShelf(u.ID, items, SkillActive); err != nil || added != 0 || skipped != 1 {
		t.Fatalf("second add: added %d, skipped %d: %v", added, skipped, err)
	}
	if _, _, err = s.AddRefsToShelf(u.ID, items, "to_test"); err == nil {
		t.Fatal("an unknown status was accepted")
	}
}

func TestListImportShelfHasAnswersForTheIdsAsked(t *testing.T) {
	s := newStore(t)
	u, err := s.CreateUser("shelf@example.com", "shelf", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.CreateUser("shelf-other@example.com", "other", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"a/b/one", "a/b/two"} {
		r, _ := ref.Parse(id)
		if _, err = s.UpsertFor(u.ID, r, Patch{}); err != nil {
			t.Fatal(err)
		}
	}
	r, _ := ref.Parse("a/b/three")
	if _, err = s.UpsertFor(other.ID, r, Patch{}); err != nil {
		t.Fatal(err)
	}
	got, err := s.ShelfHas(u.ID, []string{"a/b/one", "a/b/three", "a/b/none"})
	if err != nil || len(got) != 1 || !got["a/b/one"] {
		t.Fatalf("%v %v", got, err)
	}
	if got, err = s.ShelfHas(u.ID, nil); err != nil || len(got) != 0 {
		t.Fatalf("no ids: %v %v", got, err)
	}
}

func TestListImportListIDBySlug(t *testing.T) {
	s := newStore(t)
	u, err := s.CreateUser("slug@example.com", "slug", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.CreateList(u.ID, "Design picks", "", "personal")
	if err != nil || list.Slug == "" {
		t.Fatalf("%+v %v", list, err)
	}
	// Whoever may read it is not this function's question: a personal list is found too.
	if id, err := s.ListIDBySlug(list.Slug); err != nil || id != list.ID {
		t.Fatalf("%d %v", id, err)
	}
	for _, slug := range []string{"no-such-list", ""} {
		if _, err := s.ListIDBySlug(slug); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%q: %v", slug, err)
		}
	}
}

// listOf makes an owner's list holding the named skills, in that order.
func listOf(t *testing.T, s *Store, ids ...string) (int64, int64) {
	t.Helper()
	u, err := s.CreateUser("order-owner@example.com", "owner", "owner", "hash")
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.CreateList(u.ID, "Picks", "", "private")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		r, err := ref.Parse(id)
		if err != nil {
			t.Fatal(err)
		}
		if err = s.EnsureSkill(r); err != nil {
			t.Fatal(err)
		}
		if err = s.AddListSkill(list.ID, id, "", u.ID); err != nil {
			t.Fatal(err)
		}
	}
	return u.ID, list.ID
}

func wantListOrder(t *testing.T, s *Store, listID int64, want ...string) {
	t.Helper()
	skills, err := s.listSkills(listID)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, k := range skills {
		got = append(got, k.ID)
		if k.AddedAt == 0 {
			t.Fatalf("%s has no added date", k.ID)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("list reads %v, want %v", got, want)
	}
}

func TestSetListOrder(t *testing.T) {
	s := newStore(t)
	a, b, c, h := "o/r/a", "o/r/b", "o/r/c", "o/r/h"
	_, list := listOf(t, s, a, h, b, c)
	hide := func(hidden int) {
		if _, err := s.db.Exec(`UPDATE skills SET hidden=? WHERE id=?`, hidden, h); err != nil {
			t.Fatal(err)
		}
	}
	hide(1)
	if err := s.SetListOrder(list, []string{c, a, b}); err != nil {
		t.Fatal(err)
	}
	wantListOrder(t, s, list, c, a, b)
	for name, ids := range map[string][]string{
		"missing": {a, b}, "extra": {a, b, c, "o/r/x"}, "repeated": {a, a, b}, "hidden": {a, b, h},
	} {
		if err := s.SetListOrder(list, ids); !errors.Is(err, ErrListChanged) {
			t.Fatalf("%s: %v", name, err)
		}
		wantListOrder(t, s, list, c, a, b)
	}
	hide(0)
	wantListOrder(t, s, list, c, a, b, h)
}

func TestRemoveSeveralListSkills(t *testing.T) {
	s := newStore(t)
	a, b, c := "o/r/a", "o/r/b", "o/r/c"
	_, list := listOf(t, s, a, b, c)
	if err := s.RemoveListSkill(list, a, "o/r/x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an id not on the list: %v", err)
	}
	wantListOrder(t, s, list, a, b, c)
	if err := s.RemoveListSkill(list, a, c); err != nil {
		t.Fatal(err)
	}
	wantListOrder(t, s, list, b)
}

func TestAddSomeOfAListToTheShelf(t *testing.T) {
	s := newStore(t)
	a, b, c := "o/r/a", "o/r/b", "o/r/c"
	user, list := listOf(t, s, a, b, c)
	if n, err := s.AddListToShelf(user, list, SkillActive, a, "o/r/x"); !errors.Is(err, ErrNotFound) || n != 0 {
		t.Fatalf("an id not on the list: %d %v", n, err)
	}
	if have, err := s.ShelfHas(user, []string{a, b, c}); err != nil || len(have) != 0 {
		t.Fatalf("a refused add added: %v %v", have, err)
	}
	if n, err := s.AddListToShelf(user, list, SkillActive, a, c, a); err != nil || n != 2 {
		t.Fatalf("added %d: %v", n, err)
	}
	if have, err := s.ShelfHas(user, []string{a, b, c}); err != nil || !have[a] || have[b] || !have[c] {
		t.Fatalf("shelf: %v %v", have, err)
	}
}

// A skill deleted from the library keeps its shelf row until the purge, so a list offers it again and adding it from
// the list, or from an imported one, brings it back as adding it anywhere else does.
func TestAddingADeletedSkillFromAListBringsItBack(t *testing.T) {
	const id = "vercel-labs/skills/find-skills"
	for _, late := range []bool{false, true} {
		for _, status := range []string{SkillActive, SkillArchived} {
			s := newStore(t)
			user, list := listOf(t, s, id)
			item := importedItem(t, s, user, id)
			if _, err := s.SetSkillContentFor(user, item.id, contentFiles("find-skills", "Find."), PrivateSkillOrigin{Kind: "original"}); err != nil {
				t.Fatal(err)
			}
			// Machines were told to take it off long enough ago to have done it.
			deletedAt := time.Now().Add(-2 * SkillGrace)
			if late {
				deletedAt = time.Now().Add(-SkillUndoWindow - time.Second)
			}
			if err := s.DeleteSkillsFor(user, []string{item.id}, false, deletedAt); err != nil {
				t.Fatal(err)
			}
			if have, err := s.ShelfHas(user, []string{id}); err != nil || have[id] {
				t.Fatalf("a deleted skill reads as in the library: %v %v", have, err)
			}
			if n, err := s.AddListToShelf(user, list, status, id); err != nil || n != 1 {
				t.Fatalf("late=%v %s: added %d: %v", late, status, n, err)
			}
			if have, err := s.ShelfHas(user, []string{id}); err != nil || !have[id] {
				t.Fatalf("the skill added again is not in the library: %v %v", have, err)
			}
			var live []skillStateRow
			for _, r := range skillStatesNamed(t, s, user, "find-skills") {
				if r.deletedAt == 0 {
					live = append(live, r)
				}
			}
			if len(live) != 1 || live[0].status != status {
				t.Fatalf("late=%v %s: library %+v", late, status, live)
			}
			if !late && (live[0].id != item.id || live[0].revision == "") {
				t.Fatalf("inside the window the same skill comes back with its copy: %+v", live[0])
			}
			// One added as Archived is never sent to a machine as Active, not even for the grace period.
			if active, _ := desiredNames(desiredAt(t, s, user, time.Now())); status == SkillArchived && len(active) != 0 {
				t.Fatalf("late=%v: machines were told to install %v", late, active)
			}
			if n, err := s.AddListToShelf(user, list, status); err != nil || n != 0 {
				t.Fatalf("a skill that is there was added again: %d %v", n, err)
			}
		}
	}
}

// Its name may have been taken since: then it stays deleted, and is counted as left out.
func TestAddingADeletedSkillWhoseNameIsTaken(t *testing.T) {
	s := newStore(t)
	const id = "vercel-labs/skills/find-skills"
	user, _ := listOf(t, s, id)
	item := importedItem(t, s, user, id)
	if err := s.DeleteSkillsFor(user, []string{item.id}, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddFor(user, mustRef(t, "a/b/find-skills"), Patch{}); err != nil {
		t.Fatal(err)
	}
	if added, skipped, err := s.AddRefsToShelf(user, []ref.Ref{mustRef(t, id)}, SkillActive); err != nil || added != 0 || skipped != 1 {
		t.Fatalf("added %d, skipped %d: %v", added, skipped, err)
	}
}

// A list does not show a written skill that is a draft again or was deleted from Write a skill, so Add all leaves it
// where it is.
func TestAddAllLeavesOutWhatTheListDoesNotShow(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	savedWrittenSkill(t, s, uid, "demo", true)
	public, err := ref.ParseAt("https://reet.example.com/writer/demo", "reet.example.com")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.AddFor(uid, public, Patch{}); err != nil {
		t.Fatal(err)
	}
	list, err := s.CreateList(uid, "Picks", "", "private")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.AddListSkill(list.ID, public.ID, "", uid); err != nil {
		t.Fatal(err)
	}
	if err = s.DeleteHostedSkill(uid, "demo", public.ID); err != nil {
		t.Fatal(err)
	}
	if n, err := s.AddListToShelf(uid, list.ID, SkillActive); err != nil || n != 0 {
		t.Fatalf("added %d: %v", n, err)
	}
	if r := skillStateNamed(t, s, uid, "demo"); r.deletedAt == 0 {
		t.Fatalf("Add all brought back a skill the list does not show: %+v", r)
	}
}
