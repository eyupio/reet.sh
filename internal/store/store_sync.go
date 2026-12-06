package store

import (
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/eyupio/reet.sh/internal/contentobs"
	"github.com/eyupio/reet.sh/internal/ref"
)

type MachineInfo struct {
	Host    string `json:"host"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
	Version string `json:"version"`
	Server  bool   `json:"server"`
}

type SyncEnvironment struct {
	Content *contentobs.Inventory `json:"content,omitempty"`
	Error   string                `json:"error,omitempty"`
	Environment
	ScannedAt int64       `json:"scannedAt"`
	Complete  bool        `json:"complete"`
	OS        string      `json:"os"`
	Arch      string      `json:"arch"`
	Version   string      `json:"version"`
	Skills    []SyncSkill `json:"skills"`
}

type SyncSkill struct {
	ItemID     string `json:"itemId,omitempty"`
	URL        string `json:"url,omitempty"`
	ID         string `json:"id"`
	Name       string `json:"name"`
	Slug       string `json:"slug"`
	Source     string `json:"source"`
	SourceType string `json:"sourceType"`
	// Problem says why an owned draft cannot be synced right now (for example
	// private storage is full). Such a candidate is listed but not installable.
	Problem string `json:"problem,omitempty"`
}

// Each inventory receives a fresh opaque generation, including after a scope
// is forgotten/recreated. Timestamps or per-row counters can revive old hashes.
func (s *Store) RecordInventoryFor(userID int64, envID string, complete bool, machine MachineInfo) error {
	_, err := s.db.Exec(`INSERT INTO environment_scans(env_id,scanned_at,complete,os,arch,version,inventory_revision)
 SELECT id,?,?,?,?,?,(random() & 9223372036854775807) FROM environments WHERE id=? AND user_id=?
 ON CONFLICT(env_id) DO UPDATE SET scanned_at=excluded.scanned_at,complete=excluded.complete,os=excluded.os,arch=excluded.arch,version=excluded.version,inventory_revision=excluded.inventory_revision`, now(), complete, machine.OS, machine.Arch, machine.Version, envID, userID)
	return err
}

func (s *Store) RegisterMachineFor(userID int64, info MachineInfo) error {
	canonical, err := s.ResolveMachineHostFor(userID, info.Host)
	if err != nil {
		return err
	}
	s.autoPruneServerEnvironments(userID)
	info.Host = canonical
	agent := "reet"
	if info.Server {
		agent = "reet-server"
	}
	if err := s.TouchEnvironmentFor(userID, info.Host, agent, "", ""); err != nil {
		return err
	}
	return s.RecordInventoryFor(userID, EnvironmentIDFor(userID, info.Host, agent, ""), false, info)
}

// SyncEnvironmentsFor lists a person's environments with their last scan,
// skills and observed content. It asks a fixed number of questions however
// many environments there are.
func (s *Store) SyncEnvironmentsFor(userID int64) ([]SyncEnvironment, error) {
	envs, err := s.ListEnvironmentsFor(userID)
	if err != nil {
		return nil, err
	}
	out := make([]SyncEnvironment, 0, len(envs))
	at := make(map[string]int, len(envs))
	for i, env := range envs {
		at[env.ID] = i
		out = append(out, SyncEnvironment{Environment: env, Skills: []SyncSkill{},
			Content: &contentobs.Inventory{State: "not_reported", Skills: []contentobs.Skill{}}})
	}
	if len(out) == 0 {
		return out, nil
	}
	// An environment removed or added between the questions is skipped: the
	// list above decides what is returned.
	if err := s.syncScans(userID, out, at); err != nil {
		return nil, err
	}
	if err := s.syncSkills(userID, out, at); err != nil {
		return nil, err
	}
	if err := s.syncContent(userID, out, at); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) syncScans(userID int64, out []SyncEnvironment, at map[string]int) error {
	rows, err := s.read.Query(`SELECT e.id,COALESCE(sc.scanned_at,0),COALESCE(sc.complete,0),COALESCE(sc.os,''),COALESCE(sc.arch,''),COALESCE(sc.version,''),COALESCE(se.error,'')
 FROM environments e LEFT JOIN environment_scans sc ON sc.env_id=e.id LEFT JOIN scan_errors se ON se.env_id=e.id WHERE e.user_id=?`, userID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var item SyncEnvironment
		if err := rows.Scan(&id, &item.ScannedAt, &item.Complete, &item.OS, &item.Arch, &item.Version, &item.Error); err != nil {
			return err
		}
		if i, ok := at[id]; ok {
			e := &out[i]
			e.ScannedAt, e.Complete, e.OS, e.Arch, e.Version, e.Error = item.ScannedAt, item.Complete, item.OS, item.Arch, item.Version, item.Error
		}
	}
	return rows.Err()
}

func (s *Store) syncSkills(userID int64, out []SyncEnvironment, at map[string]int) error {
	rows, err := s.read.Query(`SELECT se.env_id,s.id,s.name,s.slug,s.source,s.source_type,s.url FROM skills s JOIN skill_envs se ON se.skill_id=s.id JOIN environments e ON e.id=se.env_id WHERE e.user_id=? ORDER BY s.id`, userID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var item SyncSkill
		if err := rows.Scan(&id, &item.ID, &item.Name, &item.Slug, &item.Source, &item.SourceType, &item.URL); err != nil {
			return err
		}
		if i, ok := at[id]; ok {
			out[i].Skills = append(out[i].Skills, item)
		}
	}
	return rows.Err()
}

// syncContent is ContentObservationFor for every environment at once, and
// must read a row as that does.
func (s *Store) syncContent(userID int64, out []SyncEnvironment, at map[string]int) error {
	rows, err := s.read.Query(`SELECT e.id,o.inventory_revision,sc.inventory_revision,o.complete,sc.complete,a.paused,o.observed_at,o.received_at,o.skills FROM content_observation_scopes o JOIN sync_agents a ON a.id=o.agent_id AND a.user_id=o.user_id JOIN environments e ON e.user_id=a.user_id AND e.host=a.host COLLATE NOCASE AND e.agent=o.agent AND e.project=o.project JOIN environment_scans sc ON sc.env_id=e.id WHERE e.user_id=?`, userID)
	if err != nil {
		return err
	}
	defer rows.Close()
	t := now()
	for rows.Next() {
		var id, raw string
		var revision, current int64
		var complete, inventoryComplete, paused bool
		inv := &contentobs.Inventory{State: "not_reported", Skills: []contentobs.Skill{}}
		if err := rows.Scan(&id, &revision, &current, &complete, &inventoryComplete, &paused, &inv.ObservedAt, &inv.ReceivedAt, &raw); err != nil {
			return err
		}
		i, ok := at[id]
		if !ok || revision != current {
			continue
		}
		if err := json.Unmarshal([]byte(raw), &inv.Skills); err != nil {
			return err
		}
		inv.SchemaVersion = contentobs.Version
		inv.State = "observed"
		if !complete || !inventoryComplete {
			inv.State = "incomplete"
		}
		if t-inv.ReceivedAt > contentobs.FreshMillis {
			inv.State = "stale"
		}
		if paused {
			inv.State = "paused"
		}
		out[i].Content = inv
	}
	return rows.Err()
}

type environmentQuerier interface {
	Query(string, ...any) (*sql.Rows, error)
}

// SkillInstalledAsFor finds the skill on a person's shelf, from this source,
// that the skills CLI installs into folder when the catalogue knows it by
// another name. The CLI names the folder after the skill's own name
// ("UI/UX Design Review" becomes ui-ux-design-review) while the catalogue has
// its own slug (uiux-design-review), so a scan reports a folder the shelf does
// not know. It reports false when no skill, or more than one, fits.
func (s *Store) SkillInstalledAsFor(userID int64, source, folder string) (ref.Ref, bool, error) {
	rows, err := s.db.Query(`SELECT k.id,k.source,k.slug,k.source_type,k.url,k.name FROM skills k JOIN shelf sh ON sh.skill_id=k.id WHERE sh.user_id=? AND k.source=? AND k.slug<>? AND k.name<>'' AND k.name<>k.slug`, userID, source, folder)
	if err != nil {
		return ref.Ref{}, false, err
	}
	defer rows.Close()
	var found []ref.Ref
	for rows.Next() {
		var r ref.Ref
		var name string
		if err := rows.Scan(&r.ID, &r.Source, &r.Slug, &r.SourceType, &r.URL, &name); err != nil {
			return ref.Ref{}, false, err
		}
		if ref.InstalledFolder(name) == folder {
			found = append(found, r)
		}
	}
	if err := rows.Err(); err != nil || len(found) != 1 {
		return ref.Ref{}, false, err
	}
	return found[0], true, nil
}

// ShelfSkillOfLibraryNameFor finds the library skill of that name by its one
// linked (non-local) shelf row, which is what a scan of a skill reet installed
// is a sighting of. ok is false when there is none or more than one.
func (s *Store) ShelfSkillOfLibraryNameFor(userID int64, name string) (ref.Ref, bool, error) {
	rows, err := s.db.Query(`SELECT k.id,k.source,k.slug,k.source_type,k.url FROM library_items i
 JOIN library_aliases a ON a.user_id=i.user_id AND a.item_id=i.id AND a.kind='shelf'
 JOIN shelf sh ON sh.user_id=a.user_id AND sh.skill_id=a.reference
 JOIN skills k ON k.id=a.reference
 WHERE i.user_id=? AND i.item_type=? AND i.deleted_at=0 AND lower(i.name)=lower(?) AND a.reference NOT LIKE 'local/%'`, userID, LibrarySkill, name)
	if err != nil {
		return ref.Ref{}, false, err
	}
	defer rows.Close()
	var found []ref.Ref
	for rows.Next() {
		var r ref.Ref
		if err := rows.Scan(&r.ID, &r.Source, &r.Slug, &r.SourceType, &r.URL); err != nil {
			return ref.Ref{}, false, err
		}
		found = append(found, r)
	}
	if err := rows.Err(); err != nil || len(found) != 1 {
		return ref.Ref{}, false, err
	}
	return found[0], true, nil
}

// DropLocalTwinSightingsFor removes this account's sightings of local/<name>
// on environments that also hold skillID, the sightings an earlier scan wrote
// for a skill reet installed. The twin's shelf row stays: deleting one can
// retire a library item, and with no sightings it shows nowhere.
func (s *Store) DropLocalTwinSightingsFor(userID int64, name, skillID string) error {
	_, err := s.db.Exec(`DELETE FROM skill_envs WHERE lower(skill_id)=lower(?) AND env_id IN (
 SELECT e.id FROM environments e JOIN skill_envs own ON own.env_id=e.id AND own.skill_id=? WHERE e.user_id=?)`,
		"local/"+name, skillID, userID)
	return err
}

func (s *Store) EnvironmentSkillsFor(userID int64, envID string) ([]SyncSkill, error) {
	return environmentSkills(s.db, userID, envID)
}
func environmentSkills(query environmentQuerier, userID int64, envID string) ([]SyncSkill, error) {
	rows, err := query.Query(`SELECT s.id,s.name,s.slug,s.source,s.source_type,s.url FROM skills s JOIN skill_envs se ON se.skill_id=s.id JOIN environments e ON e.id=se.env_id WHERE e.id=? AND e.user_id=? ORDER BY s.id`, envID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SyncSkill{}
	for rows.Next() {
		var item SyncSkill
		if err := rows.Scan(&item.ID, &item.Name, &item.Slug, &item.Source, &item.SourceType, &item.URL); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) ForgetEnvironmentFor(userID int64, id string) error {
	_, err := s.db.Exec(`DELETE FROM environments WHERE user_id=? AND id=?`, userID, id)
	return err
}

// Machine groups agent/project inventories under their user-scoped host alias.
// Existing environment IDs remain valid subgroup IDs for the scanner and sync CLI.
type Machine struct {
	Aliases    []string          `json:"aliases,omitempty"`
	Host       string            `json:"host"`
	Groups     []SyncEnvironment `json:"groups"`
	SkillCount int               `json:"skillCount"`
}

func GroupMachines(envs []SyncEnvironment) []Machine {
	out := []Machine{}
	index := map[string]int{}
	seen := map[string]map[string]bool{}
	for _, env := range envs {
		key := strings.ToLower(env.Host)
		i, ok := index[key]
		if !ok {
			i = len(out)
			index[key] = i
			out = append(out, Machine{Host: env.Host, Groups: []SyncEnvironment{}})
			seen[key] = map[string]bool{}
		}
		out[i].Groups = append(out[i].Groups, env)
		for _, skill := range env.Skills {
			seen[key][skill.ID] = true
		}
		out[i].SkillCount = len(seen[key])
	}
	return out
}

func (s *Store) RecordScanErrorFor(userID int64, id, message string) error {
	_, err := s.db.Exec(`INSERT INTO scan_errors(env_id,error) SELECT id,? FROM environments WHERE id=? AND user_id=? ON CONFLICT(env_id) DO UPDATE SET error=excluded.error`, message, id, userID)
	return err
}
