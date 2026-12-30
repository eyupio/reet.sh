package api

import (
	"errors"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// startAsk is what one route asks a machine to start: the create as the
// caller gave it, and whether the server fills in what it names nothing for.
type startAsk struct {
	uid       int64
	agentID   string
	requestID string
	create    terminalproto.Create
	// starred fills a blank model and effort from the agent's starred
	// default, as a Factory stage gets it. Only for a route whose caller
	// cannot see or pick the default itself: Start an agent shows the star and
	// sends what the person left on screen, which may be the agent's own.
	starred bool
}

// startApplied is one value the server chose for a start, and why.
type startApplied struct {
	Field string `json:"field"`
	Value string `json:"value"`
	From  string `json:"from"`
}

// startBlock is why a start cannot go ahead. Err is the store's own error
// when there is one, for a route that answers it in its own words.
type startBlock struct {
	Code    string
	Field   string
	Message string
	Err     error
}

// startPlan is what a session start resolves to before any machine is woken
// or asked: the create to send, what the server filled in, and what stops it.
// Every route that starts one session resolves it here, in this order: the
// machine, the project, the person's defaults, then the worktree. A retry
// with the same request id resolves to the same create.
type startPlan struct {
	Create   terminalproto.Create
	Applied  []startApplied
	Blocking *startBlock
}

func (s *server) resolveSessionStart(in startAsk) startPlan {
	plan := startPlan{Create: in.create}
	c := &plan.Create
	if gone := s.goneVM(in.uid, in.agentID); gone != "" {
		plan.Blocking = &startBlock{Code: "vm_destroyed", Field: "agentId", Message: gone}
		return plan
	}
	// A resend of a create already recorded (its reply was lost) skips this:
	// the store compares its project with the recorded one and answers the
	// session that started, even if the project was removed since.
	if c.ProjectID != "" && !s.terminalCreateRecorded(in.uid, in.agentID, in.requestID) {
		if err := s.st.TerminalProjectCheckFor(in.uid, in.agentID, c.ProjectID, c.Dir); err != nil {
			plan.Blocking = &startBlock{Field: "projectId", Err: err}
			return plan
		}
	}
	if in.starred && c.Tool != "" && s.gafferProviders != nil && (c.Model == "" || c.Effort == "") {
		model, effort, err := s.gafferProviders.SessionDefaults(in.uid, in.agentID, c.Tool, c.Model, c.Effort)
		// A repeat of a start already recorded takes the defaults it was recorded with, not today's: the store answers a
		// repeat with different values as a conflict, and the session that started is the one to answer.
		if op, oerr := s.st.TerminalOperationFor(in.uid, in.agentID, "create", in.requestID); oerr == nil && op.Create != nil {
			model, effort, err = c.Model, c.Effort, nil
			if model == "" {
				model = op.Create.Model
			}
			if effort == "" {
				effort = op.Create.Effort
			}
		}
		if err == nil {
			for _, v := range [][3]string{{"model", c.Model, model}, {"effort", c.Effort, effort}} {
				if v[1] == "" && v[2] != "" {
					plan.Applied = append(plan.Applied, startApplied{Field: v[0], Value: v[2], From: "your starred default"})
				}
			}
			c.Model, c.Effort = model, effort
		}
	}
	s.isolateWorktree(in.uid, in.agentID, in.requestID, c)
	var held *terminalbroker.IsolationRequiredError
	if errors.As(s.isolationRefusal(in.uid, in.agentID, in.requestID, *c), &held) {
		plan.Blocking = &startBlock{Code: isolationCode(held), Field: "worktree", Message: held.Sentence}
	}
	return plan
}

// chatAgentMissing reports whether a machine's report says it cannot run
// tool's reviewed chat: not installed, out of date, or switched off for the
// account. A tool that is not a reviewed chat is not judged here.
func chatAgentMissing(caps terminalproto.Capabilities, tool string) bool {
	_, ok := caps.ChatAgent(tool)
	return !ok && terminalproto.ReviewedChatTool(tool)
}

// outcomeAgentMissing is the first agent an outcome names that its project's
// machine says it cannot run as a chat: the outcome's own, then any a stage
// or a stage override names. Only what the machine said is judged. A machine
// that never reported its chats is left to the first launch, as is an outcome
// whose pipelines each work in a microVM of their own, which starts from its
// own image rather than this machine.
func (s *server) outcomeAgentMissing(uid int64, in gaffer.OutcomeInput) string {
	if in.EachInVM {
		return ""
	}
	project, err := s.st.FolderProjectFor(uid, in.ProjectID)
	if err != nil || project.Isolation == store.IsolationVM { // such a project's pipelines always work in microVMs
		return ""
	}
	caps, err := s.st.RemoteCapabilitiesFor(uid, project.Host)
	if err != nil || !caps.Capabilities.ACP {
		return ""
	}
	tools := []string{in.Tool}
	for _, piece := range in.Sessions {
		for _, stage := range piece.Stages {
			tools = append(tools, stage.Tool)
		}
		for _, override := range piece.StageOverrides {
			tools = append(tools, override.Tool)
		}
	}
	for _, tool := range tools {
		if tool != "" && chatAgentMissing(caps.Capabilities, tool) {
			return tool
		}
	}
	return ""
}
