package store

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/skillbundle"
)

func contentFiles(name, body string) []skillbundle.ContentFile {
	return []skillbundle.ContentFile{{Path: "SKILL.md", Data: []byte("---\nname: " + name + "\ndescription: Kept in reet\n---\n" + body + "\n")}}
}

func importedItem(t *testing.T, s *Store, uid int64, in string) skillStateRow {
	t.Helper()
	r := mustRef(t, in)
	if _, err := s.UpsertFor(uid, r, Patch{}); err != nil {
		t.Fatal(err)
	}
	return skillStateNamed(t, s, uid, r.Slug)
}

// localItem is a skill only a machine has: its shelf row is local/{name}, found
// in the agents folder of host.
func localItem(t *testing.T, s *Store, uid int64, host, name string) skillStateRow {
	t.Helper()
	if _, err := s.UpsertLocalFor(uid, name, Patch{}); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordEnvironmentFor(uid, "local/"+name, host, "agents", "", "", ""); err != nil {
		t.Fatal(err)
	}
	return skillStateNamed(t, s, uid, name)
}

func TestCopyNeedsFetchForImported(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	item := importedItem(t, s, uid, "vercel-labs/skills/find-skills")
	if item.origin != "imported" || item.revision != "" {
		t.Fatalf("fixture: %+v", item)
	}
	needs, err := s.SkillsNeedingCopyFor(uid)
	if err != nil {
		t.Fatal(err)
	}
	want := []SkillCopyNeed{{Item: item.id, Name: "find-skills", Kind: "fetch"}}
	if !reflect.DeepEqual(needs, want) {
		t.Fatalf("needs = %+v, want %+v", needs, want)
	}
	r, ok, err := s.SkillSourceFor(uid, item.id)
	if err != nil || !ok || r.ID != "vercel-labs/skills/find-skills" || r.SourceType != "github" {
		t.Fatalf("source = %+v %v %v", r, ok, err)
	}
}

func TestCopyNeedsCaptureForMachineOnly(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	item := localItem(t, s, uid, "elitebook", "x")
	agent := reportAgent(t, s, uid, "elitebook")
	if needs, err := s.SkillsNeedingCopyFor(uid); err != nil || len(needs) != 0 {
		t.Fatalf("a machine that has not reported is no source: %+v %v", needs, err)
	}
	reportOf(t, s, uid, agent, reportT0, installedAt("x", "d1"))
	needs, err := s.SkillsNeedingCopyFor(uid)
	if err != nil {
		t.Fatal(err)
	}
	want := []SkillCopyNeed{{Item: item.id, Name: "x", Kind: "capture", AgentID: agent, Folder: "~/.agents/skills"}}
	if !reflect.DeepEqual(needs, want) {
		t.Fatalf("needs = %+v, want %+v", needs, want)
	}
}

func TestUnsourcedActiveSkillGetsAProblem(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	item := localItem(t, s, uid, "elitebook", "lonely")
	if n, err := s.MarkUnsourcedSkillsFor(uid); err != nil || n != 1 {
		t.Fatalf("marked %d, %v", n, err)
	}
	h := healthOf(t, s, uid, item.id, reportT0)
	if h.State != "copy-failed" || h.Reason != SkillNoSourceProblem {
		t.Fatalf("health: %+v", h)
	}
	if needs, _ := s.SkillsNeedingCopyFor(uid); len(needs) != 0 {
		t.Fatalf("a skill with a problem needs nothing until retried: %+v", needs)
	}
	// A machine that reports it later is a source once Retry clears the problem.
	agent := reportAgent(t, s, uid, "elitebook")
	reportOf(t, s, uid, agent, reportT0, installedAt("lonely", "d1"))
	if n, err := s.RetrySkillCopiesFor(uid, []string{item.id}, false); err != nil || n != 1 {
		t.Fatalf("retry cleared %d, %v", n, err)
	}
	needs, _ := s.SkillsNeedingCopyFor(uid)
	if len(needs) != 1 || needs[0].Kind != "capture" {
		t.Fatalf("needs after retry: %+v", needs)
	}
}

func TestUnsourcedArchivedSkillIsLeftAlone(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	item := localItem(t, s, uid, "elitebook", "gone")
	if err := s.SetSkillStatusFor(uid, []string{item.id}, SkillArchived, reportT0); err != nil {
		t.Fatal(err)
	}
	if n, err := s.MarkUnsourcedSkillsFor(uid); err != nil || n != 0 {
		t.Fatalf("marked %d, %v", n, err)
	}
}

func TestArchiveWaitsForCopy(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	item := importedItem(t, s, uid, "vercel-labs/skills/find-skills")
	if err := s.SetSkillStatusFor(uid, []string{item.id}, SkillArchived, desiredT0); err != nil {
		t.Fatal(err)
	}
	later := desiredT0.Add(time.Hour)
	if _, remove := desiredNames(desiredAt(t, s, uid, later)); len(remove) != 0 {
		t.Fatalf("removed before reet holds a copy: %v", remove)
	}
	_, err := s.SetSkillContentFor(uid, item.id, contentFiles("find-skills", "Find skills."), PrivateSkillOrigin{Kind: "original", Reference: "https://github.com/vercel-labs/skills/tree/HEAD/skills/find-skills"})
	if err != nil {
		t.Fatal(err)
	}
	if _, remove := desiredNames(desiredAt(t, s, uid, later)); !reflect.DeepEqual(remove, []string{"find-skills"}) {
		t.Fatalf("remove after the copy landed: %v", remove)
	}
	row := skillStateNamed(t, s, uid, "find-skills")
	if row.id != item.id || row.revision == "" || row.status != SkillArchived {
		t.Fatalf("the copy must fill the same archived item: %+v", row)
	}
	var ref, origin string
	if err = s.db.QueryRow(`SELECT origin_ref,origin FROM library_items WHERE user_id=? AND id=?`, uid, item.id).Scan(&ref, &origin); err != nil || !strings.HasPrefix(ref, "https://github.com/") || origin != "imported" {
		t.Fatalf("origin_ref %q origin %q %v", ref, origin, err)
	}
}

func TestCopyProblemKeepsSkillOnMachines(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	item := localItem(t, s, uid, "elitebook", "big")
	agent := reportAgent(t, s, uid, "elitebook")
	reportOf(t, s, uid, agent, reportT0, installedAt("big", "d1"))
	if err := s.SetSkillStatusFor(uid, []string{item.id}, SkillArchived, desiredT0); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSkillCopyProblemFor(uid, item.id, "too large"); err != nil {
		t.Fatal(err)
	}
	later := desiredT0.Add(time.Hour)
	if _, remove := desiredNames(desiredAt(t, s, uid, later)); len(remove) != 0 {
		t.Fatalf("removed with no copy: %v", remove)
	}
	if row := skillStateNamed(t, s, uid, "big"); row.status != SkillArchived {
		t.Fatalf("status: %+v", row)
	}
	if h := healthOf(t, s, uid, item.id, later); h.State != "copy-failed" || h.Reason != "too large" {
		t.Fatalf("health: %+v", h)
	}
}

func TestCopyingAndGettingStates(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	fetched := importedItem(t, s, uid, "vercel-labs/skills/find-skills")
	captured := localItem(t, s, uid, "elitebook", "kept")
	agent := reportAgent(t, s, uid, "elitebook")
	reportOf(t, s, uid, agent, reportT0, installedAt("kept", "d1"))
	if h := healthOf(t, s, uid, fetched.id, reportT0); h.State != "getting" {
		t.Fatalf("a fetch pending: %+v", h)
	}
	if h := healthOf(t, s, uid, captured.id, reportT0); h.State != "copying" || !reflect.DeepEqual(h.Hosts, []string{"elitebook"}) {
		t.Fatalf("a capture pending: %+v", h)
	}
}

func TestStorageLimitsHoldALibrary(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	body := strings.Repeat("x", 4096)
	for i := 0; i < 139; i++ {
		name := fmt.Sprintf("skill-%03d", i)
		in := namedPrivateWrite(name, fmt.Sprintf("limits_request_%04d", i))
		in.Files[0].Data = append(in.Files[0].Data, body...)
		if _, err := s.SaveLibraryContentFor(uid, "", in); err != nil {
			if errors.Is(err, ErrPrivateSkillCapacity) {
				t.Fatalf("bundle %d hit the capacity limit", i)
			}
			t.Fatal(err)
		}
	}
}

func TestCaptureRefusesPathsOutsideManagedFolders(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	item := localItem(t, s, uid, "elitebook", "x")
	agent := reportAgent(t, s, uid, "elitebook")
	for _, p := range []string{"~/.ssh", "~/.ssh/id_rsa", "/etc/passwd", "~/.agents/skills/../../.ssh", "~/.agents/skills/..", "~/.agents", "~/.agentsx/skills/x", "/home/u/.agents/skills/x", ""} {
		if err := s.RequestSkillCaptureFor(uid, item.id, agent, p); !errors.Is(err, ErrSkillCapturePath) {
			t.Fatalf("%q: err = %v", p, err)
		}
	}
	for _, p := range []string{"~/.agents/skills/x", "~/.claude/skills", "~/.config/opencode/skills/x/.reet-backups/y", "~/.agents/.reet-backups/x.1"} {
		if _, _, ok := managedSkillPath(p); !ok {
			t.Fatalf("%q should be allowed", p)
		}
	}
	// A managed path passes the check; with no capability yet the machine is
	// simply not asked.
	if err := s.RequestSkillCaptureFor(uid, item.id, agent, "~/.agents/skills/x"); errors.Is(err, ErrSkillCapturePath) {
		t.Fatal(err)
	}
}

func TestEditedSinceImport(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	item := importedItem(t, s, uid, "vercel-labs/skills/find-skills")
	if _, err := s.SetSkillContentFor(uid, item.id, contentFiles("find-skills", "v1"), PrivateSkillOrigin{Kind: "original", Reference: "https://github.com/vercel-labs/skills/tree/HEAD/skills/find-skills"}); err != nil {
		t.Fatal(err)
	}
	if edited, err := s.SkillEditedSinceImportFor(uid, item.id); err != nil || edited {
		t.Fatalf("fresh import: %v %v", edited, err)
	}
	if _, err := s.SetSkillContentFor(uid, item.id, contentFiles("find-skills", "mine"), PrivateSkillOrigin{Kind: "edit"}); err != nil {
		t.Fatal(err)
	}
	if edited, err := s.SkillEditedSinceImportFor(uid, item.id); err != nil || !edited {
		t.Fatalf("after an edit: %v %v", edited, err)
	}
	if _, err := s.SetSkillContentFor(uid, item.id, contentFiles("find-skills", "v2"), PrivateSkillOrigin{Kind: "original", Reference: "https://github.com/vercel-labs/skills/tree/HEAD/skills/find-skills"}); err != nil {
		t.Fatal(err)
	}
	if edited, _ := s.SkillEditedSinceImportFor(uid, item.id); edited {
		t.Fatal("a newer fetched revision replaces the edits")
	}
	if rows := skillStatesNamed(t, s, uid, "find-skills"); len(rows) != 1 {
		t.Fatalf("content must stay on one item: %+v", rows)
	}
}

func TestSkillContentFromRefusesAMovedHead(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	item := importedItem(t, s, uid, "vercel-labs/skills/find-skills")
	origin := PrivateSkillOrigin{Kind: "original", Reference: "https://github.com/vercel-labs/skills/tree/HEAD/skills/find-skills"}
	v1, err := s.SetSkillContentFor(uid, item.id, contentFiles("find-skills", "v1"), origin)
	if err != nil {
		t.Fatal(err)
	}
	mine, err := s.SetSkillContentFor(uid, item.id, contentFiles("find-skills", "mine"), PrivateSkillOrigin{Kind: "edit"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetSkillContentFromFor(uid, item.id, contentFiles("find-skills", "v2"), origin, v1.Revision.ID); !errors.Is(err, ErrPrivateSkillConflict) {
		t.Fatalf("a head that moved must be refused: %v", err)
	}
	if edited, _ := s.SkillEditedSinceImportFor(uid, item.id); !edited {
		t.Fatal("a refused write must leave the edit as the head")
	}
	if _, err := s.SetSkillContentFromFor(uid, item.id, contentFiles("find-skills", "v2"), origin, mine.Revision.ID); err != nil {
		t.Fatalf("the current head is accepted: %v", err)
	}
}

func TestMachineCaptureRecordsWhereItCameFromAndFollowsArchive(t *testing.T) {
	s, uid, agent, _ := observationFixture(t)
	item := localItem(t, s, uid, agent.Host, "demo")
	if err := s.SetSkillStatusFor(uid, []string{item.id}, SkillArchived, desiredT0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimRemoteImportFor(uid, agent.ID, strings.Repeat("a", 48)); err != nil {
		t.Fatal(err)
	}
	if err := s.RequestSkillCaptureFor(uid, item.id, agent.ID, "~/.agents/skills/demo"); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := s.db.QueryRow(`SELECT id FROM machine_import_requests WHERE user_id=?`, uid).Scan(&id); err != nil {
		t.Fatal(err)
	}
	req, err := s.RemoteImportFor(uid, id)
	if err != nil {
		t.Fatal(err)
	}
	if done := finishMachineCopy(t, s, uid, agent, req, machineImportFixture(t).Files); done.State != "completed" {
		t.Fatalf("capture: %+v", done)
	}
	var ref string
	if err = s.db.QueryRow(`SELECT origin_ref FROM library_items WHERE user_id=? AND id=?`, uid, item.id).Scan(&ref); err != nil || ref != "machine:laptop:~/.agents/skills" {
		t.Fatalf("origin_ref %q %v", ref, err)
	}
	if _, remove := desiredNames(desiredAt(t, s, uid, desiredT0.Add(time.Hour))); !reflect.DeepEqual(remove, []string{"demo"}) {
		t.Fatalf("remove after capture: %v", remove)
	}
}

func TestCaptureNeedSkipsMachinesThatCannotBeAsked(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	item := localItem(t, s, uid, "thinkpad", "x") // only thinkpad has an environment
	elite := reportAgent(t, s, uid, "elitebook")
	think := reportAgent(t, s, uid, "thinkpad")
	// elitebook sorts first but reet has no environment for it; thinkpad's folder is not managed.
	reportOf(t, s, uid, elite, reportT0, installedAt("x", "d1"))
	reportOf(t, s, uid, think, reportT0, SkillReportEntry{Folder: "/tmp/elsewhere", Name: "x", State: "installed", Digest: "d1"})
	if needs, err := s.SkillsNeedingCopyFor(uid); err != nil || len(needs) != 0 {
		t.Fatalf("no machine can be asked: %+v %v", needs, err)
	}
	if n, err := s.MarkUnsourcedSkillsFor(uid); err != nil || n != 1 {
		t.Fatalf("marked %d, %v", n, err)
	}
	if h := healthOf(t, s, uid, item.id, reportT0); h.State != "copy-failed" || h.Reason != SkillNoSourceProblem {
		t.Fatalf("health: %+v", h)
	}
	// Once thinkpad reports it in a managed folder, it is the one asked.
	if _, err := s.RetrySkillCopiesFor(uid, []string{item.id}, false); err != nil {
		t.Fatal(err)
	}
	reportOf(t, s, uid, think, reportT0, installedAt("x", "d1"))
	needs, _ := s.SkillsNeedingCopyFor(uid)
	if len(needs) != 1 || needs[0].AgentID != think {
		t.Fatalf("needs: %+v", needs)
	}
}

func TestOriginRefBackfillIsTheOriginalLink(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	gh := importedItem(t, s, uid, "vercel-labs/skills/find-skills")
	wk := importedItem(t, s, uid, "example.com/foo")
	if _, err := s.db.Exec(`UPDATE library_items SET origin_ref='https://www.skills.sh/vercel-labs/skills/find-skills' WHERE id=?`, gh.id); err != nil {
		t.Fatal(err)
	}
	if err := s.migrateSkillContent(); err != nil {
		t.Fatal(err)
	}
	get := func(id string) string {
		_, ref, err := s.SkillOriginFor(uid, id)
		if err != nil {
			t.Fatal(err)
		}
		return ref
	}
	if got := get(gh.id); got != "https://github.com/vercel-labs/skills" {
		t.Fatalf("github origin_ref = %q", got)
	}
	if got := get(wk.id); got != "" {
		t.Fatalf("well-known origin_ref = %q, want empty until content lands", got)
	}
}

// A capture is the reet copy's starting point, like a fetched original: an edit
// after it is an edit, and a newer capture replaces the edits. Revisions saved
// before captures had their own kind (import) count the same way.
func TestEditedSinceImportCountsACaptureAsTheStartingPoint(t *testing.T) {
	for _, kind := range []string{"capture", "import"} {
		t.Run(kind, func(t *testing.T) {
			s := newStore(t)
			uid, _ := s.DefaultOwner()
			item := localItem(t, s, uid, "elitebook", "x")
			if _, err := s.SetSkillContentFor(uid, item.id, contentFiles("x", "v1"), PrivateSkillOrigin{Kind: kind, Reference: "machine:elitebook:~/.agents/skills"}); err != nil {
				t.Fatal(err)
			}
			if edited, err := s.SkillEditedSinceImportFor(uid, item.id); err != nil || edited {
				t.Fatalf("fresh capture: %v %v", edited, err)
			}
			if _, err := s.SetSkillContentFor(uid, item.id, contentFiles("x", "mine"), PrivateSkillOrigin{Kind: "edit"}); err != nil {
				t.Fatal(err)
			}
			if edited, err := s.SkillEditedSinceImportFor(uid, item.id); err != nil || !edited {
				t.Fatalf("after an edit: %v %v", edited, err)
			}
			if _, err := s.SetSkillContentFor(uid, item.id, contentFiles("x", "v2"), PrivateSkillOrigin{Kind: kind, Reference: "machine:elitebook:~/.agents/skills"}); err != nil {
				t.Fatal(err)
			}
			if edited, _ := s.SkillEditedSinceImportFor(uid, item.id); edited {
				t.Fatal("a newer capture replaces the edits")
			}
		})
	}
}

// "No machine has a copy" only holds until a machine that can be asked reports
// the skill; any other problem stays until Retry.
func TestNoSourceProblemClearsWhenASourceAppears(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	item := localItem(t, s, uid, "elitebook", "lonely")
	other := localItem(t, s, uid, "elitebook", "broken")
	if n, err := s.MarkUnsourcedSkillsFor(uid); err != nil || n != 2 {
		t.Fatalf("marked %d, %v", n, err)
	}
	if _, err := s.db.Exec(`UPDATE library_items SET copy_problem='folder is over 8 MiB' WHERE user_id=? AND id=?`, uid, other.id); err != nil {
		t.Fatal(err)
	}
	agent := reportAgent(t, s, uid, "elitebook")
	reportOf(t, s, uid, agent, reportT0, installedAt("lonely", "d1"), installedAt("broken", "d2"))
	needs, err := s.SkillsNeedingCopyFor(uid)
	if err != nil || len(needs) != 1 || needs[0].Item != item.id || needs[0].Kind != "capture" || needs[0].AgentID != agent {
		t.Fatalf("needs: %+v %v", needs, err)
	}
	if h := healthOf(t, s, uid, item.id, reportT0); h.State != "copying" {
		t.Fatalf("the cleared skill: %+v", h)
	}
	if h := healthOf(t, s, uid, other.id, reportT0); h.State != "copy-failed" || h.Reason != "folder is over 8 MiB" {
		t.Fatalf("another problem was cleared: %+v", h)
	}
}

// Only an item's first content puts an Archived skill's name on the removal
// list; a later write of any kind (edit, use-version, original, capture) must
// not bring back a purged row.
func TestEditOfAnArchivedSkillDoesNotReAddItsRemovalRow(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	item := savedWrittenSkill(t, s, uid, "seo-audit", false)
	if err := s.SetSkillStatusFor(uid, []string{item.id}, SkillArchived, reportT0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`DELETE FROM skill_removals WHERE user_id=?`, uid); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"edit", "use-version"} {
		if _, err := s.SetSkillContentFor(uid, item.id, contentFiles("seo-audit", kind), PrivateSkillOrigin{Kind: kind}); err != nil {
			t.Fatal(err)
		}
		if r := skillRemovals(t, s, uid); len(r) != 0 {
			t.Fatalf("a %s re-added the removal row: %+v", kind, r)
		}
	}
	for _, kind := range []string{"original", "capture"} {
		if _, err := s.SetSkillContentFor(uid, item.id, contentFiles("seo-audit", kind), PrivateSkillOrigin{Kind: kind, Reference: "https://github.com/a/b"}); err != nil {
			t.Fatal(err)
		}
		if r := skillRemovals(t, s, uid); len(r) != 0 {
			t.Fatalf("a %s landing on an item that had content re-added the removal row: %+v", kind, r)
		}
	}
}

// CF2: the name joins the removal list once reet holds a copy of an Archived
// item, whatever kind the first content is.
func TestArchiveRemovalRowFollowsTheFirstContentOfAnyKind(t *testing.T) {
	for _, kind := range []string{"edit", "use-version", "original", "capture"} {
		s := newStore(t)
		uid, _ := s.DefaultOwner()
		item := importedItem(t, s, uid, "vercel-labs/skills/find-skills")
		if err := s.SetSkillStatusFor(uid, []string{item.id}, SkillArchived, desiredT0); err != nil {
			t.Fatal(err)
		}
		if r := skillRemovals(t, s, uid); len(r) != 0 {
			t.Fatalf("%s: before any content: %+v", kind, r)
		}
		if _, err := s.SetSkillContentFor(uid, item.id, contentFiles("find-skills", "Find skills."), PrivateSkillOrigin{Kind: kind, Reference: "x"}); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if r := skillRemovals(t, s, uid); r["find-skills"].Reason != "archived" {
			t.Fatalf("%s: the first content of an Archived item must put its name on the list: %+v", kind, r)
		}
	}
}

func TestEditedArchivedItemThatHadContentAddsNoRemovalRow(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	item := importedItem(t, s, uid, "vercel-labs/skills/find-skills")
	if _, err := s.SetSkillContentFor(uid, item.id, contentFiles("find-skills", "Find skills."), PrivateSkillOrigin{Kind: "original", Reference: "x"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSkillStatusFor(uid, []string{item.id}, SkillArchived, desiredT0); err != nil {
		t.Fatal(err)
	}
	// The row was purged (every machine confirmed it); an edit must not bring it back.
	if _, err := s.db.Exec(`DELETE FROM skill_removals WHERE user_id=?`, uid); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"edit", "original"} {
		if _, err := s.SetSkillContentFor(uid, item.id, contentFiles("find-skills", "Changed by "+kind), PrivateSkillOrigin{Kind: kind, Reference: "x"}); err != nil {
			t.Fatal(err)
		}
		if r := skillRemovals(t, s, uid); len(r) != 0 {
			t.Fatalf("%s of an item that already had content: %+v", kind, r)
		}
	}
}

// A library copy takes any name a machine can hold a skill under (the agent's
// rule), not only the lowercase-hyphen names hosting needs; its SKILL.md may
// name it loosely (case, spaces, hyphens and underscores aside).
func TestLibraryCopyTakesAnyNameAMachineAccepts(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	for _, c := range []struct{ name, mdName string }{
		{"my_skill", "my_skill"},
		{"Skill-Creator", "skill-creator"},
		{"Skill Creator+", "Skill Creator+"},
	} {
		id := "item-" + strings.NewReplacer(" ", "-", "+", "p").Replace(strings.ToLower(c.name))
		if _, err := s.db.Exec(`INSERT INTO library_items(user_id,id,item_type,name,status,origin,created_at,updated_at) VALUES(?,?,?,?,?,?,1,1)`, uid, id, LibrarySkill, c.name, SkillActive, "imported"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SetSkillContentFor(uid, id, contentFiles(c.mdName, "Body."), PrivateSkillOrigin{Kind: "original", Reference: "https://github.com/o/r"}); err != nil {
			t.Fatalf("copy of %q: %v", c.name, err)
		}
		if r := skillStateNamed(t, s, uid, c.name); r.revision == "" {
			t.Fatalf("copy of %q left no revision: %+v", c.name, r)
		}
	}
	// SKILL.md naming another skill is still refused.
	if _, err := s.db.Exec(`INSERT INTO library_items(user_id,id,item_type,name,status,origin,created_at,updated_at) VALUES(?,?,?,?,?,?,1,1)`, uid, "other", LibrarySkill, "my_other", SkillActive, "imported"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetSkillContentFor(uid, "other", contentFiles("something-else", "Body."), PrivateSkillOrigin{Kind: "original"}); !errors.Is(err, ErrPrivateSkillInvalid) {
		t.Fatalf("SKILL.md naming another skill: %v", err)
	}
}

func TestValidLibrarySkillName(t *testing.T) {
	for name, want := range map[string]bool{
		"seo-audit": true, "my_skill": true, "Skill-Creator": true, "with space": true, "café": true,
		"": false, ".": false, "..": false, ".hidden": false, "a/b": false, `a\b`: false, "a\x00b": false,
		strings.Repeat("a", 255): true, strings.Repeat("a", 256): false,
	} {
		if got := ValidLibrarySkillName(name); got != want {
			t.Errorf("ValidLibrarySkillName(%q) = %v, want %v", name, got, want)
		}
	}
	// Hosting still needs a hosted name.
	if ValidHostedName("my_skill") {
		t.Fatal("my_skill became a hosted name")
	}
}

// A skill kept from a machine is captured once: when its copy has landed, the
// copy worker asking again starts no second capture and no second bundle, and
// the item keeps the bundle the capture made.
func TestMachineCaptureReusesTheSkillsBundle(t *testing.T) {
	s, uid, agent, _ := observationFixture(t)
	if err := s.SetAgentSkillsProtocolFor(uid, agent.ID, CurrentSkillsProtocol); err != nil {
		t.Fatal(err)
	}
	files := machineImportFixture(t).Files
	m, err := skillbundle.FromContents(files)
	if err != nil {
		t.Fatal(err)
	}
	reportOf(t, s, uid, agent.ID, time.Now(), unknownOn("demo", m.Digest))
	kept, err := s.KeepNewSkillsFor(uid, []string{"demo"}, SkillActive, "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	k := kept[0]
	if _, err = s.ClaimRemoteImportFor(uid, agent.ID, strings.Repeat("a", 48)); err != nil {
		t.Fatal(err)
	}
	if err = s.RequestSkillCaptureFor(uid, k.Item, k.AgentID, k.Folder+"/"+k.Name); err != nil {
		t.Fatal(err)
	}
	requests := func() []string {
		t.Helper()
		rows, err := s.db.Query(`SELECT id FROM machine_import_requests WHERE user_id=? ORDER BY created_at`, uid)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var ids []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				t.Fatal(err)
			}
			ids = append(ids, id)
		}
		return ids
	}
	first := requests()
	if len(first) != 1 {
		t.Fatalf("captures after Keep: %v", first)
	}
	r, err := s.RemoteImportFor(uid, first[0])
	if err != nil {
		t.Fatal(err)
	}
	if r = finishMachineCopy(t, s, uid, agent, r, files); r.State != "completed" || r.Receipt == nil {
		t.Fatalf("capture: %+v", r)
	}
	item := skillStateNamed(t, s, uid, "demo")
	if item.bundle != r.Receipt.Bundle.ID || item.revision != r.Receipt.Revision.ID {
		t.Fatalf("the item %+v is not bound to the capture's bundle %s", item, r.Receipt.Bundle.ID)
	}
	before := privateCounts(t, s)
	for i := 0; i < 2; i++ {
		if err = s.RequestSkillCaptureFor(uid, k.Item, k.AgentID, k.Folder+"/"+k.Name); err != nil {
			t.Fatal(err)
		}
	}
	if again := requests(); len(again) != 1 {
		t.Fatalf("a repeated capture was started: %v", again)
	}
	if after := privateCounts(t, s); !reflect.DeepEqual(after, before) {
		t.Fatalf("a repeated capture added content: %v -> %v", before, after)
	}
	if again := skillStateNamed(t, s, uid, "demo"); again.bundle != item.bundle || again.revision != item.revision {
		t.Fatalf("the item moved to another bundle: %+v, was %+v", again, item)
	}
}

// capturePreviewing is a capture of a machine's skill, claimed so it waits for the machine's preview.
func capturePreviewing(t *testing.T, name string) (*Store, int64, SyncAgent, skillStateRow, RemoteImport) {
	t.Helper()
	s, uid, agent, _ := observationFixture(t)
	item := localItem(t, s, uid, agent.Host, name)
	if _, err := s.ClaimRemoteImportFor(uid, agent.ID, strings.Repeat("a", 48)); err != nil {
		t.Fatal(err)
	}
	if err := s.RequestSkillCaptureFor(uid, item.id, agent.ID, "~/.agents/skills/"+name); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := s.db.QueryRow(`SELECT id FROM machine_import_requests WHERE user_id=?`, uid).Scan(&id); err != nil {
		t.Fatal(err)
	}
	req, err := s.RemoteImportFor(uid, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ClaimRemoteImportFor(uid, agent.ID, req.Instance); err != nil {
		t.Fatal(err)
	}
	return s, uid, agent, item, req
}

func TestACaptureTheMachineCannotReadFailsAtOnceAndSaysWhy(t *testing.T) {
	s, uid, agent, item, req := capturePreviewing(t, "pdf_tools")
	p := remotePreview(t, contentFiles("pdf_tools", "body"))
	p.SkillValid = false // what a machine on an older reet still answers
	if err := s.RecordRemotePreviewFor(uid, agent.ID, req.ID, req.Instance, p); err != nil {
		t.Fatal(err)
	}
	got, _ := s.RemoteImportFor(uid, req.ID)
	var problem string
	_ = s.db.QueryRow(`SELECT copy_problem FROM library_items WHERE user_id=? AND id=?`, uid, item.id).Scan(&problem)
	want := "the SKILL.md on laptop needs a name that matches the folder, and a description. If it has both, update reet on laptop"
	if got.State != "failed" || problem != want {
		t.Fatalf("state=%q problem=%q", got.State, problem)
	}
}

func TestACaptureWithARefusedFileNamesTheFile(t *testing.T) {
	s, uid, agent, item, req := capturePreviewing(t, "pdf_tools")
	files := append(contentFiles("pdf_tools", "body"), skillbundle.ContentFile{Path: "assets/settings.json", Data: []byte("{}")})
	if err := s.RecordRemotePreviewFor(uid, agent.ID, req.ID, req.Instance, remotePreview(t, files)); err != nil {
		t.Fatal(err)
	}
	got, _ := s.RemoteImportFor(uid, req.ID)
	var problem string
	_ = s.db.QueryRow(`SELECT copy_problem FROM library_items WHERE user_id=? AND id=?`, uid, item.id).Scan(&problem)
	want := "reet will not copy assets/settings.json on laptop (credential or configuration path)"
	if got.State != "reviewing" || problem != want {
		t.Fatalf("state=%q problem=%q", got.State, problem)
	}
	// Retry asks the machine again at once.
	if _, err := s.RetrySkillCopiesFor(uid, []string{item.id}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RemoteImportFor(uid, req.ID); err == nil {
		t.Fatal("the waiting review should be forgotten by Retry")
	}
}

func TestACaptureLeavesOutTheRefusedFilesOnceAsked(t *testing.T) {
	s, uid, agent, item, req := capturePreviewing(t, "pdf_tools")
	files := append(contentFiles("pdf_tools", "body"), skillbundle.ContentFile{Path: "assets/settings.json", Data: []byte("{}")})
	p := remotePreview(t, files)
	if err := s.RecordRemotePreviewFor(uid, agent.ID, req.ID, req.Instance, p); err != nil {
		t.Fatal(err)
	}
	if skip, err := s.SkillCopySkipFor(uid, item.id); err != nil || skip != 1 {
		t.Fatalf("a refused file offers to leave it out: skip=%d err=%v", skip, err)
	}
	if h, _ := s.SkillHealthFor(uid, time.Now()); !h[item.id].CanSkipFile {
		t.Fatalf("health: %+v", h[item.id])
	}
	if n, err := s.RetrySkillCopiesFor(uid, []string{item.id}, true); err != nil || n != 1 {
		t.Fatalf("retry without: n=%d err=%v", n, err)
	}
	if skip, _ := s.SkillCopySkipFor(uid, item.id); skip != 2 {
		t.Fatalf("skip after Copy without it: %d", skip)
	}
	if err := s.RequestSkillCaptureFor(uid, item.id, agent.ID, "~/.agents/skills/pdf_tools"); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := s.db.QueryRow(`SELECT id FROM machine_import_requests WHERE user_id=?`, uid).Scan(&id); err != nil {
		t.Fatal(err)
	}
	again, err := s.RemoteImportFor(uid, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ClaimRemoteImportFor(uid, agent.ID, again.Instance); err != nil {
		t.Fatal(err)
	}
	if err = s.RecordRemotePreviewFor(uid, agent.ID, again.ID, again.Instance, p); err != nil {
		t.Fatal(err)
	}
	got, _ := s.RemoteImportFor(uid, again.ID)
	if got.State != "approved" || !reflect.DeepEqual(got.Excluded, []string{"assets/settings.json"}) {
		t.Fatalf("state=%q excluded=%v", got.State, got.Excluded)
	}
	if _, err = s.ClaimRemoteImportFor(uid, agent.ID, got.Instance); err != nil {
		t.Fatal(err)
	}
	res, err := s.CommitRemoteImportFor(uid, agent.ID, got.ID, got.Instance, p.SourceDigest, contentFiles("pdf_tools", "body"))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Revision.Manifest.Files) != 1 || res.Revision.Manifest.Files[0].Path != "SKILL.md" {
		t.Fatalf("saved: %+v", res.Revision.Manifest.Files)
	}
	if skip, _ := s.SkillCopySkipFor(uid, item.id); skip != 2 {
		t.Fatalf("a later copy leaves the same files out: skip=%d", skip)
	}
}

func TestAPlainRetryOrAnotherProblemDoesNotOfferToLeaveAFileOut(t *testing.T) {
	s, uid, agent, item, req := capturePreviewing(t, "pdf_tools")
	p := remotePreview(t, contentFiles("pdf_tools", "body"))
	p.SkillValid = false
	if err := s.RecordRemotePreviewFor(uid, agent.ID, req.ID, req.Instance, p); err != nil {
		t.Fatal(err)
	}
	if skip, _ := s.SkillCopySkipFor(uid, item.id); skip != 0 {
		t.Fatalf("an unreadable SKILL.md has no file to leave out: %d", skip)
	}
	if _, err := s.db.Exec(`UPDATE library_items SET copy_skip=1 WHERE user_id=? AND id=?`, uid, item.id); err != nil {
		t.Fatal(err)
	}
	if n, err := s.RetrySkillCopiesFor(uid, []string{item.id}, false); err != nil || n != 1 {
		t.Fatalf("retry: n=%d err=%v", n, err)
	}
	if skip, _ := s.SkillCopySkipFor(uid, item.id); skip != 1 {
		t.Fatalf("a plain Retry leaves the choice to the person: %d", skip)
	}
	if err := s.SetSkillCopyProblemFor(uid, item.id, "The skill is no longer at its original link"); err != nil {
		t.Fatal(err)
	}
	if h, _ := s.SkillHealthFor(uid, time.Now()); h[item.id].CanSkipFile {
		t.Fatalf("another problem offers no file to leave out: %+v", h[item.id])
	}
}

// A person's own import of a skill the library lists as waiting reaches their
// review as it is: a refused file neither fails it nor leaves the file out by
// itself, even when the skill is set to copy without such files, and Retry or
// Copy without it does not take the review away.
func TestAPersonsOwnImportOfAWaitingSkillKeepsItsReview(t *testing.T) {
	s, uid, agent, _ := observationFixture(t)
	item := localItem(t, s, uid, agent.Host, "pdf_tools")
	if _, err := s.ClaimRemoteImportFor(uid, agent.ID, strings.Repeat("a", 48)); err != nil {
		t.Fatal(err)
	}
	req, err := s.CreateRemoteImportFor(uid, RemoteImportCreate{RequestKey: "browser_" + strings.Repeat("b", 24), AgentID: agent.ID, EnvironmentID: EnvironmentIDFor(uid, agent.Host, "agents", ""), Name: "pdf_tools"})
	if err != nil || req.SyncSkillID != "local/pdf_tools" {
		t.Fatalf("the import does not fill the waiting skill: %+v %v", req, err)
	}
	if _, err = s.ClaimRemoteImportFor(uid, agent.ID, req.Instance); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`UPDATE library_items SET copy_skip=? WHERE user_id=? AND id=?`, SkillCopySkipChosen, uid, item.id); err != nil {
		t.Fatal(err)
	}
	files := append(contentFiles("pdf_tools", "body"), skillbundle.ContentFile{Path: "assets/settings.json", Data: []byte("{}")})
	if err = s.RecordRemotePreviewFor(uid, agent.ID, req.ID, req.Instance, remotePreview(t, files)); err != nil {
		t.Fatal(err)
	}
	got, _ := s.RemoteImportFor(uid, req.ID)
	var problem string
	_ = s.db.QueryRow(`SELECT copy_problem FROM library_items WHERE user_id=? AND id=?`, uid, item.id).Scan(&problem)
	if got.State != "reviewing" || len(got.Excluded) != 0 || problem != "" {
		t.Fatalf("state=%q excluded=%v problem=%q", got.State, got.Excluded, problem)
	}
	for _, without := range []bool{false, true} {
		if _, err = s.RetrySkillCopiesFor(uid, []string{item.id}, without); err != nil {
			t.Fatal(err)
		}
		if again, err := s.RemoteImportFor(uid, req.ID); err != nil || again.State != "reviewing" {
			t.Fatalf("retry (without=%v) took the review away: %+v %v", without, again, err)
		}
	}
}

// A database from before the fix can hold failed and completed captures for
// one name. Asking again for an item with no content ignores the completed one
// (it belonged to an item kept earlier) and removes it, but keeps counting the
// failed one.
func TestCaptureIgnoresFinishedRequestsOfAnEarlierItem(t *testing.T) {
	s, uid, agent, _ := observationFixture(t)
	if err := s.SetAgentSkillsProtocolFor(uid, agent.ID, CurrentSkillsProtocol); err != nil {
		t.Fatal(err)
	}
	m, err := skillbundle.FromContents(machineImportFixture(t).Files)
	if err != nil {
		t.Fatal(err)
	}
	reportOf(t, s, uid, agent.ID, time.Now(), unknownOn("demo", m.Digest))
	kept, err := s.KeepNewSkillsFor(uid, []string{"demo"}, SkillActive, "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	k := kept[0]
	if _, err = s.ClaimRemoteImportFor(uid, agent.ID, strings.Repeat("a", 48)); err != nil {
		t.Fatal(err)
	}
	for _, state := range []string{"failed", "completed"} {
		if _, err = s.db.Exec(`INSERT INTO machine_import_requests(id,user_id,agent_id,request_key,state,data,created_at) VALUES(?,?,?,?,?,?,?)`,
			"old_"+state, uid, agent.ID, "old_key_"+state, state, `{"syncSkillId":"local/demo"}`, time.Now().UnixMilli()-1000); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.RequestSkillCaptureFor(uid, k.Item, k.AgentID, k.Folder+"/"+k.Name); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	rows, err := s.db.Query(`SELECT state,count(*) FROM machine_import_requests WHERE user_id=? AND json_extract(data,'$.syncSkillId')='local/demo' GROUP BY state`, uid)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var state string
		var n int
		if err := rows.Scan(&state, &n); err != nil {
			t.Fatal(err)
		}
		counts[state] = n
	}
	if counts["queued"] != 1 || counts["completed"] != 0 || counts["failed"] != 1 {
		t.Fatalf("requests for local/demo by state: %v", counts)
	}
}

// When the machine has failed to send a copy three times, the page says why,
// and for a copy reet could not read, what in it stopped that.
func TestCaptureProblemSaysWhy(t *testing.T) {
	s, uid, agent, _ := observationFixture(t)
	if err := s.SetAgentSkillsProtocolFor(uid, agent.ID, CurrentSkillsProtocol); err != nil {
		t.Fatal(err)
	}
	m, err := skillbundle.FromContents(machineImportFixture(t).Files)
	if err != nil {
		t.Fatal(err)
	}
	reportOf(t, s, uid, agent.ID, time.Now(), unknownOn("demo", m.Digest))
	kept, err := s.KeepNewSkillsFor(uid, []string{"demo"}, SkillActive, "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	k := kept[0]
	grant, err := s.PrepareContentObservationFor(uid, agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	report := observationReport(grant)
	report.Scopes[0].Complete = false
	report.Scopes[0].Skills[0].Complete = false
	report.Scopes[0].Skills[0].Digest = ""
	report.Scopes[0].Skills[0].Issues = []string{"symlink"}
	if err = s.RecordContentObservationFor(uid, agent.ID, report); err != nil {
		t.Fatal(err)
	}
	instance := strings.Repeat("a", 48)
	if _, err = s.ClaimRemoteImportFor(uid, agent.ID, instance); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < libraryCaptureAttempts; i++ {
		if err = s.RequestSkillCaptureFor(uid, k.Item, k.AgentID, k.Folder+"/"+k.Name); err != nil {
			t.Fatal(err)
		}
		var id string
		if err = s.db.QueryRow(`SELECT id FROM machine_import_requests WHERE user_id=? AND state NOT IN ('failed','expired','cancelled')`, uid).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if err = s.FailRemoteImportFor(uid, agent.ID, id, instance, "capture_failed"); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.RequestSkillCaptureFor(uid, k.Item, k.AgentID, k.Folder+"/"+k.Name); err != nil {
		t.Fatal(err)
	}
	var problem string
	if err = s.db.QueryRow(`SELECT copy_problem FROM library_items WHERE user_id=? AND id=?`, uid, k.Item).Scan(&problem); err != nil {
		t.Fatal(err)
	}
	want := "laptop did not send its files after 3 tries: reet couldn't read it (it holds a link)"
	if problem != want {
		t.Fatalf("copy problem %q, want %q", problem, want)
	}
}
