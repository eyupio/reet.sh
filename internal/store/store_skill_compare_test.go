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
