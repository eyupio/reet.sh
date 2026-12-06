package gaffer

import (
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// markDefault stars a model for tool and marks it as the agent's default, with
// the effort saved beside it when there is one.
func markDefault(t *testing.T, r *outcomeRig, tool, model, effort string) {
	t.Helper()
	uid := r.p.UserID
	if _, _, err := r.st.AddModelFavouriteFor(uid, tool, model); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.st.SetModelFavouriteDefaultFor(uid, tool, model); err != nil {
		t.Fatal(err)
	}
	if effort != "" {
		if _, _, err := r.st.SetModelFavouriteDefaultEffortFor(uid, tool, effort); err != nil {
			t.Fatal(err)
		}
	}
}

// planned is the stages a start of these would make, as the dry run reads them.
func planned(t *testing.T, r *outcomeRig, tool string, stages ...OutcomeStageInput) []store.GafferOutcomeStage {
	t.Helper()
	r.s.StartGoalSupervisor()
	in := r.in
	in.Tool = tool
	in.Sessions = []OutcomeSession{{Title: "Export API", Prompt: "Add the CSV export endpoint with tests.", Stages: stages}}
	o, err := r.s.DryRunOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	return o.Sessions[0].Stages
}

func levels(values ...string) []terminalproto.ACPAgentOption {
	return []terminalproto.ACPAgentOption{{ID: "effort", Category: terminalproto.AgentOptionThoughtLevel, Values: values}}
}

// A stage that names no model or effort gets what the account marked as its
// agent's default, as the browser fills a start the person did not choose for.
// A model or effort the stage names always wins, and a stage of an agent with
// no marked default is left alone.
func TestAStageThatNamesNoModelOrEffortGetsTheFavouriteDefault(t *testing.T) {
	r := outcomeFixture(t)
	r.reconnect(t, effortCaps(true, levels("low", "medium", "high")...))
	markDefault(t, r, "opencode", "cheap/coder", "medium")
	stages := planned(t, r, "opencode",
		OutcomeStageInput{Kind: "code"},
		OutcomeStageInput{Kind: "review", Tool: "opencode", Model: "strong/reviewer"},
		OutcomeStageInput{Kind: "test", Effort: "high"},
		OutcomeStageInput{Kind: "pr", Tool: "opencode", Model: "own/model", Effort: "low"},
		OutcomeStageInput{Kind: "merge", Tool: "claude"},
	)
	for i, want := range []struct{ model, effort string }{
		{"cheap/coder", "medium"},
		{"strong/reviewer", "medium"},
		{"cheap/coder", "high"},
		{"own/model", "low"},
		{"", ""},
	} {
		if stages[i].Model != want.model || stages[i].Effort != want.effort {
			t.Errorf("stage %d (%s): model %q effort %q, want %q %q", i, stages[i].Kind, stages[i].Model, stages[i].Effort, want.model, want.effort)
		}
	}
}

// A stage of the crew, which names its own agent and no model, gets that
// agent's default too; a model the crew names is kept.
func TestACrewStageWithNoModelGetsItsAgentsFavouriteDefault(t *testing.T) {
	r := outcomeFixture(t)
	r.reconnect(t, effortCaps(true, levels("low", "medium", "high")...))
	markDefault(t, r, "opencode", "cheap/coder", "")
	if _, err := r.st.SetGafferCrewFor(r.p.UserID, store.GafferCrew{
		Standard: store.GafferCrewTier{Tool: "opencode"},
		Heavy:    store.GafferCrewTier{Tool: "opencode", Model: "strong/model"},
	}); err != nil {
		t.Fatal(err)
	}
	stages := planned(t, r, "claude", OutcomeStageInput{Kind: "code"}, OutcomeStageInput{Kind: "review"})
	if stages[0].Tool != "opencode" || stages[0].Model != "cheap/coder" {
		t.Fatalf("a standard stage with no model: %+v", stages[0])
	}
	if stages[1].Tool != "opencode" || stages[1].Model != "strong/model" {
		t.Fatalf("a heavy stage with its own model: %+v", stages[1])
	}
}

// An effort the agent cannot take is never applied, and the model still is:
// the machine said it has no start options, the agent's chat does not list the
// level, or the agent's chat has no effort setting at all.
func TestADefaultEffortTheAgentCannotTakeIsNotApplied(t *testing.T) {
	// A machine that lists thinking levels for Cline's chat all the same: the chat has no effort setting.
	cline := effortCaps(true, levels("low", "medium", "high")...)
	agents := []terminalproto.ACPAgent{{Tool: "cline", Adapter: "cline", State: "available", MinimumVersion: "3.0.74", Options: levels("low", "medium", "high")}}
	cline.ACPAgents, cline.Tools, cline.AgentsV2 = &agents, []string{"cline"}, true
	for name, c := range map[string]struct {
		tool, effort string
		caps         terminalproto.Capabilities
		want         string
	}{
		"listed by the chat":            {"opencode", "medium", effortCaps(true, levels("low", "medium")...), "medium"},
		"no level list: the start ones": {"opencode", "medium", effortCaps(true), "medium"},
		"not listed by the chat":        {"opencode", "medium", effortCaps(true, levels("low", "high")...), ""},
		"not a start level":             {"opencode", "xhigh", effortCaps(true), ""},
		"no start options":              {"opencode", "medium", effortCaps(false, levels("low", "medium")...), ""},
		"no chat effort setting":        {"cline", "high", cline, ""},
	} {
		t.Run(name, func(t *testing.T) {
			r := outcomeFixture(t)
			r.reconnect(t, c.caps)
			markDefault(t, r, c.tool, "some/model", c.effort)
			st := planned(t, r, c.tool, OutcomeStageInput{Kind: "code"})[0]
			if st.Model != "some/model" || st.Effort != c.want {
				t.Fatalf("model %q effort %q, want some/model %q", st.Model, st.Effort, c.want)
			}
		})
	}
}

// A Cline default model belongs to the billing source it was chosen under, as
// the browser keeps it: it is not put on a stage that runs on another source.
func TestAClineDefaultModelIsNotPutOnAnotherSource(t *testing.T) {
	for name, c := range map[string]struct {
		saved, source, want string
	}{
		"no saved source":            {"", "", "some/model"},
		"no saved source, one named": {"", "openrouter", "some/model"},
		"the saved source":           {"openrouter", "openrouter", "some/model"},
		"another source":             {"openrouter", "anthropic", ""},
		"clines own source":          {"openrouter", "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			r := outcomeFixture(t)
			markDefault(t, r, "cline", "some/model", "")
			profile, err := r.st.ProfileFor(r.p.UserID)
			if err != nil {
				t.Fatal(err)
			}
			profile.DefaultClineSource = c.saved
			if err = r.st.SaveProfileFor(r.p.UserID, profile); err != nil {
				t.Fatal(err)
			}
			r.s.StartGoalSupervisor()
			in := r.in
			in.Tool, in.Provider = "cline", c.source
			in.Sessions = []OutcomeSession{{Title: "Export API", Prompt: "Add the CSV export endpoint with tests.", Stages: []OutcomeStageInput{{Kind: "code"}}}}
			o, err := r.s.DryRunOutcome(r.p.UserID, in)
			if err != nil {
				t.Fatal(err)
			}
			if got := o.Sessions[0].Stages[0].Model; got != c.want {
				t.Fatalf("model %q, want %q", got, c.want)
			}
		})
	}
}

// Pipelines added to an outcome later take the same defaults.
func TestAddedPipelinesTakeTheFavouriteDefaultToo(t *testing.T) {
	r := outcomeFixture(t)
	r.reconnect(t, effortCaps(true, levels("low", "medium", "high")...))
	markDefault(t, r, "opencode", "cheap/coder", "high")
	r.s.StartGoalSupervisor()
	in := r.in
	in.Sessions = in.Sessions[:1]
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	added, err := r.s.AddPipelines(r.p.UserID, created.ID, AddPipelinesInput{Confirmed: true, Sessions: []OutcomeSession{{Title: "Export button", Prompt: "Add the export button.", Stages: []OutcomeStageInput{{Kind: "code"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, piece := range added.Sessions {
		if piece.Title == "Export button" {
			found = true
			if st := piece.Stages[0]; st.Model != "cheap/coder" || st.Effort != "high" {
				t.Fatalf("an added stage: %+v", st)
			}
		}
	}
	if !found {
		t.Fatalf("no added pipeline in %+v", added.Sessions)
	}
}

// The stage starts on what its record says: the session is asked for the
// default model and effort the plan showed.
func TestAStageStartsOnTheDefaultsItsPlanShowed(t *testing.T) {
	r := outcomeFixture(t)
	r.reconnect(t, effortCaps(true, levels("low", "medium", "high")...))
	markDefault(t, r, "opencode", "cheap/coder", "medium")
	r.s.StartGoalSupervisor()
	in := r.in
	in.Sessions = []OutcomeSession{{Title: "Export API", Prompt: "Add the CSV export endpoint with tests.", Stages: []OutcomeStageInput{{Kind: "code"}}}}
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	r.checked(t, created.ID, 0)
	asked := r.starter.asked()
	if len(asked) != 1 || asked[0].Model != "cheap/coder" || asked[0].Effort != "medium" {
		t.Fatalf("launches: %+v", asked)
	}
}
