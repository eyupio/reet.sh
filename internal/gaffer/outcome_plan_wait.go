package gaffer

import (
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// planUsedUp says why a pipeline waits for the plan of the agent it is about to
// start on, and when that plan starts again, zero when the machine did not say.
// It asks the machine again when its figures are old or a limit was hit since.
func (s *Service) planUsedUp(o store.GafferOutcome, item store.GafferOutcomeSession) (note string, resets int64) {
	if needsVM(o, item) {
		// Its agent will use the sign-ins of a VM that is not made yet.
		return "", 0
	}
	machine, _, _ := o.MachineFor(item)
	// A machine that is away is not asked: that would use up its turn to be asked once it is back.
	if kept, _, err := s.store.MachineAccountsFor(o.OwnerID, machine); err == nil && s.machineAway(o, item) == "" {
		s.refreshStale(o.OwnerID, machine, kept.CheckedAt)
	}
	return s.usedUp(o, item)
}

// usedUp is planUsedUp on the figures at hand. It answers "" unless the stage's
// choice and every backup still to try that the machine can run have fresh figures at nothing left: one
// without figures is tried, so work that has one starts as it always did.
func (s *Service) usedUp(o store.GafferOutcome, item store.GafferOutcomeSession) (note string, resets int64) {
	if needsVM(o, item) || item.PlanAnyway != "" && item.PlanAnyway == launchRequest(item) {
		return "", 0
	}
	choices := []store.GafferStageAgent{{Tool: o.Tool, Model: o.Model, Provider: o.Provider}}
	if item.Stage < len(item.Stages) {
		stage := item.Stages[item.Stage]
		choices[0] = store.GafferStageAgent{Tool: stage.Tool, Model: stage.Model, Provider: stage.Provider}
		if stage.UsageFailover {
			choices = append(choices, s.runnable(o, item, laterSpares(stage))...)
		} else {
			if stage.First != nil {
				choices[0] = *stage.First
			}
			choices = append(choices, s.runnable(o, item, store.Spares(stage.Backup, stage.More))...)
		}
	}
	machine, _, _ := o.MachineFor(item)
	kept, ok, err := s.store.MachineAccountsFor(o.OwnerID, machine)
	if err != nil || !ok {
		return "", 0
	}
	for i := range kept.Accounts {
		// A read that failed leaves the last figures with their own time, and a used-up plan is not back for that.
		if account := &kept.Accounts[i]; account.LimitsAt > 0 {
			account.LimitsState = terminalproto.AccountLimitsRead
		}
	}
	now, unsaid := time.Now(), false
	for _, choice := range choices {
		// OpenCode's figures are its Go plan's. Every other model there is paid for in another way.
		if choice.Tool == "opencode" && !strings.HasPrefix(choice.Model, "opencode-go/") {
			return "", 0
		}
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
	note = agentWords(choices[0]) + "’s plan is used up on this machine. This starts by itself when it resets."
	if len(choices) > 1 {
		note = "The plans of " + agentWords(choices[0]) + " and its backups are used up on this machine. This starts by itself when the first of them resets."
	}
	return note, resets
}

// launchRequest is the request the pipeline's next start is made under. A stage
// that is done again gets another.
func launchRequest(item store.GafferOutcomeSession) string {
	if item.Stage < len(item.Stages) {
		return item.Stages[item.Stage].RequestID
	}
	return item.RequestID
}
