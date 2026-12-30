package gaffer

import "github.com/eyupio/reet.sh/internal/store"

// stageAgentUsage is what a stage's agent used: the session's reported total
// less what earlier stages that shared the session already account for. A
// session keeps one running total, and one agent may do several stages in it.
func (s *Service) stageAgentUsage(uid int64, piece store.GafferOutcomeSession, at int) (store.TerminalSessionUsage, bool) {
	if at < 0 || at >= len(piece.Stages) || piece.Stages[at].SessionID == "" {
		return store.TerminalSessionUsage{}, false
	}
	total, err := s.store.TerminalSessionUsageFor(uid, piece.Stages[at].SessionID)
	if err != nil || !total.Reported {
		return total, false
	}
	for i, stage := range piece.Stages {
		if i == at || stage.SessionID != piece.Stages[at].SessionID || stage.State != "done" {
			continue
		}
		total.InputTokens -= stage.AgentInputTokens
		total.OutputTokens -= stage.AgentOutputTokens
		total.CachedTokens -= stage.AgentCachedTokens
	}
	if total.InputTokens < 0 {
		total.InputTokens = 0
	}
	if total.OutputTokens < 0 {
		total.OutputTokens = 0
	}
	if total.CachedTokens < 0 {
		total.CachedTokens = 0
	}
	return total, true
}

// carriedUsage is what a stage's agents have used so far, which a stage done
// again keeps as its earlier usage.
func carriedUsage(prev store.GafferOutcomeStage) (in, out, cached int64) { return prev.AgentTotals() }

// carryUsage records prev's usage as the earlier usage of next, the stage that
// replaces it.
func carryUsage(next *store.GafferOutcomeStage, prev store.GafferOutcomeStage) {
	next.EarlierInputTokens, next.EarlierOutputTokens, next.EarlierCachedTokens = carriedUsage(prev)
	next.AgentUsageReported = next.AgentUsageReported || prev.AgentUsageReported || next.EarlierInputTokens+next.EarlierOutputTokens+next.EarlierCachedTokens > 0
}

// stageWithUsage is the stage in hand with what its session has used so far,
// which is read live and not kept until the stage is handed over.
func (s *Service) stageWithUsage(uid int64, piece store.GafferOutcomeSession) store.GafferOutcomeStage {
	if piece.Stage < 0 || piece.Stage >= len(piece.Stages) {
		return store.GafferOutcomeStage{}
	}
	stage := piece.Stages[piece.Stage]
	if stage.State == "done" {
		return stage
	}
	if used, ok := s.stageAgentUsage(uid, piece, piece.Stage); ok {
		stage.AgentInputTokens, stage.AgentOutputTokens, stage.AgentCachedTokens, stage.AgentUsageReported = used.InputTokens, used.OutputTokens, used.CachedTokens, true
	}
	return stage
}

// withAgentUsage fills in, for reading, what the stage in hand of each
// pipeline has used so far and how full its agent's context is. Finished
// stages already carry the figures kept at their hand-over.
func (s *Service) withAgentUsage(uid int64, o store.GafferOutcome) store.GafferOutcome {
	for i := range o.Sessions {
		piece := &o.Sessions[i]
		if piece.SessionID != "" {
			switch {
			case s.sessionGone(uid, piece.SessionID):
				piece.SessionState = "gone"
			case s.sessionRunning(uid, piece.SessionID):
				piece.SessionState = "running"
			default:
				piece.SessionState = "ended"
			}
		}
		at := piece.Stage
		if at >= len(piece.Stages) || piece.Stages[at].State == "done" {
			continue
		}
		if piece.State == "following" && piece.Stages[at].NextUsageBackup != "" {
			agentID, _, _ := o.MachineFor(*piece)
			if backup, state, lacks := s.offeredBackup(uid, agentID, piece.Stages[at]); backup != nil {
				piece.Stages[at].NextUsageBackup, piece.Stages[at].NextUsageBackupState, piece.Stages[at].NextUsageBackupLacks = agentWords(*backup), state, lacks
			}
		}
		if piece.SessionID != "" && (piece.State == "following" || piece.State == "delivery_review" || piece.State == "ready_to_merge") {
			// What the session last reported doing, so the page can tell a
			// busy agent from one that has gone quiet.
			if row, err := s.store.TerminalSessionFor(uid, piece.SessionID); err == nil {
				piece.Stages[at].AgentState, piece.Stages[at].AgentActiveAt, piece.Stages[at].AgentHeldSince = row.ChatStatus, row.ActivityAt, row.HeldSince
				// Once the stage's choice has been read back from the machine,
				// the session's row holds what it is confirmed to be on, and a
				// later change in the session's own chat is recorded there. The
				// stage in hand is therefore compared again on every read.
				keepConfirmedChoice(&piece.Stages[at], row)
			}
		}
		if used, ok := s.stageAgentUsage(uid, *piece, at); ok {
			stage := &piece.Stages[at]
			stage.AgentInputTokens, stage.AgentOutputTokens, stage.AgentCachedTokens, stage.AgentUsageReported = used.InputTokens, used.OutputTokens, used.CachedTokens, true
			stage.ContextUsed, stage.ContextSize = used.ContextUsed, used.ContextSize
		}
	}
	return o
}

// keepConfirmedChoice copies what a stage's session is confirmed to be on
// onto the stage, once the stage's choice has been read back from the machine.
func keepConfirmedChoice(stage *store.GafferOutcomeStage, row store.TerminalSession) {
	if stage.ChoiceCheck != "applied" && stage.ChoiceCheck != "mismatch" {
		return
	}
	got := SessionChoice{Tool: row.Tool, Model: row.Model, Effort: row.Effort}
	stage.AppliedTool, stage.AppliedModel, stage.AppliedEffort = got.Tool, got.Model, got.Effort
	stage.ChoiceCheck, stage.ChoiceNote = stageChoiceCheck(*stage, got)
}
