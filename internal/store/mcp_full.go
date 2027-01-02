package store

import "database/sql"

// Full control is derived at use time. Do not persist implicit grants in
// worker_message_grants or context_grants: they could outlive the opt-in.
const fullMCPSubject = `EXISTS (SELECT 1 FROM mcp_connections c
 JOIN users u ON u.id=c.user_id JOIN mcp_access a ON a.user_id=c.user_id
 WHERE c.user_id=?1 AND c.id=?2 AND c.kind IN ('oauth','bearer') AND c.scope='write'
 AND c.yolo_permission='full' AND u.role<>'viewer' AND u.disabled_at=0
 AND a.enabled=1 AND c.enabled=1 AND c.revoked_at=0 AND c.expires_at>?3)`

// Factory workers have their own lifecycle. Never end one through the
// standalone chat tools, even when its outcome has been archived.
const standaloneChat = `t.user_id=?1 AND t.structured=1
 AND NOT EXISTS(SELECT 1 FROM terminal_session_archives a WHERE a.user_id=?1 AND a.session_id=t.id)
 AND t.id NOT IN (` + listingOutcomeRefs + `1)
 AND NOT EXISTS(SELECT 1 FROM gaffer_goals g WHERE g.user_id=?1 AND json_extract(g.data,'$.sessionId')=t.id AND substr(json_extract(g.data,'$.text'),1,9)='Outcome: ')`

func fullMCPChat(q contextQuerier, uid int64, subject any, session string) bool {
	var ok bool
	err := q.QueryRow(`SELECT `+fullMCPSubject+` AND EXISTS(SELECT 1 FROM terminal_sessions t WHERE t.id=?4 AND `+standaloneChat+`)`, uid, subject, now(), session).Scan(&ok)
	return err == nil && ok
}

func (s *Store) FullMCPChat(uid int64, subject any, session string) bool {
	return fullMCPChat(s.db, uid, subject, session)
}

func (s *Store) MCPAgentSessions(uid, id int64, offset int) ([]ContextSessionChoice, error) {
	rows, err := s.db.Query(`SELECT t.id,substr(t.title,1,160),t.state FROM terminal_sessions t WHERE `+fullMCPSubject+` AND `+standaloneChat+` ORDER BY t.created_at DESC,t.id LIMIT 101 OFFSET ?4`, uid, id, now(), offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ContextSessionChoice{}
	for rows.Next() {
		var c ContextSessionChoice
		if err := rows.Scan(&c.ID, &c.Title, &c.State); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) ArchiveMCPChat(uid, id int64, session string) error {
	return s.withTx(func(tx *sql.Tx) error {
		if !fullMCPChat(tx, uid, id, session) {
			return ErrNotFound
		}
		t, err := terminalForArchive(tx, uid, session)
		if err != nil {
			return err
		}
		if t.WorktreePath != "" || t.State.ReservesQuota() {
			return ErrTerminalConflict
		}
		return archiveTerminalTx(tx, uid, session)
	})
}

func terminalForArchive(tx *sql.Tx, uid int64, session string) (TerminalSession, error) {
	return readTerminal(tx.QueryRow(`SELECT `+terminalSessionCols+` FROM terminal_sessions WHERE id=? AND user_id=?`, session, uid))
}
