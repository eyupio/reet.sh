package store

import (
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/eyupio/reet.sh/internal/skillbackup"
)

// SkillRecoveryFor reads an exact saved copy, never a live machine or a URL.
// Only the current archived revision is available through this workflow.
func (s *Store) SkillRecoveryFor(uid int64, item, revision string) (skillbackup.Copy, error) {
	var copy skillbackup.Copy
	li, err := s.skillItemContent(uid, item)
	if err != nil {
		return copy, err
	}
	if li.Status != SkillArchived || li.BundleID == "" || li.RevisionID == "" {
		return copy, ErrPrivateSkillMissing
	}
	if li.RevisionID != revision {
		return copy, ErrPrivateSkillConflict
	}
	r, err := s.PrivateSkillRevisionFor(uid, li.BundleID, revision)
	if err != nil {
		return copy, err
	}
	machine, err := s.historyMachine(uid, r.Origin.Reference)
	if err != nil {
		return copy, err
	}
	var scope struct{ Agent string }
	_ = json.Unmarshal([]byte(r.Origin.Reference), &scope)
	copy = skillbackup.Copy{Version: 1, Name: li.Name, Revision: r.ID, SavedAt: r.CreatedAt,
		Machine: machine, Agent: scope.Agent, Digest: r.ManifestDigest, Files: r.Files}
	// Exclusions are not inferred from missing files. Older copies and copies
	// without a surviving import receipt leave this field unknown.
	if r.Origin.Kind == "import" {
		var excluded string
		err = s.db.QueryRow(`SELECT coalesce(json_extract(data,'$.excluded'),'null')
			FROM machine_import_requests WHERE user_id=? AND state='completed'
			AND json_extract(data,'$.receipt.bundle.id')=? AND json_extract(data,'$.receipt.revision.id')=? LIMIT 1`, uid, li.BundleID, r.ID).Scan(&excluded)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return skillbackup.Copy{}, err
		}
		if err == nil && json.Unmarshal([]byte(excluded), &copy.Excluded) != nil {
			return skillbackup.Copy{}, ErrPrivateSkillInvalid
		}
	}
	return copy, nil
}
