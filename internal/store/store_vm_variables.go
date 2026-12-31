package store

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

// migrateVMVariables keeps what each VM was asked to start with, so that one that holds an old value can be named once a
// variable is replaced or removed. A VM is its host and its name there, as a new one has no record of its own yet. Every
// request to start one adds its rows, with one of no name where the project has none, and they stay until the VM itself
// has said when it booted (VMBootedFor): only that tells a VM that was started from one that ran all along.
func (s *Store) migrateVMVariables() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS vm_variables (
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		host TEXT NOT NULL REFERENCES sync_agents(id) ON DELETE CASCADE, vm TEXT NOT NULL, asked_at INTEGER NOT NULL,
		project_id TEXT NOT NULL, name TEXT NOT NULL, set_at INTEGER NOT NULL,
		PRIMARY KEY(user_id,host,vm,asked_at,name))`)
	return err
}

// VMStartingWithFor records that host is about to be asked, at at, to start its VM vm with those of the project's variables
// that names lists. One marked as being removed since they were looked up counts: the machine may still give it. again
// says that the VM is there already; what is on record for a new one was of another of its name.
func (s *Store) VMStartingWithFor(uid int64, host, vm, projectID, names string, again bool, at int64) error {
	return s.withTx(func(tx *sql.Tx) error {
		if !again {
			if err := forgetVMVariables(tx, uid, host, vm); err != nil {
				return err
			}
		}
		if projectID == "" {
			_, err := tx.Exec(`INSERT OR IGNORE INTO vm_variables(user_id,host,vm,asked_at,project_id,name,set_at)
				SELECT ?1,?2,?3,?4,'','',0 WHERE EXISTS(SELECT 1 FROM vm_variables WHERE user_id=?1 AND host=?2 AND vm=?3)`, uid, host, vm, at)
			return err
		}
		_, err := tx.Exec(`INSERT OR IGNORE INTO vm_variables(user_id,host,vm,asked_at,project_id,name,set_at)
			SELECT user_id,host,?,?,project_id,name,set_at FROM project_variables WHERE user_id=? AND project_id=? AND host=? AND instr(','||?||',',','||name||',')>0`, vm, at, uid, projectID, host, names)
		return err
	})
}

// VMNotStartedFor takes back VMStartingWithFor of at: the host said that it did not start the VM.
func (s *Store) VMNotStartedFor(uid int64, host, vm string, at int64) error {
	_, err := s.db.Exec(`DELETE FROM vm_variables WHERE user_id=? AND host=? AND vm=? AND asked_at=?`, uid, host, vm, at)
	return err
}

func forgetVMVariables(tx *sql.Tx, uid int64, host, vm string) error {
	_, err := tx.Exec(`DELETE FROM vm_variables WHERE user_id=? AND host=? AND vm=?`, uid, host, vm)
	return err
}

// forgetVMVariablesOfTx is forgetVMVariables for the VM agent, whose record is going. A machine is nothing.
func forgetVMVariablesOfTx(tx *sql.Tx, uid int64, agent string) error {
	_, err := tx.Exec(`DELETE FROM vm_variables AS h WHERE h.user_id=?1 AND EXISTS(SELECT 1 FROM sync_agents a WHERE a.user_id=?1 AND a.id=?2 AND a.parent_id=h.host AND `+vmNameOfHost+`=h.vm)`, uid, agent)
	return err
}

const (
	// A VM tells its uptime in whole seconds, and boots a moment after it is asked for.
	vmBootSlack = 2 * time.Second
	// The uptime may have been read a while before it came, and a value is saved before reet records it. A variable set
	// this close to a boot is taken to have been set after it.
	vmBootDoubt = time.Minute
)

// VMBootedFor records that the VM agent says that it booted at bootedAt. It took its values then: those of any request
// before the last one that the boot followed are gone. One started by hand since that request has the same variables as
// they were when it booted. An agent that is no VM is nothing.
func (s *Store) VMBootedFor(uid int64, agent string, bootedAt int64) error {
	return s.withTx(func(tx *sql.Tx) error {
		var host, vm string
		err := tx.QueryRow(`SELECT parent_id,`+vmNameOfHost+` FROM sync_agents a WHERE a.user_id=? AND a.id=? AND a.parent_id<>''`, uid, agent).Scan(&host, &vm)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		by := bootedAt + vmBootSlack.Milliseconds()
		if _, err := tx.Exec(`DELETE FROM vm_variables WHERE user_id=?1 AND host=?2 AND vm=?3
			AND asked_at<(SELECT MAX(asked_at) FROM vm_variables WHERE user_id=?1 AND host=?2 AND vm=?3 AND asked_at<=?4)`, uid, host, vm, by); err != nil {
			return err
		}
		_, err = tx.Exec(`UPDATE vm_variables AS h SET set_at=v.set_at FROM project_variables v
			WHERE h.user_id=?1 AND h.host=?2 AND h.vm=?3 AND h.asked_at<=?4
			AND v.user_id=?1 AND v.host=?2 AND v.project_id=h.project_id AND v.name=h.name AND v.set_at>h.set_at AND v.set_at<?5`,
			uid, host, vm, by, bootedAt-vmBootDoubt.Milliseconds())
		return err
	})
}

// vmNameOfHost is a VM's name on its host, which its record a carries before the host's.
const vmNameOfHost = `substr(a.host,1,instr(a.host||'.','.')-1)`

// VMHolding is a VM that was started with a value its project no longer has. ID is its agent, or its host and name while
// it has none yet. Down says that reet has it as shut down, so that it holds nothing unless it answers all the same.
type VMHolding struct {
	ID, Name string
	Down     bool
}

// VMsHoldingOldVariablesFor lists the VMs that were started with a variable of the project that has been replaced or removed
// since, or that were asked for with one and are still starting. One that only lacks a variable added since is not one.
func (s *Store) VMsHoldingOldVariablesFor(uid int64, projectID string) ([]VMHolding, error) {
	rows, err := s.db.Query(`SELECT h.host,h.vm,COALESCE(a.id,''),COALESCE(a.kept_at,0)>=MAX(h.asked_at)
		FROM vm_variables h LEFT JOIN sync_agents a ON a.user_id=h.user_id AND a.parent_id=h.host AND a.gone_at=0 AND `+vmNameOfHost+`=h.vm
		WHERE h.user_id=?1 AND h.project_id=?2
			AND (a.id IS NOT NULL OR EXISTS(SELECT 1 FROM vm_making m WHERE m.user_id=h.user_id AND m.host=h.host AND m.name=h.vm))
			AND NOT EXISTS(SELECT 1 FROM project_variables v WHERE v.user_id=?1 AND v.project_id=?2 AND v.host=h.host AND v.name=h.name AND v.set_at=h.set_at AND v.removing=0)
		GROUP BY h.host,h.vm ORDER BY h.vm,h.host`, uid, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []VMHolding
	for rows.Next() {
		var h VMHolding
		var host string
		if err := rows.Scan(&host, &h.Name, &h.ID, &h.Down); err != nil {
			return nil, err
		}
		if h.ID == "" {
			h.ID = strings.Join([]string{host, h.Name}, "/")
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
