package store

import "testing"

func TestRestoreKeepsArchivedSkillsArchived(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	if _, err := s.AddWithStatusFor(uid, mustRef(t, "vercel-labs/skills/find-skills"), Patch{}, SkillArchived); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddFor(uid, mustRef(t, "anthropics/skills/pptx"), Patch{}); err != nil {
		t.Fatal(err)
	}
	snap, err := s.ExportFor(uid, false)
	if err != nil {
		t.Fatal(err)
	}
	s2 := newStore(t)
	uid2, _ := s2.DefaultOwner()
	skipped, err := s2.RestoreSnapshotFor(uid2, snap)
	got := map[string]string{}
	items, _ := s2.LibraryFor(uid2)
	for _, it := range items {
		got[it.Name] = it.Status
	}
	if err != nil || len(skipped) != 0 || got["find-skills"] != SkillArchived || got["pptx"] != SkillActive {
		t.Fatalf("skipped=%v err=%v statuses=%v", skipped, err, got)
	}
}

func TestRestoreSkipsASecondSkillOfTheSameName(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	snap := Snapshot{Version: 2, Skills: []Skill{
		{ID: "alpha/skills/review", Name: "review", SourceType: "github"},
		{ID: "beta/skills/review", Name: "review", SourceType: "github"},
	}}
	skipped, err := s.RestoreSnapshotFor(uid, snap)
	if err != nil || len(skipped) != 1 || skipped[0] != "beta/skills/review" {
		t.Fatalf("skipped=%v err=%v", skipped, err)
	}
	items, _ := s.LibraryFor(uid)
	if len(items) != 1 || len(items[0].Aliases) != 1 {
		t.Fatalf("items=%+v", items)
	}
}

func TestRestoreOfABackupWithoutStatusLeavesStatusAlone(t *testing.T) {
	for _, status := range []string{"", "parked"} {
		s := newStore(t)
		uid, _ := s.DefaultOwner()
		if _, err := s.AddWithStatusFor(uid, mustRef(t, "vercel-labs/skills/find-skills"), Patch{}, SkillArchived); err != nil {
			t.Fatal(err)
		}
		sk := Skill{ID: "vercel-labs/skills/find-skills", SourceType: "github", Status: status}
		if _, err := s.RestoreSnapshotFor(uid, Snapshot{Version: 2, Skills: []Skill{sk}}); err != nil {
			t.Fatal(err)
		}
		items, _ := s.LibraryFor(uid)
		if len(items) != 1 || items[0].Status != SkillArchived {
			t.Fatalf("status %q: %+v", status, items)
		}
	}
}
