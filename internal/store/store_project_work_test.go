package store

import (
	"errors"
	"reflect"
	"testing"
)

func TestProjectWorkIsPutListedReplacedAndDeleted(t *testing.T) {
	s := newStore(t)
	uid, other := projectUser(t, s, "work"), projectUser(t, s, "other-work")
	w := WorkItem{ProjectID: "fp-site", Host: "studio-id", Dir: "/home/u/site", VM: "vm-1", Branch: "reet/vm-vm-1", Files: 2, Names: []string{"a.go", "b.go"}}
	if err := s.PutProjectWorkFor(uid, w); err != nil {
		t.Fatal(err)
	}
	list, err := s.ProjectWorkFor(uid)
	if err != nil || len(list) != 1 {
		t.Fatalf("listed %+v, %v", list, err)
	}
	got := list[0]
	if got.ID != "studio-id/vm-1" || got.CreatedAt == 0 {
		t.Fatalf("the item: %+v", got)
	}
	w.ID, w.CreatedAt = got.ID, got.CreatedAt
	if !reflect.DeepEqual(got, w) {
		t.Fatalf("read back %+v, want %+v", got, w)
	}
	if one, err := s.ProjectWorkItemFor(uid, got.ID); err != nil || !reflect.DeepEqual(one, w) {
		t.Fatalf("read one %+v, %v", one, err)
	}
	if list, err := s.ProjectWorkFor(other); err != nil || len(list) != 0 {
		t.Fatalf("another account sees %+v, %v", list, err)
	}
	if _, err := s.ProjectWorkItemFor(other, got.ID); !errors.Is(err, ErrProjectWorkNotFound) {
		t.Fatalf("another account reads it: %v", err)
	}

	// The same VM on the same machine is the same item: a later answer replaces it.
	if err := s.PutProjectWorkFor(uid, WorkItem{ProjectID: "fp-site", Host: "studio-id", Dir: "/home/u/site", VM: "vm-1", Failure: "It could not be read."}); err != nil {
		t.Fatal(err)
	}
	list, err = s.ProjectWorkFor(uid)
	if err != nil || len(list) != 1 || list[0].Failure != "It could not be read." || list[0].Branch != "" || list[0].Names != nil {
		t.Fatalf("after the replace %+v, %v", list, err)
	}

	if err := s.DeleteProjectWorkFor(uid, got.ID); err != nil {
		t.Fatal(err)
	}
	if list, err := s.ProjectWorkFor(uid); err != nil || len(list) != 0 {
		t.Fatalf("after the delete %+v, %v", list, err)
	}
	if err := s.DeleteProjectWorkFor(uid, got.ID); !errors.Is(err, ErrProjectWorkNotFound) {
		t.Fatalf("a second delete: %v", err)
	}
}

func TestProjectWorkGoesWithItsAccount(t *testing.T) {
	s := newStore(t)
	uid := projectUser(t, s, "work-gone")
	if err := s.PutProjectWorkFor(uid, WorkItem{ProjectID: "fp", Host: "h", Dir: "/home/u/site", VM: "vm-1", Patch: "/home/u/site.reet-vm-vm-1.patch", Files: 1}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteUser(uid); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM project_work`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d items left, %v", n, err)
	}
}
