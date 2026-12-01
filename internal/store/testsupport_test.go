package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/desk"
	_ "modernc.org/sqlite"
)

// TagMany adds and removes tags across many skills in one transaction.
func (s *Store) TagMany(ids []string, add []string, remove []int64) (int, error) {
	return s.TagManyFor(0, ids, add, remove)
}

// ExportSnapshot returns skills and optionally the local event history.
func (s *Store) ExportSnapshot(includeEvents bool) (Snapshot, error) {
	skills, err := s.Export()
	if err != nil {
		return Snapshot{}, err
	}
	snap := Snapshot{Version: 2, ExportedAt: now(), Skills: skills}
	if includeEvents {
		events, err := s.ListEvents(0, "")
		if err != nil {
			return Snapshot{}, err
		}
		snap.Events = events
	}
	return snap, nil
}

func (s *Store) RecordEnvironment(skillID, host, agent, project, path, sourcePath string) error {
	if strings.TrimSpace(host) == "" || strings.TrimSpace(agent) == "" {
		return nil
	}
	t := now()
	id := EnvironmentID(host, agent, project)
	if err := s.TouchEnvironment(host, agent, project, path); err != nil {
		return err
	}
	if sourcePath == "" {
		sourcePath = path
	}
	_, err := s.db.Exec(`INSERT INTO skill_envs(skill_id,env_id,installed_at,last_seen,source_path)
		VALUES(?,?,?,?,?)
		ON CONFLICT(skill_id,env_id) DO UPDATE SET last_seen=excluded.last_seen, source_path=excluded.source_path`,
		skillID, id, t, t, sourcePath)
	return err
}

func (s *Store) ListEnvironments() ([]Environment, error) {
	rows, err := s.db.Query(`SELECT e.id,e.name,e.kind,e.agent,e.host,e.path,e.first_seen,e.last_seen,COUNT(se.skill_id)
		FROM environments e LEFT JOIN skill_envs se ON se.env_id=e.id
		GROUP BY e.id ORDER BY lower(e.name)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Environment{}
	for rows.Next() {
		var e Environment
		if err := rows.Scan(&e.ID, &e.Name, &e.Kind, &e.Agent, &e.Host, &e.Path, &e.FirstSeen, &e.LastSeen, &e.SkillCount); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) PruneEnvironment(envID string, keep []string) (int64, error) {
	if len(keep) == 0 {
		res, err := s.db.Exec(`DELETE FROM skill_envs WHERE env_id=?`, envID)
		if err != nil {
			return 0, err
		}
		return res.RowsAffected()
	}
	args := []any{envID}
	for _, id := range keep {
		args = append(args, id)
	}
	res, err := s.db.Exec(`DELETE FROM skill_envs WHERE env_id=? AND skill_id NOT IN (`+placeholders(len(keep))+`)`, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) ListTags() ([]Tag, error) {
	rows, err := s.db.Query(`SELECT t.id,t.name,COUNT(st.skill_id)
		FROM tags t LEFT JOIN skill_tags st ON st.tag_id=t.id AND st.hidden=0
		GROUP BY t.id ORDER BY lower(t.name)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Tag{}
	for rows.Next() {
		var t Tag
		if err := rows.Scan(&t.ID, &t.Name, &t.Count); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) AddSkillTags(skillID string, names []string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		tagID, err := upsertTagTx(tx, name)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO skill_tags(user_id,skill_id,tag_id,source,hidden) VALUES(0,?,?,'user',0)
			ON CONFLICT(user_id,skill_id,tag_id) DO UPDATE SET source='user', hidden=0`, skillID, tagID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) RemoveSkillTag(skillID string, tagID int64) error {
	return s.RemoveSkillTagFor(0, skillID, tagID)
}

// RestoreSnapshot restores skills; local history is not rewritten. An older
// export's ignore list is not restored: the list is gone.
func (s *Store) RestoreSnapshot(snapshot Snapshot) error {
	return s.withTx(func(tx *sql.Tx) error { return restoreSkills(tx, snapshot.Skills) })
}

// UpsertLocal records an installed skill whose skills.sh source is unknown.
func (s *Store) UpsertLocal(name string, f Patch) (Skill, error) {
	return s.upsert("local/"+name, "local", name, "local", "", name, f)
}

// DeskPaneForSession says which desk and pane hold a session.
func (s *Store) DeskPaneForSession(uid int64, session string) (deskID, pane string, ok bool, err error) {
	err = s.db.QueryRow(`SELECT ds.desk_id,ds.pane_id FROM desk_sessions ds JOIN desks d ON d.id=ds.desk_id AND d.user_id=ds.user_id WHERE ds.user_id=? AND ds.session_id=? AND d.schema<=?`, uid, session, desk.Schema).Scan(&deskID, &pane)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	return deskID, pane, true, nil
}

// ProjectMayHaveWorktrees reports whether any run of uid's Project, however
// old, recorded a worktree for a member. It cannot say whether the worktree is
// still on the machine.
func (s *Store) ProjectMayHaveWorktrees(uid int64, id string) (bool, error) {
	var has bool
	err := s.withTx(func(tx *sql.Tx) error {
		var one int
		if err := tx.QueryRow(`SELECT 1 FROM projects WHERE id=? AND user_id=?`, id, uid).Scan(&one); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrProjectNotFound
			}
			return err
		}
		return tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM project_runs r JOIN project_run_members m ON m.run_id=r.id AND m.user_id=r.user_id
			WHERE r.user_id=? AND r.project_id=? AND m.worktree_path<>'')`, uid, id).Scan(&has)
	})
	return has, err
}

// StartRunFor is how a person starts a run. requestID (a terminal id: 16 to
// 128 letters, digits, - and _) makes it idempotent: the same id with the
// same members answers with the run it made (created false), the same id with
// other members is ErrRunRequestChanged. A new run is refused with
// ErrRunInProgress while any member of an earlier run of the Project is still
// pending, so two runs never race for the same folders.
func (s *Store) StartRunFor(uid int64, projectID, requestID string, positions []int) (Run, bool, error) {
	return s.StartRunAtFor(uid, projectID, requestID, 0, positions)
}

func (s *Store) saveRemoteHealthMinuteAt(uid int64, in RemoteHealthMinute, at time.Time) error {
	return s.saveRemoteHealthMinuteContext(context.Background(), uid, in, at)
}

// MarkUnsourcedSkillsFor records, on each Active skill with no content that
// nothing can supply, why it will not get any. It returns how many it marked.
func (s *Store) MarkUnsourcedSkillsFor(uid int64) (int, error) {
	_, unsourced, err := s.SkillCopyPlanFor(uid)
	if err != nil {
		return 0, err
	}
	return s.MarkSkillsUnsourcedFor(uid, unsourced)
}

// HostOnSkillsProtocolFor reports whether the machine named host, or a machine
// it is an alias of (compared without case), has an agent on
// CurrentSkillsProtocol or a newer one, as last recorded.
func (s *Store) HostOnSkillsProtocolFor(uid int64, host string) (bool, error) {
	host, err := s.ResolveMachineHostFor(uid, host)
	if err != nil {
		return false, err
	}
	var on bool
	err = s.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM sync_agents WHERE user_id=? AND host=? COLLATE NOCASE AND skills_protocol>=?)`, uid, host, CurrentSkillsProtocol).Scan(&on)
	return on, err
}

func (s *Store) AuthenticateSyncAgent(uid int64, id, secret, version string) (SyncAgent, error) {
	return s.AuthenticateSyncAgentBuild(uid, id, secret, version, "")
}

// UpdateStageKeys is the order the agent reports an update in. The controller
// refuses a stage it does not know, so a newer agent cannot write words an
// older controller would show as blank.
var UpdateStageKeys = []string{
	UpdateStageQueued,
	UpdateStageDownload,
	UpdateStageVerify,
	UpdateStagePreserve,
	UpdateStageReplace,
	UpdateStageRestart,
	UpdateStageCheck,
}

func (s *Store) Export() ([]Skill, error) {
	rows, err := s.db.Query(`SELECT ` + cols + ` FROM skills WHERE hidden=0 ORDER BY id`)
	if err != nil {
		return nil, err
	}
	out := []Skill{}
	for rows.Next() {
		k, err := scan(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, k)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	if err := s.attachMeta(out); err != nil {
		return nil, err
	}
	if err := s.attachHiddenTags(out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) TouchEnvironment(host, agent, project, path string) error {
	if strings.TrimSpace(host) == "" || strings.TrimSpace(agent) == "" {
		return nil
	}
	t := now()
	id := EnvironmentID(host, agent, project)
	name := EnvironmentName(host, agent, project)
	kind := "machine"
	if strings.TrimSpace(project) != "" {
		kind = "project"
	}
	_, err := s.db.Exec(`INSERT INTO environments(id,name,kind,agent,host,path,first_seen,last_seen)
		VALUES(?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET
			name=excluded.name, last_seen=excluded.last_seen,
			path=CASE WHEN environments.path='' THEN excluded.path ELSE environments.path END`,
		id, name, kind, agent, host, path, t, t)
	return err
}

func (s *Store) attachHiddenTags(skills []Skill) error {
	if len(skills) == 0 {
		return nil
	}
	index := make(map[string]int, len(skills))
	for i := range skills {
		index[skills[i].ID] = i
	}
	args := make([]any, 0, len(skills))
	for _, skill := range skills {
		args = append(args, skill.ID)
	}
	rows, err := s.read.Query(`SELECT st.skill_id,t.id,t.name,st.source
		FROM skill_tags st JOIN tags t ON t.id=st.tag_id
		WHERE st.hidden=1 AND st.skill_id IN (`+placeholders(len(skills))+`) ORDER BY lower(t.name)`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var skillID string
		var tag Tag
		if err := rows.Scan(&skillID, &tag.ID, &tag.Name, &tag.Source); err != nil {
			return err
		}
		tag.Hidden = true
		if i, ok := index[skillID]; ok {
			skills[i].HiddenTags = append(skills[i].HiddenTags, tag)
		}
	}
	return rows.Err()
}

// CanResumeACPSessionFor reports whether acpSessionID is the stored handle of
// one of this account's closed structured sessions on agentID. It stops a
// crafted resumeAcp from loading another project's OpenCode history.
func (s *Store) CanResumeACPSessionFor(uid int64, agentID, acpSessionID, dir string) (bool, error) {
	return s.CanResumeACPToolSessionFor(uid, agentID, "opencode", acpSessionID, dir)
}
