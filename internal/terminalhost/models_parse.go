//go:build linux || darwin

package terminalhost

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// modelEfforts are the only levels reet can carry, lightest first. Agents also
// name others (none, minimal, persistent), which no picker may offer.
var modelEfforts = []string{"low", "medium", "high", "xhigh", "max", "ultra"}

// carriedEfforts is never nil: the agent has said what the model takes.
func carriedEfforts(levels []string) []string {
	out := []string{}
	for _, level := range modelEfforts {
		if slices.Contains(levels, level) {
			out = append(out, level)
		}
	}
	return out
}

// parseModels reads one agent's listing. ok is false when it is not what that
// agent prints. Provider is left to modelsAnswer.
func parseModels(tool string, out []byte, reason terminalproto.ModelsReason) (models []terminalproto.ModelEntry, ok bool) {
	if reason != "" {
		return nil, false
	}
	switch tool {
	case "claude":
		return parseClaudeModels(out)
	case "codex":
		return parseCodexModels(out)
	case "opencode":
		return parseOpenCodeModels(out)
	case "cline":
		return parseClineModels(out)
	case "antigravity":
		return parseAntigravityModels(out)
	case "copilot":
		return parseCopilotModels(out)
	}
	return nil, false
}

// modelsAnswer drops what the protocol cannot carry (an id it refuses, a name
// it would not show), removes repeats, caps the list and trims the reply.
func modelsAnswer(tool string, models []terminalproto.ModelEntry) terminalproto.ModelsResult {
	result := terminalproto.ModelsResult{Tool: tool}
	seen := map[string]bool{}
	for _, m := range models {
		provider, _, found := strings.Cut(m.ID, "/")
		if !found {
			provider = ""
		}
		if !terminalproto.ValidModel(m.ID) || seen[m.ID] || len(provider) > 64 {
			continue
		}
		if len(result.Models) == terminalproto.MaxModels {
			result.More = true
			break
		}
		seen[m.ID] = true
		m.Provider = provider
		m.Name = strings.TrimSpace(m.Name)
		if m.Name == m.ID || !utf8.ValidString(m.Name) || utf8.RuneCountInString(m.Name) > 128 || hasControl(m.Name) {
			m.Name = "" // the protocol's own rule for a name
		}
		result.Models = append(result.Models, m)
	}
	return result.Trim()
}

// printableLines splits plain output, refusing one with a control byte or cut
// inside a line.
func printableLines(out []byte) ([]string, bool) {
	if len(out) == 0 {
		return nil, true
	}
	control := func(r rune) bool { return r < 0x20 && r != '\n' && r != '\t' }
	if out[len(out)-1] != '\n' || bytes.ContainsFunc(out, control) {
		return nil, false
	}
	return strings.Split(strings.TrimSuffix(string(out), "\n"), "\n"), true
}

// parseClaudeModels reads the answer to the initialize request among the
// stream's other lines. The "default" row is left out: --bare does not know the
// account, so it can name a model the person would not get.
func parseClaudeModels(out []byte) ([]terminalproto.ModelEntry, bool) {
	for line := range bytes.Lines(out) {
		var reply struct {
			Type     string `json:"type"`
			Response struct {
				Subtype   string `json:"subtype"`
				RequestID string `json:"request_id"`
				Response  struct {
					Models []struct {
						Value       string   `json:"value"`
						Resolved    string   `json:"resolvedModel"`
						Name        string   `json:"displayName"`
						Description string   `json:"description"`
						Efforts     []string `json:"supportedEffortLevels"`
					} `json:"models"`
				} `json:"response"`
			} `json:"response"`
		}
		if json.Unmarshal(line, &reply) != nil || reply.Type != "control_response" || reply.Response.RequestID != "reet-models" {
			continue
		}
		if reply.Response.Subtype != "success" || reply.Response.Response.Models == nil {
			return nil, false
		}
		var models []terminalproto.ModelEntry
		for _, m := range reply.Response.Response.Models {
			if m.Value == "default" {
				continue
			}
			// An alias ("Opus") says which version it is at the start of its description ("Opus 5.6 · ...").
			name := m.Name
			if full, _, ok := strings.Cut(m.Description, " · "); ok && strings.HasPrefix(full, name+" ") {
				name = full
			} else if m.Resolved != "" && m.Resolved != m.Value && m.Resolved != name {
				name += " (" + m.Resolved + ")"
			}
			models = append(models, terminalproto.ModelEntry{ID: m.Value, Name: name, Efforts: carriedEfforts(m.Efforts)})
		}
		return models, true
	}
	return nil, false
}

// parseCodexModels keeps the models Codex shows in its own picker, in that order.
func parseCodexModels(out []byte) ([]terminalproto.ModelEntry, bool) {
	type model struct {
		Slug       string `json:"slug"`
		Name       string `json:"display_name"`
		Visibility string `json:"visibility"`
		Priority   int    `json:"priority"`
		Levels     []struct {
			Effort string `json:"effort"`
		} `json:"supported_reasoning_levels"`
	}
	var list struct {
		Models []model `json:"models"`
	}
	if json.Unmarshal(out, &list) != nil || list.Models == nil {
		return nil, false
	}
	slices.SortStableFunc(list.Models, func(a, b model) int { return a.Priority - b.Priority })
	var models []terminalproto.ModelEntry
	for _, m := range list.Models {
		if m.Visibility != "list" {
			continue
		}
		var levels []string
		for _, l := range m.Levels {
			levels = append(levels, l.Effort)
		}
		models = append(models, terminalproto.ModelEntry{ID: m.Slug, Name: m.Name, Efforts: carriedEfforts(levels)})
	}
	return models, true
}

// parseOpenCodeModels reads `models --verbose`, an id line and then that
// model's indented JSON, or the plain list of an older version, ids alone. A
// verbose list with an id short of its object was cut and is refused.
func parseOpenCodeModels(out []byte) ([]terminalproto.ModelEntry, bool) {
	lines, ok := printableLines(out)
	if !ok {
		return nil, false
	}
	var models []terminalproto.ModelEntry
	objects := 0
	for i := 0; i < len(lines); i++ {
		if lines[i] != "{" {
			if id := strings.TrimSpace(lines[i]); id != "" {
				models = append(models, terminalproto.ModelEntry{ID: id})
			}
			continue
		}
		end := slices.Index(lines[i:], "}")
		objects++
		if end < 0 || objects != len(models) {
			return nil, false
		}
		// The rest of the object can hold the person's own headers and options.
		var detail struct {
			Name     string                     `json:"name"`
			Variants map[string]json.RawMessage `json:"variants"`
		}
		if json.Unmarshal([]byte(strings.Join(lines[i:i+end+1], "\n")), &detail) != nil {
			return nil, false
		}
		m := &models[len(models)-1]
		m.Name = detail.Name
		if detail.Variants != nil {
			var levels []string
			for level := range detail.Variants {
				levels = append(levels, level)
			}
			m.Efforts = carriedEfforts(levels)
		}
		i += end
	}
	return models, objects == 0 || objects == len(models)
}

// parseClineModels reads clineModelScript's output. An id both billing sources
// offer becomes one entry with both. The catalogue names levels --thinking
// refuses (max), so only those the launch can pass are kept.
func parseClineModels(out []byte) ([]terminalproto.ModelEntry, bool) {
	var sources []struct {
		Provider string `json:"provider"`
		Models   []struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			Options []struct {
				Type   string   `json:"type"`
				Values []string `json:"values"` // a null value reads as ""
			} `json:"reasoningOptions"`
		} `json:"models"`
	}
	if json.Unmarshal(out, &sources) != nil || len(sources) == 0 {
		return nil, false
	}
	takes := terminalproto.ToolEfforts("cline")
	var models []terminalproto.ModelEntry
	at := map[string]int{}
	for _, source := range sources {
		for _, m := range source.Models {
			if i, seen := at[m.ID]; seen {
				if !slices.Contains(models[i].Sources, source.Provider) {
					models[i].Sources = append(models[i].Sources, source.Provider)
				}
				continue
			}
			var levels []string
			for _, option := range m.Options {
				if option.Type == "effort" {
					levels = option.Values
				}
			}
			levels = slices.DeleteFunc(levels, func(l string) bool { return !slices.Contains(takes, l) })
			at[m.ID] = len(models)
			models = append(models, terminalproto.ModelEntry{ID: m.ID, Name: m.Name, Efforts: carriedEfforts(levels), Sources: []string{source.Provider}})
		}
	}
	return models, true
}

// parseAntigravityModels reads one "id<TAB>Label" row per model and effort.
// The rows are joined by base id, because the CLI refuses an id that names one
// effort beside an --effort that names another.
func parseAntigravityModels(out []byte) ([]terminalproto.ModelEntry, bool) {
	lines, ok := printableLines(out)
	if !ok {
		return nil, false
	}
	var models []terminalproto.ModelEntry
	at := map[string]int{}
	for _, line := range lines {
		id, name, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		var level []string
		for _, e := range modelEfforts {
			base, inID := strings.CutSuffix(id, "-"+e)
			cut := len(name) - len(" ("+e+")")
			// Both must say so: a model's own name can end in -high.
			if inID && cut > 0 && strings.EqualFold(name[cut:], " ("+e+")") {
				id, name, level = base, name[:cut], []string{e}
				break
			}
		}
		i, seen := at[id]
		if !seen {
			i = len(models)
			at[id] = i
			models = append(models, terminalproto.ModelEntry{ID: id, Name: name})
		}
		models[i].Efforts = carriedEfforts(append(level, models[i].Efforts...))
	}
	return models, len(models) > 0 || len(lines) == 0
}

// parseCopilotModels reads the answer to models.list. "auto" is a model the CLI
// takes and does not list; one the account's policy switched off it does list.
func parseCopilotModels(out []byte) ([]terminalproto.ModelEntry, bool) {
	var reply struct {
		Result struct {
			Models []struct {
				ID      string   `json:"id"`
				Name    string   `json:"name"`
				Efforts []string `json:"supportedReasoningEfforts"`
				Policy  struct {
					State string `json:"state"`
				} `json:"policy"`
			} `json:"models"`
		} `json:"result"`
	}
	if json.Unmarshal(out, &reply) != nil || reply.Result.Models == nil {
		return nil, false
	}
	models := []terminalproto.ModelEntry{{ID: "auto", Name: "Auto", Efforts: []string{}}}
	for _, m := range reply.Result.Models {
		if m.Policy.State != "disabled" {
			models = append(models, terminalproto.ModelEntry{ID: m.ID, Name: m.Name, Efforts: carriedEfforts(m.Efforts)})
		}
	}
	return models, true
}
