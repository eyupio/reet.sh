package api

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
)

// stageWho keeps what a stage row says about who runs it, which the dry run
// and the outcome read give under the same names.
func stageWho(row map[string]any) map[string]any {
	out := map[string]any{}
	for _, key := range []string{"kind", "name", "part", "tier", "agent", "model", "effort", "backup_agent"} {
		if v, ok := row[key]; ok {
			out[key] = v
		}
	}
	return out
}

// checkThenStart runs the dry run of a work order, then a start of the same
// one, and returns the stage rows each gave for its first pipeline.
func checkThenStart(t *testing.T, m crewMachine, access mcpAccess, order string) (dry, started []map[string]any) {
	t.Helper()
	ctx := context.Background()
	check, err := m.s.executeMCPFactory(ctx, access, "reet_check_work_order", map[string]any{"work_order": order, "project_id": m.project, "agent": "opencode"})
	if err != nil || check["ok"] != true || check["would_start"] != true {
		t.Fatalf("check: %v %v", check, err)
	}
	if n := len(crewOutcomes(t, m)); n != 0 {
		t.Fatalf("a dry run saved %d outcomes", n)
	}
	if _, err := m.s.executeMCPFactory(ctx, access, "reet_start_outcome", map[string]any{"work_order": order, "project_id": m.project, "agent": "opencode", "confirm": true, "request_id": startRequest()}); err != nil {
		t.Fatal(err)
	}
	read, err := m.s.executeMCPFactory(ctx, access, "reet_get_factory_outcome", map[string]any{"outcome_id": crewOutcomes(t, m)[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	return check["plan"].([]map[string]any)[0]["stages"].([]map[string]any), read["outcome"].(map[string]any)["pipelines"].([]map[string]any)[0]["stages"].([]map[string]any)
}

func sameWho(t *testing.T, dry, started []map[string]any) {
	t.Helper()
	if len(dry) != len(started) || len(dry) == 0 {
		t.Fatalf("the dry run planned %d stages and the start made %d", len(dry), len(started))
	}
	for i := range started {
		if !reflect.DeepEqual(stageWho(dry[i]), stageWho(started[i])) {
			t.Fatalf("stage %d: the dry run said %v, the start made %v", i, stageWho(dry[i]), stageWho(started[i]))
		}
	}
}

// The dry run resolves each stage with the code a start uses, so what it says
// a stage would run on is what the stage then runs on: the saved crew, a work
// order's crew the connection may not choose (ignored), and one it may.
func TestMCPCheckSaysWhoWouldRunEachStageAsAStartDoes(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		switchOn bool
		header   string
	}{
		"the saved crew":                  {false, ""},
		"a crew the switch off ignores":   {false, "crew: heavy=claude/model-02/high\n"},
		"a crew the switch on applies":    {true, "crew: heavy=claude/model-02/high > opencode/x, light=claude\n"},
		"an effort and the saved backups": {true, "crew: heavy=claude/model-03/low\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := newCrewMachine(t)
			access := m.off
			if c.switchOn {
				access = m.write
			}
			dry, started := checkThenStart(t, m, access, crewOrder(c.header))
			sameWho(t, dry, started)
			if started[0]["agent"] == "" || started[0]["tier"] != "heavy" {
				t.Fatalf("the comparison saw no crew at work: %v", started[0])
			}
		})
	}
}

// A pathway brings its own stages and agents, and the dry run says what each
// would run on, as the start then makes it.
func TestMCPCheckSaysWhoWouldRunAPathwaysStages(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	dry, started := checkThenStart(t, m, m.off, mcpWorkOrder("objective: Tidy up.\npathway: Careful\n", "## Pipeline: On a pathway\n\nDo it.\n"))
	sameWho(t, dry, started)
	if len(started) != 3 || started[1]["name"] != "Audit" || started[1]["agent"] == "" {
		t.Fatalf("pathway stages: %v", started)
	}
}

// What a start would refuse, the dry run says in the start's own words, so a
// harness learns it without starting anything.
func TestMCPCheckSaysWhatAStartWouldRefuseInTheStartsWords(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ header, model string }{
		"a crew the machine cannot run": {"crew: heavy=codex\n", ""},
		"a model no agent accepts":      {"", "bad model"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := newCrewMachine(t)
			ctx := context.Background()
			args := map[string]any{"work_order": crewOrder(c.header), "project_id": m.project, "agent": "opencode"}
			if c.model != "" {
				args["model"] = c.model
			}
			check, err := m.s.executeMCPFactory(ctx, m.write, "reet_check_work_order", args)
			if err != nil || check["ok"] != true || check["would_start"] != false {
				t.Fatalf("check: %v %v", check, err)
			}
			args["confirm"], args["request_id"] = true, startRequest()
			_, refused := m.s.executeMCPFactory(ctx, m.write, "reet_start_outcome", args)
			if refused == nil || check["start_refusal"] != refused.Error() {
				t.Fatalf("the dry run said %q, the start said %v", check["start_refusal"], refused)
			}
			if n := len(crewOutcomes(t, m)); n != 0 {
				t.Fatalf("a refused start saved %d outcomes", n)
			}
		})
	}
}

// A saved crew that puts a stage on Antigravity is refused by a start for want
// of folder trust, which an MCP start can never give. The dry run says so, so
// the crew list offering it is no longer a trap.
func TestMCPCheckSaysAnAntigravityCrewWouldBeRefused(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	crew, err := m.s.st.GafferCrewFor(m.user.ID)
	if err != nil {
		t.Fatal(err)
	}
	crew.Light = store.GafferCrewTier{Tool: "antigravity"}
	if _, err = m.s.st.SetGafferCrewFor(m.user.ID, crew); err != nil {
		t.Fatal(err)
	}
	args := map[string]any{"work_order": crewOrder(""), "project_id": m.project, "agent": "opencode"}
	check, err := m.s.executeMCPFactory(context.Background(), m.off, "reet_check_work_order", args)
	if err != nil || check["would_start"] != false || !strings.Contains(check["start_refusal"].(string), "Antigravity") {
		t.Fatalf("check: %v %v", check, err)
	}
	args["confirm"], args["request_id"] = true, startRequest()
	if _, refused := m.s.executeMCPFactory(context.Background(), m.off, "reet_start_outcome", args); refused == nil || check["start_refusal"] != refused.Error() {
		t.Fatalf("the dry run said %q, the start said %v", check["start_refusal"], refused)
	}
}

// Without an agent a check cannot mirror a start, so it says nothing about
// who would run a stage and nothing about whether a start would be refused.
func TestMCPCheckWithoutAnAgentResolvesNothing(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	check, err := m.s.executeMCPFactory(context.Background(), m.off, "reet_check_work_order", map[string]any{"work_order": crewOrder(""), "project_id": m.project})
	if err != nil || check["ok"] != true {
		t.Fatalf("check: %v %v", check, err)
	}
	if _, given := check["would_start"]; given {
		t.Fatalf("would_start without an agent: %v", check)
	}
	if _, given := check["plan"].([]map[string]any)[0]["stages"].([]map[string]any)[0]["agent"]; given {
		t.Fatalf("an agent was resolved without one being asked: %v", check["plan"])
	}
}
