package gaffer

import (
	"strconv"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// Changing the stages of a pipeline after it was approved: the agent, model
// and effort of a stage still to come (or of the one in hand, for its next
// start), and adding or removing a stage that has not started.

// StageWorker is the agent, model, effort and billing source the person
// chooses for a stage.
type StageWorker struct {
	Tool     string `json:"tool"`
	Model    string `json:"model,omitempty"`
	Effort   string `json:"effort,omitempty"`
	Provider string `json:"provider,omitempty"`
}

// checkedStageWorker validates a worker the person chose for a stage.
func checkedStageWorker(in StageWorker) (StageWorker, error) {
	out := StageWorker{Tool: in.Tool, Model: strings.TrimSpace(in.Model), Effort: strings.TrimSpace(in.Effort), Provider: strings.TrimSpace(in.Provider)}
	if out.Tool == "" || !validAgentChoice(out.Tool, out.Model, out.Effort) {
		return out, invalid("stage", "Choose an agent that can run a Gaffer chat, with a model and effort it accepts.")
	}
	if out.Provider != "" && (!terminalproto.ToolTakesProvider(out.Tool) || !terminalproto.ValidProvider(out.Provider)) {
		return out, invalid("provider", "Choose a billing source for Cline, or leave it to Cline's own.")
	}
	return out, nil
}

// stageWorkerRefusal is the outcome's own trust and approval mode applied to
// the agent the person chose for a stage.
func stageWorkerRefusal(o store.GafferOutcome, tool string) error {
	if tool == "antigravity" && !o.Trust {
		return invalid("trust", "Google Antigravity starts only in a folder whose hooks and customizations you have trusted. Choose another agent, or give Gaffer a new outcome with folder trust ticked.")
	}
	if o.Yolo && !terminalproto.ToolTakesYolo(tool) {
		return invalid("yolo", "This outcome runs on YOLO, and the chosen agent has no YOLO option reet can use.")
	}
	return nil
}

// SetPipelineStage changes the agent, model and effort of one stage. A stage
// still to come takes the change when it starts. The stage in hand takes it
// for its next start (retry, restart or send back): its running session, goal
// and launch are left alone.
func (s *Service) SetPipelineStage(uid int64, id, key string, index int, worker StageWorker, revision int64) (store.GafferOutcome, error) {
	if _, err := s.chatPrincipal(uid); err != nil {
		return store.GafferOutcome{}, err
	}
	worker, err := checkedStageWorker(worker)
	if err != nil {
		return store.GafferOutcome{}, err
	}
	current, err := s.store.GafferOutcomeFor(uid, id)
	if err != nil {
		return current, err
	}
	if err = stageWorkerRefusal(current, worker.Tool); err != nil {
		return s.outcomeView(current), err
	}
	// Said in the update below, after what keeps the stage from being changed at all.
	var missing error
	for _, row := range current.Sessions {
		if row.Key == key && index >= 0 && index < len(row.Stages) && stageYolo(current, row.Stages[index]) && !terminalproto.ToolTakesYolo(worker.Tool) {
			return s.outcomeView(current), invalid("yolo", "This stage runs on YOLO, and the chosen agent has no YOLO option reet can use.")
		}
		if row.Key == key && index >= 0 && index < len(row.Stages) {
			row.Stages = []store.GafferOutcomeStage{{Kind: row.Stages[index].Kind, Part: row.Stages[index].Part, Tool: worker.Tool}}
			missing = s.agentsOnMachine(current, []store.GafferOutcomeSession{row}, "The stage was left as it was.")
		}
	}
	// An agent chosen with no model starts on its default, as a planned stage does.
	d, err := s.launchDefaultsFor(uid, current.AgentID)
	if err != nil {
		return current, err
	}
	worker.Model, worker.Effort = d.fill(worker.Tool, worker.Model, worker.Effort, worker.Provider)
	found, refused, archived := false, error(nil), false
	o, err := s.store.UpdateGafferOutcomeFor(uid, id, revision, func(o *store.GafferOutcome) bool {
		found, refused, archived = false, nil, false
		if o.ArchivedAt > 0 {
			archived = true
			return false
		}
		for i := range o.Sessions {
			row := &o.Sessions[i]
			if row.Key != key {
				continue
			}
			found = true
			if refused = editableStageRefusal(*row, index); refused == nil {
				refused = missing
			}
			if refused != nil {
				return false
			}
			stage := &row.Stages[index]
			// The choice is kept as made. A stage still to come starts on it, and the
			// launch drops an effort the agent does not offer then, when the machine's
			// report is as fresh as it gets and the stage is about to run on it.
			stage.EffortNotOffered = ""
			stage.Tool, stage.Model, stage.Effort, stage.Provider = worker.Tool, worker.Model, worker.Effort, worker.Provider
			// The person's choice is now the stage's first choice, so drop the
			// balance record made for the old one; otherwise the next start
			// would restore it instead of what was chosen here.
			stage.First, stage.Balanced = nil, ""
			stage.FromCrew, stage.TierFrom, stage.TierHeld, stage.TierWhy, stage.TierWhyFrom = false, "", "", "", ""
			row.UpdatedAt = time.Now().UnixMilli()
			return true
		}
		return false
	})
	if err != nil {
		return s.outcomeView(o), err
	}
	if archived {
		return s.outcomeView(o), errOutcomeArchived
	}
	if !found {
		return s.outcomeView(o), invalid("stage", "That pipeline is not part of this outcome.")
	}
	if refused != nil {
		return s.outcomeView(o), refused
	}
	return s.outcomeView(o), nil
}

// editableStageRefusal is why a stage cannot be changed, or nil.
func editableStageRefusal(row store.GafferOutcomeSession, index int) error {
	switch {
	case row.ArchivedAt > 0:
		return invalid("stage", "This pipeline is archived. Bring it back before changing its stages.")
	case row.State == "done":
		return invalid("stage", "This pipeline is done, so its stages cannot be changed.")
	case len(row.Stages) == 0:
		return invalid("stage", "That pipeline has no stages to change.")
	case index < 0 || index >= len(row.Stages):
		return invalid("index", "That stage is not part of this pipeline.")
	case row.PathwayID != "":
		return invalid("stage", "This pipeline's stages come from a pathway, so they cannot be changed.")
	case row.Stages[index].Kind == "custom":
		return invalid("stage", "A custom stage cannot be changed.")
	case row.Stages[index].State == "done":
		return invalid("stage", "A stage that is done cannot be changed.")
	}
	return nil
}

// AddPipelineStage adds a stage the pipeline does not have, keeping the
// canonical order: it goes before the first stage that runs later, or at the
// end.
func (s *Service) AddPipelineStage(uid int64, id, key, kind string, worker StageWorker, revision int64) (store.GafferOutcome, error) {
	if _, err := s.chatPrincipal(uid); err != nil {
		return store.GafferOutcome{}, err
	}
	kind = strings.TrimSpace(kind)
	at := stageIndex(kind)
	if at < 0 {
		return store.GafferOutcome{}, invalid("stage", "Choose a stage reet knows: plan, design, code, review, test, pr, babysit, verify or merge.")
	}
	worker, err := checkedStageWorker(worker)
	if err != nil {
		return store.GafferOutcome{}, err
	}
	current, err := s.store.GafferOutcomeFor(uid, id)
	if err != nil {
		return current, err
	}
	if err = stageWorkerRefusal(current, worker.Tool); err != nil {
		return s.outcomeView(current), err
	}
	var missing error
	for _, row := range current.Sessions {
		if row.Key == key {
			row.Stages = []store.GafferOutcomeStage{{Kind: kind, Tool: worker.Tool}}
			missing = s.agentsOnMachine(current, []store.GafferOutcomeSession{row}, "No stage was added.")
		}
	}
	// An agent chosen with no model starts on its default, as a planned stage does.
	d, err := s.launchDefaultsFor(uid, current.AgentID)
	if err != nil {
		return current, err
	}
	worker.Model, worker.Effort = d.fill(worker.Tool, worker.Model, worker.Effort, worker.Provider)
	first, err := newChatID()
	if err != nil {
		return current, err
	}
	second, err := newChatID()
	if err != nil {
		return current, err
	}
	found, refused, archived := false, error(nil), false
	o, err := s.store.UpdateGafferOutcomeStagesFor(uid, id, revision, "factory:"+id+":"+key+":", func(o *store.GafferOutcome) (int, int, bool) {
		found, refused, archived = false, nil, false
		if o.ArchivedAt > 0 {
			archived = true
			return 0, 0, false
		}
		for i := range o.Sessions {
			row := &o.Sessions[i]
			if row.Key != key {
				continue
			}
			found = true
			if refused = addableStageRefusal(*row, kind); refused == nil {
				refused = missing
			}
			if refused != nil {
				return 0, 0, false
			}
			insertAt := len(row.Stages)
			for j, stage := range row.Stages {
				if stageIndex(stage.Kind) > at {
					insertAt = j
					break
				}
			}
			started := row.SessionID != "" || row.UnsureRequest != "" || row.Stage > 0 ||
				row.Stage < len(row.Stages) && row.Stages[row.Stage].State != "pending"
			if started && insertAt <= row.Stage {
				refused = invalid("stage", "A stage cannot be added before one that has already started.")
				return 0, 0, false
			}
			next := store.GafferOutcomeStage{Kind: kind, Tool: worker.Tool, Model: worker.Model, Effort: worker.Effort, Provider: worker.Provider, Tier: DefaultStageTier(kind), State: "pending", RequestID: first}
			if insertAt == 0 {
				// The pipeline's own request is the first stage's. A new first
				// stage takes it, and the old first stage asks for its own.
				if row.RequestID == "" {
					row.RequestID = first
					next.RequestID = first
					row.Stages[0].RequestID = second
				} else {
					next.RequestID = row.RequestID
					row.Stages[0].RequestID = first
				}
			}
			row.Stages = append(row.Stages, store.GafferOutcomeStage{})
			copy(row.Stages[insertAt+1:], row.Stages[insertAt:])
			row.Stages[insertAt] = next
			row.UpdatedAt = time.Now().UnixMilli()
			return insertAt, 1, true
		}
		return 0, 0, false
	})
	if err != nil {
		return s.outcomeView(o), err
	}
	if archived {
		return s.outcomeView(o), errOutcomeArchived
	}
	if !found {
		return s.outcomeView(o), invalid("stage", "That pipeline is not part of this outcome.")
	}
	if refused != nil {
		return s.outcomeView(o), refused
	}
	return s.outcomeView(o), nil
}

// addableStageRefusal is why a stage cannot be added to a pipeline, or nil.
func addableStageRefusal(row store.GafferOutcomeSession, kind string) error {
	switch {
	case row.ArchivedAt > 0:
		return invalid("stage", "This pipeline is archived. Bring it back before changing its stages.")
	case row.State == "done":
		return invalid("stage", "This pipeline is done, so stages cannot be added to it.")
	case len(row.Stages) == 0:
		return invalid("stage", "That pipeline has no stages to add to.")
	case row.PathwayID != "":
		return invalid("stage", "This pipeline's stages come from a pathway, so they cannot be changed.")
	case len(row.Stages) >= MaxPipelineStages:
		return invalid("stage", "A pipeline holds at most "+strconv.Itoa(MaxPipelineStages)+" stages and parts.")
	case kind == "verify" && len(row.Criteria) == 0:
		return invalid("stage", "A verify stage checks acceptance criteria, and this pipeline has none.")
	}
	for _, stage := range row.Stages {
		if stage.Kind == "custom" {
			return invalid("stage", "A custom stage cannot be added to or removed from a pipeline.")
		}
		if stage.Kind == kind {
			return invalid("stage", "This pipeline already has a "+kind+" stage.")
		}
	}
	return nil
}

// RemovePipelineStage removes a stage that has not started. The stage in hand,
// a done stage and any stage that has started are kept.
func (s *Service) RemovePipelineStage(uid int64, id, key string, index int, revision int64) (store.GafferOutcome, error) {
	if _, err := s.chatPrincipal(uid); err != nil {
		return store.GafferOutcome{}, err
	}
	found, refused, archived := false, error(nil), false
	o, err := s.store.UpdateGafferOutcomeStagesFor(uid, id, revision, "factory:"+id+":"+key+":", func(o *store.GafferOutcome) (int, int, bool) {
		found, refused, archived = false, nil, false
		if o.ArchivedAt > 0 {
			archived = true
			return 0, 0, false
		}
		for i := range o.Sessions {
			row := &o.Sessions[i]
			if row.Key != key {
				continue
			}
			found = true
			if refused = removableStageRefusal(*row, index); refused != nil {
				return 0, 0, false
			}
			row.Stages = append(row.Stages[:index], row.Stages[index+1:]...)
			row.UpdatedAt = time.Now().UnixMilli()
			return index, -1, true
		}
		return 0, 0, false
	})
	if err != nil {
		return s.outcomeView(o), err
	}
	if archived {
		return s.outcomeView(o), errOutcomeArchived
	}
	if !found {
		return s.outcomeView(o), invalid("stage", "That pipeline is not part of this outcome.")
	}
	if refused != nil {
		return s.outcomeView(o), refused
	}
	return s.outcomeView(o), nil
}

// removableStageRefusal is why a stage cannot be removed, or nil.
func removableStageRefusal(row store.GafferOutcomeSession, index int) error {
	switch {
	case row.ArchivedAt > 0:
		return invalid("stage", "This pipeline is archived. Bring it back before changing its stages.")
	case row.State == "done":
		return invalid("stage", "This pipeline is done, so its stages cannot be changed.")
	case index < 0 || index >= len(row.Stages):
		return invalid("index", "That stage is not part of this pipeline.")
	case row.PathwayID != "":
		return invalid("stage", "This pipeline's stages come from a pathway, so they cannot be changed.")
	case index == row.Stage:
		return invalid("stage", "The stage in hand cannot be removed.")
	case index < row.Stage || row.Stages[index].State == "done":
		return invalid("stage", "A done stage cannot be removed.")
	case row.Stages[index].SessionID != "" || row.Stages[index].ConversationID != "" || row.Stages[index].State != "pending":
		return invalid("stage", "A stage that has started cannot be removed.")
	case row.Stages[index].Part != "":
		return invalid("stage", "A part of a split stage cannot be removed.")
	case row.Stages[index].Kind == "custom":
		return invalid("stage", "A custom stage cannot be removed.")
	}
	return nil
}
