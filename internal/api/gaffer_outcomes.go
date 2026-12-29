package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// A controller-owned outcome: the person approves a plan in their browser
// and the controller starts and follows its sessions. The routes need the
// same browser account as Gaffer settings, and the terminal feature, since
// approving a plan starts agents on a machine.
func (s *server) registerGafferOutcomeRoutes(mux *http.ServeMux) {
	access := func(h http.HandlerFunc) http.HandlerFunc {
		return s.featureAccess(accessWords{
			accounts: "Gaffer outcomes need a browser account.", signedOut: "Sign in to give Gaffer an outcome.", readOnly: "This account is read-only, so it cannot give Gaffer an outcome.",
		}, h)
	}
	mux.HandleFunc("GET /api/v2/gaffer/outcomes", access(s.gafferOutcomes))
	mux.HandleFunc("POST /api/v2/gaffer/outcomes", access(s.gafferOutcomeCreate))
	mux.HandleFunc("GET /api/v2/gaffer/issues/{number}", access(s.gafferIssue))
	mux.HandleFunc("POST /api/v2/gaffer/issues/{number}/hide", access(s.gafferIssueHide))
	mux.HandleFunc("POST /api/v2/gaffer/outcomes/check", access(s.gafferOutcomeCheck))
	mux.HandleFunc("GET /api/v2/gaffer/outcomes/{id}", access(s.gafferOutcome))
	mux.HandleFunc("POST /api/v2/gaffer/work-orders/check", access(s.gafferWorkOrderCheck))
	mux.HandleFunc("PUT /api/v2/gaffer/queue", access(s.gafferQueuePause))
	mux.HandleFunc("GET /api/v2/gaffer/crew-options", access(s.gafferCrewOptions))
	mux.HandleFunc("GET /api/v2/gaffer/outcomes/{id}/work-report", access(s.gafferWorkReport))
	mux.HandleFunc("GET /api/v2/gaffer/outcomes/{id}/history", access(s.gafferOutcomeHistory))
	mux.HandleFunc("GET /api/v2/gaffer/outcomes/{id}/deliveries", access(s.gafferOutcomeDeliveries))
	mux.HandleFunc("POST /api/v2/gaffer/outcomes/{id}/stop", access(s.gafferOutcomeStop))
	mux.HandleFunc("POST /api/v2/gaffer/outcomes/{id}/stop-following", access(s.gafferOutcomeStopFollowing))
	mux.HandleFunc("POST /api/v2/gaffer/outcomes/{id}/archive", access(s.gafferOutcomeArchive(true)))
	mux.HandleFunc("POST /api/v2/gaffer/outcomes/{id}/restore", access(s.gafferOutcomeArchive(false)))
	mux.HandleFunc("POST /api/v2/gaffer/outcomes/{id}/sessions/{key}/archive", access(s.gafferPipelineArchive(true)))
	mux.HandleFunc("POST /api/v2/gaffer/outcomes/{id}/sessions/{key}/restore", access(s.gafferPipelineArchive(false)))
	mux.HandleFunc("DELETE /api/v2/gaffer/outcomes/{id}/sessions/{key}", access(s.gafferPipelineDelete))
	mux.HandleFunc("POST /api/v2/gaffer/outcomes/{id}/automation", access(s.gafferOutcomeAutomation))
	mux.HandleFunc("POST /api/v2/gaffer/outcomes/{id}/yolo", access(s.gafferOutcomeYolo))
	mux.HandleFunc("POST /api/v2/gaffer/outcomes/{id}/approval", access(s.gafferOutcomeApproval))
	mux.HandleFunc("POST /api/v2/gaffer/outcomes/{id}/sessions/{key}/stages/{at}/mode", access(s.gafferStageMode))
	mux.HandleFunc("DELETE /api/v2/gaffer/outcomes/{id}", access(s.gafferOutcomeDelete))
	mux.HandleFunc("POST /api/v2/gaffer/outcomes/{id}/sessions/{key}/merge", access(s.gafferOutcomeMerge))
	mux.HandleFunc("POST /api/v2/gaffer/outcomes/{id}/sessions/{key}/retry", access(s.gafferOutcomeRetry))
	mux.HandleFunc("POST /api/v2/gaffer/outcomes/{id}/sessions/{key}/check", access(s.gafferOutcomeCheckLaunch))
	mux.HandleFunc("POST /api/v2/gaffer/outcomes/{id}/sessions/{key}/queue", access(s.gafferOutcomeQueue))
	mux.HandleFunc("POST /api/v2/gaffer/outcomes/{id}/sessions/{key}/advance", access(s.gafferOutcomeAdvance))
	mux.HandleFunc("POST /api/v2/gaffer/outcomes/{id}/sessions/{key}/automerge", access(s.gafferOutcomeAutoMerge))
	mux.HandleFunc("POST /api/v2/gaffer/outcomes/{id}/sessions/{key}/back", access(s.gafferOutcomeBack))
	mux.HandleFunc("POST /api/v2/gaffer/outcomes/{id}/sessions/{key}/tell", access(s.gafferOutcomeTell))
	mux.HandleFunc("POST /api/v2/gaffer/outcomes/{id}/sessions/{key}/stages/{index}", access(s.gafferOutcomeSetStage))
	mux.HandleFunc("POST /api/v2/gaffer/outcomes/{id}/sessions/{key}/stages", access(s.gafferOutcomeAddStage))
	mux.HandleFunc("DELETE /api/v2/gaffer/outcomes/{id}/sessions/{key}/stages/{index}", access(s.gafferOutcomeRemoveStage))
	mux.HandleFunc("POST /api/v2/gaffer/outcomes/{id}/sessions", access(s.gafferOutcomeAdd))
	mux.HandleFunc("POST /api/v2/gaffer/outcomes/{id}/review", access(s.gafferOutcomeReview))
	mux.HandleFunc("GET /api/v2/gaffer/outcomes/{id}/sessions/{key}/delivery", access(s.gafferDelivery))
	mux.HandleFunc("PUT /api/v2/gaffer/outcomes/{id}/sessions/{key}/delivery/criteria", access(s.gafferDeliveryCriteria))
	mux.HandleFunc("POST /api/v2/gaffer/outcomes/{id}/sessions/{key}/delivery/evidence", access(s.gafferDeliveryEvidence))
	mux.HandleFunc("POST /api/v2/gaffer/outcomes/{id}/sessions/{key}/delivery/decision", access(s.gafferDeliveryDecision))
}

func gafferOutcomeError(w http.ResponseWriter, err error) {
	var moved *gaffer.SteeringRefused
	switch {
	case errors.As(err, &moved):
		writeErr(w, 409, moved.Message)
	case errors.Is(err, store.ErrGafferOutcomeLimit), errors.Is(err, store.ErrGafferQueueFull), errors.Is(err, store.ErrGafferIssueStarted), errors.Is(err, store.ErrGafferOutcomeBusy), errors.Is(err, store.ErrGafferOutcomeActive):
		writeErr(w, 409, err.Error())
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, 404, "That outcome is not available.")
	default:
		gafferError(w, err)
	}
}

func (s *server) gafferOutcomes(w http.ResponseWriter, r *http.Request) {
	rows, err := s.gafferProviders.Outcomes(s.uid(r))
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	paused, err := s.gafferProviders.QueuePaused(s.uid(r))
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	issues, err := s.issuesFor(s.uid(r))
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	out := map[string]any{"outcomes": rows, "queuePaused": paused}
	if issues != nil {
		out["issues"] = issues
	}
	// Left out when it cannot be read: unread is not off.
	if setting, err := s.yoloSetting(); err == nil {
		out["yoloAllowed"] = setting.Allowed
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, out)
}

// gafferQueuePause pauses the account's Factory queue, or resumes it.
func (s *server) gafferQueuePause(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Paused *bool `json:"paused"`
	}
	if !decodeStrictJSON(w, r, 256, &in, "That choice is invalid.") {
		return
	}
	if in.Paused == nil {
		writeErr(w, 400, "Say whether the queue is paused.")
		return
	}
	if err := s.gafferProviders.PauseQueue(s.uid(r), *in.Paused); err != nil {
		gafferOutcomeError(w, err)
		return
	}
	s.eventRequest(r, "gaffer-queue-paused", "", map[string]any{"paused": *in.Paused})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"queuePaused": *in.Paused})
}

func (s *server) gafferOutcome(w http.ResponseWriter, r *http.Request) {
	o, err := s.gafferProviders.Outcome(s.uid(r), r.PathValue("id"))
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, o)
}

// gafferOutcomeHistory is the activity recorded for one outcome: what the
// person, Gaffer and the controller did to its pipelines, newest first. It
// reads the activity log only.
func (s *server) gafferOutcomeHistory(w http.ResponseWriter, r *http.Request) {
	o, err := s.gafferProviders.Outcome(s.uid(r), r.PathValue("id"))
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	events, err := s.st.OutcomeEventsFor(s.uid(r), o.ID, o.CreatedAt-60_000, 200)
	if err != nil {
		writeErr(w, 500, "The history could not be read.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"events": events})
}

// gafferOutcomeDeliveries is what each finished pipeline of an outcome took:
// its time, its waits for the person, what was sent back and the reported cost.
func (s *server) gafferOutcomeDeliveries(w http.ResponseWriter, r *http.Request) {
	deliveries, err := s.gafferProviders.OutcomeDeliveries(s.uid(r), r.PathValue("id"))
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"deliveries": deliveries})
}

// outcomeRequest is the body of the create route and of the plan check.
type outcomeRequest struct {
	Manager *managerReview `json:"managerReview,omitempty"`
	gaffer.OutcomeInput
	Pathway string `json:"pathway"`
}

// outcomePlan runs the steps a start and the plan check share, up to saving:
// it decodes the body, applies the remote-session and YOLO gates, gives the
// pipelines their pathway's stages and settles each stage's skills. It has
// already answered when ok is false. With replay set, a request asked again is
// answered with the outcome it already made, before the pathway is read: the
// pathway may be off since, and the receipts written then may have been
// changed by the person.
func (s *server) outcomePlan(w http.ResponseWriter, r *http.Request, replay bool) (in outcomeRequest, ok bool) {
	if !decodeStrictJSON(w, r, 96<<10, &in, "That outcome is invalid or too large.") {
		return in, false
	}
	if !s.terminalEnabled() {
		writeErr(w, 403, "Remote sessions are disabled on this controller, so Gaffer cannot start any.")
		return in, false
	}
	if in.Yolo {
		// Refused here, before anything is saved, with the words a launch would
		// give. The broker checks again, with the machine, at every start.
		if setting, err := s.yoloSetting(); err != nil || !setting.Allowed {
			writeErrCode(w, http.StatusForbidden, "yolo_not_allowed", "", sentenceYoloNotAllowed, "")
			return in, false
		}
	}
	if replay && in.RequestID != "" {
		if existing, err := s.gafferProviders.Outcome(s.uid(r), in.RequestID); err == nil {
			w.Header().Set("Cache-Control", "no-store")
			writeJSON(w, 201, existing)
			return in, false
		}
	}
	// The dialog offers only the agents the machine can run; a client that names another is refused before anything
	// is saved, as an MCP start is, rather than at the first launch.
	if tool := s.outcomeAgentMissing(s.uid(r), in.OutcomeInput); tool != "" {
		writeErrCode(w, http.StatusUnprocessableEntity, "agent_unavailable", "tool", "This project’s machine cannot run a "+tool+" chat right now: it is not installed there, is out of date, or its chat is switched off for this account. Nothing was started.", "")
		return in, false
	}
	if err := s.usePathway(s.uid(r), in.Pathway, in.Sessions); err != nil {
		gafferDeliveryError(w, err)
		return in, false
	}
	if err := s.loadChosenStageSkills(s.uid(r), in.Sessions); err != nil {
		gafferDeliveryError(w, err)
		return in, false
	}
	s.resolveStageSkills(s.uid(r), in.Objective, in.Sessions, s.outcomeWhere(s.uid(r), in.ProjectID, in.Tool))
	if err := s.checkManagerReview(s.uid(r), &in, replay); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return in, false
	}
	return in, true
}

func (s *server) gafferOutcomeCreate(w http.ResponseWriter, r *http.Request) {
	in, ok := s.outcomePlan(w, r, true)
	if !ok {
		return
	}
	o, err := s.gafferProviders.CreateOutcome(s.uid(r), in.OutcomeInput)
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	// What a start over MCP, which cannot name limits, takes next (factoryLimits).
	_ = s.st.SetFactoryLimitsFor(s.uid(r), o.MaxReviews, o.Hours)
	s.recordAddedSkills(s.uid(r), o, len(in.Sessions))
	s.eventRequest(r, "gaffer-outcome-approved", "", map[string]any{"outcome": o.ID, "sessions": len(o.Sessions), "machine": o.AgentID, "projectId": o.ProjectID, "tool": o.Tool, "yolo": o.Yolo})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 201, o)
}

// gafferOutcomeCheck is the plan step asking what a start would do: the same
// steps as the create route, short of saving, answered with the skills each
// stage of each pipeline would carry. A refusal is the create route's own.
func (s *server) gafferOutcomeCheck(w http.ResponseWriter, r *http.Request) {
	in, ok := s.outcomePlan(w, r, false)
	if !ok {
		return
	}
	planned, err := s.gafferProviders.DryRunOutcome(s.uid(r), in.OutcomeInput)
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	type skillRow struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	// Agent, model, effort and backups are what the stage will start on, with
	// the defaults the person starred filled in: the plan as the start saves it.
	type stageRow struct {
		Stage   string     `json:"stage"`
		Part    string     `json:"part,omitempty"`
		Skills  []skillRow `json:"skills"`
		Agent   string     `json:"agent"`
		Model   string     `json:"model,omitempty"`
		Effort  string     `json:"effort,omitempty"`
		Backups []string   `json:"backups"`
	}
	type pipelineRow struct {
		Title  string     `json:"title"`
		Stages []stageRow `json:"stages"`
	}
	out := make([]pipelineRow, 0, len(planned.Sessions))
	for _, piece := range planned.Sessions {
		row := pipelineRow{Title: piece.Title, Stages: make([]stageRow, 0, len(piece.Stages))}
		for _, st := range piece.Stages {
			skills := make([]skillRow, 0, len(st.SkillGuidance))
			for _, sk := range st.SkillGuidance {
				skills = append(skills, skillRow{ID: sk.ID, Name: sk.Name})
			}
			backups := []string{}
			if st.Backup != nil {
				backups = append(backups, spareWord(*st.Backup))
			}
			for _, b := range st.More {
				backups = append(backups, spareWord(b))
			}
			row.Stages = append(row.Stages, stageRow{Stage: st.Label(), Part: st.Part, Skills: skills, Agent: st.Tool, Model: st.Model, Effort: st.Effort, Backups: backups})
		}
		out = append(out, row)
	}
	w.Header().Set("Cache-Control", "no-store")
	result := map[string]any{"pipelines": out, "limits": map[string]int{"maxReviews": planned.MaxReviews, "hours": planned.Hours},
		"environment": map[string]any{"project": planned.ProjectName, "folder": planned.Dir, "inVm": planned.EachInVM, "yolo": planned.Yolo, "trust": planned.Trust}}
	if in.Manager != nil {
		result["reviewRevision"] = in.Manager.Revision
	}
	writeJSON(w, 200, result)
}

// spareWord names a backup as the plan shows it: agent, then model and effort when it has them.
func spareWord(a store.GafferStageAgent) string {
	return strings.Join(slices.DeleteFunc([]string{a.Tool, a.Model, a.Effort}, func(s string) bool { return s == "" }), " · ")
}

// outcomeRevision reads the {"revision"} body that stop, stop following, archive
// and report share. It has already answered when it returns false.
func outcomeRevision(w http.ResponseWriter, r *http.Request, invalid, reload string) (int64, bool) {
	var in struct {
		Revision int64 `json:"revision"`
	}
	if !decodeStrictJSON(w, r, 1024, &in, invalid) {
		return 0, false
	}
	if in.Revision < 1 {
		writeErr(w, 400, reload)
		return 0, false
	}
	return in.Revision, true
}

func (s *server) gafferOutcomeStop(w http.ResponseWriter, r *http.Request) {
	revision, ok := outcomeRevision(w, r, "That outcome request is invalid.", "Reload this outcome before stopping it.")
	if !ok {
		return
	}
	o, err := s.gafferProviders.StopOutcome(s.uid(r), r.PathValue("id"), revision)
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	if o.State != "stopped" {
		// Nothing was being started, so nothing was stopped: say so rather than record a stop.
		writeErr(w, 409, "This outcome has no sessions left to start. Use Stop following to end the pipelines in hand.")
		return
	}
	s.eventRequest(r, "gaffer-outcome-stopped", "", map[string]any{"outcome": o.ID})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, o)
}

// gafferOutcomeStopFollowing is the person ending an outcome that is stuck or
// no longer wanted: no pipeline is followed any more, so it can be archived or
// deleted. Sessions that still exist keep running.
func (s *server) gafferOutcomeStopFollowing(w http.ResponseWriter, r *http.Request) {
	revision, ok := outcomeRevision(w, r, "That outcome request is invalid.", "Reload this outcome before stopping it.")
	if !ok {
		return
	}
	o, err := s.gafferProviders.StopFollowingOutcome(s.uid(r), r.PathValue("id"), revision)
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	s.eventRequest(r, "gaffer-outcome-following-stopped", "", map[string]any{"outcome": o.ID})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, o)
}

// gafferOutcomeAutomation is the person giving Gaffer an outcome's decisions,
// or taking them back. It never covers a merge or an agent's approval.
func (s *server) gafferOutcomeAutomation(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Revision int64 `json:"revision"`
		On       *bool `json:"on"`
	}
	if !decodeStrictJSON(w, r, 1024, &in, "That outcome request is invalid.") {
		return
	}
	if in.Revision < 1 || in.On == nil {
		writeErr(w, 400, "Reload this outcome before changing it.")
		return
	}
	o, err := s.gafferProviders.SetOutcomeAutomation(s.uid(r), r.PathValue("id"), in.Revision, *in.On)
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	s.eventRequest(r, "gaffer-outcome-decisions", "", map[string]any{"outcome": o.ID, "gaffer": o.Automation})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, o)
}

// gafferOutcomeYolo puts a started outcome on YOLO or takes it off. Turning
// it on is the person's own confirmed choice and needs the account's Allow
// YOLO setting, exactly as approving an outcome on YOLO does. The answer says
// which pipelines' sessions in hand could not be switched and still ask.
func (s *server) gafferOutcomeYolo(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Revision  int64 `json:"revision"`
		On        *bool `json:"on"`
		Confirmed bool  `json:"confirmed"`
		// Merge says the confirmation covered merging by itself too.
		Merge bool `json:"merge"`
	}
	if !decodeStrictJSON(w, r, 1024, &in, "That outcome request is invalid.") {
		return
	}
	if in.Revision < 1 || in.On == nil {
		writeErr(w, 400, "Reload this outcome before changing it.")
		return
	}
	if *in.On {
		if !in.Confirmed {
			writeErr(w, 400, "Confirm that this outcome's agents may act without asking you.")
			return
		}
		if setting, err := s.yoloSetting(); err != nil || !setting.Allowed {
			writeErrCode(w, http.StatusForbidden, "yolo_not_allowed", "", sentenceYoloNotAllowed, "")
			return
		}
	}
	o, left, err := s.gafferProviders.SetOutcomeYolo(r.Context(), s.uid(r), r.PathValue("id"), in.Revision, *in.On, in.Merge)
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	if left == nil {
		left = []string{}
	}
	s.eventRequest(r, "gaffer-outcome-yolo", "", map[string]any{"outcome": o.ID, "yolo": o.Yolo, "merge": *in.On && in.Merge, "sessionsNotSwitched": len(left)})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"outcome": o, "notSwitched": left})
}

// gafferOutcomeApproval answers the controlling agent's request for YOLO with
// one tap. Yes needs the account's Allow YOLO setting and leaves the agent in
// control of the outcome's decisions.
func (s *server) gafferOutcomeApproval(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Revision int64 `json:"revision"`
		Approve  *bool `json:"approve"`
	}
	if !decodeStrictJSON(w, r, 1024, &in, "That outcome request is invalid.") {
		return
	}
	if in.Revision < 1 || in.Approve == nil {
		writeErr(w, 400, "Reload this outcome before answering.")
		return
	}
	if *in.Approve {
		if setting, err := s.yoloSetting(); err != nil || !setting.Allowed {
			writeErrCode(w, http.StatusForbidden, "yolo_not_allowed", "", sentenceYoloNotAllowed, "")
			return
		}
	}
	o, left, err := s.gafferProviders.AnswerOutcomeApproval(r.Context(), s.uid(r), r.PathValue("id"), in.Revision, *in.Approve)
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	if left == nil {
		left = []string{}
	}
	s.eventRequest(r, "gaffer-approval-answered", "", map[string]any{"outcome": o.ID, "approved": *in.Approve, "sessionsNotSwitched": len(left)})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"outcome": o, "notSwitched": left})
}

// gafferStageMode gives one stage its own mode: "yolo", "ask", or "" to
// follow the outcome. Putting a stage on YOLO is the person's confirmed
// choice and needs the account's Allow YOLO setting, as the outcome's does.
func (s *server) gafferStageMode(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Revision  int64   `json:"revision"`
		Mode      *string `json:"mode"`
		Confirmed bool    `json:"confirmed"`
	}
	if !decodeStrictJSON(w, r, 1024, &in, "That stage request is invalid.") {
		return
	}
	at, err := strconv.Atoi(r.PathValue("at"))
	if in.Revision < 1 || in.Mode == nil || err != nil {
		writeErr(w, 400, "Reload this outcome before changing it.")
		return
	}
	if *in.Mode == "yolo" {
		if !in.Confirmed {
			writeErr(w, 400, "Confirm that this stage's agent may act without asking you.")
			return
		}
		if setting, err := s.yoloSetting(); err != nil || !setting.Allowed {
			writeErrCode(w, http.StatusForbidden, "yolo_not_allowed", "", sentenceYoloNotAllowed, "")
			return
		}
	}
	o, notSwitched, err := s.gafferProviders.SetStageMode(r.Context(), s.uid(r), r.PathValue("id"), in.Revision, r.PathValue("key"), at, *in.Mode)
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	s.eventRequest(r, "gaffer-stage-mode", "", map[string]any{"outcome": o.ID, "stage": at, "mode": *in.Mode, "sessionNotSwitched": notSwitched})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"outcome": o, "notSwitched": notSwitched})
}

// gafferOutcomeArchive puts a finished outcome away, or brings it back.
func (s *server) gafferOutcomeArchive(archive bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		revision, ok := outcomeRevision(w, r, "That outcome request is invalid.", "Reload this outcome before changing it.")
		if !ok {
			return
		}
		o, err := s.gafferProviders.ArchiveOutcome(s.uid(r), r.PathValue("id"), revision, archive)
		if err != nil {
			gafferOutcomeError(w, err)
			return
		}
		name := "gaffer-outcome-archived"
		if !archive {
			name = "gaffer-outcome-restored"
		}
		s.eventRequest(r, name, "", map[string]any{"outcome": o.ID})
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, 200, o)
	}
}

// gafferPipelineArchive puts one finished pipeline away, or brings it back.
func (s *server) gafferPipelineArchive(archive bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		revision, ok := outcomeRevision(w, r, "That pipeline request is invalid.", "Reload this outcome before changing it.")
		if !ok {
			return
		}
		o, err := s.gafferProviders.ArchivePipeline(s.uid(r), r.PathValue("id"), r.PathValue("key"), revision, archive)
		if err != nil {
			gafferOutcomeError(w, err)
			return
		}
		name := "gaffer-pipeline-archived"
		if !archive {
			name = "gaffer-pipeline-restored"
		}
		s.eventRequest(r, name, "", map[string]any{"outcome": o.ID, "pipeline": r.PathValue("key")})
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, 200, o)
	}
}

// gafferPipelineDelete removes one finished pipeline from its outcome. Its
// sessions and pull requests are left alone.
func (s *server) gafferPipelineDelete(w http.ResponseWriter, r *http.Request) {
	revision, _ := strconv.ParseInt(r.URL.Query().Get("revision"), 10, 64)
	if revision < 1 {
		writeErr(w, 400, "Reload this outcome before deleting the pipeline.")
		return
	}
	id, key := r.PathValue("id"), r.PathValue("key")
	if err := s.gafferProviders.DeletePipeline(s.uid(r), id, key, revision); err != nil {
		gafferOutcomeError(w, err)
		return
	}
	s.eventRequest(r, "gaffer-pipeline-deleted", "", map[string]any{"outcome": id, "pipeline": key})
	w.WriteHeader(http.StatusNoContent)
}

// gafferOutcomeDelete removes a finished outcome's record for good. Its
// sessions and pull requests are left alone.
func (s *server) gafferOutcomeDelete(w http.ResponseWriter, r *http.Request) {
	revision, _ := strconv.ParseInt(r.URL.Query().Get("revision"), 10, 64)
	if revision < 1 {
		writeErr(w, 400, "Reload this outcome before deleting it.")
		return
	}
	id := r.PathValue("id")
	if err := s.gafferProviders.DeleteOutcome(s.uid(r), id, revision); err != nil {
		gafferOutcomeError(w, err)
		return
	}
	s.eventRequest(r, "gaffer-outcome-deleted", "", map[string]any{"outcome": id})
	w.WriteHeader(http.StatusNoContent)
}

// gafferOutcomeMerge is the person approving the merge of a pipeline that is
// ready. Without it, or the auto-merge they chose for that pipeline, the merge
// stage never starts.
func (s *server) gafferOutcomeMerge(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Revision  int64  `json:"revision"`
		Confirmed bool   `json:"confirmed"`
		RequestID string `json:"requestId"`
	}
	if !decodeStrictJSON(w, r, 1024, &in, "That merge approval is invalid.") {
		return
	}
	if in.Revision < 1 || !in.Confirmed {
		writeErr(w, 400, "Reload this pipeline and confirm the merge.")
		return
	}
	// An approval starts the merge stage, as the other controls that start
	// work do: it is refused where remote sessions are off.
	if !s.terminalEnabled() {
		writeErr(w, 409, "Remote sessions are disabled on this controller, so the merge stage cannot be started.")
		return
	}
	o, err := s.gafferProviders.ApproveMerge(s.uid(r), r.PathValue("id"), r.PathValue("key"), in.Revision, in.RequestID)
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	s.eventRequest(r, "gaffer-pipeline-merge-approved", "", map[string]any{"outcome": o.ID, "pipeline": r.PathValue("key"), "session": r.PathValue("key")})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, o)
}

// gafferOutcomeAdvance is the person moving a pipeline on from the stage in
// hand. It is their decision, so it does not wait for Gaffer's review.
func (s *server) gafferOutcomeAdvance(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Confirmed bool `json:"confirmed"`
		// Stage is the stage the person was shown as in hand, and Part its
		// part when that stage is split.
		Stage string `json:"stage"`
		Part  string `json:"part"`
	}
	if !decodeStrictJSON(w, r, 1024, &in, "That request is invalid.") {
		return
	}
	if !in.Confirmed {
		writeErr(w, 400, "Confirm moving this pipeline on before it leaves its stage.")
		return
	}
	// Without the stage the person was shown, a pipeline that has moved on since would be moved again.
	if in.Stage == "" {
		writeErr(w, 400, "Reload this pipeline before moving it on.")
		return
	}
	if !s.terminalEnabled() {
		writeErr(w, 403, "Remote sessions are disabled on this controller, so Gaffer cannot start any.")
		return
	}
	o, err := s.gafferProviders.MovePipelinePartOn(s.uid(r), r.PathValue("id"), r.PathValue("key"), in.Stage, in.Part, "", 0)
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	s.eventRequest(r, "gaffer-pipeline-moved-on", "", map[string]any{"outcome": o.ID, "pipeline": r.PathValue("key")})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, o)
}

// gafferOutcomeBack is the person sending a pipeline back to an earlier stage.
func (s *server) gafferOutcomeBack(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Stage     string `json:"stage"`
		Reason    string `json:"reason"`
		Confirmed bool   `json:"confirmed"`
		// StageInHand and StageIndex, when given, are the stage the person was shown.
		StageInHand *string `json:"stageInHand"`
		StageIndex  *int    `json:"stageIndex"`
		// HeldMerge says the person was shown a merge that had not started: it is not sent back once it has.
		HeldMerge bool `json:"heldMerge"`
	}
	if !decodeStrictJSON(w, r, 8<<10, &in, "That request is invalid.") {
		return
	}
	if !in.Confirmed {
		writeErr(w, 400, "Confirm sending this pipeline back before its stage is done again.")
		return
	}
	if !s.terminalEnabled() {
		writeErr(w, 403, "Remote sessions are disabled on this controller, so Gaffer cannot start any.")
		return
	}
	seen := stageSeen(in.StageInHand, in.StageIndex)
	if in.HeldMerge {
		seen = &gaffer.StageSeen{Held: true}
	}
	o, err := s.gafferProviders.SendPipelineBackAsSeen(s.uid(r), r.PathValue("id"), r.PathValue("key"), in.Stage, in.Reason, seen)
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	s.eventRequest(r, "gaffer-pipeline-sent-back", "", map[string]any{"outcome": o.ID, "pipeline": r.PathValue("key"), "stage": in.Stage})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, o)
}

// stageSeen is the stage in hand a pasted work order showed the person, or
// nil when the request names none.
func stageSeen(name *string, index *int) *gaffer.StageSeen {
	if name == nil {
		return nil
	}
	seen := &gaffer.StageSeen{Name: *name, Index: -1}
	if index != nil {
		seen.Index = *index
	}
	return seen
}

// gafferOutcomeTell passes the person's instruction to the working agent of a
// pipeline's stage in hand. The text is theirs; nothing is added to it.
func (s *server) gafferOutcomeTell(w http.ResponseWriter, r *http.Request) {
	var in struct {
		RequestID string `json:"requestId"`
		Text      string `json:"text"`
		// StageInHand and StageIndex, when given, are the stage the person was shown.
		StageInHand *string `json:"stageInHand"`
		StageIndex  *int    `json:"stageIndex"`
	}
	if !decodeStrictJSON(w, r, 16<<10, &in, "That instruction is invalid or too large.") {
		return
	}
	m, err := s.gafferProviders.TellPipelineAgentAsSeen(r.Context(), s.uid(r), r.PathValue("id"), r.PathValue("key"), in.RequestID, in.Text, stageSeen(in.StageInHand, in.StageIndex))
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	s.eventRequest(r, "gaffer-pipeline-agent-told", "", map[string]any{"outcome": r.PathValue("id"), "pipeline": r.PathValue("key"), "message": m.ID, "state": m.State})
	m.Text = ""
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"message": m})
}

// stagePathIndex reads the stage index of a stage route. It has already
// answered when it returns false.
func stagePathIndex(w http.ResponseWriter, r *http.Request) (int, bool) {
	index, err := strconv.Atoi(r.PathValue("index"))
	if err != nil || index < 0 {
		writeErr(w, 400, "That stage is not part of this pipeline.")
		return 0, false
	}
	return index, true
}

// gafferOutcomeSetStage changes the agent, model and effort of one stage. A
// stage still to come takes it when it starts; the stage in hand takes it
// when it next starts.
func (s *server) gafferOutcomeSetStage(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Revision int64              `json:"revision"`
		Worker   gaffer.StageWorker `json:"worker"`
	}
	if !decodeStrictJSON(w, r, 8<<10, &in, "That stage change is invalid.") {
		return
	}
	if in.Revision < 1 {
		writeErr(w, 400, "Reload this pipeline before changing its stage.")
		return
	}
	index, ok := stagePathIndex(w, r)
	if !ok {
		return
	}
	o, err := s.gafferProviders.SetPipelineStage(s.uid(r), r.PathValue("id"), r.PathValue("key"), index, in.Worker, in.Revision)
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	s.eventRequest(r, "gaffer-stage-changed", "", map[string]any{"outcome": o.ID, "pipeline": r.PathValue("key"), "stage": index, "agent": in.Worker.Tool, "model": in.Worker.Model, "effort": in.Worker.Effort})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, o)
}

// gafferOutcomeAddStage adds a stage in pipeline order.
func (s *server) gafferOutcomeAddStage(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Revision int64              `json:"revision"`
		Kind     string             `json:"kind"`
		Worker   gaffer.StageWorker `json:"worker"`
	}
	if !decodeStrictJSON(w, r, 8<<10, &in, "That stage is invalid.") {
		return
	}
	if in.Revision < 1 {
		writeErr(w, 400, "Reload this pipeline before adding a stage.")
		return
	}
	o, err := s.gafferProviders.AddPipelineStage(s.uid(r), r.PathValue("id"), r.PathValue("key"), in.Kind, in.Worker, in.Revision)
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	s.eventRequest(r, "gaffer-stage-added", "", map[string]any{"outcome": o.ID, "pipeline": r.PathValue("key"), "stage": in.Kind, "agent": in.Worker.Tool, "model": in.Worker.Model, "effort": in.Worker.Effort})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, o)
}

// gafferOutcomeRemoveStage removes a stage that has not started.
func (s *server) gafferOutcomeRemoveStage(w http.ResponseWriter, r *http.Request) {
	revision, ok := outcomeRevision(w, r, "That stage change is invalid.", "Reload this pipeline before removing a stage.")
	if !ok {
		return
	}
	index, ok := stagePathIndex(w, r)
	if !ok {
		return
	}
	o, err := s.gafferProviders.RemovePipelineStage(s.uid(r), r.PathValue("id"), r.PathValue("key"), index, revision)
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	s.eventRequest(r, "gaffer-stage-removed", "", map[string]any{"outcome": o.ID, "pipeline": r.PathValue("key"), "stage": index})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, o)
}

// gafferOutcomeAutoMerge is the person changing whether one pipeline merges
// by itself at its merge stage.
func (s *server) gafferOutcomeAutoMerge(w http.ResponseWriter, r *http.Request) {
	var in struct {
		On *bool `json:"on"`
		// YoloConfirmed is the person's separate yes for a YOLO pipeline.
		YoloConfirmed bool `json:"yoloConfirmed"`
	}
	if !decodeStrictJSON(w, r, 1024, &in, "That request is invalid.") {
		return
	}
	if in.On == nil {
		writeErr(w, 400, "Say whether this pipeline merges by itself.")
		return
	}
	o, err := s.gafferProviders.SetPipelineAutoMerge(s.uid(r), r.PathValue("id"), r.PathValue("key"), *in.On, in.YoloConfirmed)
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	s.eventRequest(r, "gaffer-pipeline-merge-setting", "", map[string]any{"outcome": o.ID, "pipeline": r.PathValue("key"), "autoMerge": *in.On, "yoloConfirmed": *in.On && in.YoloConfirmed})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, o)
}

// gafferOutcomeRetry tries a stopped pipeline again, at the person's request.
func (s *server) gafferOutcomeRetry(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Revision       int64                     `json:"revision"`
		StoppedSession string                    `json:"stoppedSession,omitempty"`
		Worker         *gaffer.WorkerReplacement `json:"worker,omitempty"`
		// EndSession is the session in hand, still open, that the person is
		// leaving to run its stage again in a new one.
		EndSession string `json:"endSession,omitempty"`
	}
	if !decodeStrictJSON(w, r, 1024, &in, "That retry is invalid.") {
		return
	}
	if in.Revision < 1 {
		writeErr(w, 400, "Reload this pipeline before trying it again.")
		return
	}
	if !s.terminalEnabled() {
		writeErr(w, 403, "Remote sessions are disabled on this controller, so Gaffer cannot start any.")
		return
	}
	var o store.GafferOutcome
	var err error
	if in.StoppedSession != "" {
		o, err = s.gafferProviders.RecoverPipelineWorker(s.uid(r), r.PathValue("id"), r.PathValue("key"), in.StoppedSession, in.Revision, in.Worker)
	} else if in.Worker != nil {
		writeErr(w, 400, "Name the stopped session before choosing a replacement model.")
		return
	} else if in.EndSession != "" {
		o, err = s.gafferProviders.RestartPipelineStage(s.uid(r), r.PathValue("id"), r.PathValue("key"), in.EndSession, in.Revision)
	} else {
		o, err = s.gafferProviders.RetryPipeline(s.uid(r), r.PathValue("id"), r.PathValue("key"), in.Revision)
	}
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	s.eventRequest(r, "gaffer-pipeline-retried", "", map[string]any{"outcome": o.ID, "pipeline": r.PathValue("key"), "session": r.PathValue("key")})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, o)
}

// gafferOutcomeCheckLaunch asks what became of a launch reet could not
// confirm. It starts nothing new: a session the launch started is taken up.
func (s *server) gafferOutcomeCheckLaunch(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Revision int64 `json:"revision"`
	}
	if !decodeStrictJSON(w, r, 1024, &in, "That check is invalid.") {
		return
	}
	if in.Revision < 1 {
		writeErr(w, 400, "Reload this pipeline before checking it.")
		return
	}
	if !s.terminalEnabled() {
		writeErr(w, 403, "Remote sessions are disabled on this controller, so Gaffer cannot follow any.")
		return
	}
	o, err := s.gafferProviders.CheckPipelineLaunch(s.uid(r), r.PathValue("id"), r.PathValue("key"), in.Revision)
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	s.eventRequest(r, "gaffer-pipeline-checked", "", map[string]any{"outcome": o.ID, "pipeline": r.PathValue("key")})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, o)
}

// gafferOutcomeQueue settles a pipeline that waits: it starts without the one it
// waits for, goes to the front of the line, or is stopped before it began.
func (s *server) gafferOutcomeQueue(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Revision int64  `json:"revision"`
		Choice   string `json:"choice"`
	}
	if !decodeStrictJSON(w, r, 1024, &in, "That choice is invalid.") {
		return
	}
	if in.Revision < 1 || in.Choice != "start" && in.Choice != "next" && in.Choice != "stop" {
		writeErr(w, 400, "Reload this pipeline, then choose to start it, move it to the front or stop it.")
		return
	}
	if in.Choice != "stop" && !s.terminalEnabled() {
		writeErr(w, 403, "Remote sessions are disabled on this controller, so Gaffer cannot start any.")
		return
	}
	o, err := s.gafferProviders.QueuePipeline(s.uid(r), r.PathValue("id"), r.PathValue("key"), in.Revision, in.Choice)
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	s.eventRequest(r, "gaffer-pipeline-queue", "", map[string]any{"outcome": o.ID, "pipeline": r.PathValue("key"), "choice": in.Choice})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, o)
}

// gafferOutcomeAdd adds pipelines the person approved to an outcome.
func (s *server) gafferOutcomeAdd(w http.ResponseWriter, r *http.Request) {
	var in struct {
		gaffer.AddPipelinesInput
		Pathway string `json:"pathway"`
	}
	if !decodeStrictJSON(w, r, 96<<10, &in, "Those pipelines are invalid or too large.") {
		return
	}
	if in.Revision < 1 {
		writeErr(w, 400, "Reload this outcome before adding to it.")
		return
	}
	if !s.terminalEnabled() {
		writeErr(w, 403, "Remote sessions are disabled on this controller, so Gaffer cannot start any.")
		return
	}
	if err := s.usePathway(s.uid(r), in.Pathway, in.Sessions); err != nil {
		gafferDeliveryError(w, err)
		return
	}
	if err := s.loadChosenStageSkills(s.uid(r), in.Sessions); err != nil {
		gafferDeliveryError(w, err)
		return
	}
	objective, where := "", stageWhere{}
	if existing, e := s.gafferProviders.Outcome(s.uid(r), r.PathValue("id")); e == nil {
		objective, where = existing.Objective, s.existingOutcomeWhere(s.uid(r), existing.AgentID, existing.Tool)
	}
	s.resolveStageSkills(s.uid(r), objective, in.Sessions, where)
	o, err := s.gafferProviders.AddPipelines(s.uid(r), r.PathValue("id"), in.AddPipelinesInput)
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	s.recordAddedSkills(s.uid(r), o, len(in.Sessions))
	s.eventRequest(r, "gaffer-pipelines-added", "", map[string]any{"outcome": o.ID, "sessions": len(in.Sessions)})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, o)
}

// gafferOutcomeReview asks Gaffer's provider for one report across an
// outcome's pipelines. It starts nothing; any pipelines it proposes wait for
// the person.
func (s *server) gafferOutcomeReview(w http.ResponseWriter, r *http.Request) {
	revision, ok := outcomeRevision(w, r, "That report request is invalid.", "Reload this outcome before asking for a report.")
	if !ok {
		return
	}
	o, err := s.gafferProviders.ReviewOutcome(r.Context(), s.gafferPrincipal(r), r.PathValue("id"), revision)
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	s.eventRequest(r, "gaffer-outcome-reviewed", "", map[string]any{"outcome": o.ID})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, o)
}

// outcomeStarter starts a session of an approved outcome through the launch
// path a browser uses: the project is checked, a git project gets a worktree
// of its own, the broker applies its capability and trust rules, and the
// launch is audited. YOLO is asked for only when the person chose it for the
// outcome, and the broker checks the account setting, agent and machine each
// time. Machine, folder and agent come from the outcome the person approved.
type outcomeStarter struct{ s *server }

// replyCapture keeps the launch handler's own refusal so an outcome reports
// the words a browser launch would have shown.
type replyCapture struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (c *replyCapture) Header() http.Header         { return c.header }
func (c *replyCapture) Write(b []byte) (int, error) { return c.body.Write(b) }
func (c *replyCapture) WriteHeader(status int)      { c.status = status }

// SetOutcomeSessionYolo switches a pipeline's live session between asking and
// YOLO, through the same gates as the person's own switch in the chat.
func (o outcomeStarter) SetOutcomeSessionYolo(ctx context.Context, uid int64, sessionID string, on bool) error {
	if o.s.terminals == nil {
		return errors.New("Remote sessions are disabled on this controller.")
	}
	return o.s.terminals.SetChatYolo(ctx, uid, sessionID, on)
}

// OutcomeMachineAway names a machine of the account that is not connected now.
// One that is locked, removed or has remote sessions off is not away: waiting
// would not help, and the launch says what would.
func (o outcomeStarter) OutcomeMachineAway(uid int64, agentID string) string {
	s := o.s
	if !s.terminalEnabled() || s.terminals == nil || s.terminals.Ready(uid, agentID) || s.terminals.Locked(uid, agentID) {
		return ""
	}
	if status, ok := s.healthHub.Status(uid, agentID); ok && status.Connected {
		if caps, err := s.st.RemoteCapabilitiesFor(uid, agentID); err == nil && !caps.Capabilities.TerminalEnabled {
			return ""
		}
	}
	agents, err := s.st.SyncAgentsToStartOnFor(uid)
	if err != nil {
		return ""
	}
	for _, a := range agents {
		if a.ID == agentID {
			return a.Host
		}
	}
	return ""
}

// EndOutcomeSession ends a session a pipeline has finished with, the way the
// person's own End does with its history kept: the worktree is left alone.
func (o outcomeStarter) EndOutcomeSession(ctx context.Context, uid int64, sessionID string) error {
	s := o.s
	if s.terminals == nil {
		return errors.New("Remote sessions are disabled on this controller.")
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	_, err := s.terminals.End(ctx, uid, sessionID, hex.EncodeToString(raw))
	return err
}

// OutcomeSessionQuestion returns the typed question a session's agent is
// waiting on, if it is waiting on one.
func (o outcomeStarter) OutcomeSessionQuestion(_ context.Context, uid int64, sessionID string) (gaffer.AgentQuestion, bool) {
	s := o.s
	if !s.terminalEnabled() || s.terminals == nil {
		return gaffer.AgentQuestion{}, false
	}
	id, question, alone, ok := s.terminals.PendingQuestionChat(uid, sessionID)
	return gaffer.AgentQuestion{ID: id, Question: question, Alone: alone}, ok
}

// AnswerOutcomeSessionQuestion answers that question by the path the person's
// own answer takes, so the machine validates it against the question it holds.
func (o outcomeStarter) AnswerOutcomeSessionQuestion(ctx context.Context, uid int64, sessionID, questionID string, answers json.RawMessage) error {
	s := o.s
	if !s.terminalEnabled() || s.terminals == nil {
		return errors.New("Remote sessions are disabled on this controller.")
	}
	return s.terminals.AnswerQuestionChat(ctx, uid, sessionID, questionID, "accept", answers)
}

// OutcomeSessionChoice asks a session's machine what the session is running:
// the model and effort its agent reports now, not what its launch asked for.
// The answer is also kept on the session, as any read of its controls is.
func (o outcomeStarter) OutcomeSessionChoice(ctx context.Context, uid int64, sessionID string) (gaffer.SessionChoice, error) {
	s := o.s
	if !s.terminalEnabled() || s.terminals == nil {
		return gaffer.SessionChoice{}, errors.New("Remote sessions are disabled on this controller.")
	}
	row, err := s.st.TerminalSessionFor(uid, sessionID)
	if err != nil {
		return gaffer.SessionChoice{}, errors.New("The session is no longer listed.")
	}
	answer, err := s.terminals.ChatControl(ctx, uid, sessionID, terminalproto.ACPControl{Action: "get"})
	if err != nil {
		return gaffer.SessionChoice{}, err
	}
	if answer.Controls.Configuring {
		return gaffer.SessionChoice{}, errors.New("The agent was changing its settings when it was asked.")
	}
	choice := gaffer.SessionChoice{Tool: row.Tool, Model: answer.Controls.Model}
	for _, option := range answer.Controls.Options {
		if option.Category == terminalproto.AgentOptionThoughtLevel {
			choice.Effort = option.Current
		}
	}
	return choice, nil
}

// outcomeStarter is found by a type assertion, so a changed signature would
// otherwise read as remote sessions being off.
var _ gaffer.DeliveryInspector = outcomeStarter{}

// OutcomeWorkState reads the Git state of the folder a pipeline works in from
// its machine: the commit it is at and, when github is set, its pull request
// and checks. The folder is the controller's own record, on a machine the
// account owns, and the read is the bounded, read-only one a session page uses.
// required names the project's checks, which a newer machine reports first.
func (o outcomeStarter) OutcomeWorkState(ctx context.Context, uid int64, agentID, dir string, github bool, required []string, pull int) (terminalproto.InspectResult, error) {
	s := o.s
	if !s.terminalEnabled() || s.terminals == nil {
		return terminalproto.InspectResult{}, errors.New("Remote sessions are disabled on this controller.")
	}
	view := "status"
	if github {
		view = "github"
	}
	return s.terminals.InspectFolderView(ctx, uid, agentID, dir, view, required, pull)
}

func (o outcomeStarter) StartOutcomeSession(ctx context.Context, uid int64, in gaffer.OutcomeLaunch) (string, string, error) {
	s := o.s
	if !s.terminalEnabled() || s.terminals == nil {
		return "", "", errors.New("Remote sessions are disabled on this controller.")
	}
	create := terminalproto.Create{Title: in.Title, Cols: 100, Rows: 30, Tool: in.Tool, Model: in.Model, Effort: in.Effort, Provider: in.Provider, Dir: in.Dir, Prompt: gaffer.OutcomePromptImages(in.Prompt, in.Images), ProjectID: in.ProjectID, Structured: true, Trust: in.Trust, Yolo: in.Yolo, PullLatest: in.PullLatest}
	create.Title, create.TitleOrigin = terminalproto.ResolveTitle(in.Title, "", in.Tool, in.Prompt, in.Dir)
	refusal := func(err error) (string, string, error) {
		message := s.createFailureOf(err, uid, in.AgentID, in.Tool).Sentence
		if message == "" {
			message = "That machine could not start the session."
		}
		// A locked machine refused before anything was sent: nothing started,
		// and the sentence says what to do.
		if errors.Is(err, terminalbroker.ErrLocked) {
			return "", "", errors.New(message)
		}
		// A machine that could not be reached, or did not answer, has said
		// nothing about a session an earlier request may have started.
		if errors.Is(err, terminalbroker.ErrOffline) || errors.Is(err, terminalbroker.ErrNotSent) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return "", "", gaffer.LaunchUnknown(message)
		}
		// The agent did not confirm the chosen effort for the model: nothing
		// runs and no prompt was sent, so the Factory may ask again without it.
		// A launch that carries no effort gets this answer when its request is
		// one already refused for an effort, so it is classed the same way.
		var unavailable *terminalbroker.ACPUnavailableError
		if errors.As(err, &unavailable) && unavailable.EffortNotConfirmed() {
			return "", "", gaffer.EffortNotOffered(message)
		}
		return "", "", errors.New(message)
	}
	// A stage that holds a skill by reference starts only on an agent that
	// reads its installed copy on this machine; nothing is sent otherwise, and
	// Try again works once Skills has installed it. A request already recorded
	// is answered from its record.
	if len(in.InstalledSkills) > 0 && !s.terminalCreateRecorded(uid, in.AgentID, in.RequestID) {
		for _, name := range in.InstalledSkills {
			if why := s.stageSkillReach(uid, in.AgentID, in.Tool, name); why != "" {
				return "", "", errors.New(why)
			}
		}
	}
	// The machine, the project and the worktree resolve as on every session route. A later pipeline stage works in
	// the folder its first stage was given and names no project: it is not a new project launch. The stage's model and
	// effort were settled when the outcome was planned, so no default is filled in here.
	plan := s.resolveSessionStart(startAsk{uid: uid, agentID: in.AgentID, requestID: in.RequestID, create: create})
	if b := plan.Blocking; b != nil {
		if b.Err != nil {
			return refusal(b.Err)
		}
		return "", "", errors.New(b.Message + " No session was started.")
	}
	create = plan.Create
	// A stage in a VM that was shut down with its work starts the VM again first; nothing is sent until it is back.
	if !s.terminalCreateRecorded(uid, in.AgentID, in.RequestID) {
		if asleep := s.wakeKeptVM(ctx, uid, in.AgentID); asleep != "" {
			return "", "", errors.New(asleep + " No session was started.")
		}
	}
	// The stage's worker is given reet's two skill tools where its machine
	// takes them. The connection is bound to the session as it is reserved,
	// before the machine is asked, so it works from the agent's first turn and
	// ends with that session; one this call did not bind (a replay, or a
	// create refused before it was reserved) is revoked at once.
	var connection int64
	create.MCP, connection = s.sessionMCPFor(uid, in.AgentID, in.RequestID, in.Title, create)
	bound := false
	session, started, err := s.terminals.CreateSessionReserved(ctx, uid, in.AgentID, in.RequestID, create, func(reserved store.TerminalSession) error {
		if connection == 0 {
			return nil
		}
		if err := s.st.BindMCPConnectionSession(uid, connection, reserved.ID); err != nil {
			log.Printf("gaffer: session %q was not given its skill tools: %v", reserved.ID, err)
			return nil
		}
		bound = true
		return nil
	})
	if connection != 0 && !bound {
		if err := s.st.RevokeMCPConnection(uid, connection); err != nil {
			log.Printf("gaffer: an unused stage connection was not revoked: %v", err)
		}
	}
	if err != nil {
		return refusal(err)
	}
	if started {
		s.auditTerminalLaunch(uid, in.AgentID, create, session)
	}
	// A start asked for again comes back with the session the first one made,
	// and its stage's skills are marked all the same: the first answer may have
	// been lost before they were.
	if in.SkillScope != "" {
		if err := s.st.SkillBuddyPreparedFor(uid, in.SkillScope, session.ID); err != nil {
			s.event(uid, "skills", "skill-receipt-failed", "", map[string]any{"scope": in.SkillScope})
		}
	}
	if in.LinkProjectID != "" {
		// Best effort: the session runs either way, it is only listed under its project when this holds.
		if err := s.st.LinkTerminalSessionProjectFor(uid, session.ID, in.LinkProjectID); err != nil {
			log.Printf("gaffer: session %q was not listed under project %q: %v", session.ID, in.LinkProjectID, err)
		}
	}
	// A create can be recorded and still not have started anything: the
	// machine refused the launch. Nothing is running, so it was not started.
	if session.State == terminalproto.Lost || session.State == terminalproto.Ended {
		return "", "", errors.New("That machine didn't start the agent. Check its terminal settings on that machine.")
	}
	// Where the session works: its own worktree in a git project, else the folder asked for.
	workDir := session.WorktreePath
	if workDir == "" && create.Worktree != "" {
		// It has a worktree the machine has not named here. The project's own
		// folder is not that worktree: later stages would start there without
		// this one's work.
		if session.State.Closed() {
			return "", "", errors.New("The session ended before that machine said which folder it worked in.")
		}
		return "", "", gaffer.ErrFolderUnknown
	}
	if workDir == "" {
		workDir = in.Dir
	}
	return session.ID, workDir, nil
}
