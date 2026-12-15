package store

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/eyupio/reet.sh/internal/skillbackup"
)

var ErrCoreAddChanged = errors.New("The preview changed or this machine cannot make this Core change. Refresh its review.")
var ErrCoreAddBusy = errors.New("This machine already has a Core change in progress.")

const (
	MaxCoreAddBatch    = 8
	coreAddWindow      = 3 * time.Minute
	coreAddBatchWindow = 10 * time.Minute
	coreAddClaimWindow = 90 * time.Second
)

type CoreAddChoice struct {
	Name         string `json:"name"`
	Revision     string `json:"revision"`
	FromRevision string `json:"fromRevision,omitempty"`
}

type CoreAddBatchRequest struct {
	Version    int64           `json:"version"`
	ReportedAt int64           `json:"reportedAt"`
	Choices    []CoreAddChoice `json:"choices"`
}

type CoreAddReceipt struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Revision     string `json:"revision"`
	FromRevision string `json:"fromRevision,omitempty"`
	State        string `json:"state"`
	ExpiresAt    int64  `json:"expiresAt"`
}

type CoreAddGrant struct {
	ID         string           `json:"id"`
	ExpiresAt  int64            `json:"expiresAt"`
	Copy       skillbackup.Copy `json:"copy"`
	FromDigest string           `json:"fromDigest,omitempty"`
	// Restore is set instead of Copy when the grant puts a kept folder back.
	Restore *CoreRestoreGrant `json:"restore,omitempty"`
}

type CoreAddBatchReceipt struct {
	CoreAddReceipt                  // One-entry requests retain their original response shape.
	Items          []CoreAddReceipt `json:"items"`
}

type coreAddRow struct {
	receipt    CoreAddReceipt
	version    int64
	reportedAt int64
	claimUntil int64
}

func (s *Store) migrateCoreAdds() error {
	return s.withTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS skill_core_add_items (
			agent_id TEXT NOT NULL REFERENCES sync_agents(id) ON DELETE CASCADE,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			id TEXT NOT NULL,
			position INTEGER NOT NULL,
			version INTEGER NOT NULL,
			reported_at INTEGER NOT NULL,
			name TEXT NOT NULL,
			revision TEXT NOT NULL,
			state TEXT NOT NULL,
			expires_at INTEGER NOT NULL,
			claim_until INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY(agent_id, position),
			UNIQUE(agent_id, id)
		)`); err != nil {
			return err
		}
		if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS skill_core_add_from (
            agent_id TEXT NOT NULL, id TEXT NOT NULL, revision TEXT NOT NULL,
            PRIMARY KEY(agent_id,id),
            FOREIGN KEY(agent_id,id) REFERENCES skill_core_add_items(agent_id,id) ON DELETE CASCADE
        );
        CREATE TABLE IF NOT EXISTS skill_core_installs (
            agent_id TEXT NOT NULL REFERENCES sync_agents(id) ON DELETE CASCADE,
            user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
            name TEXT NOT NULL, revision TEXT NOT NULL, PRIMARY KEY(agent_id,name)
        )`); err != nil {
			return err
		}
		if _, err := tx.Exec(coreRestoresTable); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='skill_core_adds')`).Scan(&exists); err != nil {
			return err
		}
		if exists {
			// An upgrade retains the receipt, not any unstarted authorisation.
			if _, err := tx.Exec(`INSERT OR IGNORE INTO skill_core_add_items(agent_id,user_id,id,position,version,reported_at,name,revision,state,expires_at)
			SELECT agent_id,user_id,id,0,version,reported_at,name,revision,
			CASE state WHEN 'waiting' THEN 'changed' WHEN 'claimed' THEN 'unconfirmed' ELSE state END,expires_at
			FROM skill_core_adds`); err != nil {
				return err
			}
			_, err := tx.Exec(`DROP TABLE skill_core_adds`)
			if err != nil {
				return err
			}
		}
		// Import the latest confirmed receipts, never a name-only match or a pending grant.
		_, err := tx.Exec(`INSERT OR IGNORE INTO skill_core_installs(agent_id,user_id,name,revision)
            SELECT a.agent_id,a.user_id,a.name,a.revision FROM skill_core_add_items a
            JOIN private_skill_revisions r ON r.user_id=a.user_id AND r.id=a.revision
            WHERE a.state IN ('added','updated')`)
		return err
	})
}

func readCoreAdds(q interface {
	Query(string, ...any) (*sql.Rows, error)
}, uid int64, agent string) ([]coreAddRow, error) {
	rows, err := q.Query(`SELECT a.id,a.name,a.revision,a.state,a.expires_at,a.version,a.reported_at,a.claim_until,COALESCE(f.revision,'')
        FROM skill_core_add_items a LEFT JOIN skill_core_add_from f ON f.agent_id=a.agent_id AND f.id=a.id
        WHERE a.user_id=? AND a.agent_id=? ORDER BY a.position`, uid, agent)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []coreAddRow
	for rows.Next() {
		var r coreAddRow
		v := &r.receipt
		if err := rows.Scan(&v.ID, &v.Name, &v.Revision, &v.State, &v.ExpiresAt, &r.version, &r.reportedAt, &r.claimUntil, &v.FromRevision); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (r coreAddRow) visible(at time.Time) CoreAddReceipt {
	out := r.receipt
	if out.State == "waiting" && out.ExpiresAt <= at.UnixMilli() {
		out.State = "expired"
	} else if out.State == "claimed" && r.claimUntil <= at.UnixMilli() {
		out.State = "unconfirmed"
	}
	return out
}

func coreAddSummary(rows []coreAddRow, at time.Time) *CoreAddBatchReceipt {
	if len(rows) == 0 {
		return nil
	}
	out := &CoreAddBatchReceipt{CoreAddReceipt: rows[0].visible(at), Items: make([]CoreAddReceipt, 0, len(rows))}
	if len(rows) > 1 {
		out.State = "finished"
	}
	for _, r := range rows {
		item := r.visible(at)
		out.Items = append(out.Items, item)
		if item.State == "claimed" || item.State == "waiting" && out.State != "claimed" {
			out.State = item.State
		}
	}
	return out
}

// Do not issue a second grant while a previous one can still write.
func nextCoreAdd(rows []coreAddRow, at time.Time) (coreAddRow, bool) {
	var next coreAddRow
	for _, r := range rows {
		switch r.visible(at).State {
		case "claimed":
			return coreAddRow{}, false
		case "waiting":
			if next.receipt.ID == "" {
				next = r
			}
		}
	}
	return next, next.receipt.ID != ""
}

func compareForCoreAdd(tx *sql.Tx, uid int64, agent string, version, reportedAt int64, at time.Time) (CoreSkillPreview, error) {
	mode, err := machineSkillPolicy(tx, uid, agent)
	if err != nil {
		return CoreSkillPreview{}, err
	}
	if mode != SkillPolicyCore {
		return CoreSkillPreview{}, ErrCoreAddChanged
	}
	var c SharedSkillComparison
	if err := compareSharedSkillFiles(tx, uid, agent, at, &c); err != nil {
		return CoreSkillPreview{}, err
	}
	if c.State != "compared" || c.Core.Version != version || (reportedAt != 0 && c.ReportedAt != reportedAt) {
		return CoreSkillPreview{}, ErrCoreAddChanged
	}
	return c.Core, nil
}

func eligibleCoreAdd(c CoreSkillPreview, choice CoreAddChoice) (FirstSkillSyncEntry, bool) {
	for _, e := range c.Entries {
		if e.Name != choice.Name || e.Revision != choice.Revision {
			continue
		}
		if choice.FromRevision == "" && e.Action == "candidate" ||
			choice.FromRevision != "" && e.Action == "update" && e.FromRevision == choice.FromRevision {
			return e, true
		}
	}
	return FirstSkillSyncEntry{}, false
}

func currentCoreAdd(tx *sql.Tx, uid int64, agent string, in coreAddRow, at time.Time) (DesiredSkill, string, error) {
	c, err := compareForCoreAdd(tx, uid, agent, in.version, 0, at)
	if err != nil {
		return DesiredSkill{}, "", err
	}
	e, ok := eligibleCoreAdd(c, CoreAddChoice{Name: in.receipt.Name, Revision: in.receipt.Revision, FromRevision: in.receipt.FromRevision})
	if !ok {
		return DesiredSkill{}, "", ErrCoreAddChanged
	}
	core, err := readCoreSkills(tx, uid)
	if err != nil {
		return DesiredSkill{}, "", err
	}
	for _, m := range core.Members {
		if m.Name == in.receipt.Name && m.Revision == in.receipt.Revision {
			d, err := coreSkillSource(tx, uid, m)
			return d, e.fromDigest, err
		}
	}
	return DesiredSkill{}, "", ErrCoreAddChanged
}

func (s *Store) RequestCoreAddBatchFor(uid int64, agent string, in CoreAddBatchRequest, at time.Time) (out *CoreAddBatchReceipt, err error) {
	// A VM is not a machine a person adds skills to; with none asked for, its poll is offered none.
	if isVM(s.db, uid, agent) {
		return nil, ErrRemoteNotFound
	}
	if len(in.Choices) == 0 || len(in.Choices) > MaxCoreAddBatch || in.ReportedAt <= 0 {
		return nil, ErrCoreSkillSelection
	}
	seen := map[string]bool{}
	for _, choice := range in.Choices {
		key := skillNameFold(choice.Name)
		if seen[key] || !validCoreSkillName(choice.Name) || !PrivateSkillIDValid(choice.Revision) ||
			choice.FromRevision != "" && (len(in.Choices) != 1 || !PrivateSkillIDValid(choice.FromRevision)) {
			return nil, ErrCoreSkillSelection
		}
		seen[key] = true
	}
	err = s.withTx(func(tx *sql.Tx) error {
		if err := privateSkillOwner(tx, uid); err != nil {
			return err
		}
		prior, err := readCoreAdds(tx, uid, agent)
		if err != nil {
			return err
		}
		if old := coreAddSummary(prior, at); old != nil && (old.State == "waiting" || old.State == "claimed") {
			if slices.EqualFunc(prior, in.Choices, func(row coreAddRow, c CoreAddChoice) bool {
				return row.receipt.Name == c.Name && row.receipt.Revision == c.Revision && row.receipt.FromRevision == c.FromRevision &&
					row.version == in.Version && row.reportedAt == in.ReportedAt
			}) {
				out = old
				return nil
			}
			return ErrCoreAddBusy
		}
		// A restore in progress moves the same folders.
		if restore, err := readCoreRestore(tx, uid, agent, at); err != nil {
			return err
		} else if restore.live() {
			return ErrCoreAddBusy
		}
		c, err := compareForCoreAdd(tx, uid, agent, in.Version, in.ReportedAt, at)
		if err != nil {
			return err
		}
		for _, choice := range in.Choices {
			if _, ok := eligibleCoreAdd(c, choice); !ok {
				return ErrCoreAddChanged
			}
		}
		if _, err := tx.Exec(`DELETE FROM skill_core_add_items WHERE user_id=? AND agent_id=?`, uid, agent); err != nil {
			return err
		}
		window := coreAddWindow
		if len(in.Choices) > 1 {
			window = coreAddBatchWindow
		}
		var batch []coreAddRow
		for pos, c := range in.Choices {
			row := coreAddRow{receipt: CoreAddReceipt{ID: rand.Text(), Name: c.Name, Revision: c.Revision, FromRevision: c.FromRevision, State: "waiting", ExpiresAt: at.Add(window).UnixMilli()}}
			v := row.receipt
			if _, err := tx.Exec(`INSERT INTO skill_core_add_items(agent_id,user_id,id,position,version,reported_at,name,revision,state,expires_at)
				VALUES(?,?,?,?,?,?,?,?,?,?)`, agent, uid, v.ID, pos, in.Version, in.ReportedAt, v.Name, v.Revision, v.State, v.ExpiresAt); err != nil {
				return err
			}
			if c.FromRevision != "" {
				if _, err := tx.Exec(`INSERT INTO skill_core_add_from(agent_id,id,revision) VALUES(?,?,?)`, agent, v.ID, c.FromRevision); err != nil {
					return err
				}
			}
			batch = append(batch, row)
		}
		out = coreAddSummary(batch, at)
		return nil
	})
	return
}

func (s *Store) CoreAddReceiptFor(uid int64, agent string, at time.Time) (*CoreAddBatchReceipt, error) {
	rows, err := readCoreAdds(s.db, uid, agent)
	return coreAddSummary(rows, at), err
}

func (s *Store) NextCoreAddFor(uid int64, agent string, at time.Time, allowUpdate bool) (string, error) {
	rows, err := readCoreAdds(s.db, uid, agent)
	r, _ := nextCoreAdd(rows, at)
	if r.receipt.FromRevision != "" && !allowUpdate {
		return "", err
	}
	return r.receipt.ID, err
}

func (s *Store) ClaimCoreAddFor(uid int64, agent string, id string, at time.Time, allowUpdate bool) (*CoreAddGrant, error) {
	var rc CoreAddReceipt
	var d DesiredSkill
	var fromDigest string
	err := s.withTx(func(tx *sql.Tx) error {
		rows, err := readCoreAdds(tx, uid, agent)
		if err != nil {
			return err
		}
		r, ok := nextCoreAdd(rows, at)
		if !ok || r.receipt.ID != id || r.receipt.FromRevision != "" && !allowUpdate {
			return nil
		}
		d, fromDigest, err = currentCoreAdd(tx, uid, agent, r, at)
		state := "claimed"
		until := min(r.receipt.ExpiresAt, at.Add(coreAddClaimWindow).UnixMilli())
		if errors.Is(err, ErrCoreAddChanged) || errors.Is(err, ErrCoreSkillSelection) {
			state = "changed"
		} else if err != nil {
			return err
		} else {
			rc = r.receipt
			rc.ExpiresAt = until
		}
		_, err = tx.Exec(`UPDATE skill_core_add_items SET state=?,claim_until=? WHERE user_id=? AND agent_id=? AND id=?`, state, until, uid, agent, id)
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
	return &CoreAddGrant{ID: rc.ID, ExpiresAt: rc.ExpiresAt, FromDigest: fromDigest, Copy: skillbackup.Copy{
		Version: 1, Name: d.Name, Revision: d.Revision, SavedAt: revision.CreatedAt, Digest: d.Digest, Files: revision.Files,
	}}, nil
}

func (s *Store) FinishCoreAddFor(uid int64, agent, id, state string) error {
	switch state {
	case "added", "updated", "local-changed", "check-backup", "occupied", "blocked", "failed":
	default:
		return ErrCoreAddChanged
	}
	return s.withTx(func(tx *sql.Tx) error {
		rows, err := readCoreAdds(tx, uid, agent)
		if err != nil {
			return err
		}
		for _, row := range rows {
			v := row.receipt
			if v.ID != id || v.State != "claimed" {
				continue
			}
			if state == "added" && v.FromRevision != "" || state == "updated" && v.FromRevision == "" {
				return ErrCoreAddChanged
			}
			if _, err := tx.Exec(`UPDATE skill_core_add_items SET state=? WHERE user_id=? AND agent_id=? AND id=?`, state, uid, agent, id); err != nil {
				return err
			}
			if state == "added" || state == "updated" {
				_, err = tx.Exec(`INSERT INTO skill_core_installs(agent_id,user_id,name,revision) VALUES(?,?,?,?)
                    ON CONFLICT(agent_id,name) DO UPDATE SET revision=excluded.revision`, agent, uid, v.Name, v.Revision)
				return err
			}
			return nil
		}
		return nil
	})
}

func (s *Store) ValidateCoreAddFor(uid int64, agent, id string, at time.Time) (valid bool, err error) {
	err = s.withReadTx(func(tx *sql.Tx) error {
		rows, err := readCoreAdds(tx, uid, agent)
		if err != nil {
			return err
		}
		for _, r := range rows {
			if r.receipt.ID != id || r.visible(at).State != "claimed" {
				continue
			}
			_, _, err := currentCoreAdd(tx, uid, agent, r, at)
			if errors.Is(err, ErrCoreAddChanged) || errors.Is(err, ErrCoreSkillSelection) {
				return nil
			}
			valid = err == nil
			return err
		}
		return nil
	})
	return
}
