package terminalproto

import (
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const LaunchFeature = "launch-v1"
const MaxModelBytes = 100
const MaxDirBytes = 4096
const MaxPromptBytes = 8000

var launchTools = map[string]bool{"claude": true, "codex": true, "opencode": true}

// SupportsLaunch reports whether the peer advertised launch-v1 in
// X-Reet-Terminal-Features. Launch fields are never sent without it.
func SupportsLaunch(features string) bool {
	for _, feature := range strings.Split(features, ",") {
		if strings.TrimSpace(feature) == LaunchFeature {
			return true
		}
	}
	return false
}

func ValidTool(id string) bool { return launchTools[id] }

// retiredTools are agents reet no longer offers, starts or manages. An older
// connector may still report one in its capability Tools list; the list keeps
// validating so the machine stays connected, and the tool is never offered.
var retiredTools = map[string]bool{"gemini": true}

// RetiredTool reports whether id is an agent reet has retired.
func RetiredTool(id string) bool { return retiredTools[id] }

// RetiredTools lists the retired agent ids in order.
func RetiredTools() []string {
	out := make([]string, 0, len(retiredTools))
	for id := range retiredTools {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// ValidModel, ValidDir and ValidPrompt expose the exact rules the connector
// applies to Create fields, so the controller's stores and APIs never copy them.
// Unlike the Create fields they refuse the empty value; callers skip optional
// fields themselves.
func ValidModel(model string) bool { return validModel(model) }

// ValidEffort accepts the empty value (the agent's own default) and the effort
// levels a preset maps. A preset maps only the levels its CLI takes.
func ValidEffort(effort string) bool {
	return BasicEffort(effort) || effort == "xhigh" || effort == "max"
}

// chatOnlyEfforts are thinking levels a built-in chat agent offers beyond
// the levels a CLI preset maps. A test in internal/acpagent fails when an
// agent advertises a level CrewEffortWord does not know.
var chatOnlyEfforts = []string{"ultra"}

// CrewEffortWord reports whether the last part of a work order's crew member
// reads as its effort: a level a CLI preset maps, or one a built-in chat
// agent offers. "default" is not one: the agent's default is an effort left
// out, so claude/opus/default names a model "opus/default".
func CrewEffortWord(s string) bool {
	return s != "" && (ValidEffort(s) || slices.Contains(chatOnlyEfforts, s))
}

// BasicEffort reports whether effort is the default or one of the levels every
// peer knows. Any other level is sent only where effort-levels-v1 was
// negotiated: an older peer refuses it.
func BasicEffort(effort string) bool {
	return effort == "" || effort == "low" || effort == "medium" || effort == "high"
}

// ValidProvider accepts the empty value (Cline's own choice) and a provider id
// that passes the model-name rule.
func ValidProvider(provider string) bool { return provider == "" || validModel(provider) }

// ValidDir accepts an absolute folder with no control characters.
func ValidDir(dir string) bool { return validDir(dir) }

// ValidPrompt accepts a non-empty opening prompt within MaxPromptBytes.
func ValidPrompt(prompt string) bool { return validPrompt(prompt) }

func validTools(tools []string, v2 bool) bool {
	for i, tool := range tools {
		validTool := ValidTool(tool) || (v2 && ValidToolV2(tool)) || RetiredTool(tool)
		ordered := i == 0 || tools[i-1] < tool
		if !validTool || !ordered {
			return false
		}
	}
	return true
}

func validModel(model string) bool {
	if model == "" || len(model) > MaxModelBytes {
		return false
	}
	for i := range model {
		b := model[i]
		alnum := b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9'
		allowedPunct := i > 0 && strings.ContainsRune("._:/@+-", rune(b))
		if !alnum && !allowedPunct {
			return false
		}
	}
	return true
}

func validDir(dir string) bool {
	valid := strings.HasPrefix(dir, "/") && len(dir) <= MaxDirBytes && utf8.ValidString(dir)
	if !valid {
		return false
	}
	for _, r := range dir {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func validPrompt(prompt string) bool {
	validLength := prompt != "" && len(prompt) <= MaxPromptBytes && utf8.ValidString(prompt)
	if !validLength || prompt[0] == '-' {
		return false
	}
	for _, r := range prompt {
		if unicode.IsControl(r) && r != '\n' {
			return false
		}
	}
	return true
}

func (c Create) validLaunch() bool {
	if c.Tool == "" {
		return c.Model == "" && (c.Dir == "" || validDir(c.Dir)) && c.Prompt == "" && c.Effort == "" && c.Provider == "" && !c.Yolo && !c.Resume
	}
	if c.Provider != "" && !(validModel(c.Provider) && (c.Structured && ToolTakesProvider(c.Tool) || !c.Structured && ToolTakesTerminalProvider(c.Tool))) {
		return false
	}
	validEffort := ValidEffort(c.Effort)
	if c.Structured {
		validEffort = c.Effort == "" || ValidModel(c.Effort)
	}
	return ValidToolV2(c.Tool) && validEffort && (c.Model == "" || validModel(c.Model)) && (c.Dir == "" || validDir(c.Dir)) && (c.Prompt == "" || validPrompt(c.Prompt))
}

// positionalPromptTools take the opening prompt as a positional operand after
// "--". Their parsers can still treat a bare first operand as a subcommand name
// (claude dispatches `purge`, `update`, `install` that way), so such a prompt
// must contain whitespace, which no command name does.
var positionalPromptTools = map[string]bool{"claude": true, "codex": true, "cline": true}

// PromptNeedsWords reports whether prompt is refused for tool because it is a
// single word that the tool could read as a subcommand. The controller refuses
// it before sending and the connector refuses it again before starting.
func PromptNeedsWords(tool, prompt string) bool {
	return positionalPromptTools[tool] && prompt != "" && !strings.ContainsAny(prompt, " \n")
}
