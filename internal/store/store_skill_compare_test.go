package store

import (
	"errors"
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
