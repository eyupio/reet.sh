package skillbuddy

// The values a skill can be matched on. Empty means unspecified, not a
// wildcard: a pin with no stage is broader, and a context field left empty is
// filled from the task when one of a few plain words names it.
const (
	StagePlan    = "plan"
	StageDesign  = "design"
	StageCode    = "code"
	StageReview  = "review"
	StageTest    = "test"
	StagePR      = "pr"
	StageBabysit = "babysit"
	StageVerify  = "verify"
	StageMerge   = "merge"
)

// Stages is the order a Factory pipeline runs in.
var Stages = []string{StagePlan, StageDesign, StageCode, StageReview, StageTest, StagePR, StageBabysit, StageVerify, StageMerge}

var (
	Scenarios   = []string{"feature", "bugfix", "refactor", "documentation"}
	DesignTypes = []string{"api", "data", "concurrency", "security", "reliability", "frontend"}
	TestTypes   = []string{"unit", "integration", "end-to-end", "regression", "performance", "security", "accessibility"}
)

// MatchContext is what a skill is matched against. Stage is the real Factory
// stage when there is one; Task is the words the person wrote.
type MatchContext struct {
	Task       string
	Stage      string
	Scenario   string
	DesignType string
	TestType   string
	// NoStageFromTask turns off the guess of a stage from the task's words, for
	// a caller whose empty Stage means "no stage" (a Factory custom stage), not
	// "none given".
	NoStageFromTask bool
}

func ValidStage(stage string) bool {
	if stage == "" {
		return true
	}
	for _, s := range Stages {
		if s == stage {
			return true
		}
	}
	return false
}

func ValidScenario(s string) bool   { return validValue(s, Scenarios) }
func ValidDesignType(s string) bool { return validValue(s, DesignTypes) }
func ValidTestType(s string) bool   { return validValue(s, TestTypes) }

func validValue(value string, allowed []string) bool {
	if value == "" {
		return true
	}
	for _, a := range allowed {
		if a == value {
			return true
		}
	}
	return false
}

// Reserved tag namespaces. A tag in one of these carries match metadata; a
// plain tag only ever feeds text recommendations.
const (
	TagStage    = "stage:"
	TagScenario = "scenario:"
	TagDesign   = "design-type:"
	TagTest     = "test-type:"
	TagMatchAny = "match:any"
)

// SkillPin is an explicit preference for a skill in one kind of work. Every
// empty selector is broader: a pin with none applies to any work.
type SkillPin struct {
	SkillID    string `json:"skillId"`
	Stage      string `json:"stage,omitempty"`
	Scenario   string `json:"scenario,omitempty"`
	DesignType string `json:"designType,omitempty"`
	TestType   string `json:"testType,omitempty"`
}

// SkillPreferences is an account's pins and the version a form sends back.
type SkillPreferences struct {
	Version int64      `json:"version"`
	Pins    []SkillPin `json:"pins"`
}

// ValidPin reports whether a pin names only known taxonomy values and a
// non-empty, bounded skill ID. Storage and loadability are the caller's.
func ValidPin(p SkillPin) bool {
	return p.SkillID != "" && len(p.SkillID) <= 300 && ValidStage(p.Stage) && ValidScenario(p.Scenario) && ValidDesignType(p.DesignType) && ValidTestType(p.TestType)
}

func (p SkillPin) selectors() int {
	n := 0
	for _, s := range []string{p.Stage, p.Scenario, p.DesignType, p.TestType} {
		if s != "" {
			n++
		}
	}
	return n
}

func (p SkillPin) matches(c MatchContext) bool {
	for _, pair := range [][2]string{{p.Stage, c.Stage}, {p.Scenario, c.Scenario}, {p.DesignType, c.DesignType}, {p.TestType, c.TestType}} {
		if pair[0] != "" && pair[0] != pair[1] {
			return false
		}
	}
	return true
}

type skillTags struct {
	stage, scenario, design, test []string
	any                           bool
}

// selectors is how many match tags the skill carries, match:any aside.
func (t skillTags) selectors() int {
	return len(t.stage) + len(t.scenario) + len(t.design) + len(t.test)
}

func parseTags(tags []string) skillTags {
	out := skillTags{}
	for _, tag := range tags {
		switch {
		case tag == TagMatchAny:
			out.any = true
		case len(tag) > len(TagStage) && tag[:len(TagStage)] == TagStage:
			out.stage = append(out.stage, tag[len(TagStage):])
		case len(tag) > len(TagScenario) && tag[:len(TagScenario)] == TagScenario:
			out.scenario = append(out.scenario, tag[len(TagScenario):])
		case len(tag) > len(TagDesign) && tag[:len(TagDesign)] == TagDesign:
			out.design = append(out.design, tag[len(TagDesign):])
		case len(tag) > len(TagTest) && tag[:len(TagTest)] == TagTest:
			out.test = append(out.test, tag[len(TagTest):])
		}
	}
	return out
}

// tagEvidence counts the supplied context fields the skill's tags agree with,
// and reports a contradiction when a supplied field's namespace is used for a
// different value. A favourite is eligible through match:any, real evidence or
// no match tags at all; Resolve treats the last as a favourite for any work.
func (t skillTags) evidence(c MatchContext) (matched int, ok bool) {
	for _, pair := range []struct {
		want   string
		have   []string
		absent bool
	}{
		{c.Stage, t.stage, c.Stage == ""},
		{c.Scenario, t.scenario, c.Scenario == ""},
		{c.DesignType, t.design, c.DesignType == ""},
		{c.TestType, t.test, c.TestType == ""},
	} {
		if pair.absent || len(pair.have) == 0 {
			continue
		}
		found := false
		for _, v := range pair.have {
			if v == pair.want {
				found = true
				break
			}
		}
		if !found {
			return 0, false
		}
		matched++
	}
	return matched, t.any || matched > 0
}
