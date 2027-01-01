package store

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
)

func syncID() string {
	var b [24]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func secretHash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

type SyncAgent struct {
	ID          string      `json:"id"`
	Host        string      `json:"host"`
	Version     string      `json:"version"`
	Commit      string      `json:"commit"`
	LastSeen    int64       `json:"lastSeen"`
	Paused      bool        `json:"paused"`
	AutoUpdate  bool        `json:"autoUpdate"`
	SkillPolicy SkillPolicy `json:"skillPolicy"`

	// SkillsProtocol is the skills protocol the agent last announced in
	// X-Reet-Skills-Protocol. Below CurrentSkillsProtocol it gets no skill
	// work, and SkillsState says so.
	SkillsProtocol int    `json:"skillsProtocol"`
	SkillsState    string `json:"skillsState,omitempty"`

	// EnrolledVia is how the machine was enrolled, set at enrolment and by
	// nothing else: "code" (an enrolment code), "session" (a signed-in
	// browser), "token" (a personal API token; every machine enrolled before
	// codes existed) or "open" (an instance without accounts). Only a
	// machine enrolled by code or session authenticates by its secret alone.
	EnrolledVia string `json:"enrolledVia"`
	// LegacyToken says the machine was enrolled with a personal API token,
	// so it keeps sending one and stops when that token is revoked. Only
	// enrolling it again with a code clears it.
	LegacyToken bool `json:"legacyToken"`
	// Locked is the machine saying it is locked there (reet agent lock), as
	// it last reported. Only the sync listing fills it in.
	Locked bool `json:"locked"`
	// LockedAt is when the lock went on, in Unix seconds, when the machine
	// said so.
	LockedAt int64 `json:"lockedAt,omitempty"`
	// ParentID is the machine that hosts this one, when it is a VM. A VM's
	// credential opens less than a machine's, and it goes when its host does.
	ParentID string `json:"parentId,omitempty"`
	// GoneAt is when a VM was destroyed. Its record is kept, with no secret, while a session of it can still be
	// opened; it is not a VM anywhere that lists or counts them.
	GoneAt int64 `json:"goneAt,omitempty"`
	// KeptAt is when a VM was shut down with its disk kept, in Unix milliseconds, because nothing used it and
	// what it holds may still be wanted (a stopped pipeline's code, a copy's work). KeptBecause is the sentence that says which, and KeptBytes what
	// its disk takes on its host, where the host said. All three are cleared when the VM is started again.
	KeptAt      int64  `json:"keptAt,omitempty"`
	KeptBecause string `json:"keptBecause,omitempty"`
	KeptBytes   int64  `json:"keptBytes,omitempty"`
	// Origin is the GitHub repository ("owner/name") of the project a VM's clone was, kept when the VM is destroyed
	// because the project goes with its disk and a new VM for a session that ran there is made from it. Empty for
	// a machine and for a VM that exists.
	Origin string `json:"origin,omitempty"`
}
type SyncJob struct {
	ID        string          `json:"id"`
	AgentID   string          `json:"agentId"`
	TargetID  string          `json:"targetId"`
	Kind      string          `json:"kind"`
	Status    string          `json:"status"`
	Revision  string          `json:"revision"`
	Plan      json.RawMessage `json:"plan"`
	Hash      string          `json:"hash"`
	Message   string          `json:"message"`
	Stage     string          `json:"stage,omitempty"`
	Stages    []UpdateStage   `json:"stages,omitempty"`
	CreatedAt int64           `json:"createdAt"`
	UpdatedAt int64           `json:"updatedAt"`
}

func cleanAgentBuild(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 64 || strings.ContainsAny(value, "\x00\r\n") {
		return ""
	}
	return value
}

func (s *Store) migrateSyncAgents() error {
	for _, c := range []struct{ table, name, ddl string }{
		{"sync_agents", "source_commit", "source_commit TEXT NOT NULL DEFAULT ''"},
		{"sync_agents", "auto_update", "auto_update INTEGER NOT NULL DEFAULT 1"},
		{"sync_agents", "keep_synced", "keep_synced INTEGER NOT NULL DEFAULT 0"},
		{"sync_agents", "skills_protocol", "skills_protocol INTEGER NOT NULL DEFAULT 0"},
		{"sync_agents", "enrolled_via", "enrolled_via TEXT NOT NULL DEFAULT 'token'"},
		{"sync_agents", "skill_policy", "skill_policy TEXT NOT NULL DEFAULT 'legacy'"},
		// A VM is a machine with a host; a code that enrols one names its host and the VM.
		{"sync_agents", "parent_id", "parent_id TEXT NOT NULL DEFAULT ''"},
		{"enrol_codes", "parent_agent_id", "parent_agent_id TEXT NOT NULL DEFAULT ''"},
		{"enrol_codes", "vm_name", "vm_name TEXT NOT NULL DEFAULT ''"},
		{"sync_agents", "gone_at", "gone_at INTEGER NOT NULL DEFAULT 0"},
		{"sync_agents", "kept_at", "kept_at INTEGER NOT NULL DEFAULT 0"},
		{"sync_agents", "kept_because", "kept_because TEXT NOT NULL DEFAULT ''"},
		{"sync_agents", "kept_bytes", "kept_bytes INTEGER NOT NULL DEFAULT 0"},
		{"sync_agents", "origin", "origin TEXT NOT NULL DEFAULT ''"},
	} {
		ok, err := hasColumn(s.db, c.table, c.name)
		if err != nil {
			return err
		}
		if ok {
			continue
		}
		if _, err = s.db.Exec(`ALTER TABLE ` + c.table + ` ADD COLUMN ` + c.ddl); err != nil {
			return err
		}
	}
	return nil
}

// migrateSyncJobs adds the update timeline to databases made before it. Old
// jobs read as having no stages, which every reader treats as "not an update
// timeline" rather than as an empty progress bar.
func (s *Store) migrateSyncJobs() error {
	for _, c := range []struct{ name, ddl string }{
		{"stage", "stage TEXT NOT NULL DEFAULT ''"},
		{"stages", "stages TEXT NOT NULL DEFAULT '[]'"},
	} {
		ok, err := hasColumn(s.db, "sync_jobs", c.name)
		if err != nil {
			return err
		}
		if ok {
			continue
		}
		if _, err = s.db.Exec(`ALTER TABLE sync_jobs ADD COLUMN ` + c.ddl); err != nil {
			return err
		}
	}
	return nil
}

// EnrollSyncAgent makes an old-style enrolment for compatibility fixtures.
// Live enrolment uses EnrollSyncAgentVia or EnrolWithCode.
func (s *Store) EnrollSyncAgent(uid int64, host, version string) (SyncAgent, string, error) {
	return s.EnrollSyncAgentBuild(uid, host, version, "")
}

// EnrollSyncAgentBuild also records the source commit so dev builds remain
// distinguishable after the controller restarts.
func (s *Store) EnrollSyncAgentBuild(uid int64, host, version, commit string) (SyncAgent, string, error) {
	return s.enrollSyncAgentVia(uid, host, version, commit, EnrolledByToken, SkillPolicyLegacy)
}

// How a machine was enrolled (SyncAgent.EnrolledVia).
const (
	EnrolledByCode    = "code"
	EnrolledBySession = "session"
	EnrolledByToken   = "token"
	EnrolledOpen      = "open"
)

// EnrollSyncAgentVia enrols a new machine and records how, once.
func (s *Store) EnrollSyncAgentVia(uid int64, host, version, commit, via string) (SyncAgent, string, error) {
	return s.enrollSyncAgentVia(uid, host, version, commit, via, SkillPolicyScan)
}

func (s *Store) enrollSyncAgentVia(uid int64, host, version, commit, via string, policy SkillPolicy) (SyncAgent, string, error) {
	host = strings.TrimSpace(host)
	if !validMachineName(host) {
		return SyncAgent{}, "", ErrMachineName
	}
	canonical, err := s.ResolveMachineHostFor(uid, host)
	if err != nil {
		return SyncAgent{}, "", err
	}
	a := SyncAgent{ID: syncID(), Host: canonical, Version: cleanAgentBuild(version), Commit: cleanAgentBuild(commit), LastSeen: now(), AutoUpdate: true, SkillPolicy: policy, EnrolledVia: via, LegacyToken: via == EnrolledByToken}
	secret := syncID()
	_, err = s.db.Exec(`INSERT INTO sync_agents(id,user_id,host,secret_hash,version,source_commit,last_seen,paused,auto_update,enrolled_via,skill_policy) VALUES(?,?,?,?,?,?,?,0,1,?,?)`, a.ID, uid, a.Host, secretHash(secret), a.Version, a.Commit, a.LastSeen, via, policy)
	if err != nil {
		return a, "", errors.New("machine already enrolled; revoke its existing enrollment before enrolling again")
	}
	return a, secret, nil
}

const agentCols = `id,host,version,source_commit,last_seen,paused,auto_update,skills_protocol,enrolled_via,skill_policy,parent_id,gone_at,kept_at,kept_because,kept_bytes,origin`

func scanAgent(row interface{ Scan(...any) error }) (SyncAgent, error) {
	var a SyncAgent
	var protocol int
	err := row.Scan(&a.ID, &a.Host, &a.Version, &a.Commit, &a.LastSeen, &a.Paused, &a.AutoUpdate, &protocol, &a.EnrolledVia, &a.SkillPolicy, &a.ParentID, &a.GoneAt, &a.KeptAt, &a.KeptBecause, &a.KeptBytes, &a.Origin)
	a.SetSkillsProtocol(protocol)
	a.LegacyToken = a.EnrolledVia == EnrolledByToken
	return a, err
}

// CurrentSkillsProtocol is the skills protocol of agents that make their
// skills folders match the desired state and report what they did.
const CurrentSkillsProtocol = 2

// SkillsNeedUpdate is the SkillsState of an agent below
// CurrentSkillsProtocol: its skills stay as they are until reet on it is
// updated.
const SkillsNeedUpdate = "needs-update"

// SkillsNeedNewerController is the SkillsState of an agent above
// CurrentSkillsProtocol: this controller is older than reet on the machine.
const SkillsNeedNewerController = "needs-newer-controller"

// SetSkillsProtocol sets the agent's skills protocol and the state it gives.
func (a *SyncAgent) SetSkillsProtocol(protocol int) {
	a.SkillsProtocol, a.SkillsState = protocol, ""
	switch {
	case protocol < CurrentSkillsProtocol:
		a.SkillsState = SkillsNeedUpdate
	case protocol > CurrentSkillsProtocol:
		a.SkillsState = SkillsNeedNewerController
	}
}

// SetAgentSkillsProtocolFor records the skills protocol an agent announced in
// X-Reet-Skills-Protocol. An agent below CurrentSkillsProtocol gets no skill
// work, only its updates and scans.
func (s *Store) SetAgentSkillsProtocolFor(uid int64, agentID string, protocol int) error {
	_, err := s.db.Exec(`UPDATE sync_agents SET skills_protocol=? WHERE id=? AND user_id=?`, protocol, agentID, uid)
	return err
}

// SyncAgentsFor lists the account's machines. VMs are left out: they are not
// machines a person manages, and a listing built on this is right without
// thinking of them.
func (s *Store) SyncAgentsFor(uid int64) ([]SyncAgent, error) {
	return s.syncAgents(uid, ` AND parent_id=''`)
}

// SyncAgentsWithVMsFor lists every enrolment, VMs included. It is for finding
// one record by its id, which may be a VM's, and for showing VMs under their
// hosts.
func (s *Store) SyncAgentsWithVMsFor(uid int64) ([]SyncAgent, error) {
	return s.syncAgents(uid, "")
}

// SyncAgentsToStartOnFor lists the account's machines and the VMs that still
// exist: everything a session can be started on.
func (s *Store) SyncAgentsToStartOnFor(uid int64) ([]SyncAgent, error) {
	return s.syncAgents(uid, ` AND gone_at=0`)
}

func (s *Store) syncAgents(uid int64, and string) ([]SyncAgent, error) {
	rows, err := s.db.Query(`SELECT `+agentCols+` FROM sync_agents WHERE user_id=?`+and+` ORDER BY host`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SyncAgent{}
	for rows.Next() {
		a, err := scanAgent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// AuthenticateSyncAgentBuild updates the reported build alongside last-seen.
// An empty commit keeps the last known commit, so an older agent cannot erase it.
// No such enrollment is ErrUnknownMachine; a storage failure is returned as it is.
func (s *Store) AuthenticateSyncAgentBuild(uid int64, id, secret, version, commit string) (SyncAgent, error) {
	a, err := scanAgent(s.read.QueryRow(`SELECT `+agentCols+` FROM sync_agents WHERE user_id=? AND id=? AND secret_hash=?`, uid, id, secretHash(secret)))
	if errors.Is(err, sql.ErrNoRows) {
		return a, ErrUnknownMachine
	}
	if err != nil {
		return a, err
	}
	version = cleanAgentBuild(version)
	commit = cleanAgentBuild(commit)
	if version == "" {
		version = a.Version
	}
	changed := version != a.Version
	if commit != "" {
		changed = changed || commit != a.Commit
		a.Commit = commit
	}
	// A changed build is written at once; an unchanged one only stamps
	// last-seen now and then.
	if s.stamps.due("agent:"+id, agentStampEvery) || changed {
		// Only a stamp: a failed write must not refuse a machine that proved its secret.
		_, _ = s.db.Exec(`UPDATE sync_agents SET last_seen=?,version=?,source_commit=? WHERE id=?`, now(), version, a.Commit, id)
	}
	a.Version, a.LastSeen = version, now()
	return a, nil
}

// AuthenticateRemoteAgent resolves the owning account from enrollment
// credentials alone. It exists only for the private agent listener: browser and
// public HTTP authorization must keep using a session or personal token. A
// revoked enrollment, a disabled account, or an unknown secret all fail the
// same way (ErrUnknownMachine) so callers cannot enumerate enrollments; a
// storage failure is returned as it is.
func (s *Store) AuthenticateRemoteAgent(id, secret, version string) (int64, SyncAgent, error) {
	var a SyncAgent
	var uid int64
	validID := id != "" && len(id) <= 128
	validSecret := secret != "" && len(secret) <= 256
	validVersion := len(version) <= 64 && !strings.ContainsAny(version, "\x00\r\n")
	validCredentials := validID && validSecret
	if !validCredentials || !validVersion {
		return 0, a, ErrUnknownMachine
	}
	err := s.read.QueryRow(`SELECT a.user_id,a.id,a.host,a.version,a.source_commit,a.last_seen,a.paused,a.auto_update,a.enrolled_via,a.parent_id FROM sync_agents a JOIN users u ON u.id=a.user_id WHERE a.id=? AND a.secret_hash=? AND u.disabled_at=0`, id, secretHash(secret)).Scan(&uid, &a.ID, &a.Host, &a.Version, &a.Commit, &a.LastSeen, &a.Paused, &a.AutoUpdate, &a.EnrolledVia, &a.ParentID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, a, ErrUnknownMachine
	}
	if err != nil {
		return 0, a, err
	}
	if version == "" {
		version = a.Version
	}
	if s.stamps.due("agent:"+id, agentStampEvery) || version != a.Version {
		// Only a stamp, as in AuthenticateSyncAgentBuild.
		_, _ = s.db.Exec(`UPDATE sync_agents SET last_seen=?,version=? WHERE id=? AND user_id=?`, now(), version, id, uid)
	}
	return uid, a, nil
}

func (s *Store) ControlSyncAgent(uid int64, id, action string) error {
	switch action {
	case "pause", "resume":
		_, err := s.db.Exec(`UPDATE sync_agents SET paused=? WHERE user_id=? AND (id=? OR parent_id=?)`, action == "pause", uid, id, id)
		return err
	case "auto-update-on", "auto-update-off":
		var vm bool
		if err := s.db.QueryRow(`SELECT parent_id<>'' FROM sync_agents WHERE id=? AND user_id=?`, id, uid).Scan(&vm); err == nil && vm && action == "auto-update-on" {
			return errors.New("A VM is renewed by refreshing its host's template, not updated.")
		}
		_, err := s.db.Exec(`UPDATE sync_agents SET auto_update=? WHERE id=? AND user_id=?`, action == "auto-update-on", id, uid)
		return err
	case "revoke":
		_, err := s.RevokeSyncAgent(uid, id)
		return err
	}
	return errors.New("unknown machine action")
}

// RevokeSyncAgent ends a machine's enrolment and names every record that went
// with it, its VMs included, so their live connections can be cut. A list read
// before the removal would miss a VM enrolled in between.
func (s *Store) RevokeSyncAgent(uid int64, id string) (removed []string, err error) {
	err = s.withTx(func(tx *sql.Tx) error {
		removed, err = revokeSyncAgentTx(tx, uid, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return removed, nil
}

// revokeSyncAgentTx ends one machine's enrolment. Revoking deletes the
// machine's jobs; an install waiting among them is cancelled first so its
// skill leaves the saved set. Its terminal sessions go with it (by cascade),
// so no desk pane may name one, and what it reported for desk panes goes too.
//
// It returns the ids of the records it deleted: the machine's and its VMs'.
func revokeSyncAgentTx(tx *sql.Tx, uid int64, id string) ([]string, error) {
	// A host's VMs go with it, and so do the codes it asked for and no VM spent.
	removed, err := vmIDsTx(tx, uid, id)
	if err != nil {
		return nil, err
	}
	for _, vm := range removed {
		if _, err := revokeSyncAgentTx(tx, uid, vm); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(`DELETE FROM enrol_codes WHERE user_id=? AND parent_agent_id=? AND used_at=0`, uid, id); err != nil {
		return nil, err
	}
	if err := endSyncJobsTx(tx, "cancelled", "Machine enrollment revoked.", `j.agent_id=? AND j.user_id=? AND j.status IN ('queued','running','awaiting-approval')`, id, uid); err != nil {
		return nil, err
	}
	if err := clearDeskSessionsForAgentTx(tx, uid, id); err != nil {
		return nil, err
	}
	// The transcripts of the machine's sessions go with it; usage rows stay as they are.
	if _, err := tx.Exec(`DELETE FROM terminal_chat_events WHERE user_id=? AND session_id IN (SELECT id FROM terminal_sessions WHERE user_id=? AND agent_id=?)`, uid, uid, id); err != nil {
		return nil, err
	}
	// A VM's projects are folders on the disk that goes with it. A machine's own stay, as its folders do.
	if _, err := tx.Exec(`DELETE FROM folder_projects WHERE user_id=? AND host=? AND EXISTS (SELECT 1 FROM sync_agents WHERE id=? AND user_id=? AND parent_id<>'')`, uid, id, id, uid); err != nil {
		return nil, err
	}
	if err := forgetVMVariablesOfTx(tx, uid, id); err != nil {
		return nil, err
	}
	// What it holds of projects' variables is listed no more: it can never be asked to delete them.
	if _, err := tx.Exec(`DELETE FROM project_variables WHERE user_id=? AND host=?`, uid, id); err != nil {
		return nil, err
	}
	res, err := tx.Exec(`DELETE FROM sync_agents WHERE id=? AND user_id=?`, id, uid)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		removed = append(removed, id)
	}
	return removed, nil
}

// MarkVMKept records that a VM's host shut it down and kept its disk, with why and what the disk takes. An id that
// is not one of the account's VMs, or is one that was destroyed, is ErrUnknownMachine.
func (s *Store) MarkVMKept(uid int64, id, because string, bytes, at int64) error {
	return s.setVMKept(uid, id, because, bytes, at)
}

// ClearVMKept records that a kept VM was started again.
func (s *Store) ClearVMKept(uid int64, id string) error { return s.setVMKept(uid, id, "", 0, 0) }

func (s *Store) setVMKept(uid int64, id, because string, bytes, at int64) error {
	r, err := s.db.Exec(`UPDATE sync_agents SET kept_at=?,kept_because=?,kept_bytes=? WHERE id=? AND user_id=? AND parent_id<>'' AND gone_at=0`, at, because, bytes, id, uid)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrUnknownMachine
	}
	return nil
}

// MarkVMGone is what the controller does once a VM's host has destroyed it. A VM with a session that can still be
// opened keeps its record, marked gone, so that what its sessions said stays readable: it loses its secret, its
// work and its projects, and its live sessions end. A VM with none is removed, as a machine is. An id that is not
// one of the account's VMs is ErrUnknownMachine.
func (s *Store) MarkVMGone(uid int64, id string) error {
	return s.withTx(func(tx *sql.Tx) error {
		var gone int64
		err := tx.QueryRow(`SELECT gone_at FROM sync_agents WHERE id=? AND user_id=? AND parent_id<>''`, id, uid).Scan(&gone)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrUnknownMachine
		}
		if err != nil || gone > 0 {
			return err
		}
		if open, err := vmHasOpenSessionTx(tx, uid, id); err != nil {
			return err
		} else if !open {
			_, err = revokeSyncAgentTx(tx, uid, id)
			return err
		}
		if err := endSyncJobsTx(tx, "cancelled", "VM destroyed.", `j.agent_id=? AND j.user_id=? AND j.status IN ('queued','running','awaiting-approval')`, id, uid); err != nil {
			return err
		}
		if err := clearDeskSessionsForAgentTx(tx, uid, id); err != nil {
			return err
		}
		if err := forgetVMVariablesOfTx(tx, uid, id); err != nil {
			return err
		}
		at := now()
		if _, err := tx.Exec(`UPDATE sync_agents SET origin=COALESCE((SELECT CASE WHEN origin<>'' THEN origin ELSE remote END FROM folder_projects
			WHERE user_id=?1 AND host=?2 AND (origin<>'' OR remote<>'') ORDER BY position LIMIT 1),'') WHERE user_id=?1 AND id=?2`, uid, id); err != nil {
			return err
		}
		for _, q := range []string{
			// Its projects were folders on the disk that went, and what it last reported is about a VM that is not there.
			`DELETE FROM folder_projects WHERE user_id=?2 AND host=?3`,
			`DELETE FROM remote_agent_capabilities WHERE user_id=?2 AND agent_id=?3`,
			`UPDATE terminal_sessions SET state='ended',updated_at=?1 WHERE user_id=?2 AND agent_id=?3 AND state IN ('creating','running','end_requested')`,
			`UPDATE sync_agents SET gone_at=?1,secret_hash='' WHERE user_id=?2 AND id=?3`,
		} {
			if _, err := tx.Exec(q, at, uid, id); err != nil {
				return err
			}
		}
		// An end the VM never answered is finished by its going, and a session that was to leave history leaves it.
		if _, err := tx.Exec(`UPDATE terminal_operations SET state='succeeded',result_code='ok',updated_at=? WHERE user_id=? AND agent_id=? AND kind='end' AND state='pending'`, at, uid, id); err != nil {
			return err
		}
		leaving, err := stringsTx(tx, `SELECT DISTINCT session_id FROM terminal_operations WHERE user_id=? AND agent_id=? AND kind='end' AND parameters='{"removeHistory":true}'`, uid, id)
		if err != nil {
			return err
		}
		for _, session := range leaving {
			if err := archiveTerminalOnClose(tx, uid, id, session); err != nil {
				return err
			}
		}
		return nil
	})
}

// vmHasOpenSessionTx says whether a machine has a session the person can still open: one that is not archived.
func vmHasOpenSessionTx(tx *sql.Tx, uid int64, id string) (open bool, err error) {
	err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM terminal_sessions t WHERE t.user_id=? AND t.agent_id=?
		AND NOT EXISTS(SELECT 1 FROM terminal_session_archives a WHERE a.session_id=t.id))`, uid, id).Scan(&open)
	return open, err
}

// dropGoneVMTx removes a destroyed VM's record once none of its sessions can be opened. It does nothing for any
// other machine.
func dropGoneVMTx(tx *sql.Tx, uid int64, id string) error {
	var gone bool
	if err := tx.QueryRow(`SELECT gone_at>0 FROM sync_agents WHERE id=? AND user_id=?`, id, uid).Scan(&gone); err != nil || !gone {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	if open, err := vmHasOpenSessionTx(tx, uid, id); err != nil || open {
		return err
	}
	_, err := revokeSyncAgentTx(tx, uid, id)
	return err
}

func vmIDsTx(tx *sql.Tx, uid int64, parent string) ([]string, error) {
	return stringsTx(tx, `SELECT id FROM sync_agents WHERE user_id=? AND parent_id=? AND parent_id<>''`, uid, parent)
}

// stringsTx answers a query of one text column.
func stringsTx(tx *sql.Tx, query string, args ...any) ([]string, error) {
	rows, err := tx.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// VMsOf is the VMs a machine hosts: the machines enrolled as its children. A destroyed VM is not among them.
func (s *Store) VMsOf(uid int64, parentID string) ([]SyncAgent, error) {
	out := []SyncAgent{}
	if parentID == "" {
		return out, nil
	}
	rows, err := s.db.Query(`SELECT `+agentCols+` FROM sync_agents WHERE user_id=? AND parent_id=? AND gone_at=0 ORDER BY host`, uid, parentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		a, err := scanAgent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// AgentSecretHash is the stored hash of an enrolled machine's secret, read so a
// controller can prove it holds the record (see internal/syncproof). It is
// never returned to a caller outside the server. A machine whose account is
// disabled has no usable record, and neither has a destroyed VM.
func (s *Store) AgentSecretHash(id string) (string, bool, error) {
	var h string
	// The read pool: the proof route needs no credential, so it must not queue on the write connection.
	err := s.read.QueryRow(`SELECT a.secret_hash FROM sync_agents a JOIN users u ON u.id=a.user_id WHERE a.id=? AND a.gone_at=0 AND u.disabled_at=0`, id).Scan(&h)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return h, err == nil, err
}
