package store

import (
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"
)

var ErrMachineName = errors.New("machine names must be non-empty, at most 200 characters and contain no control characters")

// ErrMergeTwoAgents is a merge of two machines that each have an installed agent.
var ErrMergeTwoAgents = errors.New("revoke one enrollment before merging two installed agents")

// MergeRefused is a reconcile that would rename an enrolled machine only because another machine shares its
// hostname. Its text says what to do instead, and is what the caller shows.
type MergeRefused string

func (e MergeRefused) Error() string { return string(e) }

type machineQuerier interface{ QueryRow(string, ...any) *sql.Row }

func resolveMachineHost(q machineQuerier, userID int64, host string) (string, error) {
	host = strings.TrimSpace(host)
	var canonical string
	err := q.QueryRow(`SELECT host FROM machine_aliases WHERE user_id=? AND alias=?`, userID, strings.ToLower(host)).Scan(&canonical)
	if errors.Is(err, sql.ErrNoRows) {
		return host, nil
	}
	return canonical, err
}
func (s *Store) ResolveMachineHostFor(userID int64, host string) (string, error) {
	return resolveMachineHost(s.db, userID, host)
}
func (s *Store) MachineAliasesFor(userID int64) (map[string]string, error) {
	rows, err := s.db.Query(`SELECT alias,host FROM machine_aliases WHERE user_id=? ORDER BY alias`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var alias, host string
		if err := rows.Scan(&alias, &host); err != nil {
			return nil, err
		}
		out[alias] = host
	}
	return out, rows.Err()
}
func validMachineName(host string) bool {
	return host != "" && len(host) <= 200 && !strings.ContainsFunc(host, unicode.IsControl)
}

// MergeMachinesFor consolidates an account's reports under a preferred name.
// The latest report wins per agent/project; inventories are never unioned into a fictitious scan.
// Aliases redirect later imports, and reference snapshots/revisions survive unchanged.
func (s *Store) MergeMachinesFor(userID int64, from, to string) error {
	from, to = strings.TrimSpace(from), strings.TrimSpace(to)
	if !validMachineName(from) || !validMachineName(to) {
		return ErrMachineName
	}
	return s.withTx(func(tx *sql.Tx) error {
		source, err := resolveMachineHost(tx, userID, from)
		if err != nil {
			return err
		}
		destination, err := resolveMachineHost(tx, userID, to)
		if err != nil {
			return err
		}
		// A VM takes its name from its host, so its own is never renamed or merged.
		var vm string
		switch err := tx.QueryRow(`SELECT host FROM sync_agents WHERE user_id=?1 AND parent_id<>'' AND lower(host) IN (lower(?2),lower(?3),lower(?4),lower(?5))`, userID, from, to, source, destination).Scan(&vm); {
		case err == nil:
			return MergeRefused(vm + " is a VM. It takes its name from its host.")
		case !errors.Is(err, sql.ErrNoRows):
			return err
		}
		// A name that reaches an enrolled machine only through an alias may be another machine's hostname.
		if !strings.EqualFold(from, source) && !strings.EqualFold(destination, source) {
			var enrolled int
			if err := tx.QueryRow(`SELECT COUNT(*) FROM sync_agents WHERE user_id=? AND host=? COLLATE NOCASE`, userID, source).Scan(&enrolled); err != nil {
				return err
			}
			if enrolled > 0 {
				return MergeRefused(fmt.Sprintf("%s is another name for %s, an enrolled machine, so nothing was renamed. To report this machine as %s, run the scan without --reconcile. To rename %s, use Machines.", from, source, to, source))
			}
		}
		// A name already attached to this machine can become its preferred name again.
		if strings.EqualFold(destination, source) {
			destination = to
		}
		// Enrolled identities may be renamed, but two installations cannot be merged.
		var enrollments int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM sync_agents WHERE user_id=? AND (host=? COLLATE NOCASE OR host=? COLLATE NOCASE)`, userID, source, destination).Scan(&enrollments); err != nil {
			return err
		}
		if enrollments > 1 {
			return ErrMergeTwoAgents
		}
		// Jobs need nothing here either: an update job holds the agent id, not its host.
		// Desks need nothing here: a pane holds the enrolment id, which a rename keeps.
		// An alias belonging to another report selects that report’s preferred name.
		to = destination
		rows, err := tx.Query(`SELECT e.id,e.agent,e.project,e.path,e.first_seen,e.last_seen,COALESCE(sc.scanned_at,e.last_seen) FROM environments e LEFT JOIN environment_scans sc ON sc.env_id=e.id WHERE e.user_id=? AND e.host=? COLLATE NOCASE`, userID, source)
		if err != nil {
			return err
		}
		type entry struct {
			id, agent, project, path string
			first, last, scanned     int64
		}
		var entries []entry
		for rows.Next() {
			var e entry
			if err := rows.Scan(&e.id, &e.agent, &e.project, &e.path, &e.first, &e.last, &e.scanned); err != nil {
				rows.Close()
				return err
			}
			entries = append(entries, e)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		mapping := map[string]string{}
		for _, e := range entries {
			mapping[e.id] = EnvironmentIDFor(userID, to, e.agent, e.project)
		}
		for _, e := range entries {
			id := mapping[e.id]
			name := EnvironmentName(to, e.agent, e.project)
			if id == e.id {
				if _, err := tx.Exec(`UPDATE environments SET host=?,name=? WHERE id=? AND user_id=?`, to, name, id, userID); err != nil {
					return err
				}
				continue
			}
			var scanned int64
			err = tx.QueryRow(`SELECT COALESCE(sc.scanned_at,e.last_seen) FROM environments e LEFT JOIN environment_scans sc ON sc.env_id=e.id WHERE e.id=? AND e.user_id=?`, id, userID).Scan(&scanned)
			exists := err == nil
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO environments(id,user_id,name,kind,agent,host,path,project,first_seen,last_seen) SELECT ?,user_id,?,kind,agent,?,path,project,first_seen,last_seen FROM environments WHERE id=? AND user_id=? ON CONFLICT(id) DO UPDATE SET host=excluded.host,name=excluded.name,first_seen=MIN(environments.first_seen,excluded.first_seen),last_seen=MAX(environments.last_seen,excluded.last_seen)`, id, name, to, e.id, userID); err != nil {
				return err
			}
			if !exists || e.scanned > scanned {
				if _, err := tx.Exec(`DELETE FROM skill_envs WHERE env_id=?`, id); err != nil {
					return err
				}
				if _, err := tx.Exec(`INSERT INTO skill_envs(skill_id,env_id,installed_at,last_seen,source_path) SELECT skill_id,?,installed_at,last_seen,source_path FROM skill_envs WHERE env_id=?`, id, e.id); err != nil {
					return err
				}
				if _, err := tx.Exec(`DELETE FROM environment_scans WHERE env_id=?`, id); err != nil {
					return err
				}
				if _, err := tx.Exec(`INSERT INTO environment_scans(env_id,scanned_at,complete,os,arch,version) SELECT ?,scanned_at,complete,os,arch,version FROM environment_scans WHERE env_id=?`, id, e.id); err != nil {
					return err
				}
				if _, err := tx.Exec(`UPDATE environments SET path=? WHERE id=?`, e.path, id); err != nil {
					return err
				}
			}
			if !exists || e.scanned > scanned {
				if _, err := tx.Exec(`INSERT INTO scan_errors(env_id,error) SELECT ?,error FROM scan_errors WHERE env_id=? ON CONFLICT(env_id) DO UPDATE SET error=excluded.error`, id, e.id); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(`DELETE FROM environments WHERE id=? AND user_id=?`, e.id, userID); err != nil {
				return err
			}
		}
		if !strings.EqualFold(source, to) {
			if _, err := tx.Exec(`UPDATE sync_agents SET host=? WHERE user_id=? AND host=? COLLATE NOCASE`, to, userID, source); err != nil {
				return err
			}
			// Its VMs are named after it: the part before the first dot is the VM's own.
			// A new name a machine has, or that is another name for one, is refused as at enrolment.
			vms, err := tx.Query(`SELECT substr(host,1,instr(host,'.'))||?1 FROM sync_agents WHERE user_id=?2 AND parent_id IN
				(SELECT id FROM sync_agents WHERE user_id=?2 AND host=?1 COLLATE NOCASE AND parent_id='')`, to, userID)
			if err != nil {
				return err
			}
			var renamed []string
			for vms.Next() {
				var name string
				if err := vms.Scan(&name); err != nil {
					vms.Close()
					return err
				}
				renamed = append(renamed, name)
			}
			err = vms.Err()
			vms.Close()
			if err != nil {
				return err
			}
			for _, name := range renamed {
				var taken EnrolNameTaken
				if err := vmNameFreeTx(tx, userID, name); errors.As(err, &taken) {
					return MergeRefused("A VM of " + source + " would be called " + name + ", which a machine already has. Choose another name.")
				} else if err != nil {
					return err
				}
			}
			if _, err := tx.Exec(`UPDATE sync_agents SET host=substr(host,1,instr(host,'.'))||?1 WHERE user_id=?2 AND parent_id IN
				(SELECT id FROM sync_agents WHERE user_id=?2 AND host=?1 COLLATE NOCASE AND parent_id='')`, to, userID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`UPDATE machine_aliases SET host=? WHERE user_id=? AND host=? COLLATE NOCASE`, to, userID, source); err != nil {
			return err
		}
		for _, alias := range []string{from, source, to} {
			if _, err := tx.Exec(`INSERT INTO machine_aliases(user_id,alias,host) VALUES(?,?,?) ON CONFLICT(user_id,alias) DO UPDATE SET host=excluded.host`, userID, strings.ToLower(alias), to); err != nil {
				return err
			}
		}
		return nil
	})
}

// ForgetMachineFor removes a machine everywhere and names the enrolments that
// went with it, its VMs' included, so their live connections can be cut.
func (s *Store) ForgetMachineFor(userID int64, host string) (removed []string, err error) {
	host, err = s.ResolveMachineHostFor(userID, host)
	if err != nil {
		return nil, err
	}
	if !validMachineName(host) {
		return nil, ErrMachineName
	}
	// Retain aliases so a future scan cannot resurrect duplicate names.
	// Removing a machine removes it everywhere: what it listed and its
	// enrolment, so it leaves Sync and Usage too and cannot come back
	// without being enrolled again.
	err = s.withTx(func(tx *sql.Tx) error {
		removed = nil
		if _, err := tx.Exec(`DELETE FROM environments WHERE user_id=? AND host=? COLLATE NOCASE`, userID, host); err != nil {
			return fmt.Errorf("forget machine: %w", err)
		}
		// Cached model lists go with the machine; they describe that machine.
		if err := deleteMachineModelsTx(tx, userID, host); err != nil {
			return err
		}
		// So does what it last said of its agents' sign-ins.
		if err := deleteMachineAccountsTx(tx, userID, host); err != nil {
			return err
		}
		// An enrolment may still carry a name since merged into this one.
		ids, err := machineAgentIDs(tx, userID, host)
		for _, id := range ids {
			if err == nil {
				var gone []string
				gone, err = revokeSyncAgentTx(tx, userID, id)
				removed = append(removed, gone...)
			}
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return removed, nil
}

// MachineAgentIDsFor names the enrolments ForgetMachineFor would end, aliases resolved.
func (s *Store) MachineAgentIDsFor(userID int64, host string) ([]string, error) {
	host, err := s.ResolveMachineHostFor(userID, host)
	if err != nil {
		return nil, err
	}
	if !validMachineName(host) {
		return nil, ErrMachineName
	}
	return machineAgentIDs(s.db, userID, host)
}

func machineAgentIDs(q interface {
	Query(string, ...any) (*sql.Rows, error)
}, userID int64, host string) ([]string, error) {
	rows, err := q.Query(`SELECT id FROM sync_agents WHERE user_id=?1 AND (host=?2 COLLATE NOCASE OR lower(host) IN (SELECT alias FROM machine_aliases WHERE user_id=?1 AND host=?2 COLLATE NOCASE))`, userID, host)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) GroupMachinesFor(userID int64, envs []SyncEnvironment) ([]Machine, error) {
	aliases, err := s.MachineAliasesFor(userID)
	if err != nil {
		return nil, err
	}
	machines := GroupMachines(envs)
	for i := range machines {
		for alias, host := range aliases {
			if strings.EqualFold(host, machines[i].Host) && !strings.EqualFold(alias, host) {
				machines[i].Aliases = append(machines[i].Aliases, alias)
			}
		}
		sort.Strings(machines[i].Aliases)
	}
	return machines, nil
}
