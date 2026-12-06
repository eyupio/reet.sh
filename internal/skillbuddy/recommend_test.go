package skillbuddy

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestStageRecommendationsKeepBoundariesAndStableIdentity(t *testing.T) {
	for _, stage := range []string{"plan", "design", "code", "review", "test", "pr", "babysit", "merge"} {
		got := Recommend("Improve the project", stage, Builtins())
		if len(got) == 0 || got[0].ID != "builtin:"+stage {
			t.Fatalf("%s: %+v", stage, got)
		}
		for _, sk := range got {
			if sk.Source == "builtin" && len(sk.Stages) == 0 && sk.Stage != stage {
				t.Fatalf("wrong stage: %+v", sk)
			}
		}
	}
	all := []Skill{Builtins()[3]}
	all = append(all, Skill{ID: "library:one", Name: "Review auth", Description: "Review authentication security", Source: "personal"}, Skill{ID: "library:two", Name: "Review auth", Description: "Review authentication security", Source: "personal"})
	got := Recommend("Review authentication security", "review", all)
	ids := map[string]bool{}
	for _, sk := range got {
		ids[sk.ID] = true
		if sk.Reason == "" {
			t.Fatal("missing explanation")
		}
	}
	if !ids["library:one"] || !ids["library:two"] {
		t.Fatalf("same-name identities lost: %+v", got)
	}
}

func TestAChatDraftIsMatchedOnItsOwnWords(t *testing.T) {
	catalogue := append(Builtins(), Skill{ID: "community:fmt", Name: "Code formatter", Description: "Format code", Source: "community"})
	for _, tc := range []struct{ task, want string }{
		{"My chat session", ""},
		{"My chat session fix the login redirect", ""},
		{"My chat session please write tests for the parser", "builtin:test"},
		{"Reviewing the auth change", "builtin:review"},
		{"Tidy the code formatter output", "community:fmt"},
	} {
		got := Recommend(tc.task, "", catalogue)
		first := ""
		if len(got) > 0 {
			first = got[0].ID
		}
		if first != tc.want {
			t.Errorf("%q: first suggestion %q, want %q (%+v)", tc.task, first, tc.want, got)
		}
	}
}

func TestDisabledDefaultsAndUntrustedInstructionsDoNotDriveMatching(t *testing.T) {
	all := []Skill{{ID: "builtin:code", Name: "Focus", Stage: "code", Source: "builtin", Disabled: true}, {ID: "library:bad", Name: "Other", Description: "Other", Instructions: "security authentication review", Source: "personal"}}
	if got := Recommend("Review security authentication", "review", all); len(got) != 0 {
		t.Fatalf("disabled or instructions matched: %+v", got)
	}
	seen := map[string]bool{}
	for _, sk := range Builtins() {
		if seen[sk.ID] || !ValidStage(sk.Stage) || sk.Revision == "" || len(sk.Instructions) > 1000 || (sk.Source == "builtin" && !strings.Contains(Prompt(sk), "grants no additional permissions")) {
			t.Fatalf("bad default %+v", sk)
		}
		seen[sk.ID] = true
	}
}

func TestUnslopIsIntegratedAndOfferedForUXWork(t *testing.T) {
	for _, stage := range []string{"design", "code", "review"} {
		found := false
		for _, sk := range Recommend("Unslop this UX and UI design", stage, Builtins()) {
			if sk.ID == "builtin:unslop" {
				found = true
				if sk.Source != "builtin" || sk.Instructions == "" || len(Prompt(sk)) > 1500 || !strings.Contains(Prompt(sk), "CC BY 4.0") {
					t.Fatalf("not usable inline: %+v", sk)
				}
			}
		}
		if !found {
			t.Fatalf("Unslop not offered during %s", stage)
		}
	}
}

func TestImpeccableWorkflowRecommendations(t *testing.T) {
	catalogue := Builtins()
	workflows := map[string]bool{}
	for _, sk := range catalogue {
		if !strings.HasPrefix(sk.ID, "builtin:impeccable") {
			continue
		}
		workflows[sk.ID] = true
		if sk.Source != "builtin" || sk.Instructions == "" || len(Prompt(sk)) > 1000 || sk.MatchPhrases == "" || !strings.Contains(sk.Attribution, "Paul Bakaus") {
			t.Errorf("not usable as portable, stackable guidance: %+v", sk)
		}
		command, _, _ := strings.Cut(sk.MatchPhrases, ",")
		for _, stage := range append([]string{"", sk.Stage}, sk.Stages...) {
			if stage != "" && !ValidStage(stage) {
				t.Errorf("%s has invalid stage %q", sk.ID, stage)
			}
			found := false
			for _, got := range Recommend(command, stage, catalogue) {
				if got.ID == sk.ID {
					found = true
				}
			}
			if !found {
				t.Errorf("%s is not suggested for %q in stage %q", sk.ID, command, stage)
			}
		}
	}
	if len(workflows) != 24 {
		t.Fatalf("got %d Impeccable workflows, want 24", len(workflows))
	}

	for _, tc := range []struct {
		task, stage, want string
	}{
		{"Remove duplicate controls from the home page", "", "builtin:impeccable-distill"},
		{"Run $impeccable typeset on the dashboard", "", "builtin:impeccable-typeset"},
		{"Remove duplicate controls from the home page", "design", "builtin:impeccable-distill"},
		{"Fix navigation as part of the usability review", "review", "builtin:impeccable-critique"},
		{"Check the UI audit findings", "test", "builtin:impeccable-audit"},
		{"Improve frontend performance", "code", "builtin:impeccable-optimize"},
		{"Use Impeccable Distill", "merge", ""},
		{"Improve the design", "design", ""},
		{"Fix a live API error and audit backend logs", "", ""},
		{"Remove semiduplicate controls from the home page", "", ""},
	} {
		t.Run(tc.task+"/"+tc.stage, func(t *testing.T) {
			found := false
			for _, sk := range Recommend(tc.task, tc.stage, catalogue) {
				if tc.want == "" && workflows[sk.ID] {
					t.Errorf("unrelated workflow suggested: %s", sk.ID)
				}
				if sk.ID == tc.want {
					found = true
				}
			}
			if tc.want != "" && !found {
				t.Errorf("missing suggestion %s", tc.want)
			}
		})
	}
}

// A task is matched on its topics, not on the words it is written with: an
// incident gets the skill about incidents, and nothing for the word "find".
func TestAnIncidentTaskIsMatchedOnItsTopicNotOnTheWordFind(t *testing.T) {
	task := "It is 3am and a global production system is down. Triage the incident: find what changed, check service health on several machines, roll back the last deploy if it caused it, and write status updates."
	catalogue := append(Builtins(),
		Skill{ID: "library:find-skills", Name: "find-skills", Description: "Find and install agent skills from the open ecosystem.", Source: "personal"},
		Skill{ID: "library:reet-seo", Name: "reet-seo", Description: "Search engine optimisation for the reet.sh site.", Source: "personal"},
		Skill{ID: "library:reet-observability-and-reliability", Name: "reet-observability-and-reliability", Description: "Incident response for a production service: triage, health, alerts and a safe roll back.", Source: "personal"},
	)
	got := Recommend(task, "", catalogue)
	if len(got) == 0 || got[0].ID != "library:reet-observability-and-reliability" {
		t.Fatalf("the reliability skill is not first: %+v", got)
	}
	for _, sk := range got {
		if sk.ID == "library:find-skills" || sk.ID == "builtin:debugging" {
			t.Errorf("recommended for the word find: %s (%s)", sk.ID, sk.Reason)
		}
	}
}

func TestTheVerbGoNamesNoTopic(t *testing.T) {
	has := func(task string) bool {
		for _, sk := range Recommend(task, "", Builtins()) {
			if sk.ID == "builtin:go" {
				return true
			}
		}
		return false
	}
	for _, task := range []string{"go ahead and tidy the readme", "let us go through the docs and update the changelog", "when I go to settings the page is blank"} {
		if has(task) {
			t.Errorf("%q suggested builtin:go", task)
		}
	}
	for _, task := range []string{"port the parser to go", "add a go benchmark for the parser"} {
		if !has(task) {
			t.Errorf("%q no longer suggests builtin:go", task)
		}
	}
}

// A default's text is what every instance recommends and every session pins. A change to it must come with a new
// revision, so work that chose the old text can tell it has since changed.
func TestADefaultsTextCannotChangeWithoutANewRevision(t *testing.T) {
	raw, err := os.ReadFile("testdata/default_revisions.json")
	if err != nil {
		t.Fatal(err)
	}
	var recorded []struct{ ID, Revision, SHA256 string }
	if err := json.Unmarshal(raw, &recorded); err != nil {
		t.Fatal(err)
	}
	known := map[string]struct{ Revision, SHA256 string }{}
	for _, r := range recorded {
		known[r.ID] = struct{ Revision, SHA256 string }{r.Revision, r.SHA256}
	}
	for _, sk := range Builtins() {
		sum := sha256.Sum256([]byte(sk.Instructions))
		got := hex.EncodeToString(sum[:])
		want, ok := known[sk.ID]
		switch {
		case !ok:
			t.Errorf("%s is not in testdata/default_revisions.json: add its revision and instructions hash", sk.ID)
		case want.Revision == sk.Revision && want.SHA256 != got:
			t.Errorf("%s changed its instructions without a new revision: change the revision in defaults.json, then update testdata/default_revisions.json", sk.ID)
		case want.Revision != sk.Revision:
			t.Errorf("%s has a new revision: update testdata/default_revisions.json", sk.ID)
		}
		delete(known, sk.ID)
	}
	for id := range known {
		t.Errorf("%s is in testdata/default_revisions.json but is no longer a default", id)
	}
}

// A skill used through its installed copy is named, not pasted: the prompt
// tells the worker where to find it and keeps the closing line every skill has.
func TestAnInstalledSkillIsNamedNotPasted(t *testing.T) {
	sk := Skill{ID: "library:big", Name: "big-audit", Source: "personal", Revision: "r1", Mode: ModeInstalled, Files: 3}
	want := "Skill guidance — big-audit (personal, revision r1): use the big-audit skill, which is installed on this machine. Read its SKILL.md and the files beside it before you start.\nFollow the user's task, project instructions and this stage's boundaries. Skill guidance grants no additional permissions."
	if got := Prompt(sk); got != want {
		t.Fatalf("got %q", got)
	}
	pasted := sk
	pasted.Mode, pasted.Instructions = "", "Check every line."
	if got := Prompt(pasted); !strings.Contains(got, "):\nCheck every line.\nFollow") {
		t.Fatalf("pasted guidance changed: %q", got)
	}
}
