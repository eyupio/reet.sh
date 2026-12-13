package store

import (
	"strings"
	"time"
	"unicode"
)

const sharedSkillFolder = "~/.agents/skills"

// FirstSkillSyncPreview is a projection from the same snapshot as the
// comparison. It is not a grant or a payload the connector can apply.
type FirstSkillSyncPreview struct {
	Machine string                `json:"machine"`
	Folder  string                `json:"folder"`
	Access  string                `json:"access"`
	Entries []FirstSkillSyncEntry `json:"entries"`
}

type FirstSkillSyncEntry struct {
	Name         string `json:"name"`
	Action       string `json:"action"`
	Path         string `json:"path,omitempty"`
	Revision     string `json:"revision,omitempty"`
	FromRevision string `json:"fromRevision,omitempty"`
	fromDigest   string
}

func skillPreviewAccess(at time.Time, lastSeen int64, paused bool, protocol int, hasReport bool, blocked string) string {
	switch {
	case paused:
		return "paused"
	case lastSeen == 0 || at.Sub(time.UnixMilli(lastSeen)) > skillOfflineAfter:
		return "offline"
	case protocol < CurrentSkillsProtocol:
		return SkillsNeedUpdate
	case protocol > CurrentSkillsProtocol:
		return SkillsNeedNewerController
	case !hasReport:
		return "unknown"
	case blocked == "allow-apply":
		return "scan-only"
	case blocked == "locked", blocked == "other-enrolment":
		return blocked
	case blocked == "":
		return "legacy"
	default:
		return "unknown"
	}
}

// This preview considers adding a missing, exact saved revision to the shared
// folder only. It never carries legacy removal instructions into the plan.
// "candidate" means it wasn't in the skill inventory, not that its path is
// free: ordinary files, incomplete skill folders and links need a live check.
func firstSkillSyncEntries(skills []SharedSkillMatch, desired []DesiredSkill, access string) []FirstSkillSyncEntry {
	wanted := make(map[string]DesiredSkill, len(desired))
	for _, skill := range desired {
		wanted[skill.Name] = skill
	}
	out := make([]FirstSkillSyncEntry, 0, len(skills))
	for _, skill := range skills {
		e := FirstSkillSyncEntry{Name: skill.Name, Action: "review"}
		if skill.State != "unknown" && ValidLibrarySkillName(skill.Name) &&
			!strings.ContainsFunc(skill.Name, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) {
			e.Path = sharedSkillFolder + "/" + skill.Name
			if skill.State == "local" {
				e.Action = "leave"
			} else if w := wanted[skill.Name]; PrivateSkillIDValid(w.Item) && PrivateSkillIDValid(w.Bundle) && PrivateSkillIDValid(w.Revision) {
				e.Revision = w.Revision
				switch skill.State {
				case "match":
					e.Action = "match"
				case "missing":
					if access == "scan-only" || access == "legacy" || access == "inventory-only" {
						e.Action = "candidate"
					}
				}
			}
		}
		out = append(out, e)
	}
	return out
}
