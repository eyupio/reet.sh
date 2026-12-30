package gaffer

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/skillbuddy"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// A controller-owned outcome. The person approves a plan in their browser;
// from then on the controller starts each planned session through the
// ordinary launch and puts it in Gaffer's care, whether or not that browser
// stays open. The person's approval of the plan is the confirmation for each
// session's access and goal, and is the only thing that can start a session:
// the model's plan is editable text until then.

// OutcomeLaunch is one approved session for the launch path to start.
type OutcomeLaunch struct {
	SkillScope                                                                       string
	AgentID, RequestID, Title, Tool, Model, Effort, Provider, Dir, ProjectID, Prompt string
	// LinkProjectID ties a later stage's session to the outcome's project in
	// the session list. It is not a project launch: no worktree is made for it.
	LinkProjectID string
	// Trust is the person's own confirmation, made when they approved the
	// plan, that this folder's plugins may run in the agent.
	Trust bool
	// Yolo is the person's own choice, confirmed when they approved the plan,
	// that the agent need not wait for approvals. The launch path checks the
	// account setting, the agent and the machine again at every start.
	Yolo bool
	// PullLatest is the person's answer for this outcome's fresh worktrees:
	// "yes" for GitHub's latest commit for the base, "no" for the machine's
	// copy, "" for the project's setting, then the account's.
	PullLatest string
	// Images are every uploaded path the person attached to the outcome, in
	// order. Every agent the outcome starts is given all of them, not only the
	// first. Older outcomes have none, which starts an agent as before.
	Images []string
	// InstalledSkills are the names of the stage's skills held by reference:
	// the worker is told to use the copy installed on its machine, so the
	// launch checks that the agent it starts reads one, and starts nothing
	// when it does not.
	InstalledSkills []string
}

// SessionStarter starts an approved session as its owner through the same
// checks as a launch from the browser. A repeated request ID
// answers the session that request already started. The error text is shown
// to the person.
type SessionStarter interface {
	StartOutcomeSession(ctx context.Context, uid int64, in OutcomeLaunch) (sessionID, workDir string, err error)
}

// SessionChoice is the agent, model and effort a running session is on, as
// its machine reports them.
type SessionChoice struct {
	Tool   string
	Model  string
	Effort string
}

// SessionChoiceReader asks a session's machine what the session is running.
// A launch carries the person's choice as a request; this is the read-back
// that says whether it took.
type SessionChoiceReader interface {
	OutcomeSessionChoice(ctx context.Context, uid int64, sessionID string) (SessionChoice, error)
}

// ErrLaunchUnknown marks a launch error that says nothing about whether a
// session was started: the machine could not be reached or did not answer.
// A refusal by the machine is not one. The controller keeps an unanswered
// launch's request until it gets an answer that is.
var ErrLaunchUnknown = errors.New("the launch could not be confirmed either way")

type launchUnknown struct{ message string }

func (e launchUnknown) Error() string        { return e.message }
func (e launchUnknown) Is(target error) bool { return target == ErrLaunchUnknown }

// LaunchUnknown is an error a SessionStarter returns when it could not reach
// the machine. Its text is shown to the person as it is.
func LaunchUnknown(message string) error { return launchUnknown{message} }

// ErrFolderUnknown is a session that runs in a worktree its machine has not
// named. The project's own folder is not that worktree, so nothing is taken up.
var ErrFolderUnknown = LaunchUnknown("That machine has not said which folder the session works in. If that stays so, end the session first.")

// ErrEffortNotOffered marks a launch the machine refused because the agent
// did not confirm the chosen effort for the model. Nothing was started and no
// prompt was sent, so the launch may be asked for again without the effort.
var ErrEffortNotOffered = errors.New("the agent did not confirm the chosen effort")

type effortNotOffered struct{ message string }

func (e effortNotOffered) Error() string        { return e.message }
func (e effortNotOffered) Is(target error) bool { return target == ErrEffortNotOffered }

// EffortNotOffered is the error a SessionStarter returns when the machine
// refused the start because the agent did not confirm the chosen effort. Its
// text is shown to the person as it is.
func EffortNotOffered(message string) error { return effortNotOffered{message} }

// SessionEnder ends a session the controller started for a pipeline, once
// the pipeline has finished with it. The session's history is kept.
type SessionEnder interface {
	EndOutcomeSession(ctx context.Context, uid int64, sessionID string) error
}

// leftBehind marks a session the controller ended for a pipeline as seen. The
// pipeline carries on elsewhere and its card says where it stands, so the
// session is not shown to the person as newly finished with something for
// them to do. The time is a little ahead because the machine's own report
// that the session ended can arrive after the request returns.
func (s *Service) leftBehind(uid int64, sessionID string) {
	_ = s.store.MarkSessionSeenFor(uid, sessionID, time.Now().Add(10*time.Minute).UnixMilli())
}

func (s *Service) SetSessionStarter(starter SessionStarter) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.starter = starter
}

type OutcomeInput struct {
	Objective string `json:"objective"`
	ProjectID string `json:"projectId"`
	Tool      string `json:"tool"`
	Model     string `json:"model"`
	// Effort is the outcome's own agent's thinking level, empty for its default.
	Effort   string `json:"effort"`
	Provider string `json:"provider"`
	Trust    bool   `json:"trust"`
	// Yolo starts every session of the outcome without approvals. It is the
	// person's choice only: no plan and no model can ask for it.
	Yolo bool `json:"yolo"`
	// PullLatest is the person's answer, for this outcome's first worktrees,
	// whether each starts from GitHub's latest commit for its base ("yes"),
	// this machine's copy ("no"), or whichever the project, then the account,
	// says (""). It changes nothing for a project that is not a repository.
	PullLatest string `json:"pullLatest"`
	// Images are the uploaded machine paths the person attached to the
	// outcome. They travel with every agent the outcome starts.
	Images     []string         `json:"images,omitempty"`
	Sessions   []OutcomeSession `json:"sessions"`
	MaxReviews int              `json:"maxReviews"`
	Hours      int              `json:"hours"`
	Confirmed  bool             `json:"confirmed"`
	// AutoMerge lets every pipeline of this outcome merge by itself once it is
	// green, unless a pipeline says otherwise. It is the person's own choice.
	AutoMerge bool `json:"autoMerge"`
	// YoloMerge is that the confirmation the person gave said YOLO covers
	// merging. A page loaded before it did sends Yolo and AutoMerge alone.
	YoloMerge bool `json:"yoloMerge"`
	// EachInVM has every pipeline work in a reet microVM of its own, made
	// when its first stage starts, instead of in the project's folder.
	EachInVM bool `json:"eachInVm"`
	// VMIfRoom has them work in microVMs when the plan fits and otherwise on the machine; EachInVM wins.
	VMIfRoom bool `json:"-"`
	// AutoReport has Gaffer report across the outcome by itself when a
	// pipeline finishes or stops. Each report is one model request, and it
	// only ever proposes.
	AutoReport bool `json:"autoReport"`
	// Automation gives Gaffer this outcome's decisions: what to do when a
	// stage stops. It is the person's choice only, and never covers a merge
	// or an agent's approval.
	Automation bool `json:"automation"`
	// ControllerID is the MCP connection that runs the outcome in Gaffer's
	// place. It excludes every setting that hands decisions to Gaffer.
	ControllerID int64 `json:"-"`
	// BalanceBelow is the share of a plan, as a whole percentage, under which
	// a stage starts on its backup. Zero takes the saved crew's, else reet's
	// default.
	BalanceBelow int `json:"balanceBelow"`
	// RequestID, when given, names this request: asking again under the same
	// one answers the outcome it already started instead of starting another.
	// It is for a client that may not hear back: the browser keeps one per
	// approval, so a second click after a lost answer is the same request.
	RequestID string `json:"requestId"`
	// Issue is the GitHub issue of the project's repository the person started
	// from. The repository is always the project's own.
	Issue *store.GafferIssue `json:"issue,omitempty"`
	// Template is the template version this plan was built from, set only by
	// a template launch and recorded on the outcome.
	Template *store.GafferTemplateRef `json:"-"`
	// Crew, set only by a template launch, is the crew the person chose for
	// it, in place of the saved one: a template's stages name no agent.
	Crew *TemplateCrew `json:"-"`
}

// MaxTierWhyBytes is the longest reason a stage's tier can carry.
const MaxTierWhyBytes = 300

// TierWhyFromWorkOrder marks a stage's tier reason as a work order's.
const TierWhyFromWorkOrder = "work-order"

// tierWhyFrom is a stage's reason source as it is kept: only with a reason,
// and only the one value there is besides Gaffer's own (empty).
func tierWhyFrom(from, why string) (string, bool) {
	if from != "" && from != TierWhyFromWorkOrder {
		return "", false
	}
	if why == "" {
		return "", true
	}
	return from, true
}

// OutcomeStageInput is one stage of a planned pipeline: what it is and which
// agent and model do it. A plan from Gaffer's provider carries the kind only.
type OutcomeStageInput struct {
	Kind  string `json:"kind"`
	Tool  string `json:"tool,omitempty"`
	Model string `json:"model,omitempty"`
	// Provider is the billing source a Cline stage starts on; empty is Cline's own choice.
	Provider string `json:"provider,omitempty"`
	// Effort is how hard the stage's agent thinks: empty for its own default.
	Effort string `json:"effort,omitempty"`
	// Tier is how demanding the stage is: light, standard or heavy. Empty
	// takes the default for its kind. TierWhy is Gaffer's reason for a tier it
	// assessed. A stage that names no agent is done by its tier's.
	Tier    string `json:"tier,omitempty"`
	TierWhy string `json:"tierWhy,omitempty"`
	// TierWhyFrom is TierWhyFromWorkOrder where TierWhy is a work order's
	// reason rather than Gaffer's, and empty otherwise.
	TierWhyFrom string `json:"tierWhyFrom,omitempty"`
	// Backup is the person's second choice for the stage, used when the
	// first choice's plan is running low and the backup's has more left.
	Backup *store.GafferStageAgent `json:"backup,omitempty"`
	// More are further backups, tried in order after Backup.
	More []store.GafferStageAgent `json:"moreBackups,omitempty"`
	// Part and Brief make this entry one part of a split stage: its short
	// name and what it is to do. Entries of one kind that carry a part sit
	// together and run in order, each on its own tier's agent.
	Part  string `json:"part,omitempty"`
	Brief string `json:"brief,omitempty"`
	// SkillIDs, when non-nil, is the exact list of skill IDs the person chose
	// for this stage in the plan review. An empty non-nil list means no skills
	// (overriding pins, tags and crew verify skills); nil leaves the stage to
	// automatic skill resolution.
	SkillIDs *[]string `json:"skills,omitempty"`
	// Skills are the skill guidance loaded for the stage. No request body sets
	// them directly; the API loads SkillIDs or pathway/template/automatic skills.
	Skills []skillbuddy.Skill `json:"-"`
	// Name and Prompt are a custom stage's name and work, or a built-in
	// stage's extra instructions. Only a pathway sets them.
	Name   string `json:"-"`
	Prompt string `json:"-"`
}

// MaxStageParts is how many parts one stage can be split into, and
// MaxPipelineStages how many stage entries a pipeline can have in all.
const (
	MaxStageParts     = 4
	MaxPipelineStages = 16
	maxPartBriefBytes = 1200
)

// partTitle names the session of one part of a split stage: the pipeline,
// the stage and the part, within the protocol's limit for a session title
// whatever the lengths of the three. The pipeline's name gives way first.
func partTitle(pipeline, kind, part string) string {
	clip := func(text string, max int) string {
		runes := []rune(text)
		if len(runes) <= max {
			return text
		}
		if max < 1 {
			return ""
		}
		return strings.TrimSpace(string(runes[:max-1])) + "…"
	}
	tail := " · " + kind + ": " + clip(part, 30)
	return clip(pipeline, terminalproto.MaxTitleRunes-len([]rune(tail))) + tail
}

// stageTakesParts reports whether a kind of stage can be split. The pull
// request, its babysitting and the merge are each one thing.
func stageTakesParts(kind string) bool {
	switch kind {
	case "plan", "design", "code", "review", "test":
		return true
	}
	return false
}

// WithVerifyStage gives a pipeline with criteria its verify stage, after the
// work and before a closing merge, unless its plan or pathway placed one. A
// pipeline whose only stage is the merge gets none: it is refused for its
// criteria instead.
func WithVerifyStage(stages []OutcomeStageInput, criteria bool) []OutcomeStageInput {
	if !criteria || slices.ContainsFunc(stages, func(st OutcomeStageInput) bool { return st.Kind == "verify" }) {
		return stages
	}
	at := len(stages)
	if at > 0 && stages[at-1].Kind == "merge" {
		at--
	}
	if at == 0 {
		return stages
	}
	return slices.Insert(slices.Clone(stages), at, OutcomeStageInput{Kind: "verify"})
}

// StageTiers are how demanding a stage can be judged to be, lightest first.
var StageTiers = []string{"light", "standard", "heavy"}

func validStageTier(tier string) bool {
	return tier == "light" || tier == "standard" || tier == "heavy"
}

// DefaultStageTier is the tier a stage has until someone says otherwise:
// thinking stages are heavy, building ones standard and shipping ones light.
func DefaultStageTier(kind string) string {
	switch kind {
	case "plan", "design", "review", "verify":
		// Verify is on the tier above code's, so by default it is not the
		// agent that did the work checking its own (see verifiedIndependently).
		return "heavy"
	case "code", "test", "custom":
		return "standard"
	}
	return "light"
}

// StageAgent is the agent a stage will start with, as a start settles it:
// the stage's own, else its tier's (its kind's default tier when it names
// none) from crew, else the outcome's tool. A caller judging what that agent
// can read before the start asks this rather than the stage's Tool, which is
// empty for a stage that takes its agent from the crew.
func StageAgent(stage OutcomeStageInput, crew store.GafferCrew, tool string) string {
	if stage.Tool != "" {
		return stage.Tool
	}
	tier := stage.Tier
	if tier == "" {
		tier = DefaultStageTier(stage.Kind)
	}
	if member := crew.Tier(tier); member.Tool != "" {
		return member.Tool
	}
	return tool
}

// StageKinds is the order a pipeline runs in. A pipeline may leave stages
// out, never reorder them.
// StageKinds is the canonical skillbuddy stage list, kept as an alias for
// callers that still name it here.
var StageKinds = skillbuddy.Stages

var stageWork = map[string]string{
	"plan":    "Plan this piece of work: read the relevant code, then write a short implementation plan in the session with the files to change, the approach and the risks. Change no code yet.",
	"design":  "Settle the design for this piece: interfaces, data shapes, error cases and how it will be tested. Record the decisions in the session. Do not implement yet.",
	"code":    "Implement this piece of work with tests, following the plan and design already agreed in this branch or handover. Commit as you go.",
	"review":  "Review the changes on this branch as a critical second pair of eyes: correctness, security, missing tests and needless complexity. Fix what is clearly wrong and commit it; list anything that needs a decision.",
	"test":    "Run the project's full checks and tests for this branch. Fix failures this work caused, and report any that look unrelated.",
	"pr":      "Raise a pull request for this branch with an accurate title and description of what changed and how it was checked.",
	"babysit": "Look after the pull request until it is ready: fix failing checks, answer and address review comments, and resolve conflicts with the base branch.",
	"verify":  "Check the finished work against each acceptance criterion below, as someone who did not write it. Change nothing: no edits, no commits. For each criterion, by its number, say passed, needs work or cannot check, and what you looked at: a file and line, a command and its output, or a check by name.",
	"merge":   "Merge the pull request, but only once every check passes, no review thread is open and there are no conflicts. If any of those is not true, fix it first or bring it back to me.",
}

func stageIndex(kind string) int {
	for i, k := range StageKinds {
		if k == kind {
			return i
		}
	}
	return -1
}

// StageGoal is the saved goal for one stage of a pipeline. Every stage but
// merge ends "Do not merge."
func StageGoal(objective, title string, stage store.GafferOutcomeStage) string {
	kind, work := stage.Kind, stageWork[stage.Kind]
	head := "Outcome: " + clipBytes(objective, outcomeLineBytes) + "\nThis session’s part: " + clipBytes(title, 240) + "\nStage: " + stage.Label() + "\n"
	tail := " Stay inside this stage and this part of the outcome. Bring scope changes and decisions back to me."
	if kind != "merge" {
		// Merging is the merge stage's work, decided by the pipeline's own
		// merge setting when it gets there. Said this way so a review does not
		// read the setting as a conflict with this stage.
		tail += " Nothing is merged in this stage."
	}
	if kind == CustomStage {
		// The prompt takes what the goal has left, so the store never refuses it.
		work = clipBytes(stage.Prompt, min(1200, store.MaxGafferGoalBytes-len(head)-len(tail)))
	}
	return head + work + tail
}

// stageDeliverable is what a stage must leave behind before it is done, said
// to the working agent so it knows when to stop.
var stageDeliverable = map[string]string{
	"plan":    "the written plan, as text in this session",
	"design":  "the design decisions, as text in this session",
	"code":    "the implementation and its tests, committed on this branch",
	"review":  "the review's findings, with what you fixed committed",
	"test":    "the checks and tests run, with their results reported",
	"pr":      "the pull request raised, with its link",
	"babysit": "a pull request with passing checks, no open review thread and no conflict",
	"verify":  "a verdict for every acceptance criterion, each with what you looked at, as text in this session",
	"merge":   "the pull request merged",
	"custom":  "what this stage’s instructions ask for",
}

// stagePrompt is what the working agent is told at the start of a stage. The
// stage and its boundary come first and last: an agent given the whole brief
// first and its stage as a footnote did the whole job in the plan stage.
func stagePrompt(o store.GafferOutcome, item store.GafferOutcomeSession, n int) (string, bool) {
	stage := item.Stages[n]
	var later []string
	for _, next := range item.Stages[n+1:] {
		later = append(later, next.Label())
	}
	text := "You are doing ONE stage of a staged piece of work: the " + stage.Kind + " stage. " + stageWork[stage.Kind]
	if stage.Kind == CustomStage {
		text = "You are doing ONE stage of a staged piece of work: the “" + stage.Label() + "” stage. " + stage.Prompt
	} else if stage.Prompt != "" {
		text += "\n\nExtra instructions for this stage:\n" + stage.Prompt
	}
	if stage.Part != "" {
		// A split stage: this session does one named part of it and no other.
		var others []string
		for i, other := range item.Stages {
			if i != n && other.Kind == stage.Kind && other.Part != "" {
				others = append(others, other.Part)
			}
		}
		text = "You are doing ONE PART of one stage of a staged piece of work: the “" + stage.Part + "” part of the " + stage.Kind + " stage. " + stageWork[stage.Kind] + "\n\nThis part: " + stage.Brief
		if len(others) > 0 {
			text += "\nThe other parts of this stage (" + strings.Join(others, ", ") + ") are done separately, in sessions of their own: do not do their work."
		}
	}
	// The handover is the one part that is clipped to fit: it shares the room
	// left with the brief. Its lead-in is kept with it.
	handoverLead, handover := "", ""
	if n > 0 {
		text += "\n\nThe work is already under way in this folder and branch."
		for i := n - 1; i >= 0; i-- {
			if item.Stages[i].Summary != "" {
				from := "the " + item.Stages[i].Label() + " stage"
				if item.Stages[i].Part != "" {
					from = "the “" + item.Stages[i].Part + "” part of " + from
				}
				handoverLead, handover = " Handover from "+from+": ", item.Stages[i].Summary
				break
			}
		}
	}
	sentBack := stage.SentBack
	// after is what follows the handover: the sent-back and usage-limit
	// sentences and the guidance, which is sent whole or not at all.
	after := func() string {
		var t string
		if sentBack != "" {
			t += "\n\nThis stage is being done again: the work was sent back to it. Why: " + sentBack + " Work in the same folder and branch, keep what is sound, and put right what was sent back."
		}
		if stage.UsageFailover {
			t += "\n\nThe previous worker reached its usage limit. Inspect the existing changes and commits in this folder and branch, keep useful work, and finish this stage."
		}
		for _, sk := range stage.SkillGuidance {
			t += "\n\n" + skillbuddy.Prompt(sk)
		}
		return t + "\n\nThe whole piece of work, for context only. Do not carry out the parts that belong to other stages:\n"
	}
	brief := item.Prompt
	// What follows the brief is the stage's boundary, which the agent must
	// read last; it is built apart so that a long prompt loses brief, not it.
	// The criteria the person will review against are kept with the boundary:
	// a long handover gives way to them, never the other way round.
	end := criteriaPrompt(item.Criteria)
	if stage.Part != "" {
		end += "\n\nThis part is finished when you have left, for this part only, " + stageDeliverable[stage.Kind] + ". Then stop and say so in one short message."
	} else {
		end += "\n\nThis stage is finished when you have left " + stageDeliverable[stage.Kind] + ". Then stop and say so in one short message."
	}
	if stage.Kind == "pr" && o.Issue != nil {
		end += issueLink(*o.Issue, len(o.Sessions) == 1)
	}
	if len(later) > 0 {
		// Named once each: the later parts of this stage are the same kind.
		var names []string
		for _, label := range later {
			if label != stage.Label() && (len(names) == 0 || names[len(names)-1] != label) {
				names = append(names, label)
			}
		}
		if len(names) > 0 {
			end += " The later stages (" + strings.Join(names, ", ") + ") are done separately, after this one is checked: do not start them."
		}
	}
	if stage.Kind != "merge" {
		end += " Do not merge."
	} else if commit := acceptedCommit(item); commit != "" {
		end += pinnedMerge(commit)
	}
	// The launch appends the outcome's images after this prompt. Reserve room
	// for that line now so the boundary is not lost to it and the combined
	// prompt stays within what the machine accepts.
	imageRoom := len(outcomeImagesSuffix("x", o.Images))
	tail := after()
	fixed := func() int {
		n := len(text) + len(tail) + len(end) + imageRoom + 2*len("…")
		if handover != "" {
			n += len(handoverLead)
		}
		return n
	}
	if fixed() > MaxOutcomePromptBytes && sentBack != "" {
		sentBack = clipBytes(sentBack, 400)
		tail = after()
	}
	if fixed() > MaxOutcomePromptBytes {
		return "", false
	}
	// The handover and the brief share what is left: each is clipped to the
	// larger of half the room and what the other leaves, so a short one is
	// kept whole and neither starves the other.
	room := MaxOutcomePromptBytes - fixed()
	handoverRoom, briefRoom := max(room/2, room-len(brief)), max(room/2, room-len(handover))
	if handover != "" {
		text += handoverLead + clipTo(handover, handoverRoom)
	}
	text += tail
	base := text + clipTo(brief, briefRoom) + end
	return base + outcomeImagesSuffix(base, o.Images), true
}

// issueLink has the pull request name the issue the outcome was started from.
// It closes the issue when merged only if it is the outcome's one pipeline: the
// first of several would close an issue that is half done. The repository is
// named, so a pull request raised on another one never closes its own #N.
func issueLink(issue store.GafferIssue, only bool) string {
	name := issue.Repo + "#" + strconv.Itoa(issue.Number)
	if only {
		return "\n\nThis work was started from GitHub issue " + name + ". Put “Closes " + name + "” on a line of its own in the pull request's description. Write nothing on the issue itself."
	}
	return "\n\nThis work is one of several pipelines for GitHub issue " + name + ". Put “For " + name + "” on a line of its own in the pull request's description, and never “Closes”, “Fixes” or “Resolves” before it: merging this one must not close the issue. Write nothing on the issue itself."
}

// clipTo cuts text to at most limit bytes on a character boundary, marking
// the cut with "…".
func clipTo(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	cut := limit - len("…")
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:max(cut, 0)] + "…"
}

const (
	outcomeLineBytes  = 600
	outcomeFollowWait = 60 * time.Second
)

// outcomeStartWait is how long one launch is waited for. outcomeResumeWait is
// how long after a controller start a launch waits for its machine to
// reconnect, as a resumed project run does.
var (
	outcomeStartWait   = 90 * time.Second
	outcomeFollowEvery = 2 * time.Second
	outcomeResumeWait  = 2 * time.Minute
)

// resumeUntil is, on the outcome supervisor's context, when outcomeResumeWait ends.
type resumeUntil struct{}

func clipBytes(text string, limit int) string {
	text = strings.Join(strings.Fields(text), " ")
	if len(text) <= limit {
		return text
	}
	cut := limit - len("…")
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return strings.TrimSpace(text[:cut]) + "…"
}

// OutcomeGoal is the saved goal of one session of an outcome. Its first line
// names the outcome and it always ends "Do not merge."
func OutcomeGoal(objective, title string) string {
	return "Outcome: " + clipBytes(objective, outcomeLineBytes) + "\nThis session’s part: " + clipBytes(title, 240) + "\nKeep this session moving on its part of the outcome and nothing beyond it. Make sure a pull request is raised and its description is accurate, fix failing checks and resolve straightforward conflicts. Bring scope changes, decisions and anything that belongs to another session back to me. Do not merge."
}

func (s *Service) outcomesReady() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.goalRecoveryErr != nil || s.goalCancel == nil || s.starter == nil || s.worker == nil || (s.workerEnabled != nil && !s.workerEnabled()) {
		return ErrUnavailable
	}
	return nil
}

// CreateOutcome saves the plan the person approved and wakes the controller
// to start it. It starts nothing itself.
func (s *Service) CreateOutcome(uid int64, in OutcomeInput) (store.GafferOutcome, error) {
	o, replay, err := s.planOutcome(uid, in)
	if err != nil || replay {
		return o, err
	}
	o, err = s.store.CreateGafferOutcomeFor(uid, o)
	if err != nil {
		return o, err
	}
	s.wakeOutcomes()
	return o, nil
}

// DryRunOutcome is the outcome CreateOutcome would save for the same input, with
// every refusal it would make, and it saves nothing: no outcome, no request
// ID, no wake. The outcome it returns is not stored, so its stages say what
// each would run on and nothing has started.
func (s *Service) DryRunOutcome(uid int64, in OutcomeInput) (store.GafferOutcome, error) {
	in.RequestID = ""
	o, _, err := s.planOutcome(uid, in)
	return o, err
}

// planOutcome judges the plan and builds the outcome to save. replay is true
// when the request ID already started one: that outcome is the answer and
// nothing is to be saved.
func (s *Service) planOutcome(uid int64, in OutcomeInput) (o store.GafferOutcome, replay bool, err error) {
	if !s.Available() {
		return o, false, ErrUnavailable
	}
	if _, err := s.chatPrincipal(uid); err != nil {
		return o, false, err
	}
	if err := s.outcomesReady(); err != nil {
		return o, false, err
	}
	if !in.Confirmed {
		return o, false, invalid("outcome", "Review the plan and approve it before any session starts.")
	}
	objective := strings.TrimSpace(in.Objective)
	if objective == "" || len(objective) > MaxOutcomeObjectiveBytes || !store.ValidWorkerText(objective) {
		return o, false, invalid("objective", "Write the objective in up to 4,000 UTF-8 bytes of plain text.")
	}
	if !terminalproto.ReviewedChatTool(in.Tool) {
		return o, false, invalid("tool", "Choose an agent that can run a Gaffer chat.")
	}
	model := strings.TrimSpace(in.Model)
	if model != "" && !terminalproto.ValidModel(model) {
		return o, false, invalid("model", "Choose a model name this agent accepts, or leave it to the agent's default.")
	}
	effort := strings.TrimSpace(in.Effort)
	if effort != "" && (effort == "default" || !terminalproto.ValidModel(effort)) {
		return o, false, invalid("effort", "Choose an effort the agent offers, or leave it to the agent's default.")
	}
	providerSource := strings.TrimSpace(in.Provider)
	if providerSource != "" && (!terminalproto.ToolTakesProvider(in.Tool) || !terminalproto.ValidProvider(providerSource)) {
		return o, false, invalid("provider", "Choose a Cline billing source, or leave it to Cline’s own.")
	}
	if in.MaxReviews < 1 || in.MaxReviews > 48 || in.Hours < 1 || in.Hours > 168 {
		return o, false, invalid("goal", "Choose 1 to 48 reviews over 1 to 168 hours for each session.")
	}
	if len(in.Sessions) < 1 || len(in.Sessions) > store.MaxGafferOutcomeSessions {
		return o, false, invalid("sessions", "An outcome starts between 1 and 5 sessions.")
	}
	if !terminalproto.ValidACPPrompt("outcome", in.Images) {
		return o, false, invalid("images", "Attach up to "+strconv.Itoa(MaxOutcomeImages)+" uploaded images to an outcome.")
	}
	if in.ControllerID != 0 && (in.Automation || in.AutoReport || in.Yolo) {
		return o, false, invalid("controller", "An outcome run by an agent cannot also give decisions, reports or YOLO to Gaffer.")
	}
	project, err := s.store.FolderProjectFor(uid, in.ProjectID)
	if err != nil {
		return o, false, invalid("projectId", "Choose a project on this account.")
	}
	var provider store.GafferProvider
	rows, err := s.store.GafferProvidersFor(uid)
	if err != nil {
		return o, false, err
	}
	for _, row := range rows {
		if row.Default && row.Enabled {
			provider = row
		}
	}
	if provider.ID == "" {
		return o, false, invalid("provider", "Choose an enabled default Gaffer provider before giving Gaffer an outcome.")
	}
	id, err := newChatID()
	if err != nil {
		return o, false, err
	}
	if in.RequestID != "" {
		if !store.ValidGafferOutcomeID(in.RequestID) {
			return o, false, invalid("requestId", "A request ID is 32 lowercase hexadecimal characters.")
		}
		// Asked for before under this request: that outcome is the answer.
		if existing, err := s.store.GafferOutcomeFor(uid, in.RequestID); err == nil {
			return s.outcomeView(existing), true, nil
		}
		id = in.RequestID
	}
	crew, err := s.store.GafferCrewFor(uid)
	if err != nil {
		return o, false, err
	}
	if in.Crew != nil {
		crew.Light, crew.Standard, crew.Heavy = in.Crew.Light, in.Crew.Standard, in.Crew.Heavy
	}
	sessions, err := outcomePieces(in.Sessions, in.Tool, model, effort, providerSource, crew, in.AutoMerge, map[string]bool{}, 0)
	if err != nil {
		return o, false, err
	}
	if err = orderAfter(in.Sessions, sessions, nil); err != nil {
		return o, false, err
	}
	if err = s.presetStages(uid, project.Host, sessions); err != nil {
		return o, false, err
	}
	if in.Crew != nil {
		// Chosen by the outcome's own crew, not the account's: such stages keep their tier when sent back.
		for i := range sessions {
			for j := range sessions[i].Stages {
				sessions[i].Stages[j].FromCrew = false
			}
		}
	}
	if err = s.goalRoom(uid, len(sessions)); err != nil {
		return o, false, err
	}
	for _, piece := range sessions {
		if len(piece.Stages) == 0 && len(OutcomePromptImages(piece.Prompt, in.Images)) > MaxOutcomePromptBytes {
			return o, false, invalid("images", "The brief and its attached images must fit in "+strconv.Itoa(MaxOutcomePromptBytes)+" bytes together. Shorten the brief or attach fewer images.")
		}
	}
	if project.Isolation == store.IsolationVM {
		in.EachInVM = true // never on the machine itself, whoever asked
	}
	noRoom := "" // why a plan that takes microVMs where they fit is judged on the machine
	if in.EachInVM {
		if err = s.vmRoom(uid, project, sessions); err != nil {
			return o, false, err
		}
	} else if in.VMIfRoom {
		if full := s.vmRoom(uid, project, sessions); full != nil {
			noRoom = " These pipelines would run on the machine, not in reet microVMs: " + full.Error()
		} else {
			in.EachInVM = true
		}
	}
	for i := range sessions {
		sessions[i].Note = turnNote(in.EachInVM)
	}
	if !validBalanceBelow(in.BalanceBelow) {
		return o, false, invalid("balance", "Choose between 5 and 90 percent for when a backup takes over.")
	}
	balanceBelow := in.BalanceBelow
	if balanceBelow == 0 {
		balanceBelow = crew.BalanceBelow
	}
	// Trust and YOLO are judged on the agents that will run: a stage that
	// names none takes its tier's from the saved crew, and a stage may start
	// on its backup.
	if in.Trust && in.Tool != "opencode" && in.Tool != "antigravity" && !outcomeRunsOn(sessions, "opencode", "antigravity") {
		return o, false, invalid("trust", "Only OpenCode and Google Antigravity ask you to trust a folder's plugins.")
	}
	if !in.Trust && (in.Tool == "antigravity" || outcomeRunsOn(sessions, "antigravity")) {
		return o, false, invalid("trust", "Google Antigravity starts only in a folder whose hooks and customizations you have trusted. Approve this outcome on the Factory page with folder trust ticked, or choose another agent.")
	}
	if in.Yolo && !outcomeTakesYolo(in.Tool, sessions) {
		return o, false, invalid("yolo", "One of the chosen agents has no YOLO option reet can use.")
	}
	if in.Yolo {
		at := store.GafferOutcome{OwnerID: uid, AgentID: project.Host, ProjectID: project.ID, Dir: project.Dir, EachInVM: in.EachInVM}
		if why := s.yoloRefusal(at, store.GafferOutcomeSession{}, ". Choose Ask me under Approvals.", "nothing was started"); why != "" {
			return o, false, invalid("yolo", why)
		}
	}
	if !in.EachInVM {
		if err = s.agentsOnMachine(store.GafferOutcome{OwnerID: uid, AgentID: project.Host, Tool: in.Tool}, sessions, "Nothing was started."); err != nil {
			var refused *Invalid
			if noRoom != "" && errors.As(err, &refused) {
				err = invalid(refused.Field, refused.Message+noRoom)
			}
			return o, false, err
		}
	}
	if in.PullLatest != "" && in.PullLatest != "yes" && in.PullLatest != "no" {
		return o, false, invalid("pullLatest", "Choose GitHub's latest code, this machine's copy, or the project's default.")
	}
	for i := range sessions {
		sessions[i].YoloMergeOK = in.Yolo && in.YoloMerge && sessions[i].AutoMerge
	}
	o = store.GafferOutcome{ID: id, Objective: objective, AgentID: project.Host, ProjectID: project.ID, ProjectName: project.Name, Dir: project.Dir, Tool: in.Tool, Model: model, Effort: effort, Provider: providerSource, Trust: in.Trust, Yolo: in.Yolo, PullLatest: in.PullLatest, Images: append([]string(nil), in.Images...), Automation: in.Automation, ControllerID: in.ControllerID, EachInVM: in.EachInVM, BalanceBelow: balanceBelow, AutoReport: in.AutoReport, ProviderID: provider.ID, MaxReviews: in.MaxReviews, Hours: in.Hours, Sessions: sessions, UsedKeys: outcomeSessionKeys(sessions)}
	if in.Issue != nil {
		if in.Issue.Number < 1 || !strings.EqualFold(in.Issue.Repo, project.Repo()) {
			return o, false, invalid("issue", "That GitHub issue is not from this project's repository.")
		}
		title := strings.TrimSpace(in.Issue.Title)
		if !terminalproto.ValidIssueTitle(title) {
			return o, false, invalid("issue", "That GitHub issue's title is not valid.")
		}
		if len(in.Issue.Revision) > 64 || strings.Trim(in.Issue.Revision, "0123456789abcdef") != "" {
			return o, false, invalid("issue", "That GitHub issue's revision is not valid.")
		}
		o.Issue = &store.GafferIssue{Repo: project.Repo(), Number: in.Issue.Number, Title: title, Revision: in.Issue.Revision}
	}
	if in.Template != nil {
		o.TemplateID, o.TemplateVersion, o.TemplateName = in.Template.ID, in.Template.Version, in.Template.Name
	}
	return o, false, nil
}

// goalRoom refuses a plan of n more pipelines when Gaffer could not follow them
// all: each pipeline is followed by a goal of its own, and an account has room
// for MaxActiveGafferGoals of them.
func (s *Service) goalRoom(uid int64, n int) error {
	active, err := s.store.ActiveGafferGoalsFor(uid)
	if err != nil {
		return err
	}
	if active+n > store.MaxActiveGafferGoals {
		return invalid("sessions", "Gaffer follows at most "+strconv.Itoa(store.MaxActiveGafferGoals)+" sessions at once and "+strconv.Itoa(active)+" are active, so there is no room for "+strconv.Itoa(n)+" more. Stop or finish some first, or plan fewer pipelines.")
	}
	return nil
}

// outcomePieces turns approved sessions into pipeline records. taken holds
// the titles already used in the outcome and from is how many pieces it has,
// so added pipelines get titles and keys of their own.
// outcomeSessionKeys lists the keys a set of pipelines holds.
func outcomeSessionKeys(sessions []store.GafferOutcomeSession) []string {
	out := make([]string, 0, len(sessions))
	for _, piece := range sessions {
		out = append(out, piece.Key)
	}
	return out
}

// rememberOutcomeKey keeps a key the outcome has handed out, once, so it is
// never given to another pipeline.
func rememberOutcomeKey(keys []string, key string) []string {
	for _, have := range keys {
		if have == key {
			return keys
		}
	}
	return append(keys, key)
}

// nextOutcomeKeys gives n pipeline keys no pipeline of the outcome has used,
// in alphabetical order. An outcome holds at most ten pipelines, so single
// letters always suffice.
func nextOutcomeKeys(used []string, n int) []string {
	taken := map[string]bool{}
	for _, key := range used {
		taken[key] = true
	}
	out := make([]string, 0, n)
	for c := 'a'; len(out) < n && c <= 'z'; c++ {
		if key := string(c); !taken[key] {
			out = append(out, key)
			taken[key] = true
		}
	}
	return out
}

func outcomePieces(items []OutcomeSession, tool, model, effort, provider string, crew store.GafferCrew, autoMerge bool, taken map[string]bool, from int) ([]store.GafferOutcomeSession, error) {
	out := make([]store.GafferOutcomeSession, 0, len(items))
	for i, item := range items {
		title, prompt := strings.TrimSpace(item.Title), strings.TrimSpace(item.Prompt)
		if !terminalproto.ValidTitle(title) || taken[title] {
			return nil, invalid("sessions", "Give each session its own title of 1 to 80 plain characters.")
		}
		if prompt == "" || len(prompt) > MaxOutcomePromptBytes || !terminalproto.ValidPrompt(prompt) {
			return nil, invalid("sessions", "Write a prompt of at most 8,000 bytes without control characters for “"+title+"”.")
		}
		taken[title] = true
		request, err := newChatID()
		if err != nil {
			return nil, err
		}
		piece := store.GafferOutcomeSession{Key: string(rune('a' + from + i)), Title: title, Prompt: prompt, RequestID: request, Note: turnNote(false), AutoMerge: autoMerge}
		if item.AutoMerge != nil {
			piece.AutoMerge = *item.AutoMerge
		}
		last, parts := -1, map[string]bool{}
		item.Stages = WithVerifyStage(item.Stages, len(item.Criteria) > 0)
		if len(item.Stages) > MaxPipelineStages {
			return nil, invalid("sessions", "“"+title+"” has too many stages and parts. Keep it to "+strconv.Itoa(MaxPipelineStages)+".")
		}
		if item.Pathway == nil && len(item.StageOverrides) > 0 {
			return nil, invalid("pathway", "Stage overrides belong to a pathway.")
		}
		if item.Pathway != nil {
			// A pathway's line keeps its own order and may hold custom stages; its stages are never split.
			kinds := make([]string, len(item.Stages))
			for n, stage := range item.Stages {
				kinds[n] = stage.Kind
				if stage.Kind == CustomStage && (strings.TrimSpace(stage.Name) == "" || strings.TrimSpace(stage.Prompt) == "") || stage.Kind != CustomStage && stageIndex(stage.Kind) < 0 || stage.Part != "" || stage.Brief != "" {
					return nil, invalid("sessions", "The stages of “"+title+"” are built-in stages or named custom stages with a prompt, and are not split into parts.")
				}
			}
			if why := validPathwayOrder(kinds); why != "" {
				return nil, invalid("sessions", "“"+title+"”: "+why)
			}
			piece.PathwayID, piece.PathwayName = item.Pathway.ID, item.Pathway.Name
		}
		for n, stage := range item.Stages {
			at := stageIndex(stage.Kind)
			// A kind appears once, or as parts of one split stage sitting together.
			part, brief := strings.TrimSpace(stage.Part), strings.TrimSpace(stage.Brief)
			again := at == last && at >= 0
			if item.Pathway == nil && (at < 0 || at < last || again && (part == "" || strings.TrimSpace(item.Stages[n-1].Part) == "")) {
				return nil, invalid("sessions", "Keep the stages of “"+title+"” in pipeline order, each at most once unless it is split into named parts.")
			}
			if !again {
				parts = map[string]bool{}
			}
			if part != "" {
				if !stageTakesParts(stage.Kind) || !terminalproto.ValidTitle(part) || parts[part] || len(parts) >= MaxStageParts || brief == "" || len(brief) > maxPartBriefBytes || !store.ValidWorkerText(brief) {
					return nil, invalid("sessions", "A split stage of “"+title+"” has up to "+strconv.Itoa(MaxStageParts)+" parts, each with its own short name and a brief saying what it does. The pull request, babysitting and merge are not split.")
				}
				parts[part] = true
			} else if brief != "" {
				return nil, invalid("sessions", "A brief belongs to a named part of a stage in “"+title+"”.")
			}
			last = at
			stageTool, stageModel, stageProvider, stageEffort := stage.Tool, strings.TrimSpace(stage.Model), strings.TrimSpace(stage.Provider), stage.Effort
			second, others := stage.Backup, stage.More
			// How demanding the stage is: what Gaffer or the person said, else
			// its kind's default. It is kept with the stage either way.
			tier, why := stage.Tier, strings.TrimSpace(stage.TierWhy)
			if tier != "" && !validStageTier(tier) || len(why) > MaxTierWhyBytes || why != "" && !store.ValidWorkerText(why) {
				return nil, invalid("sessions", "Choose light, standard or heavy for each stage of “"+title+"”.")
			}
			whyFrom, ok := tierWhyFrom(stage.TierWhyFrom, why)
			if !ok {
				return nil, invalid("sessions", "A stage's reason comes from Gaffer or from a work order, in “"+title+"”.")
			}
			if tier == "" {
				tier = DefaultStageTier(stage.Kind)
			}
			fromCrew := false
			if stageTool == "" {
				// The stage names no agent: its tier's does it, from the
				// person's saved crew. A tier they have not set falls back to
				// the outcome's own agent and model.
				if member := crew.Tier(tier); member.Tool != "" {
					stageTool, stageModel, stageEffort, stageProvider = member.Tool, member.Model, member.Effort, member.Provider
					// The tier's backup comes with it.
					second, others, fromCrew = member.Backup, member.More, true
				} else {
					stageTool, stageModel = tool, model
					if stageEffort == "" {
						stageEffort = effort
					}
					if stageProvider == "" {
						stageProvider = provider
					}
				}
			}
			if stageProvider != "" && (!terminalproto.ToolTakesProvider(stageTool) || !terminalproto.ValidProvider(stageProvider)) {
				return nil, invalid("provider", "Choose a billing source for Cline, or leave it to Cline's own, for every stage of “"+title+"”.")
			}
			// Every stage is a chat, whose effort is one of the agent's own
			// thinking levels: a name, not one of reet's three. The agent
			// confirms it for the chosen model before any prompt is sent.
			if stageEffort != "" && !terminalproto.ValidModel(stageEffort) {
				return nil, invalid("sessions", "Choose an effort the agent offers, or leave it to the agent's default, in “"+title+"”.")
			}
			if !terminalproto.ReviewedChatTool(stageTool) || stageModel != "" && !terminalproto.ValidModel(stageModel) {
				return nil, invalid("sessions", "Choose an agent that can run a Gaffer chat, and a model name it accepts, for every stage of “"+title+"”.")
			}
			backup, more, err := stageBackups(second, others, stageTool, stageModel, stageEffort, stageProvider)
			if err != nil {
				return nil, err
			}
			id, err := newChatID()
			if err != nil {
				return nil, err
			}
			piece.Stages = append(piece.Stages, store.GafferOutcomeStage{Kind: stage.Kind, Name: stage.Name, Prompt: stage.Prompt, Tool: stageTool, Model: stageModel, Effort: stageEffort, Provider: stageProvider, Backup: backup, More: more, Tier: tier, TierWhy: why, TierWhyFrom: whyFrom, FromCrew: fromCrew, Part: part, Brief: brief, SkillGuidance: stage.Skills, RequestID: id})
		}
		if len(piece.Stages) > 0 {
			piece.Stages[0].RequestID = request
		}
		if len(item.Criteria) > 0 {
			if len(piece.Stages) == 0 {
				return nil, invalid("criteria", "Acceptance criteria belong to a pipeline with stages. Give “"+title+"” stages, or remove its criteria.")
			}
			// A delivery is reviewed where work was done: a pipeline that only
			// merges has no folder to read a commit from and nothing to send back to.
			if !hasWorkStage(piece.Stages) {
				return nil, invalid("criteria", "Acceptance criteria need a stage of work before the merge. Give “"+title+"” one, or remove its criteria.")
			}
			criteria, err := planCriteria(item.Criteria)
			if err != nil {
				return nil, err
			}
			for k := range criteria {
				if k < len(item.CriteriaIDs) && store.ValidGafferOutcomeID(item.CriteriaIDs[k]) {
					criteria[k].ID = item.CriteriaIDs[k]
				}
			}
			if len(criteria) > 0 {
				piece.Criteria, piece.CriteriaRevision = criteria, 1
			}
		}
		out = append(out, piece)
	}
	return out, nil
}

// stageAgents lists every agent a resolved stage can start on: its own and
// its backup's.
func stageAgents(stage store.GafferOutcomeStage) []string {
	tools := []string{stage.Tool}
	if stage.First != nil {
		tools = append(tools, stage.First.Tool)
	}
	for _, spare := range store.Spares(stage.Backup, stage.More) {
		tools = append(tools, spare.Tool)
	}
	return tools
}

// outcomeTakesYolo reports whether every agent the outcome can run on, the
// main one and each stage's, can be started without approvals.
func outcomeTakesYolo(tool string, sessions []store.GafferOutcomeSession) bool {
	if !terminalproto.ToolTakesYolo(tool) {
		return false
	}
	for _, piece := range sessions {
		for _, stage := range piece.Stages {
			for _, name := range stageAgents(stage) {
				if !terminalproto.ToolTakesYolo(name) {
					return false
				}
			}
		}
	}
	return true
}

// outcomeRunsOn reports whether any stage of the resolved plan can start on
// one of the named agents.
func outcomeRunsOn(sessions []store.GafferOutcomeSession, tools ...string) bool {
	for _, piece := range sessions {
		for _, stage := range piece.Stages {
			for _, name := range stageAgents(stage) {
				for _, tool := range tools {
					if name == tool {
						return true
					}
				}
			}
		}
	}
	return false
}

// outcomeView reports what the person can rely on: a session the controller
// will no longer attempt reads as not started, and the controlling agent by
// its connection's name.
func (s *Service) outcomeView(o store.GafferOutcome) store.GafferOutcome {
	settleStoppedOutcome(&o)
	if o.ControllerID != 0 {
		o.ControllerName = "Your agent"
		if c, err := s.store.MCPConnectionFor(o.OwnerID, o.ControllerID); err == nil {
			o.ControllerName, o.ControllerClient = c.Name, c.LastClient
		}
	}
	for i := range o.Sessions {
		piece := &o.Sessions[i]
		// Nobody decides a delivery meanwhile, so it does not say that Gaffer waits for GitHub.
		if piece.State == "delivery_review" && piece.GafferUntil > 0 && s.workerEnabled != nil && !s.workerEnabled() {
			piece.Note = gafferOffNote
		}
		if !gafferDecides(o, *piece) {
			piece.GafferUntil = 0
		}
		// The merge gate's wait is the person's to look at once it has taken long; a machine that is away, a pause or a used-up plan (Place) says so itself.
		if !HeldAtMerge(o, *piece) || piece.Place != "" || time.Since(time.UnixMilli(piece.MergeHeldSince)) < checksWait {
			piece.MergeHeldSince = 0
		}
		if piece.State == "following" && piece.WorkDir != "" && piece.Stage < len(piece.Stages) {
			stage := &piece.Stages[piece.Stage]
			if backup := nextUsageBackup(*stage, laterSpares(*stage)); backup != nil {
				stage.NextUsageBackup = agentWords(*backup)
			}
		}
	}
	return o
}

const stoppedFirstNote = "Not started: this outcome was stopped first."
const stoppedBeforeNextNote = "Stopped before its next stage. Its session keeps running; look after it from the floor."

// settleStoppedOutcome gives every pipeline of an outcome the controller is
// no longer starting the state the person is shown for it. It is applied to
// the saved record before an outcome is set going again (a retry, an added
// pipeline, an approved merge), so that only what the person asked for
// starts: a pipeline that was waiting when they stopped the outcome stays
// not started until they try that one again.
func settleStoppedOutcome(o *store.GafferOutcome) (changed bool) {
	for i := range o.Sessions {
		item := &o.Sessions[i]
		switch {
		// The person's stop as saved until December 2026, which looks like a stage that could not start. Corrected also
		// while another pipeline has set the outcome going again.
		case item.State == "unfollowed" && item.SessionID == "" && item.Note == stoppedBeforeNextNote:
			item.State, item.Note = "cancelled", stoppedFirstNote
		case o.State == "starting":
			continue
		case item.State == "advancing" && item.SessionID == "":
			item.State, item.Note = "cancelled", stoppedFirstNote
		case item.State == "advancing":
			item.State, item.Note = "unfollowed", stoppedBeforeNextNote
		case (item.State == "waiting" || item.State == "starting") && item.SessionID == "":
			item.State, item.Note = "cancelled", stoppedFirstNote
			if item.UnsureRequest != "" {
				item.Note = "Stopped, but its machine was already asked to start this session, so it may still start."
			}
		case item.State == "starting":
			item.State, item.Note = "unfollowed", "Started, but not followed: this outcome was stopped first. Look after it from the floor."
		default:
			continue
		}
		changed = true
	}
	return changed
}

func (s *Service) Outcomes(uid int64) ([]store.GafferOutcome, error) {
	rows, err := s.OutcomesInShort(uid)
	for i := range rows {
		rows[i] = s.withAgentUsage(uid, rows[i])
	}
	return rows, err
}

// OutcomesInShort is Outcomes without what each stage in hand has used and
// what its session is doing, which cost several reads a pipeline: for a
// listing that shows states only.
func (s *Service) OutcomesInShort(uid int64) ([]store.GafferOutcome, error) {
	if _, err := s.chatPrincipal(uid); err != nil {
		return nil, err
	}
	rows, err := s.store.GafferOutcomesFor(uid)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i] = withoutEvidence(s.outcomeView(rows[i]))
	}
	return rows, nil
}

func (s *Service) Outcome(uid int64, id string) (store.GafferOutcome, error) {
	if _, err := s.chatPrincipal(uid); err != nil {
		return store.GafferOutcome{}, err
	}
	o, err := s.store.GafferOutcomeFor(uid, id)
	return withoutEvidence(s.withAgentUsage(uid, s.outcomeView(o))), err
}

// WorkReportOutcome is an outcome as its work report reads it: with the
// delivery evidence the recorded criteria statuses are worked out from, which
// the ordinary read leaves out.
func (s *Service) WorkReportOutcome(uid int64, id string) (store.GafferOutcome, error) {
	if _, err := s.chatPrincipal(uid); err != nil {
		return store.GafferOutcome{}, err
	}
	o, err := s.store.GafferOutcomeFor(uid, id)
	return s.outcomeView(o), err
}

// StopOutcome ends the starting of sessions not yet attempted. Sessions
// already started keep running and keep their goals.
func (s *Service) StopOutcome(uid int64, id string, revision int64) (store.GafferOutcome, error) {
	if _, err := s.chatPrincipal(uid); err != nil {
		return store.GafferOutcome{}, err
	}
	o, err := s.store.UpdateGafferOutcomeFor(uid, id, revision, func(o *store.GafferOutcome) bool {
		if o.State != "starting" {
			return false
		}
		o.State, o.Note = "stopped", "You stopped this outcome. Sessions already started keep running."
		return true
	})
	return s.outcomeView(o), err
}

// ArchiveOutcome puts a finished outcome away, or brings it back. The record
// and its report are kept either way.
func (s *Service) ArchiveOutcome(uid int64, id string, revision int64, archive bool) (store.GafferOutcome, error) {
	if _, err := s.chatPrincipal(uid); err != nil {
		return store.GafferOutcome{}, err
	}
	var active bool
	o, err := s.store.UpdateGafferOutcomeFor(uid, id, revision, func(o *store.GafferOutcome) bool {
		// Judged as the page shows it: what a stopped outcome never started is not still moving.
		settleStoppedOutcome(o)
		if archive && !o.Finished() {
			active = true
			return false
		}
		if archive == (o.ArchivedAt > 0) {
			return false
		}
		if archive {
			o.ArchivedAt = time.Now().UnixMilli()
		} else {
			o.ArchivedAt = 0
		}
		return true
	})
	if err == nil && active {
		err = store.ErrGafferOutcomeActive
	}
	return s.outcomeView(o), err
}

// ArchivePipeline puts one finished pipeline away, or brings it back. The
// rest of the outcome carries on, and the pipeline's record is kept.
func (s *Service) ArchivePipeline(uid int64, id, key string, revision int64, archive bool) (store.GafferOutcome, error) {
	if _, err := s.chatPrincipal(uid); err != nil {
		return store.GafferOutcome{}, err
	}
	var active, found bool
	o, err := s.store.UpdateGafferOutcomeFor(uid, id, revision, func(o *store.GafferOutcome) bool {
		if o.ArchivedAt > 0 {
			return false
		}
		// Judged as the page shows it: what a stopped outcome never started is not still moving.
		settleStoppedOutcome(o)
		for i := range o.Sessions {
			row := &o.Sessions[i]
			if row.Key != key {
				continue
			}
			found = true
			if archive && !row.Finished() {
				active = true
				return false
			}
			if archive == (row.ArchivedAt > 0) {
				return false
			}
			if archive {
				row.ArchivedAt = time.Now().UnixMilli()
			} else {
				row.ArchivedAt = 0
			}
			row.UpdatedAt = time.Now().UnixMilli()
			return true
		}
		return false
	})
	if err == nil && o.ArchivedAt > 0 {
		err = errOutcomeArchived
	}
	if err == nil && active {
		err = store.ErrGafferOutcomeActive
	}
	if err == nil && !found {
		err = invalid("pipeline", "That pipeline is not part of this outcome.")
	}
	return s.outcomeView(o), err
}

// DeletePipeline removes one finished pipeline from its outcome. Its sessions
// and pull requests are not touched. Deleting the last pipeline deletes the
// outcome's record too.
func (s *Service) DeletePipeline(uid int64, id, key string, revision int64) error {
	if _, err := s.chatPrincipal(uid); err != nil {
		return err
	}
	var active, found bool
	o, err := s.store.UpdateGafferOutcomeFor(uid, id, revision, func(o *store.GafferOutcome) bool {
		if o.ArchivedAt > 0 {
			return false
		}
		settleStoppedOutcome(o)
		for i := range o.Sessions {
			row := o.Sessions[i]
			if row.Key != key {
				continue
			}
			found = true
			if !row.Finished() {
				active = true
				return false
			}
			o.UsedKeys = rememberOutcomeKey(o.UsedKeys, row.Key)
			o.Sessions = append(o.Sessions[:i], o.Sessions[i+1:]...)
			if len(o.Sessions) == 0 {
				o.State = "stopped"
			}
			return true
		}
		return false
	})
	if err == nil && o.ArchivedAt > 0 {
		err = errOutcomeArchived
	}
	if err == nil && active {
		err = store.ErrGafferOutcomeActive
	}
	if err == nil && !found {
		err = invalid("pipeline", "That pipeline is not part of this outcome.")
	}
	if err != nil {
		return err
	}
	if len(o.Sessions) == 0 {
		return s.store.DeleteGafferOutcomeFor(uid, id, o.Revision)
	}
	return nil
}

// DeleteOutcome removes a finished outcome's record for good.
func (s *Service) DeleteOutcome(uid int64, id string, revision int64) error {
	if _, err := s.chatPrincipal(uid); err != nil {
		return err
	}
	// Judged as the page shows it, as an archive is.
	o, err := s.store.UpdateGafferOutcomeFor(uid, id, revision, func(o *store.GafferOutcome) bool {
		return settleStoppedOutcome(o) && o.Finished()
	})
	if err != nil {
		return err
	}
	return s.store.DeleteGafferOutcomeFor(uid, id, o.Revision)
}

func (s *Service) wakeOutcomes() {
	if s.outcomeWake != nil {
		select {
		case s.outcomeWake <- struct{}{}:
		default:
		}
	}
	if s.outcomeReconcileWake != nil {
		select {
		case s.outcomeReconcileWake <- struct{}{}:
		default:
		}
	}
}

// startOutcomeSupervisor runs beside the goal supervisor, under its context,
// and is joined by Close. The caller holds s.mu.
func (s *Service) startOutcomeSupervisor(ctx context.Context) {
	s.outcomeWake = make(chan struct{}, 1)
	s.outcomeReconcileWake = make(chan struct{}, 1)
	ctx = context.WithValue(ctx, resumeUntil{}, time.Now().Add(outcomeResumeWait))
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		for {
			if ctx.Err() != nil {
				return
			}
			s.advanceOutcomesRest(ctx)
			select {
			case <-ctx.Done():
				return
			case <-time.After(10 * time.Second):
			case <-s.outcomeWake:
			}
		}
	}()
	// Merge reconciliation reads GitHub per followed pipeline, so it runs on
	// its own schedule rather than holding up session launches and handovers.
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			if ctx.Err() != nil {
				return
			}
			s.reconcileMerged(ctx)
			s.decideUndecided(ctx)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			case <-s.outcomeReconcileWake:
			}
		}
	}()
}

func (s *Service) advanceOutcomes(ctx context.Context) {
	s.reconcileMerged(ctx)
	s.decideUndecided(ctx)
	s.advanceOutcomesRest(ctx)
}

func (s *Service) advanceOutcomesRest(ctx context.Context) {
	// A fenced controller starts nothing; the outcomes wait for the lift.
	if s.store.Fenced() {
		return
	}
	s.releaseGoneSessions()
	s.endLeftBehind()
	s.rebalanceStopped(ctx)
	s.autoReports(ctx)
	s.autoDecisions(ctx)
	s.expirePendingTools()
	rows, err := s.store.StartingGafferOutcomes()
	// The controller's settings are read only when there is an outcome to
	// start, as the goal supervisor reads them only for a due goal.
	if err != nil || len(rows) == 0 || s.outcomesReady() != nil {
		return
	}
	// Each outcome is carried on by itself: a launch that takes its full
	// minute and a half, or a chat that is slow to come up, holds up that
	// outcome's own pipelines and nobody else's. One outcome is never worked
	// on twice at once.
	for _, o := range rows {
		if ctx.Err() != nil {
			return
		}
		if _, running := s.outcomeRuns.LoadOrStore(o.ID, struct{}{}); running {
			continue
		}
		s.wg.Add(1)
		go func(uid int64, id string) {
			defer s.wg.Done()
			s.runOutcome(ctx, uid, id)
			// What was asked for while this one was being worked on is picked up without waiting for the next tick.
			more := false
			if ctx.Err() == nil {
				if now, err := s.store.GafferOutcomeFor(uid, id); err == nil && now.State == "starting" {
					for _, piece := range now.Sessions {
						more = more || controllerHolds(piece.State)
					}
				}
			}
			// The outcome is let go of exactly once, and before the wake: a
			// second release after the next run had begun would let a third
			// start beside it.
			s.outcomeRuns.Delete(id)
			if more {
				s.wakeOutcomes()
			}
		}(o.OwnerID, o.ID)
	}
}

const autoReportSpacing = 10 * time.Minute

// autoReports asks for a report on each outcome whose owner chose that, once
// per change in which pipelines have finished or stopped. It is bounded: at
// most store.MaxGafferAutoReports for an outcome, and not within autoReportSpacing of its
// last report. A report starts nothing and only ever proposes.
func (s *Service) autoReports(ctx context.Context) {
	rows, err := s.store.AutoReportGafferOutcomes()
	if err != nil || len(rows) == 0 {
		return
	}
	for _, o := range rows {
		if ctx.Err() != nil {
			return
		}
		event := o.AutoReportEvent()
		if event == "" || event == o.AutoReportedFor || o.AutoReports >= store.MaxGafferAutoReports {
			continue
		}
		if o.Report != nil && time.Since(time.UnixMilli(o.Report.At)) < autoReportSpacing {
			continue
		}
		p, err := s.chatPrincipal(o.OwnerID)
		if err != nil {
			continue
		}
		// Recorded before the request, so a failed or slow one is not asked for again and again.
		// Only the call that recorded the event asks: one that finds it already recorded
		// (another look at the same outcome got there first) must not ask a second time.
		recorded := false
		if _, err = s.outcomeStep(o.OwnerID, o.ID, func(o *store.GafferOutcome) bool {
			if o.AutoReportedFor == event {
				return false
			}
			o.AutoReportedFor, o.AutoReports = event, o.AutoReports+1
			recorded = true
			return true
		}); err != nil || !recorded {
			continue
		}
		s.wg.Add(1)
		go func(id string) {
			defer s.wg.Done()
			if _, err := s.reviewOutcome(ctx, p, id, true); errors.Is(err, ErrBusy) {
				// The provider's gate refused it before any request: the claim is given
				// back, so the report is asked for again and not lost.
				_, _ = s.outcomeStep(p.UserID, id, func(o *store.GafferOutcome) bool {
					if o.AutoReportedFor != event {
						return false
					}
					o.AutoReportedFor, o.AutoReports = "", max(o.AutoReports-1, 0)
					return true
				})
			}
		}(o.ID)
	}
}

// outcomeStep applies change to the current record, retrying when the person
// changed it in between. It reports the record after the change.
func (s *Service) outcomeStep(uid int64, id string, change func(*store.GafferOutcome) bool) (store.GafferOutcome, error) {
	for attempt := 0; ; attempt++ {
		o, err := s.store.GafferOutcomeFor(uid, id)
		if err != nil {
			return o, err
		}
		o, err = s.store.UpdateGafferOutcomeFor(uid, id, o.Revision, change)
		if !errors.Is(err, store.ErrGafferOutcomeBusy) || attempt >= 5 {
			return o, err
		}
	}
}

// controllerHolds reports whether a pipeline is in a state the controller is
// working on: waiting to be started, being started, or moving to its next
// stage. Every other state is one the person, or Gaffer's hand-over, moves it
// out of.
func controllerHolds(state string) bool {
	return state == "waiting" || state == "starting" || state == "advancing"
}

// setOutcomeSession records the controller's own progress with a pipeline. A
// launch or a goal setup takes a while, and the person may stop the outcome
// meanwhile: the controller therefore writes only while the pipeline is still
// its to move, and wrote says whether it did. What the person decided stands.
func setOutcomeSession(item store.GafferOutcomeSession, state, note string, wrote *bool, more func(*store.GafferOutcomeSession)) func(*store.GafferOutcome) bool {
	return func(o *store.GafferOutcome) bool {
		*wrote = false
		for i := range o.Sessions {
			if o.Sessions[i].Key == item.Key {
				// Sent back since item was read: what was found out about the stage it left is not written over the new one.
				if !controllerHolds(o.Sessions[i].State) || o.Sessions[i].SendBacks != item.SendBacks {
					return false
				}
				o.Sessions[i].State, o.Sessions[i].Note, o.Sessions[i].UpdatedAt = state, note, time.Now().UnixMilli()
				o.Sessions[i].NoRoom = false // Only the wait for room sets it, in more.
				if more != nil {
					more(&o.Sessions[i])
				}
				// The person stopped it before the refusal arrived: it does not wait for them.
				if o.State == "stopped" && CouldNotStart(o.Sessions[i]) {
					o.Sessions[i].State = "cancelled"
				}
				*wrote = true
				return true
			}
		}
		return false
	}
}

// setUnlessStopped is setOutcomeSession for what comes before a launch is sent: once the person has stopped the outcome
// it writes nothing, so nothing more is started. What a launch that was sent leads to is written after a stop too.
func setUnlessStopped(item store.GafferOutcomeSession, state, note string, wrote *bool, more func(*store.GafferOutcomeSession)) func(*store.GafferOutcome) bool {
	change := setOutcomeSession(item, state, note, wrote, more)
	return func(o *store.GafferOutcome) bool {
		*wrote = false
		return o.State != "stopped" && change(o)
	}
}

// mergeWaitNote is what a pipeline held at its merge stage says.
func mergeWaitNote(item store.GafferOutcomeSession) string {
	if item.AutoMerge && !mergeAsks(item) {
		return "Ready to merge. This pipeline’s agent runs on YOLO, so the merge waits for you unless you confirmed it may merge by itself."
	}
	return "Ready to merge. Nothing merges until you approve it."
}

// runOutcome does the controller's part for an outcome, one step at a
// time: start a session, put it in Gaffer's care, or move a pipeline to its
// next stage. It returns early, leaving the record resumable, when the
// controller is shutting down or the person stopped the outcome.
func (s *Service) runOutcome(ctx context.Context, uid int64, id string) {
	// A pipeline whose merge waits for checks is passed over until it is due
	// to be asked again, so it holds back no other pipeline.
	held := mergeHolds{}
	ctx = context.WithValue(ctx, mergeHoldsKey{}, held)
	for {
		o, err := s.store.GafferOutcomeFor(uid, id)
		if err != nil || o.State != "starting" || ctx.Err() != nil {
			return
		}
		var item *store.GafferOutcomeSession
		var due time.Time
		for i := range o.Sessions {
			if st := o.Sessions[i].State; st == "waiting" || st == "starting" || st == "advancing" {
				if until := held[o.Sessions[i].Key]; time.Now().Before(until) {
					if due.IsZero() || until.Before(due) {
						due = until
					}
					continue
				}
				item = &o.Sessions[i]
				break
			}
		}
		if item == nil && !due.IsZero() {
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Until(due)):
			}
			continue
		}
		if item == nil {
			_, _ = s.outcomeStep(uid, id, func(o *store.GafferOutcome) bool {
				if o.State != "starting" {
					return false
				}
				for _, piece := range o.Sessions {
					if piece.State == "waiting" || piece.State == "starting" || piece.State == "advancing" {
						return false
					}
				}
				o.State, o.Note = "settled", "The controller has nothing to start. Gaffer follows the sessions in hand."
				return true
			})
			return
		}
		proceed := true
		if item.State == "advancing" {
			proceed = s.advancePipeline(ctx, o, *item)
		} else {
			proceed = s.runOutcomeSession(ctx, o, *item)
		}
		if !proceed {
			return
		}
	}
}

// mergeHolds is when each pipeline whose merge waits for checks, or whose next
// stage waits for a place, is next due to be asked again, by key. It is one run of an outcome's, used by its
// goroutine only.
type mergeHolds map[string]time.Time

type mergeHoldsKey struct{}

// mergeAsked reports whether GitHub was asked about this held merge less than
// checksEvery ago, and otherwise notes that it is asked now.
func mergeAsked(ctx context.Context, item store.GafferOutcomeSession) bool {
	held, ok := ctx.Value(mergeHoldsKey{}).(mergeHolds)
	if !ok {
		return false
	}
	at := "github " + item.Key
	if time.Now().Before(held[at]) {
		return true
	}
	held[at] = time.Now().Add(checksEvery)
	return false
}

// pipelineStage reports whether this conversation's goal is the stage in hand
// of a pipeline. It reads the store only.
func (s *Service) pipelineStage(uid int64, conversation string) bool {
	_, ok := s.followedStage(uid, conversation)
	return ok
}

// verifyCriteria are the criteria a verify stage in hand reports on, or nil
// when the conversation's stage is not one.
func (s *Service) verifyCriteria(uid int64, conversation string) []store.GafferCriterion {
	piece, ok := s.followedStage(uid, conversation)
	if !ok || piece.Stage >= len(piece.Stages) || piece.Stages[piece.Stage].Kind != "verify" || len(piece.Criteria) == 0 {
		return nil
	}
	return piece.Criteria
}

// followedStage is the pipeline whose stage in hand the conversation follows.
func (s *Service) followedStage(uid int64, conversation string) (store.GafferOutcomeSession, bool) {
	_, piece, ok := s.followedOutcome(uid, conversation)
	return piece, ok
}

// followedOutcome is followedStage with the outcome the pipeline belongs to.
func (s *Service) followedOutcome(uid int64, conversation string) (store.GafferOutcome, store.GafferOutcomeSession, bool) {
	rows, err := s.store.GafferOutcomesFor(uid)
	if err != nil {
		return store.GafferOutcome{}, store.GafferOutcomeSession{}, false
	}
	for _, o := range rows {
		for _, piece := range o.Sessions {
			if piece.State == "following" && len(piece.Stages) > 0 && piece.ConversationID == conversation {
				return o, piece, true
			}
		}
	}
	return store.GafferOutcome{}, store.GafferOutcomeSession{}, false
}

// stageHandedOver records that Gaffer's review found the stage in hand
// finished, closes that stage's goal and asks the controller for the next
// stage. Gaffer's model chose none of what follows.
func (s *Service) stageHandedOver(uid int64, conversation, summary, by string) {
	s.handOverStage(uid, conversation, summary, by, nil, nil)
}

// handOverStage is stageHandedOver with what a verify stage's review said of
// each criterion, which is recorded as evidence as the stage closes. Nil
// verdicts, as from the person moving a pipeline on, record nothing. reviewed
// is the criteria the verdicts were given against, by number: verdicts on
// criteria edited since are not kept.
func (s *Service) handOverStage(uid int64, conversation, summary, by string, reviewed []store.GafferCriterion, verdicts []stageVerdict) {
	rows, err := s.store.GafferOutcomesFor(uid)
	if err != nil {
		return
	}
	for _, o := range rows {
		for _, piece := range o.Sessions {
			if piece.State != "following" || len(piece.Stages) == 0 || piece.ConversationID != conversation {
				continue
			}
			key, kind := piece.Key, ""
			if piece.Stage < len(piece.Stages) {
				kind = piece.Stages[piece.Stage].Label()
			}
			used, _ := s.store.GafferGoalFor(uid, conversation)
			// What the stage's agent reported using is kept with the stage, like Gaffer's own figures.
			agent, agentReported := s.stageAgentUsage(uid, piece, piece.Stage)
			var evidence []store.GafferEvidence
			if verdicts != nil && piece.Stage < len(piece.Stages) && piece.Stages[piece.Stage].Kind == "verify" && slices.Equal(reviewed, piece.Criteria) {
				// Read before the write, which must not wait on the machine.
				evidence = s.verifyEvidence(o, piece, verdicts)
			}
			// What the session is confirmed to be on when the stage closes is
			// kept with it: a change made in its own chat is otherwise only on
			// the session, and the verify decision compares the stages' models.
			confirmed, confirmedErr := s.store.TerminalSessionFor(uid, piece.SessionID)
			handed := false
			_, err = s.outcomeStep(uid, o.ID, func(o *store.GafferOutcome) bool {
				handed = false
				for i := range o.Sessions {
					row := &o.Sessions[i]
					if row.Key != key || row.State != "following" || row.ConversationID != conversation || row.Stage >= len(row.Stages) {
						continue
					}
					// Verdicts on criteria reworded meanwhile are not kept: they
					// would be shown against words they were not given for.
					if len(evidence) > 0 && row.Stage == piece.Stage && row.CriteriaRevision == evidence[0].CriteriaRevision {
						kept := *row
						for _, ev := range evidence {
							if !addEvidence(&kept, ev) {
								kept.Evidence = row.Evidence
								break
							}
						}
						row.Evidence = kept.Evidence
					}
					row.Stages[row.Stage].State, row.Stages[row.Stage].Summary, row.Stages[row.Stage].EndedAt = "done", clipBytes(summary, maxHandoverBytes), time.Now().UnixMilli()
					row.Stages[row.Stage].ClosedBy = by
					if confirmedErr == nil && piece.SessionID != "" && row.SessionID == piece.SessionID && row.Stage == piece.Stage {
						keepConfirmedChoice(&row.Stages[row.Stage], confirmed)
					}
					// What Gaffer's model used on this stage is kept with it: the next stage's goal starts its own count.
					row.Stages[row.Stage].Reviews, row.Stages[row.Stage].InputTokens, row.Stages[row.Stage].OutputTokens, row.Stages[row.Stage].UsageReported = used.UsedReviews, used.InputTokens, used.OutputTokens, used.UsageReported
					if agentReported {
						row.Stages[row.Stage].AgentInputTokens, row.Stages[row.Stage].AgentOutputTokens, row.Stages[row.Stage].AgentCachedTokens, row.Stages[row.Stage].AgentUsageReported = agent.InputTokens, agent.OutputTokens, agent.CachedTokens, true
					}
					// A stopped outcome starts nothing on Gaffer's or the controller's word, only on the person's.
					if o.State != "stopped" || by != "gaffer" && by != "auto" && by != "controller" {
						settleStoppedOutcome(o)
						o.State = "starting"
					}
					row.State, row.Note, row.UpdatedAt = "advancing", "The "+row.Stages[row.Stage].Label()+" stage is done. Starting the next.", time.Now().UnixMilli()
					handed = true
					return true
				}
				return false
			})
			// A hand-over that found the pipeline already moved (stopped, or
			// handed over by the person first) recorded nothing, and is not
			// logged as one.
			if err != nil || !handed {
				return
			}
			// Why the stage ended is recorded: Gaffer's review found it done, or
			// the person said so. The handover's words stay on the stage.
			reason := "Gaffer’s review found the " + kind + " stage done and handed it over."
			switch by {
			case "person":
				reason = "The person moved the pipeline on from the " + kind + " stage."
			case "chat":
				reason = "The person told Gaffer in the session’s chat to move the pipeline on from the " + kind + " stage."
			case "auto":
				reason = "Gaffer, given this outcome’s decisions, moved the pipeline on from the " + kind + " stage."
			case "controller":
				reason = "The agent controlling this outcome moved the pipeline on from the " + kind + " stage."
			}
			s.audit(uid, "gaffer-stage-handed-over", map[string]any{"outcome": o.ID, "pipeline": key, "stage": kind, "by": by, "session": piece.SessionID, "reviews": used.UsedReviews, "reason": reason})
			// The finished stage's goal is closed without calling it the
			// person's completion: only they mark a goal complete.
			if g, err := s.store.GafferGoalFor(uid, conversation); err == nil && g.State == "active" && g.ActiveTurnID == "" {
				_ = s.store.ObserveGafferGoal(g, "stopped", "This pipeline stage is done and was handed over.", 0)
			}
			s.wakeOutcomes()
			return
		}
	}
}

// ApproveMerge is the person saying a pipeline that is ready may merge.
func (s *Service) ApproveMerge(uid int64, id, key string, revision int64, requestID string) (store.GafferOutcome, error) {
	if _, err := s.chatPrincipal(uid); err != nil {
		return store.GafferOutcome{}, err
	}
	if requestID != "" && !store.ValidGafferOutcomeID(requestID) {
		return store.GafferOutcome{}, invalid("requestId", "A request ID is 32 lowercase hexadecimal characters.")
	}
	// The same approval asked again, its first answer lost, is the one already
	// recorded: it is answered as it was, at whatever revision the record is now.
	if requestID != "" {
		if cur, err := s.store.GafferOutcomeFor(uid, id); err == nil {
			for _, row := range cur.Sessions {
				if row.Key == key && row.MergeApproved && row.MergeApprovalID == requestID {
					return s.outcomeView(cur), nil
				}
			}
		}
	}
	found := false
	o, err := s.store.UpdateGafferOutcomeFor(uid, id, revision, func(o *store.GafferOutcome) bool {
		for i := range o.Sessions {
			row := &o.Sessions[i]
			if row.Key == key && row.State == "ready_to_merge" {
				settleStoppedOutcome(o)
				row.MergeApproved, row.MergeApprovalID, row.State, row.Note, row.UpdatedAt = true, requestID, "advancing", "You approved the merge. Starting the merge stage.", time.Now().UnixMilli()
				o.State = "starting"
				found = true
				return true
			}
		}
		return false
	})
	if err != nil {
		return s.outcomeView(o), err
	}
	if !found {
		return s.outcomeView(o), invalid("merge", "That pipeline is not waiting for a merge decision.")
	}
	s.wakeOutcomes()
	return s.outcomeView(o), nil
}

// advancePipeline moves a pipeline to the stage after the one just handed
// over. The next stage keeps the session when the same agent and model do it,
// and otherwise gets a session of its own in the same working folder.
func (s *Service) advancePipeline(ctx context.Context, o store.GafferOutcome, item store.GafferOutcomeSession) bool {
	uid := o.OwnerID
	// set reports whether the record could be read and written; wrote, whether
	// the pipeline was still the controller's to move and so was changed.
	wrote := false
	set := func(state, note string, more func(*store.GafferOutcomeSession)) bool {
		after, err := s.outcomeStep(uid, o.ID, setOutcomeSession(item, state, note, &wrote, more))
		if err == nil && wrote {
			s.auditPipeline(after, item.Key)
		}
		return err == nil
	}
	next := item.Stage + 1
	if item.Stage < len(item.Stages) && item.Stages[item.Stage].State != "done" {
		// The merge stage was approved while its predecessor's handover was already recorded.
		next = item.Stage
	}
	// review stops the pipeline for its delivery review. Arriving from a
	// verify stage just handed over, Gaffer then decides what its evidence allows.
	verified := item.Stage < len(item.Stages) && item.Stages[item.Stage].Kind == "verify" && item.Stages[item.Stage].State == "done"
	review := func(more func(*store.GafferOutcomeSession)) bool {
		note, until := deliveryWaitNote, int64(0)
		if verified && !deliveryAutomation(o, item) {
			note = youDecideNote // The person's from its arrival, and logged as that.
		} else if verified {
			// Written with the arrival, so a controller that stops before it decides takes it up again.
			note, until = deliveryLookNote, time.Now().Add(checksWait).UnixMilli()
		}
		ok := set("delivery_review", note, func(row *store.GafferOutcomeSession) {
			row.ReviewRevision++
			row.GafferUntil = until
			if more != nil {
				more(row)
			}
		})
		if ok && wrote && until > 0 {
			s.verifyDecides(ctx, uid, o.ID, item.Key, false)
		}
		return ok
	}
	// A commit can arrive after the gate let the merge start. What the merge
	// stage leaves is compared with what was accepted before it is moved on.
	unread := ""
	if commit := acceptedCommit(item); commit != "" && next > item.Stage && item.Stage < len(item.Stages) && item.Stages[item.Stage].Kind == "merge" {
		back, merged := "", false
		if back, merged, unread = s.mergedAsAccepted(ctx, o, item, commit); back != "" {
			fresh, err := newChatID()
			if err != nil {
				return false
			}
			return set("delivery_review", back, func(row *store.GafferOutcomeSession) {
				row.DeliveryAccepted, row.MergeApproved = false, false
				row.ReviewRevision++
				if !merged && row.Stage < len(row.Stages) {
					// Nothing merged: once accepted, the merge is asked for again in a session of its own.
					stage := &row.Stages[row.Stage]
					carryUsage(stage, *stage)
					stage.AgentInputTokens, stage.AgentOutputTokens, stage.AgentCachedTokens = 0, 0, 0
					stage.State, stage.RequestID, stage.SessionID, stage.ConversationID = "pending", fresh, "", ""
					stage.Summary, stage.ClosedBy, stage.EndedAt = "", "", 0
				}
			})
		}
	}
	if next >= len(item.Stages) {
		// Work the person agreed criteria for is accepted before it is
		// called finished.
		if awaitsDelivery(item) {
			return review(nil)
		}
		if !set("done", "Every stage is done. Check the result; only you mark the work complete."+unread, nil) {
			return false
		}
		if wrote {
			s.endFinishedSession(ctx, o, item.Key, item.SessionID, "The pipeline finished.")
		}
		return true
	}
	stage := item.Stages[next]
	// The delivery is accepted before anything merges, whoever decides the
	// merge: accepting it is not approving the merge, which is asked next.
	if stage.Kind == "merge" && awaitsDelivery(item) {
		return review(func(row *store.GafferOutcomeSession) { row.Stage = next })
	}
	// A merge stage that already ran may have merged: its start asks GitHub
	// first, and waits for the same approval when it has not. A pull request
	// already merged some other way has no approval to ask for either.
	merged := func() bool { pull, _ := s.mergedPull(ctx, o, item); return pull != nil }
	if stage.Kind == "merge" && stage.StartedAt == 0 && !item.MergeApproved && !MergesByItself(o, item) && (item.PullNumber == 0 || !merged()) {
		return set("ready_to_merge", mergeWaitNote(item), func(row *store.GafferOutcomeSession) { row.Stage = next })
	}
	if _, err := s.chatPrincipal(uid); err != nil {
		return set("unfollowed", "Stopped before the "+stage.Label()+" stage: this account can no longer start sessions.", nil)
	}
	// Every stage is a session of its own, whatever agent and model do it: it
	// starts with that stage's instruction and the handover and nothing else,
	// in the pipeline's folder. The session of the stage before is finished
	// with and is ended once this one is followed.
	if !set("starting", "Starting the "+stage.Label()+" stage…", func(row *store.GafferOutcomeSession) {
		row.Stage, row.MergeHeldSince = next, 0
		row.SessionID, row.ConversationID = row.Stages[next].SessionID, ""
	}) {
		return false
	}
	if !wrote {
		// Stopped by the person meanwhile: the next stage is not started.
		return true
	}
	fresh, err := s.store.GafferOutcomeFor(uid, o.ID)
	if err != nil {
		return false
	}
	for _, row := range fresh.Sessions {
		if row.Key == item.Key {
			ok := s.runOutcomeSession(ctx, fresh, row)
			// The stage before worked in a session of its own, which the
			// pipeline has now finished with, whether or not the next stage
			// could be started: a stage tried again gets a session of its own.
			// A controller that is stopping leaves it for the next start.
			if after, err := s.store.GafferOutcomeFor(uid, o.ID); ok && err == nil {
				for _, now := range after.Sessions {
					if now.Key == item.Key && now.SessionID != item.SessionID {
						reason := "The " + stage.Label() + " stage started in a session of its own."
						if now.SessionID == "" {
							reason = "Its stage is done, and the " + stage.Label() + " stage starts in a session of its own when it is tried again."
						}
						s.endFinishedSession(ctx, o, item.Key, item.SessionID, reason)
					}
				}
			}
			return ok
		}
	}
	return false
}

// endFinishedSession ends a session a pipeline has finished with, so it does
// not sit open for good. Its history stays readable and its folder is left
// alone. A session that has already ended, or that another pipeline is
// working in, is left as it is.
func (s *Service) endFinishedSession(ctx context.Context, o store.GafferOutcome, key, sessionID, reason string) {
	if sessionID == "" || !s.sessionRunning(o.OwnerID, sessionID) {
		return
	}
	s.mu.Lock()
	ender, _ := s.starter.(SessionEnder)
	s.mu.Unlock()
	if ender == nil {
		return
	}
	if rows, err := s.store.GafferOutcomesFor(o.OwnerID); err == nil {
		for _, other := range rows {
			for _, piece := range other.Sessions {
				// Still another pipeline's session in hand.
				if piece.SessionID == sessionID && piece.State != "done" && !(other.ID == o.ID && piece.Key == key) {
					return
				}
			}
		}
	}
	endCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if err := ender.EndOutcomeSession(endCtx, o.OwnerID, sessionID); err != nil {
		return
	}
	s.leftBehind(o.OwnerID, sessionID)
	s.audit(o.OwnerID, "gaffer-session-ended", map[string]any{"outcome": o.ID, "pipeline": key, "session": sessionID, "reason": reason})
}

// runOutcomeSession starts the session for the stage in hand (or the whole
// piece, without stages) and puts it in Gaffer's care. It reports false when
// the controller is stopping and the session must be picked up again later.
func (s *Service) runOutcomeSession(ctx context.Context, o store.GafferOutcome, item store.GafferOutcomeSession) bool {
	r := &outcomeRun{s: s, ctx: ctx, uid: o.OwnerID, o: o, item: item}
	if wait, proceed := s.waitsForAnother(ctx, o, item); wait {
		return proceed
	}
	if done, proceed := r.prepareVM(); done {
		return proceed
	}
	if done, proceed := r.prepareLaunch(); done {
		return proceed
	}
	if r.item.SessionID != "" {
		return r.followSession(r.item.SessionID)
	}
	sessionID, done, proceed := r.launchSession()
	if done {
		return proceed
	}
	return r.followSession(sessionID)
}

// outcomeRun carries one pipeline's stage from its launch checks through to its session being followed.
type outcomeRun struct {
	s             *Service
	ctx           context.Context
	uid           int64
	o             store.GafferOutcome
	item          store.GafferOutcomeSession
	wrote         bool
	agentID       string
	projectID     string
	dir           string
	launch        OutcomeLaunch
	goal          string
	staged        bool
	droppedEffort bool
}

func (r *outcomeRun) fail(state, note string) bool {
	after, err := r.s.outcomeStep(r.uid, r.o.ID, setOutcomeSession(r.item, state, note, &r.wrote, nil))
	if err == nil && r.wrote {
		r.s.auditPipeline(after, r.item.Key)
	}
	return err == nil
}

func (r *outcomeRun) prepareVM() (done, proceed bool) {
	o, item := r.o, r.item
	// A pipeline that works in a microVM of its own gets it before its first session starts.
	if o.EachInVM && item.SessionID == "" && item.UnsureRequest == "" {
		// The account is read before the VM is made, as it is again before the session starts.
		if _, err := r.s.chatPrincipal(r.uid); err != nil {
			wrote := false
			after, err := r.s.outcomeStep(r.uid, o.ID, setOutcomeSession(item, "failed", "Not started: this account can no longer start sessions.", &wrote, nil))
			if err == nil && wrote {
				r.s.auditPipeline(after, item.Key)
			}
			return true, err == nil
		}
		if needsVM(o, item) {
			// Making a VM is the machine's work too, so it waits for the pipeline's turn.
			placed, proceed := r.s.takePlace(r.ctx, o, item)
			if !placed {
				return true, proceed
			}
			item.Place = "held"
		}
		var ready, keep bool
		if o, item, ready, keep = r.s.prepareVM(r.ctx, o, item); !ready {
			return true, keep
		}
	}
	r.o, r.item = o, item
	return false, false
}

func (r *outcomeRun) prepareLaunch() (done, proceed bool) {
	s, ctx, uid, o, item := r.s, r.ctx, r.uid, r.o, r.item
	// The machine, project and folder this pipeline works on: its microVM's once it has one.
	agentID, projectID, dir := o.MachineFor(item)
	r.agentID, r.projectID, r.dir = agentID, projectID, dir
	// A pipeline that works in a microVM of its own never starts on the machine itself, whatever else its record says:
	// without a VM that is ready, it is not started at all.
	if needsVM(o, item) {
		return true, r.fail("failed", "Not started: this pipeline works in a microVM of its own and has none ready, so it was not started on the machine itself. Try again to make its VM.")
	}
	launch := OutcomeLaunch{AgentID: agentID, RequestID: item.RequestID, Title: item.Title, Tool: o.Tool, Model: o.Model, Provider: o.Provider, Trust: o.Trust, Yolo: o.Yolo, PullLatest: o.PullLatest, Dir: dir, ProjectID: projectID, Prompt: item.Prompt, Images: append([]string(nil), o.Images...)}
	goal := OutcomeGoal(o.Objective, item.Title)
	staged := len(item.Stages) > 0 && item.Stage < len(item.Stages)
	// A launch recorded before it was sent that never reached the machine
	// (the controller stopped first), or that the machine refused, has
	// nothing to take up, and holds back neither the merge gate nor
	// balancing. The record is hidden from an account that may not start
	// sessions, so it is read only while this one may.
	if item.UnsureRequest != "" && item.SessionID == "" {
		if _, err := s.chatPrincipal(uid); err == nil && !s.launchSent(uid, agentID, item.UnsureRequest) {
			if _, err := s.outcomeStep(uid, o.ID, setOutcomeSession(item, item.State, item.Note, &r.wrote, func(row *store.GafferOutcomeSession) { row.UnsureRequest = "" })); err != nil {
				return true, false
			}
			if !r.wrote {
				return true, true
			}
			item.UnsureRequest = ""
		}
	}
	r.item = item
	r.launch, r.goal, r.staged = launch, goal, staged
	if staged {
		if d, p, ok := r.prepareStaged(); ok {
			return d, p
		}
	}
	launch = r.launch
	staged = r.staged
	if item.WorkDir != "" {
		// A later stage, or a step started again, works where the first one
		// did. It is not a new project launch, so it gets no worktree of its own.
		launch.Dir, launch.ProjectID, launch.LinkProjectID = item.WorkDir, "", projectID
		r.launch = launch
	}
	// The account is read again before every session: a person who lost
	// write access after approving starts nothing more.
	if _, err := s.chatPrincipal(uid); err != nil {
		return true, r.fail("failed", "Not started: this account can no longer start sessions.")
	}
	// A session Gaffer has no room to follow is not started, or it would run
	// with nobody looking after it. The pipeline waits for a goal to free a place.
	if item.SessionID == "" && item.UnsureRequest == "" {
		if active, err := s.store.ActiveGafferGoalsFor(uid); err == nil && active >= store.MaxActiveGafferGoals {
			note := "Waiting for room: Gaffer follows at most " + strconv.Itoa(store.MaxActiveGafferGoals) + " sessions at once. This starts when one of them is finished, stopped or paused."
			if item.Note != note || !item.NoRoom {
				if _, err := s.outcomeStep(uid, o.ID, setOutcomeSession(item, "waiting", note, &r.wrote, func(row *store.GafferOutcomeSession) {
					row.NoRoom = true
					if row.Place == "plan" {
						row.Place, row.PlanResets = "waiting", 0
					}
					row.MergeHeldSince = 0 // Past the merge gate: it waits for room, not for GitHub.
					// The agent of a microVM that was just made is not started yet: its step waits again, as after a stop.
					if vm := row.VM; row.Stage == 0 && vm != nil && len(vm.Steps) > 0 {
						vm.Steps[len(vm.Steps)-1].State = "stopped"
					}
				})); err != nil {
					return true, false
				}
			}
			select {
			case <-ctx.Done():
				return true, false
			case <-time.After(outcomeFollowEvery):
			}
			return true, true
		}
		if placed, proceed := s.takePlace(ctx, o, item); !placed {
			return true, proceed
		}
		// Asked only here, past the merge gates: a merge stage that starts no agent runs nothing on YOLO.
		if refused, proceed := s.startsOnYolo(o, item); refused {
			return true, proceed
		}
	}
	return false, false
}

// prepareStaged fills the launch from the stage in hand and runs the stage's merge gates.
// ok says the caller must return proceed now.
func (r *outcomeRun) prepareStaged() (done, proceed, ok bool) {
	s, ctx, uid, o, item := r.s, r.ctx, r.uid, r.o, r.item
	launch := r.launch
	stage := item.Stages[item.Stage]
	stageLabel := stage.Label()
	launch.SkillScope = "factory:" + o.ID + ":" + item.Key + ":" + strconv.Itoa(item.Stage)
	launch.RequestID, launch.Tool, launch.Model, launch.Provider = stage.RequestID, stage.Tool, stage.Model, stage.Provider
	launch.Yolo = stageYolo(o, stage)
	for _, sk := range stage.SkillGuidance {
		if sk.Mode == skillbuddy.ModeInstalled {
			launch.InstalledSkills = append(launch.InstalledSkills, sk.Name)
		}
	}
	prompt, fits := stagePrompt(o, item, item.Stage)
	if !fits {
		// Sent cut, a skill would reach the worker half told: the stage says why it did not start.
		if item.Stage > 0 {
			return true, r.fail("unfollowed", "The "+stageLabel+" stage was not started: its skills, instructions and acceptance criteria do not fit in one opening prompt. Remove a skill from the stage or shorten the criteria, then try again."), true
		}
		return true, r.fail("failed", "Not started: the "+stageLabel+" stage's skills, instructions and acceptance criteria do not fit in one opening prompt. Remove a skill from the stage or shorten the criteria, then try again."), true
	}
	launch.Prompt = prompt
	launch.Effort = stage.Effort
	launch.Trust = o.Trust && (stage.Tool == "opencode" || stage.Tool == "antigravity")
	// A custom stage's name can be long: the pipeline's title gives way so the whole stays a valid title.
	launch.Title = clipBytes(item.Title, min(60, terminalproto.MaxTitleRunes-3-utf8.RuneCountInString(stageLabel))) + " · " + stageLabel
	goal := StageGoal(o.Objective, item.Title, stage)
	if commit := acceptedCommit(item); stage.Kind == "merge" && commit != "" {
		goal += pinnedMerge(commit)
	}
	if stage.Part != "" {
		// One part of a split stage: Gaffer follows it against the part's own brief.
		launch.Title = partTitle(item.Title, stageLabel, stage.Part)
		// The brief is clipped hard here so a long title, objective and part name cannot take the goal past the 2,000 bytes a goal may hold.
		goal += "\nThis session does one part of the stage only, “" + clipBytes(stage.Part, 80) + "”: " + clipBytes(stage.Brief, 400) + " Hand over when this part is done; the stage's other parts are done in sessions of their own."
	}
	// The merge gate holds on every path into the merge stage, not only on
	// a hand-over: a pipeline tried again at its merge stage, or one whose
	// first stage is the merge, waits for the person like any other.
	if stage.Kind == "merge" && awaitsDelivery(item) {
		after, err := s.outcomeStep(uid, o.ID, setOutcomeSession(item, "delivery_review", deliveryWaitNote, &r.wrote, func(row *store.GafferOutcomeSession) { row.ReviewRevision++ }))
		if err == nil && r.wrote {
			s.auditPipeline(after, item.Key)
		}
		return true, err == nil, true
	}
	waits := stage.Kind == "merge" && !item.MergeApproved && !MergesByItself(o, item)
	// A merge that may not start now asks GitHub nothing meanwhile.
	if stage.Kind == "merge" && !waits && item.SessionID == "" && item.UnsureRequest == "" {
		if held, proceed := s.queueHeld(ctx, o, item); held {
			return true, proceed, true
		}
		if note, resets := s.planUsedUp(o, item); note != "" {
			return true, s.waitInLine(ctx, o, item, "plan", note, resets), true
		}
		// GitHub is asked about a held merge once every checksEvery; what the person does is still seen at every look.
		if item.MergeHeldSince > 0 && time.Since(time.UnixMilli(item.MergeHeldSince)) > checksEvery && mergeAsked(ctx, item) {
			return true, passOver(ctx, item.Key, outcomeFollowEvery), true
		}
	}
	// A merge stage that already ran a session may have merged before it
	// ended. A merge GitHub already has is not made again: the stage is
	// recorded done and the pipeline moves on, with no approval to ask for.
	// So may a person or another stage's agent have, once there is a pull
	// request; one that still waits for its approval with none known asks
	// nothing (reconcileReady does).
	if stage.Kind == "merge" && (!waits || stage.StartedAt > 0 || item.PullNumber > 0) && item.SessionID == "" && item.UnsureRequest == "" {
		if pull, elsewhere := s.mergedPull(ctx, o, item); pull != nil {
			// Merged at a commit nobody accepted: it is not called accepted.
			// The person reviews what merged; nothing is merged again.
			if !acceptedAt(item, pull.HeadOID) {
				after, err := s.outcomeStep(uid, o.ID, setOutcomeSession(item, "delivery_review", mergedUnreviewedNote(elsewhere), &r.wrote, func(row *store.GafferOutcomeSession) {
					row.DeliveryAccepted, row.MergeApproved = false, false
					row.ReviewRevision++
				}))
				if err == nil && r.wrote {
					s.auditPipeline(after, item.Key)
				}
				return true, err == nil, true
			}
			at, now, merged := item.Stage, time.Now().UnixMilli(), false
			after, err := s.outcomeStep(uid, o.ID, func(o *store.GafferOutcome) bool {
				merged = false
				for i := range o.Sessions {
					row := &o.Sessions[i]
					if row.Key != item.Key || row.Stage != at || at >= len(row.Stages) || row.SessionID != "" || row.UnsureRequest != "" || !controllerHolds(row.State) || row.SendBacks != item.SendBacks {
						continue
					}
					row.Stages[at].State, row.Stages[at].EndedAt, row.Stages[at].ClosedBy = "done", now, "github"
					row.Stages[at].Summary = clipBytes("Already merged on GitHub, so no merge session was started: "+pull.URL+elsewhere, maxHandoverBytes)
					row.State, row.Note, row.UpdatedAt = "advancing", "Already merged on GitHub. Nothing was merged again."+elsewhere, now
					merged = true
					return true
				}
				return false
			})
			if err == nil && merged {
				s.auditPipeline(after, item.Key)
			}
			return true, err == nil, true
		}
	}
	if waits {
		return true, r.fail("ready_to_merge", mergeWaitNote(item)), true
	}
	// What merges is what was accepted, as GitHub has it now. A commit that
	// arrived after the acceptance, criteria reworded since, or a pull
	// request that a conflict, a check, a review thread or a reviewer now
	// holds back:
	// the delivery goes back to the person, and so does the merge approval.
	// A pipeline with no criteria is held on the required checks alone.
	if stage.Kind == "merge" && item.SessionID == "" && item.UnsureRequest == "" {
		if stands, note, wait, feedback := s.acceptedStillStands(ctx, o, item); wait {
			// Checks still running: the acceptance stands and the merge waits for them.
			// Its place on the machine goes to another pipeline meanwhile.
			if item.Note != note || item.Place != "" || item.MergeHeldSince == 0 {
				if _, err := s.outcomeStep(uid, o.ID, setOutcomeSession(item, item.State, note, &r.wrote, func(row *store.GafferOutcomeSession) {
					row.Place = ""
					if row.MergeHeldSince == 0 {
						row.MergeHeldSince = time.Now().UnixMilli()
					}
				})); err != nil {
					return true, false, true
				}
			}
			return true, passOver(ctx, item.Key, outcomeFollowEvery), true
		} else if !stands && len(item.Criteria) == 0 {
			// No acceptance to undo: the merge goes back to the person, its approval taken back.
			after, err := s.outcomeStep(uid, o.ID, setOutcomeSession(item, "ready_to_merge", note, &r.wrote, func(row *store.GafferOutcomeSession) {
				row.MergeApproved = false
			}))
			if err == nil && r.wrote {
				s.auditPipeline(after, item.Key)
			}
			return true, err == nil, true
		} else if !stands {
			// What the worker can put right goes back to the work, within
			// the send-back limit; anything else, or past it, to the person.
			if s.gateSendsBack(uid, o, item, feedback) {
				return true, true, true
			}
			if len(feedback) > 0 && item.SendBacks >= maxSendBacks {
				note = strings.TrimSuffix(note, "Nothing merges until you accept the delivery again.") + "It has been sent back " + strconv.Itoa(item.SendBacks) + " times, the most it is sent back without you. " + sendBackHistory(item) + "Nothing merges until you accept the delivery again."
			}
			after, err := s.outcomeStep(uid, o.ID, setOutcomeSession(item, "delivery_review", note, &r.wrote, func(row *store.GafferOutcomeSession) {
				row.DeliveryAccepted, row.MergeApproved = false, false
				row.ReviewRevision++
			}))
			if err == nil && r.wrote {
				s.auditPipeline(after, item.Key)
			}
			return true, err == nil, true
		}
	}
	// A stage about to start runs on its backup when its first choice's
	// plan is running low and the backup's has more left. A launch that
	// was asked for and not answered is left on what it was asked on.
	if item.SessionID == "" && item.UnsureRequest == "" {
		if next, changed := s.balanceStage(o, item, stage); changed {
			at := item.Stage
			if _, err := s.outcomeStep(uid, o.ID, func(o *store.GafferOutcome) bool {
				for i := range o.Sessions {
					if row := &o.Sessions[i]; row.Key == item.Key && row.Stage == at && at < len(row.Stages) && row.Stages[at].RequestID == stage.RequestID {
						row.Stages[at].Tool, row.Stages[at].Model, row.Stages[at].Effort, row.Stages[at].Provider = next.Tool, next.Model, next.Effort, next.Provider
						row.Stages[at].First, row.Stages[at].Balanced = next.First, next.Balanced
						row.Stages[at].Rebalanced = row.Stages[at].Rebalanced || next.Rebalanced
						row.Stages[at].EffortNotOffered = next.EffortNotOffered
						return true
					}
				}
				return false
			}); err != nil {
				return true, false, true
			}
			stage = next
			launch.Tool, launch.Model, launch.Provider, launch.Effort = stage.Tool, stage.Model, stage.Provider, stage.Effort
			launch.Trust = o.Trust && (stage.Tool == "opencode" || stage.Tool == "antigravity")
			if stage.Balanced != "" {
				s.audit(uid, "gaffer-stage-balanced", map[string]any{"outcome": o.ID, "pipeline": item.Key, "stage": stage.Label(), "tool": stage.Tool, "reason": stage.Balanced})
			}
		}
		// An effort the machine's last report says the agent does not offer
		// is not asked for: the stage starts on the nearest lower level the
		// agent lists, or on its default.
		if item.SessionID == "" && item.UnsureRequest == "" {
			if notOffered, instead := s.effortNotReported(uid, r.agentID, launch.Tool, launch.Model, launch.Effort); notOffered && s.dropStageEffort(o, item.Key, item.Stage, stage.Label(), launch, instead, "", "reported") {
				if stage.EffortNotOffered == "" {
					stage.EffortNotOffered = launch.Effort
				}
				launch.Effort, stage.Effort = instead, instead
			}
		}
		r.droppedEffort = launch.Effort == "" && stage.EffortNotOffered != ""
	}
	r.launch, r.goal = launch, goal
	return false, false, false
}

func (r *outcomeRun) launchSession() (sessionID string, done, proceed bool) {
	s, ctx, uid, o, item := r.s, r.ctx, r.uid, r.o, r.item
	launch, staged := r.launch, r.staged
	agentID, droppedEffort := r.agentID, r.droppedEffort
	// The request is recorded before it is sent: a lost answer or a restart
	// then takes this request up instead of starting a second session.
	inFlight, set := item.UnsureRequest, setOutcomeSession
	if inFlight == "" {
		// Nothing was sent yet, so a stop holds. One that was sent is taken up all the same: its session may be running.
		inFlight, set = launch.RequestID, setUnlessStopped
	}
	change := set(item, "starting", "Starting the session…", &r.wrote, func(row *store.GafferOutcomeSession) { row.UnsureRequest, row.MergeHeldSince = inFlight, 0 })
	if _, err := s.outcomeStep(uid, o.ID, func(o *store.GafferOutcome) bool {
		r.wrote = false
		for _, row := range o.Sessions {
			// What is asked for now is still what the record asks for, and a merge is still wanted.
			if row.Key == item.Key && item.UnsureRequest == "" && (launchRequest(row) != launch.RequestID ||
				staged && item.Stages[item.Stage].Kind == "merge" && (!HeldAtMerge(*o, row) || !mergeWanted(*o, row))) {
				return false
			}
		}
		return change(o)
	}); err != nil {
		return "", true, false
	}
	if !r.wrote {
		// Stopped, sent back or changed by the person before anything was asked for: the record is read again.
		return "", true, true
	}
	s.mu.Lock()
	starter := s.starter
	s.mu.Unlock()
	if starter == nil {
		return "", true, false
	}
	// ask makes one launch request. unknown says the answer tells nothing
	// about whether a session started: the request reached the machine and
	// no answer came back.
	ask := func(request string) (id, dir string, err error, unknown bool) {
		in := launch
		in.RequestID = request
		startCtx, cancel := context.WithTimeout(ctx, outcomeStartWait)
		defer cancel()
		id, dir, err = starter.StartOutcomeSession(startCtx, uid, in)
		if err == nil {
			return id, dir, nil, false
		}
		unknown = errors.Is(err, ErrLaunchUnknown) || startCtx.Err() != nil
		return id, dir, err, unknown && s.launchSent(uid, agentID, request)
	}
	var started, workDir string
	var err error
	unsure, unknown := item.UnsureRequest, false
	// launchedYolo is the approval mode the session in hand was started on.
	launchedYolo := launch.Yolo
	if unsure == launch.RequestID {
		unsure = ""
	}
	if unsure != "" {
		// An earlier launch was not answered and may have started its
		// session all the same. Its request is asked again first: a session
		// it started is taken up. A machine that cannot be reached now says
		// nothing about it, so the request is kept.
		started, workDir, err, unknown = ask(unsure)
		if ctx.Err() != nil {
			return "", true, false
		}
		if err != nil && !unknown {
			// A request asked again with anything changed since (the person
			// put the outcome on YOLO, say) is refused whether or not it
			// started a session, so its record decides, not the refusal.
			if op, opErr := s.store.TerminalOperationFor(uid, agentID, "create", unsure); opErr == nil && op.State != "failed" {
				held, heldErr := s.store.TerminalSessionFor(uid, op.SessionID)
				unplaced := held.WorktreePath == "" && op.Create != nil && op.Create.Worktree != ""
				switch {
				case heldErr == nil && unplaced && s.sessionRunning(uid, held.ID):
					unknown, err = true, ErrFolderUnknown
				case heldErr == nil && s.sessionRunning(uid, held.ID):
					started, workDir, err, launchedYolo = held.ID, held.WorktreePath, nil, held.Yolo
					if workDir == "" {
						workDir = held.Dir
					}
				case heldErr != nil || !held.State.Closed():
					unknown = true
				default:
					// It did start, and has ended since. That is not a launch
					// that started nothing: a new session is started only when
					// the person tries again, never in its place unasked.
					state, note := "failed", "The session did start, and has ended since. Try again to start it afresh."
					if staged && item.Stage > 0 {
						state, note = "unfollowed", "The "+item.Stages[item.Stage].Label()+" stage did start, and its session has ended since. Try again to start it afresh."
					}
					after, stepErr := s.outcomeStep(uid, o.ID, setOutcomeSession(item, state, note, &r.wrote, func(row *store.GafferOutcomeSession) {
						row.UnsureRequest = ""
						// Nobody can tell what an ended merge session did, so its merge is approved again.
						if staged && item.Stages[item.Stage].Kind == "merge" {
							row.MergeApproved = false
						}
					}))
					if stepErr == nil && r.wrote {
						s.auditPipeline(after, item.Key)
					}
					return "", true, stepErr == nil
				}
			} else if opErr != nil {
				unknown = s.launchSent(uid, agentID, unsure)
			}
		}
		if err != nil && !unknown {
			// That launch is known not to have started. The pipeline goes
			// round again with nothing in flight, so the merge gate and
			// balancing it was spared are run before anything new is sent.
			_, stepErr := s.outcomeStep(uid, o.ID, setOutcomeSession(item, "starting", "Starting the session…", &r.wrote, func(row *store.GafferOutcomeSession) { row.UnsureRequest = "" }))
			if stepErr == nil && !r.wrote {
				stepErr = s.startedNothing(uid, o.ID, item.Key, unsure)
			}
			return "", true, stepErr == nil
		}
	}
	if unsure == "" {
		started, workDir, err, unknown = ask(launch.RequestID)
		// A start refused because the agent did not confirm the chosen
		// effort started nothing and sent no prompt. It is asked for again
		// on the nearest lower level of the agent's chat, when the chat
		// does not list the refused one, and then without an effort, on
		// the agent's default, each time under a request of its own: the refused one stays refused on the machine, and is
		// replaced on the stage before it is sent, so a restart sends the
		// new request again and takes up what it started. A launch that
		// asked for no effort is never asked for twice, unless its stage's
		// effort was dropped already: the refusal is then the one recorded
		// for its old request, answered again.
		for err != nil && !unknown && staged && (launch.Effort != "" || droppedEffort) && errors.Is(err, ErrEffortNotOffered) && ctx.Err() == nil {
			droppedEffort = false
			_, instead := s.chatLacksEffort(uid, agentID, launch.Tool, launch.Effort)
			fresh, idErr := newChatID()
			if idErr != nil || !s.dropStageEffort(o, item.Key, item.Stage, item.Stages[item.Stage].Label(), launch, instead, fresh, "refused") {
				break
			}
			launch.RequestID, launch.Effort = fresh, instead
			started, workDir, err, unknown = ask(launch.RequestID)
		}
		if err != nil && !unknown {
			// An error can come after the session started: reet's own, or a refusal of a request asked again.
			// The launch's record decides, so that Try again takes that session up and starts no second one.
			open, openErr := s.store.TerminalCreateOpenFor(uid, agentID, launch.RequestID)
			unknown = open || openErr != nil
		}
		if unknown {
			unsure = launch.RequestID
		}
	}
	if ctx.Err() != nil {
		// The same request ID is sent again after a restart, so a launch
		// whose answer was lost is adopted, not repeated.
		return "", true, false
	}
	if until, _ := ctx.Value(resumeUntil{}).(time.Time); errors.Is(err, ErrLaunchUnknown) && time.Now().Before(until) {
		// The controller has just started and machines are still reconnecting:
		// the launch is asked for again instead of being given up.
		select {
		case <-ctx.Done():
			return "", true, false
		case <-time.After(outcomeFollowEvery):
		}
		return "", true, true
	}
	if errors.Is(err, ErrLaunchUnknown) && unsure == "" && s.machineAway(o, item) != "" {
		// The machine went away before this was sent: it waits for the machine, as it would have.
		return "", true, true
	}
	if err != nil {
		state, note := "failed", "Not started: "+clipBytes(err.Error(), 400)
		if staged && item.Stage > 0 {
			state, note = "unfollowed", "The "+item.Stages[item.Stage].Label()+" stage was not started: "+clipBytes(err.Error(), 400)
		}
		// A machine that is away is said to be, rather than in the words of a refusal that asks for a retry.
		reason := clipBytes(err.Error(), 300)
		if host := s.machineAway(o, item); host != "" {
			reason = host + " is not connected."
		} else if !strings.HasSuffix(reason, ".") {
			reason += "."
		}
		asked := "The session"
		if staged && item.Stage > 0 {
			asked = "The " + item.Stages[item.Stage].Label() + " stage"
		}
		switch {
		case unsure == launch.RequestID:
			note = asked + " was asked for, and reet cannot tell whether it started: " + reason + " Check the machine once it can be reached: a session that did start is taken up, not started twice."
		case unsure != "":
			note = asked + " was not asked for again: " + reason + " reet cannot tell whether an earlier launch started it. Check the machine once it can be reached: a session that did start is taken up."
		}
		after, stepErr := s.outcomeStep(uid, o.ID, setOutcomeSession(item, state, note, &r.wrote, func(row *store.GafferOutcomeSession) {
			row.UnsureRequest = unsure
			// An approval was of the merge that was asked for. One known to
			// have started nothing is asked again, so Try again waits at
			// Ready to merge. A launch that may have started is taken up.
			if staged && item.Stages[item.Stage].Kind == "merge" && unsure == "" {
				row.MergeApproved = false
			}
		}))
		if stepErr == nil && r.wrote {
			s.auditPipeline(after, item.Key)
		}
		// Its record decides, not the error: a session may have started all the same.
		if stepErr == nil && !r.wrote && unsure == "" && !s.launchSent(uid, agentID, launch.RequestID) {
			stepErr = s.startedNothing(uid, o.ID, item.Key, launch.RequestID)
		}
		return "", true, stepErr == nil
	}
	sessionID = started
	// The launch took a while. The session is put in Gaffer's care only if
	// the pipeline is still the controller's to start and still asks for
	// this launch. If the person stopped it meanwhile, their stop stands:
	// the session is kept on the record, so it can be found and tried
	// again, and nothing follows it.
	kept, left := false, false
	// The person may have put the outcome on YOLO, or taken it off, while
	// this launch was in flight: the session then started on the old choice.
	yoloNow := launch.Yolo
	after, err := s.outcomeStep(uid, o.ID, func(o *store.GafferOutcome) bool {
		kept, left = false, false
		yoloNow = o.Yolo
		if staged {
			for _, row := range o.Sessions {
				if row.Key == item.Key && item.Stage < len(row.Stages) {
					yoloNow = stageYolo(*o, row.Stages[item.Stage])
				}
			}
		}
		for i := range o.Sessions {
			row := &o.Sessions[i]
			if row.Key != item.Key {
				continue
			}
			request := row.RequestID
			if len(row.Stages) > 0 && row.Stage < len(row.Stages) {
				request = row.Stages[row.Stage].RequestID
			}
			if request != launch.RequestID || row.SessionID != "" {
				return false
			}
			if controllerHolds(row.State) {
				row.State, row.Note, kept = "starting", "Started. Putting it in Gaffer’s care…", true
			} else {
				row.State, row.Note, left = "unfollowed", "Started, but not followed: this outcome was stopped while its session was starting. Look after it from the floor.", true
			}
			row.SessionID, row.UpdatedAt, row.UnsureRequest = sessionID, time.Now().UnixMilli(), ""
			if row.WorkDir == "" {
				row.WorkDir = workDir
			}
			if row.Stage < len(row.Stages) {
				row.Stages[row.Stage].SessionID, row.Stages[row.Stage].State, row.Stages[row.Stage].StartedAt = sessionID, "running", time.Now().UnixMilli()
			}
			return true
		}
		return false
	})
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return "", true, false
	}
	if (kept || left) && yoloNow != launchedYolo {
		s.mu.Lock()
		setter, _ := s.starter.(SessionYolo)
		s.mu.Unlock()
		switched := false
		if setter != nil {
			setCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
			switched = setter.SetOutcomeSessionYolo(setCtx, uid, sessionID, yoloNow) == nil
			cancel()
		}
		s.audit(uid, "gaffer-session-yolo", map[string]any{"outcome": o.ID, "pipeline": item.Key, "session": sessionID, "on": yoloNow, "switched": switched, "reason": "The outcome's approvals were changed while this session was starting."})
	}
	if left {
		s.auditPipeline(after, item.Key)
	}
	if !kept {
		if !left {
			// The outcome was deleted, or the pipeline asks for another
			// launch by now: nothing refers to this session, so it is ended
			// instead of being left to run with nobody looking.
			s.endFinishedSession(ctx, o, item.Key, sessionID, "Its pipeline was stopped while the session was starting.")
		}
		return "", true, true
	}
	return sessionID, false, true
}

func (r *outcomeRun) followSession(sessionID string) bool {
	s, ctx, uid, o, item := r.s, r.ctx, r.uid, r.o, r.item
	staged, goal := r.staged, r.goal
	unfollowed := func(reason string) bool {
		return r.fail("unfollowed", "Started, but not followed: "+clipBytes(reason, 400)+" Look after it from the floor.")
	}
	c, err := s.CreateConversation(uid, ConversationInput{SessionID: sessionID, ProviderID: o.ProviderID})
	if err != nil {
		if errors.Is(err, ErrUnavailable) && ctx.Err() != nil {
			return false
		}
		return unfollowed(outcomeReason(err))
	}
	cid := c.Conversation.ID
	followed := func() bool {
		note := "Started and followed. Gaffer waits for its first progress."
		if staged {
			note = "The " + item.Stages[item.Stage].Label() + " stage is under way."
		}
		after, err := s.outcomeStep(uid, o.ID, setOutcomeSession(item, "following", note, &r.wrote, func(row *store.GafferOutcomeSession) {
			row.ConversationID = cid
			if row.Stage < len(row.Stages) {
				row.Stages[row.Stage].ConversationID = cid
			}
		}))
		if err == nil && r.wrote {
			s.auditPipeline(after, item.Key)
			// Staged or not, the session is asked what it is running.
			s.checkStageChoice(ctx, o, item.Key, item.Stage, sessionID)
			if staged && item.Stage > 0 {
				// The stage before worked in a session of its own, which the
				// pipeline has finished with. It is ended here as well as where
				// the stage was moved on, so a controller that restarted in
				// between does not leave it running.
				if before := item.Stages[item.Stage-1].SessionID; before != "" && before != sessionID {
					s.endFinishedSession(ctx, o, item.Key, before, "The "+item.Stages[item.Stage].Label()+" stage started in a session of its own.")
				}
			}
		}
		if err == nil && !r.wrote {
			// The person stopped the pipeline while its goal was being set: nothing follows it.
			s.stopPipelineGoal(uid, cid, stoppedFollowingNote)
		}
		return err == nil
	}
	deadline := time.Now().Add(outcomeFollowWait)
	for {
		v, err := s.Goal(uid, cid)
		if err != nil {
			return unfollowed(outcomeReason(err))
		}
		// A goal that was closed (the person stopped following, or an earlier
		// stage was handed over) is replaced; one still in hand is the person's.
		var replaces int64
		if v.Goal != nil {
			switch {
			case v.Goal.State == "stopped" || v.Goal.State == "completed":
				replaces = v.Goal.Revision
			case v.Goal.Text == goal:
				// This stage's own goal: the controller set it and stopped
				// before it could record that. It is taken up, not refused.
				return followed()
			default:
				return unfollowed("This session already has a goal.")
			}
		}
		if v.RequiresProviderAccess {
			// Switched off since the plan was approved: setting the goal would switch it back on.
			return unfollowed("This outcome’s Gaffer provider is no longer allowed session text and code. Allow both in Gaffer settings, then try this pipeline again.")
		}
		if v.SetupAllowed {
			in := GoalSetupInput{GoalInput: GoalInput{GoalPins: v.Pins, Text: goal, MaxReviews: o.MaxReviews, Hours: o.Hours}, ConversationRevision: v.ConversationRevision, Confirmed: true, Action: "start"}
			in.Revision = replaces
			_, err = s.SetupGoal(uid, cid, in)
			if err == nil {
				return followed()
			}
			if errors.Is(err, ErrUnavailable) && ctx.Err() != nil {
				return false
			}
			if !errors.Is(err, store.ErrGafferConflict) {
				return unfollowed(outcomeReason(err))
			}
			// A revision moved between the read and the setup; read it again.
		}
		if time.Now().After(deadline) {
			// The goal view's own reason describes missing grants, which this
			// setup would have granted; the truth is that the chat never came up.
			return unfollowed("Its chat was not ready for follow-up in time.")
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(outcomeFollowEvery):
		}
	}
}

// startedNothing records on a pipeline that the person stopped meanwhile that
// its launch is known to have started nothing, so neither its sentence nor
// Try again takes it for one that may have.
func (s *Service) startedNothing(uid int64, id, key, request string) error {
	_, err := s.outcomeStep(uid, id, func(o *store.GafferOutcome) bool {
		for i := range o.Sessions {
			if row := &o.Sessions[i]; row.Key == key && row.SessionID == "" && row.UnsureRequest == request {
				row.UnsureRequest = ""
				if row.State == "cancelled" {
					row.Note = stoppedFirstNote
				}
				return true
			}
		}
		return false
	})
	return err
}

// launchSent reports whether a launch request may have started a session.
// The starter records a create under its request before it sends it, so a
// request with no such record was never sent, and one recorded as refused
// started nothing. A record that cannot be read may have, and so may one that
// is open but hidden from an account that may not start sessions now.
func (s *Service) launchSent(uid int64, agent, request string) bool {
	op, err := s.store.TerminalOperationFor(uid, agent, "create", request)
	if errors.Is(err, store.ErrRemoteNotFound) {
		open, openErr := s.store.TerminalCreateOpenFor(uid, agent, request)
		return open || openErr != nil
	}
	return err != nil || op.State != "failed"
}

// endUnansweredLaunch ends the session a launch that was not answered
// started, once its pipeline has given that launch up: nothing would take
// the session up or follow it.
func (s *Service) endUnansweredLaunch(o store.GafferOutcome, key, request, reason string) {
	if request == "" {
		return
	}
	agentID := o.AgentID
	for _, item := range o.Sessions {
		if item.Key == key {
			agentID, _, _ = o.MachineFor(item)
		}
	}
	if op, err := s.store.TerminalOperationFor(o.OwnerID, agentID, "create", request); err == nil && op.State != "failed" {
		s.endFinishedSession(context.Background(), o, key, op.SessionID, reason)
	}
}

func outcomeReason(err error) string {
	var bad *Invalid
	switch {
	case errors.As(err, &bad):
		return bad.Message
	case errors.Is(err, store.ErrGafferGoalLimit):
		// Reached only when another outcome took the last place after this one's check.
		return err.Error() + "."
	case errors.Is(err, store.ErrNotFound):
		return "Its chat is not available to Gaffer."
	case errors.Is(err, ErrUnavailable):
		return "Gaffer is not available on this controller just now."
	}
	return err.Error()
}
