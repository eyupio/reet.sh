package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// ProjectVariable is what the controller knows of one of a project's variables. Its value is on the machine Host alone,
// which is where the project was when it was saved. SetAt is the caller's clock.
type ProjectVariable struct {
	ProjectID, Host, Name string
	Routes                []string
	Real                  bool
	SetAt                 int64
	Removing              bool // the machine has still to delete the value; no session gets it
}

func (s *Store) migrateProjectVariables() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS shared_vm_variables(
 user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 name TEXT NOT NULL,sealed TEXT NOT NULL,routes TEXT NOT NULL,real_value INTEGER NOT NULL,set_at INTEGER NOT NULL,
 PRIMARY KEY(user_id,name))`); err != nil {
		return err
	}
	// No foreign key to the project: a removal waits for its machine after the project's record has gone. The machine is
	// in the key so that one saved where a project has moved to leaves what the old machine has still to delete.
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS project_variables (
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		project_id TEXT NOT NULL, host TEXT NOT NULL, name TEXT NOT NULL,
		routes TEXT NOT NULL DEFAULT '[]',
		real_value INTEGER NOT NULL DEFAULT 0,
		set_at INTEGER NOT NULL,
		removing INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY(user_id,project_id,host,name))`)
	if err != nil {
		return err
	}
	// What a session was given, so that one that has an old value can be named once a variable is changed or removed. One
	// started again whose answer was lost may have either value, so it can have two of a name.
	_, err = s.db.Exec(`CREATE TABLE IF NOT EXISTS session_variables (
		session_id TEXT NOT NULL REFERENCES terminal_sessions(id) ON DELETE CASCADE,
		user_id INTEGER NOT NULL, project_id TEXT NOT NULL, name TEXT NOT NULL, set_at INTEGER NOT NULL,
		PRIMARY KEY(session_id,project_id,name,set_at))`)
	if err != nil {
		return err
	}
	if _, err = s.db.Exec(`CREATE INDEX IF NOT EXISTS session_variables_project ON session_variables(user_id,project_id)`); err != nil {
		return err
	}
	if err = s.migrateVMVariables(); err != nil {
		return err
	}
	// A controller from before this table removes and moves projects without marking what they leave.
	_, err = s.db.Exec(`UPDATE project_variables SET removing=1 WHERE removing=0
		AND project_id<>(? || host)
		AND NOT EXISTS(SELECT 1 FROM folder_projects p WHERE p.user_id=project_variables.user_id AND p.id=project_variables.project_id AND p.host=project_variables.host)`, terminalproto.SharedVMVarsPrefix)
	return err
}

// ProjectVariablesFor lists a project's variables by name, then machine: those being removed too, and those on a machine
// it has left. The live ones are on the machine it is on now and not Removing.
func (s *Store) ProjectVariablesFor(uid int64, projectID string) ([]ProjectVariable, error) {
	return s.projectVariables(`user_id=? AND project_id=?`, uid, projectID)
}

// PendingVariableRemovalsFor lists what the machine host has still to delete, of projects that have gone too.
func (s *Store) PendingVariableRemovalsFor(uid int64, host string) ([]ProjectVariable, error) {
	return s.projectVariables(`user_id=? AND host=? AND removing=1`, uid, host)
}

// VariableRemovalMachines is each account's machines that have still a variable to delete.
func (s *Store) VariableRemovalMachines() (map[int64][]string, error) {
	rows, err := s.db.Query(`SELECT DISTINCT user_id,host FROM project_variables WHERE removing=1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]string{}
	for rows.Next() {
		var uid int64
		var host string
		if err := rows.Scan(&uid, &host); err != nil {
			return nil, err
		}
		out[uid] = append(out[uid], host)
	}
	return out, rows.Err()
}

func (s *Store) projectVariables(where string, args ...any) ([]ProjectVariable, error) {
	rows, err := s.db.Query(`SELECT project_id,host,name,routes,real_value,set_at,removing FROM project_variables WHERE `+where+` ORDER BY project_id,name,host`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ProjectVariable{}
	for rows.Next() {
		var v ProjectVariable
		var routes string
		if err := rows.Scan(&v.ProjectID, &v.Host, &v.Name, &routes, &v.Real, &v.SetAt, &v.Removing); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(routes), &v.Routes); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// SaveProjectVariableFor records a variable its machine has saved, in place of that machine's one of the same name,
// which is no longer being removed. Another machine's stays as it is. Where the project has gone or moved since, the
// machine has still to delete it.
func (s *Store) SaveProjectVariableFor(uid int64, v ProjectVariable) error {
	if v.ProjectID == "" || v.Host == "" || v.Name == "" {
		return errors.New("a project's variable needs its project, machine and name")
	}
	routes, err := json.Marshal(v.Routes)
	if err != nil {
		return err
	}
	return s.withTx(func(tx *sql.Tx) error {
		if err := variableIsBackTx(tx, uid, v); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO project_variables(user_id,project_id,host,name,routes,real_value,set_at,removing)
		VALUES(?1,?2,?3,?4,?5,?6,?7,NOT ?8 AND NOT EXISTS(SELECT 1 FROM folder_projects WHERE user_id=?1 AND id=?2 AND host=?3))
		ON CONFLICT(user_id,project_id,host,name) DO UPDATE SET routes=excluded.routes,real_value=excluded.real_value,set_at=excluded.set_at,removing=excluded.removing`,
			uid, v.ProjectID, v.Host, v.Name, string(routes), v.Real, v.SetAt, v.ProjectID == terminalproto.SharedVMVarsPrefix+v.Host)
		return err
	})
}

// OweProjectVariableRemovalFor records a variable that its machine may save without reet hearing of it, as one it has
// still to delete. Where that machine has one of the name on record already, live or not, that stays as it is, and added
// is false.
func (s *Store) OweProjectVariableRemovalFor(uid int64, v ProjectVariable) (added bool, err error) {
	res, err := s.db.Exec(`INSERT INTO project_variables(user_id,project_id,host,name,set_at,removing) VALUES(?,?,?,?,?,1)
		ON CONFLICT(user_id,project_id,host,name) DO NOTHING`, uid, v.ProjectID, v.Host, v.Name, v.SetAt)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// RemovingProjectVariablesFor marks a project's variable as one that the machine host has to delete. host "" is every
// machine, and name "" every variable. A project's removal, and its move to another machine, mark what they leave there.
func (s *Store) RemovingProjectVariablesFor(uid int64, projectID, host, name string) error {
	return removingProjectVariables(s.db, uid, projectID, host, name)
}

func removingProjectVariables(q interface {
	Exec(string, ...any) (sql.Result, error)
}, uid int64, projectID, host, name string) error {
	_, err := q.Exec(`UPDATE project_variables SET removing=1 WHERE user_id=?1 AND project_id=?2 AND (?3='' OR host=?3) AND (?4='' OR name=?4)`, uid, projectID, host, name)
	return err
}

// ForgetProjectVariableFor drops what the machine host says it has deleted: the variable, or with name "" all of the
// project's there. A machine answers for itself alone, so host is required.
// Only one still marked goes, so one saved again since the machine was asked stays. One saved and then removed again in
// that time is marked too, and would go: whoever sends a project's changes to its machine sends them one at a time.
func (s *Store) ForgetProjectVariableFor(uid int64, projectID, host, name string) error {
	if host == "" {
		return errors.New("a machine is needed to forget a project's variables")
	}
	_, err := s.db.Exec(`DELETE FROM project_variables WHERE user_id=?1 AND project_id=?2 AND host=?3 AND (?4='' OR name=?4) AND removing=1`, uid, projectID, host, name)
	return err
}

// recordSessionVariables keeps which of its project's variables a session starts with, those in names, and when each was
// set. One marked as being removed since they were looked up counts: the machine may still give it.
func recordSessionVariables(tx *sql.Tx, uid int64, host, sessionID, projectID, names string) error {
	_, err := tx.Exec(`INSERT INTO session_variables(session_id,user_id,project_id,name,set_at)
		SELECT ?,user_id,project_id,name,set_at FROM project_variables WHERE user_id=? AND project_id=? AND host=? AND instr(','||?||',',','||name||',')>0`, sessionID, uid, projectID, host, names)
	return err
}

// SessionStartingWithFor adds what a session is about to be started again with to what it is recorded as having: until its
// machine answers, it may have either. SessionStartedWithFor then takes given, which is what was added.
func (s *Store) SessionStartingWithFor(uid int64, host, sessionID, projectID, names string) (given []ProjectVariable, err error) {
	if projectID == "" {
		return nil, nil
	}
	all, err := s.projectVariables(`user_id=? AND project_id=? AND host=?`, uid, projectID, host)
	if err != nil {
		return nil, err
	}
	for _, v := range all {
		if slices.Contains(strings.Split(names, ","), v.Name) {
			given = append(given, v)
		}
	}
	return given, s.withTx(func(tx *sql.Tx) error { return addSessionVariables(tx, uid, sessionID, given) })
}

// SessionStartedWithFor records that a session started again has given and nothing from before.
func (s *Store) SessionStartedWithFor(uid int64, sessionID string, given []ProjectVariable) error {
	return s.withTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM session_variables WHERE session_id=? AND user_id=?`, sessionID, uid); err != nil {
			return err
		}
		return addSessionVariables(tx, uid, sessionID, given)
	})
}

func addSessionVariables(tx *sql.Tx, uid int64, sessionID string, given []ProjectVariable) error {
	for _, v := range given {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO session_variables(session_id,user_id,project_id,name,set_at) SELECT id,user_id,?,?,? FROM terminal_sessions WHERE id=? AND user_id=?`, v.ProjectID, v.Name, v.SetAt, sessionID, uid); err != nil {
			return err
		}
	}
	return nil
}

// StartVariables is what a start gets of its project's variables, in the words of a person: what Start an agent says before
// it, and the session's page after it. It has names and never a value, and nil is that there is nothing to say. Only the
// account's own browser is given one: it is in no session, start or event.
type StartVariables struct {
	Project string   `json:"project,omitempty"`
	Names   []string `json:"names,omitempty"` // none of them where its project has some that this start does not get
	Why     string   `json:"why,omitempty"`   // and why, where reet knows
	Refused string   `json:"refused,omitempty"`
	Doubt   string   `json:"doubt,omitempty"` // what reet cannot be sure of beside it; of a session's page it is as it is now, and not on record
}

// SaySessionVariablesFor records what a session's page says that it was given. It is as it was at that start, whatever has
// become of the project since.
func (s *Store) SaySessionVariablesFor(uid int64, sessionID string, said *StartVariables) error {
	text := ""
	if said != nil {
		b, err := json.Marshal(said)
		if err != nil {
			return err
		}
		text = string(b)
	}
	_, err := s.db.Exec(`UPDATE terminal_sessions SET variables_said=? WHERE id=? AND user_id=?`, text, sessionID, uid)
	return err
}

// SessionVariablesSaidFor is what SaySessionVariablesFor recorded, nil for a session of which nothing is on record. An
// unknown session and another account's answer alike, as TerminalPromptFor's do.
func (s *Store) SessionVariablesSaidFor(uid int64, sessionID string) (*StartVariables, error) {
	var text string
	// Keep the request snapshot private until a receipt or reconciliation confirms
	// the start. A later loss of a confirmed session preserves its history.
	err := s.db.QueryRow(`SELECT CASE WHEN EXISTS (
		SELECT 1 FROM terminal_operations o WHERE o.session_id=t.id AND o.user_id=t.user_id
		AND o.agent_id=t.agent_id AND o.kind='create' AND o.state='succeeded'
	) THEN t.variables_said ELSE '' END FROM terminal_sessions t
	WHERE t.id=? AND t.user_id=? AND EXISTS(SELECT 1 FROM users WHERE id=? AND disabled_at=0 AND role<>'viewer')`, sessionID, uid, uid).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrRemoteNotFound
	}
	if err != nil || text == "" {
		return nil, err
	}
	var said StartVariables
	if err := json.Unmarshal([]byte(text), &said); err != nil {
		return nil, err
	}
	return &said, nil
}

// SessionHolding is a session that runs with a value its project no longer has.
type SessionHolding struct{ ID, Title string }

// SessionsHoldingOldVariablesFor lists the live sessions that started with a variable of the project that has been
// replaced or removed since. One that only lacks a variable added since is not one.
func (s *Store) SessionsHoldingOldVariablesFor(uid int64, projectID string) ([]SessionHolding, error) {
	rows, err := s.db.Query(`SELECT t.id,t.title FROM terminal_sessions t WHERE t.user_id=?1 AND t.state IN ('creating','running','end_requested')
		AND EXISTS(SELECT 1 FROM session_variables h WHERE h.session_id=t.id AND h.user_id=?1 AND h.project_id=?2
			AND NOT EXISTS(SELECT 1 FROM project_variables v WHERE v.user_id=?1 AND v.project_id=?2 AND v.host=t.agent_id AND v.name=h.name AND v.set_at=h.set_at AND v.removing=0))
		ORDER BY t.created_at,t.id`, uid, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SessionHolding
	for rows.Next() {
		var h SessionHolding
		if err := rows.Scan(&h.ID, &h.Title); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// VariablesProjectFor is SessionProjectFor where that project has a variable to give, with the names of those it has, joined
// as a start carries them (terminalproto.ValidVarNames). Else both are "".
func (s *Store) VariablesProjectFor(uid int64, agent, projectID, dir string) (id, names string, err error) {
	id, err = s.SessionProjectFor(uid, agent, projectID, dir)
	if err != nil {
		return "", "", err
	}
	return s.withVariables(uid, agent, id)
}

// SessionProjectFor is the project whose variables a session in dir on the machine agent gets, "" for none. projectID
// is the project it is started for, which counts only where dir is that project's; with "" it is the deepest project
// that dir is in. In one of reet's worktrees it is a project saved inside the worktree, or the one whose sessions
// recorded it, whatever is saved now at the folder it was made from. Only with no project recorded is it the one at that
// folder, and only where that has been there, unchanged, since before the worktree was made: another may have moved away
// since. For the same reason a project that only holds that folder is not it, and never is one that holds the worktree.
//
// It does not ask WorkPlace.In, which is generous on purpose: No YOLO forbids, so a worktree of unknown origin is any
// project of its name there, and no folder is any home. Here a wrong match gives one project's secrets to another's
// agent, so what is not certain is none. An error is never none: the session must not start without them.
func (s *Store) SessionProjectFor(uid int64, agent, projectID, dir string) (string, error) {
	if dir == "" {
		return "", nil
	}
	dir = path.Clean(dir)
	projects, err := s.ListFolderProjectsFor(uid)
	if err != nil {
		return "", err
	}
	worktree, source, from, err := s.worktreeSource(uid, agent, dir)
	if err != nil {
		return "", err
	}
	var recorded []string // The project may have moved since, or be a folder within the repository.
	if worktree != "" {
		if recorded, err = s.worktreeVariables(uid, agent, worktree); err != nil {
			return "", err
		}
	}
	var own, made FolderProject // the deepest that holds dir, and that holds what its worktree was made from
	for _, p := range projects {
		if p.Host != agent || projectID != "" && p.ID != projectID {
			continue
		}
		// A project above a worktree, such as a home folder, says nothing of whose worktree it is.
		if inFolder(dir, p.Dir) && (worktree == "" || inFolder(p.Dir, worktree)) && len(p.Dir) > len(own.Dir) {
			own = p
		}
		switch {
		case len(recorded) > 0:
			if slices.Contains(recorded, p.ID) && (projectID != "" || len(recorded) == 1) {
				made = p
			}
		case source != "" && inFolder(source, p.Dir) && len(p.Dir) > len(made.Dir):
			made = p
		}
	}
	if len(recorded) == 0 && (made.UpdatedAt > from.at || !inFolder(made.Dir, from.given)) {
		made = FolderProject{}
	}
	if own.ID == "" {
		own = made
	}
	return own.ID, nil
}

// VariablesMissedFor reports whether a start that SessionProjectFor finds no certain project for looks like one of a
// project that has variables, so that a person can be told that it gets none. It gives none itself, so it may match as
// generously as No YOLO does.
func (s *Store) VariablesMissedFor(uid int64, agent, projectID, dir string) (bool, error) {
	id, err := s.SessionProjectFor(uid, agent, projectID, dir)
	if err != nil || id != "" {
		return false, err
	}
	have, err := s.projectsWithVariables(uid)
	if err != nil || len(have) == 0 {
		return false, err
	}
	p, err := s.noYoloAt(uid, have, agent, projectID, dir)
	return p != nil, err
}

// projectsWithVariables is the projects that have a variable to give on the machine they are on.
func (s *Store) projectsWithVariables(uid int64) ([]FolderProject, error) {
	projects, err := s.ListFolderProjectsFor(uid)
	if err != nil {
		return nil, err
	}
	vars, err := s.projectVariables(`user_id=? AND removing=0`, uid)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(projects, func(p FolderProject) bool {
		return !slices.ContainsFunc(vars, func(v ProjectVariable) bool { return v.ProjectID == p.ID && v.Host == p.Host })
	}), nil
}

// worktreeSource reads dir as one of reet's worktrees, or a folder in one: the worktree, and the folder that dir is a
// copy of in the repository it was made from, which from describes. worktree is "" for any other folder, and source is ""
// where reet has no certain record. A session's create that cannot be parsed is no record, not an error (WorktreeSourceDir).
func (s *Store) worktreeSource(uid int64, agent, dir string) (worktree, source string, from worktreeMade, err error) {
	home, in, found := strings.Cut(dir, "/.reet/worktrees/")
	if !found {
		return "", "", from, nil
	}
	at := append(strings.SplitN(in, "/", 4), "", "", "") // <project>/<repo>/<run>, and a folder within it
	worktree = path.Join(home, "/.reet/worktrees", at[0], at[1], at[2])
	from, _, err = s.worktreeSourceDir(uid, agent, at[1], at[2], worktree)
	if err != nil {
		return worktree, "", from, err
	}
	// A project run records the folder it was given, which may be within the repository.
	if source = repoFolder(from.repo, at[1]); source != "" {
		source = path.Join(source, at[3])
	}
	return worktree, source, from, nil
}

// worktreeVariables is the projects of the sessions given the worktree, each the one it was started for or else the one
// whose variables it got.
func (s *Store) worktreeVariables(uid int64, agent, worktree string) ([]string, error) {
	rows, err := s.db.Query(`SELECT DISTINCT COALESCE(t.project_id,CASE WHEN json_valid(o.parameters) THEN json_extract(o.parameters,'$.vars') END) AS given
		FROM terminal_sessions t LEFT JOIN terminal_operations o ON o.user_id=t.user_id AND o.agent_id=t.agent_id AND o.session_id=t.id AND o.kind='create'
		WHERE t.user_id=? AND t.agent_id=? AND t.worktree_path=? AND given IS NOT NULL`, uid, agent, worktree)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// VMProjectFor is the project whose variables a VM of the machine host gets, "" for none: the one it is made for, or with
// projectID "" the machine's only project of the repository repo ("owner/name").
// A second clone whose remote has not been read yet is not counted: until it is, nothing says that it is one.
func (s *Store) VMProjectFor(uid int64, host, projectID, repo string) (string, error) {
	if projectID == "" && repo == "" {
		return "", nil
	}
	projects, err := s.ListFolderProjectsFor(uid)
	if err != nil {
		return "", err
	}
	id := ""
	for _, p := range projects {
		if p.Host != host || projectID != "" && p.ID != projectID || projectID == "" && !strings.EqualFold(p.Repo(), repo) {
			continue
		}
		if id != "" {
			return "", nil // Two of one repository, whether or not both have variables.
		}
		id = p.ID
	}
	return id, nil
}

// VMVariablesMissedFor is VariablesMissedFor for a VM that VMProjectFor finds no certain project for.
func (s *Store) VMVariablesMissedFor(uid int64, host, projectID, repo string) (bool, error) {
	id, err := s.VMProjectFor(uid, host, projectID, repo)
	if err != nil || id != "" {
		return false, err
	}
	have, err := s.projectsWithVariables(uid)
	return slices.ContainsFunc(have, func(p FolderProject) bool {
		return projectID != "" && p.ID == projectID || projectID == "" && repo != "" && p.Host == host && strings.EqualFold(p.Repo(), repo)
	}), err
}

// VMVariablesProjectFor is VMProjectFor where that project has a variable to give, with the names of those it has as
// VariablesProjectFor gives them. Else both are "".
func (s *Store) VMVariablesProjectFor(uid int64, host, projectID, repo string) (project, names string, err error) {
	id, err := s.VMProjectFor(uid, host, projectID, repo)
	if err != nil {
		return "", "", err
	}
	return s.withVariables(uid, host, id)
}

// VMSourceFor is what agent, a VM, was made from: its host, and the project and repository it is on record as made for.
// All are "" for a machine.
func (s *Store) VMSourceFor(uid int64, agent string) (host, project, repo string, err error) {
	err = s.db.QueryRow(`SELECT parent_id,source_project_id,source_repo FROM sync_agents WHERE user_id=? AND id=? AND parent_id<>''`, uid, agent).Scan(&host, &project, &repo)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return host, project, repo, err
}

// VariablesOfVMFor is VMVariablesProjectFor of what agent, a VM, was made from, "" for a machine.
func (s *Store) VariablesOfVMFor(uid int64, agent string) (project, names string, err error) {
	host, source, repo, err := s.VMSourceFor(uid, agent)
	if err != nil {
		return "", "", err
	}
	return s.VMVariablesProjectFor(uid, host, source, repo)
}

// withVariables is projectID and the names of its variables on the machine host that are not being removed, or "" and ""
// where it has none.
func (s *Store) withVariables(uid int64, host, projectID string) (id, names string, err error) {
	vars, err := s.projectVariables(`user_id=? AND project_id=? AND host=? AND removing=0`, uid, projectID, host)
	if err != nil || len(vars) == 0 {
		return "", "", err
	}
	for _, v := range vars {
		names += "," + v.Name
	}
	return projectID, names[1:], nil
}
