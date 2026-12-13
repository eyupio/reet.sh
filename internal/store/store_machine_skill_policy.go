package store

import (
	"database/sql"
	"errors"
)

type SkillPolicy string

const (
	SkillPolicyLegacy SkillPolicy = "legacy"
	SkillPolicyScan   SkillPolicy = "scan-only"
	SkillPolicyBackup SkillPolicy = "backup-only"
	SkillPolicyCore   SkillPolicy = "follow-core"
)

var (
	ErrSkillPolicy        = errors.New("Choose Scan only, Backup only or Follow Core.")
	ErrSkillPolicyChanged = errors.New("The machine setting has changed. Reopen the review before saving.")
)

func machineSkillPolicy(q privateSkillQuery, uid int64, agent string) (SkillPolicy, error) {
	var policy SkillPolicy
	err := q.QueryRow(`SELECT skill_policy FROM sync_agents WHERE user_id=? AND id=?`, uid, agent).Scan(&policy)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrRemoteNotFound
	}
	return policy, err
}

// SetMachineSkillPolicyFor changes exactly one enrolment. A stale page cannot
// replace a more recent choice. Legacy is preserved but cannot be opted into.
func (s *Store) SetMachineSkillPolicyFor(uid int64, agent string, expected, next SkillPolicy) error {
	switch next {
	case SkillPolicyScan, SkillPolicyBackup, SkillPolicyCore:
	default:
		return ErrSkillPolicy
	}
	return s.withTx(func(tx *sql.Tx) error {
		current, err := machineSkillPolicy(tx, uid, agent)
		if err != nil {
			return err
		}
		if current != expected {
			return ErrSkillPolicyChanged
		}
		if current == next {
			return nil
		}
		if _, err = tx.Exec(`UPDATE sync_agents SET skill_policy=? WHERE user_id=? AND id=?`, next, uid, agent); err != nil {
			return err
		}
		// Leaving Follow Core invalidates grants even if the mode is selected again.
		if current == SkillPolicyCore {
			_, err = tx.Exec(`UPDATE skill_core_add_items SET state=CASE state WHEN 'waiting' THEN 'changed' ELSE state END,
				claim_until=0 WHERE user_id=? AND agent_id=? AND state IN ('waiting','claimed')`, uid, agent)
		}
		return err
	})
}
