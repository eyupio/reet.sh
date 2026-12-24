package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/contentobs"
)

func TestCompareSharedSkillFilesFor(t *testing.T) {
	s, uid, a, env := observationFixture(t)
	for _, name := range []string{"clear", "different", "missing", "duplicate", "demo"} {
		savedWrittenSkill(t, s, uid, name, false)
	}
	check := func(at time.Time, state string, skills ...SharedSkillMatch) {
		t.Helper()
		got, err := s.CompareSharedSkillFilesFor(uid, a.ID, at)
		if err != nil || got.State != state || len(got.Skills) != len(skills) || len(skills) > 0 && !reflect.DeepEqual(got.Skills, skills) {
			t.Fatalf("comparison: %+v, %v; want %s %+v", got, err, state, skills)
		}
	}
	check(time.Now(), "not_reported")
	g, err := s.PrepareContentObservationFor(uid, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	r := observationReport(g)
	info := r.Scopes[0].Skills[0]
	obs := func(name, digest string) contentobs.Skill {
		out := info
		out.Name, out.Digest = name, digest
		return out
	}
	digest := map[string]string{}
	for _, want := range desiredAt(t, s, uid, time.Now().Add(SkillGrace)).Active {
		digest[want.Name] = want.Digest
	}
	r.Scopes[0].Skills = []contentobs.Skill{
		obs("clear", digest["clear"]), obs("different", strings.Repeat("b", 64)),
		obs("duplicate", digest["duplicate"]), obs("Duplicate", digest["duplicate"]),
		obs("local", strings.Repeat("c", 64)), obs("DEMO", digest["demo"]),
	}
	if err := s.RecordContentObservationFor(uid, a.ID, r); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(SkillGrace)
	check(at, "compared", SharedSkillMatch{"clear", "match"}, SharedSkillMatch{"demo", "unknown"},
		SharedSkillMatch{"different", "different"}, SharedSkillMatch{"duplicate", "unknown"},
		SharedSkillMatch{"local", "local"}, SharedSkillMatch{"missing", "missing"})
	check(at.Add(time.Duration(contentobs.FreshMillis)*time.Millisecond), "stale")
	if _, err := s.CompareSharedSkillFilesFor(uid+1, a.ID, at); !errors.Is(err, ErrRemoteNotFound) {
		t.Fatalf("another account saw this enrolment: %v", err)
	}
	if err := s.ControlSyncAgent(uid, a.ID, "pause"); err != nil {
		t.Fatal(err)
	}
	check(at, "paused")
	if err := s.ControlSyncAgent(uid, a.ID, "resume"); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordInventoryFor(uid, env, false, MachineInfo{}); err != nil {
		t.Fatal(err)
	}
	check(at, "not_reported")
	g, err = s.PrepareContentObservationFor(uid, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	r.ScanID, r.Scopes[0].Complete = g.ScanID, false
	if err := s.RecordContentObservationFor(uid, a.ID, r); err != nil {
		t.Fatal(err)
	}
	check(at, "incomplete")
}

func TestFirstSkillSyncPreviewIsConditionalAndReadOnly(t *testing.T) {
	s, uid, a, env := observationFixture(t)
	candidate := savedWrittenSkill(t, s, uid, "can-add", false)
	match := savedWrittenSkill(t, s, uid, "exact", false)
	savedWrittenSkill(t, s, uid, "collision", false)
	archived := savedWrittenSkill(t, s, uid, "archived-local", false)
	at := time.Now()
	if err := s.SetSkillStatusFor(uid, []string{archived.id}, SkillArchived, at.Add(-2*SkillGrace)); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAgentSkillsProtocolFor(uid, a.ID, CurrentSkillsProtocol); err != nil {
		t.Fatal(err)
	}
	grant, err := s.PrepareContentObservationFor(uid, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	r := observationReport(grant)
	matchItem, err := s.LibraryItemFor(uid, match.id)
	if err != nil {
		t.Fatal(err)
	}
	exact := r.Scopes[0].Skills[0]
	exact.Name, exact.Digest = "exact", matchItem.Digest
	collision := exact
	collision.Name = "Collision"
	local := exact
	local.Name = "archived-local"
	r.Scopes[0].Skills = []contentobs.Skill{exact, collision, local}
	if err := s.RecordContentObservationFor(uid, a.ID, r); err != nil {
		t.Fatal(err)
	}
	before := desiredAt(t, s, uid, at.Add(SkillGrace))
	if len(before.Remove) == 0 {
		t.Fatal("fixture needs a legacy removal to prove it is not previewed")
	}
	preview := func(at time.Time) SharedSkillComparison {
		t.Helper()
		got, err := s.CompareSharedSkillFilesFor(uid, a.ID, at)
		if err != nil || got.Preview.Folder != "~/.agents/skills" || got.Preview.Machine != a.Host {
			t.Fatalf("preview: %+v, %v", got, err)
		}
		return got
	}
	if got := preview(at); got.Preview.Access != "unknown" {
		t.Fatalf("no machine write report: %+v", got)
	}
	for _, tc := range []struct{ blocked, access, action string }{
		{"allow-apply", "scan-only", "candidate"}, {"", "legacy", "candidate"},
		{"locked", "locked", "review"}, {"other-enrolment", "other-enrolment", "review"},
	} {
		if err := s.RecordSkillReportFor(uid, a.ID, SkillReport{Blocked: tc.blocked}, at); err != nil {
			t.Fatal(err)
		}
		got := preview(at)
		want := []FirstSkillSyncEntry{
			{Name: "archived-local", Action: "leave", Path: "~/.agents/skills/archived-local"},
			{Name: "can-add", Action: tc.action, Path: "~/.agents/skills/can-add", Revision: candidate.revision},
			{Name: "collision", Action: "review"},
			{Name: "exact", Action: "match", Path: "~/.agents/skills/exact", Revision: match.revision},
		}
		if got.Preview.Access != tc.access || !reflect.DeepEqual(got.Preview.Entries, want) {
			t.Fatalf("%s: got %+v; want %+v", tc.access, got.Preview, want)
		}
	}
	future := at.Add(6 * time.Minute)
	if got := preview(future); got.Preview.Access != "offline" || len(got.Preview.Entries) != 0 {
		t.Fatalf("old report produced a plan: %+v", got)
	}
	if err := s.SetAgentSkillsProtocolFor(uid, a.ID, CurrentSkillsProtocol-1); err != nil {
		t.Fatal(err)
	}
	if got := preview(at); got.Preview.Access != SkillsNeedUpdate || got.Preview.Entries[1].Action != "review" {
		t.Fatalf("old connector produced an addition: %+v", got)
	}
	if err := s.RecordInventoryFor(uid, env, false, MachineInfo{}); err != nil {
		t.Fatal(err)
	}
	if got := preview(at); len(got.Preview.Entries) != 0 {
		t.Fatalf("superseded observation produced entries: %+v", got)
	}
	if after := desiredAt(t, s, uid, at.Add(SkillGrace)); !reflect.DeepEqual(before, after) {
		t.Fatal("preview changed existing fleet policy")
	}
}

// followFixture is a machine whose folders have each been scanned, and a
// library with demo and Notes Active, held Active without content, old
// Archived and older Deleted. record sends one whole report of the given
// folders, named "agent" or "agent project".
func followFixture(t *testing.T) (s *Store, uid int64, a SyncAgent, digest map[string]string, record func(map[string][]contentobs.Skill)) {
	t.Helper()
	s, uid, a, _ = observationFixture(t)
	past := time.Now().Add(-2 * SkillGrace)
	for _, name := range []string{"demo", "notes", "old", "older"} {
		item := savedWrittenSkill(t, s, uid, name, false)
		var err error
		switch name {
		case "notes": // a skill kept from a machine may have capitals
			_, err = s.db.Exec(`UPDATE library_items SET name='Notes' WHERE id=?`, item.id)
		case "old":
			err = s.SetSkillStatusFor(uid, []string{item.id}, SkillArchived, past)
		case "older":
			err = s.DeleteSkillsFor(uid, []string{item.id}, false, past)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.db.Exec(`INSERT INTO library_items(user_id,id,item_type,name,status,created_at,updated_at) VALUES(?,'held',?,'held',?,1,1)`, uid, LibrarySkill, SkillActive); err != nil {
		t.Fatal(err)
	}
	digest = map[string]string{}
	for _, want := range desiredAt(t, s, uid, time.Now()).Active {
		digest[want.Name] = want.Digest
	}
	record = func(folders map[string][]contentobs.Skill) {
		t.Helper()
		scopes := []contentobs.Scope{}
		for folder, skills := range folders {
			agent, project, _ := strings.Cut(folder, " ")
			if err := s.TouchEnvironmentFor(uid, a.Host, agent, project, ""); err != nil {
				t.Fatal(err)
			}
			if err := s.RecordInventoryFor(uid, EnvironmentIDFor(uid, a.Host, agent, project), true, MachineInfo{}); err != nil {
				t.Fatal(err)
			}
			scope := contentobs.Scope{Agent: agent, Project: project, Complete: true, Skills: append([]contentobs.Skill{}, skills...)}
			for _, skill := range skills {
				scope.Complete = scope.Complete && skill.Complete
			}
			scopes = append(scopes, scope)
		}
		g, err := s.PrepareContentObservationFor(uid, a.ID)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.RecordContentObservationFor(uid, a.ID, contentobs.Report{SchemaVersion: contentobs.Version, ScanID: g.ScanID, ObservedAt: now(), Scopes: scopes}); err != nil {
			t.Fatal(err)
		}
	}
	return
}

func observed(name, digest string) contentobs.Skill {
	skill := observationReport(contentobs.Grant{}).Scopes[0].Skills[0]
	skill.Name, skill.Digest = name, digest
	return skill
}

// unread is a skill the connector named but could not read, such as one linked to a folder elsewhere.
func unread(name string) contentobs.Skill {
	skill := observed(name, "")
	skill.Complete, skill.Files, skill.Issues = false, 0, []string{"root_not_regular_directory"}
	return skill
}

func TestLibraryFollowNamesWhatWouldChange(t *testing.T) {
	s, uid, a, digest, record := followFixture(t)
	savedWrittenSkill(t, s, uid, "synced", false)
	digest["synced"] = desiredAt(t, s, uid, time.Now()).Active[2].Digest
	other := strings.Repeat("b", 64)
	demo, notes, synced := observed("demo", digest["demo"]), observed("Notes", digest["Notes"]), observed("synced", digest["synced"])
	type folders = map[string][]contentobs.Skill
	all := []contentobs.Skill{demo, notes, synced}
	for _, tc := range []struct {
		name    string
		holds   folders
		add     []string
		replace []string
		remove  []LibraryFollowRemoval
		leave   int
	}{
		{name: "none of the folders", holds: folders{}, add: []string{"demo", "Notes", "synced"}},
		{name: "only folders that do not follow", holds: folders{"codex": {observed("demo", other), observed("old", other), observed("mine", other)}, "agents /work": {observed("demo", other), observed("mine", other)}},
			add: []string{"demo", "Notes", "synced"}},
		{name: "the library already", holds: folders{"agents": all, "claude": {demo, notes}, "opencode": all, "cursor": all}},
		{name: "missing from the shared folder", holds: folders{"agents": {demo, synced}, "opencode": all}, add: []string{"Notes"}},
		{name: "missing where Claude Code is", holds: folders{"agents": all, "claude": {}}, add: []string{"demo", "Notes"}},
		{name: "missing where OpenCode is", holds: folders{"agents": all, "opencode": {demo}}, add: []string{"Notes", "synced"}},
		{name: "an empty Cursor folder may not exist", holds: folders{"agents": all, "cursor": {}}},
		{name: "missing from a Cursor folder in use", holds: folders{"agents": all, "cursor": {demo, notes}}, add: []string{"synced"}},
		{name: "other files in one folder only", holds: folders{"claude": {observed("demo", other)}}, add: []string{"Notes", "synced"}, replace: []string{"demo"}},
		{name: "several to replace", holds: folders{"agents": {observed("Notes", other), demo, synced}, "opencode": {notes, observed("demo", other), synced}}, replace: []string{"demo", "Notes"}},
		{name: "two copies that differ in case", holds: folders{"agents": {demo, observed("DEMO", digest["demo"]), notes, synced}}, replace: []string{"demo"}},
		{name: "one copy in another case", holds: folders{"agents": {observed("DEMO", digest["demo"]), notes, synced}}},
		{name: "Claude Code's own name", holds: folders{"agents": all, "claude": {demo, notes, observed("synced", other)}}},
		{name: "Archived and Deleted", holds: folders{"agents": append([]contentobs.Skill{observed("Older", other)}, all...), "claude": {demo, notes, observed("old", other)}},
			remove: []LibraryFollowRemoval{{Name: "old", Reason: "archived"}, {Name: "older", Reason: "deleted"}}},
		{name: "skills reet does not manage", holds: folders{"agents": append([]contentobs.Skill{observed("mine", other), observed("caf\u00e9", other), observed("held", other)}, all...), "claude": {demo, notes, observed("Mine", other), observed("cafe\u0301", other)}},
			leave: 3},
		{name: "an unreadable copy of an Active skill", holds: folders{"agents": all, "claude": {unread("demo"), notes}}, replace: []string{"demo"}},
		{name: "an unreadable copy of an Archived skill", holds: folders{"agents": append([]contentobs.Skill{unread("old")}, all...)}, remove: []LibraryFollowRemoval{{Name: "old", Reason: "archived"}}},
		{name: "an unreadable copy of a skill reet does not manage", holds: folders{"agents": append([]contentobs.Skill{unread("mine")}, all...)}, leave: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record(tc.holds)
			got, err := s.CompareSharedSkillFilesFor(uid, a.ID, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			want := LibraryFollow{State: "compared", ReportedAt: got.Library.ReportedAt, Add: append([]string{}, tc.add...), Replace: append([]string{}, tc.replace...), Remove: append([]LibraryFollowRemoval{}, tc.remove...), Leave: tc.leave}
			if got.Library.ReportedAt == 0 || !reflect.DeepEqual(got.Library, want) {
				t.Fatalf("got %+v; want %+v", got.Library, want)
			}
		})
	}
	// Claude Code's own synced folder is not taken off either.
	if err := s.SetSkillStatusFor(uid, []string{skillStateNamed(t, s, uid, "synced").id}, SkillArchived, time.Now().Add(-2*SkillGrace)); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		folder string
		remove int
	}{{"claude", 0}, {"agents", 1}} {
		record(folders{tc.folder: {demo, notes, synced}})
		if got, err := s.CompareSharedSkillFilesFor(uid, a.ID, time.Now()); err != nil || len(got.Library.Remove) != tc.remove || got.Library.Leave != 0 {
			t.Fatalf("Archived synced in %s: %+v / %v", tc.folder, got.Library, err)
		}
	}
	// The removal list ignores case in ASCII letters only, the pass in every letter.
	for _, name := range []string{"École", "école"} {
		if _, err := s.db.Exec(`INSERT INTO skill_removals(user_id,name,reason,created_at) VALUES(?,?,'archived',1)`, uid, name); err != nil {
			t.Fatal(err)
		}
	}
	record(folders{"agents": {demo, notes, observed("école", other)}})
	if got, err := s.CompareSharedSkillFilesFor(uid, a.ID, time.Now()); err != nil || len(got.Library.Remove) != 1 || !SameSkillName(got.Library.Remove[0].Name, "école") || got.Library.Leave != 0 {
		t.Fatalf("one skill on the removal list twice: %+v / %v", got.Library, err)
	}
}

// The pass refuses a skill whose digest is not one, so nothing is said of it, there or not.
func TestLibraryFollowSkipsAnActiveSkillWithNoValidDigest(t *testing.T) {
	got := libraryFollowLists(DesiredState{Active: []DesiredSkill{{Name: "absent"}, {Name: "held", Digest: "not-a-digest"}}},
		map[string]map[string][]contentobs.Skill{"agents": {"held": {observed("held", strings.Repeat("b", 64))}}})
	if want := (LibraryFollow{Add: []string{}, Replace: []string{}, Remove: []LibraryFollowRemoval{}}); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v; want %+v", got, want)
	}
}

func TestLibraryFollowSaysWhenItCannotCompare(t *testing.T) {
	s, uid, a, digest, record := followFixture(t)
	check := func(when string, at time.Time, state string) LibraryFollow {
		t.Helper()
		got, err := s.CompareSharedSkillFilesFor(uid, a.ID, at)
		if err != nil {
			t.Fatal(err)
		}
		l := got.Library
		if l.State != state || l.ReportedAt == 0 && (state == "compared" || state == "stale") || l.ReportedAt != 0 && state == "not_reported" {
			t.Fatalf("%s: %+v; want %s", when, l, state)
		}
		if state != "compared" {
			raw, err := json.Marshal(l)
			if err != nil || !strings.HasSuffix(string(raw), `"add":[],"replace":[],"remove":[],"leave":0}`) {
				t.Fatalf("%s: %s / %v", when, raw, err)
			}
		}
		return l
	}
	grant := func() {
		t.Helper()
		if _, err := s.PrepareContentObservationFor(uid, a.ID); err != nil {
			t.Fatal(err)
		}
	}
	scan := func(agent, project string, complete bool) {
		t.Helper()
		if err := s.TouchEnvironmentFor(uid, a.Host, agent, project, ""); err != nil {
			t.Fatal(err)
		}
		if err := s.RecordInventoryFor(uid, EnvironmentIDFor(uid, a.Host, agent, project), complete, MachineInfo{}); err != nil {
			t.Fatal(err)
		}
	}
	stale := time.Duration(contentobs.FreshMillis+1000) * time.Millisecond
	// reet's own row on a machine is no folder, and never complete.
	if err := s.RegisterMachineFor(uid, MachineInfo{Host: a.Host}); err != nil {
		t.Fatal(err)
	}
	check("before any scan", time.Now(), "not_reported")
	scan("codex", "", false)
	check("a first scan that did not finish", time.Now(), "incomplete")
	scan("codex", "", true)
	grant()
	check("while the first scan runs", time.Now(), "not_reported")

	for name, holds := range map[string]map[string][]contentobs.Skill{
		"a report with no folders": {},
		"a report with folders":    {"agents": {observed("demo", digest["demo"])}, "claude": {observed("demo", strings.Repeat("b", 64))}},
		"a report of projects":     {"claude /work": {observed("demo", digest["demo"])}},
	} {
		record(holds)
		first := check(name, time.Now(), "compared")
		grant()
		if next := check(name+", next scan granted", time.Now(), "compared"); !reflect.DeepEqual(next, first) {
			t.Fatalf("%s: granting the next scan changed %+v to %+v", name, first, next)
		}
		check(name+", five minutes on", time.Now().Add(stale), "stale")
		if err := s.ControlSyncAgent(uid, a.ID, "pause"); err != nil {
			t.Fatal(err)
		}
		check(name+", paused", time.Now().Add(stale), "paused")
		if err := s.ControlSyncAgent(uid, a.ID, "resume"); err != nil {
			t.Fatal(err)
		}
	}

	// Names may be missing from a folder's list only when more than its unreadable skills keep it from being whole.
	short := func(folder string) {
		t.Helper()
		if _, err := s.db.Exec(`UPDATE content_observation_scopes SET complete=0 WHERE agent=? AND project=''`, folder); err != nil {
			t.Fatal(err)
		}
	}
	record(map[string][]contentobs.Skill{"agents": {observed("demo", digest["demo"])}, "claude": {unread("mine")}})
	check("a skill in Claude Code's folder could not be read", time.Now(), "compared")
	record(map[string][]contentobs.Skill{"agents": {observed("demo", digest["demo"])}, "claude": {}, "codex": {}})
	short("codex")
	check("a folder that does not follow was cut short", time.Now(), "compared")
	short("claude")
	check("Claude Code's folder was cut short", time.Now(), "incomplete")
	many := make([]contentobs.Skill, contentobs.MaxSkills-1)
	for i := range many {
		many[i] = observed(fmt.Sprintf("skill-%d", i), digest["demo"])
	}
	record(map[string][]contentobs.Skill{"claude": {unread("mine")}, "claude /work": many[1:]})
	check("one skill under the limit", time.Now(), "compared")
	record(map[string][]contentobs.Skill{"claude": {unread("mine")}, "claude /work": many})
	check("the skill limit, and a skill in Claude Code's folder could not be read", time.Now(), "too_many")
	record(map[string][]contentobs.Skill{"claude": {observed("mine", digest["demo"])}, "claude /work": many})
	check("the skill limit reached after Claude Code's folder", time.Now(), "compared")
	short("claude")
	check("the skill limit cut Claude Code's folder short", time.Now(), "too_many")
	if _, err := s.db.Exec(`UPDATE environment_scans SET complete=0 WHERE env_id=?`, EnvironmentIDFor(uid, a.Host, "claude", "")); err != nil {
		t.Fatal(err)
	}
	check("the skill limit, and a scan of Claude Code's folder that did not finish", time.Now(), "incomplete")

	record(map[string][]contentobs.Skill{"agents": {}, "claude": {}, "codex": {}})
	scan("codex", "", true)
	check("a newer scan of a folder that does not follow", time.Now(), "compared")
	scan("claude", "", true)
	check("a newer scan of Claude Code's folder", time.Now(), "not_reported")
	// The connector sends no report after a scan that did not finish, whichever folder stopped it.
	for _, folder := range [][2]string{{"claude", ""}, {"codex", ""}, {"claude", "/work"}} {
		record(map[string][]contentobs.Skill{"agents": {}, "claude": {}})
		scan("claude", "", true)
		scan(folder[0], folder[1], false)
		check("a newer scan of "+folder[0]+" "+folder[1]+" that did not finish", time.Now(), "incomplete")
		scan(folder[0], folder[1], true)
	}
	// A folder made since the report is not in it, and may hold what the pass would replace.
	for folder, states := range map[string][2]string{"claude": {"incomplete", "not_reported"}, "codex": {"compared", "compared"}} {
		for i, complete := range []bool{false, true} {
			record(map[string][]contentobs.Skill{"claude /work": {}})
			if _, err := s.db.Exec(`UPDATE content_observation_scopes SET received_at=received_at-1000`); err != nil {
				t.Fatal(err)
			}
			if _, err := s.db.Exec(`UPDATE environment_scans SET scanned_at=1`); err != nil {
				t.Fatal(err)
			}
			check("a folder last scanned before the report", time.Now(), "compared")
			scan(folder, "", complete)
			check(fmt.Sprintf("%s's folder made since the report, scan finished %v", folder, complete), time.Now(), states[i])
		}
	}
	record(map[string][]contentobs.Skill{})
	scan("codex", "", false)
	check("no report since a scan that did not finish", time.Now().Add(stale), "incomplete")
	// A project taken off the machine keeps the last scan it had.
	record(map[string][]contentobs.Skill{"claude": {}})
	if _, err := s.db.Exec(`UPDATE environment_scans SET complete=0,scanned_at=1 WHERE env_id<>?`, EnvironmentIDFor(uid, a.Host, "claude", "")); err != nil {
		t.Fatal(err)
	}
	check("an unfinished scan from before the report", time.Now().Add(stale), "stale")
	scan("claude", "", true)
	check("an unfinished scan from before the report, and a newer scan", time.Now(), "not_reported")

	record(map[string][]contentobs.Skill{"agents": {}, "claude": {}})
	if _, err := s.db.Exec(`UPDATE environment_scans SET complete=0 WHERE env_id=?`, EnvironmentIDFor(uid, a.Host, "claude", "")); err != nil {
		t.Fatal(err)
	}
	check("a scan of Claude Code's folder that did not finish", time.Now(), "incomplete")
}
