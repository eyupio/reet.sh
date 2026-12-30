package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/eyupio/reet.sh/internal/skillbuddy"
)

// An outcome is an objective the person handed Gaffer with a plan they
// approved. The controller starts each planned session and puts it in
// Gaffer's care; the record is what lets that finish without a browser and
// what ties the sessions together afterwards.
const (
	MaxGafferOutcomes        = 30
	MaxGafferOutcomeSessions = 5
	// MaxGafferOutcomePipelines bounds an outcome after pipelines are added to it.
	MaxGafferOutcomePipelines = 10
)

var (
	ErrGafferOutcomeLimit  = errors.New("Gaffer is still starting three outcomes for this account. Wait for one to settle, or stop it.")
	ErrGafferIssueStarted  = errors.New("An outcome was already started from that GitHub issue. Delete that outcome to start the issue again.")
	ErrGafferQueueFull     = errors.New("Thirty outcomes are waiting for their turn. Let one start, or stop one.")
	ErrGafferOutcomeBusy   = errors.New("That outcome changed. Reload it before trying again.")
	ErrGafferOutcomeActive = errors.New("That outcome is still moving. Stop following it or let it finish first.")
)

// Outcome states: "starting" while the controller still has sessions to
// start, "settled" once every session has an answer, "stopped" when the
// person or a restore ended it early.
// Session states: "waiting", "starting", "following", "unfollowed" (started,
// no goal; or, with no session, a later stage that could not start), "failed"
// (not started) and "cancelled" (never attempted, or refused after the person
// stopped it). A
// session with stages is a pipeline and adds "advancing" (the controller is
// to start its next stage), "delivery_review" (the work is done and waits for
// the person's decision against the criteria they agreed), "ready_to_merge"
// (waiting for the person) and "done" (its last stage was handed over).
//
// A stage is one step of a pipeline, done by the agent and model the person
// approved for it. Stage states: "pending", "running", "done".
type GafferOutcomeStage struct {
	SkillGuidance []skillbuddy.Skill `json:"skillGuidance,omitempty"`
	Kind          string             `json:"kind"`
	// Name is a custom stage's name. Prompt is a custom stage's work, or
	// extra instructions for a built-in one. Only a pathway sets them.
	Name     string `json:"name,omitempty"`
	Prompt   string `json:"prompt,omitempty"`
	Tool     string `json:"tool"`
	Model    string `json:"model,omitempty"`
	Effort   string `json:"effort,omitempty"`
	Provider string `json:"provider,omitempty"`
	// Tier is how demanding the stage was judged to be (light, standard or
	// heavy), which is what chose its agent and model from the person's crew.
	// TierWhy is Gaffer's reason where the tier is its own assessment.
	Tier    string `json:"tier,omitempty"`
	TierWhy string `json:"tierWhy,omitempty"`
	// TierWhyFrom is "work-order" where TierWhy is a work order's reason, not
	// Gaffer's; empty otherwise, as on every outcome stored before it.
	TierWhyFrom string `json:"tierWhyFrom,omitempty"`
	// TierFrom is the tier the stage had before it was sent back and moved up
	// one, which it is only once; empty when it was not moved.
	TierFrom string `json:"tierFrom,omitempty"`
	// TierHeld says why the stage did not move up a tier when it was last sent back: its machine could not run the next
	// tier's agent. Empty when it moved, or would not have.
	TierHeld string `json:"tierHeld,omitempty"`
	// FromCrew is whether the account's saved crew chose the stage's worker
	// for its tier, not the person nor an outcome's own crew: only such a
	// stage moves up a tier when it is sent back.
	FromCrew bool `json:"fromCrew,omitempty"`
	// Tool, Model and Effort above are what the person chose. The Applied
	// fields are what the stage's session was read back to be running, and
	// when. ChoiceCheck is "applied" (nothing chosen differs), "mismatch"
	// (ChoiceNote names what differs) or "unchecked" (the machine could not
	// be asked; ChoiceNote says why). Empty means no check has been made. For
	// the stage in hand they are read again from the session on every read.
	AppliedTool   string `json:"appliedTool,omitempty"`
	AppliedModel  string `json:"appliedModel,omitempty"`
	AppliedEffort string `json:"appliedEffort,omitempty"`
	AppliedAt     int64  `json:"appliedAt,omitempty"`
	ChoiceCheck   string `json:"choiceCheck,omitempty"`
	ChoiceNote    string `json:"choiceNote,omitempty"`
	// EffortNotOffered is the effort that was chosen for the stage when its
	// agent turned out not to offer it for the model on that machine: the
	// machine's report said so, or it refused the start for it. The stage then
	// started on Effort: the nearest lower level the agent offers, or empty for
	// the agent's default after a refusal or when none is lower, so a later
	// start does not ask for it again. Empty when nothing was dropped.
	EffortNotOffered string `json:"effortNotOffered,omitempty"`
	// What the stage's working agent reported using, from its own figures: kept
	// when the stage is handed over, and read live for the stage in hand.
	// ContextUsed and ContextSize are the agent's context window, live only.
	AgentInputTokens   int64 `json:"agentInputTokens,omitempty"`
	AgentOutputTokens  int64 `json:"agentOutputTokens,omitempty"`
	AgentCachedTokens  int64 `json:"agentCachedTokens,omitempty"`
	AgentUsageReported bool  `json:"agentUsageReported,omitempty"`
	// What earlier attempts of this stage used, kept when it is sent back, run
	// again on a backup or moved on after a usage limit. A stage with some is
	// AgentUsageReported, as it has usage from before its new attempt reports.
	EarlierInputTokens  int64 `json:"earlierInputTokens,omitempty"`
	EarlierOutputTokens int64 `json:"earlierOutputTokens,omitempty"`
	EarlierCachedTokens int64 `json:"earlierCachedTokens,omitempty"`
	ContextUsed         int64 `json:"contextUsed,omitempty"`
	ContextSize         int64 `json:"contextSize,omitempty"`
	// AgentState and AgentActiveAt are what the stage in hand's session last
	// reported doing and when it was last active. Live only, never saved.
	AgentState    string `json:"agentState,omitempty"`
	AgentActiveAt int64  `json:"agentActiveAt,omitempty"`
	// AgentHeldSince is when that session began holding work its ended turn left running.
	AgentHeldSince int64 `json:"agentHeldSince,omitempty"`
	// SentBack is why the person sent the pipeline back to this stage, told
	// to the agent that does it again.
	SentBack       string `json:"sentBack,omitempty"`
	State          string `json:"state"`
	RequestID      string `json:"requestId"`
	SessionID      string `json:"sessionId,omitempty"`
	ConversationID string `json:"conversationId,omitempty"`
	Summary        string `json:"summary,omitempty"`
	// ClosedBy is who ended a done stage: "gaffer" (its review handed the
	// stage over), "person" (they moved it on), "chat" (they told Gaffer to)
	// "auto" (Gaffer decided to, on an outcome whose decisions it was given)
	// "controller" (the MCP connection controlling the outcome moved it on) or
	// "github" (a merge stage GitHub had already merged, so nothing was started).
	ClosedBy string `json:"closedBy,omitempty"`
	// Part and Brief mark one part of a stage that was split: the part's
	// short name and what it is to do. Parts of a stage sit next to each
	// other under the same Kind and run in order, each in a session of its
	// own on the agent its own tier means. Empty for a stage done as one.
	Part  string `json:"part,omitempty"`
	Brief string `json:"brief,omitempty"`
	// Backup is the person's second choice for this stage: used instead of
	// Tool, Model and Effort when their plan is running low and the backup's
	// has more left. When that happened, First is the first choice the stage
	// would otherwise have run on and Balanced says why in a sentence; Tool,
	// Model, Effort and Provider are then the backup's, which is what ran.
	Backup   *GafferStageAgent `json:"backup,omitempty"`
	First    *GafferStageAgent `json:"first,omitempty"`
	Balanced string            `json:"balanced,omitempty"`
	// More are further backups, tried in order after Backup. Rebalanced marks
	// a stage that was run again on a backup because its agent stopped with
	// its plan low: that is done once for a stage, never in a loop.
	More          []GafferStageAgent `json:"moreBackups,omitempty"`
	Rebalanced    bool               `json:"rebalanced,omitempty"`
	UsageFailover bool               `json:"usageFailover,omitempty"`
	// NextUsageBackup is computed for the view from the configured choices.
	NextUsageBackup string `json:"nextUsageBackup,omitempty"`
	// NextUsageBackupState says whether the stage's machine lists the backup's agent: "available" or "unavailable", and
	// empty when the machine could not be read. It speaks of the agent being set up, not of what its plan has left.
	NextUsageBackupState string `json:"nextUsageBackupState,omitempty"`
	// NextUsageBackupLacks names the backups before that one, passed over because the machine says it cannot run them.
	NextUsageBackupLacks []string `json:"nextUsageBackupLacks,omitempty"`
	// Mode is the person's own choice for this stage: "yolo" (no approvals,
	// Gaffer decides when it stops) or "ask". Empty follows the outcome.
	Mode string `json:"stageMode,omitempty"`
	// Decided counts the decisions Gaffer took on this stage for the person,
	// BudgetRenewed is whether one of them gave the stage a new budget, and
	// DecidedFor names the stop last put to Gaffer, so one stop is one request.
	Decided       int    `json:"decided,omitempty"`
	BudgetRenewed bool   `json:"budgetRenewed,omitempty"`
	DecidedFor    string `json:"decidedFor,omitempty"`
	// DecidingSince is when the stop named by DecidedFor was put to Gaffer, so
	// a controller that stopped before it recorded the decision asks again
	// instead of leaving the pipeline waiting for ever.
	DecidingSince int64 `json:"decidingSince,omitempty"`
	StartedAt     int64 `json:"startedAt,omitempty"`
	EndedAt       int64 `json:"endedAt,omitempty"`
	// What Gaffer's own model used following this stage, recorded when the
	// stage was handed over. It is Gaffer's usage, not the working agent's.
	Reviews       int  `json:"reviews,omitempty"`
	InputTokens   int  `json:"inputTokens,omitempty"`
	OutputTokens  int  `json:"outputTokens,omitempty"`
	UsageReported bool `json:"usageReported,omitempty"`
}

// GafferAppliedChoice is what a session was read back to be running, and
// whether that is what was chosen for it: applied, mismatch or unchecked.
type GafferAppliedChoice struct {
	Tool   string `json:"appliedTool,omitempty"`
	Model  string `json:"appliedModel,omitempty"`
	Effort string `json:"appliedEffort,omitempty"`
	At     int64  `json:"appliedAt,omitempty"`
	Check  string `json:"choiceCheck"`
	Note   string `json:"choiceNote,omitempty"`
	// ChosenTool and ChosenModel are what it was compared with.
	ChosenTool  string `json:"tool"`
	ChosenModel string `json:"model,omitempty"`
}

// GafferOutcomeReport is Gaffer's account of the whole outcome, made when
// the person asks for one. Proposals are pipelines it suggests adding; none
// exists until the person approves it.
type GafferOutcomeReport struct {
	Text          string                  `json:"text"`
	At            int64                   `json:"at"`
	Model         string                  `json:"model"`
	InputTokens   int                     `json:"inputTokens"`
	OutputTokens  int                     `json:"outputTokens"`
	UsageReported bool                    `json:"usageReported"`
	Proposals     []GafferOutcomeProposal `json:"proposals,omitempty"`
	// Auto marks a report Gaffer made by itself, when a pipeline finished or stopped.
	Auto bool `json:"auto,omitempty"`
}

type GafferOutcomeProposal struct {
	Title  string   `json:"title"`
	Prompt string   `json:"prompt"`
	Stages []string `json:"stages,omitempty"`
	Why    string   `json:"why,omitempty"`
}

// Label is how a stage is named to people and agents: a custom stage's own
// name, else its kind.
func (g GafferOutcomeStage) Label() string {
	if g.Kind == "custom" && g.Name != "" {
		return g.Name
	}
	return g.Kind
}

type GafferOutcomeSession struct {
	Key            string `json:"key"`
	Title          string `json:"title"`
	Prompt         string `json:"prompt"`
	RequestID      string `json:"requestId"`
	State          string `json:"state"`
	Note           string `json:"note"`
	SessionID      string `json:"sessionId,omitempty"`
	ConversationID string `json:"conversationId,omitempty"`
	UpdatedAt      int64  `json:"updatedAt"`
	// ControllerWait is when, in epoch ms, the pipeline began waiting on the
	// outcome's controller; zero is not waiting. ControllerNote is what it waits for.
	ControllerWait int64  `json:"controllerWait,omitempty"`
	ControllerNote string `json:"controllerNote,omitempty"`
	// PathwayID and PathwayName are the pathway the pipeline's stages came
	// from, whose own order it keeps. Empty for a standard pipeline.
	PathwayID   string `json:"pathwayId,omitempty"`
	PathwayName string `json:"pathwayName,omitempty"`
	// Stages is empty for a plain followed session. Stage is the index of the
	// stage in hand. WorkDir is where the first stage's session works, which
	// later stages share. AutoMerge and MergeApproved are the person's own
	// choices: without one of them the merge stage never starts.
	Stages  []GafferOutcomeStage `json:"stages,omitempty"`
	Stage   int                  `json:"stage"`
	WorkDir string               `json:"workDir,omitempty"`
	// PullNumber and PullURL are the pipeline's pull request once GitHub has
	// named one, so its merge is read by number after GitHub deletes the branch.
	PullNumber int    `json:"pullNumber,omitempty"`
	PullURL    string `json:"pullUrl,omitempty"`
	// UnsureRequest is the request of a launch that was not answered in time.
	// Its session may have started all the same, so the next attempt asks
	// under this request first and takes that session up if it is there.
	UnsureRequest string `json:"unsureRequest,omitempty"`
	// Place is the pipeline's place among those the person lets work at once on
	// a machine: "held" from when a stage takes one, "waiting" while it waits
	// for one. Only an account with such a limit has those. "after" is a
	// pipeline not in line yet, because it starts After another, and "plan" one
	// out of line while the plan of the agent it would start on is used up.
	// Empty otherwise.
	Place string `json:"place,omitempty"`
	// PlanResets is when that plan starts again, in epoch ms, zero when the
	// machine did not say. PlanAnyway is the request of the launch that the
	// person had start without waiting for it.
	PlanResets int64  `json:"planResets,omitempty"`
	PlanAnyway string `json:"planAnyway,omitempty"`
	// After is the key of the pipeline of this outcome that must be done before
	// this one starts, as the person planned it. Empty starts it at once.
	After string `json:"after,omitempty"`
	// Next is when, in epoch ms, the person had this waiting pipeline start
	// next: the latest goes first. Zero keeps the queue's own order.
	Next int64 `json:"next,omitempty"`
	// Applied is what a pipeline with no stages was read back to be running,
	// against the outcome's own agent and model. A pipeline with stages keeps
	// this on each stage instead.
	Applied   *GafferAppliedChoice `json:"applied,omitempty"`
	AutoMerge bool                 `json:"autoMerge,omitempty"`
	// YoloMergeOK is that the person's yes to YOLO covered this pipeline merging
	// by itself. Without it a pipeline whose agent runs on YOLO stops at Ready to
	// merge whatever AutoMerge says.
	YoloMergeOK   bool `json:"yoloMergeOk,omitempty"`
	MergeApproved bool `json:"mergeApproved,omitempty"`
	// MergeApprovalID is the request ID of the person's approval, so the same
	// approval asked again after its answer was lost is recorded once.
	MergeApprovalID string `json:"mergeApprovalId,omitempty"`
	// Retired are the Gaffer conversations of sessions this pipeline has left
	// behind: a stage that was sent back, or a session that ended and was
	// replaced. Their closed goals belong to the pipeline, not to the list of
	// the person's other sessions.
	Retired []string `json:"retired,omitempty"`
	// VM is the reet microVM this pipeline works in, when its outcome runs each pipeline in one. It is made when the
	// pipeline's first stage starts and kept across its stages.
	VM *GafferPipelineVM `json:"vm,omitempty"`
	// Criteria are the acceptance criteria the person agreed for this pipeline
	// before it started, or edited since. CriteriaRevision counts those edits
	// from 1; ReviewRevision counts every change to the delivery review
	// (criteria, evidence, a decision, the pipeline arriving at review), so a
	// write can name the review it was made on. Evidence is what was recorded
	// against a criterion and a commit, Deliveries the person's decisions,
	// newest last, and DeliveryAccepted whether the delivery in hand was
	// accepted. A pipeline saved before delivery review has none of these and
	// never stops for one.
	Criteria         []GafferCriterion        `json:"criteria,omitempty"`
	CriteriaRevision int                      `json:"criteriaRevision,omitempty"`
	ReviewRevision   int                      `json:"reviewRevision,omitempty"`
	Evidence         []GafferEvidence         `json:"evidence,omitempty"`
	Deliveries       []GafferDeliveryDecision `json:"deliveries,omitempty"`
	DeliveryAccepted bool                     `json:"deliveryAccepted,omitempty"`
	// GafferUntil is when, in epoch ms, a delivery in review stops being
	// Gaffer's to decide: an hour after it came from its verify stage. Zero is
	// the person's. They can decide at any time all the same.
	GafferUntil int64 `json:"gafferUntil,omitempty"`
	// MergeHeldSince is since when, in epoch ms, a merge that may start has
	// waited for what GitHub says (a check still running, say). A read gives it
	// only once that has taken so long that the person should look.
	MergeHeldSince int64 `json:"mergeHeldSince,omitempty"`
	// NoRoom is set while the pipeline waits for a microVM place, or for Gaffer
	// to have room to follow another session: it starts nothing yet.
	NoRoom bool `json:"noRoom,omitempty"`
	// VerifyRounds counts the times the verify stage sent this delivery back
	// by itself; past a limit it stops for the person instead.
	VerifyRounds int `json:"verifyRounds,omitempty"`
	// SendBacks counts every time this pipeline was sent back, by anyone, and
	// SendBackLog holds the latest of them, newest last (MaxGafferSendBackLog).
	// Past a limit, only the person sends it back.
	SendBacks   int              `json:"sendBacks,omitempty"`
	SendBackLog []GafferSendBack `json:"sendBackLog,omitempty"`
	// ArchivedAt is when the person put this finished pipeline away; zero
	// means it is on the Factory floor. The pipeline's record is kept.
	ArchivedAt int64 `json:"archivedAt,omitempty"`
	// SessionState is whether the session in hand is still there: "running",
	// "ended" (closed, history kept) or "gone" (removed). Live only, never saved.
	SessionState string `json:"sessionState,omitempty"`
}

// GafferSendBack is one time a pipeline was sent back: by whom ("person",
// "mcp", "gaffer" for the verify stage, or "gate" for the merge gate), to which
// stage, and why, clipped.
type GafferSendBack struct {
	By     string `json:"by"`
	Stage  string `json:"stage"`
	Reason string `json:"reason"`
	At     int64  `json:"at"`
}

// Limits of a pipeline's delivery review.
const (
	MaxGafferSendBackLog   = 6
	MaxGafferCriteria      = 10
	MaxGafferCriterionText = 240
	MaxGafferEvidence      = 40
	MaxGafferDeliveries    = 20
)

// GafferCriterion is one acceptance criterion. ID is stable for as long as
// the criterion exists; Revision is the criteria revision in which its text
// was last set, so evidence recorded against an earlier wording is not
// counted for the present one.
type GafferCriterion struct {
	ID       string `json:"id"`
	Text     string `json:"text"`
	Revision int    `json:"revision"`
}

// GafferEvidence is one thing recorded against a criterion at a commit. Kind
// is "note" (a reviewer's own note), "artefact" (a link inside the pipeline's
// GitHub repository) or "check" (a GitHub check by Name, whose State and URL
// are what the machine reported when it was added). Verdict is "passed" or
// "needs_work". Commit is empty where the folder is not a Git repository.
type GafferEvidence struct {
	ID               string `json:"id"`
	CriterionID      string `json:"criterionId"`
	Kind             string `json:"kind"`
	Verdict          string `json:"verdict,omitempty"`
	Text             string `json:"text,omitempty"`
	URL              string `json:"url,omitempty"`
	Name             string `json:"name,omitempty"`
	State            string `json:"state,omitempty"`
	Commit           string `json:"commit,omitempty"`
	CriteriaRevision int    `json:"criteriaRevision"`
	By               int64  `json:"by"`
	ByName           string `json:"byName,omitempty"`
	At               int64  `json:"at"`
}

// GafferDeliveryDecision is the person's recorded decision on a delivery:
// "accept" or "send_back", for one criteria revision and one commit, with who
// decided and when. Statuses is each criterion's status as it stood, Failed
// the criteria that needed work, and Stage where a sent-back pipeline went.
type GafferDeliveryDecision struct {
	RequestID        string            `json:"requestId"`
	Decision         string            `json:"decision"`
	Commit           string            `json:"commit,omitempty"`
	CriteriaRevision int               `json:"criteriaRevision"`
	By               int64             `json:"by"`
	ByName           string            `json:"byName,omitempty"`
	At               int64             `json:"at"`
	Notes            string            `json:"notes,omitempty"`
	Stage            string            `json:"stage,omitempty"`
	Statuses         map[string]string `json:"statuses,omitempty"`
	Failed           []string          `json:"failed,omitempty"`
	// Override is set on an acceptance a person made against the project's
	// delivery policy, where the project allows overrides: why, and what it
	// overrode, so the merge gate excuses that and nothing more.
	Override *GafferDeliveryOverride `json:"override,omitempty"`
}

// GafferDeliveryOverride is what one acceptance overrode: the failing checks
// by name, the number of review threads open and a change request.
type GafferDeliveryOverride struct {
	Reason           string   `json:"reason"`
	Checks           []string `json:"checks,omitempty"`
	Threads          int      `json:"threads,omitempty"`
	ChangesRequested bool     `json:"changesRequested,omitempty"`
}

// GafferApprovalAsk is a controlling agent's request for the person's approval.
type GafferApprovalAsk struct {
	Kind   string `json:"kind"`
	Reason string `json:"reason"`
	At     int64  `json:"at"`
}

// StartStep is one step of a start, a session's or a pipeline's.
type StartStep struct {
	Name  string `json:"name"`            // machine, code, skills, agent, shell
	State string `json:"state"`           // waiting, running, paused, done, skipped, failed, stopped
	Stage string `json:"stage,omitempty"` // the newest stage of a step that is not done
	Began int64  `json:"began,omitempty"` // Unix ms
	Ended int64  `json:"ended,omitempty"`
}

// GafferPipelineVM is where a pipeline works when it has a microVM of its own. State is "preparing" while it is made
// and its repository cloned, "ready" once the pipeline's stages can start in it, or "failed" with Note saying why. It is
// "waiting" when it is to be made, or taken up by its name, and nothing is at work on it.
// Host is the machine that makes it, Name the VM's name there (recorded as soon as it is known, so a restart finds it).
type GafferPipelineVM struct {
	Host      string      `json:"host"`
	Name      string      `json:"name,omitempty"`
	AgentID   string      `json:"agentId,omitempty"`
	ProjectID string      `json:"projectId,omitempty"`
	Dir       string      `json:"dir,omitempty"`
	State     string      `json:"state"`
	Note      string      `json:"note,omitempty"`
	Repo      string      `json:"repo,omitempty"`  // owner/name of what it clones
	Steps     []StartStep `json:"steps,omitempty"` // machine, code, skills, agent
}

// settleSteps ends the step a pipeline's start was at once the start is over, and begins it again on another try, or
// once a pipeline that was put back in line has its place. That step is the first that is not done or skipped.
func (row *GafferOutcomeSession) settleSteps(stopped bool, at int64) {
	vm := row.VM
	if vm == nil || len(vm.Steps) == 0 {
		return
	}
	i := slices.IndexFunc(vm.Steps, func(step StartStep) bool { return step.State != "done" && step.State != "skipped" })
	if i < 0 {
		if row.Stage > 0 || row.SessionID != "" || vm.State != "ready" || row.State != "waiting" && row.State != "starting" {
			return
		}
		// Its session ended and is asked for afresh: only the agent starts again.
		i = len(vm.Steps) - 1
		vm.Steps[i] = StartStep{Name: vm.Steps[i].Name, State: "waiting"}
	}
	step, inLine := &vm.Steps[i], row.Place == "waiting" || row.Place == "plan"
	switch over := step.State == "failed" || step.State == "stopped"; {
	case row.SessionID != "":
		step.State, step.Stage, step.Ended = "done", "", at
	case row.State == "failed" || row.State == "unfollowed":
		step.State = "failed"
		if step.Ended == 0 {
			step.Ended = at
		}
	case stopped || row.State == "cancelled":
		if !over {
			step.State, step.Ended = "stopped", at
		}
	case (over || inLine) && vm.State == "ready":
		*step = StartStep{Name: step.Name, State: "waiting"}
	case over || inLine:
		vm.Steps = nil
		if vm.State == "preparing" {
			vm.State = "waiting"
		}
	case row.State == "starting" && vm.State == "ready" && step.State == "waiting":
		step.State, step.Began = "running", at
	}
}

// MachineFor is the machine, project and folder a stage of item's pipeline starts on: its microVM's once that is
// ready, else the outcome's own.
func (o GafferOutcome) MachineFor(item GafferOutcomeSession) (agentID, projectID, dir string) {
	if item.VM != nil && item.VM.State == "ready" {
		return item.VM.AgentID, item.VM.ProjectID, item.VM.Dir
	}
	return o.AgentID, o.ProjectID, o.Dir
}

type GafferOutcome struct {
	OwnerID     int64  `json:"-"`
	ID          string `json:"id"`
	Revision    int64  `json:"revision"`
	Objective   string `json:"objective"`
	State       string `json:"state"`
	Note        string `json:"note"`
	AgentID     string `json:"agentId"`
	ProjectID   string `json:"projectId"`
	ProjectName string `json:"projectName"`
	Dir         string `json:"dir"`
	Tool        string `json:"tool"`
	Model       string `json:"model,omitempty"`
	Effort      string `json:"effort,omitempty"`
	Provider    string `json:"provider,omitempty"`
	Trust       bool   `json:"trust,omitempty"`
	Yolo        bool   `json:"yolo,omitempty"`
	// PullLatest is the person's answer for this outcome's fresh worktrees:
	// "yes" for GitHub's latest commit for the base, "no" for the machine's
	// copy, "" for the project's setting, then the account's.
	PullLatest string `json:"pullLatest,omitempty"`
	ProviderID string `json:"providerId"`
	// Images are the uploaded machine paths the person attached to the
	// outcome. An outcome saved before images could be attached has none.
	Images     []string `json:"images,omitempty"`
	MaxReviews int      `json:"maxReviews"`
	Hours      int      `json:"hours"`
	// EachInVM is the person's choice that every pipeline works in a reet microVM of its own, made on the outcome's
	// machine when the pipeline starts.
	EachInVM bool                   `json:"eachInVm,omitempty"`
	Sessions []GafferOutcomeSession `json:"sessions"`
	// UsedKeys are the pipeline keys this outcome has handed out, kept after
	// a pipeline is deleted so new work never reuses an identity the page,
	// its links and its history may still name.
	UsedKeys []string             `json:"usedKeys,omitempty"`
	Report   *GafferOutcomeReport `json:"report,omitempty"`
	// AutoReport is the person's choice, made when they approved the plan,
	// that Gaffer reports across the outcome by itself when a pipeline
	// finishes or stops. AutoReportedFor is what it last reported on, and
	// AutoReports how many it has made, so one event is one report.
	AutoReport      bool   `json:"autoReport,omitempty"`
	AutoReportedFor string `json:"autoReportedFor,omitempty"`
	AutoReports     int    `json:"autoReports,omitempty"`
	// BalanceBelow is the share of a plan, as a whole percentage, under which
	// a stage of this outcome starts on its backup. Zero is reet's default.
	BalanceBelow int `json:"balanceBelow,omitempty"`
	// Automation is the person's choice that Gaffer takes this outcome's
	// decisions for them: what to do when a stage stops. It never covers a
	// merge or an agent's approval. Decisions is what Gaffer then decided and
	// why, newest last, the most recent MaxGafferOutcomeDecisions kept.
	Automation bool `json:"automation,omitempty"`
	// ControllerID is the MCP connection that runs this outcome in Gaffer's
	// place; zero means none. ControllerSeenAt is when it last called, epoch ms.
	ControllerID     int64 `json:"controllerId,omitempty"`
	ControllerSeenAt int64 `json:"controllerSeenAt,omitempty"`
	// ApprovalAsk is what the controlling agent has asked the person to approve
	// and they have not yet answered. YOLO is the only kind.
	ApprovalAsk *GafferApprovalAsk `json:"approvalAsk,omitempty"`
	// ControllerName is the controlling connection's name, filled in for the
	// person's view and never saved.
	ControllerName string `json:"controllerName,omitempty"`
	// ControllerClient is the app that connection last connected as (its own name and version), filled in the same way.
	ControllerClient string                  `json:"controllerClient,omitempty"`
	Decisions        []GafferOutcomeDecision `json:"decisions,omitempty"`
	// ArchivedAt is when the person put this finished outcome away; zero means
	// it is on the Factory floor. The record and its report are kept.
	ArchivedAt int64 `json:"archivedAt,omitempty"`
	// TemplateID and TemplateVersion name the template version the outcome was
	// started from, and TemplateName what it was called then. The outcome holds
	// its own copy of everything it runs on, so a later change to the template,
	// or its deletion, changes nothing here.
	TemplateID      string `json:"templateId,omitempty"`
	TemplateVersion int    `json:"templateVersion,omitempty"`
	TemplateName    string `json:"templateName,omitempty"`
	// Issue is the GitHub issue the person started the outcome from. One issue
	// has one outcome at a time (ErrGafferIssueStarted).
	Issue     *GafferIssue `json:"issue,omitempty"`
	CreatedAt int64        `json:"createdAt"`
	UpdatedAt int64        `json:"updatedAt"`
}

// GafferIssue names a GitHub issue: its repository ("owner/name"), number and
// title as they were when the outcome was started.
type GafferIssue struct {
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	Title  string `json:"title"`
	// Revision tells its title and text then from an edited one, "" when not known.
	Revision string `json:"revision,omitempty"`
}

// MaxGafferOutcomeDecisions is how many of Gaffer's decisions an outcome keeps.
const MaxGafferOutcomeDecisions = 60

// GafferOutcomeDecision is one decision Gaffer took for the person on an
// outcome whose decisions it was given: which pipeline and stage, what had
// stopped it (About), what Gaffer chose and why. Failed marks a stop Gaffer
// could not decide, with the reason in Why; that stop stays with the person.
type GafferOutcomeDecision struct {
	At            int64  `json:"at"`
	Key           string `json:"key"`
	Title         string `json:"title"`
	Stage         string `json:"stage"`
	About         string `json:"about"`
	Choice        string `json:"choice,omitempty"`
	Why           string `json:"why"`
	Text          string `json:"text,omitempty"`
	Failed        bool   `json:"failed,omitempty"`
	Model         string `json:"model,omitempty"`
	InputTokens   int    `json:"inputTokens,omitempty"`
	OutputTokens  int    `json:"outputTokens,omitempty"`
	UsageReported bool   `json:"usageReported,omitempty"`
}

// Decide records one of Gaffer's decisions, keeping the most recent.
func (o *GafferOutcome) Decide(d GafferOutcomeDecision) {
	o.Decisions = append(o.Decisions, d)
	if extra := len(o.Decisions) - MaxGafferOutcomeDecisions; extra > 0 {
		o.Decisions = append([]GafferOutcomeDecision(nil), o.Decisions[extra:]...)
	}
}

// Retire records conversations the pipeline has left behind, newest last,
// keeping the most recent twenty.
func (p *GafferOutcomeSession) Retire(conversations ...string) {
	for _, id := range conversations {
		known := id == ""
		for _, have := range p.Retired {
			known = known || have == id
		}
		if !known {
			p.Retired = append(p.Retired, id)
		}
	}
	if len(p.Retired) > 20 {
		p.Retired = p.Retired[len(p.Retired)-20:]
	}
}

// Finished reports whether nothing is moving in this pipeline any more: it is
// done, stopped or failed, so it may be put away on its own.
func (p GafferOutcomeSession) Finished() bool {
	switch p.State {
	case "following", "starting", "advancing", "waiting", "delivery_review", "ready_to_merge":
		return false
	}
	return true
}

// Finished reports whether nothing in the outcome is still moving: it is not
// starting sessions and no pipeline is following, waiting, advancing, in
// delivery review or ready to merge. Only a finished outcome may be archived or deleted.
func (o GafferOutcome) Finished() bool {
	if o.State == "starting" {
		return false
	}
	for _, item := range o.Sessions {
		if item.Moving() {
			return false
		}
	}
	return true
}

// Moving reports whether the pipeline is still at work: following, waiting,
// advancing, in delivery review or ready to merge.
func (item GafferOutcomeSession) Moving() bool {
	switch item.State {
	case "following", "starting", "advancing", "waiting", "delivery_review", "ready_to_merge":
		return true
	}
	return false
}

// LeftUnstarted reports whether the outcome was stopped before the launch that its pipeline item waited for was sent. The
// item still says waiting or starting then: a stop writes only the outcome's state.
func (o GafferOutcome) LeftUnstarted(item GafferOutcomeSession) bool {
	return o.State == "stopped" && (item.State == "waiting" || item.State == "starting") && item.SessionID == "" && item.UnsureRequest == ""
}

// MaxGafferAutoReports is how many reports Gaffer makes by itself for one outcome.
const MaxGafferAutoReports = 6

// AutoReportEvent names what an outcome's pipelines have finished or stopped
// at: the pipelines that are done, ready to merge, not started or no longer
// followed. It is empty while every pipeline is still at work.
func (o GafferOutcome) AutoReportEvent() string {
	var parts []string
	for _, piece := range o.Sessions {
		if piece.State == "delivery_review" && piece.GafferUntil > 0 {
			continue // Gaffer waits for its checks: reported once it is the person's.
		}
		switch piece.State {
		case "done", "delivery_review", "ready_to_merge", "failed", "unfollowed":
			parts = append(parts, piece.Key+":"+piece.State)
		}
	}
	return strings.Join(parts, ",")
}

// live reports whether the controller may still have work for the outcome:
// something in it is moving, a report by itself is owed, or a finished
// pipeline left sessions behind that may still run. It is kept in the live
// column, so the controller's regular look reads no other outcome.
func (o GafferOutcome) live() bool {
	if !o.Finished() {
		return true
	}
	if o.ArchivedAt > 0 {
		return false
	}
	if event := o.AutoReportEvent(); o.AutoReport && o.State != "stopped" && o.AutoReports < MaxGafferAutoReports && event != "" && event != o.AutoReportedFor {
		return true
	}
	for _, piece := range o.Sessions {
		if piece.State == "done" && len(piece.Retired) > 0 {
			return true
		}
	}
	return false
}

func (s *Store) migrateGafferOutcomes() error {
	if err := s.createGafferOutcomes(); err != nil {
		return err
	}
	// Added later: rows from before read as live until they are looked at below.
	if ok, err := hasColumn(s.db, "gaffer_outcomes", "live"); err != nil {
		return err
	} else if !ok {
		if _, err = s.db.Exec(`ALTER TABLE gaffer_outcomes ADD COLUMN live INTEGER NOT NULL DEFAULT 1`); err != nil {
			return err
		}
	}
	if _, err := s.db.Exec(`CREATE INDEX IF NOT EXISTS gaffer_outcomes_live ON gaffer_outcomes(live) WHERE live=1`); err != nil {
		return err
	}
	return s.refreshGafferOutcomesLive()
}

// refreshGafferOutcomesLive sets live on every outcome from its record. It
// runs at each start, not only when the column is added: an older reet that
// wrote meanwhile, or a restored copy, leaves the column behind the record,
// and an outcome wrongly not live would never be carried on.
func (s *Store) refreshGafferOutcomesLive() error {
	rows, err := s.db.Query(`SELECT id,user_id,live,data FROM gaffer_outcomes`)
	if err != nil {
		return err
	}
	stale := map[string]bool{}
	for rows.Next() {
		var id, raw string
		var uid int64
		var live bool
		if err = rows.Scan(&id, &uid, &live, &raw); err != nil {
			break
		}
		// A record that cannot be read stays live, as it was before the column.
		if o, err := scanOutcome(uid, raw); (err != nil || o.live()) != live {
			stale[id] = !live
		}
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	for id, live := range stale {
		if err != nil {
			break
		}
		_, err = s.db.Exec(`UPDATE gaffer_outcomes SET live=? WHERE id=?`, live, id)
	}
	return err
}

func (s *Store) createGafferOutcomes() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS gaffer_outcomes(
 id TEXT PRIMARY KEY,
 user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 created_at INTEGER NOT NULL,data TEXT NOT NULL CHECK(json_valid(data)));
 CREATE INDEX IF NOT EXISTS gaffer_outcomes_owner ON gaffer_outcomes(user_id,created_at);
 CREATE INDEX IF NOT EXISTS gaffer_outcomes_state ON gaffer_outcomes(json_extract(data,'$.state'));
 CREATE TABLE IF NOT EXISTS gaffer_crew(
 user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 updated_at INTEGER NOT NULL,data TEXT NOT NULL CHECK(json_valid(data)));`)
	return err
}

func scanOutcome(uid int64, raw string) (GafferOutcome, error) {
	var o GafferOutcome
	err := json.Unmarshal([]byte(raw), &o)
	o.OwnerID = uid
	if o.Sessions == nil {
		o.Sessions = []GafferOutcomeSession{}
	}
	return o, err
}

// CreateGafferOutcomeFor saves an approved plan. At most three outcomes per
// account may be starting at once, and the oldest finished ones are dropped
// past the retention limit; a starting outcome is never dropped.
func (s *Store) CreateGafferOutcomeFor(uid int64, o GafferOutcome) (GafferOutcome, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return o, err
	}
	defer tx.Rollback()
	// An outcome whose pipelines only wait, for their turn on the machine, for
	// another pipeline, for a plan to reset, for room or for GitHub at their merge, starts nothing yet: it is one of the queue,
	// which has a limit of its own. One that moves on keeps its old mergeHeldSince for a moment, and counts.
	const parked = `(COALESCE(json_extract(value,'$.place'),'') IN('waiting','after','plan') OR json_extract(value,'$.state') IN('starting','waiting') AND (COALESCE(json_extract(value,'$.mergeHeldSince'),0)>0 OR COALESCE(json_extract(value,'$.noRoom'),0)))`
	var starting, open int
	if err = tx.QueryRow(`SELECT COUNT(*),COALESCE(SUM(NOT EXISTS(SELECT 1 FROM json_each(gaffer_outcomes.data,'$.sessions') WHERE `+parked+`)
 OR EXISTS(SELECT 1 FROM json_each(gaffer_outcomes.data,'$.sessions') WHERE json_extract(value,'$.state') IN('starting','advancing','waiting') AND NOT `+parked+`)),0)
 FROM gaffer_outcomes WHERE user_id=? AND json_extract(data,'$.state')='starting'`, uid).Scan(&open, &starting); err != nil {
		return o, err
	}
	if starting >= 3 {
		return o, ErrGafferOutcomeLimit
	}
	if open >= MaxGafferOutcomes {
		return o, ErrGafferQueueFull
	}
	if o.Issue != nil {
		var taken bool
		if err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM gaffer_outcomes WHERE user_id=? AND id!=? AND json_extract(data,'$.issue.number')=? AND lower(json_extract(data,'$.issue.repo'))=lower(?))`, uid, o.ID, o.Issue.Number, o.Issue.Repo).Scan(&taken); err != nil {
			return o, err
		}
		if taken {
			return o, ErrGafferIssueStarted
		}
	}
	o.OwnerID, o.Revision, o.State, o.CreatedAt, o.UpdatedAt = uid, 1, "starting", now(), now()
	for i := range o.Sessions {
		o.Sessions[i].State, o.Sessions[i].UpdatedAt = "waiting", o.CreatedAt
		for j := range o.Sessions[i].Stages {
			o.Sessions[i].Stages[j].State = "pending"
		}
	}
	raw, err := json.Marshal(o)
	if err != nil {
		return o, err
	}
	if _, err = tx.Exec(`INSERT INTO gaffer_outcomes(id,user_id,created_at,data) VALUES(?,?,?,?)`, o.ID, uid, o.CreatedAt, string(raw)); err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			// The id is a request ID asked for twice at once, or one another account used: the account's own
			// outcome under it is the answer to a repeat, and anything else is a conflict, not a database error.
			tx.Rollback()
			if mine, gerr := s.GafferOutcomeFor(uid, o.ID); gerr == nil {
				return mine, nil
			}
			return o, ErrGafferConflict
		}
		return o, err
	}
	// Approving the plan is where the person allows the outcome's provider its
	// sessions' text and code. A stage start never allows them again by itself.
	if _, err = tx.Exec(`UPDATE gaffer_providers SET allow_sessions=1,allow_code=1,revision=revision+1,updated_at=? WHERE user_id=? AND id=? AND (allow_sessions=0 OR allow_code=0)`, now(), uid, o.ProviderID); err != nil {
		return o, err
	}
	// Only an outcome with nothing still moving is dropped: one whose pipelines
	// are followed or waiting for a merge decision is kept however old it is.
	const dropped = `gaffer_outcomes WHERE user_id=? AND json_extract(data,'$.state')!='starting'
 AND NOT EXISTS(SELECT 1 FROM json_each(gaffer_outcomes.data,'$.sessions') WHERE json_extract(value,'$.state') IN('following','starting','advancing','waiting','delivery_review','ready_to_merge'))
 AND id NOT IN(SELECT id FROM gaffer_outcomes WHERE user_id=? ORDER BY created_at DESC,id DESC LIMIT ?)`
	// Its GitHub issue was started, so it does not come back as a new one: it is hidden, and the person can bring it back.
	// One that is not listed now, its label off, is kept hidden too, for when it is listed again.
	if _, err = tx.Exec(`INSERT INTO github_issues(user_id,repo,number,label,title,author,issue_updated_at,listed,hidden)
 SELECT ?,json_extract(data,'$.issue.repo'),json_extract(data,'$.issue.number'),'','','',0,0,1 FROM `+dropped+` AND json_extract(data,'$.issue.number')>0
 ON CONFLICT(user_id,repo,number) DO UPDATE SET hidden=1`, uid, uid, uid, MaxGafferOutcomes); err != nil {
		return o, err
	}
	if _, err = tx.Exec(`DELETE FROM `+dropped, uid, uid, MaxGafferOutcomes); err != nil {
		return o, err
	}
	if err = pruneFactoryGoals(tx, uid); err != nil {
		return o, err
	}
	return o, tx.Commit()
}

func (s *Store) GafferOutcomeFor(uid int64, id string) (GafferOutcome, error) {
	var raw string
	err := s.db.QueryRow(`SELECT data FROM gaffer_outcomes WHERE user_id=? AND id=?`, uid, id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return GafferOutcome{}, ErrNotFound
	}
	if err != nil {
		return GafferOutcome{}, err
	}
	return scanOutcome(uid, raw)
}

func (s *Store) GafferOutcomesFor(uid int64) ([]GafferOutcome, error) {
	rows, err := s.db.Query(`SELECT data FROM gaffer_outcomes WHERE user_id=? ORDER BY created_at DESC,id DESC LIMIT ?`, uid, 2*MaxGafferOutcomes)
	if err != nil {
		return nil, err
	}
	return scanOutcomes(uid, rows)
}

func scanOutcomes(uid int64, rows *sql.Rows) ([]GafferOutcome, error) {
	defer rows.Close()
	out := []GafferOutcome{}
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		o, err := scanOutcome(uid, raw)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// GafferOutcomesOnFor reads every outcome of the account on one machine,
// however old: what works there is counted from it.
func (s *Store) GafferOutcomesOnFor(uid int64, agentID string) ([]GafferOutcome, error) {
	rows, err := s.db.Query(`SELECT data FROM gaffer_outcomes WHERE user_id=? AND json_extract(data,'$.agentId')=?`, uid, agentID)
	if err != nil {
		return nil, err
	}
	return scanOutcomes(uid, rows)
}

// GafferCrewTier is the agent, model and effort that does stages of one tier.
// An empty Tool means the tier is not set: such a stage is done by the
// outcome's own agent.
type GafferCrewTier struct {
	Tool     string `json:"tool,omitempty"`
	Model    string `json:"model,omitempty"`
	Effort   string `json:"effort,omitempty"`
	Provider string `json:"provider,omitempty"`
	// Backup is who does the tier's stages when the first choice's plan is
	// running low and the backup has more left. Nil when none was chosen.
	Backup *GafferStageAgent `json:"backup,omitempty"`
	// More are further backups, tried in order after Backup.
	More []GafferStageAgent `json:"moreBackups,omitempty"`
}

// MaxGafferBackups is how many backups a tier or a stage can have.
const MaxGafferBackups = 3

// Spares lists a first backup and any further ones, in the order they are tried.
func Spares(first *GafferStageAgent, more []GafferStageAgent) []GafferStageAgent {
	if first == nil {
		return nil
	}
	return append([]GafferStageAgent{*first}, more...)
}

// GafferStageAgent is an agent, model and effort a stage can run on.
type GafferStageAgent struct {
	Tool     string `json:"tool"`
	Model    string `json:"model,omitempty"`
	Effort   string `json:"effort,omitempty"`
	Provider string `json:"provider,omitempty"`
}

// GafferCrew is a person's crew: who does light, standard and heavy stages.
// It is the account's default; an outcome may be approved with another.
type GafferCrew struct {
	Light    GafferCrewTier `json:"light"`
	Standard GafferCrewTier `json:"standard"`
	Heavy    GafferCrewTier `json:"heavy"`
	// BalanceBelow is the share of a plan, as a whole percentage, under which
	// a tier's stages start on its backup. Zero is reet's own default.
	BalanceBelow int `json:"balanceBelow,omitempty"`
	// GafferDecides is what the outcome dialog starts on for who takes an
	// outcome's decisions. It only sets where the dialog starts: each outcome
	// is still given to Gaffer, or not, by the person when they approve it,
	// and an outcome started any other way is never given to Gaffer by it.
	GafferDecides bool `json:"gafferDecides,omitempty"`
	// VerifySkills are the skills a verify stage runs with when neither its
	// pipeline nor its pathway chose any, by skill id.
	VerifySkills []string `json:"verifySkills,omitempty"`
	// AcceptDeliveriesMyself keeps every delivery's acceptance the person's:
	// Gaffer still sends work its verify stage found wanting back, but never
	// accepts a delivery for them.
	AcceptDeliveriesMyself bool `json:"acceptDeliveriesMyself,omitempty"`
	// PipelinesAtOnce is how many pipelines may work at once on one machine;
	// zero is no limit. The others wait for their turn.
	PipelinesAtOnce int   `json:"pipelinesAtOnce,omitempty"`
	UpdatedAt       int64 `json:"updatedAt,omitempty"`
}

// Saved reports whether the person has ever saved a crew.
func (c GafferCrew) Saved() bool { return c.UpdatedAt > 0 }

// Tier is the crew for a tier by name; the zero tier for any other name.
func (c GafferCrew) Tier(name string) GafferCrewTier {
	switch name {
	case "light":
		return c.Light
	case "standard":
		return c.Standard
	case "heavy":
		return c.Heavy
	}
	return GafferCrewTier{}
}

// GafferCrewFor returns the account's saved crew, or an empty one.
func (s *Store) GafferCrewFor(uid int64) (GafferCrew, error) {
	var raw string
	var at int64
	err := s.db.QueryRow(`SELECT data,updated_at FROM gaffer_crew WHERE user_id=?`, uid).Scan(&raw, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return GafferCrew{}, nil
	}
	if err != nil {
		return GafferCrew{}, err
	}
	var crew GafferCrew
	if err = json.Unmarshal([]byte(raw), &crew); err != nil {
		return GafferCrew{}, err
	}
	crew.UpdatedAt = at
	return crew, nil
}

// SetGafferCrewFor replaces the account's crew.
func (s *Store) SetGafferCrewFor(uid int64, crew GafferCrew) (GafferCrew, error) {
	crew.UpdatedAt = now()
	raw, err := json.Marshal(crew)
	if err != nil {
		return crew, err
	}
	_, err = s.db.Exec(`INSERT INTO gaffer_crew(user_id,updated_at,data) VALUES(?,?,?) ON CONFLICT(user_id) DO UPDATE SET updated_at=excluded.updated_at,data=excluded.data`, uid, crew.UpdatedAt, string(raw))
	return crew, err
}

// Kept apart from the crew, so saving the crew never resumes the queue and
// pausing never counts as having saved a crew.
func gafferQueuePausedKey(uid int64) string {
	return "gaffer_queue_paused_" + strconv.FormatInt(uid, 10)
}

// GafferQueuePausedFor reports whether the account's Factory queue is paused.
func (s *Store) GafferQueuePausedFor(uid int64) (bool, error) {
	value, err := s.GetSetting(gafferQueuePausedKey(uid))
	return value == "1", err
}

// SetGafferQueuePausedFor pauses the account's Factory queue, or resumes it.
func (s *Store) SetGafferQueuePausedFor(uid int64, paused bool) error {
	value := ""
	if paused {
		value = "1"
	}
	return s.SetSetting(gafferQueuePausedKey(uid), value)
}

// ValidGafferOutcomeID reports whether id has the form of an outcome's id.
func ValidGafferOutcomeID(id string) bool { return validGafferID(id) }

// GafferWorkDirInUseFor reports whether any pipeline that is not finished, in
// any of the account's outcomes that is not archived, works in dir. It reads
// every outcome, not only the ones the list shows.
func (s *Store) GafferWorkDirInUseFor(uid int64, dir string) (bool, error) {
	var used bool
	err := s.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM gaffer_outcomes o, json_each(o.data,'$.sessions') piece
 WHERE o.user_id=? AND COALESCE(json_extract(o.data,'$.archivedAt'),0)=0
 AND json_extract(piece.value,'$.workDir')=? AND json_extract(piece.value,'$.state')!='done')`, uid, dir).Scan(&used)
	return used, err
}

// GafferWorkDirsInUseFor lists the folders that pipelines which are not
// finished, in outcomes that are not archived, work in.
func (s *Store) GafferWorkDirsInUseFor(uid int64) ([]string, error) {
	rows, err := s.db.Query(`SELECT DISTINCT json_extract(piece.value,'$.workDir') FROM gaffer_outcomes o, json_each(o.data,'$.sessions') piece
 WHERE o.user_id=? AND COALESCE(json_extract(o.data,'$.archivedAt'),0)=0
 AND COALESCE(json_extract(piece.value,'$.workDir'),'')!='' AND json_extract(piece.value,'$.state')!='done'`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var dir string
		if err = rows.Scan(&dir); err != nil {
			return nil, err
		}
		out = append(out, dir)
	}
	return out, rows.Err()
}

// DeleteGafferOutcomeFor removes one outcome record when it is still at
// revision and finished. Its sessions and pull requests are not touched.
func (s *Store) DeleteGafferOutcomeFor(uid int64, id string, revision int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var raw string
	err = tx.QueryRow(`SELECT data FROM gaffer_outcomes WHERE user_id=? AND id=?`, uid, id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	o, err := scanOutcome(uid, raw)
	if err != nil {
		return err
	}
	if o.Revision != revision {
		return ErrGafferOutcomeBusy
	}
	if !o.Finished() {
		return ErrGafferOutcomeActive
	}
	if _, err = tx.Exec(`DELETE FROM gaffer_outcomes WHERE user_id=? AND id=?`, uid, id); err != nil {
		return err
	}
	if err = pruneFactoryGoals(tx, uid); err != nil {
		return err
	}
	return tx.Commit()
}

// gafferOutcomesWhere reads every account's live outcomes that match where (SQL written here, never taken from a
// request), oldest first. It reads beside the writer, and only what the live index holds.
func (s *Store) gafferOutcomesWhere(where string) ([]GafferOutcome, error) {
	rows, err := s.read.Query(`SELECT user_id,data FROM gaffer_outcomes WHERE live=1 AND (` + where + `) ORDER BY created_at,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []GafferOutcome
	for rows.Next() {
		var uid int64
		var raw string
		if err = rows.Scan(&uid, &raw); err != nil {
			return nil, err
		}
		o, err := scanOutcome(uid, raw)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

const (
	outcomeNotArchived = `COALESCE(json_extract(data,'$.archivedAt'),0)=0`
	// A pipeline that is following a session is the only one the controller has decisions or a backup to take for.
	outcomeHasFollowed = `EXISTS(SELECT 1 FROM json_each(gaffer_outcomes.data,'$.sessions') WHERE json_extract(value,'$.state')='following')`
)

// StartingGafferOutcomes lists every account's outcomes the controller still
// has work for, oldest first.
func (s *Store) StartingGafferOutcomes() ([]GafferOutcome, error) {
	return s.gafferOutcomesWhere(`json_extract(data,'$.state')='starting'`)
}

// FollowedGafferOutcomes lists every account's outcomes that have a pipeline
// following a session, oldest first. The controller checks each such session
// still exists.
func (s *Store) FollowedGafferOutcomes() ([]GafferOutcome, error) {
	return s.gafferOutcomesWhere(`EXISTS(SELECT 1 FROM json_each(gaffer_outcomes.data,'$.sessions') WHERE json_extract(value,'$.state')='following' AND json_extract(value,'$.sessionId')<>'')`)
}

// ReadyGafferOutcomes lists every account's outcomes with a pipeline that
// waits for the person to approve its merge, oldest first.
func (s *Store) ReadyGafferOutcomes() ([]GafferOutcome, error) {
	return s.gafferOutcomesWhere(outcomeNotArchived + ` AND EXISTS(SELECT 1 FROM json_each(gaffer_outcomes.data,'$.sessions') WHERE json_extract(value,'$.state')='ready_to_merge')`)
}

// UndecidedGafferOutcomes lists every account's outcomes, not archived, with a
// delivery that is still Gaffer's to decide.
func (s *Store) UndecidedGafferOutcomes() ([]GafferOutcome, error) {
	return s.gafferOutcomesWhere(outcomeNotArchived + ` AND EXISTS(SELECT 1 FROM json_each(gaffer_outcomes.data,'$.sessions') WHERE json_extract(value,'$.state')='delivery_review' AND json_extract(value,'$.gafferUntil')>0)`)
}

// RetiredGafferOutcomes lists every account's outcomes, not archived, with a
// pipeline that has left sessions behind and is followed, waits for the
// person or is done: a session it left may still run.
func (s *Store) RetiredGafferOutcomes() ([]GafferOutcome, error) {
	return s.gafferOutcomesWhere(outcomeNotArchived + ` AND EXISTS(SELECT 1 FROM json_each(gaffer_outcomes.data,'$.sessions') WHERE json_extract(value,'$.state') IN ('following','delivery_review','ready_to_merge','done') AND json_array_length(value,'$.retired')>0)`)
}

// AutomatedGafferOutcomes lists the outcomes whose owner gave Gaffer the
// decisions, for the outcome or a stage of it, that are neither stopped nor archived and have a pipeline it can
// still decide for.
func (s *Store) AutomatedGafferOutcomes() ([]GafferOutcome, error) {
	return s.gafferOutcomesWhere(`(json_extract(data,'$.automation') OR data LIKE '%"stageMode":"yolo"%') AND json_extract(data,'$.state')!='stopped' AND ` + outcomeNotArchived + ` AND ` + outcomeHasFollowed)
}

// BackedGafferOutcomes lists the outcomes that are neither stopped nor
// archived and have a followed stage with a backup.
func (s *Store) BackedGafferOutcomes() ([]GafferOutcome, error) {
	return s.gafferOutcomesWhere(`data LIKE '%"backup":{%' AND json_extract(data,'$.state')!='stopped' AND ` + outcomeNotArchived + ` AND ` + outcomeHasFollowed)
}

// AutoReportGafferOutcomes lists the outcomes whose owner asked for reports
// without being asked, that were not stopped and are not put away.
func (s *Store) AutoReportGafferOutcomes() ([]GafferOutcome, error) {
	return s.gafferOutcomesWhere(`json_extract(data,'$.autoReport') AND json_extract(data,'$.state')!='stopped' AND ` + outcomeNotArchived)
}

// UpdateGafferOutcomeFor applies change to the saved outcome when it is still
// at revision. change reports false to leave it as it is. The person's stop
// and the controller's progress both go through here, so neither overwrites
// the other.
func (s *Store) UpdateGafferOutcomeFor(uid int64, id string, revision int64, change func(*GafferOutcome) bool) (GafferOutcome, error) {
	return s.updateGafferOutcomeFor(uid, id, revision, func(_ *sql.Tx, o *GafferOutcome) (bool, error) {
		return change(o), nil
	})
}

// ReplaceGafferOutcomeWorkerFor retires the stopped goal and queues its replacement in one transaction.
func (s *Store) ReplaceGafferOutcomeWorkerFor(uid int64, id string, revision int64, session, conversation, note string, change func(*GafferOutcome) bool) (GafferOutcome, error) {
	return s.updateGafferOutcomeFor(uid, id, revision, func(tx *sql.Tx, o *GafferOutcome) (bool, error) {
		if !change(o) {
			return false, ErrGafferOutcomeBusy
		}
		g, err := goalRow(tx, uid, conversation)
		if err != nil {
			return false, err
		}
		status, err := gafferWorkerStatus(tx, uid, session)
		if err != nil {
			return false, err
		}
		if g.SessionID != session || g.State != "needs_user" || g.WaitingOnWorker || g.ActiveTurnID != "" || !status.UsageLimited() {
			return false, ErrGafferOutcomeBusy
		}
		if err = removeGoalQueue(tx, g); err != nil {
			return false, err
		}
		g.State, g.Note, g.NextAt, g.Advice = "stopped", note, 0, nil
		return true, saveGoal(tx, g)
	})
}

func (s *Store) updateGafferOutcomeFor(uid int64, id string, revision int64, change func(*sql.Tx, *GafferOutcome) (bool, error)) (GafferOutcome, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return GafferOutcome{}, err
	}
	defer tx.Rollback()
	var raw string
	err = tx.QueryRow(`SELECT data FROM gaffer_outcomes WHERE user_id=? AND id=?`, uid, id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return GafferOutcome{}, ErrNotFound
	}
	if err != nil {
		return GafferOutcome{}, err
	}
	o, err := scanOutcome(uid, raw)
	if err != nil {
		return o, err
	}
	if o.Revision != revision {
		return o, ErrGafferOutcomeBusy
	}
	if changed, err := change(tx, &o); err != nil || !changed {
		return o, err
	}
	o.Revision++
	o.UpdatedAt = now()
	o.ControllerName, o.ControllerClient = "", "" // a view's fields, so a change that copies a view in saves none of them
	for i := range o.Sessions {
		o.Sessions[i].settleSteps(o.State == "stopped", o.UpdatedAt)
		// A pipeline waits on its controller only while it follows the stage that stopped: whoever moved it on, sent it
		// back or tried it again ended the wait, and its next stop is a new one.
		if o.Sessions[i].State != "following" {
			o.Sessions[i].ControllerWait, o.Sessions[i].ControllerNote = 0, ""
		}
		// A place is held only by a pipeline the controller has in hand.
		switch o.Sessions[i].State {
		case "waiting", "starting", "advancing", "following":
			if o.State != "stopped" {
				continue
			}
		}
		o.Sessions[i].Place = ""
	}
	next, err := json.Marshal(o)
	if err != nil {
		return o, err
	}
	if _, err = tx.Exec(`UPDATE gaffer_outcomes SET data=?,live=? WHERE user_id=? AND id=?`, string(next), o.live(), uid, id); err != nil {
		return o, err
	}
	return o, tx.Commit()
}

// SaveGafferVMStepsFor saves how far a pipeline's microVM is, only while its outcome is "starting", the pipeline is
// "waiting" or "starting", and the VM is "preparing" or "waiting". A VM is "waiting" when the pipeline was stopped and
// tried again while the VM was being made, and this makes it "preparing" again. It leaves the revision alone: a step
// changes nothing that a person decides on, and their buttons send the revision they saw.
func (s *Store) SaveGafferVMStepsFor(uid int64, id, key string, vm GafferPipelineVM) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var raw string
	err = tx.QueryRow(`SELECT data FROM gaffer_outcomes WHERE user_id=? AND id=? AND json_extract(data,'$.state')='starting'`, uid, id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	o, err := scanOutcome(uid, raw)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(o.Sessions, func(p GafferOutcomeSession) bool {
		return p.Key == key && (p.State == "waiting" || p.State == "starting") && p.VM != nil && (p.VM.State == "preparing" || p.VM.State == "waiting")
	})
	if i < 0 {
		return nil
	}
	have := o.Sessions[i].VM
	have.State, have.Repo, have.Steps = "preparing", vm.Repo, vm.Steps
	next, err := json.Marshal(o)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(`UPDATE gaffer_outcomes SET data=? WHERE user_id=? AND id=?`, string(next), uid, id); err != nil {
		return err
	}
	return tx.Commit()
}

// LinkTerminalSessionProjectFor records that a session belongs to a folder
// project. It is for a later pipeline stage, which starts inside the worktree
// its first stage was given: the session's folder must be the project's own
// folder, or the worktree of a session already listed under that project, on
// the project's machine. A session already listed there is left as it is.
func (s *Store) LinkTerminalSessionProjectFor(uid int64, sessionID, projectID string) error {
	res, err := s.db.Exec(`UPDATE terminal_sessions SET project_id=? WHERE id=? AND user_id=? AND (project_id IS NULL OR project_id=?)
 AND EXISTS(SELECT 1 FROM folder_projects p WHERE p.id=? AND p.user_id=? AND p.host=terminal_sessions.agent_id
  AND (terminal_sessions.dir=p.dir OR EXISTS(SELECT 1 FROM terminal_sessions f WHERE f.user_id=p.user_id AND f.agent_id=p.host
   AND f.project_id=p.id AND f.worktree_path<>'' AND f.worktree_path=terminal_sessions.dir)))`, projectID, sessionID, uid, projectID, projectID, uid)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// AgentTotals is everything the stage's agents have used: earlier attempts and this one.
func (st GafferOutcomeStage) AgentTotals() (in, out, cached int64) {
	return st.EarlierInputTokens + st.AgentInputTokens, st.EarlierOutputTokens + st.AgentOutputTokens, st.EarlierCachedTokens + st.AgentCachedTokens
}
