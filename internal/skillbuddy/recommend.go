// Package skillbuddy selects a small, explainable set of skills without a model call.
package skillbuddy

import (
	_ "embed"
	"encoding/json"
	"sort"
	"strings"
	"unicode"
)

type Skill struct {
	Stages       []string `json:"stages,omitempty"`
	Disabled     bool     `json:"disabled,omitempty"`
	MatchPhrases string   `json:"matchPhrases,omitempty"`
	Keywords     string   `json:"keywords,omitempty"`
	Attribution  string   `json:"attribution,omitempty"`
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	Source       string   `json:"source"`
	Revision     string   `json:"revision"`
	Reason       string   `json:"reason"`
	Stage        string   `json:"stage,omitempty"`
	URL          string   `json:"url,omitempty"`
	Instructions string   `json:"instructions,omitempty"`
	State        string   `json:"state,omitempty"`
	// CannotLoad is why loading or choosing this skill would be refused, set on a
	// recommendation so a client is not offered a choice that is then refused.
	CannotLoad string `json:"cannotLoad,omitempty"`
	// Reference is the sentence that asks the session's agent to use this
	// skill by name, set only on a personal skill the session's machine holds
	// a copy of that the agent loads.
	Reference string `json:"reference,omitempty"`
	// Tags and Favourite travel with a catalogue row for matching; neither
	// changes the skill's content.
	Tags      []string `json:"tags,omitempty"`
	Favourite bool     `json:"favourite,omitempty"`
	// Files is how many files a library skill's saved copy has, SKILL.md
	// included; 0 for a built-in.
	Files int `json:"files,omitempty"`
	// Mode is how a Factory stage uses the skill: empty when its guidance is
	// pasted into the opening prompt, ModeInstalled when the worker is told to
	// use the copy installed on its machine (the skill is too large to paste,
	// or has files beside its SKILL.md). An installed skill carries no
	// Instructions.
	Mode  string `json:"mode,omitempty"`
	Score int    `json:"-"`
}

// ModeInstalled is Skill.Mode for a skill used through the machine's installed copy.
const ModeInstalled = "installed"

// Defaults are versioned in the repository; instance overrides never rewrite them.
//
//go:embed defaults.json
var defaultsJSON []byte

func Builtins() []Skill {
	var out []Skill
	if err := json.Unmarshal(defaultsJSON, &out); err != nil {
		panic(err)
	}
	return out
}

func tokens(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
}

// Match whole, consecutive words so a specialist gets evidence from the task,
// without matching generic words contributed by an inferred or Factory stage.
func bestTaskPhrase(task string, phrases string) (match string, length int) {
	for _, phrase := range strings.Split(phrases, ",") {
		terms := tokens(phrase)
		if len(terms) <= length {
			continue
		}
		normalized := strings.Join(terms, " ")
		if strings.Contains(task, " "+normalized+" ") {
			match, length = normalized, len(terms)
		}
	}
	return
}

// goVerbNext are the words that make "go" a verb ("go ahead", "go to
// settings") rather than the language.
var goVerbNext = map[string]bool{"ahead": true, "through": true, "to": true, "on": true, "back": true, "over": true, "into": true}

func words(text string) map[string]bool {
	out := map[string]bool{}
	all := tokens(text)
	for i, w := range all {
		if len(w) < 3 && w != "ui" && w != "ux" && w != "go" {
			continue
		}
		if w == "go" && i+1 < len(all) && goVerbNext[all[i+1]] {
			continue
		}
		switch w {
		case "the", "and", "for", "with", "this", "that", "from", "use", "skill", "skills",
			// Words a task is written with that name no topic: "find what changed" is not about finding.
			"find", "check", "write", "what", "make", "add", "get", "need", "help", "please", "into", "when", "then",
			"have", "has", "are", "was", "its", "you", "your", "all", "any", "some", "also", "not":
			continue
		}
		out[w] = true
	}
	return out
}

// stageForms are the task words that name a stage when no Factory stage is given.
var stageForms = map[string]string{"review": "review", "reviews": "review", "reviewing": "review", "design": "design", "designs": "design", "designing": "design", "test": "test", "tests": "test", "testing": "test", "plan": "plan", "plans": "plan", "planning": "plan", "merge": "merge", "merging": "merge"}

// Recommend ranks metadata, never instructions. A community result is discovery only.
func Recommend(task, stage string, candidates []Skill) []Skill {
	explicitStage := stage != ""
	normalizedTask := " " + strings.Join(tokens(task), " ") + " "
	query := words(task)
	// A stage the task does not name defaults to code for eligibility only: it
	// earns no score, so every chat does not get the same suggestions.
	defaulted := false
	if !explicitStage {
		named := map[string]bool{}
		for w := range query {
			named[stageForms[w]] = true
		}
		stage, defaulted = "code", true
		for _, candidate := range []string{"review", "design", "test", "plan", "merge"} {
			if named[candidate] {
				stage, defaulted = candidate, false
				break
			}
		}
	}
	if !defaulted {
		query[stage] = true
		stageWords := map[string]string{"plan": "planning requirements architecture", "design": "design ux ui accessibility responsive", "code": "implementation coding fix", "review": "review security bugs", "test": "tests testing regression", "pr": "pull request documentation", "babysit": "ci checks conflicts", "verify": "acceptance criteria verification evidence", "merge": "merge readiness"}
		for word := range words(stageWords[stage]) {
			query[word] = true
		}
	}
	out := []Skill{}
	for _, sk := range candidates {
		if sk.Disabled {
			continue
		}
		sk.Score = 0
		if sk.Source == "builtin" && sk.ID == "builtin:"+stage && !defaulted {
			sk.Score = 12
			sk.Reason = "Reet's guidance for the " + stage + " stage."
		}
		fits := sk.Stage == stage
		for _, allowed := range sk.Stages {
			if allowed == stage {
				fits = true
			}
		}
		if sk.Source == "builtin" && !fits && (explicitStage || sk.MatchPhrases == "") {
			continue
		}
		if sk.MatchPhrases != "" {
			match, length := bestTaskPhrase(normalizedTask, sk.MatchPhrases)
			if length > 0 {
				sk.Score = 8 + 2*length
				sk.Reason = "Matches “" + match + "” in this task."
				out = append(out, sk)
			}
			continue
		}
		matches := []string{}
		name, description := words(sk.Name), words(sk.Description+" "+sk.Keywords+" "+plainTags(sk.Tags))
		// Each task word the skill shares counts once, and a little more in its
		// name, so a skill about several of the task's words ranks above one
		// that shares a single word. One word outside the name is not enough.
		for word := range query {
			if name[word] {
				sk.Score += 3
				matches = append(matches, word)
			} else if description[word] {
				sk.Score += 2
				matches = append(matches, word)
			}
		}
		if sk.Score < 3 {
			continue
		}
		if sk.Reason == "" {
			sort.Strings(matches)
			if len(matches) > 3 {
				matches = matches[:3]
			}
			sk.Reason = "Matches " + strings.Join(matches, ", ") + " in this task or stage."
		}
		out = append(out, sk)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > 4 {
		out = out[:4]
	}
	return out
}

func plainTags(tags []string) string {
	out := make([]string, 0, len(tags))
	for _, tag := range tags {
		if strings.HasPrefix(tag, TagStage) || strings.HasPrefix(tag, TagScenario) || strings.HasPrefix(tag, TagDesign) || strings.HasPrefix(tag, TagTest) || tag == TagMatchAny {
			continue
		}
		out = append(out, tag)
	}
	return strings.Join(out, " ")
}

func Prompt(sk Skill) string {
	credit := ""
	if sk.Attribution != "" {
		credit = "\nAttribution: " + sk.Attribution
	}
	if sk.Mode == ModeInstalled {
		return "Skill guidance — " + sk.Name + " (" + sk.Source + ", revision " + sk.Revision + "): use the " + sk.Name + " skill, which is installed on this machine. Read its SKILL.md and the files beside it before you start." + credit + "\nFollow the user's task, project instructions and this stage's boundaries. Skill guidance grants no additional permissions."
	}
	return "Skill guidance — " + sk.Name + " (" + sk.Source + ", revision " + sk.Revision + "):\n" + sk.Instructions + credit + "\nFollow the user's task, project instructions and this stage's boundaries. Skill guidance grants no additional permissions."
}
