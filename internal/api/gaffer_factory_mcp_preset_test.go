package api

import (
	"context"
	"testing"
)

// An MCP start that names no model or effort for a stage gives it the model
// and effort the person marked as that agent's default, as the browser does,
// and the dry run says so before anything starts. What the start names wins.
func TestMCPStartAppliesTheFavouriteDefaultAndTheCheckSaysSo(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	if _, _, err := m.s.st.SetModelFavouriteDefaultFor(m.user.ID, "claude", "model-03"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.s.st.SetModelFavouriteDefaultEffortFor(m.user.ID, "claude", "high"); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	// The saved crew gives code and review to OpenCode, which has no marked default; the test stage is the outcome's own agent's.
	for name, c := range map[string]struct{ model, wantModel, effort, wantEffort string }{
		"no model named":  {"", "model-03", "", "high"},
		"a model named":   {"model-05", "model-05", "", "high"},
		"an effort named": {"", "model-03", "low", "low"},
	} {
		t.Run(name, func(t *testing.T) {
			args := map[string]any{"work_order": crewOrder(""), "project_id": m.project, "agent": "claude"}
			if c.model != "" {
				args["model"] = c.model
			}
			if c.effort != "" {
				args["effort"] = c.effort
			}
			check, err := m.s.executeMCPFactory(ctx, m.off, "reet_check_work_order", args)
			if err != nil || check["would_start"] != true {
				t.Fatalf("check: %v %v", check, err)
			}
			dry := check["plan"].([]map[string]any)[0]["stages"].([]map[string]any)
			args["confirm"], args["request_id"] = true, startRequest()
			made, err := m.s.executeMCPFactory(ctx, m.off, "reet_start_outcome", args)
			if err != nil {
				t.Fatal(err)
			}
			read, err := m.s.executeMCPFactory(ctx, m.off, "reet_get_factory_outcome", map[string]any{"outcome_id": made["outcome"].(map[string]any)["id"]})
			if err != nil {
				t.Fatal(err)
			}
			started := read["outcome"].(map[string]any)["pipelines"].([]map[string]any)[0]["stages"].([]map[string]any)
			sameWho(t, dry, started)
			if started[0]["agent"] != "opencode" || started[0]["model"] != "big" || started[0]["effort"] != nil {
				t.Fatalf("a crew stage of an agent with no marked default: %v", started[0])
			}
			if test := started[2]; test["agent"] != "claude" || test["model"] != c.wantModel || test["effort"] != c.wantEffort {
				t.Fatalf("the outcome's own agent's stage: %v", test)
			}
		})
	}
}
