package gaffer

import (
	"errors"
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
	if !GuidanceFits(0, ten, 3000) {
		t.Fatal("ten criteria and 3,000 bytes of guidance must fit")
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
			worst = max(worst, len(prompt))
			// And as a later stage, after every other kind.
			later := store.GafferOutcomeSession{Stages: append(append([]store.GafferOutcomeStage{}, stages[1:]...), stages[0])}
			prompt, ok = stagePrompt(store.GafferOutcome{}, later, len(later.Stages)-1)
			if !ok {
				t.Fatalf("%s stage did not fit as a later stage", kind)
			}
			worst = max(worst, len(prompt))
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

// A stage that holds a skill by reference names it on its launch, for the
// agent the stage starts on now: the agent changed after the skill was
// attached (here the stage was edited), and the launch carries the new one,
// so the starter judges the installed copy's reach for it (Review Focus 4).
func TestALaunchNamesTheSkillsHeldByReferenceForTheAgentThatStarts(t *testing.T) {
	r := outcomeFixture(t)
	in := pipelineInput(r, false)
	big := skillbuddy.Skill{ID: "library:big", Name: "big-audit", Source: "personal", Revision: "r1", Mode: skillbuddy.ModeInstalled, Files: 3, State: "selected"}
	in.Sessions[0].Stages[1].Skills = []skillbuddy.Skill{big}
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	code := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	if first := r.starter.asked()[0]; len(first.InstalledSkills) != 0 {
		t.Fatalf("the code stage holds no skill: %+v", first.InstalledSkills)
	}
	// The review stage's agent is changed after its skill was attached under OpenCode.
	err = store.ErrGafferOutcomeBusy
	for attempt := 0; errors.Is(err, store.ErrGafferOutcomeBusy) && attempt < 5; attempt++ {
		var now store.GafferOutcome
		if now, err = r.st.GafferOutcomeFor(r.p.UserID, created.ID); err != nil {
			t.Fatal(err)
		}
		_, err = r.st.UpdateGafferOutcomeFor(r.p.UserID, now.ID, now.Revision, func(o *store.GafferOutcome) bool {
			o.Sessions[0].Stages[1].Tool, o.Sessions[0].Stages[1].Model = "claude", ""
			return true
		})
	}
	if err != nil {
		t.Fatal(err)
	}
	r.s.stageHandedOver(r.p.UserID, code.ConversationID, "Endpoint and tests are committed on the branch.", "gaffer")
	// The review stage is started: it is asked for whether or not it is then followed.
	r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.Stage == 1 && len(r.starter.asked()) >= 2 })
	asked := r.starter.asked()
	review := asked[len(asked)-1]
	if review.Tool != "claude" || len(review.InstalledSkills) != 1 || review.InstalledSkills[0] != "big-audit" || !strings.Contains(review.Prompt, "use the big-audit skill, which is installed on this machine") {
		t.Fatalf("review launch: tool %q skills %v", review.Tool, review.InstalledSkills)
	}
}
