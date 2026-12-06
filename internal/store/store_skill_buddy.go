package store

import (
	"database/sql"
	"errors"
	"sort"
	"strconv"
	"strings"

	"github.com/eyupio/reet.sh/internal/skillbuddy"
)

func (s *Store) CompareSetting(key, expected, next string) error {
	return s.withTx(func(tx *sql.Tx) error {
		var current string
		err := tx.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&current)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if current != expected {
			return errors.New("setting changed")
		}
		_, err = tx.Exec(`INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, next)
		return err
	})
}

type SkillBuddyRecord struct {
	Scope     string           `json:"scope"`
	SessionID string           `json:"sessionId"`
	Stage     string           `json:"stage"`
	Skill     skillbuddy.Skill `json:"skill"`
	At        int64            `json:"at"`
}

func (s *Store) migrateSkillBuddy() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS skill_buddy_choices(
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	scope TEXT NOT NULL,skill_id TEXT NOT NULL,name TEXT NOT NULL,source TEXT NOT NULL,
	revision TEXT NOT NULL,reason TEXT NOT NULL,stage TEXT NOT NULL,session_id TEXT NOT NULL DEFAULT '',
	instructions TEXT NOT NULL DEFAULT '',attribution TEXT NOT NULL DEFAULT '',state TEXT NOT NULL DEFAULT 'suggested',at INTEGER NOT NULL,
	PRIMARY KEY(user_id,scope,skill_id));
	CREATE INDEX IF NOT EXISTS skill_buddy_recent ON skill_buddy_choices(user_id,at)`)
	if err != nil {
		return err
	}
	has, err := hasColumn(s.db, "skill_buddy_choices", "attribution")
	if err != nil {
		return err
	}
	if !has {
		_, err = s.db.Exec(`ALTER TABLE skill_buddy_choices ADD COLUMN attribution TEXT NOT NULL DEFAULT ''`)
	}
	return err
}

// RecordSkillBuddyFor keeps one receipt per skill and work scope, not one per page refresh.
// Suggestions never replace a person's decision or its pinned instructions.
func (s *Store) RecordSkillBuddyFor(uid int64, scope, session, stage string, sk skillbuddy.Skill) error {
	if err := s.recordSkillBuddy(uid, scope, session, stage, sk); err != nil {
		return err
	}
	return s.purgeSkillBuddy(uid)
}

// RecordSkillBuddySuggestionsFor records sks as suggested for a scope. The
// chat composer asks after every pause in typing, so a receipt already held
// is not written again, and the purge runs once for the lot.
func (s *Store) RecordSkillBuddySuggestionsFor(uid int64, scope, session, stage string, sks []skillbuddy.Skill) error {
	for _, sk := range sks {
		sk.State = "suggested"
		if err := s.recordSkillBuddy(uid, scope, session, stage, sk); err != nil {
			return err
		}
	}
	if len(sks) == 0 {
		return nil
	}
	return s.purgeSkillBuddy(uid)
}

func (s *Store) recordSkillBuddy(uid int64, scope, session, stage string, sk skillbuddy.Skill) error {
	if len(scope) > 200 || scope == "" || len(sk.ID) > 300 || sk.ID == "" || len(sk.Instructions) > 12000 {
		return errors.New("invalid skill receipt")
	}
	switch sk.State {
	case "suggested", "selected", "drafted", "dismissed":
	default:
		return errors.New("invalid skill receipt state")
	}
	if sk.State == "suggested" || sk.State == "dismissed" {
		sk.Instructions = ""
	}
	_, err := s.db.Exec(`INSERT INTO skill_buddy_choices(user_id,scope,skill_id,name,source,revision,reason,stage,session_id,instructions,attribution,state,at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)
	ON CONFLICT(user_id,scope,skill_id) DO UPDATE SET
	name=CASE WHEN excluded.state='suggested' THEN name ELSE excluded.name END,
	revision=CASE WHEN excluded.state='suggested' THEN revision ELSE excluded.revision END,
	instructions=CASE WHEN excluded.state='suggested' THEN instructions ELSE excluded.instructions END,
	attribution=CASE WHEN excluded.state='suggested' THEN attribution ELSE excluded.attribution END,
	state=CASE WHEN excluded.state='suggested' THEN state ELSE excluded.state END,
	at=CASE WHEN excluded.state='suggested' THEN at ELSE excluded.at END
	WHERE excluded.state<>'suggested'`, uid, scope, sk.ID, sk.Name, sk.Source, sk.Revision, sk.Reason, stage, session, sk.Instructions, sk.Attribution, sk.State, now())
	return err
}

func (s *Store) purgeSkillBuddy(uid int64) error {
	_, err := s.db.Exec(`DELETE FROM skill_buddy_choices WHERE user_id=? AND at<?`, uid, now()-90*24*60*60*1000)
	return err
}

func (s *Store) SkillBuddyRecordsFor(uid int64, scope string) ([]SkillBuddyRecord, error) {
	query := `SELECT scope,session_id,stage,skill_id,name,source,revision,reason,instructions,attribution,state,at FROM skill_buddy_choices WHERE user_id=?`
	args := []any{uid}
	if scope != "" {
		query += ` AND scope=?`
		args = append(args, scope)
	}
	query += ` ORDER BY at DESC,skill_id LIMIT 500`
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SkillBuddyRecord{}
	for rows.Next() {
		var r SkillBuddyRecord
		if err = rows.Scan(&r.Scope, &r.SessionID, &r.Stage, &r.Skill.ID, &r.Skill.Name, &r.Skill.Source, &r.Skill.Revision, &r.Skill.Reason, &r.Skill.Instructions, &r.Skill.Attribution, &r.Skill.State, &r.At); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SkillBuddyProjectSkillsFor lists the ids of the skills used in other sessions
// of the folder project projectID, those a person drafted, selected or had
// prepared, newest use first, once each and ten at most. A suggestion or a
// dismissal is not a use, and exceptSession's own receipts are left out.
func (s *Store) SkillBuddyProjectSkillsFor(uid int64, projectID, exceptSession string) ([]string, error) {
	if projectID == "" {
		return []string{}, nil
	}
	rows, err := s.db.Query(`SELECT c.skill_id FROM skill_buddy_choices c
	JOIN terminal_sessions t ON t.id=c.session_id AND t.user_id=c.user_id
	WHERE c.user_id=? AND t.project_id=? AND t.id<>? AND c.state IN ('drafted','selected','prepared')
	GROUP BY c.skill_id ORDER BY MAX(c.at) DESC,c.skill_id LIMIT 10`, uid, projectID, exceptSession)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// SkillBuddyPreparedFor links selected stage guidance to the session whose opening
// prompt contained it. A restarted stage points to its replacement session.
// Prepared does not mean the agent followed the instructions.
func (s *Store) SkillBuddyPreparedFor(uid int64, scope, session string) error {
	_, err := s.db.Exec(`UPDATE skill_buddy_choices SET session_id=?,state='prepared',at=? WHERE user_id=? AND scope=? AND state IN ('selected','prepared','sent')`, session, now(), uid, scope)
	return err
}

// SkillBuddySentFor marks the receipt of a skill a stage holds as sent to the
// session that was running when it was chosen: the stage keeps it for its next
// start, and the running session was told it. Sent is not prepared: only an
// opening prompt makes it that, and the next start does. It changes nothing for
// a skill with no receipt or one that was taken off.
func (s *Store) SkillBuddySentFor(uid int64, scope, skill, session string) error {
	_, err := s.db.Exec(`UPDATE skill_buddy_choices SET session_id=?,state='sent',at=? WHERE user_id=? AND scope=? AND skill_id=? AND state IN ('selected','prepared','sent')`, session, now(), uid, scope, skill)
	return err
}

// UpdateGafferOutcomeStagesFor is UpdateGafferOutcomeFor for a change to a
// pipeline's stage list: it shifts the skill receipts keyed by stage index in
// the same transaction, so a receipt stays with its stage. change returns the
// index the list was changed at and how many places the stages after it moved.
func (s *Store) UpdateGafferOutcomeStagesFor(uid int64, id string, revision int64, prefix string, change func(*GafferOutcome) (from, delta int, ok bool)) (GafferOutcome, error) {
	return s.updateGafferOutcomeFor(uid, id, revision, func(tx *sql.Tx, o *GafferOutcome) (bool, error) {
		from, delta, ok := change(o)
		if !ok {
			return false, nil
		}
		if err := shiftSkillBuddyScopes(tx, uid, prefix, from, delta); err != nil {
			return false, err
		}
		return true, nil
	})
}

// shiftSkillBuddyScopes moves the receipts under prefix from index from by
// delta. An insertion moves the stages at and after from up; a removal drops
// the removed stage's receipts and moves the ones after it down.
func shiftSkillBuddyScopes(tx *sql.Tx, uid int64, prefix string, from, delta int) error {
	if delta == 0 || from < 0 {
		return nil
	}
	if delta < 0 {
		if _, err := tx.Exec(`DELETE FROM skill_buddy_choices WHERE user_id=? AND scope=?`, uid, prefix+strconv.Itoa(from)); err != nil {
			return err
		}
	}
	rows, err := tx.Query(`SELECT scope,skill_id FROM skill_buddy_choices WHERE user_id=?`, uid)
	if err != nil {
		return err
	}
	type receipt struct {
		scope, skill string
		index        int
	}
	var moves []receipt
	for rows.Next() {
		var r receipt
		if err = rows.Scan(&r.scope, &r.skill); err != nil {
			rows.Close()
			return err
		}
		if !strings.HasPrefix(r.scope, prefix) {
			continue
		}
		index, e := strconv.Atoi(strings.TrimPrefix(r.scope, prefix))
		if e != nil {
			continue
		}
		if delta > 0 && index >= from || delta < 0 && index > from {
			r.index = index
			moves = append(moves, r)
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	// Move outwards from the changed index so a shifted receipt never lands on
	// one that has not moved yet.
	sort.Slice(moves, func(i, j int) bool {
		if delta > 0 {
			return moves[i].index > moves[j].index
		}
		return moves[i].index < moves[j].index
	})
	for _, m := range moves {
		if _, err = tx.Exec(`UPDATE OR REPLACE skill_buddy_choices SET scope=? WHERE user_id=? AND scope=? AND skill_id=?`, prefix+strconv.Itoa(m.index+delta), uid, m.scope, m.skill); err != nil {
			return err
		}
	}
	return nil
}
