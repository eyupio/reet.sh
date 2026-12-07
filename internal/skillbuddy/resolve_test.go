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

func TestAnUntaggedFavouriteIsPreferredForAnyWork(t *testing.T) {
	catalogue := []Skill{{ID: "library:fav", Source: "personal", Favourite: true}}
	got := Resolve(MatchContext{Task: "tidy the notes", Stage: "code"}, catalogue, SkillPreferences{})
	if got.UsedDefault || !equal(ids(got.Skills), []string{"library:fav"}) {
		t.Fatalf("got %v usedDefault=%v", ids(got.Skills), got.UsedDefault)
	}
	if got.Skills[0].Reason != "Favourite for any work." {
		t.Fatalf("reason %q", got.Skills[0].Reason)
	}
}

func TestAFavouriteTaggedForOtherWorkWaitsForThatWork(t *testing.T) {
	catalogue := []Skill{{ID: "library:design", Source: "personal", Favourite: true, Tags: []string{"stage:design"}}}
	got := Resolve(MatchContext{Task: "fix the bug", Stage: "code"}, catalogue, SkillPreferences{})
	if !got.UsedDefault {
		t.Fatalf("a design-tagged favourite matched code work: %v", got)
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

func TestAStagePinAppliesInAChatThatNamesTheStage(t *testing.T) {
	prefs := SkillPreferences{Pins: []SkillPin{{SkillID: "library:rev", Stage: "review"}}}
	got := Resolve(MatchContext{Task: "please review this change"}, []Skill{{ID: "library:rev", Source: "personal"}}, prefs)
	if got.UsedDefault || !equal(ids(got.Skills), []string{"library:rev"}) {
		t.Fatalf("got %v usedDefault=%v", ids(got.Skills), got.UsedDefault)
	}
}

func TestACallThatTurnsOffTheStageGuessKeepsStagePinsOut(t *testing.T) {
	prefs := SkillPreferences{Pins: []SkillPin{{SkillID: "library:rev", Stage: "review"}}}
	cat := []Skill{{ID: "library:rev", Source: "personal"}}
	got := Resolve(MatchContext{Task: "please review this change", NoStageFromTask: true}, cat, prefs)
	if !got.UsedDefault {
		t.Fatalf("a stage pin applied without a stage: %v", ids(got.Skills))
	}
	got = Resolve(MatchContext{Task: "please review this change"}, cat, prefs)
	if got.UsedDefault || !equal(ids(got.Skills), []string{"library:rev"}) {
		t.Fatalf("the guess no longer applies: %v", ids(got.Skills))
	}
}

func TestATaskNamingTwoStagesNamesNone(t *testing.T) {
	for task, want := range map[string]string{
		"please review this change":    "review",
		"reviewing the reviews":        "review",
		"plan the tests then review":   "",
		"tidy the notes":               "",
		"design, then test the design": "",
	} {
		if got := stageFromTask(task); got != want {
			t.Errorf("%q: stage %q, want %q", task, got, want)
		}
	}
	// A Factory stage is still authoritative: the task's words do not replace it.
	prefs := SkillPreferences{Pins: []SkillPin{{SkillID: "library:rev", Stage: "review"}}}
	got := Resolve(MatchContext{Task: "please review this change", Stage: "code"}, []Skill{{ID: "library:rev", Source: "personal"}}, prefs)
	if !got.UsedDefault {
		t.Fatalf("a review pin applied in a code stage: %v", ids(got.Skills))
	}
}

func TestEverySelectorThePageOffersCanBeInferred(t *testing.T) {
	for _, c := range []struct {
		task string
		pin  SkillPin
	}{
		{"add a feature to the importer", SkillPin{Scenario: "feature"}}, {"refactor the importer", SkillPin{Scenario: "refactor"}},
		{"update the documentation", SkillPin{Scenario: "documentation"}}, {"design the database schema", SkillPin{DesignType: "data"}},
		{"fix a concurrency fault", SkillPin{DesignType: "concurrency"}}, {"harden security", SkillPin{DesignType: "security"}},
		{"improve reliability", SkillPin{DesignType: "reliability"}}, {"polish the frontend", SkillPin{DesignType: "frontend"}},
		{"write an integration test", SkillPin{TestType: "integration"}}, {"an end-to-end run", SkillPin{TestType: "end-to-end"}},
		{"measure performance", SkillPin{TestType: "performance"}}, {"check accessibility of the form", SkillPin{TestType: "accessibility"}},
	} {
		c.pin.SkillID = "library:x"
		got := Resolve(MatchContext{Task: c.task}, []Skill{{ID: "library:x", Source: "personal"}}, SkillPreferences{Pins: []SkillPin{c.pin}})
		if got.UsedDefault || len(got.Skills) != 1 {
			t.Errorf("%q: pin %+v did not apply", c.task, c.pin)
		}
	}
}

func TestEveryTaxonomyValueHasAWordThatInfersIt(t *testing.T) {
	have := map[string]bool{}
	for _, p := range phraseFields {
		have[p.field+":"+p.value] = true
	}
	for field, values := range map[string][]string{"scenario": Scenarios, "design": DesignTypes, "test": TestTypes} {
		for _, v := range values {
			if !have[field+":"+v] {
				t.Errorf("no task word infers %s %q", field, v)
			}
		}
	}
}

func TestPreferencesLeadAndTextMatchesFill(t *testing.T) {
	catalogue := append([]Skill{{ID: "library:any", Source: "personal", Tags: []string{"match:any"}},
		{ID: "library:fav", Source: "personal", Favourite: true, Tags: []string{"match:any"}}}, Builtins()...)
	res := Resolve(MatchContext{Task: "review the security of the login form"}, catalogue, SkillPreferences{})
	if !equal(ids(res.Skills), []string{"library:fav", "library:any"}) ||
		!equal(ids(res.Shown()), []string{"library:fav", "library:any", "builtin:review", "builtin:upstream-security-diff"}) {
		t.Fatalf("skills %v shown %v", ids(res.Skills), ids(res.Shown()))
	}
	if res.UsedDefault || res.Skills[1].Reason != "Tagged for any work." {
		t.Fatalf("usedDefault=%v reason %q", res.UsedDefault, res.Skills[1].Reason)
	}
	// With no preference the fallback is the whole answer, shown once.
	res = Resolve(MatchContext{Task: "review the security of the login form"}, Builtins(), SkillPreferences{})
	if !res.UsedDefault || len(res.Fill) != 0 || !equal(ids(res.Shown()), ids(res.Skills)) {
		t.Fatalf("fallback skills %v fill %v", ids(res.Skills), ids(res.Fill))
	}
}
