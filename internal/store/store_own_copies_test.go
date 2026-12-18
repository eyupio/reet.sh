package store

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/skillbundle"
)

// A dismissed own-folder copy is hidden only while its stored digest matches
// the current reported copy digest; a changed copy returns and Undo restores it.
func TestOwnCopyDismissalHidesUntilTheCopyDigestChanges(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	savedWrittenSkill(t, s, uid, "alpha", false)
	agent := reportAgent(t, s, uid, "elitebook")
	d1, d2 := strings.Repeat("a", 64), strings.Repeat("b", 64)
	report := func(d string) {
		t.Helper()
		reportOf(t, s, uid, agent, reportT0, SkillReportEntry{Folder: "~/.codex/skills", Name: "alpha", State: "failed", Digest: d, Detail: "Codex has its own copy", Reason: "differs"})
	}
	report(d1)
	m := syncMachineOf(t, s, uid, "elitebook", reportT0)
	if len(m.Failed) != 1 || m.Failed[0].Digest != d1 || m.Failed[0].Reason != "differs" || m.Failed[0].Folder != "~/.codex/skills" {
		t.Fatalf("reported failure: %+v", m)
	}
	if err := s.DismissOwnCopyFor(uid, agent, "~/.codex/skills", "alpha", d1, reportT0); err != nil {
		t.Fatal(err)
	}
	m = syncMachineOf(t, s, uid, "elitebook", reportT0)
	if m.State != "ok" || len(m.Failed) != 0 || len(m.Dismissed) != 1 || m.Dismissed[0].Digest != d1 || m.Dismissed[0].Reason != "differs" {
		t.Fatalf("dismissed: %+v", m)
	}
	// A new digest on the copy brings the failure back.
	report(d2)
	m = syncMachineOf(t, s, uid, "elitebook", reportT0)
	if m.State != "failed" || len(m.Failed) != 1 || m.Failed[0].Digest != d2 || len(m.Dismissed) != 0 {
		t.Fatalf("changed copy: %+v", m)
	}
	// The digest the person saw must still match; a stale dismissal is refused.
	var refused ErrOwnCopyRemovalRefused
	if err := s.DismissOwnCopyFor(uid, agent, "~/.codex/skills", "alpha", d1, reportT0); !errors.As(err, &refused) {
		t.Fatalf("a stale digest was dismissed: %v", err)
	}
	if err := s.DismissOwnCopyFor(uid, agent, "~/.codex/skills", "alpha", d2, reportT0); err != nil {
		t.Fatal(err)
	}
	if m = syncMachineOf(t, s, uid, "elitebook", reportT0); len(m.Failed) != 0 || len(m.Dismissed) != 1 {
		t.Fatalf("dismissed again: %+v", m)
	}
	if err := s.UndoDismissOwnCopyFor(uid, agent, "~/.codex/skills", "alpha"); err != nil {
		t.Fatal(err)
	}
	if m = syncMachineOf(t, s, uid, "elitebook", reportT0); len(m.Failed) != 1 || len(m.Dismissed) != 0 {
		t.Fatalf("undone: %+v", m)
	}
}

// A dismissed copy does not hide a stale managed copy once the library changes.
func TestOwnCopyDismissalStillReportsStaleManagedCopy(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	savedWrittenSkill(t, s, uid, "alpha", false)
	agent := reportAgent(t, s, uid, "elitebook")
	var itemID string
	if err := s.db.QueryRow(`SELECT id FROM library_items WHERE user_id=? AND lower(name)='alpha'`, uid).Scan(&itemID); err != nil {
		t.Fatal(err)
	}
	oldDigest := itemDigest(t, s, uid, itemID)
	d1 := strings.Repeat("a", 64)
	reportOf(t, s, uid, agent, reportT0,
		installedAt("alpha", oldDigest),
		SkillReportEntry{Folder: "~/.codex/skills", Name: "alpha", State: "failed", Digest: d1, Detail: "Codex has its own copy", Reason: "differs"})
	if err := s.DismissOwnCopyFor(uid, agent, "~/.codex/skills", "alpha", d1, reportT0); err != nil {
		t.Fatal(err)
	}
	m := syncMachineOf(t, s, uid, "elitebook", reportT0)
	if m.State != "ok" || len(m.Failed) != 0 || len(m.Dismissed) != 1 || len(m.Waiting) != 0 {
		t.Fatalf("before the library changed: %+v", m)
	}
	if _, err := s.SaveHostedSkill(uid, canonicalHostedFixture("alpha", "Written again")); err != nil {
		t.Fatal(err)
	}
	if itemDigest(t, s, uid, itemID) == oldDigest {
		t.Fatal("saving the skill did not change its revision")
	}
	m = syncMachineOf(t, s, uid, "elitebook", reportT0.Add(time.Second))
	if m.State != "installing" || len(m.Failed) != 0 || len(m.Dismissed) != 1 || !reflect.DeepEqual(m.Waiting, []string{"alpha"}) {
		t.Fatalf("after the library changed: %+v", m)
	}
}

// Read requests, forced removals and read results are kept per machine and
// handed over once; ordinary removals stay in their own queue.
func TestOwnCopyReadAndForceRemovalQueues(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	agent := reportAgent(t, s, uid, "elitebook")
	if err := s.RequestOwnCopyRemovalFor(uid, agent, "~/.codex/skills", "alpha", reportT0); err != nil {
		t.Fatal(err)
	}
	if err := s.RequestOwnCopyForceRemovalFor(uid, agent, "~/.codex/skills", "alpha", reportT0); err != nil {
		t.Fatal(err)
	}
	if err := s.RequestOwnCopyReadFor(uid, agent, "~/.pi/agent/skills", "alpha", reportT0); err != nil {
		t.Fatal(err)
	}
	plain, err := s.TakeOwnCopyRemovalsFor(uid, agent)
	if err != nil || !reflect.DeepEqual(plain, []OwnCopyRemoval{{Folder: "~/.codex/skills", Name: "alpha"}}) {
		t.Fatalf("plain removals: %+v %v", plain, err)
	}
	force, err := s.TakeOwnCopyForceRemovalsFor(uid, agent)
	if err != nil || len(force) != 1 || !force[0].Force || force[0].Name != "alpha" {
		t.Fatalf("force removals: %+v %v", force, err)
	}
	if again, _ := s.TakeOwnCopyForceRemovalsFor(uid, agent); len(again) != 0 {
		t.Fatalf("force removals handed over twice: %+v", again)
	}
	reads, err := s.TakeOwnCopyReadsFor(uid, agent)
	if err != nil || !reflect.DeepEqual(reads, []OwnCopyReadRequest{{Folder: "~/.pi/agent/skills", Name: "alpha"}}) {
		t.Fatalf("reads: %+v %v", reads, err)
	}
	if again, _ := s.TakeOwnCopyReadsFor(uid, agent); len(again) != 0 {
		t.Fatalf("reads handed over twice: %+v", again)
	}
	files := []skillbundle.ContentFile{{Path: "SKILL.md", Data: []byte("---\nname: alpha\ndescription: d\n---\n")}}
	m, err := skillbundle.FromContents(files)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RecordOwnCopyFilesFor(uid, agent, OwnCopyReadResult{Folder: "~/.pi/agent/skills", Name: "alpha", Digest: m.Digest, Files: files}, reportT0); err != nil {
		t.Fatal(err)
	}
	got, found, err := s.OwnCopyReadResultFor(uid, agent, "~/.pi/agent/skills", "alpha")
	if err != nil || !found || got.Digest != m.Digest || !reflect.DeepEqual(got.Files, files) {
		t.Fatalf("read result: %+v %v %v", got, found, err)
	}
	if err := s.ControlSyncAgent(uid, agent, "pause"); err != nil {
		t.Fatal(err)
	}
	var refused ErrOwnCopyRemovalRefused
	for _, err := range []error{
		s.RequestOwnCopyRemovalFor(uid, agent, "~/.codex/skills", "alpha", reportT0),
		s.RequestOwnCopyForceRemovalFor(uid, agent, "~/.codex/skills", "alpha", reportT0),
		s.RequestOwnCopyReadFor(uid, agent, "~/.codex/skills", "alpha", reportT0),
	} {
		if !errors.As(err, &refused) {
			t.Fatalf("a paused machine accepted own-copy work: %v", err)
		}
	}
}
