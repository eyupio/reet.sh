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
