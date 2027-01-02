package store

import (
	"database/sql"
	"errors"
	"strings"
)

// MCPConnection stores only a credential hash; its secret is returned once by the API.
type MCPConnection struct {
	YoloPermission string `json:"yoloPermission"`
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Scope          string `json:"scope"`
	Enabled        bool   `json:"enabled"`
	CreatedAt      int64  `json:"createdAt"`
	ExpiresAt      int64  `json:"expiresAt"`
	LastUsedAt     int64  `json:"lastUsedAt"`
	Kind           string `json:"kind"`
	// LastClient is the name a client gave about itself when it last connected, or "". Only MCPConnections and
	// MCPConnectionFor fill it.
	LastClient string `json:"lastClient"`
	// ApproveMerges lets the connection approve a Factory pipeline's merge. It is off until its owner allows it.
	ApproveMerges bool `json:"approveMerges"`
	// ChooseCrew lets the connection's work orders choose the crew of a Factory outcome it starts. It is off until its owner allows it.
	ChooseCrew bool `json:"chooseCrew"`
	// FactoryDecisions lets the connection answer a stage agent's approval or question and decide a delivery review. It is off until its owner allows it.
	FactoryDecisions bool `json:"factoryDecisions"`
	// ControlFactory lets the connection start Factory outcomes and run them in Gaffer's place. It is off until its owner allows it.
	ControlFactory bool `json:"controlFactory"`
	// StopWorkers lets the connection end the running session of a Factory pipeline nothing follows. It is off until its owner allows it.
	StopWorkers bool `json:"stopWorkers"`
	// RevokedAt is when the connection was revoked, or 0. Only MCPConnectionFor fills it.
	RevokedAt int64 `json:"-"`
	// SessionID is the terminal session a connection of kind "session" was made for. It reads two skill tools only,
	// and only while that session is starting or running.
	SessionID string `json:"-"`
}

// MCPSessionKind is the kind of connection reet makes for one Factory stage's chat: read only, two skill tools,
// ending with its session and after SessionMCPLifetime. It is never listed under Account → MCP access and cannot be
// changed there.
const MCPSessionKind = "session"

// SessionMCPLifetime is the longest a session connection lasts, however long its session runs.
const SessionMCPLifetime = 24 * 60 * 60 * 1000

func (s *Store) migrateMCP() error {
	for _, stmt := range []string{
		`CREATE TABLE IF NOT EXISTS mcp_access (user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE, enabled INTEGER NOT NULL DEFAULT 0, browser_enabled INTEGER NOT NULL DEFAULT 0, browser_scope TEXT NOT NULL DEFAULT 'read')`,
		`CREATE TABLE IF NOT EXISTS mcp_connections (
		 id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		 name TEXT NOT NULL, hash TEXT NOT NULL UNIQUE, scope TEXT NOT NULL CHECK(scope IN ('read','write')), kind TEXT NOT NULL DEFAULT 'bearer',
		 enabled INTEGER NOT NULL DEFAULT 1, created_at INTEGER NOT NULL, expires_at INTEGER NOT NULL,
		 last_used_at INTEGER NOT NULL DEFAULT 0, revoked_at INTEGER NOT NULL DEFAULT 0, approve_merges INTEGER NOT NULL DEFAULT 0, choose_crew INTEGER NOT NULL DEFAULT 0, factory_decisions INTEGER NOT NULL DEFAULT 0, control_factory INTEGER NOT NULL DEFAULT 0, last_client TEXT NOT NULL DEFAULT '')`,
		`CREATE INDEX IF NOT EXISTS idx_mcp_connections_user ON mcp_connections(user_id)`,
	} {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	// Add columns for installations that first enabled the bearer-token bridge.
	for _, c := range []struct{ table, ddl string }{{"mcp_access", "browser_enabled INTEGER NOT NULL DEFAULT 0"}, {"mcp_access", "browser_scope TEXT NOT NULL DEFAULT 'read'"}, {"mcp_connections", "yolo_permission TEXT NOT NULL DEFAULT 'off'"}, {"mcp_connections", "kind TEXT NOT NULL DEFAULT 'bearer'"}, {"mcp_connections", "approve_merges INTEGER NOT NULL DEFAULT 0"}, {"mcp_connections", "choose_crew INTEGER NOT NULL DEFAULT 0"}, {"mcp_connections", "factory_decisions INTEGER NOT NULL DEFAULT 0"}, {"mcp_connections", "control_factory INTEGER NOT NULL DEFAULT 0"}, {"mcp_connections", "session_id TEXT NOT NULL DEFAULT ''"}, {"mcp_connections", "last_client TEXT NOT NULL DEFAULT ''"}, {"mcp_access", "approve_merges INTEGER NOT NULL DEFAULT 0"}, {"mcp_access", "choose_crew INTEGER NOT NULL DEFAULT 0"}, {"mcp_access", "factory_decisions INTEGER NOT NULL DEFAULT 0"}, {"mcp_access", "control_factory INTEGER NOT NULL DEFAULT 0"}, {"mcp_access", "stop_workers INTEGER NOT NULL DEFAULT 0"}} {
		ok, err := hasColumn(s.db, c.table, strings.Fields(c.ddl)[0])
		if err != nil {
			return err
		}
		if !ok {
			if _, err := s.db.Exec(`ALTER TABLE ` + c.table + ` ADD COLUMN ` + c.ddl); err != nil {
				return err
			}
			// This must come after the connection columns it reads, hence last in the list.
			// The Factory switches moved from each connection to the account. An account keeps one only when every
			// live management connection had it, so nothing gains power in the move. stop_workers was only ever the
			// account's, so it starts off.
			if c.table == "mcp_access" && c.ddl != "browser_enabled INTEGER NOT NULL DEFAULT 0" && !strings.HasPrefix(c.ddl, "browser_scope") && !strings.HasPrefix(c.ddl, "stop_workers") {
				col := strings.Fields(c.ddl)[0]
				if _, err := s.db.Exec(`UPDATE mcp_access SET ` + col + `=COALESCE((SELECT COUNT(*)>0 AND MIN(c.` + col + `)=1 FROM mcp_connections c WHERE c.user_id=mcp_access.user_id AND c.revoked_at=0 AND c.kind<>'session' AND c.scope='write'),0)`); err != nil {
					return err
				}
			}
		}
	}
	return s.migrateMCPOAuth()
}

func (s *Store) MCPEnabled(userID int64) (bool, error) {
	var enabled bool
	err := s.db.QueryRow(`SELECT enabled FROM mcp_access WHERE user_id=?`, userID).Scan(&enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return enabled, err
}

func (s *Store) SetMCPEnabled(userID int64, enabled bool) error {
	return setMCPEnabled(s.db, userID, enabled)
}

func setMCPEnabled(db execer, userID int64, enabled bool) error {
	_, err := db.Exec(`INSERT INTO mcp_access(user_id,enabled) VALUES(?,?) ON CONFLICT(user_id) DO UPDATE SET enabled=excluded.enabled`, userID, enabled)
	return err
}

func validMCP(name, scope string, expiresAt int64) error {
	if strings.TrimSpace(name) == "" || len(name) > 100 {
		return errors.New("connection name must be 1–100 characters")
	}
	if scope != "read" && scope != "write" {
		return errors.New("scope must be read or write")
	}
	if expiresAt <= now() || expiresAt > now()+366*24*60*60*1000 {
		return errors.New("expiry must be within the next 365 days")
	}
	return nil
}

func (s *Store) CreateMCPConnection(userID int64, name, scope, hash string, expiresAt int64) (MCPConnection, error) {
	return s.CreateMCPConnectionOfKind(userID, "bearer", name, scope, hash, expiresAt)
}

// CreateMCPConnectionOfKind makes a bearer connection ("bearer") or one for a Factory stage's chat (MCPSessionKind),
// which is read only, ends within SessionMCPLifetime and works only once BindMCPConnectionSession names its session.
func (s *Store) CreateMCPConnectionOfKind(userID int64, kind, name, scope, hash string, expiresAt int64) (MCPConnection, error) {
	return s.createMCPConnection(userID, kind, name, scope, hash, expiresAt, "off")
}

func (s *Store) CreateMCPWithPermission(userID int64, name, scope, hash string, expiresAt int64, yoloPermission string) (MCPConnection, error) {
	return s.createMCPConnection(userID, "bearer", name, scope, hash, expiresAt, yoloPermission)
}

func (s *Store) createMCPConnection(userID int64, kind, name, scope, hash string, expiresAt int64, yoloPermission string) (MCPConnection, error) {
	name = strings.TrimSpace(name)
	if yoloPermission == "" {
		yoloPermission = "off"
	}
	if yoloPermission != "off" && (scope != "write" || kind != "bearer" || (yoloPermission != "ask" && yoloPermission != "allow" && yoloPermission != "full")) {
		return MCPConnection{}, ErrNotFound
	}
	if err := validMCP(name, scope, expiresAt); err != nil {
		return MCPConnection{}, err
	}
	switch kind {
	case "bearer":
	case MCPSessionKind:
		if scope != "read" || expiresAt > now()+SessionMCPLifetime {
			return MCPConnection{}, errors.New("a session connection is read only and lasts at most 24 hours")
		}
	default:
		return MCPConnection{}, errors.New("unknown connection kind")
	}
	c := MCPConnection{YoloPermission: yoloPermission, Name: name, Scope: scope, Kind: kind, Enabled: true, CreatedAt: now(), ExpiresAt: expiresAt}
	res, err := s.db.Exec(`INSERT INTO mcp_connections(user_id,name,hash,scope,kind,created_at,expires_at,yolo_permission) VALUES(?,?,?,?,?,?,?,?)`, userID, name, hash, scope, kind, c.CreatedAt, expiresAt, yoloPermission)
	if err != nil {
		return c, err
	}
	c.ID, err = res.LastInsertId()
	return c.withFactoryClamp(), err
}

// BindMCPConnectionSession names the terminal session a session connection was made for. It is set once.
func (s *Store) BindMCPConnectionSession(userID, id int64, sessionID string) error {
	if sessionID == "" {
		return errors.New("a session connection needs its session")
	}
	res, err := s.db.Exec(`UPDATE mcp_connections SET session_id=? WHERE id=? AND user_id=? AND kind='session' AND session_id='' AND revoked_at=0`, sessionID, id, userID)
	return mcpChanged(res, err)
}

// MCPConnections lists the account's own connections. A session connection is reet's, made for one stage's chat,
// and is not listed.
func (s *Store) MCPConnections(userID int64) ([]MCPConnection, error) {
	rows, err := s.db.Query(`SELECT c.id,c.name,c.scope,c.enabled,c.created_at,c.expires_at,c.last_used_at,c.kind,c.last_client,c.yolo_permission,COALESCE(a.approve_merges,0),COALESCE(a.choose_crew,0),COALESCE(a.factory_decisions,0),COALESCE(a.control_factory,0),COALESCE(a.stop_workers,0) FROM mcp_connections c LEFT JOIN mcp_access a ON a.user_id=c.user_id WHERE c.user_id=? AND c.revoked_at=0 AND c.kind<>'session' ORDER BY c.created_at DESC,c.id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MCPConnection{}
	for rows.Next() {
		var c MCPConnection
		if err := rows.Scan(&c.ID, &c.Name, &c.Scope, &c.Enabled, &c.CreatedAt, &c.ExpiresAt, &c.LastUsedAt, &c.Kind, &c.LastClient, &c.YoloPermission, &c.ApproveMerges, &c.ChooseCrew, &c.FactoryDecisions, &c.ControlFactory, &c.StopWorkers); err != nil {
			return nil, err
		}
		out = append(out, c.withFactoryClamp())
	}
	return out, rows.Err()
}

func (s *Store) UpdateMCPConnection(userID, id int64, name, scope string, enabled bool, expiresAt int64) error {
	return s.UpdateMCPWithPermission(userID, id, name, scope, enabled, expiresAt, nil)
}

func (s *Store) UpdateMCPWithPermission(userID, id int64, name, scope string, enabled bool, expiresAt int64, yoloPermission *string) error {
	// Pausing an expired credential is still allowed; callers only extend expiry explicitly.
	validName := strings.TrimSpace(name) != "" && len(name) <= 100
	validScope := scope == "read" || scope == "write"
	if !validName || !validScope || (yoloPermission != nil && *yoloPermission != "off" && (*yoloPermission != "ask" && *yoloPermission != "allow" && *yoloPermission != "full" || scope != "write")) {
		return errors.New("invalid connection name or scope")
	}
	res, err := s.db.Exec(`UPDATE mcp_connections SET name=?,scope=?,enabled=?,expires_at=?,yolo_permission=CASE WHEN ?='write' THEN COALESCE(?,yolo_permission) ELSE 'off' END WHERE id=? AND user_id=? AND revoked_at=0 AND kind<>'session'`, strings.TrimSpace(name), scope, enabled, expiresAt, scope, yoloPermission, id, userID)
	return mcpChanged(res, err)
}

// SetMCPConnectionClient records the client that last connected. It is best effort: a caller does not fail a
// connection because this could not be written.
func (s *Store) SetMCPConnectionClient(userID, id int64, client string) error {
	_, err := s.db.Exec(`UPDATE mcp_connections SET last_client=? WHERE id=? AND user_id=? AND revoked_at=0`, client, id, userID)
	return err
}

// FactoryAccess is what the account lets its management connections do in the Factory. Every one of them gets the
// same, so there is nothing to set per connection; each is off until the owner allows it.
type FactoryAccess struct {
	ApproveMerges    bool `json:"approveMerges"`
	ChooseCrew       bool `json:"chooseCrew"`
	FactoryDecisions bool `json:"factoryDecisions"`
	ControlFactory   bool `json:"controlFactory"`
	StopWorkers      bool `json:"stopWorkers"`
}

func (s *Store) MCPFactoryAccess(userID int64) (FactoryAccess, error) {
	var f FactoryAccess
	err := s.db.QueryRow(`SELECT approve_merges,choose_crew,factory_decisions,control_factory,stop_workers FROM mcp_access WHERE user_id=?`, userID).Scan(&f.ApproveMerges, &f.ChooseCrew, &f.FactoryDecisions, &f.ControlFactory, &f.StopWorkers)
	if errors.Is(err, sql.ErrNoRows) {
		return f, nil
	}
	return f, err
}

func (s *Store) SetMCPFactoryAccess(userID int64, f FactoryAccess) error {
	return setMCPFactoryAccess(s.db, userID, f)
}

func setMCPFactoryAccess(db execer, userID int64, f FactoryAccess) error {
	_, err := db.Exec(`INSERT INTO mcp_access(user_id,approve_merges,choose_crew,factory_decisions,control_factory,stop_workers) VALUES(?,?,?,?,?,?) ON CONFLICT(user_id) DO UPDATE SET approve_merges=excluded.approve_merges,choose_crew=excluded.choose_crew,factory_decisions=excluded.factory_decisions,control_factory=excluded.control_factory,stop_workers=excluded.stop_workers`, userID, f.ApproveMerges, f.ChooseCrew, f.FactoryDecisions, f.ControlFactory, f.StopWorkers)
	return err
}

// FullControl is a separate owner opt-in. Existing "allow" grants remain session-only.
func (c MCPConnection) FullControl() bool {
	return c.ID > 0 && (c.Kind == "oauth" || c.Kind == "bearer") && c.Scope == "write" && c.YoloPermission == "full"
}

// withFactoryClamp keeps the account's Factory access only on a management connection that is not reet's own session one.
func (c MCPConnection) withFactoryClamp() MCPConnection {
	if c.Scope != "write" || c.Kind == "session" {
		c.YoloPermission = "off"
		c.ApproveMerges, c.ChooseCrew, c.FactoryDecisions, c.ControlFactory, c.StopWorkers = false, false, false, false, false
	} else if c.FullControl() {
		c.ApproveMerges, c.ChooseCrew, c.FactoryDecisions, c.ControlFactory, c.StopWorkers = true, true, true, true, true
	}
	return c
}

// MCPConnectionFor reads one of the account's connections by id, revoked and session ones included, so a caller can tell a revoked one by RevokedAt.
func (s *Store) MCPConnectionFor(userID, id int64) (MCPConnection, error) {
	var c MCPConnection
	err := s.db.QueryRow(`SELECT c.id,c.name,c.scope,c.enabled,c.created_at,c.expires_at,c.last_used_at,c.kind,c.last_client,c.yolo_permission,COALESCE(a.approve_merges,0),COALESCE(a.choose_crew,0),COALESCE(a.factory_decisions,0),COALESCE(a.control_factory,0),COALESCE(a.stop_workers,0),c.revoked_at FROM mcp_connections c LEFT JOIN mcp_access a ON a.user_id=c.user_id WHERE c.id=? AND c.user_id=?`, id, userID).
		Scan(&c.ID, &c.Name, &c.Scope, &c.Enabled, &c.CreatedAt, &c.ExpiresAt, &c.LastUsedAt, &c.Kind, &c.LastClient, &c.YoloPermission, &c.ApproveMerges, &c.ChooseCrew, &c.FactoryDecisions, &c.ControlFactory, &c.StopWorkers, &c.RevokedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNotFound
	}
	return c.withFactoryClamp(), err
}

func (s *Store) RotateMCPConnection(userID, id int64, hash string) error {
	res, err := s.db.Exec(`UPDATE mcp_connections SET hash=? WHERE id=? AND user_id=? AND revoked_at=0 AND kind<>'session'`, hash, id, userID)
	return mcpChanged(res, err)
}

func (s *Store) RevokeMCPConnection(userID, id int64) error {
	res, err := s.db.Exec(`UPDATE mcp_connections SET revoked_at=? WHERE id=? AND user_id=? AND revoked_at=0`, now(), id, userID)
	return mcpChanged(res, err)
}

func (s *Store) RevokeMCPConnections(userID int64) error {
	_, err := s.db.Exec(`UPDATE mcp_connections SET revoked_at=? WHERE user_id=? AND revoked_at=0`, now(), userID)
	return err
}

func mcpChanged(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}

// MCPUser checks current account, master switch, connection state and expiry on every request.
func (s *Store) MCPUser(hash string, at int64) (User, MCPConnection, bool, error) {
	return s.MCPUserFor(hash, at, "")
}

// mcpUserSQL starts from the connections the hash can name, both found by their unique indexes. The OR of the three
// kinds below cannot use one, so without c.id IN (...) every MCP request reads every connection ever made, revoked
// ones included, and each Factory stage's session leaves one behind.
const mcpUserSQL = `SELECT u.id,u.email,u.name,u.role,u.disabled_at,c.id,c.name,
	 CASE WHEN c.kind='oauth' AND (SELECT scope FROM mcp_oauth_access WHERE hash=? AND connection_id=c.id)='read' THEN 'read' ELSE c.scope END,
	 c.enabled,c.created_at,c.expires_at,c.last_used_at,c.kind,c.last_client,c.yolo_permission,a.approve_merges,a.choose_crew,a.factory_decisions,a.control_factory,a.stop_workers
	 FROM mcp_connections c JOIN users u ON u.id=c.user_id JOIN mcp_access a ON a.user_id=u.id
	 WHERE c.id IN (SELECT id FROM mcp_connections WHERE hash=? UNION ALL SELECT connection_id FROM mcp_oauth_access WHERE hash=?)
	 AND ((c.kind='bearer' AND c.hash=?) OR (c.kind='session' AND c.hash=? AND c.scope='read' AND EXISTS (SELECT 1 FROM terminal_sessions t WHERE t.id=c.session_id AND t.user_id=c.user_id AND t.state IN ('creating','running'))) OR EXISTS (SELECT 1 FROM mcp_oauth_access t WHERE t.connection_id=c.id AND t.hash=? AND t.expires_at>? AND (?='' OR t.resource=?)))
	 AND c.revoked_at=0 AND c.enabled=1 AND c.expires_at>? AND a.enabled=1 AND u.disabled_at=0`

func (s *Store) MCPUserFor(hash string, at int64, resource string) (User, MCPConnection, bool, error) {
	var u User
	var c MCPConnection
	err := s.db.QueryRow(mcpUserSQL, hash, hash, hash, hash, hash, hash, at, resource, resource, at).
		Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.DisabledAt, &c.ID, &c.Name, &c.Scope, &c.Enabled, &c.CreatedAt, &c.ExpiresAt, &c.LastUsedAt, &c.Kind, &c.LastClient, &c.YoloPermission, &c.ApproveMerges, &c.ChooseCrew, &c.FactoryDecisions, &c.ControlFactory, &c.StopWorkers)
	if errors.Is(err, sql.ErrNoRows) {
		return u, c, false, nil
	}
	if err != nil {
		return u, c, false, err
	}
	_, err = s.db.Exec(`UPDATE mcp_connections SET last_used_at=? WHERE id=?`, at, c.ID)
	return u, c.withFactoryClamp(), err == nil, err
}

func (s *Store) MCPBrowser(userID int64) (bool, string, error) {
	var enabled bool
	var scope string
	err := s.db.QueryRow(`SELECT browser_enabled,browser_scope FROM mcp_access WHERE user_id=?`, userID).Scan(&enabled, &scope)
	if errors.Is(err, sql.ErrNoRows) {
		return false, "read", nil
	}
	return enabled, scope, err
}

// SaveMCPSettings saves the browser's access with, when they are given, the master switch and the Factory access: all of
// them or none.
func (s *Store) SaveMCPSettings(userID int64, browser bool, scope string, enabled *bool, factory *FactoryAccess) error {
	if scope != "read" && scope != "write" {
		return errors.New("scope must be read or write")
	}
	return s.withTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO mcp_access(user_id,browser_enabled,browser_scope) VALUES(?,?,?) ON CONFLICT(user_id) DO UPDATE SET browser_enabled=excluded.browser_enabled,browser_scope=excluded.browser_scope`, userID, browser, scope); err != nil {
			return err
		}
		if enabled != nil {
			if err := setMCPEnabled(tx, userID, *enabled); err != nil {
				return err
			}
		}
		if factory != nil {
			return setMCPFactoryAccess(tx, userID, *factory)
		}
		return nil
	})
}

// MCPYoloPermissionFor rechecks the connection after any wait for a clone or VM.
// Switching a live chat also requires the creator record and a current messaging grant.
func (s *Store) MCPYoloPermissionFor(uid, id int64, session string) (string, error) {
	if session != "" && s.FullMCPChat(uid, id, session) {
		return "full", nil
	}
	var mode string
	err := s.db.QueryRow(`SELECT c.yolo_permission FROM mcp_connections c
 JOIN users u ON u.id=c.user_id JOIN mcp_access a ON a.user_id=c.user_id
 WHERE c.user_id=? AND c.id=? AND c.kind IN ('oauth','bearer') AND c.scope='write'
 AND u.role<>'viewer' AND u.disabled_at=0 AND a.enabled=1 AND c.enabled=1 AND c.revoked_at=0 AND c.expires_at>?
 AND (?='' OR EXISTS (SELECT 1 FROM mcp_started_sessions m JOIN worker_message_grants w ON w.session_id=m.session_id
 WHERE m.connection_id=c.id AND m.session_id=? AND w.user_id=c.user_id AND w.kind='mcp'
 AND w.subject=CAST(c.id AS TEXT) AND w.enabled=1))`, uid, id, now(), session, session).Scan(&mode)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return mode, err
}
