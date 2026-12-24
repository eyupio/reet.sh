package store

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/ref"
)

// A save says which version its text is based on. Text saved since is never replaced without a word, and nothing that
// was not a change of the text counts as one.
func TestASaveNeverReplacesTextItHasNotSeen(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	if err := s.ClaimPublishingUsername(uid, "writer"); err != nil {
		t.Fatal(err)
	}
	held := func(want string) HostedSkill {
		t.Helper()
		all, err := s.HostedSkillsFor(uid)
		if err != nil || len(all) != 1 || !strings.Contains(all[0].Content, want) {
			t.Fatalf("want %q, held %+v %v", want, all, err)
		}
		return all[0]
	}
	on := func(base int64, body string, public bool) error {
		sk := draftFixture("tidy", body, SkillArchived)
		sk.UpdatedAt, sk.Published = base, public
		_, err := s.SaveHostedSkill(uid, sk)
		return err
	}
	fresh := func(body string) error {
		sk := draftFixture("tidy", body, SkillArchived)
		sk.New = true
		_, err := s.SaveHostedSkill(uid, sk)
		return err
	}
	if err := fresh("One"); err != nil {
		t.Fatal(err)
	}
	first := held("One").UpdatedAt
	if err := on(first, "Two", false); err != nil {
		t.Fatal(err)
	}
	second := held("Two").UpdatedAt
	if second <= first {
		t.Fatalf("the same version for another text: %d then %d", first, second)
	}
	if err := on(first, "Three", false); !errors.Is(err, ErrHostedChanged) {
		t.Errorf("based on the first version: %v", err)
	}
	if err := fresh("Three"); !errors.Is(err, ErrHostedNameTaken) {
		t.Errorf("a new skill took a name in use: %v", err)
	}
	// Sent again because the answer was lost: it is that save, and no newer version.
	for _, again := range []error{on(first, "Two", false), fresh("Two")} {
		if again != nil {
			t.Errorf("the same save again: %v", again)
		}
	}
	if got := held("Two").UpdatedAt; got != second {
		t.Errorf("the same text became version %d, was %d", got, second)
	}
	// The public page is part of the version.
	item := held("Two").ItemID
	out, err := s.PublishSkillFor(uid, item, true)
	if err != nil || out.Before != second || out.UpdatedAt <= second || held("Two").UpdatedAt != out.UpdatedAt {
		t.Errorf("published: %+v %v", out, err)
	}
	if same, err := s.PublishSkillFor(uid, item, true); err != nil || same.Before != same.UpdatedAt || held("Two").UpdatedAt != out.UpdatedAt {
		t.Errorf("published again: %+v %v", same, err)
	}
	if err := on(second, "Two", false); !errors.Is(err, ErrHostedChanged) {
		t.Errorf("an old draft took the page down: %v", err)
	}
	if err := on(held("Two").UpdatedAt, "Three", true); err != nil {
		t.Error(err)
	}
	// A client that says nothing is served as it was.
	if err := on(0, "Four", true); err != nil {
		t.Error(err)
	}
	held("Four")
}

func TestARenameIsBasedOnAVersionToo(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	first := mustSaveHosted(t, s, uid, draftFixture("tidy", "One", SkillArchived))
	second := mustSaveHosted(t, s, uid, draftFixture("tidy", "Two", SkillArchived))
	if _, err := s.RenameHostedSkill(uid, "tidy", "neat", ref.Ref{}, ref.Ref{}, first.UpdatedAt); !errors.Is(err, ErrHostedChanged) {
		t.Fatalf("renamed from the first version: %v", err)
	}
	renamed, err := s.RenameHostedSkill(uid, "tidy", "neat", ref.Ref{}, ref.Ref{}, second.UpdatedAt)
	if err != nil || renamed.UpdatedAt <= second.UpdatedAt {
		t.Fatalf("renamed: %+v %v", renamed, err)
	}
	// Deleted and not purged yet, there is no skill to rename: it would be listed under neither name, and then purged.
	if err := s.DeleteSkillsFor(uid, []string{renamed.ItemID}, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, base := range []int64{renamed.UpdatedAt, 0} {
		if again, err := s.RenameHostedSkill(uid, "neat", "neater", ref.Ref{}, ref.Ref{}, base); !errors.Is(err, ErrNotFound) {
			t.Errorf("a deleted skill was renamed on %d: %+v %v", base, again, err)
		}
	}
	if there, err := s.HostedSkillExists(uid, "neater"); err != nil || there {
		t.Errorf("the refused rename left a skill: %v %v", there, err)
	}
}

// A page from before versions renames without one and goes on with the version it had read: its next save is the words typed
// with the new name. A page that names its versions still learns of the rename, and the library has the time of it.
func TestARenameWithoutAVersionKeepsIt(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	read := mustSaveHosted(t, s, uid, draftFixture("tidy", "One", SkillArchived))
	entry := func() (at int64) {
		t.Helper()
		if err := s.db.QueryRow(`SELECT updated_at FROM library_items WHERE user_id=? AND id=?`, uid, read.ItemID).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	was := entry()
	renamed, err := s.RenameHostedSkill(uid, "tidy", "neat", ref.Ref{}, ref.Ref{}, 0)
	if err != nil || renamed.UpdatedAt != read.UpdatedAt || renamed.ItemID != read.ItemID {
		t.Fatalf("renamed: %+v %v, read at %d", renamed, err, read.UpdatedAt)
	}
	if all, err := s.HostedSkillsFor(uid); err != nil || len(all) != 1 || all[0].UpdatedAt != read.UpdatedAt || all[0].Slug != "neat" {
		t.Errorf("listed: %+v %v", all, err)
	}
	if now := entry(); now <= was {
		t.Errorf("the library entry's time stayed %d", now)
	}
	// Another tab has it by its old name.
	old := draftFixture("tidy", "Theirs", SkillArchived)
	old.UpdatedAt = read.UpdatedAt
	if _, err := s.SaveHostedSkill(uid, old); !errors.Is(err, ErrHostedChanged) {
		t.Errorf("a save under the old name: %v", err)
	}
	if _, err := s.RenameHostedSkill(uid, "tidy", "tidier", ref.Ref{}, ref.Ref{}, read.UpdatedAt); !errors.Is(err, ErrNotFound) {
		t.Errorf("a rename from the old name: %v", err)
	}
	words := draftFixture("neat", "Two", "")
	words.UpdatedAt = read.UpdatedAt
	saved, err := s.SaveHostedSkill(uid, words)
	if err != nil || !strings.Contains(saved.Content, "Two") || saved.UpdatedAt <= read.UpdatedAt {
		t.Errorf("the words after the rename: %+v %v", saved, err)
	}
	// From there on the version guards the words as ever.
	words.Content = strings.Replace(words.Content, "Two", "Three", 1)
	if _, err := s.SaveHostedSkill(uid, words); !errors.Is(err, ErrHostedChanged) {
		t.Errorf("saved on the version from before: %v", err)
	}
}

// The words of a save go to machines only when its page shows that they do. Shown off and switched on since, that is
// another version; shown on and switched off since, nothing goes anywhere and the answer says so.
func TestASaveNeverPutsWordsOnMachinesItsPageShowsItOff(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	held := mustSaveHosted(t, s, uid, draftFixture("tidy", "One", SkillArchived))
	turn := func(status string) {
		t.Helper()
		if err := s.SetSkillStatusFor(uid, []string{held.ItemID}, status, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	save := func(body, shown string, base int64) (HostedSkill, error) {
		sk := draftFixture("tidy", body, shown)
		sk.UpdatedAt = base
		return s.SaveHostedSkill(uid, sk)
	}
	turn(SkillActive)
	if got, err := save("Half a sent", SkillArchived, held.UpdatedAt); !errors.Is(err, ErrHostedChanged) {
		t.Errorf("half-written words went on the machines: %+v %v", got, err)
	}
	if all, err := s.HostedSkillsFor(uid); err != nil || len(all) != 1 || !strings.Contains(all[0].Content, "One") || all[0].UpdatedAt != held.UpdatedAt {
		t.Errorf("a refused save left %+v %v", all, err)
	}
	// The same words are there already, so nothing new goes: the answer says where they are.
	if got, err := save("One", SkillArchived, held.UpdatedAt); err != nil || got.Status != SkillActive {
		t.Errorf("the same words: %+v %v", got, err)
	}
	two, err := save("Two", SkillActive, held.UpdatedAt)
	if err != nil || two.Status != SkillActive {
		t.Fatalf("shown on: %+v %v", two, err)
	}
	turn(SkillArchived)
	three, err := save("Three", SkillActive, two.UpdatedAt)
	if err != nil || three.Status != SkillArchived {
		t.Fatalf("shown on, off by now: %+v %v", three, err)
	}
	// A client that names no version, or no status, is served as it was.
	turn(SkillActive)
	if _, err := save("Four", "", three.UpdatedAt); err != nil {
		t.Errorf("no status: %v", err)
	}
	if got, err := save("Five", SkillArchived, 0); err != nil || got.Status != SkillActive {
		t.Errorf("no version: %+v %v", got, err)
	}
}

// A save based on a version of a skill that has gone since is refused, and brings nothing back. Written as new, or by a
// client that says nothing, it is a draft of its own.
func TestASaveBringsNoSkillBackUnasked(t *testing.T) {
	for name, remove := range map[string]func(*Store, int64, HostedSkill) error{
		"deleted": func(s *Store, uid int64, sk HostedSkill) error { return s.DeleteHostedSkill(uid, sk.Slug, "") },
		"deleted, not purged": func(s *Store, uid int64, sk HostedSkill) error {
			return s.DeleteSkillsFor(uid, []string{sk.ItemID}, true, time.Now())
		},
		"renamed": func(s *Store, uid int64, sk HostedSkill) error {
			_, err := s.RenameHostedSkill(uid, sk.Slug, "neat", ref.Ref{}, ref.Ref{}, sk.UpdatedAt)
			return err
		},
	} {
		for _, fresh := range []bool{true, false} {
			s := newStore(t)
			uid, _ := s.DefaultOwner()
			if err := s.ClaimPublishingUsername(uid, "writer"); err != nil {
				t.Fatal(err)
			}
			public := draftFixture("tidy", "One", SkillActive)
			public.Published = true
			base := mustSaveHosted(t, s, uid, public)
			if err := remove(s, uid, base); err != nil {
				t.Fatal(name, err)
			}
			before, err := s.HostedSkillsFor(uid)
			if err != nil {
				t.Fatal(err)
			}
			for _, body := range []string{"One", "Two"} {
				sk := draftFixture("tidy", body, SkillArchived)
				sk.UpdatedAt, sk.Published = base.UpdatedAt, true
				if _, err := s.SaveHostedSkill(uid, sk); !errors.Is(err, ErrHostedChanged) {
					t.Errorf("%s, then saved with %q: %v", name, body, err)
				}
			}
			if after, err := s.HostedSkillsFor(uid); err != nil || !reflect.DeepEqual(after, before) {
				t.Errorf("%s: a refused save left %+v %v, want %+v", name, after, err, before)
			}
			if _, err := s.PublishedHostedSkill("writer", "tidy"); !errors.Is(err, ErrNotFound) {
				t.Errorf("%s: the public page came back: %v", name, err)
			}
			sk := draftFixture("tidy", "Three", SkillArchived)
			sk.New = fresh
			if again, err := s.SaveHostedSkill(uid, sk); err != nil || again.Status != SkillArchived || again.Published || !strings.Contains(again.Content, "Three") {
				t.Errorf("%s, written again with new %v: %+v %v", name, fresh, again, err)
			}
		}
	}
	// It is read by scripts too, and has to be true of a skill that is gone.
	if !strings.Contains(ErrHostedChanged.Error(), "changed, renamed or deleted") {
		t.Error(ErrHostedChanged)
	}
}

// Why a written skill has no copy is read by its person, whatever went wrong.
func TestWhyThereIsNoCopySaysWhatToDo(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	saved := mustSaveHosted(t, s, uid, draftFixture("tidy", "One", ""))
	saved.Files = map[string][]byte{"a:b.md": []byte("x")}
	_, err := s.hostedPrivateSource(uid, saved)
	if err == nil || err.Error() != "reet can't keep “a:b.md”: a name can't have : in it. Rename it, then save again." {
		t.Errorf("a refused name: %v", err)
	}
	stale := canonicalHostedFixture("tidy", "Other")
	if _, err = s.hostedPrivateSource(uid, stale); !errors.Is(err, ErrPrivateSkillConflict) || err.Error() != "reet could not make a copy of tidy to give your machines. Save it again, or try again in a few minutes." {
		t.Errorf("changed meanwhile: %v", err)
	}
	limit := privateSkillRevisionLimit
	privateSkillRevisionLimit = 1
	t.Cleanup(func() { privateSkillRevisionLimit = limit })
	full := mustSaveHosted(t, s, uid, draftFixture("other", "Two", ""))
	if _, err = s.hostedPrivateSource(uid, full); err == nil || !strings.Contains(err.Error(), "1024 skills, 1 saved version") || !strings.Contains(err.Error(), "Delete a written skill you no longer need") {
		t.Errorf("no room for a version: %v", err)
	}
}
