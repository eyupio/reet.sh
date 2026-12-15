package store

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// CoreRestoreRequest asks one machine to put back the folder a confirmed
// update set aside. Revision is the version to put back and FromRevision the
// one installed now, as in an update.
type CoreRestoreRequest struct {
	UpdateID     string `json:"updateId"`
	Name         string `json:"name"`
	Revision     string `json:"revision"`
	FromRevision string `json:"fromRevision"`
	Version      int64  `json:"version"`
	ReportedAt   int64  `json:"reportedAt"`
}

type CoreRestoreReceipt struct {
	ID           string `json:"id"`
	UpdateID     string `json:"updateId"`
	Name         string `json:"name"`
	Revision     string `json:"revision"`
	FromRevision string `json:"fromRevision"`
	State        string `json:"state"`
	ExpiresAt    int64  `json:"expiresAt"`
}

// CoreRestoreGrant carries no files: the machine already holds both folders,
// and each must still have the content the controller verified.
type CoreRestoreGrant struct {
	ID         string `json:"id"`
	UpdateID   string `json:"updateId"`
	Name       string `json:"name"`
	ExpiresAt  int64  `json:"expiresAt"`
	Digest     string `json:"digest"`
	FromDigest string `json:"fromDigest"`
}

type coreRestoreRow struct {
	receipt            CoreRestoreReceipt
	digest, fromDigest string
	version            int64
	claimUntil         int64
}

const coreRestoresTable = `CREATE TABLE IF NOT EXISTS skill_core_restores (
	agent_id TEXT PRIMARY KEY REFERENCES sync_agents(id) ON DELETE CASCADE,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	id TEXT NOT NULL, update_id TEXT NOT NULL, name TEXT NOT NULL,
	revision TEXT NOT NULL, from_revision TEXT NOT NULL,
	digest TEXT NOT NULL, from_digest TEXT NOT NULL,
	version INTEGER NOT NULL, state TEXT NOT NULL,
	expires_at INTEGER NOT NULL, claim_until INTEGER NOT NULL DEFAULT 0
)`

// ValidCoreReceiptID reports whether id is one this store hands out, and so
// safe as one folder name on a machine.
func ValidCoreReceiptID(id string) bool {
	return id != "" && len(id) <= 64 && strings.Trim(id, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") == ""
}

func readCoreRestore(q interface {
	QueryRow(string, ...any) *sql.Row
}, uid int64, agent string, at time.Time) (*coreRestoreRow, error) {
	var r coreRestoreRow
	v := &r.receipt
	err := q.QueryRow(`SELECT id,update_id,name,revision,from_revision,state,expires_at,digest,from_digest,version,claim_until
		FROM skill_core_restores WHERE user_id=? AND agent_id=?`, uid, agent).Scan(&v.ID, &v.UpdateID, &v.Name, &v.Revision,
		&v.FromRevision, &v.State, &v.ExpiresAt, &r.digest, &r.fromDigest, &r.version, &r.claimUntil)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if v.State == "waiting" && v.ExpiresAt <= at.UnixMilli() {
		v.State = "expired"
	} else if v.State == "claimed" && r.claimUntil <= at.UnixMilli() {
		v.State = "unconfirmed"
	}
	return &r, nil
}

func (r *coreRestoreRow) live() bool {
	return r != nil && (r.receipt.State == "waiting" || r.receipt.State == "claimed")
}

// restorableCoreUpdate checks everything the controller can see: the machine
// still follows Core at this version, the update's receipt is confirmed and is
// still what Reet last installed there, a fresh scan shows that installation
// unedited, and both versions are still held. It returns their digests.
func restorableCoreUpdate(tx *sql.Tx, uid int64, agent string, in CoreRestoreRequest, at time.Time) (digest, fromDigest string, err error) {
	c, err := compareForCoreAdd(tx, uid, agent, in.Version, in.ReportedAt, at)
	if err != nil {
		return "", "", err
	}
	unedited := false
	for _, e := range c.Entries {
		if e.Name == in.Name && (e.Action == "match" && e.Revision == in.FromRevision || e.Action == "update" && e.FromRevision == in.FromRevision) {
			unedited = true
		}
	}
	var confirmed bool
	if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM skill_core_add_items a
		JOIN skill_core_add_from f ON f.agent_id=a.agent_id AND f.id=a.id
		JOIN skill_core_installs i ON i.agent_id=a.agent_id AND i.name=a.name AND i.revision=a.revision
		WHERE a.user_id=? AND a.agent_id=? AND a.id=? AND a.name=? AND a.state='updated' AND a.revision=? AND f.revision=?)`,
		uid, agent, in.UpdateID, in.Name, in.FromRevision, in.Revision).Scan(&confirmed); err != nil {
		return "", "", err
	}
	if !unedited || !confirmed {
		return "", "", ErrCoreAddChanged
	}
	for _, v := range []struct{ id, out *string }{{&in.Revision, &digest}, {&in.FromRevision, &fromDigest}} {
		err := tx.QueryRow(`SELECT manifest_digest FROM private_skill_revisions WHERE user_id=? AND id=?`, uid, *v.id).Scan(v.out)
		if errors.Is(err, sql.ErrNoRows) {
			return "", "", ErrCoreAddChanged
		}
		if err != nil {
			return "", "", err
		}
	}
	return digest, fromDigest, nil
}

func (r *coreRestoreRow) request() CoreRestoreRequest {
	v := r.receipt
	return CoreRestoreRequest{UpdateID: v.UpdateID, Name: v.Name, Revision: v.Revision, FromRevision: v.FromRevision, Version: r.version}
}

// stillRestorable is the check again, at claim and during placement.
func stillRestorable(tx *sql.Tx, uid int64, agent string, r *coreRestoreRow, at time.Time) (bool, error) {
	digest, fromDigest, err := restorableCoreUpdate(tx, uid, agent, r.request(), at)
	if errors.Is(err, ErrCoreAddChanged) || errors.Is(err, ErrCoreSkillSelection) {
		return false, nil
	}
	return err == nil && digest == r.digest && fromDigest == r.fromDigest, err
}

func (s *Store) RequestCoreRestoreFor(uid int64, agent string, in CoreRestoreRequest, at time.Time) (out *CoreRestoreReceipt, err error) {
	// A VM is thrown away, not repaired: nothing is restored inside one.
	if isVM(s.db, uid, agent) {
		return nil, ErrRemoteNotFound
	}
	if !ValidCoreReceiptID(in.UpdateID) || !validCoreSkillName(in.Name) || !PrivateSkillIDValid(in.Revision) ||
		!PrivateSkillIDValid(in.FromRevision) || in.Revision == in.FromRevision || in.ReportedAt <= 0 {
		return nil, ErrCoreSkillSelection
	}
	err = s.withTx(func(tx *sql.Tx) error {
		if err := privateSkillOwner(tx, uid); err != nil {
			return err
		}
		prior, err := readCoreRestore(tx, uid, agent, at)
		if err != nil {
			return err
		}
		if prior.live() {
			if prior.request() == (CoreRestoreRequest{UpdateID: in.UpdateID, Name: in.Name, Revision: in.Revision, FromRevision: in.FromRevision, Version: in.Version}) {
				out = &prior.receipt
				return nil
			}
			return ErrCoreAddBusy
		}
		adds, err := readCoreAdds(tx, uid, agent)
		if err != nil {
			return err
		}
		if old := coreAddSummary(adds, at); old != nil && (old.State == "waiting" || old.State == "claimed") {
			return ErrCoreAddBusy
		}
		digest, fromDigest, err := restorableCoreUpdate(tx, uid, agent, in, at)
		if err != nil {
			return err
		}
		out = &CoreRestoreReceipt{ID: rand.Text(), UpdateID: in.UpdateID, Name: in.Name, Revision: in.Revision,
			FromRevision: in.FromRevision, State: "waiting", ExpiresAt: at.Add(coreAddWindow).UnixMilli()}
		_, err = tx.Exec(`INSERT OR REPLACE INTO skill_core_restores(agent_id,user_id,id,update_id,name,revision,from_revision,digest,from_digest,version,state,expires_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, agent, uid, out.ID, out.UpdateID, out.Name, out.Revision, out.FromRevision, digest, fromDigest, in.Version, out.State, out.ExpiresAt)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) CoreRestoreReceiptFor(uid int64, agent string, at time.Time) (*CoreRestoreReceipt, error) {
	r, err := readCoreRestore(s.db, uid, agent, at)
	if r == nil {
		return nil, err
	}
	return &r.receipt, err
}

// NextCoreRestoreFor names the restore this machine may claim now, if any.
func (s *Store) NextCoreRestoreFor(uid int64, agent string, at time.Time) (string, error) {
	r, err := readCoreRestore(s.db, uid, agent, at)
	if r == nil || r.receipt.State != "waiting" {
		return "", err
	}
	return r.receipt.ID, nil
}

func (s *Store) ClaimCoreRestoreFor(uid int64, agent, id string, at time.Time) (grant *CoreRestoreGrant, err error) {
	err = s.withTx(func(tx *sql.Tx) error {
		r, err := readCoreRestore(tx, uid, agent, at)
		if err != nil || r == nil || r.receipt.ID != id || r.receipt.State != "waiting" {
			return err
		}
		ok, err := stillRestorable(tx, uid, agent, r, at)
		if err != nil {
			return err
		}
		state := "changed"
		until := min(r.receipt.ExpiresAt, at.Add(coreAddClaimWindow).UnixMilli())
		if ok {
			state = "claimed"
			grant = &CoreRestoreGrant{ID: id, UpdateID: r.receipt.UpdateID, Name: r.receipt.Name, ExpiresAt: until, Digest: r.digest, FromDigest: r.fromDigest}
		}
		_, err = tx.Exec(`UPDATE skill_core_restores SET state=?,claim_until=? WHERE user_id=? AND agent_id=? AND id=?`, state, until, uid, agent, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return grant, nil
}

// FinishCoreRestoreFor records what the machine says happened. Only a restore
// it confirms changes what Reet holds as installed there; Core is not touched.
func (s *Store) FinishCoreRestoreFor(uid int64, agent, id, state string) error {
	switch state {
	case "restored", "local-changed", "backup-changed", "check-backup", "occupied", "blocked", "failed":
	default:
		return ErrCoreAddChanged
	}
	return s.withTx(func(tx *sql.Tx) error {
		// A late answer still counts: the claim's window only decides what is shown until then.
		res, err := tx.Exec(`UPDATE skill_core_restores SET state=? WHERE user_id=? AND agent_id=? AND id=? AND state='claimed'`, state, uid, agent, id)
		if err != nil || state != "restored" {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return nil
		}
		_, err = tx.Exec(`UPDATE skill_core_installs SET revision=(SELECT revision FROM skill_core_restores WHERE agent_id=?1)
			WHERE agent_id=?1 AND user_id=?2 AND name=(SELECT name FROM skill_core_restores WHERE agent_id=?1)`, agent, uid)
		return err
	})
}

func (s *Store) ValidateCoreRestoreFor(uid int64, agent, id string, at time.Time) (valid bool, err error) {
	err = s.withReadTx(func(tx *sql.Tx) error {
		r, err := readCoreRestore(tx, uid, agent, at)
		if err != nil || r == nil || r.receipt.ID != id || r.receipt.State != "claimed" {
			return err
		}
		valid, err = stillRestorable(tx, uid, agent, r, at)
		return err
	})
	return
}
