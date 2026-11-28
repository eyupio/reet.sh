package store

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/eyupio/reet.sh/internal/skillbuddy"
)

// MaxSkillPins is the most pins one account can keep.
const MaxSkillPins = 100

var ErrSkillPreferencesStale = errors.New("the skill preferences changed since they were read")

func (s *Store) migrateSkillPreferences() error {
	return s.withTx(func(tx *sql.Tx) error {
		for _, stmt := range []string{
			`CREATE TABLE IF NOT EXISTS skill_preferences (
				user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
				skill_id TEXT NOT NULL,
				stage TEXT NOT NULL DEFAULT '',
				scenario TEXT NOT NULL DEFAULT '',
				design_type TEXT NOT NULL DEFAULT '',
				test_type TEXT NOT NULL DEFAULT '',
				PRIMARY KEY(user_id,skill_id,stage,scenario,design_type,test_type))`,
			`CREATE TABLE IF NOT EXISTS skill_preference_meta (
				user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
				version INTEGER NOT NULL DEFAULT 0)`,
		} {
			if _, err := tx.Exec(stmt); err != nil {
				return err
			}
		}
		return nil
	})
}

func ValidateSkillPreferences(in skillbuddy.SkillPreferences) error {
	if len(in.Pins) > MaxSkillPins {
		return fmt.Errorf("an account can keep at most %d skill pins", MaxSkillPins)
	}
	seen := map[skillbuddy.SkillPin]bool{}
	for _, pin := range in.Pins {
		if !skillbuddy.ValidPin(pin) {
			return errors.New("a skill pin names an unknown value or an invalid skill")
		}
		if seen[pin] {
			return errors.New("the same skill pin is listed twice")
		}
		seen[pin] = true
	}
	return nil
}

func (s *Store) SkillPreferencesFor(uid int64) (skillbuddy.SkillPreferences, error) {
	out := skillbuddy.SkillPreferences{Pins: []skillbuddy.SkillPin{}}
	if err := s.db.QueryRow(`SELECT COALESCE((SELECT version FROM skill_preference_meta WHERE user_id=?),0)`, uid).Scan(&out.Version); err != nil {
		return out, err
	}
	rows, err := s.db.Query(`SELECT skill_id,stage,scenario,design_type,test_type FROM skill_preferences WHERE user_id=? ORDER BY skill_id,stage,scenario,design_type,test_type`, uid)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var p skillbuddy.SkillPin
		if err := rows.Scan(&p.SkillID, &p.Stage, &p.Scenario, &p.DesignType, &p.TestType); err != nil {
			return out, err
		}
		out.Pins = append(out.Pins, p)
	}
	return out, rows.Err()
}

// SaveSkillPreferencesFor replaces the whole pin set when version is the one
// read. A stale version changes nothing. An unchanged set keeps its version.
func (s *Store) SaveSkillPreferencesFor(uid int64, in skillbuddy.SkillPreferences) (skillbuddy.SkillPreferences, error) {
	if err := ValidateSkillPreferences(in); err != nil {
		return skillbuddy.SkillPreferences{}, err
	}
	var out skillbuddy.SkillPreferences
	err := s.withTx(func(tx *sql.Tx) error {
		var current int64
		if err := tx.QueryRow(`SELECT COALESCE((SELECT version FROM skill_preference_meta WHERE user_id=?),0)`, uid).Scan(&current); err != nil {
			return err
		}
		if current != in.Version {
			return ErrSkillPreferencesStale
		}
		old, err := skillPreferencesTx(tx, uid)
		if err != nil {
			return err
		}
		if sameSkillPins(old.Pins, in.Pins) {
			out = old
			return nil
		}
		if _, err = tx.Exec(`DELETE FROM skill_preferences WHERE user_id=?`, uid); err != nil {
			return err
		}
		for _, pin := range in.Pins {
			if _, err = tx.Exec(`INSERT INTO skill_preferences(user_id,skill_id,stage,scenario,design_type,test_type) VALUES(?,?,?,?,?,?)`, uid, pin.SkillID, pin.Stage, pin.Scenario, pin.DesignType, pin.TestType); err != nil {
				return err
			}
		}
		if _, err = tx.Exec(`INSERT INTO skill_preference_meta(user_id,version) VALUES(?,1) ON CONFLICT(user_id) DO UPDATE SET version=version+1`, uid); err != nil {
			return err
		}
		out, err = skillPreferencesTx(tx, uid)
		return err
	})
	return out, err
}

func skillPreferencesTx(q dbQuerier, uid int64) (skillbuddy.SkillPreferences, error) {
	out := skillbuddy.SkillPreferences{Pins: []skillbuddy.SkillPin{}}
	if err := q.QueryRow(`SELECT COALESCE((SELECT version FROM skill_preference_meta WHERE user_id=?),0)`, uid).Scan(&out.Version); err != nil {
		return out, err
	}
	rows, err := q.Query(`SELECT skill_id,stage,scenario,design_type,test_type FROM skill_preferences WHERE user_id=? ORDER BY skill_id,stage,scenario,design_type,test_type`, uid)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var p skillbuddy.SkillPin
		if err := rows.Scan(&p.SkillID, &p.Stage, &p.Scenario, &p.DesignType, &p.TestType); err != nil {
			return out, err
		}
		out.Pins = append(out.Pins, p)
	}
	return out, rows.Err()
}

func sameSkillPins(a, b []skillbuddy.SkillPin) bool {
	if len(a) != len(b) {
		return false
	}
	want := make(map[skillbuddy.SkillPin]bool, len(a))
	for _, pin := range a {
		want[pin] = true
	}
	for _, pin := range b {
		if !want[pin] {
			return false
		}
	}
	return true
}
