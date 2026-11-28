package skillbuddy

import "testing"

func ids(skills []Skill) []string {
	out := make([]string, len(skills))
	for i, sk := range skills {
		out[i] = sk.ID
	}
	return out
}

func TestResolvePrefersPinThenFavouriteThenTag(t *testing.T) {
	catalogue := []Skill{
		{ID: "library:pinned", Source: "personal"},
		{ID: "library:fav", Source: "personal", Favourite: true, Tags: []string{"stage:code"}},
		{ID: "library:tag", Source: "personal", Tags: []string{"stage:code", "scenario:bugfix"}},
		{ID: "library:any", Source: "personal", Favourite: true, Tags: []string{"match:any"}},
		{ID: "library:community", Source: "community", Tags: []string{"stage:code"}},
		{ID: "library:off", Source: "personal", Disabled: true, Tags: []string{"stage:code"}},
	}
	prefs := SkillPreferences{Pins: []SkillPin{{SkillID: "library:pinned", Stage: "code"}}}
	got := Resolve(MatchContext{Task: "fix the bug", Stage: "code"}, catalogue, prefs)
	want := []string{"library:pinned", "library:fav", "library:tag", "library:any"}
	if !equal(ids(got.Skills), want) {
		t.Fatalf("got %v want %v", ids(got.Skills), want)
	}
	if got.UsedDefault || len(got.Warnings) != 0 {
		t.Fatal(got)
	}
	for _, sk := range got.Skills {
		if sk.Reason == "" {
			t.Fatalf("no reason for %s", sk.ID)
		}
	}
}

func TestResolveMoreSelectorsWinsAndMatchAnyLoses(t *testing.T) {
	catalogue := []Skill{
		{ID: "library:one", Source: "personal", Tags: []string{"stage:code"}},
		{ID: "library:two", Source: "personal", Tags: []string{"stage:code", "scenario:bugfix"}},
		{ID: "library:any", Source: "personal", Favourite: true, Tags: []string{"match:any"}},
	}
	got := Resolve(MatchContext{Task: "fix a bug", Stage: "code"}, catalogue, SkillPreferences{})
	want := []string{"library:two", "library:one", "library:any"}
	if !equal(ids(got.Skills), want) {
		t.Fatalf("got %v want %v", ids(got.Skills), want)
	}
}

func TestResolveContradictoryTagsAreNotEligible(t *testing.T) {
	catalogue := []Skill{{ID: "library:design", Source: "personal", Tags: []string{"stage:design"}}}
	got := Resolve(MatchContext{Task: "write the API", Stage: "code"}, catalogue, SkillPreferences{})
	if !got.UsedDefault {
		t.Fatalf("a design-tagged skill matched code work: %v", got)
	}
}

func TestResolveFallsBackToRecommendUnchanged(t *testing.T) {
	catalogue := append(Builtins(), Skill{ID: "library:plain", Name: "Review auth", Description: "Review authentication security", Source: "personal"})
	ctx := MatchContext{Task: "Review authentication security", Stage: "review"}
	got := Resolve(ctx, catalogue, SkillPreferences{})
	rec := Recommend(ctx.Task, ctx.Stage, catalogue)
	if !got.UsedDefault || !equal(ids(got.Skills), ids(rec)) {
		t.Fatalf("default fell through: %v vs %v", ids(got.Skills), ids(rec))
	}
}

func TestResolveFillsEmptyFieldsFromTaskPhrases(t *testing.T) {
	catalogue := []Skill{
		{ID: "library:bug", Source: "personal", Tags: []string{"scenario:bugfix"}},
		{ID: "library:reg", Source: "personal", Tags: []string{"test-type:regression"}},
		{ID: "library:api", Source: "personal", Tags: []string{"design-type:api"}},
		{ID: "library:unit", Source: "personal", Tags: []string{"test-type:unit"}},
	}
	for _, tc := range []struct{ task, want string }{
		{"fix the bug", "library:bug"},
		{"add a regression test", "library:reg"},
		{"design the api", "library:api"},
		{"write a unit test", "library:unit"},
	} {
		got := Resolve(MatchContext{Task: tc.task}, catalogue, SkillPreferences{})
		if len(got.Skills) == 0 || got.Skills[0].ID != tc.want {
			t.Errorf("%q: %v", tc.task, ids(got.Skills))
		}
	}
}

func TestResolveWarnsAboutAnUnavailablePin(t *testing.T) {
	got := Resolve(MatchContext{Task: "anything", Stage: "code"}, nil, SkillPreferences{Pins: []SkillPin{{SkillID: "library:gone", Stage: "code"}}})
	if len(got.Warnings) != 1 || !got.UsedDefault {
		t.Fatalf("got %+v", got)
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
