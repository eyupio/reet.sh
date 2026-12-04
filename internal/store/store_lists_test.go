package store

import (
	"errors"
	"testing"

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
