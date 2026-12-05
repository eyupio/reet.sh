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

var (
	ErrSavedSetupExists   = errors.New("a saved setup with that name already exists")
	ErrSavedSetupName     = errors.New("a saved setup needs a name of up to 64 characters")
	ErrSavedSetupNotFound = errors.New("saved setup not found")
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
	return v, nil
}

const savedSetupColumns = `id,name,source_host,read_at,summary,for_new_machines,created_at,updated_at`

// SaveSetupFor keeps a reviewed read under a name. items is the read's
// copyable files and summary their names and sizes. A name already in use
// (compared without regard to case) is refused unless replace is set, which
// overwrites that saved setup in place and keeps its id.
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
		return err
	})
	return out, err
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
	return out, rows.Err()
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
