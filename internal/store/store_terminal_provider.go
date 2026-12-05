package store

import (
	"database/sql"
	"errors"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// migrateTerminalProvider adds the source (provider) a Cline chat runs on.
func (s *Store) migrateTerminalProvider() error {
	ok, err := hasColumn(s.db, "terminal_sessions", "provider")
	if err != nil || ok {
		return err
	}
	_, err = s.db.Exec(`ALTER TABLE terminal_sessions ADD COLUMN provider TEXT NOT NULL DEFAULT ''`)
	return err
}

// RecordTerminalProviderFor records the source a structured chat of a tool that takes one is confirmed to run on.
// A row that is not such a chat is left alone.
func (s *Store) RecordTerminalProviderFor(uid int64, sessionID, provider string) error {
	if !terminalproto.ValidProvider(provider) {
		return terminalproto.ErrInvalid
	}
	var tool string
	err := s.db.QueryRow(`SELECT tool FROM terminal_sessions WHERE id=? AND user_id=? AND structured=1`, sessionID, uid).Scan(&tool)
	if errors.Is(err, sql.ErrNoRows) || err == nil && !terminalproto.ToolTakesProvider(tool) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`UPDATE terminal_sessions SET provider=?,updated_at=? WHERE id=? AND user_id=? AND provider!=?`, provider, now(), sessionID, uid, provider)
	return err
}
