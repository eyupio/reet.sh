package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/eyupio/reet.sh/internal/skillbundle"
)

// OwnCopyRemoval asks one machine to remove one skill's copy from one agent's
// own skills folder. Reet never does this on its own: the request is made
// only when the person presses Remove copy or Remove anyway.
type OwnCopyRemoval struct {
	Folder string `json:"folder"`
	Name   string `json:"name"`
	Force  bool   `json:"force,omitempty"`
}

// OwnCopyReadRequest asks one machine to send the files of one skill's copy
// in an agent's own skills folder, so the person can compare it.
type OwnCopyReadRequest struct {
	Folder string `json:"folder"`
	Name   string `json:"name"`
}

// OwnCopyReadResult is the machine's answer to a read request. Error is a
// plain sentence when the copy could not be read; otherwise Files and Digest
// hold what Compare needs.
type OwnCopyReadResult struct {
	Folder string                    `json:"folder"`
	Name   string                    `json:"name"`
	Digest string                    `json:"digest,omitempty"`
	Files  []skillbundle.ContentFile `json:"files,omitempty"`
	Error  string                    `json:"error,omitempty"`
	At     int64                     `json:"at,omitempty"`
}

// ErrOwnCopyRemovalRefused says why a machine cannot be asked to act on a copy.
type ErrOwnCopyRemovalRefused string

func (e ErrOwnCopyRemovalRefused) Error() string { return string(e) }

func (s *Store) migrateOwnCopyRemovals() error {
	for _, stmt := range []string{
		`CREATE TABLE IF NOT EXISTS own_copy_removals(user_id INTEGER NOT NULL,agent_id TEXT NOT NULL REFERENCES sync_agents(id) ON DELETE CASCADE,folder TEXT NOT NULL,name TEXT NOT NULL COLLATE NOCASE,at INTEGER NOT NULL,PRIMARY KEY(user_id,agent_id,folder,name))`,
		`CREATE TABLE IF NOT EXISTS own_copy_force_removals(user_id INTEGER NOT NULL,agent_id TEXT NOT NULL REFERENCES sync_agents(id) ON DELETE CASCADE,folder TEXT NOT NULL,name TEXT NOT NULL COLLATE NOCASE,at INTEGER NOT NULL,PRIMARY KEY(user_id,agent_id,folder,name))`,
		`CREATE TABLE IF NOT EXISTS own_copy_read_requests(user_id INTEGER NOT NULL,agent_id TEXT NOT NULL REFERENCES sync_agents(id) ON DELETE CASCADE,folder TEXT NOT NULL,name TEXT NOT NULL COLLATE NOCASE,at INTEGER NOT NULL,PRIMARY KEY(user_id,agent_id,folder,name))`,
		`CREATE TABLE IF NOT EXISTS own_copy_read_results(user_id INTEGER NOT NULL,agent_id TEXT NOT NULL REFERENCES sync_agents(id) ON DELETE CASCADE,folder TEXT NOT NULL,name TEXT NOT NULL COLLATE NOCASE,digest TEXT NOT NULL DEFAULT '',files TEXT NOT NULL DEFAULT '[]',error TEXT NOT NULL DEFAULT '',at INTEGER NOT NULL,PRIMARY KEY(user_id,agent_id,folder,name))`,
		`CREATE TABLE IF NOT EXISTS own_copy_dismissals(user_id INTEGER NOT NULL,agent_id TEXT NOT NULL REFERENCES sync_agents(id) ON DELETE CASCADE,folder TEXT NOT NULL,name TEXT NOT NULL COLLATE NOCASE,digest TEXT NOT NULL,at INTEGER NOT NULL,PRIMARY KEY(user_id,agent_id,folder,name))`,
	} {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	if ok, err := hasColumn(s.db, "machine_skills", "reason"); err != nil {
		return err
	} else if !ok {
		_, err = s.db.Exec(`ALTER TABLE machine_skills ADD COLUMN reason TEXT NOT NULL DEFAULT ''`)
		return err
	}
	return nil
}

// ownCopyMachineTx checks that agentID is account uid's machine and can take
// an own-copy action, returning its host.
func ownCopyMachineTx(tx *sql.Tx, uid int64, agentID, verb, notDone string) (string, error) {
	var paused bool
	var protocol int
	var policy SkillPolicy
	var host, blocked string
	if err := tx.QueryRow(`SELECT a.host,a.paused,a.skills_protocol,a.skill_policy,COALESCE(r.blocked,'') FROM sync_agents a LEFT JOIN machine_skill_reports r ON r.agent_id=a.id WHERE a.id=? AND a.user_id=?`, agentID, uid).Scan(&host, &paused, &protocol, &policy, &blocked); errors.Is(err, sql.ErrNoRows) {
		return "", ErrNoSuchMachine
	} else if err != nil {
		return "", err
	}
	switch {
	case paused:
		return "", ErrOwnCopyRemovalRefused("Sync is paused on " + host + ". Turn it back on to " + verb + ".")
	case skillBlockedValue(blocked):
		return "", ErrOwnCopyRemovalRefused("Sync is not changing skills on " + host + " right now, " + notDone)
	case policy != SkillPolicyLegacy:
		return "", ErrOwnCopyRemovalRefused("This machine does not receive automatic skill changes.")
	case protocol < CurrentSkillsProtocol:
		return "", ErrOwnCopyRemovalRefused("Update reet on " + host + " to " + verb + ".")
	case protocol > CurrentSkillsProtocol:
		return "", ErrOwnCopyRemovalRefused(host + " runs a newer reet than this controller; update the controller to " + verb + ".")
	}
	return host, nil
}

// RequestOwnCopyRemovalFor asks the machine agentID to remove the copy named
// name from folder on its next poll. folder and name are checked again on the
// machine before anything is removed.
func (s *Store) RequestOwnCopyRemovalFor(uid int64, agentID, folder, name string, now time.Time) error {
	return s.requestOwnCopyRemovalFor(uid, agentID, folder, name, false, now)
}

// RequestOwnCopyForceRemovalFor asks the machine agentID to remove the copy
// named name even though its digest differs, on its next poll. The machine
// still refuses links, traversal names and copies that lead outside the folder.
func (s *Store) RequestOwnCopyForceRemovalFor(uid int64, agentID, folder, name string, now time.Time) error {
	return s.requestOwnCopyRemovalFor(uid, agentID, folder, name, true, now)
}

func (s *Store) requestOwnCopyRemovalFor(uid int64, agentID, folder, name string, force bool, now time.Time) error {
	at := now.UnixMilli()
	return s.withTx(func(tx *sql.Tx) error {
		if _, err := ownCopyMachineTx(tx, uid, agentID, "remove this copy", "so this copy was not removed."); err != nil {
			return err
		}
		table := "own_copy_removals"
		detail := "asked to remove its copy from " + folder
		if force {
			table = "own_copy_force_removals"
			detail = "asked to remove its copy from " + folder + " even though it differs"
		}
		if _, err := tx.Exec(`INSERT INTO `+table+`(user_id,agent_id,folder,name,at) VALUES(?,?,?,?,?) ON CONFLICT(user_id,agent_id,folder,name) DO UPDATE SET at=excluded.at`, uid, agentID, folder, name, at); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO skill_activity(user_id,at,agent_id,name,action,detail) VALUES(?,?,?,?,?,?)`, uid, at, agentID, name, "removing copy", detail)
		return err
	})
}

// TakeOwnCopyRemovalsFor hands over, once, the copies the machine has been
// asked to remove, oldest request first.
func (s *Store) TakeOwnCopyRemovalsFor(uid int64, agentID string) ([]OwnCopyRemoval, error) {
	return s.takeOwnCopyRemovalsFor(uid, agentID, "own_copy_removals")
}

// TakeOwnCopyForceRemovalsFor hands over, once, the copies the machine has
// been asked to remove even though they differ.
func (s *Store) TakeOwnCopyForceRemovalsFor(uid int64, agentID string) ([]OwnCopyRemoval, error) {
	return s.takeOwnCopyRemovalsFor(uid, agentID, "own_copy_force_removals")
}

func (s *Store) takeOwnCopyRemovalsFor(uid int64, agentID, table string) ([]OwnCopyRemoval, error) {
	var out []OwnCopyRemoval
	err := s.withTx(func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT folder,name FROM `+table+` WHERE user_id=? AND agent_id=? ORDER BY at,rowid`, uid, agentID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var r OwnCopyRemoval
			if err = rows.Scan(&r.Folder, &r.Name); err != nil {
				break
			}
			r.Force = table == "own_copy_force_removals"
			out = append(out, r)
		}
		if err == nil {
			err = rows.Err()
		}
		rows.Close()
		if err != nil || len(out) == 0 {
			return err
		}
		_, err = tx.Exec(`DELETE FROM `+table+` WHERE user_id=? AND agent_id=?`, uid, agentID)
		return err
	})
	return out, err
}

// RequestOwnCopyReadFor asks the machine agentID to send the files of the
// copy named name from folder on its next poll, so the person can compare it.
func (s *Store) RequestOwnCopyReadFor(uid int64, agentID, folder, name string, now time.Time) error {
	at := now.UnixMilli()
	return s.withTx(func(tx *sql.Tx) error {
		if _, err := ownCopyMachineTx(tx, uid, agentID, "compare this copy", "so this copy was not compared."); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM own_copy_read_results WHERE user_id=? AND agent_id=? AND folder=? AND name=?`, uid, agentID, folder, name); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO own_copy_read_requests(user_id,agent_id,folder,name,at) VALUES(?,?,?,?,?) ON CONFLICT(user_id,agent_id,folder,name) DO UPDATE SET at=excluded.at`, uid, agentID, folder, name, at)
		return err
	})
}

// TakeOwnCopyReadsFor hands over, once, the copies the machine has been asked
// to read, oldest request first.
func (s *Store) TakeOwnCopyReadsFor(uid int64, agentID string) ([]OwnCopyReadRequest, error) {
	var out []OwnCopyReadRequest
	err := s.withTx(func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT folder,name FROM own_copy_read_requests WHERE user_id=? AND agent_id=? ORDER BY at,rowid`, uid, agentID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var r OwnCopyReadRequest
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
		_, err = tx.Exec(`DELETE FROM own_copy_read_requests WHERE user_id=? AND agent_id=?`, uid, agentID)
		return err
	})
	return out, err
}

// RecordOwnCopyFilesFor keeps the machine's answer to a read request.
func (s *Store) RecordOwnCopyFilesFor(uid int64, agentID string, res OwnCopyReadResult, now time.Time) error {
	at := now.UnixMilli()
	files := []byte("[]")
	if res.Error == "" {
		b, err := json.Marshal(res.Files)
		if err != nil {
			return err
		}
		files = b
	}
	return s.withTx(func(tx *sql.Tx) error {
		var exists bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM sync_agents WHERE id=? AND user_id=?)`, agentID, uid).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNoSuchMachine
		}
		_, err := tx.Exec(`INSERT INTO own_copy_read_results(user_id,agent_id,folder,name,digest,files,error,at) VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(user_id,agent_id,folder,name) DO UPDATE SET digest=excluded.digest,files=excluded.files,error=excluded.error,at=excluded.at`,
			uid, agentID, res.Folder, res.Name, cleanReportText(res.Digest, 128), string(files), cleanReportText(res.Error, 500), at)
		return err
	})
}

// OwnCopyReadResultFor returns the machine's latest answer for one copy.
func (s *Store) OwnCopyReadResultFor(uid int64, agentID, folder, name string) (OwnCopyReadResult, bool, error) {
	var res OwnCopyReadResult
	var raw string
	err := s.db.QueryRow(`SELECT folder,name,digest,files,error,at FROM own_copy_read_results WHERE user_id=? AND agent_id=? AND folder=? AND name=?`, uid, agentID, folder, name).Scan(&res.Folder, &res.Name, &res.Digest, &raw, &res.Error, &res.At)
	if errors.Is(err, sql.ErrNoRows) {
		return OwnCopyReadResult{}, false, nil
	}
	if err != nil {
		return OwnCopyReadResult{}, false, err
	}
	if res.Error == "" {
		if err := json.Unmarshal([]byte(raw), &res.Files); err != nil {
			return OwnCopyReadResult{}, false, err
		}
	}
	return res, true, nil
}

// DismissOwnCopyFor hides one failed own-folder copy until its digest changes.
// digest is the copy digest the person was looking at, when they send it; the
// current reported digest is always what is stored.
func (s *Store) DismissOwnCopyFor(uid int64, agentID, folder, name, digest string, now time.Time) error {
	at := now.UnixMilli()
	return s.withTx(func(tx *sql.Tx) error {
		var exists bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM sync_agents WHERE id=? AND user_id=?)`, agentID, uid).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNoSuchMachine
		}
		var current string
		err := tx.QueryRow(`SELECT digest FROM machine_skills WHERE user_id=? AND agent_id=? AND folder=? AND name=? AND state='failed'`, uid, agentID, folder, name).Scan(&current)
		if errors.Is(err, sql.ErrNoRows) || err == nil && current == "" {
			return ErrOwnCopyRemovalRefused("There is no differing copy to dismiss. Refresh the page.")
		}
		if err != nil {
			return err
		}
		if digest != "" && digest != current {
			return ErrOwnCopyRemovalRefused("The copy changed since you looked at it. Refresh the page.")
		}
		_, err = tx.Exec(`INSERT INTO own_copy_dismissals(user_id,agent_id,folder,name,digest,at) VALUES(?,?,?,?,?,?) ON CONFLICT(user_id,agent_id,folder,name) DO UPDATE SET digest=excluded.digest,at=excluded.at`, uid, agentID, folder, name, current, at)
		return err
	})
}

// UndoDismissOwnCopyFor shows a dismissed own-folder copy again.
func (s *Store) UndoDismissOwnCopyFor(uid int64, agentID, folder, name string) error {
	return s.withTx(func(tx *sql.Tx) error {
		var exists bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM sync_agents WHERE id=? AND user_id=?)`, agentID, uid).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNoSuchMachine
		}
		_, err := tx.Exec(`DELETE FROM own_copy_dismissals WHERE user_id=? AND agent_id=? AND folder=? AND name=?`, uid, agentID, folder, name)
		return err
	})
}
