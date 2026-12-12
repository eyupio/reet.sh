package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode"
)

const MaxCoreSkills = 50

var ErrCoreSkillsChanged = errors.New("Core changed since you opened it")
var ErrCoreSkillSelection = errors.New("choose distinct skills with saved revisions")

type CoreSkillMember struct {
	Item     string `json:"item"`
	Revision string `json:"revision"`
	Name     string `json:"name,omitempty"`
}

type CoreSkillOption struct {
	Item      string              `json:"item"`
	Name      string              `json:"name"`
	Head      string              `json:"head"`
	Revisions []CoreSkillRevision `json:"revisions"`
}

type CoreSkillRevision struct {
	ID      string `json:"id"`
	SavedAt int64  `json:"savedAt"`
}

type CoreSkillSet struct {
	Version int64             `json:"version"`
	Members []CoreSkillMember `json:"members"`
	Options []CoreSkillOption `json:"options"`
}

func (s *Store) migrateCoreSkills() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS skill_core_sets (
		user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
		version INTEGER NOT NULL,
		members TEXT NOT NULL
	)`)
	return err
}

func readCoreSkills(tx *sql.Tx, uid int64) (out CoreSkillSet, err error) {
	out.Members, out.Options = []CoreSkillMember{}, []CoreSkillOption{}
	var raw string
	err = tx.QueryRow(`SELECT version,members FROM skill_core_sets WHERE user_id=?`, uid).Scan(&out.Version, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(raw), &out.Members)
	}
	return
}

func validCoreSkillName(name string) bool {
	return ValidLibrarySkillName(name) && !strings.ContainsFunc(name, func(r rune) bool {
		return unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
	})
}

func (s *Store) CoreSkillsFor(uid int64) (out CoreSkillSet, err error) {
	err = s.withReadTx(func(tx *sql.Tx) error {
		out, err = readCoreSkills(tx, uid)
		if err != nil {
			return err
		}
		rows, err := tx.Query(`SELECT i.id,i.name,i.revision_id,r.id,r.created_at
			FROM library_items i JOIN private_skill_revisions r ON r.user_id=i.user_id AND r.bundle_id=i.bundle_id
			WHERE i.user_id=? AND i.item_type=? AND i.deleted_at=0 AND i.revision_id<>'' AND `+claimedLibraryContent+`
			ORDER BY i.name COLLATE NOCASE,i.id,r.created_at DESC,r.rowid DESC`, uid, LibrarySkill)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var item, name, head string
			var r CoreSkillRevision
			if err := rows.Scan(&item, &name, &head, &r.ID, &r.SavedAt); err != nil {
				return err
			}
			if !validCoreSkillName(name) {
				continue
			}
			n := len(out.Options)
			if n == 0 || out.Options[n-1].Item != item {
				out.Options = append(out.Options, CoreSkillOption{Item: item, Name: name, Head: head})
			}
			last := &out.Options[len(out.Options)-1]
			last.Revisions = append(last.Revisions, r)
		}
		return rows.Err()
	})
	return
}

func coreSkillSource(tx *sql.Tx, uid int64, m CoreSkillMember) (d DesiredSkill, err error) {
	d.Item, d.Revision = m.Item, m.Revision
	err = tx.QueryRow(`SELECT i.name,i.bundle_id,r.manifest_digest
		FROM library_items i JOIN private_skill_revisions r ON r.user_id=i.user_id AND r.bundle_id=i.bundle_id
		WHERE i.user_id=? AND i.id=? AND r.id=? AND i.item_type=? AND i.deleted_at=0 AND i.revision_id<>'' AND `+claimedLibraryContent,
		uid, m.Item, m.Revision, LibrarySkill).Scan(&d.Name, &d.Bundle, &d.Digest)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (!validCoreSkillName(d.Name) || !validSharedSkillDigest(d.Digest)) {
		return DesiredSkill{}, ErrCoreSkillSelection
	}
	return
}

func (s *Store) SetCoreSkillsFor(uid, expected int64, members []CoreSkillMember) error {
	if expected < 0 || len(members) > MaxCoreSkills {
		return ErrCoreSkillSelection
	}
	return s.withTx(func(tx *sql.Tx) error {
		if err := privateSkillOwner(tx, uid); err != nil {
			return err
		}
		current, err := readCoreSkills(tx, uid)
		if err != nil {
			return err
		}
		if current.Version != expected {
			return ErrCoreSkillsChanged
		}
		clean := make([]CoreSkillMember, 0, len(members))
		names := map[string]bool{}
		for _, member := range members {
			if !PrivateSkillIDValid(member.Item) || !PrivateSkillIDValid(member.Revision) {
				return ErrCoreSkillSelection
			}
			d, err := coreSkillSource(tx, uid, member)
			if err != nil {
				return err
			}
			key := skillNameFold(d.Name)
			if names[key] {
				return ErrCoreSkillSelection
			}
			names[key] = true
			clean = append(clean, CoreSkillMember{Item: d.Item, Revision: d.Revision, Name: d.Name})
		}
		slices.SortFunc(clean, func(a, b CoreSkillMember) int { return strings.Compare(skillNameFold(a.Name), skillNameFold(b.Name)) })
		if slices.Equal(clean, current.Members) {
			return nil
		}
		raw, err := json.Marshal(clean)
		if err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT INTO skill_core_sets(user_id,version,members) VALUES(?,?,?)
			ON CONFLICT(user_id) DO UPDATE SET version=excluded.version,members=excluded.members`, uid, expected+1, string(raw))
		return err
	})
}

// A deleted or renamed source must not disappear from the preview or turn
// into an add: retain its saved name and pin, but don't use its digest.
func coreSkillDesired(tx *sql.Tx, uid int64, core CoreSkillSet) ([]DesiredSkill, error) {
	desired := make([]DesiredSkill, 0, len(core.Members))
	for _, m := range core.Members {
		d, err := coreSkillSource(tx, uid, m)
		if err != nil && !errors.Is(err, ErrCoreSkillSelection) {
			return nil, err
		}
		if err != nil || d.Name != m.Name {
			d = DesiredSkill{Name: m.Name, Item: m.Item, Revision: m.Revision}
		}
		desired = append(desired, d)
	}
	return desired, nil
}
