package store

import (
	"slices"
	"testing"

	"github.com/eyupio/reet.sh/internal/ref"
)

func TestPruneEmptyServerEnvironmentsOnlyRemovesOldEmptyReports(t *testing.T) {
	s := newStore(t)
	owner, err := s.DefaultOwner()
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"old", "fresh", "busy"} {
		if err := s.TouchEnvironmentFor(owner, host, "reet-server", "", ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.UpsertLocalFor(owner, "installed", Patch{}); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordEnvironmentFor(owner, "local/installed", "busy", "reet-server", "", "", ""); err != nil {
		t.Fatal(err)
	}
	cutoff := now() - 10*24*60*60*1000
	if _, err := s.db.Exec(`UPDATE environments SET last_seen=? WHERE id IN (?,?)`,
		cutoff, EnvironmentIDFor(owner, "old", "reet-server", ""), EnvironmentIDFor(owner, "busy", "reet-server", "")); err != nil {
		t.Fatal(err)
	}
	deleted, err := s.PruneEmptyServerEnvironmentsFor(owner, 7)
	if err != nil || deleted != 1 {
		t.Fatalf("prune: %d %v", deleted, err)
	}
	envs, err := s.ListEnvironmentsFor(owner)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, env := range envs {
		seen[env.Host] = true
	}
	if seen["old"] {
		t.Fatal("old empty report survived")
	}
	if !seen["fresh"] || !seen["busy"] {
		t.Fatalf("prune removed the wrong reports: %+v", seen)
	}
}

func TestAutomaticPruneSettingRunsOnHeartbeat(t *testing.T) {
	s := newStore(t)
	owner, err := s.DefaultOwner()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.TouchEnvironmentFor(owner, "stale", "reet-server", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE environments SET last_seen=? WHERE id=?`,
		now()-30*24*60*60*1000, EnvironmentIDFor(owner, "stale", "reet-server", "")); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting("prune_server_environments_days", "7"); err != nil {
		t.Fatal(err)
	}
	if err := s.RegisterMachineFor(owner, MachineInfo{Host: "live", Server: true}); err != nil {
		t.Fatal(err)
	}
	envs, err := s.ListEnvironmentsFor(owner)
	if err != nil {
		t.Fatal(err)
	}
	for _, env := range envs {
		if env.Host == "stale" {
			t.Fatal("heartbeat did not apply the prune setting")
		}
	}
}

// A library skill and the machine sighting row that joined it are one library
// item, so they are not a duplicate of each other.
func TestFindDuplicatesSkipsAGroupThatIsOneLibraryItem(t *testing.T) {
	s := newStore(t)
	owner, err := s.DefaultOwner()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpsertFor(owner, ref.Ref{ID: "acme/skills/tidy-me", Source: "acme/skills", Slug: "tidy-me", SourceType: "github"}, Patch{}); err != nil {
		t.Fatal(err)
	}
	// The sighting row of the same name joins the same library item.
	if _, err := s.UpsertLocalFor(owner, "tidy-me", Patch{}); err != nil {
		t.Fatal(err)
	}
	skills, _, err := s.ListFor(owner, Filter{})
	if err != nil || len(skills) != 2 || skills[0].LibraryItemID == "" || skills[0].LibraryItemID != skills[1].LibraryItemID {
		t.Fatalf("setup: %+v %v", skills, err)
	}
	groups, err := s.FindDuplicatesFor(owner)
	if err != nil || len(groups) != 0 {
		t.Fatalf("groups=%+v err=%v", groups, err)
	}
}

func TestServerReportsArePrunedAfterADayUnlessTurnedOff(t *testing.T) {
	for _, tc := range []struct {
		setting string
		want    []string
	}{{"", []string{"busy", "live"}}, {"0", []string{"busy", "live", "old-container"}}, {"7", []string{"busy", "live", "old-container"}}} {
		s := newStore(t)
		owner, _ := s.DefaultOwner()
		for _, host := range []string{"old-container", "busy"} { // both last seen two days ago; busy still lists a skill
			_ = s.TouchEnvironmentFor(owner, host, "reet-server", "", "")
			_, _ = s.db.Exec(`UPDATE environments SET last_seen=? WHERE id=?`, now()-2*24*60*60*1000, EnvironmentIDFor(owner, host, "reet-server", ""))
		}
		_, _ = s.UpsertLocalFor(owner, "installed", Patch{})
		_ = s.RecordEnvironmentFor(owner, "local/installed", "busy", "reet-server", "", "", "")
		if tc.setting != "" {
			_ = s.SetSetting("prune_server_environments_days", tc.setting)
		}
		_ = s.RegisterMachineFor(owner, MachineInfo{Host: "live", Server: true})
		envs, err := s.ListEnvironmentsFor(owner)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, env := range envs {
			if env.Agent == "reet-server" {
				got = append(got, env.Host)
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, tc.want) {
			t.Errorf("setting %q: server reports %v, want %v", tc.setting, got, tc.want)
		}
	}
}
