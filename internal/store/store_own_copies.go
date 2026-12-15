package store

import (
	"database/sql"
	"errors"
	"time"
)

// OwnCopyRemoval asks one machine to remove one skill's copy from one agent's
// own skills folder. Reet never does this on its own: the request is made
// only when the person presses Remove copy.
type OwnCopyRemoval struct {
	Folder string `json:"folder"`
	Name   string `json:"name"`
}

// ErrOwnCopyRemovalRefused says why a machine cannot be asked to remove a copy.
type ErrOwnCopyRemovalRefused string

func (e ErrOwnCopyRemovalRefused) Error() string { return string(e) }

func (s *Store) migrateOwnCopyRemovals() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS own_copy_removals(user_id INTEGER NOT NULL,agent_id TEXT NOT NULL REFERENCES sync_agents(id) ON DELETE CASCADE,folder TEXT NOT NULL,name TEXT NOT NULL COLLATE NOCASE,at INTEGER NOT NULL,PRIMARY KEY(user_id,agent_id,folder,name))`)
	return err
}

// RequestOwnCopyRemovalFor asks the machine agentID to remove the copy named
// name from folder on its next poll. folder and name are checked again on the
// machine before anything is removed.
func (s *Store) RequestOwnCopyRemovalFor(uid int64, agentID, folder, name string, now time.Time) error {
	at := now.UnixMilli()
	return s.withTx(func(tx *sql.Tx) error {
		var paused bool
		var protocol int
		var policy SkillPolicy
		var host, blocked string
		if err := tx.QueryRow(`SELECT a.host,a.paused,a.skills_protocol,a.skill_policy,COALESCE(r.blocked,'') FROM sync_agents a LEFT JOIN machine_skill_reports r ON r.agent_id=a.id WHERE a.id=? AND a.user_id=?`, agentID, uid).Scan(&host, &paused, &protocol, &policy, &blocked); errors.Is(err, sql.ErrNoRows) {
			return ErrNoSuchMachine
		} else if err != nil {
			return err
		}
		switch {
		case paused:
			return ErrOwnCopyRemovalRefused("Sync is paused on " + host + ". Turn it back on to remove this copy.")
		case skillBlockedValue(blocked):
			return ErrOwnCopyRemovalRefused("Sync is not changing skills on " + host + " right now, so this copy was not removed.")
		case policy != SkillPolicyLegacy:
			return ErrOwnCopyRemovalRefused("This machine does not receive automatic skill changes.")
		case protocol < CurrentSkillsProtocol:
			return ErrOwnCopyRemovalRefused("Update reet on " + host + " to remove this copy.")
		case protocol > CurrentSkillsProtocol:
			return ErrOwnCopyRemovalRefused(host + " runs a newer reet than this controller; update the controller to remove this copy.")
		}
		if _, err := tx.Exec(`INSERT INTO own_copy_removals(user_id,agent_id,folder,name,at) VALUES(?,?,?,?,?) ON CONFLICT(user_id,agent_id,folder,name) DO UPDATE SET at=excluded.at`, uid, agentID, folder, name, at); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO skill_activity(user_id,at,agent_id,name,action,detail) VALUES(?,?,?,?,?,?)`, uid, at, agentID, name, "removing copy", "asked to remove its copy from "+folder)
		return err
	})
}

// TakeOwnCopyRemovalsFor hands over, once, the copies the machine has been
// asked to remove, oldest request first.
func (s *Store) TakeOwnCopyRemovalsFor(uid int64, agentID string) ([]OwnCopyRemoval, error) {
	var out []OwnCopyRemoval
	err := s.withTx(func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT folder,name FROM own_copy_removals WHERE user_id=? AND agent_id=? ORDER BY at,rowid`, uid, agentID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var r OwnCopyRemoval
			if err = rows.Scan(&r.Folder, &r.Name); err != nil {
				break
			}
			out = append(out, r)
		}
		if err == nil {
			err = rows.Err()
		}
		rows.Close()
		if err != nil || len(out) == 0 {
			return err
		}
		_, err = tx.Exec(`DELETE FROM own_copy_removals WHERE user_id=? AND agent_id=?`, uid, agentID)
		return err
	})
	return out, err
}
