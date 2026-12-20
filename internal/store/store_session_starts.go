package store

import "time"

// sessionStartKept is how long a session start's request id stays reserved.
const sessionStartKept = 30 * 24 * time.Hour

// migrateSessionStarts keeps the request id of every session start the controller accepted (session_starts.go), so a
// start asked for again after a restart, which held its starts in memory, is never made a second time.
func (s *Store) migrateSessionStarts() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS session_start_requests (
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		request_id TEXT NOT NULL,
		created_at INTEGER NOT NULL,
		PRIMARY KEY(user_id,request_id))`)
	return err
}

// ReserveSessionStartFor records that uid's start requestID was accepted; reserving it again changes nothing. Ids older
// than sessionStartKept are forgotten.
func (s *Store) ReserveSessionStartFor(uid int64, requestID string) error {
	if _, err := s.db.Exec(`DELETE FROM session_start_requests WHERE created_at<?`, now()-sessionStartKept.Milliseconds()); err != nil {
		return err
	}
	_, err := s.db.Exec(`INSERT OR IGNORE INTO session_start_requests(user_id,request_id,created_at) VALUES(?,?,?)`, uid, requestID, now())
	return err
}

// SessionStartReservedFor reports whether uid's start requestID was accepted before.
func (s *Store) SessionStartReservedFor(uid int64, requestID string) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM session_start_requests WHERE user_id=? AND request_id=?`, uid, requestID).Scan(&n)
	return n > 0, err
}

// ForgetSessionStartFor undoes ReserveSessionStartFor for a start refused before anything was asked of a machine.
func (s *Store) ForgetSessionStartFor(uid int64, requestID string) error {
	_, err := s.db.Exec(`DELETE FROM session_start_requests WHERE user_id=? AND request_id=?`, uid, requestID)
	return err
}
