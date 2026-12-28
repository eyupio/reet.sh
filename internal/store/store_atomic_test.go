package store

import (
	"slices"
	"testing"
	"time"
)

// refuse makes every write to a table fail, as a full disk would.
func refuse(t *testing.T, s *Store, on string) {
	t.Helper()
	if _, err := s.db.Exec(`CREATE TRIGGER refused BEFORE ` + on + ` BEGIN SELECT RAISE(ABORT, 'refused'); END`); err != nil {
		t.Fatal(err)
	}
}

func atomicUser(t *testing.T) (*Store, User) {
	t.Helper()
	s := newStore(t)
	u, err := s.CreateUser("ada@example.com", "Ada", "member", "old hash")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"here", "there"} {
		if err := s.CreateSession(id, u.ID, time.Now().Add(time.Hour).UnixMilli(), id); err != nil {
			t.Fatal(err)
		}
	}
	return s, u
}

func TestAnAccountsRoleAndStateAreSavedTogether(t *testing.T) {
	s, u := atomicUser(t)
	role, off := "viewer", true
	refuse(t, s, "DELETE ON sessions")
	if _, err := s.UpdateUserAccess(u.ID, &role, &off); err == nil {
		t.Fatal("the sessions could not be ended, and nothing said so")
	}
	if got, _, _ := s.UserByID(u.ID); got.Role != "member" || got.DisabledAt != 0 {
		t.Errorf("a refused save left %+v", got)
	}
	if _, err := s.db.Exec(`DROP TRIGGER refused`); err != nil {
		t.Fatal(err)
	}
	ended, err := s.UpdateUserAccess(u.ID, &role, &off)
	slices.Sort(ended)
	if got, _, _ := s.UserByID(u.ID); err != nil || got.Role != "viewer" || got.DisabledAt == 0 || !slices.Equal(ended, []string{"here", "there"}) {
		t.Errorf("%+v, ended %v, %v", got, ended, err)
	}
	if can, err := s.CanChangeMachines(u.ID); can || err != nil {
		t.Errorf("a disabled viewer can change machines: %v %v", can, err)
	}
}

func TestAPasswordIsNotChangedWhenItsSessionsStay(t *testing.T) {
	s, u := atomicUser(t)
	refuse(t, s, "DELETE ON sessions")
	if _, err := s.SetUserPasswordKeep(u.ID, "new hash", "here"); err == nil {
		t.Error("a change said nothing")
	}
	if _, err := s.SetUserPassword(u.ID, "new hash"); err == nil {
		t.Error("a reset said nothing")
	}
	var hash string
	if err := s.db.QueryRow(`SELECT password_hash FROM users WHERE id=?`, u.ID).Scan(&hash); err != nil || hash != "old hash" {
		t.Errorf("%q %v", hash, err)
	}
}

func TestANameAndProfileAreSavedTogether(t *testing.T) {
	s, u := atomicUser(t)
	p, err := s.ProfileFor(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	refuse(t, s, "INSERT ON user_profiles")
	if err := s.SaveNameAndProfileFor(u.ID, "Grace", p); err == nil {
		t.Error("nothing said so")
	}
	if got, _, _ := s.UserByID(u.ID); got.Name != "Ada" {
		t.Errorf("the name is %q", got.Name)
	}
}

func TestMCPSettingsAreSavedTogether(t *testing.T) {
	s, u := atomicUser(t)
	read := func() [4]any {
		t.Helper()
		on, err := s.MCPEnabled(u.ID)
		if err != nil {
			t.Fatal(err)
		}
		browser, scope, err := s.MCPBrowser(u.ID)
		if err != nil {
			t.Fatal(err)
		}
		factory, err := s.MCPFactoryAccess(u.ID)
		if err != nil {
			t.Fatal(err)
		}
		return [4]any{on, browser, scope, factory}
	}
	if err := s.SaveMCPSettings(u.ID, false, "read", nil, nil); err != nil {
		t.Fatal(err)
	}
	before, off := read(), false
	refuse(t, s, "UPDATE OF approve_merges ON mcp_access")
	if err := s.SaveMCPSettings(u.ID, true, "write", &off, &FactoryAccess{ApproveMerges: true}); err == nil {
		t.Error("nothing said so")
	}
	if after := read(); after != before {
		t.Errorf("was %+v, is %+v", before, after)
	}
}

// Nothing reads topic_skills any more, so a restore leaves it alone.
func TestRestoreWritesNoTopicSkills(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	sk := Skill{ID: "alpha/skills/review", Name: "review", SourceType: "github", Tags: []Tag{{Name: "go"}}}
	if _, err := s.RestoreSnapshotFor(uid, Snapshot{Version: 2, Skills: []Skill{sk}}); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM topic_skills`).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d rows, %v", n, err)
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM tags WHERE name='go'`).Scan(&n); err != nil || n == 0 {
		t.Errorf("the tag itself was not restored: %d, %v", n, err)
	}
}
