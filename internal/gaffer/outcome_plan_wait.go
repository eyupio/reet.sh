package gaffer

import (
	"time"

	"github.com/eyupio/reet.sh/internal/store"
)

// planUsedUp names the agent whose plan has nothing left for the stage a
// pipeline is about to start, and when that plan starts again, zero when the
// machine did not say. It answers "" unless the first choice and every backup
// have fresh figures that say so: a backup without figures is still tried after
// a usage limit, so work that has one starts as it always did.
func (s *Service) planUsedUp(o store.GafferOutcome, item store.GafferOutcomeSession) (agent string, resets int64) {
	if item.PlanAnyway == item.Stage+1 {
		return "", 0
	}
	choices := []store.GafferStageAgent{{Tool: o.Tool, Model: o.Model, Provider: o.Provider}}
	if item.Stage < len(item.Stages) {
		stage := item.Stages[item.Stage]
		choices[0] = store.GafferStageAgent{Tool: stage.Tool, Model: stage.Model, Provider: stage.Provider}
		if !stage.UsageFailover {
			if stage.First != nil {
				choices[0] = *stage.First
			}
			choices = append(choices, store.Spares(stage.Backup, stage.More)...)
		}
	}
	kept, ok, err := s.store.MachineAccountsFor(o.OwnerID, o.AgentID)
	if err != nil {
		return "", 0
	}
	if s.refreshStale(o.OwnerID, o.AgentID, kept.CheckedAt, s.limitReached(o.OwnerID, o.AgentID, choices[0].Tool)) {
		if again, ok2, err := s.store.MachineAccountsFor(o.OwnerID, o.AgentID); err == nil {
			kept, ok = again, ok2
		}
	}
	if !ok {
		return "", 0
	}
	now, unsaid := time.Now(), false
	for _, choice := range choices {
		plan := planForWorker(kept.Accounts, choice, now)
		if !plan.known || plan.guess || plan.left > 0 {
			return "", 0
		}
		if plan.resets == 0 {
			unsaid = true
		} else if resets == 0 || plan.resets < resets {
			resets = plan.resets
		}
	}
	if unsaid {
		resets = 0
	}
	return agentWords(choices[0]), resets
}

// limitReached is when an agent on a machine last stopped at its usage limit,
// in epoch ms, among the pipelines still standing there. Figures read before
// that may show a plan with something left.
func (s *Service) limitReached(uid int64, machine, tool string) int64 {
	rows, err := s.store.GafferOutcomesOnFor(uid, machine)
	if err != nil {
		return 0
	}
	last := int64(0)
	for _, o := range rows {
		for _, row := range o.Sessions {
			if row.State != "following" || row.SessionID == "" || row.Stage < len(row.Stages) && row.Stages[row.Stage].Tool != tool {
				continue
			}
			if status, err := s.store.GafferWorkerStatusFor(uid, row.SessionID); err == nil && status.UsageLimited() {
				last = max(last, status.At)
			}
		}
	}
	return last
}
