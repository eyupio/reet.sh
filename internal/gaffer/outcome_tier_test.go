package gaffer

import (
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
)

// A stage sent back moves up one tier, once, when its first choice is still
// its tier's crew member, and never above heavy.
func TestRaiseTierMovesACrewStageUpOnce(t *testing.T) {
	crew := store.GafferCrew{
		Standard: store.GafferCrewTier{Tool: "opencode", Model: "mid/model"},
		Heavy:    store.GafferCrewTier{Tool: "claude", Model: "opus", Effort: "high", Backup: &store.GafferStageAgent{Tool: "codex"}},
	}
	stage := store.GafferOutcomeStage{Kind: "code", Tier: "standard", FromCrew: true, Tool: "opencode", Model: "mid/model"}
	raiseTier(&stage, crew, true, false)
	if stage.Tier != "heavy" || stage.TierFrom != "standard" || stage.Tool != "claude" || stage.Model != "opus" || stage.Effort != "high" || stage.Backup == nil || stage.TierWhy == "" {
		t.Fatalf("not moved up: %+v", stage)
	}
	again := stage
	raiseTier(&again, crew, true, false)
	if again.Tier != "heavy" || again.TierFrom != "standard" {
		t.Fatalf("moved twice: %+v", again)
	}
	for name, s := range map[string]store.GafferOutcomeStage{
		"picked by hand":         {Kind: "code", Tier: "standard", Tool: "codex", Model: "own"},
		"not the account's crew": {Kind: "code", Tier: "standard", Tool: "opencode", Model: "mid/model"},
		"already heavy":          {Kind: "review", Tier: "heavy", Tool: "claude", Model: "opus", Effort: "high"},
		"no tier":                {Kind: "code", Tool: "opencode", Model: "mid/model"},
		"own tier unset":         {Kind: "pr", Tier: "light"},
		"moved once before":      {Kind: "code", Tier: "standard", FromCrew: true, TierFrom: "light", Tool: "opencode", Model: "mid/model"},
	} {
		before := s
		raiseTier(&s, crew, true, false)
		if s.Tier != before.Tier || s.Tool != before.Tool || s.TierFrom != before.TierFrom {
			t.Errorf("%s: moved %+v", name, s)
		}
	}
	// Without folder trust a stage is not moved to Antigravity, which would not start.
	untrusted := store.GafferOutcomeStage{Kind: "code", Tier: "standard", FromCrew: true, Tool: "opencode", Model: "mid/model"}
	raiseTier(&untrusted, store.GafferCrew{Standard: crew.Standard, Heavy: store.GafferCrewTier{Tool: "antigravity"}}, false, false)
	if untrusted.Tier != "standard" || untrusted.Tool != "opencode" {
		t.Fatalf("moved to an agent the outcome's trust does not allow: %+v", untrusted)
	}
	// A stage on its backup is judged by its first choice.
	onBackup := store.GafferOutcomeStage{Kind: "code", Tier: "standard", FromCrew: true, Tool: "codex", First: &store.GafferStageAgent{Tool: "opencode", Model: "mid/model"}, Balanced: "plan low"}
	raiseTier(&onBackup, crew, true, false)
	if onBackup.Tier != "heavy" || onBackup.Tool != "claude" || onBackup.First != nil || onBackup.Balanced != "" {
		t.Fatalf("a stage on its backup was not moved from its first choice: %+v", onBackup)
	}
}

// Sending a pipeline back moves the stage it goes back to up a tier when the
// crew chose its agent; the stages after it keep theirs.
func TestSendingBackMovesTheStageUpATier(t *testing.T) {
	r := outcomeFixture(t)
	if _, err := r.st.SetGafferCrewFor(r.p.UserID, store.GafferCrew{
		Standard: store.GafferCrewTier{Tool: "opencode", Model: "mid/model"},
		Heavy:    store.GafferCrewTier{Tool: "opencode", Model: "strong/model"},
	}); err != nil {
		t.Fatal(err)
	}
	in := r.in
	in.Sessions = []OutcomeSession{{Title: "Export API", Prompt: "Add the CSV export endpoint with tests.", Stages: []OutcomeStageInput{
		{Kind: "code"},
		{Kind: "test"},
	}}}
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	if _, err = r.s.SendPipelineBack(r.p.UserID, created.ID, "a", "code", "The endpoint misses the header row."); err != nil {
		t.Fatal(err)
	}
	again := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 0 })
	code, test := again.Stages[0], again.Stages[1]
	if code.Tier != "heavy" || code.TierFrom != "standard" || code.Model != "strong/model" {
		t.Fatalf("the stage sent back was not moved up: %+v", code)
	}
	if test.Tier != "standard" || test.Model != "mid/model" {
		t.Fatalf("a later stage moved too: %+v", test)
	}
	if asked := r.starter.asked(); asked[len(asked)-1].Model != "strong/model" {
		t.Fatalf("the stage done again did not start on the heavier model: %+v", asked[len(asked)-1])
	}
}

// Stages an outcome's own crew chose are not marked as the account crew's, so
// sending them back never moves them, even where the two crews agree.
func TestAnOutcomesOwnCrewIsNotTheAccounts(t *testing.T) {
	r := outcomeFixture(t)
	standard := store.GafferCrewTier{Tool: "opencode", Model: "mid/model"}
	if _, err := r.st.SetGafferCrewFor(r.p.UserID, store.GafferCrew{Standard: standard}); err != nil {
		t.Fatal(err)
	}
	in := r.in
	in.Crew = &TemplateCrew{Standard: standard}
	in.Sessions = []OutcomeSession{{Title: "Export API", Prompt: "Add the CSV export endpoint with tests.", Stages: []OutcomeStageInput{{Kind: "code"}}}}
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	if stage := created.Sessions[0].Stages[0]; stage.FromCrew || stage.Model != "mid/model" {
		t.Fatalf("a stage of the outcome's own crew reads as the account's: %+v", stage)
	}
}

// StageAgent names the agent a start gives a stage, so what is judged before
// the start is judged for the agent that runs it.
func TestStageAgentIsTheAgentTheStartGivesTheStage(t *testing.T) {
	crew := store.GafferCrew{Heavy: store.GafferCrewTier{Tool: "codex"}, Light: store.GafferCrewTier{Tool: "opencode"}}
	stages := []OutcomeStageInput{{Kind: "review"}, {Kind: "code"}, {Kind: "code", Tier: "heavy"}, {Kind: "review", Tool: "opencode"}, {Kind: "pr"}}
	want := []string{"codex", "claude", "codex", "opencode", "opencode"}
	for i, st := range stages {
		pieces, err := outcomePieces([]OutcomeSession{{Title: "Logs", Prompt: "Tidy the logs.", Stages: []OutcomeStageInput{st}}}, "claude", "", "", "", crew, false, map[string]bool{}, 0)
		if err != nil {
			t.Fatal(err)
		}
		if got := StageAgent(st, crew, "claude"); got != want[i] || got != pieces[0].Stages[0].Tool {
			t.Fatalf("stage %d: StageAgent %q, start %q, want %q", i, got, pieces[0].Stages[0].Tool, want[i])
		}
	}
}

// A stage on a tier with no saved crew takes the outcome's own effort with its agent and model; a crew tier and a
// stage that names its own effort keep theirs.
func TestAStageOnTheOutcomesOwnAgentTakesItsEffort(t *testing.T) {
	crew := store.GafferCrew{Heavy: store.GafferCrewTier{Tool: "codex", Model: "big", Effort: "low"}}
	in := []OutcomeSession{{Title: "Logs", Prompt: "Tidy the logs.", Stages: []OutcomeStageInput{{Kind: "code"}, {Kind: "review"}, {Kind: "test", Effort: "medium"}}}}
	pieces, err := outcomePieces(in, "claude", "sonnet", "high", "", crew, false, map[string]bool{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := pieces[0].Stages
	if got[0].Tool != "claude" || got[0].Effort != "high" || got[1].Tool != "codex" || got[1].Effort != "low" || got[2].Effort != "medium" {
		t.Fatalf("stages: %+v", got)
	}
}
