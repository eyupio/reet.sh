package store

import (
	"database/sql"
	"encoding/json"
	"errors"
)

// ErrProjectWorkNotFound is an item the account does not have.
var ErrProjectWorkNotFound = errors.New("that work is not waiting")

// WorkItem is work a reet microVM brought back beside a project's folder, waiting for the person: the branch or
// the patch it landed as, and what changed, or why nothing landed (Failure). ID is Host + "/" + VM: one item per
// VM, and a later answer about the same VM replaces it. Host is the machine (its enrolment id), Dir the folder there
// and ProjectID the saved project it was copied from.
type WorkItem struct {
	ID, ProjectID, Host, Dir, VM, Branch, Patch, Failure string
	Files                                                int
	Names                                                []string
	CreatedAt                                            int64
}

func (s *Store) migrateProjectWork() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS project_work (
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		id TEXT NOT NULL, project_id TEXT NOT NULL, host TEXT NOT NULL, dir TEXT NOT NULL, vm TEXT NOT NULL,
		branch TEXT NOT NULL DEFAULT '', patch TEXT NOT NULL DEFAULT '', failure TEXT NOT NULL DEFAULT '',
		files INTEGER NOT NULL DEFAULT 0, names_json TEXT NOT NULL DEFAULT '[]',
		created_at INTEGER NOT NULL,
		PRIMARY KEY(user_id,id))`)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`CREATE TABLE IF NOT EXISTS vm_making (
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		host TEXT NOT NULL REFERENCES sync_agents(id) ON DELETE CASCADE, name TEXT NOT NULL,
		created_at INTEGER NOT NULL,
		project_id TEXT NOT NULL DEFAULT '', repo TEXT NOT NULL DEFAULT '',
		PRIMARY KEY(user_id,host,name))`)
	if err != nil {
		return err
	}
	for _, name := range []string{"project_id", "repo"} {
		if has, err := hasColumn(s.db, "vm_making", name); err != nil {
			return err
		} else if has {
			continue
		}
		if _, err := s.db.Exec(`ALTER TABLE vm_making ADD COLUMN ` + name + ` TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
	}
	return nil
}

// VMInMaking is a VM a start asked Host for, and has not finished with.
type VMInMaking struct {
	UserID     int64
	Host, Name string
	CreatedAt  int64
}

// VMMaking records that host is about to be asked for a VM called name, made from the saved project projectID ("" for
// none) and the repository repo ("owner/name", "" for none). The VM keeps those two from the moment it enrols.
func (s *Store) VMMaking(uid int64, host, name, projectID, repo string) error {
	_, err := s.db.Exec(`INSERT OR REPLACE INTO vm_making(user_id,host,name,created_at,project_id,repo) VALUES(?,?,?,?,?,?)`, uid, host, name, now(), projectID, repo)
	return err
}

// VMMade forgets it: the VM has its project, or is gone.
func (s *Store) VMMade(uid int64, host, name string) error {
	_, err := s.db.Exec(`DELETE FROM vm_making WHERE user_id=? AND host=? AND name=?`, uid, host, name)
	return err
}

// VMNeverMadeFor is VMMade for one that is gone, or never came to be: what it was asked to start with goes too. A VM that
// has enrolled by now keeps that, as it may run.
func (s *Store) VMNeverMadeFor(uid int64, host, name string) error {
	return s.withTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM vm_making WHERE user_id=? AND host=? AND name=?`, uid, host, name); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM vm_variables AS h WHERE h.user_id=?1 AND h.host=?2 AND h.vm=?3
			AND NOT EXISTS(SELECT 1 FROM sync_agents a WHERE a.user_id=?1 AND a.parent_id=?2 AND a.gone_at=0 AND `+vmNameOfHost+`=?3)`, uid, host, name)
		return err
	})
}

// VMsMaking lists every account's, oldest first.
func (s *Store) VMsMaking() ([]VMInMaking, error) {
	rows, err := s.db.Query(`SELECT user_id,host,name,created_at FROM vm_making ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []VMInMaking
	for rows.Next() {
		var m VMInMaking
		if err := rows.Scan(&m.UserID, &m.Host, &m.Name, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// PutProjectWorkFor stores w under Host + "/" + VM, replacing the item already there; the time is now.
func (s *Store) PutProjectWorkFor(uid int64, w WorkItem) error {
	names, err := json.Marshal(w.Names)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT OR REPLACE INTO project_work(user_id,id,project_id,host,dir,vm,branch,patch,failure,files,names_json,created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, uid, w.Host+"/"+w.VM, w.ProjectID, w.Host, w.Dir, w.VM, w.Branch, w.Patch, w.Failure, w.Files, string(names), now())
	return err
}

const projectWorkColumns = `id,project_id,host,dir,vm,branch,patch,failure,files,names_json,created_at`

func scanWorkItem(r rowScanner) (WorkItem, error) {
	var w WorkItem
	var names string
	if err := r.Scan(&w.ID, &w.ProjectID, &w.Host, &w.Dir, &w.VM, &w.Branch, &w.Patch, &w.Failure, &w.Files, &names, &w.CreatedAt); err != nil {
		return w, err
	}
	return w, json.Unmarshal([]byte(names), &w.Names)
}

// ProjectWorkFor lists uid's waiting work, oldest first.
func (s *Store) ProjectWorkFor(uid int64) ([]WorkItem, error) {
	rows, err := s.db.Query(`SELECT `+projectWorkColumns+` FROM project_work WHERE user_id=? ORDER BY created_at,id`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WorkItem
	for rows.Next() {
		w, err := scanWorkItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// ProjectWorkItemFor reads one of uid's items; another account's is ErrProjectWorkNotFound.
func (s *Store) ProjectWorkItemFor(uid int64, id string) (WorkItem, error) {
	w, err := scanWorkItem(s.db.QueryRow(`SELECT `+projectWorkColumns+` FROM project_work WHERE user_id=? AND id=?`, uid, id))
	if errors.Is(err, sql.ErrNoRows) {
		return WorkItem{}, ErrProjectWorkNotFound
	}
	return w, err
}

// DeleteProjectWorkFor removes one of uid's items; one that is not there is ErrProjectWorkNotFound.
func (s *Store) DeleteProjectWorkFor(uid int64, id string) error {
	r, err := s.db.Exec(`DELETE FROM project_work WHERE user_id=? AND id=?`, uid, id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrProjectWorkNotFound
	}
	return nil
}
