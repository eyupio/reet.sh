package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"
)

// A saved setup is a reviewed read kept on the controller under a name, so it
// can be copied later without the machine it came from being online. Unlike a
// setup batch's text, which is deleted when the batch settles and never reaches
// a backup, a saved setup's text stays until the person deletes it and is part
// of every controller backup.

// SavedSetupNameMax is the longest name, in characters.
const SavedSetupNameMax = 64

// SavedSetupMax is how many saved setups one account can keep.
const SavedSetupMax = 50

var (
	ErrSavedSetupExists   = errors.New("a saved setup with that name already exists")
	ErrSavedSetupName     = errors.New("a saved setup needs a name of up to 64 characters")
	ErrSavedSetupNotFound = errors.New("saved setup not found")
	ErrSavedSetupLimit    = errors.New("the account already has as many saved setups as it can keep")
)

// SavedSetup is a saved setup without its text. Items is the summary: agent,
// kind, name, format and bytes of each file.
type SavedSetup struct {
	ID             string          `json:"id"`
	Name           string          `json:"name"`
	SourceHost     string          `json:"sourceHost"`
	ReadAt         int64           `json:"readAt"`
	Items          json.RawMessage `json:"items"`
	ForNewMachines bool            `json:"forNewMachines"`
	CreatedAt      int64           `json:"createdAt"`
	UpdatedAt      int64           `json:"updatedAt"`
	// Machines is what the last comparison found on each enrolled machine.
	Machines []SavedSetupMachine `json:"machines"`
	// NewMachines is the enrolled machines this setup has never been compared
	// with or copied to. It is filled only while the setup is offered to new
	// machines (ForNewMachines), and is empty otherwise.
	NewMachines []SavedSetupMachine `json:"newMachines"`
}

// SavedSetupFilesChanged is the code of a machine left out because a copy or an
// undo may have changed its files since it was compared. CheckedAt is then when
// that was, not a comparison.
const SavedSetupFilesChanged = "files_changed"

// SavedSetupSavedOver is the code of a machine whose answer was about what the
// setup held before it was saved over. Its CheckedAt is 0: there is none.
const SavedSetupSavedOver = "saved_over"

// SavedSetupMachine is how one machine stood the last time it was compared with
// a saved setup: same, differs, or left_out (Code says why it was not checked).
type SavedSetupMachine struct {
	AgentID   string `json:"agentId"`
	Host      string `json:"host"`
	State     string `json:"state"`
	Code      string `json:"code"`
	CheckedAt int64  `json:"checkedAt,omitempty"`
}

func (s *Store) migrateSetupSaved() error {
	for _, stmt := range []string{
		`CREATE TABLE IF NOT EXISTS setup_saved (
			id TEXT PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			name TEXT NOT NULL, source_host TEXT NOT NULL, read_at INTEGER NOT NULL,
			items TEXT NOT NULL, summary TEXT NOT NULL,
			for_new_machines INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS setup_saved_name ON setup_saved(user_id, name COLLATE NOCASE)`,
		`CREATE TABLE IF NOT EXISTS setup_saved_machines (
			user_id INTEGER NOT NULL, saved_id TEXT NOT NULL REFERENCES setup_saved(id) ON DELETE CASCADE,
			agent_id TEXT NOT NULL, state TEXT NOT NULL CHECK(state IN('same','differs','left_out')),
			code TEXT NOT NULL DEFAULT '', checked_at INTEGER NOT NULL,
			PRIMARY KEY(user_id, saved_id, agent_id))`,
	} {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

// cleanSavedSetupName trims a name and says whether it is plain text of 1 to
// 64 characters.
func cleanSavedSetupName(name string) (string, bool) {
	name = strings.TrimSpace(name)
	n := utf8.RuneCountInString(name)
	return name, n >= 1 && n <= SavedSetupNameMax && plainText(name)
}

func scanSavedSetup(row interface{ Scan(...any) error }) (SavedSetup, error) {
	var v SavedSetup
	var summary string
	var forNew int
	if err := row.Scan(&v.ID, &v.Name, &v.SourceHost, &v.ReadAt, &summary, &forNew, &v.CreatedAt, &v.UpdatedAt); err != nil {
		return SavedSetup{}, err
	}
	v.Items = json.RawMessage(summary)
	v.ForNewMachines = forNew != 0
	v.Machines = []SavedSetupMachine{}
	v.NewMachines = []SavedSetupMachine{}
	return v, nil
}

// fillNewMachines sets NewMachines of each offered setup in list: the enrolled
// machines with no setup_saved_machines row for it, by host.
func (s *Store) fillNewMachines(q interface {
	Query(string, ...any) (*sql.Rows, error)
}, uid int64, list []*SavedSetup) error {
	for _, v := range list {
		if !v.ForNewMachines {
			continue
		}
		rows, err := q.Query(`SELECT a.id,a.host FROM sync_agents a WHERE a.user_id=? AND a.parent_id='' AND NOT EXISTS
			(SELECT 1 FROM setup_saved_machines m WHERE m.user_id=a.user_id AND m.saved_id=? AND m.agent_id=a.id)
			ORDER BY a.host COLLATE NOCASE, a.id`, uid, v.ID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var m SavedSetupMachine
			if err := rows.Scan(&m.AgentID, &m.Host); err != nil {
				rows.Close()
				return err
			}
			v.NewMachines = append(v.NewMachines, m)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// SetSavedSetupForNewMachinesFor offers a saved setup to machines as they are
// added (or stops). Turning one on turns the person's others off, so at most
// one setup is offered.
func (s *Store) SetSavedSetupForNewMachinesFor(uid int64, id string, on bool) error {
	return s.withTx(func(tx *sql.Tx) error {
		var found string
		if err := tx.QueryRow(`SELECT id FROM setup_saved WHERE id=? AND user_id=?`, id, uid).Scan(&found); errors.Is(err, sql.ErrNoRows) {
			return ErrSavedSetupNotFound
		} else if err != nil {
			return err
		}
		if on {
			if _, err := tx.Exec(`UPDATE setup_saved SET for_new_machines=0 WHERE user_id=? AND id<>? AND for_new_machines<>0`, uid, id); err != nil {
				return err
			}
		}
		flag := 0
		if on {
			flag = 1
		}
		_, err := tx.Exec(`UPDATE setup_saved SET for_new_machines=? WHERE id=? AND user_id=?`, flag, id, uid)
		return err
	})
}

// savedSetupMachines returns the comparison rows of uid's saved setups for
// enrolled machines only, by host, keyed by saved setup id.
func (s *Store) savedSetupMachines(q interface {
	Query(string, ...any) (*sql.Rows, error)
}, uid int64, id string) (map[string][]SavedSetupMachine, error) {
	query := `SELECT m.saved_id,m.agent_id,a.host,m.state,m.code,m.checked_at FROM setup_saved_machines m
		JOIN sync_agents a ON a.id=m.agent_id AND a.user_id=m.user_id WHERE m.user_id=?`
	args := []any{uid}
	if id != "" {
		query += ` AND m.saved_id=?`
		args = append(args, id)
	}
	rows, err := q.Query(query+` ORDER BY a.host COLLATE NOCASE, m.agent_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]SavedSetupMachine{}
	for rows.Next() {
		var saved string
		var m SavedSetupMachine
		if err := rows.Scan(&saved, &m.AgentID, &m.Host, &m.State, &m.Code, &m.CheckedAt); err != nil {
			return nil, err
		}
		out[saved] = append(out[saved], m)
	}
	return out, rows.Err()
}

// SetSavedSetupMachinesFor records how machines stood against a saved setup.
// A machine keeps its newest answer: one dated before the row already there is
// let go, whether that row is a later comparison or a copy's. A row dated later
// than now is from a clock that has since stepped back, and gives way. With
// replace set, the setup was saved over: what its machines answered no longer
// holds, so they are left out as saved_over, with no date, until rows says more.
// A machine with no row stays new. A CheckedAt of 0 in rows means now.
//
// shortcut: compared on request and after a copy only; add a timer when people ask for unattended drift alerts
func (s *Store) SetSavedSetupMachinesFor(uid int64, savedID string, rows []SavedSetupMachine, replace bool) error {
	return s.withTx(func(tx *sql.Tx) error {
		var found string
		if err := tx.QueryRow(`SELECT id FROM setup_saved WHERE id=? AND user_id=?`, savedID, uid).Scan(&found); errors.Is(err, sql.ErrNoRows) {
			return ErrSavedSetupNotFound
		} else if err != nil {
			return err
		}
		if replace {
			if _, err := tx.Exec(`UPDATE setup_saved_machines SET state='left_out',code='`+SavedSetupSavedOver+`',checked_at=0 WHERE user_id=? AND saved_id=?`, uid, savedID); err != nil {
				return err
			}
		}
		t := now()
		for _, m := range rows {
			if m.CheckedAt == 0 {
				m.CheckedAt = t
			}
			if _, err := tx.Exec(`INSERT INTO setup_saved_machines(user_id,saved_id,agent_id,state,code,checked_at) VALUES(?,?,?,?,?,?)
				ON CONFLICT(user_id,saved_id,agent_id) DO UPDATE SET state=excluded.state,code=excluded.code,checked_at=excluded.checked_at
				WHERE excluded.checked_at>=setup_saved_machines.checked_at OR setup_saved_machines.checked_at>?`,
				uid, savedID, m.AgentID, m.State, m.Code, m.CheckedAt, t); err != nil {
				return err
			}
		}
		return nil
	})
}

// setupMachinesChangedTx ends what every saved setup remembers of the machines
// behind some batch members: a copy or an undo may have changed their files.
// members is a condition on setup_batch_members. A setup with no answer for a
// machine keeps having none, so the machine stays new to it.
func setupMachinesChangedTx(tx *sql.Tx, members string, args ...any) error {
	_, err := tx.Exec(`UPDATE setup_saved_machines SET state='left_out',code='`+SavedSetupFilesChanged+`',checked_at=?
		WHERE (user_id,agent_id) IN (SELECT user_id,agent_id FROM setup_batch_members WHERE `+members+`)`, append([]any{now()}, args...)...)
	return err
}

const savedSetupColumns = `id,name,source_host,read_at,summary,for_new_machines,created_at,updated_at`

// SaveSetupFor keeps a reviewed read under a name. items is the read's
// copyable files and summary their names and sizes. A name already in use
// (compared without regard to case) is refused unless replace is set, which
// overwrites that saved setup in place and keeps its id. A new name is refused
// with ErrSavedSetupLimit once the account keeps SavedSetupMax setups.
func (s *Store) SaveSetupFor(uid int64, name string, source SetupBatchSource, items, summary []byte, replace bool) (SavedSetup, error) {
	name, ok := cleanSavedSetupName(name)
	if !ok {
		return SavedSetup{}, ErrSavedSetupName
	}
	var out SavedSetup
	err := s.withTx(func(tx *sql.Tx) error {
		t := now()
		var id string
		err := tx.QueryRow(`SELECT id FROM setup_saved WHERE user_id=? AND name=? COLLATE NOCASE`, uid, name).Scan(&id)
		switch {
		case err == nil:
			if !replace {
				return ErrSavedSetupExists
			}
			if _, err := tx.Exec(`UPDATE setup_saved SET name=?,source_host=?,read_at=?,items=?,summary=?,updated_at=? WHERE id=? AND user_id=?`,
				name, source.Host, source.ReadAt, string(items), string(summary), t, id, uid); err != nil {
				return err
			}
		case errors.Is(err, sql.ErrNoRows):
			var kept int
			if err := tx.QueryRow(`SELECT COUNT(*) FROM setup_saved WHERE user_id=?`, uid).Scan(&kept); err != nil {
				return err
			}
			if kept >= SavedSetupMax {
				return ErrSavedSetupLimit
			}
			if id, err = projectRandomID(); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO setup_saved(id,user_id,name,source_host,read_at,items,summary,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
				id, uid, name, source.Host, source.ReadAt, string(items), string(summary), t, t); err != nil {
				return err
			}
		default:
			return err
		}
		out, err = scanSavedSetup(tx.QueryRow(`SELECT `+savedSetupColumns+` FROM setup_saved WHERE id=? AND user_id=?`, id, uid))
		if err != nil {
			return err
		}
		machines, err := s.savedSetupMachines(tx, uid, id)
		if err == nil && machines[id] != nil {
			out.Machines = machines[id]
		}
		if err != nil {
			return err
		}
		return s.fillNewMachines(tx, uid, []*SavedSetup{&out})
	})
	return out, err
}

// RenameSavedSetupFor gives a saved setup another name, under the rules saving
// uses. updated_at stays, so the setup keeps its place in the list. One
// statement, so the unique index on the name settles two requests that arrive
// together.
func (s *Store) RenameSavedSetupFor(uid int64, id, name string) error {
	name, ok := cleanSavedSetupName(name)
	if !ok {
		return ErrSavedSetupName
	}
	res, err := s.db.Exec(`UPDATE setup_saved SET name=? WHERE id=? AND user_id=?`, name, id, uid)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return ErrSavedSetupExists
		}
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrSavedSetupNotFound
	}
	return nil
}

// SavedSetupsFor lists uid's saved setups, newest first, without their text.
func (s *Store) SavedSetupsFor(uid int64) ([]SavedSetup, error) {
	rows, err := s.db.Query(`SELECT `+savedSetupColumns+` FROM setup_saved WHERE user_id=? ORDER BY updated_at DESC, name COLLATE NOCASE`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SavedSetup{}
	for rows.Next() {
		v, err := scanSavedSetup(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	machines, err := s.savedSetupMachines(s.db, uid, "")
	if err != nil {
		return nil, err
	}
	for i := range out {
		if m := machines[out[i].ID]; m != nil {
			out[i].Machines = m
		}
		if err := s.fillNewMachines(s.db, uid, []*SavedSetup{&out[i]}); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// SavedSetupItemsFor returns one saved setup and its stored items (the JSON
// the machines apply from).
func (s *Store) SavedSetupItemsFor(uid int64, id string) (SavedSetup, []byte, error) {
	var items string
	var v SavedSetup
	var summary string
	var forNew int
	err := s.db.QueryRow(`SELECT id,name,source_host,read_at,summary,for_new_machines,created_at,updated_at,items FROM setup_saved WHERE id=? AND user_id=?`, id, uid).
		Scan(&v.ID, &v.Name, &v.SourceHost, &v.ReadAt, &summary, &forNew, &v.CreatedAt, &v.UpdatedAt, &items)
	if errors.Is(err, sql.ErrNoRows) {
		return SavedSetup{}, nil, ErrSavedSetupNotFound
	}
	if err != nil {
		return SavedSetup{}, nil, err
	}
	v.Items = json.RawMessage(summary)
	v.ForNewMachines = forNew != 0
	v.Machines = []SavedSetupMachine{}
	v.NewMachines = []SavedSetupMachine{}
	machines, err := s.savedSetupMachines(s.db, uid, id)
	if err != nil {
		return SavedSetup{}, nil, err
	}
	if m := machines[id]; m != nil {
		v.Machines = m
	}
	if err := s.fillNewMachines(s.db, uid, []*SavedSetup{&v}); err != nil {
		return SavedSetup{}, nil, err
	}
	return v, []byte(items), nil
}

// DeleteSavedSetupFor removes a saved setup and its text.
func (s *Store) DeleteSavedSetupFor(uid int64, id string) error {
	res, err := s.db.Exec(`DELETE FROM setup_saved WHERE id=? AND user_id=?`, id, uid)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrSavedSetupNotFound
	}
	return nil
}
