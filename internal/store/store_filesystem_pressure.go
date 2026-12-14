package store

import (
	"github.com/eyupio/reet.sh/internal/terminalproto"
	"time"
)

func (s *Store) migrateFilesystemPressure() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS filesystem_pressure (
		owner INTEGER NOT NULL, agent TEXT NOT NULL, scope TEXT NOT NULL, filesystem TEXT NOT NULL,
		level INTEGER NOT NULL, observed_at INTEGER NOT NULL,
		PRIMARY KEY(owner, agent, scope, filesystem)
	)`)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`CREATE TRIGGER IF NOT EXISTS clear_filesystem_pressure_after_forget
		AFTER DELETE ON sync_agents BEGIN
			DELETE FROM filesystem_pressure WHERE owner=old.user_id AND agent=old.id;
		END`)
	return err
}

// MachineReportsDiskPressure checks the current enrolment, not a handshake
// snapshot. Unavailable, revoked and paused machines cannot record transitions.
func (s *Store) MachineReportsDiskPressure(owner int64, agent string) bool {
	var paused bool
	err := s.read.QueryRow(`SELECT paused FROM sync_agents WHERE user_id=? AND id=? AND parent_id=''`, owner, agent).Scan(&paused)
	return err == nil && !paused
}

// ObserveFilesystemPressure retains the edge state across controller restarts.
// Store only a level change, not every sample or any directory path.
func (s *Store) ObserveFilesystemPressure(owner int64, agent, scope, filesystem string, level int, at time.Time) error {
	_, err := s.db.Exec(`INSERT INTO filesystem_pressure(owner,agent,scope,filesystem,level,observed_at)
		VALUES(?,?,?,?,?,?) ON CONFLICT(owner,agent,scope,filesystem) DO UPDATE SET
		level=excluded.level, observed_at=excluded.observed_at
		WHERE excluded.observed_at >= filesystem_pressure.observed_at`, owner, agent, scope, filesystem, level, at.UnixMilli())
	return err
}

func (s *Store) LastFilesystemPressure(owner int64, agent, scope, filesystem string) int {
	var level int
	_ = s.read.QueryRow(`SELECT level FROM filesystem_pressure
		WHERE owner=? AND agent=? AND scope=? AND filesystem=?`, owner, agent, scope, filesystem).Scan(&level)
	return level
}

// FilesystemTargetsFor reads only active and saved paths owned by this account
// on this connector. Nothing is inferred from arbitrary terminal output.
func (s *Store) FilesystemTargetsFor(uid int64, agent, host string) ([]terminalproto.FilesystemTarget, error) {
	rows, err := s.read.Query(`
		SELECT kind, path FROM (
			SELECT 0 priority, -updated_at position,'worktrees' kind,worktree_path path
			FROM terminal_sessions WHERE user_id=? AND agent_id=? AND state='running'
			UNION ALL
			SELECT 1, -updated_at,'projects',COALESCE(NULLIF(live_dir,''),dir)
			FROM terminal_sessions WHERE user_id=? AND agent_id=? AND state='running'
			UNION ALL
			SELECT 2,position,'projects',dir FROM folder_projects
			WHERE user_id=? AND (host=? OR host=? COLLATE NOCASE)
		) WHERE path<>'' GROUP BY kind,path
		ORDER BY min(priority),min(position), path, kind LIMIT ?`, uid, agent, uid, agent, uid, agent, host, terminalproto.MaxFilesystems)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []terminalproto.FilesystemTarget
	for rows.Next() {
		var target terminalproto.FilesystemTarget
		if err := rows.Scan(&target.Kind, &target.Path); err != nil {
			return nil, err
		}
		if target.Valid() {
			out = append(out, target)
		}
	}
	return out, rows.Err()
}
