package store

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"time"

	"github.com/eyupio/reet.sh/internal/skillbackup"
)

var ErrCoreAddChanged = errors.New("The preview changed or this machine cannot add Core skills. Refresh its review.")
var ErrCoreAddBusy = errors.New("This machine already has an addition in progress.")

const coreAddWindow = 3 * time.Minute

type CoreAddRequest struct {
	Version    int64  `json:"version"`
	ReportedAt int64  `json:"reportedAt"`
	Name       string `json:"name"`
	Revision   string `json:"revision"`
}

type CoreAddReceipt struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Revision  string `json:"revision"`
	State     string `json:"state"`
	ExpiresAt int64  `json:"expiresAt"`
}

type CoreAddGrant struct {
	ID        string           `json:"id"`
	ExpiresAt int64            `json:"expiresAt"`
	Copy      skillbackup.Copy `json:"copy"`
}

func (s *Store) migrateCoreAdds() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS skill_core_adds (
		agent_id TEXT PRIMARY KEY REFERENCES sync_agents(id) ON DELETE CASCADE,
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		id TEXT NOT NULL,
		version INTEGER NOT NULL,
		reported_at INTEGER NOT NULL,
		name TEXT NOT NULL,
		revision TEXT NOT NULL,
		state TEXT NOT NULL,
		expires_at INTEGER NOT NULL
	)`)
	return err
}

func readCoreAdd(q privateSkillQuery, uid int64, agent string) (rc CoreAddReceipt, request CoreAddRequest, err error) {
	err = q.QueryRow(`SELECT id,name,revision,state,expires_at,version,reported_at FROM skill_core_adds WHERE user_id=? AND agent_id=?`,
		uid, agent).Scan(&rc.ID, &rc.Name, &rc.Revision, &rc.State, &rc.ExpiresAt, &request.Version, &request.ReportedAt)
	request.Name, request.Revision = rc.Name, rc.Revision
	return
}

func currentCoreAdd(tx *sql.Tx, uid int64, agent string, in CoreAddRequest, at time.Time, exactReport bool) (DesiredSkill, error) {
	mode, err := machineSkillPolicy(tx, uid, agent)
	if err != nil {
		return DesiredSkill{}, err
	}
	if mode != SkillPolicyCore {
		return DesiredSkill{}, ErrCoreAddChanged
	}
	var c SharedSkillComparison
	if err := compareSharedSkillFiles(tx, uid, agent, at, &c); err != nil {
		return DesiredSkill{}, err
	}
	if c.State != "compared" || c.Core.Version != in.Version || (exactReport && c.ReportedAt != in.ReportedAt) {
		return DesiredSkill{}, ErrCoreAddChanged
	}
	for _, e := range c.Core.Entries {
		if e.Name != in.Name || e.Revision != in.Revision || e.Action != "candidate" {
			continue
		}
		core, err := readCoreSkills(tx, uid)
		if err != nil {
			return DesiredSkill{}, err
		}
		for _, m := range core.Members {
			if m.Name == in.Name && m.Revision == in.Revision {
				return coreSkillSource(tx, uid, m)
			}
		}
	}
	return DesiredSkill{}, ErrCoreAddChanged
}

func (s *Store) RequestCoreAddFor(uid int64, agent string, in CoreAddRequest, at time.Time) (out CoreAddReceipt, err error) {
	err = s.withTx(func(tx *sql.Tx) error {
		if err := privateSkillOwner(tx, uid); err != nil {
			return err
		}
		if _, err := currentCoreAdd(tx, uid, agent, in, at, true); err != nil {
			return err
		}
		prior, other, err := readCoreAdd(tx, uid, agent)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err == nil && prior.ExpiresAt > at.UnixMilli() && (prior.State == "waiting" || prior.State == "claimed") {
			if other == in {
				out = prior
				return nil
			}
			return ErrCoreAddBusy
		}
		out = CoreAddReceipt{ID: rand.Text(), Name: in.Name, Revision: in.Revision, State: "waiting", ExpiresAt: at.Add(coreAddWindow).UnixMilli()}
		_, err = tx.Exec(`INSERT INTO skill_core_adds(agent_id,user_id,id,version,reported_at,name,revision,state,expires_at)
			VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(agent_id) DO UPDATE SET
			id=excluded.id,version=excluded.version,reported_at=excluded.reported_at,name=excluded.name,
			revision=excluded.revision,state=excluded.state,expires_at=excluded.expires_at`,
			agent, uid, out.ID, in.Version, in.ReportedAt, out.Name, out.Revision, out.State, out.ExpiresAt)
		return err
	})
	return
}

func (s *Store) CoreAddReceiptFor(uid int64, agent string, at time.Time) (*CoreAddReceipt, error) {
	r, _, err := readCoreAdd(s.db, uid, agent)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if r.ExpiresAt <= at.UnixMilli() {
		if r.State == "waiting" {
			r.State = "expired"
		} else if r.State == "claimed" {
			r.State = "unconfirmed"
		}
	}
	return &r, nil
}

func (s *Store) ClaimCoreAddFor(uid int64, agent string, id string, at time.Time) (*CoreAddGrant, error) {
	var rc CoreAddReceipt
	var d DesiredSkill
	err := s.withTx(func(tx *sql.Tx) error {
		r, in, err := readCoreAdd(tx, uid, agent)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if r.ID != id || r.State != "waiting" || r.ExpiresAt <= at.UnixMilli() {
			return nil
		}
		d, err = currentCoreAdd(tx, uid, agent, in, at, false)
		state := "claimed"
		if errors.Is(err, ErrCoreAddChanged) || errors.Is(err, ErrCoreSkillSelection) {
			state = "changed"
		} else if err != nil {
			return err
		} else {
			rc = r
		}
		_, err = tx.Exec(`UPDATE skill_core_adds SET state=? WHERE user_id=? AND agent_id=? AND id=?`, state, uid, agent, r.ID)
		return err
	})
	if err != nil || rc.ID == "" {
		return nil, err
	}
	revision, err := s.PrivateSkillRevisionFor(uid, d.Bundle, d.Revision)
	if err != nil || revision.ManifestDigest != d.Digest {
		_ = s.FinishCoreAddFor(uid, agent, id, "failed")
		return nil, err
	}
	return &CoreAddGrant{ID: rc.ID, ExpiresAt: rc.ExpiresAt, Copy: skillbackup.Copy{
		Version: 1, Name: d.Name, Revision: d.Revision, SavedAt: revision.CreatedAt, Digest: d.Digest, Files: revision.Files,
	}}, nil
}

func (s *Store) FinishCoreAddFor(uid int64, agent, id, state string) error {
	switch state {
	case "added", "occupied", "blocked", "failed":
	default:
		return ErrCoreAddChanged
	}
	_, err := s.db.Exec(`UPDATE skill_core_adds SET state=? WHERE user_id=? AND agent_id=? AND id=? AND state='claimed'`,
		state, uid, agent, id)
	return err
}

func (s *Store) ValidateCoreAddFor(uid int64, agent, id string, at time.Time) (valid bool, err error) {
	err = s.withReadTx(func(tx *sql.Tx) error {
		rc, in, err := readCoreAdd(tx, uid, agent)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if rc.ID != id || rc.State != "claimed" || rc.ExpiresAt <= at.UnixMilli() {
			return nil
		}
		_, err = currentCoreAdd(tx, uid, agent, in, at, false)
		if errors.Is(err, ErrCoreAddChanged) || errors.Is(err, ErrCoreSkillSelection) {
			return nil
		}
		valid = err == nil
		return err
	})
	return
}
