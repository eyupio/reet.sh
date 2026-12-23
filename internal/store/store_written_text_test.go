package store

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/skillbundle"
)

// fullPrivateStorage makes every private copy fail for want of room until free is called.
func fullPrivateStorage(t *testing.T) (free func()) {
	t.Helper()
	old := privateSkillByteLimit
	free = func() { privateSkillByteLimit = old }
	privateSkillByteLimit = 0
	t.Cleanup(free)
	return free
}

// writtenText is what Write a skill shows for slug.
func writtenText(t *testing.T, s *Store, uid int64, slug string) string {
	t.Helper()
	sk, err := scanHosted(s.db.QueryRow(`SELECT `+hostedCols+` FROM hosted_skills WHERE user_id=? AND slug=?`, uid, slug))
	if err != nil {
		t.Fatal(err)
	}
	return sk.Content
}

// keptText is the SKILL.md of every revision reet holds of the item, newest first.
func keptText(t *testing.T, s *Store, uid int64, item string) []string {
	t.Helper()
	history, err := s.SkillHistoryFor(uid, item)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range history {
		var bundle string
		if err = s.db.QueryRow(`SELECT bundle_id FROM private_skill_revisions WHERE user_id=? AND id=?`, uid, e.Revision).Scan(&bundle); err != nil {
			t.Fatal(err)
		}
		rev, err := s.PrivateSkillRevisionFor(uid, bundle, e.Revision)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, skillMarkdown(t, rev.Files))
	}
	return out
}

// machineSkillFixture is a machine that has its own demo and can be asked for its files. seen ties that copy to the
// library's demo, as a scan and a report do.
func machineSkillFixture(t *testing.T) (s *Store, uid int64, agent SyncAgent, seen func() skillStateRow) {
	t.Helper()
	s, uid, agent, _ = observationFixture(t)
	if err := s.SetAgentSkillsProtocolFor(uid, agent.ID, CurrentSkillsProtocol); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimRemoteImportFor(uid, agent.ID, strings.Repeat("a", 48)); err != nil {
		t.Fatal(err)
	}
	return s, uid, agent, func() skillStateRow {
		t.Helper()
		item := localItem(t, s, uid, agent.Host, "demo")
		reportOf(t, s, uid, agent.ID, time.Now(), unknownOn("demo", "d1"))
		return item
	}
}

// runCaptures plays the copy worker and the machine: it asks for what the plan says and lands the files the machine
// sends. It returns how many skills it asked for.
func runCaptures(t *testing.T, s *Store, uid int64, agent SyncAgent, files []skillbundle.ContentFile) int {
	t.Helper()
	needs, unsourced, err := s.SkillCopyPlanFor(uid)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.MarkSkillsUnsourcedFor(uid, unsourced); err != nil {
		t.Fatal(err)
	}
	for _, n := range needs {
		if n.Kind != "capture" {
			t.Fatalf("not a capture: %+v", n)
		}
		if err = s.RequestSkillCaptureFor(uid, n.Item, n.AgentID, n.Folder+"/"+n.Name); err != nil {
			t.Fatal(err)
		}
		if done := finishMachineCopy(t, s, uid, agent, onlyImport(t, s, uid), files); done.State != "completed" {
			t.Fatalf("capture: %+v", done)
		}
	}
	return len(needs)
}

func onlyImport(t *testing.T, s *Store, uid int64) RemoteImport {
	t.Helper()
	var id string
	if err := s.db.QueryRow(`SELECT id FROM machine_import_requests WHERE user_id=?`, uid).Scan(&id); err != nil {
		t.Fatal(err)
	}
	r, err := s.RemoteImportFor(uid, id)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

const ownWords = "The person's own words."

// The private copy of a written skill can fail, for want of room. A machine's skill of that name is not a copy of it:
// its files never become the skill, and the copy comes from the person's own text once there is room.
func TestAWrittenSkillIsNeverCopiedFromAMachine(t *testing.T) {
	for name, status := range map[string]string{"a draft never on": SkillArchived, "an Active skill": SkillActive} {
		t.Run(name, func(t *testing.T) {
			s, uid, agent, seen := machineSkillFixture(t)
			free := fullPrivateStorage(t)
			saved := mustSaveHosted(t, s, uid, draftFixture("demo", ownWords, status))
			if n := runCaptures(t, s, uid, agent, nil); n != 0 {
				t.Fatalf("asked for %d skills with no machine seen", n)
			}
			if item := seen(); item.id != saved.ItemID || item.revision != "" {
				t.Fatalf("fixture: %+v, want %s with no copy", item, saved.ItemID)
			}
			if h := healthOf(t, s, uid, saved.ItemID, time.Now()); !strings.Contains(h.Reason, "no room") {
				t.Errorf("a written skill waits for room, not for a machine: %+v", h)
			}
			// An earlier reet marked it; the next run of the copy worker takes that back, room or not.
			if err := s.SetSkillCopyProblemFor(uid, saved.ItemID, SkillNoSourceProblem); err != nil {
				t.Fatal(err)
			}
			if err := s.CopyWrittenSkillsFor(uid); err != nil {
				t.Fatal(err)
			}
			if h := healthOf(t, s, uid, saved.ItemID, time.Now()); !strings.Contains(h.Reason, "no room") {
				t.Errorf("the earlier mark stays: %+v", h)
			}
			free()
			if n := runCaptures(t, s, uid, agent, contentFiles("demo", "The machine's words.")); n != 0 {
				t.Errorf("asked machines for %d skills", n)
			}
			if text := writtenText(t, s, uid, "demo"); !strings.Contains(text, ownWords) {
				t.Errorf("Write a skill shows %q", text)
			}
			if err := s.CopyWrittenSkillsFor(uid); err != nil {
				t.Fatal(err)
			}
			if kept := keptText(t, s, uid, saved.ItemID); len(kept) != 1 || !strings.Contains(kept[0], ownWords) {
				t.Errorf("reet holds %q", kept)
			}
		})
	}
}

// A request that was already out, from an older reet or from before the skill was written, lands on nothing.
func TestAMachinesFilesLandingLateLeaveAWrittenSkillAlone(t *testing.T) {
	theirs := contentFiles("demo", "The machine's words.")
	late := func(t *testing.T, s *Store, uid int64, agent SyncAgent, free func()) {
		t.Helper()
		r := reviewRemote(t, s, uid, agent, onlyImport(t, s, uid), theirs)
		if _, err := s.ClaimRemoteImportFor(uid, agent.ID, r.Instance); err != nil {
			t.Fatal(err)
		}
		free()
		if _, err := s.CommitRemoteImportFor(uid, agent.ID, r.ID, r.Instance, r.Preview.SourceDigest, theirs); !errors.Is(err, ErrSkillNameTaken) {
			t.Errorf("late files: %v", err)
		}
		if text := writtenText(t, s, uid, "demo"); !strings.Contains(text, ownWords) {
			t.Errorf("Write a skill shows %q", text)
		}
		if _, err := s.LibraryFor(uid); err != nil {
			t.Fatal(err)
		}
		if kept := keptText(t, s, uid, skillStateNamed(t, s, uid, "demo").id); len(kept) != 1 || !strings.Contains(kept[0], ownWords) {
			t.Errorf("reet holds %q", kept)
		}
	}
	t.Run("asked for the written skill", func(t *testing.T) {
		s, uid, agent, seen := machineSkillFixture(t)
		free := fullPrivateStorage(t)
		saved := mustSaveHosted(t, s, uid, draftFixture("demo", ownWords, SkillActive))
		seen()
		if err := s.RequestSkillCaptureFor(uid, saved.ItemID, agent.ID, "~/.agents/skills/demo"); err != nil {
			t.Fatal(err)
		}
		late(t, s, uid, agent, free)
	})
	t.Run("written while it was out", func(t *testing.T) {
		s, uid, agent, seen := machineSkillFixture(t)
		old := seen()
		if err := s.RequestSkillCaptureFor(uid, old.id, agent.ID, "~/.agents/skills/demo"); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteSkillsFor(uid, []string{old.id}, true, time.Now().Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
		if err := s.PurgeDeletedSkillsFor(uid, time.Now()); err != nil {
			t.Fatal(err)
		}
		free := fullPrivateStorage(t)
		saved := mustSaveHosted(t, s, uid, draftFixture("demo", ownWords, SkillArchived))
		if item := seen(); item.id != saved.ItemID {
			t.Fatalf("fixture: %+v, want %s", item, saved.ItemID)
		}
		late(t, s, uid, agent, free)
	})
}

// A capture an earlier reet landed on a written skill leaves the machine's copy tied to it. The next import of that copy
// is not the skill's either.
func TestAMachinesOwnImportLeavesAWrittenSkillAlone(t *testing.T) {
	s, uid, agent, _ := machineSkillFixture(t)
	saved := mustSaveHosted(t, s, uid, draftFixture("demo", ownWords, SkillActive))
	if _, err := s.db.Exec(`INSERT INTO library_aliases VALUES(?,'machine_capture',?,?)`, uid, agent.ID+":agents::demo", saved.ItemID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveMachineSkillImportFor(uid, agent.ID, machineImportFixture(t)); !errors.Is(err, ErrSkillNameTaken) {
		t.Errorf("import: %v", err)
	}
	if text := writtenText(t, s, uid, "demo"); !strings.Contains(text, ownWords) {
		t.Errorf("Write a skill shows %q", text)
	}
	if kept := keptText(t, s, uid, saved.ItemID); len(kept) != 1 || !strings.Contains(kept[0], ownWords) {
		t.Errorf("reet holds %q", kept)
	}
}

// Nor is it fetched from a link whose skill shares its name.
func TestAWrittenSkillIsNeverFetchedFromALink(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	fullPrivateStorage(t)
	saved := mustSaveHosted(t, s, uid, draftFixture("find-skills", ownWords, SkillActive))
	legacyShelfCopy(t, s, uid, mustRef(t, "vercel-labs/skills/find-skills"))
	if _, linked, err := s.SkillSourceFor(uid, saved.ItemID); err != nil || !linked {
		t.Fatalf("fixture: the link is not tied to the written skill: %v %v", linked, err)
	}
	if needs, err := s.SkillsNeedingCopyFor(uid); err != nil || len(needs) != 0 {
		t.Fatalf("needs %+v, %v", needs, err)
	}
}

// A skill kept from a machine is still copied from it.
func TestASkillKeptFromAMachineIsStillCopiedFromIt(t *testing.T) {
	s, uid, agent, _ := machineSkillFixture(t)
	reportOf(t, s, uid, agent.ID, time.Now(), unknownOn("demo", "d1"))
	kept, err := s.KeepNewSkillsFor(uid, []string{"demo"}, SkillActive, "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if n := runCaptures(t, s, uid, agent, contentFiles("demo", "The machine's words.")); n != 1 {
		t.Fatalf("asked for %d skills, want the kept one", n)
	}
	if text := keptText(t, s, uid, kept[0].Item); len(text) != 1 || !strings.Contains(text[0], "The machine's words.") {
		t.Fatalf("reet holds %q", text)
	}
}

// Text saved in Write a skill while there was no room for a private copy is held nowhere else. Nothing that would put
// other files in its place may land before it is kept; once it is, the same change works and the text stays in history.
func TestNothingReplacesWrittenTextReetHasNoCopyOf(t *testing.T) {
	theirs := contentFiles("demo", "Somebody else's words.")
	for name, replace := range map[string]func(*testing.T, *Store, int64, SyncAgent, skillStateRow) error{
		"a machine's own copy": func(t *testing.T, s *Store, uid int64, _ SyncAgent, it skillStateRow) error {
			_, err := s.SetSkillContentFromFor(uid, it.id, theirs, PrivateSkillOrigin{Kind: "edit"}, it.revision)
			return err
		},
		"its original": func(t *testing.T, s *Store, uid int64, _ SyncAgent, it skillStateRow) error {
			_, err := s.SetSkillContentFor(uid, it.id, theirs, PrivateSkillOrigin{Kind: "original", Reference: "https://github.com/someone/skills"})
			return err
		},
		"a machine's edited copy": func(t *testing.T, s *Store, uid int64, agent SyncAgent, it skillStateRow) error {
			reportOf(t, s, uid, agent.ID, time.Now(), SkillReportEntry{Folder: "~/.agents/skills", Name: "demo", State: "edited", Digest: "d1", Backup: "~/.agents/.reet-backups/2026-11-18/agents-demo"})
			// Refused before the machine is asked: its answer would land long after, with nobody to tell.
			asked, err := s.RequestSkillUseVersionFor(uid, it.id, agent.ID, time.Now())
			if err != nil {
				return err
			}
			r, err := s.RemoteImportFor(uid, asked.ID)
			if err != nil {
				t.Fatal(err)
			}
			r = reviewRemote(t, s, uid, agent, r, theirs)
			if _, err = s.ClaimRemoteImportFor(uid, agent.ID, r.Instance); err != nil {
				t.Fatal(err)
			}
			_, err = s.CommitRemoteImportFor(uid, agent.ID, r.ID, r.Instance, r.Preview.SourceDigest, theirs)
			if err != nil {
				if e := s.FailRemoteImportFor(uid, agent.ID, r.ID, r.Instance, "transfer_failed"); e != nil {
					t.Fatal(e)
				}
			}
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, uid, agent, _ := machineSkillFixture(t)
			saved := mustSaveHosted(t, s, uid, draftFixture("demo", "First words.", SkillActive))
			free := fullPrivateStorage(t)
			mustSaveHosted(t, s, uid, draftFixture("demo", ownWords, ""))
			free()
			if err := replace(t, s, uid, agent, skillStateNamed(t, s, uid, "demo")); !errors.Is(err, ErrWrittenTextNewer) || !errors.Is(err, ErrPrivateSkillConflict) {
				t.Errorf("replaced text reet has no copy of: %v", err)
			}
			if text := writtenText(t, s, uid, "demo"); !strings.Contains(text, ownWords) {
				t.Fatalf("Write a skill shows %q", text)
			}
			if err := s.CopyWrittenSkillsFor(uid); err != nil {
				t.Fatal(err)
			}
			if err := replace(t, s, uid, agent, skillStateNamed(t, s, uid, "demo")); err != nil {
				t.Fatalf("once it is kept: %v", err)
			}
			if kept := strings.Join(keptText(t, s, uid, saved.ItemID), "\n"); !strings.Contains(kept, ownWords) || !strings.Contains(kept, "Somebody else's words.") {
				t.Fatalf("reet holds %q", kept)
			}
		})
	}
}

// A machine asked for its edited copy before the newer words were written still cannot put it in their place.
func TestAMachinesEditAskedForEarlierLeavesNewerTextAlone(t *testing.T) {
	theirs := contentFiles("demo", "Somebody else's words.")
	s, uid, agent, _ := machineSkillFixture(t)
	saved := mustSaveHosted(t, s, uid, draftFixture("demo", "First words.", SkillActive))
	reportOf(t, s, uid, agent.ID, time.Now(), SkillReportEntry{Folder: "~/.agents/skills", Name: "demo", State: "edited", Digest: "d1", Backup: "~/.agents/.reet-backups/2026-11-18/agents-demo"})
	if _, err := s.RequestSkillUseVersionFor(uid, saved.ItemID, agent.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	r := reviewRemote(t, s, uid, agent, onlyImport(t, s, uid), theirs)
	if _, err := s.ClaimRemoteImportFor(uid, agent.ID, r.Instance); err != nil {
		t.Fatal(err)
	}
	free := fullPrivateStorage(t)
	mustSaveHosted(t, s, uid, draftFixture("demo", ownWords, ""))
	free()
	if _, err := s.CommitRemoteImportFor(uid, agent.ID, r.ID, r.Instance, r.Preview.SourceDigest, theirs); !errors.Is(err, ErrWrittenTextNewer) {
		t.Errorf("late files: %v", err)
	}
	if text := writtenText(t, s, uid, "demo"); !strings.Contains(text, ownWords) {
		t.Errorf("Write a skill shows %q", text)
	}
}

// A written skill reet could not copy says why, whatever its status and whether machines have an older version of it or
// none. Retry is offered when trying again can help.
func TestAWrittenSkillSaysWhyItCannotBeCopied(t *testing.T) {
	at := time.Now().Add(time.Minute) // past the grace period
	for _, status := range []string{SkillActive, SkillArchived} {
		for _, earlier := range []bool{false, true} {
			for _, removed := range []bool{false, true} {
				if removed && status == SkillActive {
					continue
				}
				s, uid, agent, _ := machineSkillFixture(t)
				first := status
				if removed {
					first = SkillActive // archived below, so it is still coming off the machine
				}
				var saved HostedSkill
				if earlier || removed {
					saved = mustSaveHosted(t, s, uid, draftFixture("demo", "First words.", first))
				}
				if removed {
					reportOf(t, s, uid, agent.ID, time.Now(), SkillReportEntry{Folder: "~/.agents/skills", Name: "demo", State: "installed", Digest: "d1"})
					if err := s.SetSkillStatusFor(uid, []string{saved.ItemID}, SkillArchived, time.Now()); err != nil {
						t.Fatal(err)
					}
				}
				free := fullPrivateStorage(t)
				saved = mustSaveHosted(t, s, uid, draftFixture("demo", ownWords, status))
				h := healthOf(t, s, uid, saved.ItemID, at)
				if h.State != "fetch-failed" || !strings.Contains(h.Reason, "no room") || h.NoRetry {
					t.Errorf("%s, earlier copy %v, coming off %v: %+v", status, earlier, removed, h)
				}
				free()
				if n, err := s.RetrySkillCopiesFor(uid, []string{saved.ItemID}, false); err != nil || n != 1 {
					t.Errorf("retried %d, %v", n, err)
				}
				if err := s.CopyWrittenSkillsFor(uid); err != nil {
					t.Fatal(err)
				}
				if h = healthOf(t, s, uid, saved.ItemID, at); h.State == "fetch-failed" || h.Reason != "" {
					t.Errorf("%s, once there is room: %+v", status, h)
				}
			}
		}
	}
}

// A file whose name a copy cannot have was saved before reet refused it. Trying again cannot help; renaming it can.
func TestAWrittenSkillWithANameNoCopyCanHaveOffersNoRetry(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	saved := mustSaveHosted(t, s, uid, draftFixture("demo", "First words.", SkillActive))
	if _, err := s.db.Exec(`UPDATE hosted_skills SET files='{"notes: draft.md":""}' WHERE slug='demo'`); err != nil {
		t.Fatal(err)
	}
	if err := s.materializeLibraryHosted(uid); err != nil {
		t.Fatal(err)
	}
	h := healthOf(t, s, uid, saved.ItemID, time.Now())
	if h.State != "fetch-failed" || !h.NoRetry || !strings.Contains(h.Reason, "notes: draft.md") || !strings.Contains(h.Reason, "Rename it") {
		t.Errorf("%+v", h)
	}
}
