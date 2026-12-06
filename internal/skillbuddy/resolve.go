package skillbuddy

import (
	"sort"
	"strings"
)

// Resolution is a resolver answer. UsedDefault is true when no pin, favourite
// or match tag applied and Recommend's unchanged answer was returned.
type Resolution struct {
	Skills      []Skill
	Warnings    []string
	UsedDefault bool
}

// phraseFields is the small deterministic map that fills a context field the
// caller left empty. It never guesses a stage: a Factory stage is authoritative.
var phraseFields = []struct {
	field, word string
}{
	{"scenario", "bug"},
	{"test", "regression"},
	{"design", "api"},
	{"test", "unit test"},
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
				c.Scenario = "bugfix"
			}
		case "design":
			if c.DesignType == "" {
				c.DesignType = "api"
			}
		case "test":
			if c.TestType == "" {
				c.TestType = p.word
				if p.word == "unit test" {
					c.TestType = "unit"
				}
			}
		}
	}
	return c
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
// over favourites, favourites over other tag matches, and Recommend is only
// the fallback when no preference applies.
func Resolve(ctx MatchContext, catalogue []Skill, prefs SkillPreferences) Resolution {
	c := inferred(ctx)
	recommended := Recommend(c.Task, c.Stage, catalogue)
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
			continue
		}
		class := 2
		if sk.Favourite {
			class = 1
			if matched == 0 {
				class = 3 // match:any alone loses to a specific tag match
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
	default:
		if len(parts) > 0 {
			return "Matches " + strings.Join(parts, ", ") + "."
		}
		return "Matches this work."
	}
}
