package store

import (
	"database/sql"
	"errors"
	"regexp"
	"strings"
)

// ErrEnrolCodeInvalid is every reason a code cannot enrol a machine: unknown,
// expired, already used or its account disabled. Callers say one thing for all.
var ErrEnrolCodeInvalid = errors.New("enrolment code is not valid")

// ErrEnrolCodeLimit is returned when an account already holds its share of
// unused, unexpired codes.
var ErrEnrolCodeLimit = errors.New("too many unused enrolment codes")

// CreateEnrolCode stores the hash of a new single-use code, unless the account
// already holds max live ones. Codes that expired a day ago are dropped.
func (s *Store) CreateEnrolCode(uid int64, hash string, expiresAt int64, max int) error {
	return s.withTx(func(tx *sql.Tx) error {
		at := now()
		if _, err := tx.Exec(`DELETE FROM enrol_codes WHERE expires_at<?`, at-86_400_000); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM enrol_codes WHERE user_id=? AND used_at=0 AND expires_at>? AND parent_agent_id=''`, uid, at).Scan(&n); err != nil {
			return err
		}
		if n >= max {
			return ErrEnrolCodeLimit
		}
		_, err := tx.Exec(`INSERT INTO enrol_codes(hash,user_id,created_at,expires_at) VALUES(?,?,?,?)`, hash, uid, at, expiresAt)
		return err
	})
}

// ErrNotAVMHost is returned when a machine that may not have VMs asks for a
// code that enrols one: it is unknown, is itself a VM, or was not enrolled by
// code or from a signed-in browser, so its own credential is not its alone.
var ErrNotAVMHost = errors.New("this machine cannot enrol VMs")

// ErrVMLimit is returned when a host already has its share of VMs, enrolled
// or waiting to enrol.
var ErrVMLimit = errors.New("this machine has too many VMs")

// MaxVMsPerHost is how many VMs one host may have enrolled or waiting to
// enrol. A host's own limit on running VMs is far lower; this bounds what its
// credential can make the controller keep. A variable so a test can lower it.
var MaxVMsPerHost = 64

// vmNameRE is a VM's name on its host, as the host itself checks it.
var vmNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,30}$`)

// vmHostName is the name a VM is enrolled under: its own, then its host's.
// The controller makes it, so a guest cannot choose its name.
func vmHostName(name, host string) string { return name + "." + host }

// CreateVMEnrolCode stores the hash of a single-use code that enrols one VM
// as a child of the machine parentID, and returns the name it will have. A
// host holds at most max live ones, counted apart from the account's own.
func (s *Store) CreateVMEnrolCode(uid int64, parentID, name, hash string, expiresAt int64, max int) (string, error) {
	var host string
	err := s.withTx(func(tx *sql.Tx) error {
		parent, err := scanAgent(tx.QueryRow(`SELECT `+agentCols+` FROM sync_agents WHERE user_id=? AND id=?`, uid, parentID))
		if errors.Is(err, sql.ErrNoRows) || err == nil && (parent.ParentID != "" || parent.EnrolledVia != EnrolledByCode && parent.EnrolledVia != EnrolledBySession) {
			return ErrNotAVMHost
		}
		if err != nil {
			return err
		}
		host = vmHostName(name, parent.Host)
		if !vmNameRE.MatchString(name) || !validMachineName(host) {
			return ErrMachineName
		}
		if err := vmNameFreeTx(tx, uid, host); err != nil {
			return err
		}
		at := now()
		if _, err := tx.Exec(`DELETE FROM enrol_codes WHERE expires_at<?`, at-86_400_000); err != nil {
			return err
		}
		var n, vms int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM enrol_codes WHERE user_id=? AND parent_agent_id=? AND used_at=0 AND expires_at>?`, uid, parentID, at).Scan(&n); err != nil {
			return err
		}
		if n >= max {
			return ErrEnrolCodeLimit
		}
		if err := tx.QueryRow(`SELECT COUNT(*) FROM sync_agents WHERE user_id=? AND parent_id=? AND gone_at=0`, uid, parentID).Scan(&vms); err != nil {
			return err
		}
		if vms+n >= MaxVMsPerHost {
			return ErrVMLimit
		}
		if _, err = tx.Exec(`INSERT INTO enrol_codes(hash,user_id,created_at,expires_at,parent_agent_id,vm_name) VALUES(?,?,?,?,?,?)`, hash, uid, at, expiresAt, parentID, name); err != nil {
			return err
		}
		return markVMSchemaTx(tx)
	})
	return host, err
}

// EnrolNameTaken says why a code cannot enrol a machine under a name: it
// belongs to a machine already enrolled.
type EnrolNameTaken string

func (e EnrolNameTaken) Error() string { return string(e) }

// EnrolWithCode spends a code and enrols a machine for the code's account.
// The claim is one conditional UPDATE in the same transaction as the
// enrolment, so of two enrolments racing for a code only one gets it, and a
// storage failure rolls the claim back. A code never replaces a machine that
// is already enrolled unless replaces is that machine's id (what reet agent
// enroll --again sends): then it is enrolled again in place, with the same id
// and a new secret (the old one stops working), now by code. Under any other
// request for a taken name, or a name that is another name of an enrolled
// machine, it returns EnrolNameTaken and the code is not spent. A name that
// could never be valid is refused before the code is touched. replaced says
// the machine existed.
func (s *Store) EnrolWithCode(hash, host, version, commit, replaces string) (uid int64, a SyncAgent, secret string, replaced bool, err error) {
	host = strings.TrimSpace(host)
	if !validMachineName(host) {
		return 0, a, "", false, ErrMachineName
	}
	// A code that cannot be claimed is turned away on the read pool: this route needs no
	// credential, so a guess must not take the write connection from every agent poll.
	var live int
	if err = s.read.QueryRow(`SELECT COUNT(*) FROM enrol_codes WHERE hash=? AND used_at=0 AND expires_at>?
		AND user_id IN (SELECT id FROM users WHERE disabled_at=0)`, hash, now()).Scan(&live); err != nil {
		return 0, a, "", false, err
	}
	if live == 0 {
		return 0, a, "", false, ErrEnrolCodeInvalid
	}
	secret = syncID()
	err = s.withTx(func(tx *sql.Tx) error {
		at := now()
		res, err := tx.Exec(`UPDATE enrol_codes SET used_at=? WHERE hash=? AND used_at=0 AND expires_at>?
			AND user_id IN (SELECT id FROM users WHERE disabled_at=0)`, at, hash, at)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return ErrEnrolCodeInvalid
		}
		var parentID, vmName string
		if err = tx.QueryRow(`SELECT user_id,parent_agent_id,vm_name FROM enrol_codes WHERE hash=?`, hash).Scan(&uid, &parentID, &vmName); err != nil {
			return err
		}
		if parentID != "" {
			a, err = enrolVMTx(tx, uid, parentID, vmName, version, commit, secret)
			if err != nil {
				return err
			}
			_, err = tx.Exec(`UPDATE enrol_codes SET agent_id=? WHERE hash=?`, a.ID, hash)
			return err
		}
		canonical, err := resolveMachineHost(tx, uid, host)
		if err != nil {
			return err
		}
		existing, err := scanAgent(tx.QueryRow(`SELECT `+agentCols+` FROM sync_agents WHERE user_id=? AND host=? COLLATE NOCASE`, uid, canonical))
		if err == nil && existing.GoneAt > 0 {
			// A destroyed VM's record is not a machine to replace: it gives up its name, as it does to a new VM.
			if err = goneGivesUpNameTx(tx, uid, existing.ID, existing.Host); err != nil {
				return err
			}
			err = sql.ErrNoRows
		}
		if errors.Is(err, sql.ErrNoRows) {
			a = SyncAgent{ID: syncID(), Host: canonical, Version: cleanAgentBuild(version), Commit: cleanAgentBuild(commit), LastSeen: now(), AutoUpdate: true, SkillPolicy: SkillPolicyScan}
			_, err = tx.Exec(`INSERT INTO sync_agents(id,user_id,host,secret_hash,version,source_commit,last_seen,paused,auto_update,enrolled_via,skill_policy) VALUES(?,?,?,?,?,?,?,0,1,?,?)`, a.ID, uid, a.Host, secretHash(secret), a.Version, a.Commit, a.LastSeen, EnrolledByCode, a.SkillPolicy)
		} else if err == nil {
			if replaces != existing.ID {
				if !strings.EqualFold(host, canonical) {
					return EnrolNameTaken(host + " is another name for " + existing.Host + ", which is already enrolled. Choose another name.")
				}
				return EnrolNameTaken("A machine called " + existing.Host + " is already enrolled. Choose another name, or remove " + existing.Host + " under Machines first. If this is that machine, run reet agent enroll --again on it with an up-to-date reet.")
			}
			a, replaced = existing, true
			a.Version, a.Commit, a.LastSeen = cleanAgentBuild(version), cleanAgentBuild(commit), now()
			// Its old secret stops working here; so do the codes that secret asked for.
			if _, err = tx.Exec(`DELETE FROM enrol_codes WHERE user_id=? AND parent_agent_id=? AND used_at=0`, uid, a.ID); err != nil {
				return err
			}
			_, err = tx.Exec(`UPDATE sync_agents SET secret_hash=?,enrolled_via=?,version=?,source_commit=?,last_seen=? WHERE id=? AND user_id=?`, secretHash(secret), EnrolledByCode, a.Version, a.Commit, a.LastSeen, a.ID, uid)
		}
		if err != nil {
			return err
		}
		a.EnrolledVia, a.LegacyToken = EnrolledByCode, false
		_, err = tx.Exec(`UPDATE enrol_codes SET agent_id=? WHERE hash=?`, a.ID, hash)
		return err
	})
	if err != nil {
		return 0, a, "", false, err
	}
	return uid, a, secret, replaced, nil
}

// vmNameFreeTx refuses a VM's name that an enrolled machine has, or that is
// another name for one: removing the VM would otherwise remove that machine.
func vmNameFreeTx(tx *sql.Tx, uid int64, host string) error {
	canonical, err := resolveMachineHost(tx, uid, host)
	if err != nil {
		return err
	}
	if !strings.EqualFold(canonical, host) {
		return EnrolNameTaken(host + " is another name for " + canonical + ". Give the VM another name.")
	}
	var taken, id string
	var gone bool
	switch err := tx.QueryRow(`SELECT host,id,gone_at>0 FROM sync_agents WHERE user_id=? AND host=? COLLATE NOCASE`, uid, host).Scan(&taken, &id, &gone); {
	case err == nil && gone:
		return goneGivesUpNameTx(tx, uid, id, taken)
	case err == nil:
		return EnrolNameTaken("A machine called " + taken + " is already enrolled. Give the VM another name.")
	case !errors.Is(err, sql.ErrNoRows):
		return err
	}
	return nil
}

// goneGivesUpNameTx renames a destroyed VM's record so that its name is free. "~" is in no VM's name, so the name it
// takes is free too.
func goneGivesUpNameTx(tx *sql.Tx, uid int64, id, host string) error {
	name, rest, _ := strings.Cut(host, ".")
	_, err := tx.Exec(`UPDATE sync_agents SET host=? WHERE user_id=? AND id=?`, name+"~"+id[:min(6, len(id))]+"."+rest, uid, id)
	return err
}

// enrolVMTx enrols a VM under its host with the name its code holds, whatever
// the guest asked for. It never replaces a machine. A VM takes its host's
// skill mode and its pause, and is not updated: it is renewed by refreshing the
// template.
func enrolVMTx(tx *sql.Tx, uid int64, parentID, name, version, commit, secret string) (SyncAgent, error) {
	parent, err := scanAgent(tx.QueryRow(`SELECT `+agentCols+` FROM sync_agents WHERE user_id=? AND id=?`, uid, parentID))
	if errors.Is(err, sql.ErrNoRows) {
		return SyncAgent{}, ErrEnrolCodeInvalid
	}
	if err != nil {
		return SyncAgent{}, err
	}
	host := vmHostName(name, parent.Host)
	if err := vmNameFreeTx(tx, uid, host); err != nil {
		return SyncAgent{}, err
	}
	// Kept on the VM: its own project can be moved or removed while the code stays. A VM that no start asked for has none.
	var project, repo string
	if err := tx.QueryRow(`SELECT project_id,repo FROM vm_making WHERE user_id=? AND host=? AND name=?`, uid, parentID, name).Scan(&project, &repo); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return SyncAgent{}, err
	}
	a := SyncAgent{ID: syncID(), Host: host, Version: cleanAgentBuild(version), Commit: cleanAgentBuild(commit), LastSeen: now(), SkillPolicy: parent.SkillPolicy, EnrolledVia: EnrolledByCode, ParentID: parentID, Paused: parent.Paused}
	_, err = tx.Exec(`INSERT INTO sync_agents(id,user_id,host,secret_hash,version,source_commit,last_seen,paused,auto_update,enrolled_via,skill_policy,parent_id,source_project_id,source_repo) VALUES(?,?,?,?,?,?,?,?,0,?,?,?,?,?)`, a.ID, uid, a.Host, secretHash(secret), a.Version, a.Commit, a.LastSeen, a.Paused, EnrolledByCode, a.SkillPolicy, parentID, project, repo)
	return a, err
}

// EnrolCodeAgent is the machine a spent code enrolled, or "".
func (s *Store) EnrolCodeAgent(hash string) (string, error) {
	var id string
	err := s.db.QueryRow(`SELECT agent_id FROM enrol_codes WHERE hash=?`, hash).Scan(&id)
	return id, err
}
