package gaffer

import (
	"errors"
	"fmt"
	"github.com/eyupio/reet.sh/internal/skillbuddy"
	"github.com/eyupio/reet.sh/internal/store"
	"strings"
	"testing"
)

func TestSelectedSkillsReachOnlyTheirStageAndKeepTheBoundary(t *testing.T) {
	sk := reviewSkill()
	item := store.GafferOutcomeSession{Prompt: strings.Repeat("The complete project brief. ", 1000), Stages: []store.GafferOutcomeStage{{Kind: "code"}, {Kind: "review", SkillGuidance: []skillbuddy.Skill{sk}}, {Kind: "test"}}}
	review, ok := stagePrompt(store.GafferOutcome{}, item, 1)
	if !ok {
		t.Fatal("stage did not fit")
	}
	if !strings.Contains(review, sk.Instructions) || !strings.HasSuffix(review, "Do not merge.") || len(review) > MaxOutcomePromptBytes {
		t.Fatalf("invalid reviewed stage prompt %d: %s", len(review), review)
	}
	first, ok := stagePrompt(store.GafferOutcome{}, item, 0)
	if !ok || strings.Contains(first, sk.Instructions) {
		t.Fatal("review guidance leaked into code stage")
	}
}

func reviewSkill() skillbuddy.Skill {
	for _, sk := range skillbuddy.Builtins() {
		if sk.ID == "builtin:review" {
			return sk
		}
	}
	panic("missing review skill")
}

func TestSendingPipelineBackPreservesReviewedSkillGuidance(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	uid := r.p.UserID
	o := r.followedOutcome(t, "1", "", "unfollowed")
	first := reviewSkill()
	future := first
	future.ID, future.Name, future.Revision, future.Instructions = "builtin:test", "Pinned test guidance", "reviewed-revision", "Verify the tenant boundary."
	var err error
	o, err = r.st.UpdateGafferOutcomeFor(uid, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
		o.State = "stopped"
		o.Sessions[0].Stages = []store.GafferOutcomeStage{
			{Kind: "review", Tool: "opencode", State: "running", RequestID: strings.Repeat("6", 32), SkillGuidance: []skillbuddy.Skill{first}},
			{Kind: "test", Tool: "opencode", State: "pending", RequestID: strings.Repeat("7", 32), SkillGuidance: []skillbuddy.Skill{future}},
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	back, err := r.s.SendPipelineBack(uid, o.ID, "a", "review", "Recheck the tenant boundary.")
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []skillbuddy.Skill{first, future} {
		stage := back.Sessions[0].Stages[i]
		if len(stage.SkillGuidance) != 1 || stage.SkillGuidance[0].ID != want.ID || stage.SkillGuidance[0].Revision != want.Revision || stage.SkillGuidance[0].Instructions != want.Instructions {
			t.Fatalf("reviewed guidance lost during send-back: %+v", stage)
		}
		if sent, ok := stagePrompt(back, back.Sessions[0], i); !ok || !strings.Contains(sent, want.Instructions) {
			t.Fatal("restarted prompt omitted pinned guidance")
		}
	}
}

func TestSelectedSkillsRemainInUsageFailoverPrompt(t *testing.T) {
	sk := reviewSkill()
	item := store.GafferOutcomeSession{Prompt: strings.Repeat("Project context. ", 1000), Stages: []store.GafferOutcomeStage{{Kind: "review", UsageFailover: true, SkillGuidance: []skillbuddy.Skill{sk}}, {Kind: "test"}}}
	prompt, ok := stagePrompt(store.GafferOutcome{}, item, 0)
	if !ok || !strings.Contains(prompt, sk.Instructions) || !strings.Contains(prompt, "previous worker reached its usage limit") || !strings.HasSuffix(prompt, "Do not merge.") || len(prompt) > MaxOutcomePromptBytes {
		t.Fatalf("failover lost guidance or stage boundary: %s", prompt)
	}
}

// twoFullSkills is two skills that together fill the guidance a stage may hold.
func twoFullSkills(t *testing.T) []skillbuddy.Skill {
	t.Helper()
	mk := func(id string) skillbuddy.Skill {
		return skillbuddy.Skill{ID: id, Name: "Skill " + id, Revision: "r1", Instructions: "x"}
	}
	a, b := mk("personal:a"), mk("personal:b")
	pad := func(sk *skillbuddy.Skill, total int) {
		sk.Instructions = strings.Repeat("g", total-len(skillbuddy.Prompt(*sk))+1)
	}
	pad(&a, MaxStageGuidanceBytes/2)
	pad(&b, MaxStageGuidanceBytes/2)
	if got := len(skillbuddy.Prompt(a)) + len(skillbuddy.Prompt(b)); got != MaxStageGuidanceBytes {
		t.Fatalf("two skills hold %d bytes, want %d", got, MaxStageGuidanceBytes)
	}
	return []skillbuddy.Skill{a, b}
}

func tenCriteria() []store.GafferCriterion {
	var out []store.GafferCriterion
	for i := 0; i < 10; i++ {
		out = append(out, store.GafferCriterion{Text: strings.Repeat("c", 300)})
	}
	return out
}

func TestStagePromptSendsGuidanceWhole(t *testing.T) {
	skills := twoFullSkills(t)
	later := store.GafferOutcomeSession{Prompt: "BRIEF-MARKER build it", Stages: []store.GafferOutcomeStage{
		{Kind: "code", State: "done", Summary: strings.Repeat("h", maxHandoverBytes)}, {Kind: "review", SkillGuidance: skills}, {Kind: "test"}}}
	prompt, ok := stagePrompt(store.GafferOutcome{}, later, 1)
	if !ok || len(prompt) > MaxOutcomePromptBytes || !strings.HasSuffix(prompt, "Do not merge.") || !strings.Contains(prompt, "BRIEF-MARKER") {
		t.Fatalf("later stage: ok=%v len=%d", ok, len(prompt))
	}
	for _, sk := range skills {
		if !strings.Contains(prompt, sk.Instructions) {
			t.Fatalf("skill %s was cut", sk.ID)
		}
	}
	first := store.GafferOutcomeSession{Prompt: strings.Repeat("b", 6000), Stages: []store.GafferOutcomeStage{{Kind: "review", SkillGuidance: skills}}}
	prompt, ok = stagePrompt(store.GafferOutcome{}, first, 0)
	if !ok || len(prompt) > MaxOutcomePromptBytes || !strings.HasSuffix(prompt, "Do not merge.") {
		t.Fatalf("first stage: ok=%v len=%d", ok, len(prompt))
	}
	for _, sk := range skills {
		if !strings.Contains(prompt, sk.Instructions) {
			t.Fatalf("skill %s was cut on the first stage", sk.ID)
		}
	}
}

func TestAStageThatCannotFitIsNotStarted(t *testing.T) { // Review Focus 2
	skills := twoFullSkills(t)
	item := store.GafferOutcomeSession{Prompt: "brief", Criteria: tenCriteria(), Stages: []store.GafferOutcomeStage{{Kind: "review", SkillGuidance: skills}}}
	if prompt, ok := stagePrompt(store.GafferOutcome{}, item, 0); ok {
		t.Fatalf("ten criteria and two full skills were sent in %d bytes", len(prompt))
	}
	custom := store.GafferOutcomeSession{Prompt: "brief", Stages: []store.GafferOutcomeStage{{Kind: CustomStage, Name: "Audit", Prompt: strings.Repeat("p", MaxStagePromptBytes), SkillGuidance: skills}}}
	if _, ok := stagePrompt(store.GafferOutcome{}, custom, 0); ok {
		t.Fatal("a full custom prompt and two full skills were sent")
	}
}

func TestGuidanceFits(t *testing.T) { // Review Focus 5
	if !GuidanceFits(0, nil, MaxStageGuidanceBytes) {
		t.Fatal("two full skills alone must fit")
	}
	if GuidanceFits(MaxStagePromptBytes, nil, MaxStageGuidanceBytes) {
		t.Fatal("a full prompt and two full skills must not fit")
	}
	if GuidanceFits(maxPartBriefBytes, nil, MaxStageGuidanceBytes) {
		t.Fatal("a full part brief and two full skills must not fit")
	}
	var ten []string
	for i := 0; i < 10; i++ {
		ten = append(ten, strings.Repeat("c", 300))
	}
	if !GuidanceFits(0, ten, 2800) {
		t.Fatal("ten criteria and 2,800 bytes of guidance must fit")
	}
	if GuidanceFits(0, nil, MaxStageGuidanceBytes+1) {
		t.Fatal("more than the stage limit must not fit")
	}
}

func TestTheStageReserveCoversReetsOwnSentences(t *testing.T) {
	kinds := []string{"plan", "design", "code", "review", "test", "pr", "babysit", "verify", "merge", CustomStage}
	worst := 0
	for _, kind := range kinds {
		for _, failover := range []bool{false, true} {
			stages := []store.GafferOutcomeStage{{Kind: kind, Name: "Audit", Prompt: "", UsageFailover: failover, SentBack: strings.Repeat("s", 400)}}
			for _, other := range kinds {
				stages = append(stages, store.GafferOutcomeStage{Kind: other, Name: "Audit", Summary: "x"})
			}
			item := store.GafferOutcomeSession{Stages: stages}
			prompt, ok := stagePrompt(store.GafferOutcome{}, item, 0)
			if !ok {
				t.Fatalf("%s stage did not fit with no brief", kind)
			}
			worst = max(worst, len(prompt)-400)
			// And as a later stage, after every other kind.
			later := store.GafferOutcomeSession{Stages: append(append([]store.GafferOutcomeStage{}, stages[1:]...), stages[0])}
			prompt, ok = stagePrompt(store.GafferOutcome{}, later, len(later.Stages)-1)
			if !ok {
				t.Fatalf("%s stage did not fit as a later stage", kind)
			}
			worst = max(worst, len(prompt)-400)
		}
	}
	if worst > stageFixedBytes {
		t.Fatalf("reet's own sentences take up to %d bytes, more than stageFixedBytes %d", worst, stageFixedBytes)
	}
}

func TestAPathwayStageWithTooMuchForOnePromptIsNamed(t *testing.T) {
	skills := twoFullSkills(t)
	load := func(id string) (skillbuddy.Skill, error) {
		for _, sk := range skills {
			if sk.ID == id {
				return sk, nil
			}
		}
		return skillbuddy.Skill{}, errors.New("unknown")
	}
	p := store.GafferPathway{Name: "Deep", Stages: []store.GafferPathwayStage{{Kind: CustomStage, Name: "Audit", Prompt: strings.Repeat("p", MaxStagePromptBytes), Skills: []string{skills[0].ID, skills[1].ID}}}}
	_, problems := pathwayStages(p, load)
	if len(problems) != 1 || !strings.Contains(problems[0], "The Deep pathway's Audit stage has more instructions and guidance than fit in one opening prompt, with the skill personal:a.") {
		t.Fatalf("problems: %v", problems)
	}
}

// The same bound, measured on the whole prompt rather than the sentences alone:
// a sent-back reason kept at 400 bytes, a usage-limit note, a split stage with
// long part names and later custom stages with long names. What
// stageFixedBytes does not reserve is left out, as it is stated there: the
// outcome's images line, and more than four later stages with 40-rune names
// (eight such names after four long-named parts take 2157 bytes).
func TestTheStageReserveCoversTheWholePromptWithLongNames(t *testing.T) {
	name := func(c string, i int) string { return fmt.Sprintf("%s%02d", strings.Repeat(c, 38), i) } // 40 runes
	part := func(c string, i int) string { return fmt.Sprintf("%s%02d", strings.Repeat(c, 78), i) } // 80 runes
	const lateCustom = 4
	worst := 0
	for _, kind := range []string{"plan", "design", "code", "review", "test"} {
		stages := []store.GafferOutcomeStage{{Kind: kind, Part: part("a", 0), Brief: "", UsageFailover: true, SentBack: strings.Repeat("s", 400)}}
		for i := 1; i < MaxStageParts; i++ {
			stages = append(stages, store.GafferOutcomeStage{Kind: kind, Part: part("a", i), Summary: "x"})
		}
		for i := 0; len(stages) < MaxStageParts+lateCustom; i++ {
			stages = append(stages, store.GafferOutcomeStage{Kind: CustomStage, Name: name("n", i), Prompt: "", Summary: "x"})
		}
		item := store.GafferOutcomeSession{Stages: stages}
		prompt, ok := stagePrompt(store.GafferOutcome{}, item, 0)
		if !ok {
			t.Fatalf("%s part did not fit with no brief", kind)
		}
		worst = max(worst, len(prompt))
		// The same stage, as the last of its parts, after custom stages with long names.
		after := append(append([]store.GafferOutcomeStage{}, stages[MaxStageParts:]...), stages[:MaxStageParts]...)
		after[len(after)-MaxStageParts].SentBack = strings.Repeat("s", 400)
		after[len(after)-MaxStageParts].UsageFailover = true
		prompt, ok = stagePrompt(store.GafferOutcome{}, store.GafferOutcomeSession{Stages: after}, len(after)-MaxStageParts)
		if !ok {
			t.Fatalf("%s part did not fit as a later stage", kind)
		}
		worst = max(worst, len(prompt))
		// A custom stage with a 40-rune name, with the long-named parts after it.
		custom := []store.GafferOutcomeStage{{Kind: CustomStage, Name: name("c", 0), UsageFailover: true, SentBack: strings.Repeat("s", 400)}}
		custom = append(custom, stages...)
		prompt, ok = stagePrompt(store.GafferOutcome{}, store.GafferOutcomeSession{Stages: custom}, 0)
		if !ok {
			t.Fatalf("custom stage did not fit")
		}
		worst = max(worst, len(prompt))
	}
	t.Logf("whole prompt with no brief: %d bytes", worst)
	if worst > stageFixedBytes {
		t.Fatalf("a stage's prompt with no brief takes up to %d bytes, more than stageFixedBytes %d", worst, stageFixedBytes)
	}
}
