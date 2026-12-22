package store

import (
	"slices"
	"testing"

	"github.com/eyupio/reet.sh/internal/skillbuddy"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func TestSkillBuddyPreparedReceiptTracksRestartedStage(t *testing.T) {
	s, err := openTemplateStore(t)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	u, err := s.CreateUser("buddy@example.test", "Buddy", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	const scope = "factory:outcome:a:1"
	sk := skillbuddy.Skill{ID: "builtin:review", Name: "Review", Source: "builtin", Revision: "reviewed", Instructions: "Check tenant isolation.", State: "selected"}
	if err = s.RecordSkillBuddyFor(u.ID, scope, "", "review", sk); err != nil {
		t.Fatal(err)
	}
	for _, session := range []string{"first-run", "restarted-run"} {
		if err = s.SkillBuddyPreparedFor(u.ID, scope, session); err != nil {
			t.Fatal(err)
		}
		rows, e := s.SkillBuddyRecordsFor(u.ID, scope)
		if e != nil || len(rows) != 1 {
			t.Fatalf("receipts: %+v %v", rows, e)
		}
		if rows[0].SessionID != session || rows[0].Skill.State != "prepared" || rows[0].Skill.Instructions != sk.Instructions || rows[0].Skill.Revision != sk.Revision {
			t.Fatalf("restart receipt stale: %+v", rows[0])
		}
	}
}

func TestSkillBuddyProjectSkillsForListsWhatOtherSessionsOfTheProjectUsed(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	project := mustFP(t, s, uid, fp(a.ID, "/home/tester/site"))
	reserve := func(project string) string {
		t.Helper()
		in := terminalproto.Create{Title: "Agent", Cols: 80, Rows: 24, Tool: "claude", Dir: "/home/tester/site", ProjectID: project}
		got, created, err := s.ReserveTerminalCreateFor(uid, a.ID, syncID(), c.Generation, in)
		if err != nil || !created {
			t.Fatal(created, err)
		}
		return got.ID
	}
	one, two, three := reserve(project.ID), reserve(project.ID), reserve("")
	record := func(session, id, state string) {
		t.Helper()
		sk := skillbuddy.Skill{ID: id, Name: id, Source: "personal", State: state}
		if err := s.RecordSkillBuddyFor(uid, "session:"+session, session, "", sk); err != nil {
			t.Fatal(err)
		}
	}
	record(one, "library:a", "drafted")
	record(one, "builtin:review", "dismissed")
	record(one, "library:suggested", "suggested")
	record(three, "library:c", "drafted")
	got, err := s.SkillBuddyProjectSkillsFor(uid, project.ID, two)
	if err != nil || !slices.Equal(got, []string{"library:a"}) {
		t.Fatal(got, err)
	}
	// The session asking is left out, and a project nobody used skills in is empty.
	if got, err = s.SkillBuddyProjectSkillsFor(uid, project.ID, one); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	// Newest first, once each, ten at most.
	for i := range 12 {
		record(two, "library:n"+string(rune('a'+i)), "selected")
	}
	record(two, "library:a", "drafted")
	if got, err = s.SkillBuddyProjectSkillsFor(uid, project.ID, three); err != nil || len(got) != 10 || got[0] != "library:a" {
		t.Fatal(got, err)
	}
	if got, err = s.SkillBuddyProjectSkillsFor(uid+1, project.ID, three); err != nil || len(got) != 0 {
		t.Fatal("another account saw", got, err)
	}
}

func TestSkillBuddySentReceiptIsPreparedByTheNextStart(t *testing.T) {
	s, err := openTemplateStore(t)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	u, err := s.CreateUser("buddy@example.test", "Buddy", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	const scope = "factory:outcome:a:1"
	sk := skillbuddy.Skill{ID: "builtin:review", Name: "Review", Source: "builtin", Revision: "reviewed", Instructions: "Check tenant isolation.", State: "selected"}
	if err = s.SkillBuddySentFor(u.ID, scope, sk.ID, "running"); err != nil {
		t.Fatal(err)
	}
	if rows, _ := s.SkillBuddyRecordsFor(u.ID, scope); len(rows) != 0 {
		t.Fatalf("a receipt that was never made appeared: %+v", rows)
	}
	if err = s.RecordSkillBuddyFor(u.ID, scope, "", "review", sk); err != nil {
		t.Fatal(err)
	}
	if err = s.SkillBuddySentFor(u.ID, scope, sk.ID, "running"); err != nil {
		t.Fatal(err)
	}
	rows, _ := s.SkillBuddyRecordsFor(u.ID, scope)
	if len(rows) != 1 || rows[0].Skill.State != "sent" || rows[0].SessionID != "running" || rows[0].Skill.Instructions != sk.Instructions {
		t.Fatalf("sent receipt: %+v", rows)
	}
	if err = s.SkillBuddyPreparedFor(u.ID, scope, "restarted"); err != nil {
		t.Fatal(err)
	}
	rows, _ = s.SkillBuddyRecordsFor(u.ID, scope)
	if len(rows) != 1 || rows[0].Skill.State != "prepared" || rows[0].SessionID != "restarted" {
		t.Fatalf("the next start: %+v", rows)
	}
	// A skill taken off is not brought back as sent.
	sk.State = "dismissed"
	if err = s.RecordSkillBuddyFor(u.ID, scope, "", "review", sk); err != nil {
		t.Fatal(err)
	}
	if err = s.SkillBuddySentFor(u.ID, scope, sk.ID, "running"); err != nil {
		t.Fatal(err)
	}
	if rows, _ = s.SkillBuddyRecordsFor(u.ID, scope); rows[0].Skill.State != "dismissed" {
		t.Fatalf("a dismissed skill: %+v", rows)
	}
}
