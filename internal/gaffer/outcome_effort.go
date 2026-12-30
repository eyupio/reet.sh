package gaffer

import (
	"slices"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// An effort the agent does not offer.
//
// A stage's effort is one of its agent's own thinking levels, and the machine
// refuses a start whose effort the agent does not confirm for the model, with
// no prompt sent. A wrong effort is not worth stopping a pipeline for. The
// machine's last report is read first: the levels its model list gives the
// chosen model, or else the one list of the agent's chat. A level that is
// lacking is not asked for, and the stage starts on the nearest lower level
// listed, or on the agent's default when none is below, and says so. A start
// refused for the effort all the same is asked for again: on the nearest lower
// level of the agent's chat when the chat does not list the refused one, and
// then on the agent's default. A wrong model still stops the stage.

// effortLadder orders the thinking levels agents name, lightest first. "none"
// is left out: stepping down never turns thinking off.
var effortLadder = []string{"minimal", "low", "medium", "high", "xhigh", "max", "ultra"}

// nearestEffort is the heaviest of offered that is lighter than effort, or ""
// when there is none or effort is not on the ladder.
func nearestEffort(effort string, offered []string) string {
	at := slices.Index(effortLadder, effort)
	for i := at - 1; i >= 0; i-- {
		if slices.Contains(offered, effortLadder[i]) {
			return effortLadder[i]
		}
	}
	return ""
}

// effortSaid is what a machine's report says of an effort for an agent's chat.
type effortSaid int

const (
	// effortUnsaid: nothing either way. A machine that has not reported, whose
	// reet takes no start options, or that does not describe its agents'
	// options, leaves it to its own refusal, handled when the start is answered.
	effortUnsaid effortSaid = iota
	// effortListed: the agent lists the level as a thinking level.
	effortListed
	// effortLacking: the agent's options are described and do not list it.
	effortLacking
)

// reportedEffort reads a report of a machine's capabilities for the agent's
// chat. When it is effortLacking, instead is the nearest lower level the agent
// lists, or "" for the agent's default.
func reportedEffort(caps terminalproto.Capabilities, tool, effort string) (said effortSaid, instead string) {
	if !caps.ACP || !caps.ACPStartOptions || !caps.ACPAgentOptions {
		return effortUnsaid, ""
	}
	chat, ok := caps.ChatAgent(tool)
	// ACPAgentOptions is machine-wide. Another agent may have supplied
	// all the options. OpenCode reports its thinking levels at session
	// start, after the model is selected, so let that check decide.
	if !ok || len(chat.Options) == 0 {
		return effortUnsaid, ""
	}
	for _, option := range chat.Options {
		if option.Category == terminalproto.AgentOptionThoughtLevel {
			if slices.Contains(option.Values, effort) {
				return effortListed, ""
			}
			return effortLacking, nearestEffort(effort, option.Values)
		}
	}
	// Other options alone say nothing about the selected model’s effort.
	return effortUnsaid, ""
}

// modelEfforts is the levels the machine's own model list gives one model of
// an agent. said is false when the list does not name the model or does not say
// what it takes; said with no levels is a model that takes none. The live
// session has the last word: it checks a level against its own options.
func (s *Service) modelEfforts(uid int64, agentID, tool, model string) (levels []string, said bool) {
	if model == "" {
		return nil, false
	}
	row, _, err := s.store.MachineModelsFor(uid, agentID, tool)
	if err != nil {
		return nil, false
	}
	for _, m := range row.Models {
		if m.ID == model {
			return m.Efforts, m.Efforts != nil
		}
	}
	return nil, false
}

// effortNotReported reports whether the machine's last report shows that the
// agent does not offer effort for a chat on model: the model's own levels lack
// it or, where the machine does not say what the model takes, the agent's
// options are described and their thought level lacks it. instead is the
// nearest lower level listed, or "" for the agent's default.
func (s *Service) effortNotReported(uid int64, agentID, tool, model, effort string) (notOffered bool, instead string) {
	if effort == "" {
		return false, ""
	}
	// A chat with no effort setting never takes one, whatever the machine has
	// reported; the stage starts on the agent's default.
	if !terminalproto.ChatTakesEffort(tool) {
		return true, ""
	}
	if levels, said := s.modelEfforts(uid, agentID, tool, model); said {
		if slices.Contains(levels, effort) {
			return false, ""
		}
		// The machine's list carries only the levels reet starts an agent on, so its silence on another ("minimal") says nothing.
		if terminalproto.CrewEffortWord(effort) {
			return true, nearestEffort(effort, levels)
		}
	}
	return s.chatLacksEffort(uid, agentID, tool, effort)
}

// chatLacksEffort is effortNotReported by the agent's chat alone, whatever the model.
func (s *Service) chatLacksEffort(uid int64, agentID, tool, effort string) (lacks bool, instead string) {
	reported, err := s.store.RemoteCapabilitiesFor(uid, agentID)
	if err != nil {
		return false, ""
	}
	said, instead := reportedEffort(reported.Capabilities, tool, effort)
	return said == effortLacking, instead
}

// dropStageEffort records on the stage in hand that its agent does not offer
// the effort its launch asks for, so the stage starts on instead (the nearest
// lower level the agent lists, or "" for its default) until it is asked for
// afresh (tried again or sent back). EffortNotOffered keeps the level the
// person chose, even when a level put in its place is refused in turn. The launch's
// request is the one the stage is being started under; request, when set, is
// a fresh one to ask again under, because the machine refused the one before.
// A launch with no effort, for a stage whose effort was already dropped, only
// moves to the fresh request: the record stands and is not logged again. how is "reported" (the
// machine's report said so) or "refused" (it refused the start). It reports
// false when the pipeline is no longer the controller's to start, or the
// stage has moved on: nothing is then recorded and nothing should be asked for.
func (s *Service) dropStageEffort(o store.GafferOutcome, key string, at int, kind string, launch OutcomeLaunch, instead, request, how string) bool {
	effort, from, dropped := launch.Effort, launch.RequestID, false
	if effort == "" && request == "" {
		return false
	}
	_, err := s.outcomeStep(o.OwnerID, o.ID, func(o *store.GafferOutcome) bool {
		dropped = false
		for i := range o.Sessions {
			row := &o.Sessions[i]
			if row.Key != key || row.Stage != at || at >= len(row.Stages) || row.SessionID != "" || !controllerHolds(row.State) || row.Stages[at].RequestID != from {
				continue
			}
			// The machine started nothing, so a merge the person has since held back is not asked for again.
			if request != "" && row.Stages[at].Kind == "merge" && !mergeWanted(*o, *row) {
				return false
			}
			if effort != "" {
				row.Stages[at].Effort = instead
				if row.Stages[at].EffortNotOffered == "" {
					row.Stages[at].EffortNotOffered = effort
				}
			} else if row.Stages[at].EffortNotOffered == "" || row.Stages[at].Effort != "" {
				return false
			}
			if request != "" {
				// The first stage's request is the pipeline's own as well.
				if row.RequestID == from {
					row.RequestID = request
				}
				// Recorded as in flight before it is sent, as every launch is.
				row.Stages[at].RequestID, row.UnsureRequest = request, request
			}
			row.UpdatedAt = time.Now().UnixMilli()
			dropped = true
			return true
		}
		return false
	})
	if err != nil || !dropped {
		return false
	}
	if effort == "" {
		return true
	}
	// Written before the start is answered, so it says what is asked for,
	// not that anything started.
	s.audit(o.OwnerID, "gaffer-stage-effort-not-offered", map[string]any{
		"outcome": o.ID, "pipeline": key, "stage": kind,
		"agent": launch.Tool, "model": launch.Model, "effort": effort, "instead": instead, "how": how,
		"reason": terminalproto.ToolName(launch.Tool) + " does not offer it for this model here.",
	})
	return true
}
