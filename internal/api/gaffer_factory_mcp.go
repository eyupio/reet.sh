package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/store"
)

// The Factory over MCP. Two tools read the outcomes and their pipelines; the
// rest are the person's own controls, offered only to a connection with
// management scope on a writer account. They are the same calls the Factory
// page makes, so the same rules hold: nothing here runs a command or merges
// anything itself, and an approval or a delivery is answered only by a
// connection the person has allowed to.

// factoryToolSpec describes one Factory MCP tool once: whether it reads or
// changes, the confirmation and YOLO rules that protect a change, and how the
// tool is offered to Gaffer and grouped in its settings.
type factoryToolSpec struct {
	read          bool
	group         string
	sessionText   bool
	controllerAct bool
	decision      bool
	confirm       bool
	yoloBlocked   bool
	crewChange    string
}

var mcpFactorySpecs = map[string]factoryToolSpec{
	"reet_list_factory":           {read: true, group: "Factory: read"},
	"reet_list_factory_projects":  {read: true, group: "Factory: read"},
	"reet_list_pathways":          {read: true, group: "Factory: read"},
	"reet_check_work_order":       {read: true, group: "Factory: read"},
	"reet_list_crew_options":      {read: true, group: "Factory: read"},
	"reet_get_factory_outcome":    {read: true, group: "Factory: read", sessionText: true},
	"reet_get_work_report":        {read: true, group: "Factory: read", sessionText: true},
	"reet_move_pipeline_on":       {group: "Factory: control", controllerAct: true, confirm: true, yoloBlocked: true},
	"reet_retry_pipeline":         {group: "Factory: control", controllerAct: true, yoloBlocked: true},
	"reet_check_pipeline_launch":  {group: "Factory: control", controllerAct: true, yoloBlocked: true},
	"reet_stop_pipeline_worker":   {group: "Factory: control", confirm: true},
	"reet_set_pipeline_merge":     {group: "Factory: control"},
	"reet_approve_pipeline_merge": {group: "Factory: merge", confirm: true, yoloBlocked: true},
	"reet_stop_outcome":           {group: "Factory: control", confirm: true},
	"reet_archive_outcome":        {group: "Factory: control", confirm: true},
	"reet_report_outcome":         {group: "Factory: control"},
	"reet_start_outcome":          {group: "Factory: start agents", confirm: true},
	"reet_add_pipelines":          {group: "Factory: start agents", confirm: true, yoloBlocked: true},
	"reet_tell_pipeline_agent":    {group: "Factory: control", controllerAct: true, confirm: true, yoloBlocked: true},
	"reet_send_pipeline_back":     {group: "Factory: control", controllerAct: true, confirm: true, yoloBlocked: true},
	"reet_answer_pipeline_agent":  {group: "Factory: control", controllerAct: true, decision: true, confirm: true, yoloBlocked: true},
	"reet_decide_delivery":        {group: "Factory: control", controllerAct: true, decision: true, confirm: true, yoloBlocked: true},
	"reet_set_pipeline_stage":     {group: "Factory: control", controllerAct: true, confirm: true, yoloBlocked: true, crewChange: "change a stage's agent, model or effort"},
	"reet_choose_stage_skill":     {group: "Factory: control", confirm: true, yoloBlocked: true, crewChange: "choose a stage's skills"},
	"reet_request_approval":       {group: "Factory: control"},
}

func factoryToolNames(pick func(factoryToolSpec) bool) map[string]bool {
	out := map[string]bool{}
	for name, spec := range mcpFactorySpecs {
		if pick(spec) {
			out[name] = true
		}
	}
	return out
}

var (
	mcpFactoryReads  = factoryToolNames(func(s factoryToolSpec) bool { return s.read })
	mcpFactoryWrites = factoryToolNames(func(s factoryToolSpec) bool { return !s.read })
	// mcpControllerActs are the tools that act on one pipeline, so that, from
	// the connection controlling its outcome, the pipeline no longer waits on it.
	mcpControllerActs   = factoryToolNames(func(s factoryToolSpec) bool { return s.controllerAct })
	mcpFactoryDecisions = factoryToolNames(func(s factoryToolSpec) bool { return s.decision })
	mcpCrewChanges      = func() map[string]string {
		out := map[string]string{}
		for name, spec := range mcpFactorySpecs {
			if spec.crewChange != "" {
				out[name] = spec.crewChange
			}
		}
		return out
	}()
)

// mcpDeliveryNote is said when work has acceptance criteria, so a client knows what finishing it takes.
const mcpDeliveryNote = "Pipelines with acceptance criteria stop for a delivery review before they merge or finish. reet_get_factory_outcome shows the review and reet_decide_delivery records the decision, for a connection the user has allowed to take the Factory’s decisions under Account → MCP access. Otherwise the user decides in reet."

// mcpPipelines reads the pipelines an MCP client asks to start: a title, a
// self-contained brief, optional stage kinds and, for any stage, how
// demanding it is. A client names no agent for a stage: its tier's agent and
// backup come from the person's saved crew. It never chooses YOLO, folder
// trust, a merge that happens by itself or who takes the decisions; those
// stay the person's. A pipeline started on a pathway takes the pathway's
// stages, so it gives none of its own and is not given the usual ones.
func mcpPipelines(raw any, onPathway bool) ([]gaffer.OutcomeSession, error) {
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return nil, errors.New("Give at least one pipeline, each with a title and a prompt.")
	}
	out := []gaffer.OutcomeSession{}
	for _, entry := range list {
		item, _ := entry.(map[string]any)
		title, _ := item["title"].(string)
		prompt, _ := item["prompt"].(string)
		after, _ := item["after"].(string)
		piece := gaffer.OutcomeSession{Title: title, Prompt: prompt, After: after}
		if onPathway {
			if item["stages"] != nil || item["tiers"] != nil || item["parts"] != nil {
				return nil, errors.New("A pipeline takes a pathway or its own stages, not both. Nothing was started.")
			}
			out = append(out, piece)
			continue
		}
		tiers, _ := item["tiers"].(map[string]any)
		for kind, tier := range tiers {
			name, _ := tier.(string)
			if name != "light" && name != "standard" && name != "heavy" {
				return nil, errors.New("A stage’s tier is light, standard or heavy. \"" + kind + "\" in “" + title + "” has another.")
			}
		}
		if kinds, ok := item["stages"].([]any); ok {
			for _, kind := range kinds {
				name, _ := kind.(string)
				piece.Stages = append(piece.Stages, gaffer.OutcomeStageInput{Kind: name})
			}
		}
		if len(piece.Stages) == 0 {
			for _, kind := range gaffer.DefaultWorkOrderStages {
				piece.Stages = append(piece.Stages, gaffer.OutcomeStageInput{Kind: kind})
			}
		}
		// A stage can be split into named parts, each with a brief and, if it
		// differs, a tier. The parts replace the stage, in the order given.
		if list, ok := item["parts"].([]any); ok && len(list) > 0 {
			split, order := map[string][]gaffer.OutcomeStageInput{}, []string{}
			for _, entry := range list {
				part, _ := entry.(map[string]any)
				kind, _ := part["stage"].(string)
				name, _ := part["title"].(string)
				brief, _ := part["brief"].(string)
				tier, _ := part["tier"].(string)
				if len(split[kind]) == 0 {
					order = append(order, kind)
				}
				split[kind] = append(split[kind], gaffer.OutcomeStageInput{Kind: kind, Part: name, Brief: brief, Tier: tier})
			}
			for _, kind := range order {
				at := -1
				for i := range piece.Stages {
					if piece.Stages[i].Kind == kind {
						at = i
					}
				}
				if at < 0 || len(split[kind]) < 2 {
					return nil, errors.New("“" + title + "” splits a \"" + kind + "\" stage it does not have, or gives it only one part. A split is two to four parts of a stage the pipeline runs.")
				}
				for i := range split[kind] {
					if split[kind][i].Tier == "" {
						if tier, ok := tiers[kind].(string); ok {
							split[kind][i].Tier = tier
						}
					}
				}
				piece.Stages = append(piece.Stages[:at], append(split[kind], piece.Stages[at+1:]...)...)
			}
		}
		named := map[string]bool{}
		for i := range piece.Stages {
			named[piece.Stages[i].Kind] = true
			if tier, ok := tiers[piece.Stages[i].Kind].(string); ok && piece.Stages[i].Part == "" {
				piece.Stages[i].Tier = tier
			}
		}
		for kind := range tiers {
			if !named[kind] {
				return nil, errors.New("“" + title + "” gives a tier for a \"" + kind + "\" stage it does not have.")
			}
		}
		out = append(out, piece)
	}
	return out, nil
}

func mcpFactoryTool(name string) bool { return mcpFactoryReads[name] || mcpFactoryWrites[name] }

// mcpHandoverBytes is the most of a stage's handover note a read carries: the
// notes can be 4,000 bytes each, and a reply is capped at 25,000 characters.
const mcpHandoverBytes = 600

// mcpReviewBytes is the most of Gaffer's latest review of a goal a read carries: all the store keeps of it, as what
// the person must decide comes last. It is session text, so only a connection that may read it gets it.
const mcpReviewBytes = 2000

// mcpOutcomeMore is said with every outcome in short, so a client knows where the rest is.
const mcpOutcomeMore = "This is the outcome in short. reet_get_factory_outcome has every stage."

// mcpOutcomeRow is an outcome in short, as a list row and as the answer to a
// control: where it stands and which stage each pipeline is at, in a few
// hundred bytes however long the pipelines are. It carries no session text.
func mcpOutcomeRow(o store.GafferOutcome, goals map[string]store.GafferGoal) map[string]any {
	pipelines := []map[string]any{}
	needsYou := false
	for _, piece := range o.Sessions {
		row := map[string]any{"key": piece.Key, "title": piece.Title, "state": piece.State, "updated_at": piece.UpdatedAt}
		var goal *store.GafferGoal
		if g, ok := goals[piece.ConversationID]; ok && piece.ConversationID != "" {
			goal = &g
		}
		if needs := mcpNeeds(o, piece, goal); needs != "" {
			row["needs"], needsYou = needs, true
		}
		if piece.ControllerNote != "" {
			row["needs_controller"] = piece.ControllerNote
		}
		if piece.Stage < len(piece.Stages) && piece.Stages[piece.Stage].State != "done" {
			row["stage_in_hand"] = piece.Stages[piece.Stage].Label()
			if part := piece.Stages[piece.Stage].Part; part != "" {
				row["part_in_hand"] = part
			}
		}
		pipelines = append(pipelines, row)
	}
	row := map[string]any{"id": o.ID, "state": o.State, "progress": mcpProgress(o, needsYou), "objective": truncate(o.Objective, mcpObjectiveBytes), "project": o.ProjectName, "updated_at": o.UpdatedAt, "pipelines": pipelines}
	if needsYou {
		row["needs_you"] = true
	}
	if o.ArchivedAt > 0 {
		row["archived_at"] = o.ArchivedAt
	}
	return row
}

// mcpObjectiveBytes is the most of an objective a read carries unless all of it is asked for.
const mcpObjectiveBytes = 200

// mcpNeeds says in a few words why a pipeline waits for the person, or "" when
// it does not. It reads only the outcome's record and its goal, so a list can
// say it for every pipeline. A stage whose session has ended is not named
// here: knowing that takes a read of each session.
func mcpNeeds(o store.GafferOutcome, piece store.GafferOutcomeSession, goal *store.GafferGoal) string {
	// As the page shows it: checked, not tried again, until its machine has answered.
	if gaffer.Uncertain(piece) {
		return "not sure it started: check the machine with reet_check_pipeline_launch"
	}
	// The page lists it under what waits: only the person tries it again or leaves it. Put away, it needs nobody.
	if o.ArchivedAt == 0 && piece.ArchivedAt == 0 && gaffer.CouldNotStart(piece) {
		return strings.TrimSuffix("failed: "+truncate(piece.Note, 120), ": ")
	}
	if piece.MergeHeldSince > 0 {
		return "its merge has waited over an hour: " + truncate(strings.TrimPrefix(piece.Note, "Ready to merge. "), 160)
	}
	switch piece.State {
	case "delivery_review":
		if piece.GafferUntil > 0 {
			return "" // Gaffer waits for its checks, and nothing is asked of the person yet.
		}
		return "delivery review"
	case "ready_to_merge":
		return "merge approval"
	case "waiting":
		// The one it starts after stopped short: only the person starts it without that one, or stops it.
		if piece.Place == "after" && strings.HasPrefix(piece.Note, "Blocked: ") {
			return truncate(piece.Note, 120)
		}
	}
	if piece.State != "following" || goal == nil || goal.State != "needs_user" && goal.State != "limit" {
		return ""
	}
	if goal.WaitingOnWorker {
		return "its agent waits for an approval or an answer"
	}
	// As the page says it: Gaffer was asked about the stage in hand and left it.
	if piece.Stage < len(piece.Stages) && piece.Stages[piece.Stage].Decided > 0 {
		label := piece.Stages[piece.Stage].Label()
		if slices.ContainsFunc(o.Decisions, func(d store.GafferOutcomeDecision) bool { return d.Failed && d.Key == piece.Key && d.Stage == label }) {
			return "a decision Gaffer left to you"
		}
	}
	return strings.TrimSuffix("goal needs you: "+truncate(goal.Note, 120), ": ")
}

// mcpProgress is where an outcome stands, from its pipelines: the stored
// state says only whether the controller still has sessions to start.
func mcpProgress(o store.GafferOutcome, needsYou bool) string {
	ended, done := 0, 0
	for _, piece := range o.Sessions {
		switch piece.State {
		case "done":
			done++
			ended++
		case "failed", "cancelled", "unfollowed":
			ended++
		}
	}
	switch {
	case needsYou:
		return "waiting_for_you"
	case ended < len(o.Sessions):
		return "working"
	case done == len(o.Sessions):
		return "finished"
	}
	return "stopped"
}

// mcpGoals is every goal of the account by its conversation, in one read.
func (s *server) mcpGoals(uid int64) map[string]store.GafferGoal {
	out := map[string]store.GafferGoal{}
	if rows, err := s.st.GafferGoalsFor(uid); err == nil {
		for _, g := range rows {
			out[g.ConversationID] = g
		}
	}
	return out
}

// mcpOutcome is an outcome as an MCP client reads it. Words taken from
// sessions (stage handovers and Gaffer's report) go only to a connection that
// may also control the Factory.
func (s *server) mcpOutcome(ctx context.Context, uid int64, o store.GafferOutcome, full, wholeObjective bool) map[string]any {
	needsYou := false
	approvals := "ask"
	if o.Yolo {
		approvals = "yolo"
	}
	pipelines := []map[string]any{}
	// What the stages' agents used, added up for each pipeline and for the outcome. A pipeline none of whose agents
	// reported has no total, because what it used is unknown, not nothing.
	var used, usedCached int64
	usedReported := false
	for _, piece := range o.Sessions {
		row := map[string]any{"key": piece.Key, "title": piece.Title, "state": piece.State, "note": piece.Note, "updated_at": piece.UpdatedAt}
		var pieceUsed, pieceCached int64
		pieceReported := false
		if piece.PathwayName != "" {
			row["pathway"] = piece.PathwayName
		}
		if piece.SessionID != "" {
			row["session_id"] = piece.SessionID
		}
		// running, ended or gone: an unfollowed pipeline whose session still runs is "Not followed" on the page.
		if piece.SessionState != "" {
			row["session_state"] = piece.SessionState
		}
		// A pipeline with no stages says on itself whether the outcome's agent and model were applied.
		if piece.Applied != nil {
			row["choice"] = piece.Applied.Check
			if piece.Applied.Model != "" {
				row["applied_model"] = piece.Applied.Model
			}
			if piece.Applied.Effort != "" {
				row["applied_effort"] = piece.Applied.Effort
			}
			if piece.Applied.Note != "" {
				row["choice_note"] = piece.Applied.Note
			}
		}
		stages := []map[string]any{}
		for i, stage := range piece.Stages {
			item := mcpStageWho(stage)
			item["state"] = stage.State
			if stage.Balanced != "" {
				item["balanced"] = stage.Balanced
				if stage.First != nil {
					item["first_choice_agent"] = stage.First.Tool
					if stage.First.Model != "" {
						item["first_choice_model"] = stage.First.Model
					}
				}
			}
			// agent, model and effort are what was chosen. choice says whether the
			// stage's session was read back to be on them: applied, mismatch or
			// unchecked, with what it is on and, for a mismatch, what differs.
			if stage.ChoiceCheck != "" {
				item["choice"] = stage.ChoiceCheck
				if stage.AppliedModel != "" {
					item["applied_model"] = stage.AppliedModel
				}
				if stage.AppliedEffort != "" {
					item["applied_effort"] = stage.AppliedEffort
				}
				if stage.ChoiceNote != "" {
					item["choice_note"] = stage.ChoiceNote
				}
			}
			// The effort chosen for the stage, when its agent did not offer it
			// for the model on that machine: the stage then started on the
			// agent's default effort, and effort above is empty.
			if stage.EffortNotOffered != "" {
				item["effort_not_offered"] = stage.EffortNotOffered
			}
			if i == piece.Stage && stage.State != "done" {
				item["in_hand"] = true
				row["stage_in_hand"] = stage.Label()
				if stage.Part != "" {
					row["part_in_hand"] = stage.Part
				}
			}
			if stage.StartedAt > 0 {
				item["started_at"] = stage.StartedAt
			}
			if stage.EndedAt > 0 {
				item["ended_at"] = stage.EndedAt
			}
			if stage.ClosedBy != "" {
				item["closed_by"] = stage.ClosedBy
			}
			if stage.AgentState != "" {
				item["agent_state"] = stage.AgentState
			}
			if stage.AgentActiveAt > 0 {
				item["agent_active_at"] = stage.AgentActiveAt
			}
			if stage.AgentUsageReported {
				in, out, cached := stage.AgentTotals()
				item["agent_tokens"] = in + out
				if cached > 0 {
					item["agent_cached_tokens"] = cached
				}
				pieceUsed, pieceCached, pieceReported = pieceUsed+in+out, pieceCached+cached, true
			}
			if stage.ContextSize > 0 {
				item["context_used"], item["context_size"] = stage.ContextUsed, stage.ContextSize
			}
			if full && stage.Summary != "" {
				item["handover"] = truncate(stage.Summary, mcpHandoverBytes)
			}
			if stage.Kind == "merge" {
				row["merge"] = "waits_for_approval"
				if gaffer.MergesByItself(o, piece) {
					row["merge"] = "by_itself_when_green"
				} else if piece.MergeApproved {
					row["merge"] = "approved"
				}
			}
			stages = append(stages, item)
		}
		if len(stages) > 0 {
			row["stages"] = stages
		}
		if pieceReported {
			row["agent_tokens"] = pieceUsed
			if pieceCached > 0 {
				row["agent_cached_tokens"] = pieceCached
			}
			used, usedCached, usedReported = used+pieceUsed, usedCached+pieceCached, true
		}
		// What the pipeline waits on the person for, as they would be shown it:
		// the agent's words and the criteria, so only where session text goes.
		if full {
			if waiting := s.mcpWaiting(uid, piece); waiting != nil {
				row["waiting"] = waiting
			}
			if piece.State == "delivery_review" {
				row["delivery_review"] = s.mcpDelivery(ctx, uid, o.ID, piece.Key)
			}
		}
		var goal *store.GafferGoal
		if piece.ConversationID != "" {
			if g, err := s.st.GafferGoalFor(uid, piece.ConversationID); err == nil {
				goal = &g
				goalRow := map[string]any{"state": g.State, "note": g.Note, "reviews_used": g.UsedReviews, "reviews_max": g.MaxReviews, "expires_at": g.ExpiresAt, "waiting_on_agent": g.WaitingOnWorker, "review_failed": g.ReviewFailed, "last_reviewed_at": g.LastReviewedAt}
				// A goal that needs the person says "read its latest review"; the review is session text, as a handover is.
				if full && g.Summary != "" {
					goalRow["review"] = truncate(g.Summary, mcpReviewBytes)
				}
				row["goal"] = goalRow
			}
		}
		needs := mcpNeeds(o, piece, goal)
		if needs == "" && row["waiting"] != nil {
			needs = "its agent waits for an approval or an answer"
		}
		if needs != "" {
			row["needs"], needsYou = needs, true
		}
		if piece.ControllerNote != "" {
			row["needs_controller"] = piece.ControllerNote
		}
		pipelines = append(pipelines, row)
	}
	objective := o.Objective
	if !wholeObjective {
		objective = truncate(objective, mcpObjectiveBytes)
	}
	out := map[string]any{
		"id": o.ID, "revision": o.Revision, "objective": objective, "state": o.State, "progress": mcpProgress(o, needsYou), "note": o.Note,
		"project": o.ProjectName, "agent": o.Tool, "approvals": approvals, "reports_by_itself": o.AutoReport,
		"created_at": o.CreatedAt, "updated_at": o.UpdatedAt, "pipelines": pipelines, "machine_id": o.AgentID,
	}
	if usedReported {
		out["agent_tokens"] = used
		if usedCached > 0 {
			out["agent_cached_tokens"] = usedCached
		}
	}
	// Who takes the decisions when a stage stops: the person, or Gaffer for
	// them. What Gaffer decided is listed; its reasons are words about
	// sessions, so they go only to a connection that may control the Factory.
	if needsYou {
		out["needs_you"] = true
	}
	out["balance_below"] = gaffer.DefaultBalanceBelow
	if o.BalanceBelow > 0 {
		out["balance_below"] = o.BalanceBelow
	}
	if o.ApprovalAsk != nil {
		out["approval_request"] = map[string]any{"kind": o.ApprovalAsk.Kind, "reason": o.ApprovalAsk.Reason, "at": o.ApprovalAsk.At}
	}
	out["decisions_by"] = "you"
	if o.Automation {
		out["decisions_by"] = "gaffer"
	}
	if o.ControllerID != 0 {
		out["decisions_by"] = "agent"
		name := "Your agent"
		if c, err := s.st.MCPConnectionFor(uid, o.ControllerID); err == nil {
			name = c.Name
		}
		out["controller"] = map[string]any{"name": name, "last_acted_at": o.ControllerSeenAt}
	}
	if len(o.Decisions) > 0 {
		taken := []map[string]any{}
		for _, d := range o.Decisions {
			item := map[string]any{"at": d.At, "pipeline": d.Key, "stage": d.Stage, "about": d.About, "choice": d.Choice, "failed": d.Failed}
			if full {
				item["why"] = d.Why
			}
			taken = append(taken, item)
		}
		out["gaffer_decisions"] = taken
	}
	if o.Report != nil {
		report := map[string]any{"at": o.Report.At, "by_itself": o.Report.Auto, "proposals": len(o.Report.Proposals)}
		if full {
			report["text"] = o.Report.Text
		}
		out["report"] = report
	}
	return out
}

// mcpWaiting is what a pipeline's stage agent is waiting on the person for:
// the approval card and the question first in line, as the session list shows
// them, with their ids. The command is the 240 characters the list shows; one
// longer, or cut short by the machine, is marked truncated.
func (s *server) mcpWaiting(uid int64, piece store.GafferOutcomeSession) map[string]any {
	if piece.State != "following" || piece.SessionID == "" || s.terminals == nil || !s.terminalEnabled() {
		return nil
	}
	row, err := s.st.TerminalSessionFor(uid, piece.SessionID)
	if err != nil {
		return nil
	}
	s.terminals.ApplyChatAttention(uid, &row)
	out := map[string]any{}
	if p := row.PendingPermission; p != nil {
		out["approval"] = map[string]any{"id": p.PermissionID, "title": truncate(p.Title, 200), "tool_kind": p.ToolKind, "command": p.Command, "path": truncate(p.Path, 200), "truncated": p.Truncated, "more_waiting": p.Queued}
	}
	if id, q, _, ok := s.terminals.PendingQuestionChat(uid, piece.SessionID); ok {
		fields := []map[string]any{}
		for _, f := range q.Fields {
			field := map[string]any{"key": f.Key, "title": f.Title, "kind": f.Kind, "required": f.Required}
			if f.Description != "" {
				field["description"] = truncate(f.Description, 200)
			}
			if f.Kind == "multi" {
				field["min_items"], field["max_items"] = f.MinItems, f.MaxItems
			}
			if f.Kind == "text" {
				field["max_length"] = f.MaxLength
			}
			options := []map[string]any{}
			for _, o := range f.Options {
				options = append(options, map[string]any{"value": o.Value, "label": o.Label})
			}
			if len(options) > 0 {
				field["options"] = options
			}
			fields = append(fields, field)
		}
		out["question"] = map[string]any{"id": id, "message": q.Message, "fields": fields}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// mcpDelivery is a pipeline's delivery review as a client decides on it: the
// criteria with their status, and the commit and revisions the decision is
// bound to. The machine is asked for the commit, as the review page asks it.
func (s *server) mcpDelivery(ctx context.Context, uid int64, id, key string) map[string]any {
	view, err := s.gafferProviders.DeliveryReview(ctx, uid, id, key)
	if err != nil {
		return map[string]any{"open": false, "note": "The delivery review could not be read. Read the outcome again."}
	}
	criteria := []map[string]any{}
	for _, c := range view.Criteria {
		criteria = append(criteria, map[string]any{"id": c.ID, "text": truncate(c.Text, 300), "status": c.Status, "evidence": len(c.Evidence)})
	}
	stages := view.Stages
	if stages == nil {
		stages = []string{}
	}
	return map[string]any{"open": view.Open, "criteria_revision": view.CriteriaRevision, "review_revision": view.ReviewRevision, "commit": view.Commit,
		"commit_state": view.CommitState, "commit_note": truncate(view.CommitNote, 300), "criteria": criteria,
		"send_back_stages": stages, "default_stage": view.DefaultStage, "next": view.Next}
}

// mcpPipelineSeen refuses a change to a pipeline that is not as the caller
// read it, or that was not read: seen_updated_at is the pipeline's updated_at
// from that read. A key the outcome does not have is named with those it has.
func mcpPipelineSeen(o store.GafferOutcome, key string, args map[string]any, done string) (store.GafferOutcomeSession, error) {
	seen, _ := args["seen_updated_at"].(float64)
	keys := []string{}
	for _, piece := range o.Sessions {
		if piece.Key == key {
			if seen < 1 || piece.UpdatedAt != int64(seen) {
				return piece, errors.New("That pipeline has changed since it was read, or seen_updated_at (the pipeline’s updated_at from that read) was not given. Nothing was " + done + ". Read the outcome again first.")
			}
			return piece, nil
		}
		keys = append(keys, piece.Key)
	}
	return store.GafferOutcomeSession{}, errors.New("That outcome has no pipeline \"" + key + "\". Its pipelines are: " + strings.Join(keys, ", ") + ". Nothing was " + done + ".")
}

// errMCPRetryUncertain refuses a retry before its machine has answered, which would settle nothing.
var errMCPRetryUncertain = errors.New("reet is not sure this pipeline's session started: its launch was sent and not answered. Check the machine with reet_check_pipeline_launch first; it is tried again only once reet knows. Nothing was changed.")

var errRemoteSessionsOff = errors.New("Remote sessions are disabled on this controller, so the Factory cannot start or steer any.")

var errFactoryForbidden = errors.New("The Factory needs a writer account, and changing it needs a connection with management access.")

func (s *server) executeMCPFactory(ctx context.Context, access mcpAccess, name string, args map[string]any) (map[string]any, error) {
	if access.User.Role == "viewer" || mcpFactoryWrites[name] && !access.canWrite() {
		return nil, errFactoryForbidden
	}
	// A stage agent uses the same connection as the person's own client on
	// its machine, so a connection approves a merge only when the person has
	// allowed it to. Gaffer's own tools and the signed-in browser are the
	// person's and are not connections.
	if name == "reet_approve_pipeline_merge" && !access.inApp() && !access.Connection.ApproveMerges {
		return nil, errors.New("This connection may not approve merges. Approve it in reet, or turn on May approve Factory merges under Account → MCP access, Factory access. Nothing was approved.")
	}
	// The same holds for an agent's approval or question and for a delivery
	// review. Gaffer takes those only for an outcome whose decisions the
	// person gave it, by its own path, never through these tools.
	browser := access.Connection.ID == 0 && access.Connection.Kind == "browser"
	// Ending a worker's session is the person's too, unless they allowed connections to.
	if name == "reet_stop_pipeline_worker" && !browser && !access.Connection.StopWorkers {
		return nil, errors.New("This connection may not stop Factory workers. Stop it in reet, or turn on May stop Factory workers under Account → MCP access, Factory access. Nothing was stopped.")
	}
	if mcpFactoryDecisions[name] && !browser && !access.Connection.FactoryDecisions {
		return nil, errors.New("This connection may not answer stage agents or decide delivery reviews. Do it in reet, or turn on May answer stage agents and decide deliveries under Account → MCP access, Factory access. Nothing was changed.")
	}
	// Changing a stage's agent, model, effort or skills is choosing the crew
	// again, after the start, so it needs the same permission as a work order's crew.
	if what, crewChange := mcpCrewChanges[name]; crewChange && !access.Connection.ChooseCrew {
		refusal := "This connection may not choose the crew, so it may not " + what + ". Change it on the Factory page."
		if crewSwitchable(access) {
			refusal += " " + workOrderCrewAllowNote
		}
		return nil, errors.New(refusal + " Nothing was changed.")
	}
	// The browser's routes are stopped by the fence before they run; these
	// tools arrive as a POST to /mcp, which the fence lets through to be
	// checked per tool, so the check is made here.
	if mcpFactoryWrites[name] {
		if err := s.fenceRefusal(); err != nil {
			return nil, err
		}
	}
	out, err := s.runMCPFactory(ctx, access, name, args)
	if errors.Is(err, store.ErrNotFound) {
		return nil, errors.New("That outcome is not available to this account. List the Factory to see the outcomes there are.")
	}
	// The times in a read are the controller's; read_at is its clock at the read, to measure them against.
	if err == nil && mcpFactoryReads[name] {
		out["read_at"] = time.Now().UnixMilli()
	}
	return out, err
}

func (s *server) runMCPFactory(ctx context.Context, access mcpAccess, name string, args map[string]any) (map[string]any, error) {
	// Handover notes and reports are session text. Gaffer's own call returns
	// them only when the provider that will read the result is allowed it.
	uid, full := access.User.ID, access.canWrite() && (access.Connection.Kind != "gaffer" || gaffer.SessionTextAllowed(ctx))
	str := func(key string) string { v, _ := args[key].(string); return v }
	switch name {
	case "reet_list_factory":
		return s.mcpListFactory(uid, args, str)
	case "reet_list_factory_projects":
		return s.mcpListFactoryProjects(uid)
	case "reet_list_pathways":
		return s.mcpListPathways(uid, args)
	case "reet_check_work_order":
		return s.mcpCheckWorkOrder(uid, access, args)
	case "reet_list_crew_options":
		return s.mcpCrewOptions(access, str("project_id"), str("agent"), args)
	}
	id, key := str("outcome_id"), str("pipeline")
	if id != "" {
		// Any call on its outcome from the controlling connection is the controller being there.
		s.gafferProviders.ControllerSeen(uid, id, access.Connection.ID)
	}
	switch name {
	case "reet_get_work_report":
		return s.mcpGetWorkReport(ctx, uid, id, full)
	case "reet_get_factory_outcome":
		return s.mcpGetFactoryOutcome(ctx, uid, id, key, full, args, str)
	}
	spec := mcpFactorySpecs[name]
	if spec.confirm && args["confirm"] != true {
		return nil, errors.New("Pass confirm=true only when the user has asked for exactly this, or to steer an outcome this connection controls. Nothing was changed.")
	}
	// A work order that continues an outcome gets one sentence for not yours,
	// not there, finished and archived, as the page's check gives.
	if text, ok := args["work_order"].(string); ok && name == "reet_add_pipelines" {
		if order, problems := gaffer.ParseWorkOrder(text); len(problems) == 0 && order.Continues != "" {
			if o, running, err := s.workOrderRunning(uid, order.Continues); err != nil {
				return nil, err
			} else if !running {
				return nil, errors.New(workOrderNotRunning)
			} else if problems = gaffer.WorkOrderAfterProblems(o, order); len(problems) > 0 && order.Continues == id {
				return nil, errors.New("The work order has problems: " + mcpProblemLines(problems) + " Nothing was started.")
			}
		}
	}
	// An outcome on YOLO has agents that act without approvals. Whatever sets
	// one going, moves it on or lets it merge is decided on the Factory page
	// by the person: what its agents are told, what joins them, a stage sent
	// back, a pipeline tried again or moved on, and a merge approved. A client
	// can still read it, make a pipeline wait for approval, ask for a report
	// and stop it.
	if spec.yoloBlocked {
		cur, err := s.gafferProviders.Outcome(uid, id)
		if err != nil {
			return nil, err
		}
		// The agent that controls the outcome asked for YOLO and the person said yes: only it keeps steering.
		if cur.Yolo && !access.Connection.FullControl() && (cur.ControllerID == 0 || cur.ControllerID != access.Connection.ID) {
			return nil, errors.New("This outcome runs on YOLO, so its agents act without approvals. Telling them, answering them, adding pipelines, sending work back, trying a pipeline again, changing a stage's agent or skills, moving it on, deciding its delivery and approving its merge are done on the Factory page. Nothing was changed.")
		}
		if name == "reet_send_pipeline_back" || name == "reet_move_pipeline_on" {
			if err := mcpStageNamed(cur, key, str("stage")); err != nil {
				return nil, err
			}
		}
		// A key the outcome does not have is named as such, not as a pipeline that is not stopped or already checked.
		if name == "reet_retry_pipeline" || name == "reet_check_pipeline_launch" {
			if !slices.ContainsFunc(cur.Sessions, func(p store.GafferOutcomeSession) bool { return p.Key == key }) {
				_, err := mcpPipelineSeen(cur, key, nil, "changed")
				return nil, err
			}
		}
		for _, piece := range cur.Sessions {
			if piece.Key != key {
				continue
			}
			// Work that waits for a decision is what was shown for it. A stage
			// agent holds the same kind of connection as the person's client,
			// so over one, nothing is told to an agent whose work is being decided on.
			if name == "reet_tell_pipeline_agent" && !access.inApp() && (piece.State == "ready_to_merge" || piece.State == "delivery_review") {
				return nil, errors.New("That pipeline is waiting for a merge approval or a delivery review, so its agent is not told anything over MCP: what it did next would not be the work that was shown for the decision. Send the work back with a reason instead, or tell the agent in reet. No instruction was queued.")
			}
			// The parts of a split stage share its name, so the part says which one was read.
			if name == "reet_move_pipeline_on" && str("part") == "" && piece.Stage < len(piece.Stages) && piece.Stages[piece.Stage].Part != "" {
				return nil, errors.New("The stage in hand is one part of a split stage. Pass part, the part you read as in hand (part_in_hand), so a call made twice does not close the next part too. Nothing was changed.")
			}
		}
	}
	if !s.terminalEnabled() && name != "reet_stop_outcome" && name != "reet_archive_outcome" && name != "reet_set_pipeline_merge" {
		return nil, errRemoteSessionsOff
	}
	// It starts and approves nothing, so like reet_stop_outcome it is not refused on YOLO.
	if name == "reet_stop_pipeline_worker" {
		return s.mcpStopPipelineWorker(ctx, access, uid, id, key, str("request_id"))
	}
	// The record moves while pipelines run, so a control that checks the
	// revision is applied to the record as it now stands and tried again if
	// a pipeline stepped in between.
	c := &mcpFactoryControl{
		s: s, ctx: ctx, access: access, uid: uid, name: name, id: id, key: key, args: args, str: str,
		applied: true, unchanged: "this outcome had already finished",
	}
	c.latest = func(act func(revision int64) (store.GafferOutcome, error)) (store.GafferOutcome, error) {
		for attempt := 0; ; attempt++ {
			cur, err := c.s.gafferProviders.Outcome(c.uid, c.id)
			if err != nil {
				return cur, err
			}
			o, err := act(cur.Revision)
			if !errors.Is(err, store.ErrGafferOutcomeBusy) || attempt >= 4 {
				return o, err
			}
		}
	}
	var early map[string]any
	var err error
	switch name {
	case "reet_start_outcome":
		early, err = c.startOutcome()
	case "reet_add_pipelines":
		err = c.addPipelines()
	case "reet_send_pipeline_back":
		err = c.sendPipelineBack()
	case "reet_move_pipeline_on":
		err = c.movePipelineOn()
	case "reet_retry_pipeline":
		err = c.retryPipeline()
	case "reet_check_pipeline_launch":
		err = c.checkPipelineLaunch()
	case "reet_set_pipeline_stage":
		err = c.setPipelineStage()
	case "reet_choose_stage_skill":
		err = c.chooseStageSkill()
	case "reet_set_pipeline_merge":
		err = c.setPipelineMerge()
	case "reet_approve_pipeline_merge":
		err = c.approvePipelineMerge()
	case "reet_stop_outcome":
		err = c.stopOutcome()
	case "reet_archive_outcome":
		err = c.archiveOutcome()
	case "reet_answer_pipeline_agent":
		err = c.answerPipelineAgent()
	case "reet_decide_delivery":
		err = c.decideDelivery()
	case "reet_request_approval":
		early, err = c.requestApproval()
	case "reet_report_outcome":
		err = c.reportOutcome()
	}
	if err != nil {
		return nil, err
	}
	if early != nil {
		return early, nil
	}
	if !c.applied {
		return c.notApplied(), nil
	}
	return c.finished(), nil
}

// mcpFactoryControl carries one Factory control from its checks to its answer.
type mcpFactoryControl struct {
	s             *server
	ctx           context.Context
	access        mcpAccess
	uid           int64
	name, id, key string
	args          map[string]any
	str           func(string) string
	latest        func(func(int64) (store.GafferOutcome, error)) (store.GafferOutcome, error)
	o             store.GafferOutcome
	crewIgnored   bool
	choseCrew     bool
	delivery      bool
	onMachine     string
	changed       map[string]any
	applied       bool
	unchanged     string
	stands        string
}

// Said when a pipeline is made to wait once its merge was approved.
const mcpMergeStands = "this merge was already approved, and waiting does not withdraw that or stop it. Sending the pipeline back before the merge starts does"

// Said when it had begun by itself.
const mcpMergeRuns = "its merge has started, or may have, and waiting does not stop it. Once it runs, sending the pipeline back does, unless it has merged by then"

func (c *mcpFactoryControl) startOutcome() (map[string]any, error) {
	// A start that was not answered is asked again, and must not start a
	// second outcome: the request_id is required, and the same one is
	// answered with the outcome it already started, whatever else has
	// changed since (the machine going offline, say).
	rid := c.str("request_id")
	if !store.ValidGafferOutcomeID(rid) {
		return nil, errors.New("Pass request_id: 32 lowercase hexadecimal characters you choose for this start and keep if you ask again, so a call that was not answered does not start a second outcome. Nothing was started.")
	}
	if existing, eerr := c.s.gafferProviders.Outcome(c.uid, rid); eerr == nil {
		return map[string]any{"outcome": mcpOutcomeRow(existing, c.s.mcpGoals(c.uid)), "applied": false, "each_in_vm": existing.EachInVM, "note": "This request_id already started this outcome. Nothing more was started. " + mcpOutcomeMore}, nil
	}
	in, _, ignored, chose, perr := c.s.mcpStartInput(c.uid, c.access, c.args)
	if perr != nil {
		return nil, perr
	}
	c.crewIgnored, c.choseCrew = ignored, chose
	in.RequestID = rid
	o, err := c.s.gafferProviders.CreateOutcome(c.uid, in)
	c.o, c.id = o, o.ID
	if err == nil && in.VMIfRoom && !o.EachInVM {
		c.onMachine = c.s.gafferProviders.VMRoomWhy(c.uid, o)
	}
	c.delivery = slices.ContainsFunc(in.Sessions, func(p gaffer.OutcomeSession) bool { return len(p.Criteria) > 0 })
	if err == nil {
		c.s.recordAddedSkills(c.uid, o, len(in.Sessions))
	}
	return nil, err
}

func (c *mcpFactoryControl) addPipelines() error {
	_, pathwayName, pipelines, crew, perr := c.s.mcpPipelinesFor(c.uid, c.name, c.args, c.id)
	c.crewIgnored = len(crew) > 0
	if perr != nil {
		return perr
	}
	// Added pipelines run on the crew the outcome resolves for them. A
	// connection that may choose a crew is told so rather than have it ignored.
	if c.crewIgnored && c.access.Connection.ChooseCrew {
		return errors.New("reet_add_pipelines takes no crew: added pipelines run on the crew the outcome resolves for them. Remove crew: from the work order and give the stages a tier with tiers: instead. Nothing was added.")
	}
	_, perr = c.s.mcpUsePathway(c.uid, pathwayName, pipelines)
	if perr != nil {
		return perr
	}
	objective, where := "", stageWhere{}
	if existing, e := c.s.gafferProviders.Outcome(c.uid, c.id); e == nil {
		objective, where = existing.Objective, c.s.existingOutcomeWhere(c.uid, existing.AgentID, existing.Tool)
	}
	c.s.resolveStageSkills(c.uid, objective, pipelines, where)
	o, err := c.s.gafferProviders.AddPipelines(c.uid, c.id, gaffer.AddPipelinesInput{Confirmed: true, Sessions: pipelines})
	c.delivery = slices.ContainsFunc(pipelines, func(p gaffer.OutcomeSession) bool { return len(p.Criteria) > 0 })
	if err == nil {
		c.s.recordAddedSkills(c.uid, o, len(pipelines))
	}
	c.o = o
	return err
}

func (c *mcpFactoryControl) sendPipelineBack() error {
	// A stage sent back starts again, so the same call made twice would
	// end the stage that had just restarted: it is of the pipeline as read.
	cur, cerr := c.s.gafferProviders.Outcome(c.uid, c.id)
	if cerr != nil {
		return cerr
	}
	if _, err := mcpPipelineSeen(cur, c.key, c.args, "sent back"); err != nil {
		return err
	}
	o, err := c.s.gafferProviders.SendPipelineBackByMCP(c.uid, c.id, c.key, c.str("stage"), c.str("reason"))
	c.o = o
	return err
}

func (c *mcpFactoryControl) movePipelineOn() error {
	// The stage is what makes this the move the caller read: without it a pipeline that has moved on since would be moved again.
	if c.str("stage") == "" {
		return errors.New("Pass stage, the stage you read as in hand, so a pipeline that has moved on since is not moved again. Nothing was changed.")
	}
	o, err := c.s.gafferProviders.MovePipelinePartOn(c.uid, c.id, c.key, c.str("stage"), c.str("part"), c.str("summary"), c.access.Connection.ID)
	c.o = o
	return err
}

func (c *mcpFactoryControl) retryPipeline() error {
	o, err := c.latest(func(int64) (store.GafferOutcome, error) {
		// Read where the retry is applied: a launch reet cannot confirm is checked
		// first, as on the page, and one that became so since the read above is too.
		cur, err := c.s.gafferProviders.Outcome(c.uid, c.id)
		if err != nil {
			return cur, err
		}
		if slices.ContainsFunc(cur.Sessions, func(p store.GafferOutcomeSession) bool { return p.Key == c.key && gaffer.Uncertain(p) }) {
			return cur, errMCPRetryUncertain
		}
		return c.s.gafferProviders.RetryPipeline(c.uid, c.id, c.key, cur.Revision)
	})
	c.o = o
	return err
}

func (c *mcpFactoryControl) checkPipelineLaunch() error {
	o, err := c.latest(func(revision int64) (store.GafferOutcome, error) {
		return c.s.gafferProviders.CheckPipelineLaunch(c.uid, c.id, c.key, revision)
	})
	c.o = o
	return err
}

func (c *mcpFactoryControl) setPipelineStage() error {
	o, err := c.latest(func(int64) (store.GafferOutcome, error) {
		set, changed, serr := c.s.mcpSetPipelineStage(c.uid, c.id, c.key, c.args)
		c.changed = changed
		return set, serr
	})
	c.o = o
	return err
}

func (c *mcpFactoryControl) chooseStageSkill() error {
	// The choice retries itself when the controller wrote in between, so it is not wrapped in latest.
	o, changed, err := c.s.mcpChooseStageSkill(c.uid, c.id, c.key, c.args)
	c.o, c.changed = o, changed
	if err == nil && changed == nil {
		// Nothing came back to show: the skill to take off was not on the stage.
		c.applied, c.unchanged = false, "that skill is not on this stage"
	}
	return err
}

func (c *mcpFactoryControl) setPipelineMerge() error {
	// A client may only make a pipeline wait. Letting one merge by itself is the
	// person's own choice, made on the Factory page.
	if mode := c.str("mode"); mode != "" && mode != "wait" {
		return errors.New("Over MCP a pipeline can only be made to wait for approval. Letting it merge by itself is set on the Factory page.")
	}
	was, rerr := c.s.gafferProviders.Outcome(c.uid, c.id)
	if rerr != nil {
		return rerr
	}
	o, err := c.s.gafferProviders.SetPipelineAutoMerge(c.uid, c.id, c.key, false, false)
	c.o = o
	mergedItself := slices.ContainsFunc(was.Sessions, func(p store.GafferOutcomeSession) bool { return p.Key == c.key && p.AutoMerge })
	for _, p := range o.Sessions {
		switch {
		case p.Key != c.key:
		case p.MergeApproved && (p.Moving() || gaffer.Uncertain(p)):
			c.stands = mcpMergeStands
		case c.s.gafferProviders.MergeMayRun(c.uid, p):
			c.stands = mcpMergeRuns
		}
	}
	if c.stands != "" && !mergedItself {
		c.applied, c.unchanged = false, c.stands
	}
	return err
}

func (c *mcpFactoryControl) approvePipelineMerge() error {
	// An approval is of the pipeline as the caller read it. One that has
	// changed since (sent back and done again, say) is different work, so
	// an approval made earlier, or one Gaffer asked for and the person
	// answered later, does not carry over to it.
	o, err := c.latest(func(revision int64) (store.GafferOutcome, error) {
		cur, err := c.s.gafferProviders.Outcome(c.uid, c.id)
		if err != nil {
			return cur, err
		}
		// The same approval asked again is answered as already given: the
		// pipeline moved when it was approved, so it is no longer as read.
		for _, piece := range cur.Sessions {
			if piece.Key == c.key && piece.MergeApproved && piece.State != "ready_to_merge" {
				c.applied, c.unchanged = false, "this pipeline’s merge was already approved"
				return cur, nil
			}
		}
		if _, err := mcpPipelineSeen(cur, c.key, c.args, "approved"); err != nil {
			return cur, err
		}
		return c.s.gafferProviders.ApproveMerge(c.uid, c.id, c.key, cur.Revision, "")
	})
	c.o = o
	return err
}

func (c *mcpFactoryControl) stopOutcome() error {
	// Stopping is everything the person means by it: nothing more starts,
	// and nothing still moving is looked after.
	var before int64
	o, err := c.latest(func(revision int64) (store.GafferOutcome, error) {
		before = revision
		return c.s.gafferProviders.StopFollowingOutcome(c.uid, c.id, revision)
	})
	c.o = o
	// An outcome that had already finished is left as it is.
	c.applied = err == nil && o.Revision != before
	return err
}

func (c *mcpFactoryControl) archiveOutcome() error {
	// Only a finished outcome goes: one still moving is stopped first, which
	// is how a client finishes one. archive=false brings it back.
	archive := c.args["archive"] != false
	var before int64
	o, err := c.latest(func(revision int64) (store.GafferOutcome, error) {
		before = revision
		return c.s.gafferProviders.ArchiveOutcome(c.uid, c.id, revision, archive)
	})
	if errors.Is(err, store.ErrGafferOutcomeActive) {
		return errors.New(err.Error() + " reet_stop_outcome stops it, and then it can be put away. Nothing was changed.")
	}
	c.o = o
	c.applied, c.unchanged = err == nil && o.Revision != before, "it was already archived"
	if !archive {
		c.unchanged = "it was not archived"
	}
	return err
}

func (c *mcpFactoryControl) answerPipelineAgent() error {
	o, err := c.s.gafferProviders.Outcome(c.uid, c.id)
	if err != nil {
		return err
	}
	c.o = o
	piece, serr := mcpPipelineSeen(o, c.key, c.args, "answered")
	if serr != nil {
		return serr
	}
	// What is answered is what the read shows waiting now, first in line.
	waiting := c.s.mcpWaiting(c.uid, piece)
	approval, _ := waiting["approval"].(map[string]any)
	question, _ := waiting["question"].(map[string]any)
	gone := errors.New("That is not what this pipeline’s agent is waiting on now. Read the outcome again: waiting has the approval or question first in line. Nothing was answered.")
	switch {
	case c.str("approval_id") != "" && c.str("question_id") == "":
		allow, given := c.args["allow"].(bool)
		if !given {
			return errors.New("Pass allow, true or false, with approval_id. Nothing was answered.")
		}
		if approval == nil || approval["id"] != c.str("approval_id") {
			return gone
		}
		if expected, supplied := c.args["expected_command"]; supplied && expected != approval["command"] {
			return gone
		}
		if allow && approval["truncated"] == true {
			return errors.New("That approval is longer than is shown here, so over MCP it can only be denied. Allow it in reet, where all of it is shown. Nothing was answered.")
		}
		err = c.s.terminals.PermissionChat(c.ctx, c.uid, piece.SessionID, c.str("approval_id"), allow, false)
	case c.str("question_id") != "" && c.str("approval_id") == "":
		if question == nil || question["id"] != c.str("question_id") {
			return gone
		}
		action, answers := "decline", json.RawMessage(nil)
		if c.args["decline"] != true {
			if _, given := c.args["answers"].(map[string]any); !given {
				return errors.New("Pass answers, an object of each field’s key to its answer, or decline=true. Nothing was answered.")
			}
			action = "accept"
			answers, _ = json.Marshal(c.args["answers"])
		}
		err = c.s.terminals.AnswerQuestionChat(c.ctx, c.uid, piece.SessionID, c.str("question_id"), action, answers)
	default:
		return errors.New("Pass approval_id with allow, or question_id with answers, from waiting in reet_get_factory_outcome. Nothing was answered.")
	}
	if err != nil {
		// The words the session's own page would show for it.
		capture := &replyCapture{header: http.Header{}}
		c.s.terminalChatError(capture, err)
		var reply struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(capture.body.Bytes(), &reply) != nil || reply.Error == "" {
			reply.Error = "the session’s machine did not take the answer"
		}
		return errors.New("Nothing was answered: " + reply.Error + ". Read the outcome again before answering again.")
	}
	return nil
}

func (c *mcpFactoryControl) decideDelivery() error {
	// The decision is of the review as it was read: the revisions, the
	// commit and each criterion's status are checked again as the page's
	// are, and the same request_id is answered from its record.
	statuses := map[string]string{}
	if given, ok := c.args["statuses"].(map[string]any); ok {
		for criterion, status := range given {
			statuses[criterion], _ = status.(string)
		}
	}
	whole := func(key string) int { n, _ := c.args[key].(float64); return int(n) }
	recorded := false
	o, _, _, recorded, err := c.s.gafferProviders.DecideDelivery(c.ctx, c.uid, c.id, c.key, gaffer.DeliveryDecisionInput{RequestID: c.str("request_id"), Decision: c.str("decision"),
		CriteriaRevision: whole("criteria_revision"), ReviewRevision: whole("review_revision"), Commit: c.str("commit"), Statuses: statuses, Notes: c.str("notes"), Stage: c.str("stage"), Confirmed: true, ByMCP: true,
		Log: func(d store.GafferDeliveryDecision) {
			c.s.event(c.uid, "mcp", "mcp-factory-control", "", map[string]any{"connection": c.access.Connection.Name, "tool": c.name, "outcome": c.id, "pipeline": c.key, "decision": d.Decision})
		}})
	c.o = o
	if err == nil && !recorded {
		c.applied, c.unchanged = false, "this request_id already recorded this decision"
	}
	return err
}

func (c *mcpFactoryControl) requestApproval() (map[string]any, error) {
	if refused := c.s.yoloRefusal(); refused != nil {
		return nil, errors.New(refused.Error() + " Nothing was asked.")
	}
	o, err := c.s.gafferProviders.RequestOutcomeApproval(c.uid, c.id, c.access.Connection.ID, c.str("kind"), c.str("reason"))
	if err != nil {
		return nil, err
	}
	c.o = o
	return map[string]any{"outcome": mcpOutcomeRow(o, c.s.mcpGoals(c.uid)), "applied": true, "note": "The user is asked in reet. Poll reet_list_events with source=gaffer for gaffer-approval-answered, and keep steering meanwhile: nothing changes until they answer."}, nil
}

func (c *mcpFactoryControl) reportOutcome() error {
	o, err := c.s.gafferProviders.ReviewOutcome(c.ctx, gaffer.Principal{UserID: c.uid, CanUseLocal: c.access.User.Role == "owner" || c.access.User.Role == "admin"}, c.id, 0)
	c.o = o
	return err
}

func (c *mcpFactoryControl) notApplied() map[string]any {
	return map[string]any{"outcome": mcpOutcomeRow(c.o, c.s.mcpGoals(c.uid)), "applied": false, "note": "Nothing was changed: " + c.unchanged + ". " + mcpOutcomeMore}
}

func (c *mcpFactoryControl) finished() map[string]any {
	detail := map[string]any{"connection": c.access.Connection.Name, "tool": c.name, "outcome": c.id, "pipeline": c.key}
	if c.choseCrew {
		detail["chose_crew"] = true
	}
	if c.changed != nil {
		detail["stage"] = c.str("stage")
		if c.name == "reet_choose_stage_skill" {
			detail["skill"], detail["action"] = c.str("skill_id"), c.str("action")
			if c.str("part") != "" {
				detail["part"] = c.str("part")
			}
		} else {
			detail["agent"], detail["model"], detail["effort"] = c.str("agent"), c.str("model"), c.str("effort")
			if c.str("part") != "" {
				detail["part"] = c.str("part")
			}
		}
	}
	if c.name != "reet_decide_delivery" { // Logged as it was recorded.
		c.s.event(c.uid, "mcp", "mcp-factory-control", "", detail)
	}
	if mcpControllerActs[c.name] {
		c.s.gafferProviders.ControllerActed(c.uid, c.id, c.key, c.access.Connection.ID)
	}
	note := mcpOutcomeMore
	if c.stands != "" {
		note = "It no longer merges by itself, but " + c.stands + ". " + note
	}
	if c.name == "reet_choose_stage_skill" {
		if c.str("action") == "remove" {
			note = "The skill was taken off this stage. " + note
		} else {
			note = "The skill's guidance as it is now is pinned to this stage, so a later change to the skill does not reach it. " + note
		}
	}
	if c.changed["in_hand"] == true {
		note = "This is the stage in hand: it takes the change when it next starts (tried again or sent back), and its running session is not touched. " + note
	}
	if c.changed["effort_not_offered"] != nil {
		note = "The agent does not offer the effort " + c.changed["effort_not_offered"].(string) + " here, so the stage will start on another effort it offers or its default effort. " + note
	}
	switch {
	case c.choseCrew:
		note = workOrderCrewAppliedNote + " " + note
	case c.crewIgnored && c.name == "reet_start_outcome" && crewSwitchable(c.access):
		note = workOrderCrewNote + " " + workOrderCrewAllowNote + " " + note
	case c.crewIgnored:
		note = workOrderCrewNote + " " + note
	}
	if c.delivery {
		note = mcpDeliveryNote + " " + note
	}
	if c.name == "reet_check_pipeline_launch" {
		// What the check found is on the pipeline, which the outcome in short leaves out.
		for _, piece := range c.o.Sessions {
			switch {
			case piece.Key != c.key:
			case piece.State == "failed" || piece.State == "unfollowed" || piece.State == "cancelled":
				note = piece.Note + " " + note
			default:
				note = "The launch did start its session, which still runs: reet takes it up rather than start a second. " + note
			}
		}
	}
	if c.onMachine != "" {
		note = "These pipelines run on the machine, not in reet microVMs: " + c.onMachine + " " + note
	}
	out := map[string]any{"outcome": mcpOutcomeRow(c.o, c.s.mcpGoals(c.uid)), "applied": true, "note": note}
	if c.name == "reet_start_outcome" {
		out["each_in_vm"] = c.o.EachInVM
	}
	if c.changed != nil {
		out["stage"] = c.changed
	}
	return out
}

// mcpListFactory answers with the outcomes in short, filtered by state and archive.
func (s *server) mcpListFactory(uid int64, args map[string]any, str func(string) string) (map[string]any, error) {
	// A row carries states only, so what each stage has used is not read for it.
	rows, err := s.gafferProviders.OutcomesInShort(uid)
	if err != nil {
		return nil, err
	}
	out, goals := []any{}, s.mcpGoals(uid)
	for _, o := range rows {
		inState := func(piece store.GafferOutcomeSession) bool { return piece.State == str("state") }
		if o.ArchivedAt > 0 && args["include_archived"] != true || str("outcome_id") != "" && o.ID != str("outcome_id") ||
			str("state") != "" && o.State != str("state") && !slices.ContainsFunc(o.Sessions, inState) {
			continue
		}
		out = append(out, mcpOutcomeRow(o, goals))
	}
	// The builds answer "is this controller, or that machine, new enough
	// for a feature": a client otherwise has to guess from side effects.
	machines := []map[string]any{}
	if agents, err := s.st.SyncAgentsFor(uid); err == nil {
		for _, a := range agents {
			machines = append(machines, map[string]any{"id": a.ID, "name": a.Host, "version": a.Version, "commit": a.Commit, "last_seen": a.LastSeen})
		}
	}
	return mcpPage(out, args, map[string]any{"controller": map[string]any{"version": s.version, "commit": s.commit}, "machines": machines})
}

func (s *server) mcpListFactoryProjects(uid int64) (map[string]any, error) {
	rows, err := s.st.ListFolderProjectsFor(uid)
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, row := range rows {
		out = append(out, map[string]any{"id": row.ID, "name": row.Name, "machine": row.Host, "git": row.IsRepo})
	}
	return map[string]any{"projects": out}, nil
}

// mcpListPathways lists a pathway's stages by name; their prompts are not.
func (s *server) mcpListPathways(uid int64, args map[string]any) (map[string]any, error) {
	rows, err := s.gafferProviders.Pathways(uid)
	if err != nil {
		return nil, err
	}
	out := []any{}
	for _, p := range rows {
		if !p.Enabled {
			continue
		}
		stages := []string{}
		for _, st := range p.Stages {
			stages = append(stages, store.GafferOutcomeStage{Kind: st.Kind, Name: st.Name}.Label())
		}
		problems := s.gafferProviders.PathwayProblems(p, s.templateSkills(uid))
		if problems == nil {
			problems = []string{}
		}
		out = append(out, map[string]any{"id": p.ID, "name": p.Name, "description": p.Description, "stages": stages, "problems": problems})
	}
	// Fifty pathways of twelve named stages do not fit one answer, so they are paged.
	return mcpPage(out, args, nil)
}

func (s *server) mcpGetWorkReport(ctx context.Context, uid int64, id string, full bool) (map[string]any, error) {
	o, err := s.gafferProviders.WorkReportOutcome(uid, id)
	if err != nil {
		return nil, err
	}
	// Criteria go where reet_get_factory_outcome gives them: to a full read only.
	opts := gaffer.WorkReportOptions{Handovers: full, Criteria: full}
	if full {
		opts.Live = s.workReportLive(ctx, uid, o)
	}
	return map[string]any{"report": gaffer.WorkReport(o, opts)}, nil
}

func (s *server) mcpGetFactoryOutcome(ctx context.Context, uid int64, id, key string, full bool, args map[string]any, str func(string) string) (map[string]any, error) {
	o, err := s.gafferProviders.Outcome(uid, id)
	if err != nil {
		return nil, err
	}
	// An outcome of many pipelines can be too long to read whole, so one can be read alone.
	if key != "" {
		o.Sessions = slices.DeleteFunc(o.Sessions, func(piece store.GafferOutcomeSession) bool { return piece.Key != key })
		if len(o.Sessions) == 0 {
			return nil, errors.New("That outcome has no pipeline \"" + key + "\". reet_list_factory has the keys of its pipelines.")
		}
	}
	// One stage's handover whole, where a read of the outcome clips each to mcpHandoverBytes.
	if named := str("handover_stage"); named != "" {
		if key == "" {
			return nil, errors.New("Pass pipeline with handover_stage: the key of the pipeline whose stage it is.")
		}
		if !full {
			return nil, errors.New("Handover notes are derived from session text, so they go only to a connection with management scope.")
		}
		if err := mcpStageNamed(o, key, named); err != nil {
			return nil, errors.New(strings.TrimSuffix(err.Error(), " Nothing was changed."))
		}
		// The parts of a split stage share its name, so each part's note is given.
		notes, left, cut := []map[string]any{}, mcpResponseLimit-2000, false
		out := map[string]any{"outcome_id": o.ID, "pipeline": key}
		// Gaffer does not review a controlled stage, and an open stage has no handover yet: the controller judges the agent's own reply.
		if piece := o.Sessions[0]; piece.ControllerNote != "" && piece.SessionID != "" && piece.Stage < len(piece.Stages) && piece.Stages[piece.Stage].Label() == named {
			if r, err := s.gafferProviders.LatestReply(uid, piece.SessionID); err == nil && r != nil {
				out["agent_reply"] = map[string]any{"text": r.Text, "at": r.At, "start_omitted": r.StartOmitted}
				left -= len(r.Text)
			}
		}
		for _, stage := range o.Sessions[0].Stages {
			if stage.Label() != named || stage.Summary == "" {
				continue
			}
			text := stage.Summary
			if len(text) > left {
				text, cut = truncate(text, left), true
			}
			left -= len(text)
			note := map[string]any{"stage": named, "state": stage.State, "text": text}
			if stage.Part != "" {
				note["part"] = stage.Part
			}
			notes = append(notes, note)
		}
		out["handovers"] = notes
		if cut {
			out["truncated"] = true
		}
		return out, nil
	}
	return map[string]any{"outcome": s.mcpOutcome(ctx, uid, o, full, args["full_objective"] == true)}, nil
}

// mcpSetPipelineStage gives one stage a new agent, model and effort, as the
// Factory page does, once the project's machine can take them. A stage still
// to come takes them when it starts; the stage in hand, for its next start. It
// is of the pipeline as the caller read it, and answers with the stage as a
// read of the outcome shows it.
func (s *server) mcpSetPipelineStage(uid int64, id, key string, args map[string]any) (store.GafferOutcome, map[string]any, error) {
	str := func(key string) string { v, _ := args[key].(string); return v }
	cur, err := s.gafferProviders.Outcome(uid, id)
	if err != nil {
		return cur, nil, err
	}
	piece, err := mcpPipelineSeen(cur, key, args, "changed")
	if err != nil {
		return cur, nil, err
	}
	if err := mcpStageNamed(cur, key, str("stage")); err != nil {
		return cur, nil, err
	}
	at, err := mcpStageAt(cur, piece, str("stage"), str("part"))
	if err != nil {
		return cur, nil, err
	}
	worker := gaffer.WorkOrderMember{Tool: str("agent"), Model: str("model"), Effort: str("effort")}
	// A machine that is away or never described its agents is not judged: the stage's start checks the choice again.
	if machine, judged := s.gafferProviders.StageMachine(cur, piece); judged {
		options, _, err := s.crewOptionsOn(uid, machine)
		if err != nil {
			return cur, nil, err
		}
		if len(options) == 0 {
			where := "This outcome's machine"
			if machine != cur.AgentID {
				where = "This pipeline's microVM"
			}
			return cur, nil, errors.New(where + " can run no agent as a Factory chat now, so the stage cannot be changed to one. Nothing was changed.")
		}
		if problems := crewMemberProblems(worker, "this stage", options); len(problems) > 0 {
			lists := " reet_list_crew_options lists what this machine can run."
			if machine != cur.AgentID {
				lists = " This pipeline works in a microVM, so it is judged on what that microVM can run."
			}
			return cur, nil, errors.New("The stage cannot be changed to that: " + strings.Join(problems, " ") + lists + " Nothing was changed.")
		}
	}
	o, err := s.gafferProviders.SetPipelineStage(uid, id, key, at, gaffer.StageWorker{Tool: worker.Tool, Model: worker.Model, Effort: worker.Effort}, cur.Revision)
	var refused *gaffer.Invalid
	if errors.As(err, &refused) {
		return o, nil, errors.New(err.Error() + " Nothing was changed.")
	}
	if err != nil {
		return o, nil, err
	}
	stage := o.Sessions[slices.IndexFunc(o.Sessions, func(p store.GafferOutcomeSession) bool { return p.Key == key })].Stages[at]
	view := mcpStageWho(stage)
	view["state"] = stage.State
	if stage.EffortNotOffered != "" {
		view["effort_not_offered"] = stage.EffortNotOffered
	}
	if at == piece.Stage {
		view["in_hand"] = true
	}
	return o, view, nil
}

// mcpStageAt is the index of the stage a caller names. The parts of a split
// stage share a name, so which of them is meant is the part's to say.
func mcpStageAt(cur store.GafferOutcome, piece store.GafferOutcomeSession, stage, part string) (int, error) {
	var named []int
	var parts []string
	for i, st := range piece.Stages {
		if st.Label() == stage {
			named = append(named, i)
			parts = append(parts, st.Part)
		}
	}
	switch {
	case len(named) == 0:
		return -1, errors.New("Pass stage, the name of the stage to change as the outcome lists it. Nothing was changed.")
	case len(named) == 1 && part == "":
		return named[0], nil
	}
	for _, i := range named {
		if piece.Stages[i].Part == part && part != "" {
			return i, nil
		}
	}
	if len(named) == 1 {
		return -1, errors.New("The “" + stage + "” stage has no parts, so pass no part. Nothing was changed.")
	}
	return -1, errors.New("More than one stage of that pipeline is called “" + stage + "”. Pass part, one of: " + strings.Join(parts, ", ") + ". Nothing was changed.")
}

// mcpChooseStageSkill gives a stage that is not done one of its skills, or
// takes one off, as "Use for this stage" and remove do on the Factory page: the
// choice is the page's own, made by buddyApply. The stage in hand takes it for
// its next start, as reet_set_pipeline_stage does for its worker; its running
// session is not told. It is of the pipeline as the caller read it, and answers
// with the stage as a read of the outcome shows it.
func (s *server) mcpChooseStageSkill(uid int64, id, key string, args map[string]any) (store.GafferOutcome, map[string]any, error) {
	str := func(key string) string { v, _ := args[key].(string); return v }
	cur, err := s.gafferProviders.Outcome(uid, id)
	if err != nil {
		return cur, nil, err
	}
	piece, err := mcpPipelineSeen(cur, key, args, "changed")
	if err != nil {
		return cur, nil, err
	}
	if err := mcpStageNamed(cur, key, str("stage")); err != nil {
		return cur, nil, err
	}
	at, err := mcpStageAt(cur, piece, str("stage"), str("part"))
	if err != nil {
		return cur, nil, err
	}
	action := map[string]string{"use": "selected", "remove": "dismissed"}[str("action")]
	if action == "" {
		return cur, nil, errors.New("Pass action: use to give the stage the skill, or remove to take it off. Nothing was changed.")
	}
	if str("skill_id") == "" {
		return cur, nil, errors.New("Pass skill_id, the id of a skill from reet_recommend_skills. Nothing was changed.")
	}
	in := buddyContext{OutcomeID: id, Pipeline: key, Stage: at, SkillID: str("skill_id"), Action: action, Revision: str("revision")}
	place, err := s.buddyScope(uid, in)
	if err != nil {
		return cur, nil, errors.New(err.Error() + " Nothing was changed.")
	}
	scope, kind, editable := place.scope, place.stage, place.editable
	if !editable {
		if cur.ArchivedAt > 0 {
			return cur, nil, errors.New("That outcome is archived, so its stages' skills cannot be changed. Nothing was changed.")
		}
		return cur, nil, errors.New(place.refusal + " Nothing was changed.")
	}
	// Taking off a skill the stage does not hold changes nothing, and is answered as that.
	held := false
	for _, sk := range piece.Stages[at].SkillGuidance {
		held = held || sk.ID == in.SkillID
	}
	if action == "dismissed" && !held {
		return cur, nil, nil
	}
	if _, _, refused := s.buddyApply(uid, in, scope, kind); refused != nil {
		if refused.saved {
			return cur, nil, errors.New("The stage's skills were changed, but the choice's receipt could not be saved, so the Factory page may not show it. Read the outcome to see the stage.")
		}
		return cur, nil, errors.New(refused.text + " Nothing was changed.")
	}
	o, err := s.gafferProviders.Outcome(uid, id)
	if err != nil {
		return o, nil, err
	}
	row := slices.IndexFunc(o.Sessions, func(p store.GafferOutcomeSession) bool { return p.Key == key })
	if row < 0 || at >= len(o.Sessions[row].Stages) {
		return o, nil, errors.New("The stage's skills were changed, but the pipeline has moved on since. Read the outcome again.")
	}
	stage := o.Sessions[row].Stages[at]
	view := mcpStageWho(stage)
	view["state"] = stage.State
	if at == o.Sessions[row].Stage {
		view["in_hand"] = true
	}
	return o, view, nil
}

// mcpStartGate is what stops a start before anything is planned, in the order
// a start meets it: a connection without management access, a fenced
// controller, and remote sessions switched off. The dry run asks it first, so
// it never says a start would go ahead when one of these would refuse it.
func (s *server) mcpStartGate(access mcpAccess) error {
	if !access.canWrite() {
		return errFactoryForbidden
	}
	if err := s.fenceRefusal(); err != nil {
		return err
	}
	if !s.terminalEnabled() {
		return errRemoteSessionsOff
	}
	return nil
}

// mcpStageWho is who a stage runs on, as the outcome read and the dry run both
// say it, so a client compares one with the other under the same names.
// withCrewAsked adds to a checked stage what the work order's crew asked for
// its tier, when that is not what will run because the crew is not applied.
func withCrewAsked(item map[string]any, stage store.GafferOutcomeStage, crew map[string]gaffer.WorkOrderMember, applied bool) map[string]any {
	asked, ok := crew[stage.Tier]
	if applied || !ok {
		return item
	}
	// A backup list in the order replaces the saved one only where the crew is applied, so it counts as asked too.
	var spares []store.GafferStageAgent
	if stage.Backup != nil {
		spares = append(spares, *stage.Backup)
	}
	spares = append(spares, stage.More...)
	sameSpares := len(asked.Backups) == 0 || len(asked.Backups) == len(spares)
	for i := 0; sameSpares && i < len(asked.Backups); i++ {
		sameSpares = crewMemberIs(asked.Backups[i], spares[i].Tool, spares[i].Model, spares[i].Effort)
	}
	if crewMemberIs(asked, stage.Tool, stage.Model, stage.Effort) && sameSpares {
		return item
	}
	requested := crewMemberWords(asked)
	if len(asked.Backups) > 0 {
		backups := []map[string]any{}
		for _, b := range asked.Backups {
			backups = append(backups, crewMemberWords(b))
		}
		requested["backups"] = backups
	}
	item["requested"], item["changed"] = requested, workOrderCrewNote
	return item
}

// crewMemberIs reports whether a crew line's member is the agent, model and effort given; a model or effort it leaves out is any.
func crewMemberIs(m gaffer.WorkOrderMember, tool, model, effort string) bool {
	return m.Tool == tool && (m.Model == "" || m.Model == model) && (m.Effort == "" || m.Effort == effort)
}

func crewMemberWords(m gaffer.WorkOrderMember) map[string]any {
	words := map[string]any{"agent": m.Tool}
	if m.Model != "" {
		words["model"] = m.Model
	}
	if m.Effort != "" {
		words["effort"] = m.Effort
	}
	return words
}

func mcpStageWho(stage store.GafferOutcomeStage) map[string]any {
	item := map[string]any{"kind": stage.Kind, "name": stage.Label(), "agent": stage.Tool}
	if stage.Model != "" {
		item["model"] = stage.Model
	}
	if stage.Effort != "" {
		item["effort"] = stage.Effort
	}
	// One part of a stage that was split: parts of a kind sit together and run in order.
	if stage.Part != "" {
		item["part"] = stage.Part
	}
	// How demanding the stage was judged to be, which chose its agent from the person's crew.
	if stage.Tier != "" {
		item["tier"] = stage.Tier
	}
	// A stage that starts on its backup because its first choice's plan is
	// running low says so, with what it would otherwise have run on.
	if stage.Backup != nil {
		item["backup_agent"] = stage.Backup.Tool
	}
	// The skills the stage's agent is given, by id, name and revision. Never
	// their instructions: load_skill is how those are read.
	skills := []map[string]any{}
	for _, sk := range stage.SkillGuidance {
		skills = append(skills, map[string]any{"id": sk.ID, "name": sk.Name, "revision": sk.Revision})
	}
	item["skills"] = skills
	return item
}

// factoryLimits is the review budget and hours a start that names none takes:
// the ones the person last started an outcome with in New Factory outcome,
// else reet's 12 reviews and 24 hours. A caller cannot name others. from says
// which, in words.
func (s *server) factoryLimits(uid int64) (maxReviews, hours int, from string) {
	if r, h, err := s.st.FactoryLimitsFor(uid); err == nil && r >= 1 && r <= 48 && h >= 1 && h <= 168 {
		return r, h, "your last New Factory outcome"
	}
	return 12, 24, "reet's default"
}

// mcpStartInput is everything a start settles before it saves anything: the
// pipelines of its work order or arguments, the crew a connection the person
// allowed to choose one has applied, the pathway, each stage's skills and the
// checks on the project's machine. The dry run asks it too, so what a check
// says a start would refuse is what a start refuses. It writes nothing.
func (s *server) mcpStartInput(uid int64, access mcpAccess, args map[string]any) (in gaffer.OutcomeInput, pathway string, crewIgnored, choseCrew bool, err error) {
	str := func(key string) string { v, _ := args[key].(string); return v }
	objective, pathwayName, pipelines, crew, err := s.mcpPipelinesFor(uid, "reet_start_outcome", args, "")
	if err != nil {
		return in, "", false, false, err
	}
	crewIgnored = len(crew) > 0
	// The browser offers only the agents the project's machine can run as a
	// chat. A client names one blind, so it is checked here: an outcome whose
	// every pipeline would fail at launch is refused before it is saved.
	// A machine that has not said what it can run is not taken to be able:
	// the check refuses what it cannot confirm.
	eachInVM, ifRoom := false, false
	if project, perr := s.st.FolderProjectFor(uid, str("project_id")); perr == nil {
		caps, cerr := s.st.RemoteCapabilitiesFor(uid, project.Host)
		if cerr != nil || !caps.Capabilities.ACP {
			return in, "", false, false, errors.New("This project’s machine has not reported that it can run agent chats: it is offline, has never connected, or is too old. Nothing was started.")
		}
		if project.Isolation != store.IsolationVM && chatAgentMissing(caps.Capabilities, str("agent")) {
			return in, "", false, false, errors.New("That agent cannot run a Gaffer chat on this project's machine right now: it is not installed there, is out of date, or its chat is switched off for this account. Nothing was started.")
		}
		// Each pipeline in a reet microVM: by default where the machine can and the plan fits, and always
		// when asked. vmChoiceFor words every refusal first; vmRoom then judges the room.
		machine := firstOf(s.machineHost(uid, project.Host), project.Host)
		choice := vmChoiceFor(machine, &caps.Capabilities, firstOf(project.Origin, project.Remote), false, true, false, project.Name)
		rule := machine + " runs agents only in reet microVMs"
		room := rule + " and has room for "
		if project.Isolation == store.IsolationVM {
			choice.Only, rule = true, project.Name+" only lets agents work in a microVM"
			room = rule + ", and " + machine + " has room for "
		}
		asked, given := args["each_in_vm"].(bool)
		switch {
		case given && !asked && choice.Only:
			return in, "", false, false, errors.New(rule + ", so these pipelines cannot run on the machine itself. Leave each_in_vm out or pass true. Nothing was started.")
		case given && !asked:
			// Explicit false: the pipelines stay on the machine.
		case !choice.Offer && (given || choice.Only):
			why := choice.Why
			if choice.Only && !given {
				why = rule + ". " + why
			}
			return in, "", false, false, errors.New(why + " Nothing was started.")
		case !choice.Offer:
		case choice.Only && !given:
			// Nothing else may run here, so a plan that does not fit is refused, not run on the machine.
			if free, known := (pipelineVMs{s}).Free(uid, project.Host); known && free < len(pipelines) {
				return in, "", false, false, errors.New(room + strconv.Itoa(free) + ", and this plan has " + strconv.Itoa(len(pipelines)) + " pipelines. Remove some pipelines, or free a place on Machines. Nothing was started.")
			}
			eachInVM = true
		case given:
			eachInVM = true
		default:
			ifRoom = true
		}
	}
	// A connection the person allowed to choose the crew has it applied, once
	// every agent, model and effort in it is one the machine can take.
	if crewIgnored && access.Connection.ChooseCrew {
		if err := s.mcpApplyCrew(uid, str("project_id"), crew, pipelines); err != nil {
			return in, "", false, false, err
		}
		crewIgnored, choseCrew = false, true
	}
	// The usual limits apply. Full control does not grant folder trust or automatic merging.
	// When a backup takes over is the client's to say, within the person's bounds; who decides is not.
	balanceBelow := 0
	if n, ok := args["balance_below"].(float64); ok {
		balanceBelow = int(n)
		if float64(balanceBelow) != n || balanceBelow < gaffer.MinBalanceBelow || balanceBelow > gaffer.MaxBalanceBelow {
			return in, "", false, false, errors.New("balance_below is a whole number from 5 to 90.")
		}
	}
	pathway, err = s.mcpUsePathway(uid, pathwayName, pipelines)
	if err != nil {
		return in, "", false, false, err
	}
	s.resolveStageSkills(uid, objective, pipelines, s.outcomeWhere(uid, str("project_id"), str("agent")))
	controller := int64(0)
	if args["control"] == true {
		if c := access.Connection; c.ID == 0 || c.Scope != "write" || !c.ControlFactory {
			return in, "", false, false, errors.New("This connection may not control Factory outcomes. The account's owner can turn on May control Factory outcomes under Account → MCP access, Factory access. Nothing was started.")
		}
		controller = access.Connection.ID
	}
	in = gaffer.OutcomeInput{ControllerID: controller, Objective: objective, ProjectID: str("project_id"), Tool: str("agent"), Model: str("model"), Effort: str("effort"), Sessions: pipelines, EachInVM: eachInVM, VMIfRoom: ifRoom, BalanceBelow: balanceBelow, Confirmed: true, AutoReport: args["reports_by_itself"] == true}
	if args["yolo"] == true && !access.Connection.FullControl() {
		return in, "", false, false, errors.New("Factory YOLO requires Full control on a Read & manage connection.")
	}
	if access.Connection.FullControl() && (args["yolo"] == nil || args["yolo"] == true) {
		if !access.canWrite() {
			return in, "", false, false, errors.New("Factory YOLO requires a writer.")
		}
		if err := s.yoloRefusal(); err != nil {
			return in, "", false, false, err
		}
		in.Yolo = true
	}
	in.MaxReviews, in.Hours, _ = s.factoryLimits(uid)
	return in, pathway, crewIgnored, choseCrew, nil
}

const workOrderCrewNote = "The crew suggestion applies only when a person pastes the work order. Over MCP the saved crew decides."

// workOrderCrewAllowNote is said where the person's permission would change that.
const workOrderCrewAllowNote = "The account's owner can turn on May choose the crew for Factory work under Account → MCP access, Factory access."

// crewSwitchable is whether this caller has the switch the owner could turn
// on: a stored connection with management scope. Gaffer's own tools and
// Browser WebMCP have none, so they are never told to ask for it.
func crewSwitchable(access mcpAccess) bool {
	return access.Connection.ID != 0 && access.Connection.Scope == "write"
}

const workOrderCrewAppliedNote = "The work order's crew was applied to the stages of the tiers it names, for this outcome only. The saved crew is not changed."

// mcpApplyCrew checks a work order's crew against what the project's machine
// can run and gives it to the pipelines' stages. Any item the machine cannot
// take refuses the whole start: nothing is dropped and nothing falls back.
func (s *server) mcpApplyCrew(uid int64, projectID string, crew map[string]gaffer.WorkOrderMember, pipelines []gaffer.OutcomeSession) error {
	options, _, _, err := s.crewOptions(uid, projectID)
	if err != nil {
		return err
	}
	if problems := crewProblems(crew, options); len(problems) > 0 {
		return errors.New("The work order's crew cannot be applied: " + strings.Join(problems, " ") + " reet_list_crew_options lists what this machine can run. Nothing was started.")
	}
	saved, err := s.st.GafferCrewFor(uid)
	if err != nil {
		return err
	}
	applyWorkOrderCrew(pipelines, crew, saved)
	return nil
}

// mcpPipelinesFor is what a start or an add is asked to run: the pipelines,
// objective and pathway of its own arguments, or of its work order. A work
// order and those arguments are not both taken, and nothing in it chooses
// YOLO or a merge. Its crew is handed back, for a start to apply only for a
// connection allowed to choose one. The rest is the same either way.
func (s *server) mcpPipelinesFor(uid int64, tool string, args map[string]any, outcomeID string) (objective, pathway string, pipelines []gaffer.OutcomeSession, crew map[string]gaffer.WorkOrderMember, err error) {
	str := func(key string) string { v, _ := args[key].(string); return v }
	text, given := args["work_order"].(string)
	if !given {
		pipelines, err = mcpPipelines(args["pipelines"], str("pathway") != "")
		return str("objective"), str("pathway"), pipelines, nil, err
	}
	if args["pipelines"] != nil || str("objective") != "" || str("pathway") != "" {
		return "", "", nil, nil, errors.New("Give a work order or these arguments, not both. Nothing was started.")
	}
	order, problems := gaffer.ParseWorkOrder(text)
	steers := slices.ContainsFunc(problems, func(p gaffer.WorkOrderProblem) bool { return p.Text == gaffer.WorkOrderSteerNeedsContinues })
	if steers || len(order.Tells)+len(order.SendBacks) > 0 {
		return "", "", nil, nil, errors.New(mcpSteerRefusal + " Nothing was started.")
	}
	if len(problems) > 0 {
		return "", "", nil, nil, errors.New("The work order has problems: " + mcpProblemLines(problems) + " Nothing was started.")
	}
	adding := tool == "reet_add_pipelines"
	switch {
	case order.Continues != "" && !adding:
		return "", "", nil, nil, errors.New("A work order that continues an outcome is given to reet_add_pipelines, not reet_start_outcome. Nothing was started.")
	case order.Continues != "" && order.Continues != outcomeID:
		return "", "", nil, nil, errors.New("The work order continues another outcome than outcome_id. Nothing was started.")
	}
	if order.Project != "" {
		project := args["project_id"]
		if adding {
			o, oerr := s.gafferProviders.Outcome(uid, outcomeID)
			if oerr != nil {
				return "", "", nil, nil, oerr
			}
			project = o.ProjectID
		}
		id, _ := project.(string)
		if row, perr := s.st.FolderProjectFor(uid, id); perr != nil || !strings.EqualFold(row.Name, order.Project) {
			return "", "", nil, nil, errors.New("The work order is for the project “" + order.Project + "”, which is not the project given. Nothing was started.")
		}
	}
	return order.Objective, order.Pathway, order.Sessions, order.Crew, nil
}

const mcpSteerRefusal = "## Tell: and ## Send back: sections apply only when the work order is pasted in reet. Over MCP, use reet_tell_pipeline_agent and reet_send_pipeline_back, and remove those sections from the work order."

func mcpProblemLines(problems []gaffer.WorkOrderProblem) string {
	var out []string
	for _, p := range problems {
		if p.Line > 0 {
			out = append(out, "line "+strconv.Itoa(p.Line)+": "+p.Text)
		} else {
			out = append(out, p.Text)
		}
	}
	return strings.Join(out, " ")
}

// mcpCheckWorkOrder says what a work order would start: its pipelines as the
// outcome would name their stages and tiers. With a project, it also checks
// the crew against that project's machine and says whether this connection
// may apply it. It starts nothing.
func (s *server) mcpCheckWorkOrder(uid int64, access mcpAccess, args map[string]any) (map[string]any, error) {
	text, _ := args["work_order"].(string)
	projectID, _ := args["project_id"].(string)
	agent, _ := args["agent"].(string)
	order, problems := gaffer.ParseWorkOrder(text)
	out := map[string]any{"ok": false, "problems": []gaffer.WorkOrderProblem{}, "plan": []map[string]any{}}
	if len(problems) > 0 {
		out["problems"] = problems
		return out, nil
	}
	var notes []string
	if order.Project != "" {
		id, note, err := s.workOrderProject(uid, order.Project)
		if err != nil {
			return nil, err
		}
		out["project_id"] = id
		if note != "" {
			notes = append(notes, note)
		}
	}
	var onPathway []string
	if order.Pathway != "" {
		p, problem, err := s.workOrderPathway(uid, order.Pathway)
		if err != nil {
			return nil, err
		}
		out["pathway_id"] = p.ID
		if problem != "" {
			problems = append(problems, gaffer.WorkOrderProblem{Text: problem})
		}
		for _, st := range p.Stages {
			onPathway = append(onPathway, store.GafferOutcomeStage{Kind: st.Kind, Name: st.Name}.Label())
		}
	}
	if order.Continues != "" {
		o, running, err := s.workOrderRunning(uid, order.Continues)
		if err != nil {
			return nil, err
		}
		if !running {
			problems = append(problems, gaffer.WorkOrderProblem{Text: workOrderNotRunning})
		} else {
			problems = append(problems, gaffer.WorkOrderAfterProblems(o, order)...)
		}
	}
	if len(problems) > 0 {
		out["problems"] = problems
		return out, nil
	}
	plan := []map[string]any{}
	for _, piece := range order.Sessions {
		stages := []map[string]any{}
		for _, st := range piece.Stages {
			row := map[string]any{"kind": st.Kind, "name": store.GafferOutcomeStage{Kind: st.Kind}.Label()}
			if st.Part != "" {
				row["part"] = st.Part
			}
			if st.Tier != "" {
				row["tier"] = st.Tier
			}
			stages = append(stages, row)
		}
		for _, label := range onPathway {
			stages = append(stages, map[string]any{"name": label})
		}
		row := map[string]any{"title": piece.Title, "stages": stages, "criteria": len(piece.Criteria)}
		if piece.After != "" {
			row["after"] = piece.After
		}
		plan = append(plan, row)
	}
	switch {
	case len(order.Crew) > 0 && access.Connection.ChooseCrew:
		notes = append(notes, "This connection may choose the crew: reet_start_outcome applies it to the stages of the tiers it names, for that outcome only, once every agent, model and effort in it is one the project's machine can take.")
	case len(order.Crew) > 0 && crewSwitchable(access):
		notes = append(notes, workOrderCrewNote, workOrderCrewAllowNote)
	case len(order.Crew) > 0:
		notes = append(notes, workOrderCrewNote)
	}
	if projectID != "" {
		options, _, _, err := s.crewOptions(uid, projectID)
		if err != nil {
			return nil, err
		}
		out["crew"] = map[string]any{"allowed": access.Connection.ChooseCrew, "problems": crewProblems(order.Crew, options)}
		notes = append(notes, crewNotes(order.Crew, options, gaffer.WorkOrderCrewLine(text))...)
	}
	if slices.ContainsFunc(order.Sessions, func(p gaffer.OutcomeSession) bool { return len(p.Criteria) > 0 }) {
		notes = append(notes, mcpDeliveryNote)
	}
	// Understood, and not applied over MCP: the person confirms each in reet.
	steering := []map[string]any{}
	for _, t := range order.Tells {
		steering = append(steering, map[string]any{"kind": "tell", "pipeline": t.Pipeline, "line": t.Line})
	}
	for _, b := range order.SendBacks {
		steering = append(steering, map[string]any{"kind": "sendBack", "pipeline": b.Pipeline, "stage": b.Stage, "line": b.Line})
	}
	if len(steering) > 0 {
		// A valid order that no MCP start or add can take: say so as a start would, with or without an agent and project.
		out["steering"] = steering
		out["would_start"], out["start_refusal"] = false, mcpSteerRefusal+" Nothing was started."
		notes = append(notes, mcpSteerRefusal)
	}
	if len(notes) > 0 {
		out["note"] = strings.Join(notes, " ")
	}
	// With an agent and a project, the check does what a start does short of
	// saving, so each stage says who would run it and a refusal is the start's
	// own. A work order that continues an outcome is for reet_add_pipelines.
	if agent != "" && projectID != "" && order.Continues == "" && len(steering) == 0 {
		err := s.mcpStartGate(access)
		var in gaffer.OutcomeInput
		if err == nil {
			in, _, _, _, err = s.mcpStartInput(uid, access, args)
		}
		var planned store.GafferOutcome
		if err == nil {
			planned, err = s.gafferProviders.DryRunOutcome(uid, in)
		}
		out["would_start"] = err == nil
		if err != nil {
			out["start_refusal"] = err.Error()
		}
		for i := 0; err == nil && i < len(plan) && i < len(planned.Sessions); i++ {
			stages := []map[string]any{}
			for _, st := range planned.Sessions[i].Stages {
				stages = append(stages, withCrewAsked(mcpStageWho(st), st, order.Crew, access.Connection.ChooseCrew))
			}
			plan[i]["stages"] = stages
		}
		if err == nil {
			_, _, from := s.factoryLimits(uid)
			out["limits"] = map[string]any{"max_reviews": planned.MaxReviews, "hours": planned.Hours, "from": from}
			out["environment"] = map[string]any{"project": planned.ProjectName, "folder": planned.Dir, "in_vm": planned.EachInVM, "approvals": map[bool]string{true: "yolo", false: "ask"}[planned.Yolo], "folder_trust": planned.Trust}
		}
	}
	out["ok"], out["plan"] = true, plan
	return out, nil
}

// mcpUsePathway gives the pipelines the stages of the enabled pathway a client
// named by its id or its name in any case, and returns its id. No name, no
// pathway: the pipelines are left as they are.
func (s *server) mcpUsePathway(uid int64, named string, pipelines []gaffer.OutcomeSession) (string, error) {
	if named == "" {
		return "", nil
	}
	rows, err := s.gafferProviders.Pathways(uid)
	if err != nil {
		return "", err
	}
	// An id is matched before any name, so a pathway named with another's id
	// is not taken for it.
	id, on := "", []string{}
	for _, p := range rows {
		if p.Enabled && p.ID == named {
			id = p.ID
		}
	}
	for _, p := range rows {
		if !p.Enabled {
			continue
		}
		if id == "" && strings.EqualFold(p.Name, named) {
			id = p.ID
		}
		on = append(on, p.Name)
	}
	if id == "" && len(on) == 0 {
		return "", errors.New("No pathway called “" + named + "” is switched on, and no other is either. Nothing was started.")
	}
	if id == "" {
		return "", errors.New("No pathway called “" + named + "” is switched on. The ones that are: " + strings.Join(on, ", ") + ". Nothing was started.")
	}
	if err := s.usePathway(uid, id, pipelines); err != nil {
		var refused *gaffer.Invalid
		if errors.As(err, &refused) {
			return "", errors.New(err.Error() + " Nothing was started.")
		}
		return "", err
	}
	return id, nil
}

// mcpStageNamed refuses a stage the pipeline does not have, naming those it
// has. A pipeline that is not there is left for the control to refuse.
func mcpStageNamed(o store.GafferOutcome, key, stage string) error {
	for _, piece := range o.Sessions {
		if piece.Key != key || stage == "" {
			continue
		}
		labels := []string{}
		for _, st := range piece.Stages {
			if st.Label() == stage {
				return nil
			}
			if !slices.Contains(labels, st.Label()) {
				labels = append(labels, st.Label())
			}
		}
		return errors.New("That pipeline has no “" + stage + "” stage. Its stages are: " + strings.Join(labels, ", ") + ". Nothing was changed.")
	}
	return nil
}
