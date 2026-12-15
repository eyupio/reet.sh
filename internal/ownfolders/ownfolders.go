// Package ownfolders names the skills folders other agents keep for
// themselves. Reconcile reads them and reports a copy of a library skill
// there; reet removes one only when the person asks.
package ownfolders

import "strings"

// Folder is an agent's own skills folder, as a report names it, and what a
// copy of a library skill there does to that agent (<name> is the skill's
// name).
type Folder struct{ Dir, Clash string }

// All are the own folders reet knows, with the agent each belongs to.
var All = []Folder{
	{".codex/skills", "Codex has its own copy in ~/.codex/skills, so it lists this skill twice and $<name> stops working. Remove that copy, or delete it yourself."},
	{".pi/agent/skills", "Pi has its own copy in ~/.pi/agent/skills and uses it instead of your library's. Remove that copy, or delete it yourself."},
	{".gemini/config/skills", "Antigravity has its own copy in ~/.gemini/config/skills and uses it instead of your library's. Remove that copy, or delete it yourself."},
	{".copilot/skills", "Copilot has its own copy in ~/.copilot/skills and may use it instead of your library's. Remove that copy, or delete it yourself."},
}

// Has says whether dir is one of the own folders, written either as a
// report writes it (~/.codex/skills) or as a path under home (.codex/skills).
func Has(dir string) bool {
	dir = strings.TrimPrefix(dir, "~/")
	for _, f := range All {
		if f.Dir == dir {
			return true
		}
	}
	return false
}

// ValidName says whether name is one plain path element a skill may be
// removed by: no separator, no "..", no leading dot.
func ValidName(name string) bool {
	return name != "" && name != "." && name != ".." && len(name) <= 255 &&
		!strings.ContainsAny(name, `/\`) && !strings.ContainsRune(name, 0) &&
		!strings.HasPrefix(name, ".")
}
