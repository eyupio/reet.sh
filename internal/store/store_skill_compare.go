package store

import (
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/contentobs"
	"github.com/eyupio/reet.sh/internal/skillbundle"
)

type SharedSkillComparison struct {
	State      string                `json:"state"`
	ReportedAt int64                 `json:"reportedAt,omitempty"`
	Skills     []SharedSkillMatch    `json:"skills"`
	Preview    FirstSkillSyncPreview `json:"preview"`
	Core       CoreSkillPreview      `json:"core"`
}

type CoreSkillPreview struct {
	Access  string                `json:"access"`
	Version int64                 `json:"version"`
	Count   int                   `json:"count"`
	Entries []FirstSkillSyncEntry `json:"entries"`
}

type SharedSkillMatch struct {
	Name  string `json:"name"`
	State string `json:"state"`
}

// CompareSharedSkillFilesFor reads only the shared home scope for this exact
// enrolment. Project and other agent folders cannot prove the shared copy
// exists. An absent, duplicate or superseded inventory cannot prove absence.
func (s *Store) CompareSharedSkillFilesFor(uid int64, agent string, at time.Time) (SharedSkillComparison, error) {
	var out SharedSkillComparison
	err := s.withReadTx(func(tx *sql.Tx) error {
		return compareSharedSkillFiles(tx, uid, agent, at, &out)
	})
	return out, err
}

func compareSharedSkillFiles(tx *sql.Tx, uid int64, agent string, at time.Time, out *SharedSkillComparison) error {
	*out = SharedSkillComparison{State: "not_reported", Skills: []SharedSkillMatch{}}
	out.Preview = FirstSkillSyncPreview{Folder: sharedSkillFolder, Entries: []FirstSkillSyncEntry{}}
	var raw, blocked string
	var mode SkillPolicy
	var locked bool
	var observedRevision, inventoryRevision, lastSeen int64
	var protocol int
	var paused, observedComplete, inventoryComplete, hasReport bool
	err := tx.QueryRow(`
	SELECT a.host, a.last_seen, a.skills_protocol, (r.agent_id IS NOT NULL), COALESCE(r.blocked,''),
		a.paused, a.skill_policy, COALESCE(json_extract(c.capabilities,'$.locked'),0), COALESCE(o.inventory_revision,0), COALESCE(sc.inventory_revision,0),
		COALESCE(o.complete,0), COALESCE(sc.complete,0), COALESCE(o.received_at,0), COALESCE(o.skills,'[]')
	FROM sync_agents a
	LEFT JOIN remote_agent_capabilities c ON c.agent_id=a.id AND c.user_id=a.user_id
	LEFT JOIN machine_skill_reports r ON r.user_id=a.user_id AND r.agent_id=a.id
	LEFT JOIN content_observation_scopes o ON o.agent_id=a.id AND o.user_id=a.user_id AND o.agent='agents' AND o.project=''
	LEFT JOIN environment_scans sc ON sc.env_id=(
		SELECT CASE WHEN COUNT(*)=1 THEN MIN(e.id) END FROM environments e
		WHERE e.user_id=a.user_id AND e.host=a.host COLLATE NOCASE AND e.agent='agents' AND e.project=''
	)
	WHERE a.user_id=? AND a.id=?`, uid, agent).Scan(&out.Preview.Machine, &lastSeen, &protocol, &hasReport, &blocked, &paused, &mode, &locked, &observedRevision, &inventoryRevision,
		&observedComplete, &inventoryComplete, &out.ReportedAt, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrRemoteNotFound
	}
	if err != nil {
		return err
	}
	out.Preview.Access = skillPreviewAccess(at, lastSeen, paused, protocol, hasReport, blocked)
	core, err := readCoreSkills(tx, uid)
	if err != nil {
		return err
	}
	access := out.Preview.Access
	if locked && access != "offline" && access != "paused" {
		access = "locked"
	} else if access == "unknown" && mode != SkillPolicyLegacy && !hasReport {
		// A non-legacy connector can send inventories without a sync receipt.
		access = "inventory-only"
	}
	out.Core = CoreSkillPreview{Access: access, Version: core.Version, Count: len(core.Members), Entries: []FirstSkillSyncEntry{}}
	switch {
	case paused:
		out.State = "paused"
	case out.ReportedAt == 0 || observedRevision == 0 || observedRevision != inventoryRevision:
		out.ReportedAt = 0
	case at.UnixMilli()-out.ReportedAt > contentobs.FreshMillis:
		out.State = "stale"
	case !observedComplete || !inventoryComplete:
		out.State = "incomplete"
	default:
		var observed []contentobs.Skill
		if err := json.Unmarshal([]byte(raw), &observed); err != nil {
			return err
		}
		desired, err := desiredSkills(tx, uid, at)
		if err != nil {
			return err
		}
		out.State, out.Skills = "compared", compareSharedSkills(desired.Active, observed)
		out.Preview.Entries = firstSkillSyncEntries(out.Skills, desired.Active, out.Preview.Access)
		if len(core.Members) > 0 {
			want, err := coreSkillDesired(tx, uid, core)
			if err != nil {
				return err
			}
			out.Core.Entries = firstSkillSyncEntries(compareSharedSkills(want, observed), want, access)
			// Even a conflicted or missing source keeps the exact chosen revision visible.
			revisions := make(map[string]string, len(core.Members))
			for _, member := range core.Members {
				revisions[member.Name] = member.Revision
			}
			for i := range out.Core.Entries {
				e := &out.Core.Entries[i]
				if rev := revisions[e.Name]; rev != "" {
					e.Revision = rev
				} else {
					e.Action = "leave"
				}
			}
			if mode == SkillPolicyCore && (access == "legacy" || access == "inventory-only") {
				if err := coreUpdateEntries(tx, uid, agent, want, observed, out.Core.Entries); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func coreUpdateEntries(tx *sql.Tx, uid int64, agent string, want []DesiredSkill, observed []contentobs.Skill, entries []FirstSkillSyncEntry) error {
	rows, err := tx.Query(`SELECT i.name,i.revision,r.bundle_id,r.manifest_digest
        FROM skill_core_installs i JOIN private_skill_revisions r ON r.user_id=i.user_id AND r.id=i.revision
        WHERE i.user_id=? AND i.agent_id=?`, uid, agent)
	if err != nil {
		return err
	}
	defer rows.Close()
	installed := map[string]DesiredSkill{}
	for rows.Next() {
		var d DesiredSkill
		if err := rows.Scan(&d.Name, &d.Revision, &d.Bundle, &d.Digest); err != nil {
			return err
		}
		installed[d.Name] = d
	}
	if err := rows.Err(); err != nil {
		return err
	}
	states := map[string]string{}
	previous := make([]DesiredSkill, 0, len(installed))
	for _, d := range installed {
		previous = append(previous, d)
	}
	for _, m := range compareSharedSkills(previous, observed) {
		states[m.Name] = m.State
	}
	byName := map[string]DesiredSkill{}
	for _, d := range want {
		byName[d.Name] = d
	}
	for i := range entries {
		e := &entries[i]
		d, old := byName[e.Name], installed[e.Name]
		if e.Action == "review" && e.Path != "" && d.Bundle != "" && d.Bundle == old.Bundle && states[e.Name] == "match" {
			e.Action, e.FromRevision, e.fromDigest = "update", old.Revision, old.Digest
		}
	}
	return nil
}

// The library's canonical identity finds candidates, not evidence of equality.
// Require one unambiguous exact folder name with a complete comparable digest.
func compareSharedSkills(desired []DesiredSkill, observed []contentobs.Skill) []SharedSkillMatch {
	type candidates struct {
		library []DesiredSkill
		machine []contentobs.Skill
	}
	byName := map[string]*candidates{}
	entry := func(name string) *candidates {
		key := skillNameFold(name)
		if byName[key] == nil {
			byName[key] = &candidates{}
		}
		return byName[key]
	}
	for _, skill := range desired {
		row := entry(skill.Name)
		row.library = append(row.library, skill)
	}
	for _, skill := range observed {
		row := entry(skill.Name)
		row.machine = append(row.machine, skill)
	}
	out := make([]SharedSkillMatch, 0, len(byName))
	for _, row := range byName {
		state, name := "unknown", ""
		if len(row.library) > 0 {
			name = row.library[0].Name
		} else {
			name = row.machine[0].Name
		}
		switch {
		case len(row.library) > 1 || len(row.machine) > 1:
			// Case or normalisation collisions are not safe to resolve here.
		case len(row.library) == 0 && comparableObservation(row.machine[0]):
			state = "local"
		case len(row.library) == 1 && len(row.machine) == 0 && validSharedSkillDigest(row.library[0].Digest):
			state = "missing"
		case len(row.library) == 1 && len(row.machine) == 1:
			want, got := row.library[0], row.machine[0]
			if want.Name == got.Name && validSharedSkillDigest(want.Digest) && comparableObservation(got) {
				state = "different"
				if want.Digest == got.Digest {
					state = "match"
				}
			}
		}
		out = append(out, SharedSkillMatch{Name: name, State: state})
	}
	slices.SortFunc(out, func(a, b SharedSkillMatch) int { return strings.Compare(skillNameFold(a.Name), skillNameFold(b.Name)) })
	return out
}

func comparableObservation(skill contentobs.Skill) bool {
	return skill.Complete && len(skill.Issues) == 0 && skill.Files > 0 &&
		skill.SchemaVersion == skillbundle.SchemaVersion && skill.Algorithm == skillbundle.Algorithm &&
		skill.ModeSemantics == skillbundle.ModeSemantics && validSharedSkillDigest(skill.Digest)
}

func validSharedSkillDigest(digest string) bool {
	if len(digest) != 64 || digest != strings.ToLower(digest) {
		return false
	}
	_, err := hex.DecodeString(digest)
	return err == nil
}
