package skillbuddy

import (
	"sort"
	"strings"
)

// Resolution is a resolver answer. Skills are what the person explicitly
// prefers for this work (a pin, a favourite or a match tag); Fill is the text
// matches that are not among them, in rank order. UsedDefault is true when no
// preference applied and Skills is Recommend's unchanged answer.
type Resolution struct {
	Skills      []Skill
	Fill        []Skill
	Warnings    []string
	UsedDefault bool
}

// Shown is what a person is offered: their preferences first, then the text
// matches, at most four. The Factory reads Skills alone, so a text match never
// enters a stage on its own.
func (r Resolution) Shown() []Skill {
	out := append(append([]Skill{}, r.Skills...), r.Fill...)
	if len(out) > 4 {
		out = out[:4]
	}
	return out
}

// phraseFields is the small deterministic map that fills a context field the
// caller left empty: a whole word (or words) of the task names the value. Every
// value a pin or a match tag can carry has at least one word here, and the
// first entry that matches a field wins.
var phraseFields = []struct {
	field, word, value string
}{
	{"scenario", "bug", "bugfix"},
	{"test", "regression", "regression"},
	{"design", "api", "api"},
	{"test", "unit test", "unit"},
	{"scenario", "feature", "feature"},
	{"scenario", "refactor", "refactor"},
	{"scenario", "refactoring", "refactor"},
	{"scenario", "documentation", "documentation"},
	{"scenario", "docs", "documentation"},
	{"design", "schema", "data"},
	{"design", "database", "data"},
	{"design", "concurrency", "concurrency"},
	{"design", "security", "security"},
	{"design", "reliability", "reliability"},
	{"design", "frontend", "frontend"},
	{"test", "integration", "integration"},
	{"test", "end to end", "end-to-end"},
	{"test", "e2e", "end-to-end"},
	{"test", "performance", "performance"},
	{"test", "accessibility", "accessibility"},
	{"test", "security", "security"},
}

func inferred(c MatchContext) MatchContext {
	words := " " + strings.Join(tokens(c.Task), " ") + " "
	for _, p := range phraseFields {
		if !strings.Contains(words, " "+p.word+" ") {
			continue
		}
		switch p.field {
		case "scenario":
			if c.Scenario == "" {
				c.Scenario = p.value
			}
		case "design":
			if c.DesignType == "" {
				c.DesignType = p.value
			}
		case "test":
			if c.TestType == "" {
				c.TestType = p.value
			}
		}
	}
	return c
}

// stageFromTask is the one stage the task's words name, for a chat that has no
// Factory stage. A task that names none, or two different ones, names no stage:
// a pin or a stage tag then waits for clearer words rather than guessing.
func stageFromTask(task string) string {
	stage := ""
	for w := range words(task) {
		named, ok := stageForms[w]
		if !ok {
			continue
		}
		if stage != "" && stage != named {
			return ""
		}
		stage = named
	}
	return stage
}

type resolved struct {
	sk    Skill
	class int
	sel   int
	score int
}

// PinnedReason is the reason Resolve gives a skill chosen by a pin, so a caller
// can tell a pin from a tag match.
const PinnedReason = "Pinned for this work."

// Resolve picks the skills for one context from what the person explicitly
// prefers. It is pure: no storage, network, clock, random or model. Pins win
// over favourites, favourites over other tag matches, and a skill tagged for
// any work comes after every specific match. A favourite with no match tags is
// a favourite for any work. Recommend's text matches follow in Fill, and are
// the whole answer only when no preference applies.
func Resolve(ctx MatchContext, catalogue []Skill, prefs SkillPreferences) Resolution {
	c := inferred(ctx)
	recommended := Recommend(c.Task, ctx.Stage, catalogue)
	// A stage the task names stands in for pins and tags only: Recommend keeps
	// the caller's stage and its own reading of the task.
	if c.Stage == "" && !c.NoStageFromTask {
		c.Stage = stageFromTask(c.Task)
	}
	score := map[string]int{}
	for _, sk := range recommended {
		score[sk.ID] = sk.Score
	}

	byID := map[string]Skill{}
	for _, sk := range catalogue {
		byID[sk.ID] = sk
	}
	best := map[string]resolved{}
	add := func(r resolved) {
		if old, ok := best[r.sk.ID]; !ok || better(r, old) {
			best[r.sk.ID] = r
		}
	}

	pins := map[string][]SkillPin{}
	for _, pin := range prefs.Pins {
		if !ValidPin(pin) {
			continue
		}
		pins[pin.SkillID] = append(pins[pin.SkillID], pin)
	}
	for id, list := range pins {
		sk, ok := byID[id]
		if !ok || !eligible(sk) {
			continue
		}
		tags := parseTags(sk.Tags)
		sel := -1
		for _, pin := range list {
			if !pin.matches(c) {
				continue
			}
			if _, ok := tags.evidence(c); !ok && len(tags.stage)+len(tags.scenario)+len(tags.design)+len(tags.test) > 0 {
				continue
			}
			if pin.selectors() > sel {
				sel = pin.selectors()
			}
		}
		if sel >= 0 {
			sk.Reason = PinnedReason
			add(resolved{sk: sk, class: 0, sel: sel, score: score[id]})
		}
	}

	for _, sk := range catalogue {
		if !eligible(sk) {
			continue
		}
		tags := parseTags(sk.Tags)
		matched, ok := tags.evidence(c)
		if !ok {
			// A favourite with no match tags is a favourite for any work; one
			// tagged for other work waits for the work its tags name.
			if !sk.Favourite || tags.selectors() > 0 {
				continue
			}
			sk.Reason = reasonFor(3, c)
			add(resolved{sk: sk, class: 3, sel: 0, score: score[sk.ID]})
			continue
		}
		class := 2
		if sk.Favourite {
			class = 1
		}
		if matched == 0 {
			// match:any alone loses to every specific match, a favourite first.
			class = 4
			if sk.Favourite {
				class = 3
			}
		}
		sk.Reason = reasonFor(class, c)
		add(resolved{sk: sk, class: class, sel: matched, score: score[sk.ID]})
	}

	out := make([]resolved, 0, len(best))
	for _, r := range best {
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool { return better(out[i], out[j]) })

	res := Resolution{Skills: []Skill{}}
	for _, r := range out {
		res.Skills = append(res.Skills, r.sk)
	}
	for _, pin := range prefs.Pins {
		if !ValidPin(pin) {
			continue
		}
		if sk, ok := byID[pin.SkillID]; !ok || !eligible(sk) {
			res.Warnings = append(res.Warnings, "The pin for "+pin.SkillID+" was skipped: that skill is not available here.")
		}
	}
	if len(res.Skills) == 0 {
		res.UsedDefault = true
		res.Skills = recommended
	}
	if len(res.Skills) > 4 {
		res.Skills = res.Skills[:4]
	}
	if !res.UsedDefault {
		preferred := map[string]bool{}
		for _, r := range out {
			preferred[r.sk.ID] = true
		}
		for _, sk := range recommended {
			if !preferred[sk.ID] {
				res.Fill = append(res.Fill, sk)
			}
		}
	}
	return res
}

func eligible(sk Skill) bool {
	return !sk.Disabled && sk.Source != "community" && sk.Source != "curated"
}

func better(a, b resolved) bool {
	if a.class != b.class {
		return a.class < b.class
	}
	if a.sel != b.sel {
		return a.sel > b.sel
	}
	if a.score != b.score {
		return a.score > b.score
	}
	return a.sk.ID < b.sk.ID
}

func reasonFor(class int, c MatchContext) string {
	var parts []string
	for _, p := range []struct{ name, value string }{{"stage", c.Stage}, {"scenario", c.Scenario}, {"design", c.DesignType}, {"test", c.TestType}} {
		if p.value != "" {
			parts = append(parts, p.name+" "+p.value)
		}
	}
	switch class {
	case 1:
		if len(parts) > 0 {
			return "Favourite matching " + strings.Join(parts, ", ") + "."
		}
		return "Favourite for this work."
	case 3:
		return "Favourite for any work."
	case 4:
		return "Tagged for any work."
	default:
		if len(parts) > 0 {
			return "Matches " + strings.Join(parts, ", ") + "."
		}
		return "Matches this work."
	}
}
