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
	return err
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
