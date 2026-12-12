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
	State      string             `json:"state"`
	ReportedAt int64              `json:"reportedAt,omitempty"`
	Skills     []SharedSkillMatch `json:"skills"`
}

type SharedSkillMatch struct {
	Name  string `json:"name"`
	State string `json:"state"`
}

// CompareSharedSkillFilesFor reads only the shared home scope for this exact
// enrolment. Project and other agent folders cannot prove the shared copy
// exists. An absent, duplicate or superseded inventory cannot prove absence.
func (s *Store) CompareSharedSkillFilesFor(uid int64, agent string, at time.Time) (SharedSkillComparison, error) {
	out := SharedSkillComparison{State: "not_reported", Skills: []SharedSkillMatch{}}
	var raw string
	var observedRevision, inventoryRevision int64
	var paused, observedComplete, inventoryComplete bool
	err := s.read.QueryRow(`
		SELECT a.paused, COALESCE(o.inventory_revision,0), COALESCE(sc.inventory_revision,0),
			COALESCE(o.complete,0), COALESCE(sc.complete,0), COALESCE(o.received_at,0), COALESCE(o.skills,'[]')
		FROM sync_agents a
		LEFT JOIN content_observation_scopes o ON o.agent_id=a.id AND o.user_id=a.user_id AND o.agent='agents' AND o.project=''
		LEFT JOIN environment_scans sc ON sc.env_id=(
			SELECT CASE WHEN COUNT(*)=1 THEN MIN(e.id) END FROM environments e
			WHERE e.user_id=a.user_id AND e.host=a.host COLLATE NOCASE AND e.agent='agents' AND e.project=''
		)
		WHERE a.user_id=? AND a.id=?`, uid, agent).Scan(&paused, &observedRevision, &inventoryRevision,
		&observedComplete, &inventoryComplete, &out.ReportedAt, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return out, ErrRemoteNotFound
	}
	if err != nil {
		return out, err
	}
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
			return out, err
		}
		desired, err := s.DesiredSkillsFor(uid, at)
		if err != nil {
			return out, err
		}
		out.State, out.Skills = "compared", compareSharedSkills(desired.Active, observed)
	}
	return out, nil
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
