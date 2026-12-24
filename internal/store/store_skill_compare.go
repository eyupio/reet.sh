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
	Library    LibraryFollow         `json:"library"`
}

// LibraryFollow is what following the library would change on one machine, from its last whole report.
type LibraryFollow struct {
	State      string                 `json:"state"` // compared | not_reported | incomplete | too_many | stale | paused
	ReportedAt int64                  `json:"reportedAt,omitempty"`
	Add        []string               `json:"add"`
	Replace    []string               `json:"replace"`
	Remove     []LibraryFollowRemoval `json:"remove"`
	Leave      int                    `json:"leave"`
}

type LibraryFollowRemoval struct {
	Name   string `json:"name"`
	Reason string `json:"reason"` // archived | deleted, as DesiredRemoval says it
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
// enrolment, except for Library. Project and other agent folders cannot prove
// the shared copy exists. An absent, duplicate or superseded inventory cannot
// prove absence.
func (s *Store) CompareSharedSkillFilesFor(uid int64, agent string, at time.Time) (SharedSkillComparison, error) {
	var out SharedSkillComparison
	err := s.withReadTx(func(tx *sql.Tx) error {
		if err := compareSharedSkillFiles(tx, uid, agent, at, &out); err != nil {
			return err
		}
		var err error
		out.Library, err = libraryFollow(tx, uid, agent, at, out.State == "paused")
		return err
	})
	return out, err
}

// libraryFollow says what the connector's pass would do on a machine that
// followed the library, as far as its last report can tell. A folder the
// report leaves out is empty, unless a scan has found it since. A file, or a
// folder without a SKILL.md, is never in a scan, but the pass moves one under
// an Active or removed skill's name to the backups too.
func libraryFollow(tx *sql.Tx, uid int64, agent string, at time.Time, paused bool) (LibraryFollow, error) {
	out := LibraryFollow{State: "not_reported", Add: []string{}, Replace: []string{}, Remove: []LibraryFollowRemoval{}}
	rows, err := tx.Query(`SELECT o.agent,o.project,o.received_at,o.skills,o.complete,COALESCE(sc.complete,0),sc.inventory_revision IS NOT o.inventory_revision
		FROM content_observation_scopes o JOIN sync_agents a ON a.id=o.agent_id AND a.user_id=o.user_id
		LEFT JOIN environments e ON e.user_id=a.user_id AND e.host=a.host COLLATE NOCASE AND e.agent=o.agent AND e.project=o.project
		LEFT JOIN environment_scans sc ON sc.env_id=e.id
		WHERE o.user_id=? AND o.agent_id=?`, uid, agent)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	folders := map[string]map[string][]contentobs.Skill{} // by folder, then folded name
	superseded, unscanned, unnamed, partial, total := false, false, false, false, 0
	for rows.Next() { // every row is from the last report, so any one says when it came
		var folder, project, raw string
		var complete, scanned, changed bool
		if err := rows.Scan(&folder, &project, &out.ReportedAt, &raw, &complete, &scanned, &changed); err != nil {
			return out, err
		}
		var skills []contentobs.Skill
		if err := json.Unmarshal([]byte(raw), &skills); err != nil {
			return out, err
		}
		total += len(skills)
		if project != "" || !slices.ContainsFunc(managedSkillFolders, func(m struct{ folder, agent string }) bool { return m.agent == folder }) {
			continue
		}
		folders[folder] = map[string][]contentobs.Skill{}
		unread := false
		for _, skill := range skills {
			key := skillNameFold(skill.Name)
			folders[folder][key] = append(folders[folder][key], skill)
			unread = unread || !skill.Complete
		}
		superseded = superseded || changed
		unscanned = unscanned || !scanned
		// An unreadable skill keeps its folder from being complete, but is named.
		unnamed = unnamed || !complete && !unread
		partial = partial || !complete
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	for _, m := range managedSkillFolders { // one made since the report is not in it
		if _, there := folders[m.agent]; there || superseded {
			continue
		}
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM sync_agents a JOIN environments e ON e.user_id=a.user_id AND e.host=a.host COLLATE NOCASE
			JOIN environment_scans sc ON sc.env_id=e.id
			WHERE a.user_id=? AND a.id=? AND e.agent=? AND e.project='' AND sc.scanned_at>?)`, uid, agent, m.agent, out.ReportedAt).Scan(&superseded); err != nil {
			return out, err
		}
	}
	switch {
	case paused:
		out.State = "paused"
	case superseded || at.UnixMilli()-out.ReportedAt > contentobs.FreshMillis:
		// The connector sends no report while a scan of any folder ends in an error, such as a broken link.
		// reet's own rows are no folder, and never complete.
		var failing bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM sync_agents a JOIN environments e ON e.user_id=a.user_id AND e.host=a.host COLLATE NOCASE
			JOIN environment_scans sc ON sc.env_id=e.id
			WHERE a.user_id=? AND a.id=? AND e.agent NOT IN ('reet','reet-server') AND sc.complete=0 AND sc.scanned_at>=?)`, uid, agent, out.ReportedAt).Scan(&failing); err != nil {
			return out, err
		}
		if failing {
			out.State = "incomplete"
		} else if !superseded && out.ReportedAt > 0 {
			out.State = "stale"
		}
		if superseded {
			out.ReportedAt = 0
		}
	case !unscanned && partial && total == contentobs.MaxSkills:
		// The connector's report stops there, so it may leave out some of a folder's skills.
		out.State = "too_many"
	case unscanned || unnamed:
		out.State = "incomplete"
	default:
		out.State = "compared"
	}
	if out.State != "compared" {
		return out, nil
	}
	desired, err := desiredSkills(tx, uid, at)
	if err != nil {
		return out, err
	}
	lists := libraryFollowLists(desired, folders)
	lists.State, lists.ReportedAt = out.State, out.ReportedAt
	return lists, nil
}

// libraryFollowLists compares the skills in a machine's followed folders, by
// agent and folded name, with the desired state, by the rules of activeSkill
// and the removals in internal/scan/reconcile.go.
func libraryFollowLists(desired DesiredState, folders map[string]map[string][]contentobs.Skill) LibraryFollow {
	out := LibraryFollow{Add: []string{}, Replace: []string{}, Remove: []LibraryFollowRemoval{}}
	// Claude Code keeps the name synced for itself, so the pass never touches it there.
	reserved := func(folder, key string) bool { return folder == "claude" && key == "synced" }
	known := map[string]bool{}
	for _, want := range desired.Active {
		key := skillNameFold(want.Name)
		if known[key] {
			continue
		}
		known[key] = true
		if !validSharedSkillDigest(want.Digest) {
			continue // the pass refuses it
		}
		add, replace := false, false
		for _, m := range managedSkillFolders {
			if reserved(m.agent, key) {
				continue
			}
			held, there := folders[m.agent]
			switch copies := held[key]; {
			case len(copies) == 0:
				// The pass makes the shared folder, and Claude Code's and OpenCode's where that agent is, but never
				// Cursor's: an empty one may not exist.
				add = add || m.agent == "agents" || there && (m.agent != "cursor" || len(held) > 0)
			case len(copies) > 1 || !comparableObservation(copies[0]) || copies[0].Digest != want.Digest:
				// The pass leaves an unreadable copy alone if it can read it and it matches. The report can't tell.
				replace = true
			}
		}
		if replace {
			out.Replace = append(out.Replace, want.Name)
		} else if add {
			out.Add = append(out.Add, want.Name)
		}
	}
	for _, gone := range desired.Remove {
		key := skillNameFold(gone.Name)
		if known[key] {
			continue
		}
		known[key] = true
		for folder, held := range folders {
			if !reserved(folder, key) && len(held[key]) > 0 {
				out.Remove = append(out.Remove, LibraryFollowRemoval(gone))
				break
			}
		}
	}
	for _, held := range folders {
		for key := range held {
			if !known[key] {
				known[key] = true
				out.Leave++
			}
		}
	}
	return out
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
