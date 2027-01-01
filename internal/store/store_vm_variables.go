package store

import (
	"database/sql"
	"errors"
	"slices"
	"strings"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// migrateVMVariables keeps what each VM was asked to start with, so that one that may hold an old value can be named once
// a variable is replaced or removed. A VM is its host and its name there, as a new one has no record of its own yet.
// Every request to start one adds its rows, and one of no name that is there whatever it asked for. Only its host's word
// changes them, that it booted the VM or shut it down: the VM's own is nothing to go by. down_at is when the host said that the VM is shut down, 0 where it may
// run. set_at 0 is a variable that was gone by then.
func (s *Store) migrateVMVariables() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS vm_variables (
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		host TEXT NOT NULL REFERENCES sync_agents(id) ON DELETE CASCADE, vm TEXT NOT NULL, asked_at INTEGER NOT NULL,
		project_id TEXT NOT NULL, name TEXT NOT NULL, set_at INTEGER NOT NULL, down_at INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY(user_id,host,vm,asked_at,name))`)
	return err
}

// VMStartingWithFor records that host is about to be asked, at at, to start its VM vm with those of the project's variables
// that names lists. One marked as being removed since they were looked up counts: the machine may still give it. asked names
// the request from then on. It is at, or later where that is not after every other request for the VM.
func (s *Store) VMStartingWithFor(uid int64, host, vm, projectID, names string, at int64) (asked int64, err error) {
	err = s.withTx(func(tx *sql.Tx) error {
		if err := tx.QueryRow(`SELECT MAX(?,COALESCE(MAX(asked_at)+1,0)) FROM vm_variables WHERE user_id=? AND host=? AND vm=?`, at, uid, host, vm).Scan(&asked); err != nil {
			return err
		}
		// A VM that is there with nothing on record was started without any. That stays in doubt until its host boots it for this.
		if _, err := tx.Exec(`INSERT INTO vm_variables(user_id,host,vm,asked_at,project_id,name,set_at)
			SELECT ?1,?2,?3,?4-1,'','',0 WHERE ?5<>'' AND NOT EXISTS(SELECT 1 FROM vm_variables WHERE user_id=?1 AND host=?2 AND vm=?3)
				AND EXISTS(SELECT 1 FROM sync_agents a WHERE a.user_id=?1 AND a.parent_id=?2 AND a.gone_at=0 AND `+vmNameOfHost+`=?3)`, uid, host, vm, asked, projectID); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO vm_variables(user_id,host,vm,asked_at,project_id,name,set_at)
			SELECT ?1,?2,?3,?4,?5,'',0 WHERE ?5<>'' OR EXISTS(SELECT 1 FROM vm_variables WHERE user_id=?1 AND host=?2 AND vm=?3)`, uid, host, vm, asked, projectID); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO vm_variables(user_id,host,vm,asked_at,project_id,name,set_at)
			SELECT user_id,host,?1,?2,project_id,name,set_at FROM project_variables WHERE user_id=?3 AND host=?5 AND
 ((project_id=?4 AND instr(','||?6||',',','||name||',')>0) OR
 (project_id=?7 AND instr(','||?6||',',','||name||',')=0))`, vm, asked, uid, projectID, host, names, terminalproto.SharedVMVarsPrefix+host)
		return err
	})
	return asked, err
}

// VMNotStartedFor takes back the request asked: the host said that it did nothing for it.
func (s *Store) VMNotStartedFor(uid int64, host, vm string, asked int64) error {
	_, err := s.db.Exec(`DELETE FROM vm_variables WHERE user_id=? AND host=? AND vm=? AND asked_at=?`, uid, host, vm, asked)
	return err
}

// VMBootedFor records that host booted its VM vm for the request asked, or made it: what it was asked for before is gone
// from it. What it was asked for since stays, as another request may be under way, and so does asked itself: a value replaced
// before the boot is one that the host may have given it as it was.
func (s *Store) VMBootedFor(uid int64, host, vm string, asked int64) error {
	_, err := s.db.Exec(`DELETE FROM vm_variables WHERE user_id=? AND host=? AND vm=? AND asked_at<?`, uid, host, vm, asked)
	return err
}

// ofVM picks the rows h of the VM that is ?1's agent ?2.
const ofVM = `h.user_id=?1 AND EXISTS(SELECT 1 FROM sync_agents a WHERE a.user_id=?1 AND a.id=?2 AND a.parent_id=h.host AND ` + vmNameOfHost + `=h.vm)`

// VMDownFor records that its host, asked at asked, said that the VM agent is shut down. It holds nothing now. Started by
// hand it takes the values of then, so what it may hold from here on is what there is now, or comes later. A variable
// changed since asked may have been given to it in between, as it was before.
func (s *Store) VMDownFor(uid int64, agent string, asked int64) error {
	_, err := s.db.Exec(`UPDATE vm_variables AS h SET down_at=?3, set_at=COALESCE((SELECT CASE WHEN v.set_at<?4 THEN v.set_at ELSE h.set_at END
		FROM project_variables v WHERE v.user_id=h.user_id AND v.project_id=h.project_id AND v.host=h.host AND v.name=h.name),0)
		WHERE `+ofVM+` AND h.asked_at<?4`, uid, agent, now(), asked)
	return err
}

// vmConnectedTx ends VMDownFor: agent has connected, so it runs. A machine is nothing.
func vmConnectedTx(tx *sql.Tx, uid int64, agent string) error {
	_, err := tx.Exec(`UPDATE vm_variables AS h SET down_at=0 WHERE `+ofVM, uid, agent)
	return err
}

// variableIsBackTx is for a variable that is saved: a VM that was asked for with it before it was removed gets it again when
// it is started by hand.
func variableIsBackTx(tx *sql.Tx, uid int64, v ProjectVariable) error {
	_, err := tx.Exec(`UPDATE vm_variables SET set_at=? WHERE user_id=? AND host=? AND project_id=? AND name=? AND set_at=0`, v.SetAt, uid, v.Host, v.ProjectID, v.Name)
	return err
}

// forgetVMVariablesOfTx is for the VM agent, whose record is going. A machine is nothing.
func forgetVMVariablesOfTx(tx *sql.Tx, uid int64, agent string) error {
	_, err := tx.Exec(`DELETE FROM vm_variables AS h WHERE `+ofVM, uid, agent)
	return err
}

// vmNameOfHost is a VM's name on its host, which its record a carries before the host's.
const vmNameOfHost = `substr(a.host,1,instr(a.host||'.','.')-1)`

// VMOfAnotherProjectFor reports whether the VM agent may hold a variable of a project other than the one that it counts as
// made from now. A repository's VM does, once its project is gone and there is another of that repository, until its host
// has booted it since. Every request counts, as the last may have been refused or not heard.
func (s *Store) VMOfAnotherProjectFor(uid int64, agent string) (bool, error) {
	host, source, repo, err := s.VMSourceFor(uid, agent)
	if err != nil {
		return false, err
	}
	id, err := s.VMProjectFor(uid, host, source, repo)
	if err != nil || id == "" {
		return false, err
	}
	var other bool
	err = s.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM vm_variables h WHERE `+ofVM+` AND h.set_at<>0 AND h.project_id<>?3 AND h.project_id<>?4)`, uid, agent, id, terminalproto.SharedVMVarsPrefix+host).Scan(&other)
	return other, err
}

// VMHolding is a VM that may still hold a value its project no longer has. ID is its agent, or its host and name while it
// has none yet.
type VMHolding struct{ ID, Name string }

// VMsHoldingOldVariablesFor lists the VMs that may hold a variable of the project that has been replaced or removed since
// they were asked for with it. One that its host shut down, and that has not connected or been asked for since, holds
// nothing. One that only lacks a variable added since is not one.
func (s *Store) VMsHoldingOldVariablesFor(uid int64, projectID string) ([]VMHolding, error) {
	rows, err := s.db.Query(`SELECT h.host,h.vm,COALESCE(a.id,'')
		FROM vm_variables h LEFT JOIN sync_agents a ON a.user_id=h.user_id AND a.parent_id=h.host AND a.gone_at=0 AND `+vmNameOfHost+`=h.vm
		WHERE h.user_id=?1 AND h.project_id=?2 AND h.set_at<>0
			AND (a.id IS NOT NULL OR EXISTS(SELECT 1 FROM vm_making m WHERE m.user_id=h.user_id AND m.host=h.host AND m.name=h.vm))
			AND EXISTS(SELECT 1 FROM vm_variables o WHERE o.user_id=h.user_id AND o.host=h.host AND o.vm=h.vm AND o.down_at=0)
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
		if err := rows.Scan(&host, &h.Name, &h.ID); err != nil {
			return nil, err
		}
		if h.ID == "" {
			h.ID = strings.Join([]string{host, h.Name}, "/")
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// VMVariablesInDoubtFor is what the controller cannot be sure of in the VM agent, as only the VM knows what it was handed:
// those of names that some request for it that is still on record did not have, as any of them may be the one that it was
// booted for, and whether it is listed as one that may hold an old value, of any project. A machine is in no doubt.
func (s *Store) VMVariablesInDoubtFor(uid int64, agent string, names []string) (lacks []string, old bool, err error) {
	if host, _, _, err := s.VMSourceFor(uid, agent); err != nil || host == "" {
		return nil, false, err
	}
	rows, err := s.db.Query(`SELECT asked_at,project_id,name FROM vm_variables h WHERE `+ofVM, uid, agent)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	requests, with, projects := map[int64]bool{}, map[string]int{}, map[string]bool{}
	for rows.Next() {
		var asked int64
		var project, name string
		if err := rows.Scan(&asked, &project, &name); err != nil {
			return nil, false, err
		}
		requests[asked], projects[project] = true, true
		with[name]++
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil { // closed before the reads below
		return nil, false, err
	}
	for _, name := range names {
		if len(requests) == 0 || with[name] < len(requests) {
			lacks = append(lacks, name)
		}
	}
	for project := range projects {
		held, err := s.VMsHoldingOldVariablesFor(uid, project)
		if err != nil {
			return nil, false, err
		}
		old = old || slices.ContainsFunc(held, func(h VMHolding) bool { return h.ID == agent })
	}
	return lacks, old, nil
}
