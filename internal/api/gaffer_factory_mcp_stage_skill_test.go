package api

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
)

func skillArgs(o store.GafferOutcome, stage, skill, action string, with map[string]any) map[string]any {
	args := map[string]any{"outcome_id": o.ID, "pipeline": "a", "stage": stage, "skill_id": skill, "action": action, "seen_updated_at": float64(5000), "confirm": true}
	for k, v := range with {
		args[k] = v
	}
	return args
}

// readStage is the stage as reet_get_factory_outcome shows it.
func readStage(t *testing.T, m crewMachine, id, name string) map[string]any {
	t.Helper()
	out, err := m.s.executeMCPFactory(context.Background(), m.write, "reet_get_factory_outcome", map[string]any{"outcome_id": id})
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range out["outcome"].(map[string]any)["pipelines"].([]map[string]any)[0]["stages"].([]map[string]any) {
		if st["name"] == name {
			return st
		}
	}
	t.Fatalf("no %s stage in the read", name)
	return nil
}

func skillIDs(stage map[string]any) []string {
	ids := []string{}
	for _, sk := range stage["skills"].([]map[string]any) {
		ids = append(ids, sk["id"].(string))
	}
	return ids
}

// Choosing a stage's skills over MCP is the crew choice again, after the start,
// so only a connection the person allowed to choose the crew may do it. Gaffer's
// own tools and the browser have no such switch to be told about.
func TestMCPChooseStageSkillNeedsThePermissionToChooseTheCrew(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	o := stagePipeline(t, m, "a", threeStages(), "following", 0, nil)
	args := skillArgs(o, "test", "builtin:review", "use", nil)
	_, err := m.s.executeMCPFactory(context.Background(), m.off, "reet_choose_stage_skill", args)
	if err == nil || !strings.Contains(err.Error(), "may not choose the crew") || !strings.Contains(err.Error(), "choose a stage's skills") || !strings.Contains(err.Error(), "Account → MCP access") || !strings.Contains(err.Error(), "Nothing was changed.") {
		t.Fatalf("without the switch: %v", err)
	}
	unchanged(t, m, o, "a refused choice")
	for name, access := range map[string]mcpAccess{
		"Gaffer":  {User: m.user, Connection: store.MCPConnection{Name: "Gaffer", Scope: "write", Kind: "gaffer"}},
		"browser": {User: m.user, Connection: store.MCPConnection{Name: "Browser", Scope: "write", Kind: "browser"}},
	} {
		if _, err = m.s.executeMCPFactory(context.Background(), access, "reet_choose_stage_skill", args); err == nil || !strings.Contains(err.Error(), "may not choose the crew") || strings.Contains(err.Error(), "MCP access") {
			t.Fatalf("for %s: %v", name, err)
		}
		unchanged(t, m, o, name+"'s refused choice")
	}
	// A read-only connection and a viewer are refused as for every Factory control.
	read := mcpAccess{User: m.user, Connection: store.MCPConnection{ID: 9, Name: "reader", Scope: "read", ChooseCrew: true}}
	if _, err = m.s.executeMCPFactory(context.Background(), read, "reet_choose_stage_skill", args); err != errFactoryForbidden {
		t.Fatalf("read scope: %v", err)
	}
	unchanged(t, m, o, "a read-only connection's choice")
}

// A skill is chosen for a stage still to come and taken off again, as the
// Factory page's "Use for this stage" and remove do, and nothing else changes.
func TestMCPChooseStageSkillUsesAndRemovesASkillOnAFutureStage(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	o := stagePipeline(t, m, "b", threeStages(), "following", 0, nil)
	before := o.Sessions[0]
	out, err := m.s.executeMCPFactory(context.Background(), m.write, "reet_choose_stage_skill", skillArgs(o, "test", "builtin:review", "use", map[string]any{"revision": "1"}))
	if err != nil || out["applied"] != true {
		t.Fatalf("use: %v %v", out, err)
	}
	stage := out["stage"].(map[string]any)
	if stage["name"] != "test" || stage["kind"] != "test" || stage["state"] != "pending" || !reflect.DeepEqual(skillIDs(stage), []string{"builtin:review"}) || stage["in_hand"] != nil {
		t.Fatalf("the stage in the answer: %v", stage)
	}
	if sk := stage["skills"].([]map[string]any)[0]; sk["name"] == "" || sk["revision"] != "1" || sk["instructions"] != nil {
		t.Fatalf("a skill is given as id, name and revision: %v", sk)
	}
	if row := out["outcome"].(map[string]any); row["id"] != o.ID || row["pipelines"] == nil || !strings.Contains(out["note"].(string), "pinned") {
		t.Fatalf("the answer: %v", out)
	}
	// The outcome read shows what the page shows, and the guidance is pinned in the record.
	if got := skillIDs(readStage(t, m, o.ID, "test")); !reflect.DeepEqual(got, []string{"builtin:review"}) {
		t.Fatalf("read after use: %v", got)
	}
	now, _ := m.s.st.GafferOutcomeFor(m.user.ID, o.ID)
	got := now.Sessions[0]
	if g := got.Stages[1].SkillGuidance; len(g) != 1 || g[0].Instructions == "" || g[0].Revision != "1" {
		t.Fatalf("not pinned: %+v", g)
	}
	if !reflect.DeepEqual(got.Stages[0], before.Stages[0]) || !reflect.DeepEqual(got.Stages[2], before.Stages[2]) || got.State != before.State || got.Stage != before.Stage {
		t.Fatalf("something other than the stage's skills changed: %+v", got)
	}
	got.Stages[1].SkillGuidance = nil
	if !reflect.DeepEqual(got.Stages[1], before.Stages[1]) {
		t.Fatalf("the stage's worker changed: %+v", got.Stages[1])
	}
	// The page's receipt is recorded, so the SkillBuddy shows the choice.
	records, _ := m.s.st.SkillBuddyRecordsFor(m.user.ID, fmt.Sprintf("factory:%s:a:1", o.ID))
	if len(records) != 1 || records[0].Skill.ID != "builtin:review" || records[0].Skill.State != "selected" {
		t.Fatalf("the receipt: %+v", records)
	}
	// Asked again it is the same: one copy, not two.
	if _, err = m.s.executeMCPFactory(context.Background(), m.write, "reet_choose_stage_skill", skillArgs(o, "test", "builtin:review", "use", nil)); err != nil {
		t.Fatalf("use again: %v", err)
	}
	if got := skillIDs(readStage(t, m, o.ID, "test")); !reflect.DeepEqual(got, []string{"builtin:review"}) {
		t.Fatalf("read after a second use: %v", got)
	}
	// Removing it: the read shows it no more.
	out, err = m.s.executeMCPFactory(context.Background(), m.write, "reet_choose_stage_skill", skillArgs(o, "test", "builtin:review", "remove", nil))
	if err != nil || out["applied"] != true || len(skillIDs(out["stage"].(map[string]any))) != 0 {
		t.Fatalf("remove: %v %v", out, err)
	}
	if got := skillIDs(readStage(t, m, o.ID, "test")); len(got) != 0 {
		t.Fatalf("read after remove: %v", got)
	}
	records, _ = m.s.st.SkillBuddyRecordsFor(m.user.ID, fmt.Sprintf("factory:%s:a:1", o.ID))
	if len(records) != 1 || records[0].Skill.State != "dismissed" {
		t.Fatalf("the receipt after remove: %+v", records)
	}
	// Removing what is not there changes nothing, and says so rather than that it was taken off.
	out, err = m.s.executeMCPFactory(context.Background(), m.write, "reet_choose_stage_skill", skillArgs(o, "test", "builtin:review", "remove", nil))
	if err != nil || out["applied"] != false || !strings.Contains(out["note"].(string), "Nothing was changed: that skill is not on this stage.") || strings.Contains(out["note"].(string), "taken off") {
		t.Fatalf("remove again: %v %v", out, err)
	}
	// Activity names the tool, the connection, the stage, the skill and what was done.
	events, _ := m.s.st.ListEventsFor(m.user.ID, 20, "")
	found := false
	for _, e := range events {
		found = found || e.Action == "mcp-factory-control" && strings.Contains(e.Detail, `"tool":"reet_choose_stage_skill"`) && strings.Contains(e.Detail, `"connection":"manager"`) &&
			strings.Contains(e.Detail, `"stage":"test"`) && strings.Contains(e.Detail, `"skill":"builtin:review"`) && strings.Contains(e.Detail, `"action":"remove"`) && !strings.Contains(e.Detail, `"agent"`)
	}
	if !found {
		t.Fatalf("no Activity event names the choice: %+v", events)
	}
}

// A stage holds two skills, as the page lets it, and a third is refused with
// the page's sentence and nothing is changed.
func TestMCPChooseStageSkillRefusesAThirdSkill(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	o := stagePipeline(t, m, "c", threeStages(), "following", 0, nil)
	for _, id := range []string{"builtin:review", "builtin:test"} {
		if _, err := m.s.executeMCPFactory(context.Background(), m.write, "reet_choose_stage_skill", skillArgs(o, "pr", id, "use", nil)); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
	}
	two, _ := m.s.st.GafferOutcomeFor(m.user.ID, o.ID)
	_, err := m.s.executeMCPFactory(context.Background(), m.write, "reet_choose_stage_skill", skillArgs(o, "pr", "builtin:code", "use", nil))
	if err == nil || !strings.Contains(err.Error(), "exceeds two skills / 6,000 bytes") || !strings.Contains(err.Error(), "Nothing was changed.") {
		t.Fatalf("a third skill: %v", err)
	}
	unchanged(t, m, two, "a third skill")
	if got := skillIDs(readStage(t, m, o.ID, "pr")); !reflect.DeepEqual(got, []string{"builtin:review", "builtin:test"}) {
		t.Fatalf("the stage's skills: %v", got)
	}
	// Taking one off makes room, as on the page.
	if _, err = m.s.executeMCPFactory(context.Background(), m.write, "reet_choose_stage_skill", skillArgs(o, "pr", "builtin:review", "remove", nil)); err != nil {
		t.Fatal(err)
	}
	if _, err = m.s.executeMCPFactory(context.Background(), m.write, "reet_choose_stage_skill", skillArgs(o, "pr", "builtin:code", "use", nil)); err != nil {
		t.Fatal(err)
	}
}

// The choice is of the pipeline as it was read, and of a skill that can still
// be loaded as the person reviewed it. Whatever is refused changes nothing.
func TestMCPChooseStageSkillRefusesWhatIsNotAsItWasRead(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	o := stagePipeline(t, m, "d", threeStages(), "following", 0, nil)
	for name, c := range map[string]struct {
		with map[string]any
		drop string
		said string
	}{
		"no read":                 {nil, "seen_updated_at", "changed since it was read"},
		"an older read":           {map[string]any{"seen_updated_at": float64(4000)}, "", "changed since it was read"},
		"no confirm":              {map[string]any{"confirm": false}, "", "confirm=true"},
		"a pipeline it lacks":     {map[string]any{"pipeline": "z"}, "", "has no pipeline \"z\""},
		"a revision that changed": {map[string]any{"revision": "99"}, "", "This skill changed."},
		"a skill with no prefix":  {map[string]any{"skill_id": "review"}, "", "reet_recommend_skills gives"},
		"a community skill":       {map[string]any{"skill_id": "community:any"}, "", "Add community skills to your library before using them."},
		"a skill that is gone":    {map[string]any{"skill_id": "library:gone"}, "", "Nothing was changed."},
		"no skill":                {nil, "skill_id", "Pass skill_id"},
		"an action it lacks":      {map[string]any{"action": "drafted"}, "", "Pass action"},
	} {
		args := skillArgs(o, "test", "builtin:review", "use", c.with)
		if c.drop != "" {
			delete(args, c.drop)
		}
		if _, err := m.s.executeMCPFactory(context.Background(), m.write, "reet_choose_stage_skill", args); err == nil || !strings.Contains(err.Error(), c.said) || !strings.Contains(err.Error(), "Nothing was changed") {
			t.Fatalf("%s: %v", name, err)
		}
		unchanged(t, m, o, name)
	}
}

// What the Factory page refuses, a client is refused in a sentence it can read,
// and nothing is changed: a stage that has started or is in hand, one the
// pipeline lacks, the parts of a split stage that share a name, an archived
// outcome and an outcome on YOLO.
func TestMCPChooseStageSkillRefusesWhatTheFactoryPageRefuses(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	n := 0
	for name, c := range map[string]struct {
		state  string
		at     int
		stage  string
		change func(*store.GafferOutcome)
		said   string
	}{
		"a stage that is done":       {"following", 1, "code", nil, "That stage has already started, so its skills cannot be changed."},
		"the stage in hand":          {"following", 1, "test", nil, "That stage is the stage in hand"},
		"a stage it does not have":   {"following", 0, "design", nil, "That pipeline has no “design” stage. Its stages are: code, test, pr."},
		"a stage with no name given": {"following", 0, "", nil, "Pass stage"},
		"a pipeline on YOLO":         {"following", 0, "test", func(o *store.GafferOutcome) { o.Yolo = true }, "runs on YOLO"},
		"a split stage":              {"following", 0, "test", func(o *store.GafferOutcome) { o.Sessions[0].Stages[2].Kind = "test" }, "More than one stage of that pipeline is called “test”"},
		"an archived outcome":        {"following", 0, "pr", func(o *store.GafferOutcome) { o.ArchivedAt = 1 }, "That outcome is archived"},
		"a pipeline that is done":    {"done", 2, "pr", func(o *store.GafferOutcome) { o.Sessions[0].Stages[2].State = "done" }, "That stage has already started"},
	} {
		n++
		o := stagePipeline(t, m, fmt.Sprintf("%x", n+8), threeStages(), c.state, c.at, c.change)
		_, err := m.s.executeMCPFactory(context.Background(), m.write, "reet_choose_stage_skill", skillArgs(o, c.stage, "builtin:review", "use", nil))
		if err == nil || !strings.Contains(err.Error(), c.said) || !strings.Contains(err.Error(), "Nothing was changed.") {
			t.Fatalf("%s: %v", name, err)
		}
		unchanged(t, m, o, name)
		if _, err = m.s.executeMCPFactory(context.Background(), m.write, "reet_choose_stage_skill", skillArgs(o, c.stage, "builtin:review", "remove", nil)); err == nil {
			t.Fatalf("%s: removing was accepted", name)
		}
		unchanged(t, m, o, name+" (remove)")
	}
}
