package gaffer

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// Balancing spreads an outcome's stages across the plans the person pays for.
// A stage runs on its first choice until that agent's plan is running low in
// its tightest window; it then runs on the backup the person chose for it, if
// the backup's plan has more left. Nothing else is ever chosen for a stage.
const (
	// DefaultBalanceBelow is how much of a plan must be left, as a whole
	// percentage, for a stage to stay on its first choice, unless the person
	// chose another figure. MinBalanceBelow and MaxBalanceBelow bound theirs.
	DefaultBalanceBelow = 20
	MinBalanceBelow     = 5
	MaxBalanceBelow     = 90
	// balanceFreshFor is how old a machine's plan figures may be and still
	// move a stage. Windows start again; older figures decide nothing.
	balanceFreshFor = 6 * time.Hour
	// A reading older than balanceRefreshAfter is asked for again before a
	// stage is judged on it, at most once per machine per balanceRefreshEvery,
	// and for no longer than balanceRefreshWait.
	balanceRefreshAfter = 30 * time.Minute
	balanceRefreshEvery = 10 * time.Minute
	balanceRefreshWait  = 5 * time.Second
)

// AccountRefresher asks a machine to read its agents' plan limits afresh and
// keep the answer. It returns at once for a machine that is not connected.
type AccountRefresher func(ctx context.Context, uid int64, machine string) error

// SetAccountRefresher lets the balancer refresh a stale reading itself. With
// none set, balancing uses the kept reading as it is.
func (s *Service) SetAccountRefresher(r AccountRefresher) { s.refresher.Store(&r) }

// refreshStale asks for a new reading when the kept one is old or missing
// (checkedAt 0), or was made before an agent there stopped at its usage limit, and ignores the answer: an error leaves the old reading in
// use. The call runs detached with the machine call's own time limit, so a
// slow answer is still kept for the next stage; the balancer waits at most
// balanceRefreshWait for it. Only the slot check holds a lock. One slot is
// kept per machine of an account, so they do not pile up. The slot is used
// even for an offline machine: the refresher answers that at once. Age is
// the reading's CheckedAt, when the machine last answered, not a single
// account's LimitsAt, which planLeft still judges separately.
func (s *Service) refreshStale(uid int64, machine string, checkedAt int64) bool {
	r := s.refresher.Load()
	now := time.Now()
	if r == nil || *r == nil {
		return false
	}
	key := strconv.FormatInt(uid, 10) + "/" + machine
	s.refreshMu.Lock()
	stopped := s.limitStops[key]
	if checkedAt > 0 && checkedAt >= stopped && now.Sub(time.UnixMilli(checkedAt)) <= balanceRefreshAfter {
		s.refreshMu.Unlock()
		return false
	}
	last, asked := s.refreshed[key]
	if asked && last.at.UnixMilli() >= stopped && now.Sub(last.at) < balanceRefreshEvery {
		select {
		case <-last.done:
			s.refreshMu.Unlock()
			return false
		default:
			// Another stage asked and the answer is on its way: this one waits for it too.
		}
	} else {
		last = accountRefresh{at: now, done: make(chan struct{})}
		if s.refreshed == nil {
			s.refreshed = map[string]accountRefresh{}
		}
		s.refreshed[key] = last
		go func() {
			defer close(last.done)
			_ = (*r)(context.Background(), uid, machine)
		}()
	}
	s.refreshMu.Unlock()
	wait := time.NewTimer(balanceRefreshWait)
	defer wait.Stop()
	select {
	case <-last.done:
	case <-wait.C:
	}
	return true
}

// accountRefresh is one ask for a machine's plan figures; done closes with its answer.
type accountRefresh struct {
	at   time.Time
	done chan struct{}
}

// limitStop remembers when an agent on a machine stopped at its usage limit:
// figures read before that may show a plan with something left. It is not kept
// through a restart, after which figures of up to balanceRefreshAfter are used.
func (s *Service) limitStop(uid int64, machine string, at int64) {
	key := strconv.FormatInt(uid, 10) + "/" + machine
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	if s.limitStops == nil {
		s.limitStops = map[string]int64{}
	}
	s.limitStops[key] = max(s.limitStops[key], at)
}

// planFigure is what is known of one agent's plan for one model.
type planFigure struct {
	signedIn bool
	// known is whether there are figures fresh enough to act on; left is then
	// the share left in the tightest window that applies, as a whole
	// percentage.
	known bool
	left  int
	// resets is when the windows with nothing left have all started again, in
	// epoch ms; zero when none is used up or the machine did not say.
	resets int64
	// guess is whether left comes from windows for other models only.
	guess bool
	// stale is whether there are figures, but too old to act on.
	stale bool
}

// planLeft reads an agent's plan from a machine's last answer. A window that
// covers one model counts only for a stage on that model, beside any window
// for the whole plan. A plan whose windows are all for something no model's
// name holds is judged by its tightest window: it has figures, and the least
// left is the safe reading.
func planLeft(accounts []terminalproto.AgentAccount, tool, model string, now time.Time) planFigure {
	for _, account := range accounts {
		if account.Tool != tool || account.State != terminalproto.AccountSignedIn {
			continue
		}
		out := planFigure{signedIn: true}
		if len(account.Limits) == 0 {
			return out
		}
		if account.LimitsState != terminalproto.AccountLimitsRead || account.LimitsAt <= 0 || now.Sub(time.UnixMilli(account.LimitsAt)) > balanceFreshFor {
			out.stale = true
			return out
		}
		name := strings.ToLower(model)
		tightest := 100
		current, unsaid := false, false
		// Other models counts only when no other labelled window names the model.
		named := false
		for _, limit := range account.Limits {
			if label := strings.ToLower(limit.Label); label != "" && label != strings.ToLower(terminalproto.AccountLimitOtherModels) && name != "" && strings.Contains(name, label) {
				named = true
			}
		}
		for _, limit := range account.Limits {
			// A reset invalidates the reading for that window.
			if limit.ResetsAt > 0 && !time.UnixMilli(limit.ResetsAt).After(now) {
				continue
			}
			current = true
			left := 100 - limit.UsedPercent
			tightest = min(tightest, left)
			if label := strings.ToLower(limit.Label); label != "" && (name == "" || !strings.Contains(name, label)) {
				if limit.Label != terminalproto.AccountLimitOtherModels || named || name == "" {
					continue
				}
			}
			if !out.known || left < out.left {
				out.known, out.left = true, left
			}
			if left <= 0 {
				out.resets, unsaid = max(out.resets, limit.ResetsAt), unsaid || limit.ResetsAt == 0
			}
		}
		if !current {
			out.stale = true
		} else if !out.known {
			out.known, out.left, out.guess = true, tightest, true
		}
		if unsaid {
			out.resets = 0
		}
		return out
	}
	return planFigure{}
}

func agentWords(a store.GafferStageAgent) string {
	name := terminalproto.ToolName(a.Tool)
	if name == a.Tool {
		name = store.AgentLabel(a.Tool)
	}
	if a.Model != "" {
		name += " (" + a.Model + ")"
	}
	return name
}

// validBalanceBelow reports whether n is a threshold a person may choose.
// Zero is none chosen.
func validBalanceBelow(n int) bool {
	return n == 0 || n >= MinBalanceBelow && n <= MaxBalanceBelow
}

// balanceChoice reports whether a stage should run on its backup, and why.
// below is the share of the first choice's plan under which it does.
func balanceChoice(accounts []terminalproto.AgentAccount, first, backup store.GafferStageAgent, below int, now time.Time) (bool, string) {
	if below == 0 {
		below = DefaultBalanceBelow
	}
	one := planForWorker(accounts, first, now)
	if !one.known || one.left >= below {
		return false, ""
	}
	two := planForWorker(accounts, backup, now)
	if !two.signedIn || two.known && two.left <= one.left {
		return false, ""
	}
	why := agentWords(first) + "’s plan had " + strconv.Itoa(one.left) + "% left, so this stage runs on " + agentWords(backup)
	if two.known {
		return true, why + ", which had " + strconv.Itoa(two.left) + "% left."
	}
	if two.stale {
		// Its figures are older than balanceFreshFor: they decide nothing.
		return true, why + ", whose plan figures are too old to go by."
	}
	// Signed in with a key, or on a plan reet reads no figures for: the
	// person chose it as the backup knowing that.
	return true, why + ", which has no plan figures to run low."
}

func planForWorker(accounts []terminalproto.AgentAccount, choice store.GafferStageAgent, now time.Time) planFigure {
	if choice.Tool == "cline" {
		// A ClinePass reading only describes requests billed to ClinePass.
		// A Cline default or third-party model uses its own provider.
		provider := choice.Provider
		if provider == "" {
			provider, _, _ = strings.Cut(choice.Model, "/")
		}
		if provider != "cline-pass" && provider != "clinepass" {
			return planFigure{}
		}
	}
	return planLeft(accounts, choice.Tool, choice.Model, now)
}

// balanceStage returns the stage as it should start: on its backup when the
// first choice's plan is running low, on its first choice otherwise, which
// puts back a stage that was balanced on an earlier start. changed is whether
// that differs from the stage as given.
func (s *Service) balanceStage(o store.GafferOutcome, item store.GafferOutcomeSession, stage store.GafferOutcomeStage) (store.GafferOutcomeStage, bool) {
	if stage.UsageFailover {
		return stage, false
	}
	spares := store.Spares(stage.Backup, stage.More)
	if len(spares) == 0 {
		return stage, false
	}
	// An effort dropped because the agent does not offer it is still the one
	// the person asked for: it is what the first choice goes back to, and what
	// tells a stage that stays where it is from one that moves.
	asked := askedEffort(stage)
	first := store.GafferStageAgent{Tool: stage.Tool, Model: stage.Model, Effort: asked, Provider: stage.Provider}
	if stage.First != nil {
		first = *stage.First
	}
	out := stage
	out.Tool, out.Model, out.Effort, out.Provider = first.Tool, first.Model, first.Effort, first.Provider
	out.First, out.Balanced = nil, ""
	// A pipeline in a microVM runs on that microVM's sign-ins, which need not be its host's.
	machine, _, _ := o.MachineFor(item)
	kept, ok, err := s.store.MachineAccountsFor(o.OwnerID, machine)
	if err == nil {
		if s.refreshStale(o.OwnerID, machine, kept.CheckedAt) {
			if again, ok2, err2 := s.store.MachineAccountsFor(o.OwnerID, machine); err2 == nil {
				kept, ok = again, ok2
			}
		}
	}
	if err == nil && ok {
		// The backups are tried in the order the person gave them: the first
		// one the machine can run, with more of its plan left than the first choice, does the stage.
		for _, spare := range s.runnable(o, item, spares) {
			if use, why := balanceChoice(kept.Accounts, first, spare, o.BalanceBelow, time.Now()); use {
				out.Tool, out.Model, out.Effort, out.Provider = spare.Tool, spare.Model, spare.Effort, spare.Provider
				out.First, out.Balanced = &first, why
				break
			}
		}
	}
	// Only what the launch is made of decides: the sentence in Balanced holds
	// plan figures that move between starts, and a stage already on its backup
	// is not rewritten, its dropped effort asked for again, for those alone.
	changed := out.Tool != stage.Tool || out.Model != stage.Model || out.Effort != asked || out.Provider != stage.Provider || (out.First == nil) != (stage.First == nil)
	if changed {
		// The record of a dropped effort was made for the agent the stage is
		// leaving; the one it moves to is asked for its own effort afresh.
		out.EffortNotOffered = ""
	}
	return out, changed
}

// differentWorker checks the billing source as well as the model and agent.
func differentWorker(stage store.GafferOutcomeStage, choice store.GafferStageAgent) bool {
	applied := stage.AppliedModel
	if applied == "" || stage.AppliedTool != stage.Tool {
		applied = stage.Model
	}
	return choice.Tool != stage.Tool || choice.Provider != stage.Provider || choice.Model != stage.Model && choice.Model != applied
}

// nextUsageBackup returns the first of spares, the stage's laterSpares, that is not what the stage is on.
func nextUsageBackup(stage store.GafferOutcomeStage, spares []store.GafferStageAgent) *store.GafferStageAgent {
	for _, spare := range spares {
		if differentWorker(stage, spare) {
			return &spare
		}
	}
	return nil
}

// laterSpares are the configured choices after the one the stage is on.
// If the person picked a model outside the list, the list starts at the top.
func laterSpares(stage store.GafferOutcomeStage) []store.GafferStageAgent {
	spares := store.Spares(stage.Backup, stage.More)
	for i, spare := range spares {
		if spare.Tool == stage.Tool && spare.Model == stage.Model && spare.Provider == stage.Provider {
			return spares[i+1:]
		}
	}
	return spares
}

// offeredBackup is the backup the usage-limit card names: the next one the stage's machine does not say it lacks, else the
// next one of all. lacks names those passed over.
func (s *Service) offeredBackup(uid int64, agentID string, stage store.GafferOutcomeStage) (offered *store.GafferStageAgent, state string, lacks []string) {
	for _, spare := range laterSpares(stage) {
		if !differentWorker(stage, spare) {
			continue
		}
		if state = s.backupState(uid, agentID, spare); state != "unavailable" {
			return &spare, state, lacks
		}
		lacks = append(lacks, agentWords(spare))
	}
	return nextUsageBackup(stage, laterSpares(stage)), state, nil
}

// backupState says whether the stage's machine can start the agent a backup names, from the capabilities it last
// reported: "available" for an agent it lists, "unavailable" for one it does not, and "" when the machine is not ready
// or its record cannot be read, so nothing is claimed. It speaks of the agent being set up there, never of what its
// plan has left.
func (s *Service) backupState(uid int64, agentID string, choice store.GafferStageAgent) string {
	machine, err := s.store.RemoteCapabilitiesFor(uid, agentID)
	if err != nil || machine.Capabilities.Readiness != terminalproto.Ready {
		return ""
	}
	if _, ok := machine.Capabilities.ChatAgent(choice.Tool); ok {
		return "available"
	}
	return "unavailable"
}

// machineAgents is what the machine a pipeline's next stage starts on says it can run. ok is false when it is not to be
// judged: it never described its chats, no session can start there until it is back and reports afresh, or it is a microVM
// not made yet. A microVM that was shut down is woken by a start, so it is judged on its last report.
func (s *Service) machineAgents(o store.GafferOutcome, item store.GafferOutcomeSession) (caps terminalproto.Capabilities, ok bool) {
	agentID, _, _ := o.MachineFor(item)
	if needsVM(o, item) || s.machineAway(o, item) != "" {
		return caps, false
	}
	machine, err := s.store.RemoteCapabilitiesFor(o.OwnerID, agentID)
	if err != nil || !machine.Capabilities.ACP && machine.Capabilities.ACPAgents == nil {
		return caps, false
	}
	return machine.Capabilities, true
}

// StageMachine is the machine that says what a stage of item's pipeline can run, and whether it is to be judged on that
// now, as the page's own change of a stage is.
func (s *Service) StageMachine(o store.GafferOutcome, item store.GafferOutcomeSession) (agentID string, judged bool) {
	agentID, _, _ = o.MachineFor(item)
	_, judged = s.machineAgents(o, item)
	return agentID, judged
}

// runnable is agents without those the pipeline's machine says it cannot run.
func (s *Service) runnable(o store.GafferOutcome, item store.GafferOutcomeSession, agents []store.GafferStageAgent) []store.GafferStageAgent {
	if len(agents) == 0 {
		return nil
	}
	caps, ok := s.machineAgents(o, item)
	if !ok {
		return agents
	}
	return slices.DeleteFunc(slices.Clone(agents), func(a store.GafferStageAgent) bool {
		_, runs := caps.ChatAgent(a.Tool)
		return !runs
	})
}

// agentsOnMachine refuses the first stage of a resolved plan whose first-choice agent its machine says it cannot run as
// a chat (machineAgents). A pipeline with no stages runs on the outcome's own agent. A missing backup holds nothing.
// undone says what did not happen.
func (s *Service) agentsOnMachine(o store.GafferOutcome, sessions []store.GafferOutcomeSession, undone string) error {
	refusal := func(caps terminalproto.Capabilities, inVM bool, what, tool, from, instead string) error {
		if _, ok := caps.ChatAgent(tool); ok {
			return nil
		}
		name := terminalproto.ToolName(tool)
		why, fix := "which this project’s machine cannot run as a chat: it is not installed there or is out of date", "set "+name+" up there and run reet agent restart on that machine"
		// Claude Code and Codex chat through an adapter of their own, so that is what to say is missing or old.
		if described := caps.ACPAgents; described != nil {
			for _, a := range *described {
				switch {
				case a.Tool != tool:
				case a.State == "missing":
					why, fix = "which this project’s machine cannot run as a chat: reet there cannot find the adapter its chat needs ("+a.Adapter+") on its PATH", "install it there and run reet agent restart on that machine"
				case a.State == "incompatible":
					why, fix = "which this project’s machine cannot run as a chat: its chat adapter ("+strings.TrimSpace(a.Adapter+" "+a.Version)+") is older than reet needs", "update it there and run reet agent restart on that machine"
				}
			}
		}
		if s.store.ChatOffFor(o.OwnerID, tool) {
			why, fix = "whose chat is turned off for your account", "turn its chat on in Settings > Agents"
		}
		if inVM && !s.store.ChatOffFor(o.OwnerID, tool) {
			// Its host may well have the agent, and a microVM is not the person's to set up.
			return invalid("agent", what+" runs on "+name+from+", which this pipeline’s microVM cannot run as a chat. "+undone+" "+instead+", then try again.")
		}
		return invalid("agent", what+" runs on "+name+from+", "+why+". "+undone+" "+instead+", or "+fix+", then try again.")
	}
	for _, piece := range sessions {
		caps, ok := s.machineAgents(o, piece)
		if !ok {
			continue
		}
		if len(piece.Stages) == 0 {
			if err := refusal(caps, piece.VM != nil, "“"+piece.Title+"”", o.Tool, "", "Choose another agent"); err != nil {
				return err
			}
		}
		for _, stage := range piece.Stages {
			from, instead := "", "Choose another agent for that stage"
			if stage.FromCrew {
				from, instead = " (your saved "+stage.Tier+" crew)", "Change your "+stage.Tier+" crew in Gaffer settings"
			}
			if err := refusal(caps, piece.VM != nil, "The "+stageName(stage)+" stage of “"+piece.Title+"”", stage.Tool, from, instead); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) RecoverPipelineWorker(uid int64, id, key, session string, revision int64, worker *WorkerReplacement) (store.GafferOutcome, error) {
	return s.recoverPipelineWorker(uid, id, key, session, revision, worker, "", false)
}

// ContinueOnBackup is RecoverPipelineWorker on the backup the person's card named (its NextUsageBackup). That one is
// started or nothing is, whatever the machine can run by now.
func (s *Service) ContinueOnBackup(uid int64, id, key, session string, revision int64, named string) (store.GafferOutcome, error) {
	return s.recoverPipelineWorker(uid, id, key, session, revision, nil, named, false)
}

// WorkerReplacement is a one-off choice for the stopped stage.
type WorkerReplacement struct {
	Tool  string `json:"tool"`
	Model string `json:"model"`
	// Effort is empty for the agent's default; one the agent does not offer is dropped at launch as for any stage.
	Effort string `json:"effort,omitempty"`
}

func (s *Service) recoverPipelineWorker(uid int64, id, key, session string, revision int64, worker *WorkerReplacement, named string, automatic bool) (store.GafferOutcome, error) {
	if _, err := s.chatPrincipal(uid); err != nil {
		return store.GafferOutcome{}, err
	}
	if err := s.outcomesReady(); err != nil {
		return store.GafferOutcome{}, err
	}
	o, err := s.store.GafferOutcomeFor(uid, id)
	if err != nil {
		return o, err
	}
	if o.Revision != revision {
		return o, store.ErrGafferOutcomeBusy
	}
	if o.ArchivedAt != 0 {
		return o, errOutcomeArchived
	}
	moved := false
	for i, piece := range o.Sessions {
		if piece.Key != key {
			continue
		}
		if piece.State != "following" || piece.SessionID != session || session == "" || piece.Stage >= len(piece.Stages) || piece.WorkDir == "" {
			moved = true
			continue
		}
		stage := piece.Stages[piece.Stage]
		// A card is drawn from an earlier read. A session still open is replaced only while its worker is stopped: one the
		// person has since written to, from another tab, is left alone.
		if !automatic && s.sessionRunning(uid, session) {
			if status, err := s.store.GafferWorkerStatusFor(uid, session); err != nil || !status.Halted() {
				return o, invalid("worker", "That worker is working again, so nothing was started and its session was left as it is. Look at the stage before choosing.")
			}
		}
		spares := laterSpares(stage)
		if automatic {
			spares = s.runnable(o, piece, spares)
		} else if named != "" {
			spares = slices.DeleteFunc(slices.Clone(spares), func(a store.GafferStageAgent) bool { return agentWords(a) != named })
		}
		replacement := nextUsageBackup(stage, spares)
		if worker != nil {
			model, effort := strings.TrimSpace(worker.Model), strings.TrimSpace(worker.Effort)
			if !terminalproto.ReviewedChatTool(worker.Tool) || model == "" || !terminalproto.ValidModel(model) {
				return o, invalid("worker", "Choose an agent and an explicit replacement model.")
			}
			if effort != "" && !terminalproto.ValidModel(effort) {
				return o, invalid("worker", "Choose an effort the agent offers, or leave it to the agent's default.")
			}
			choice := store.GafferStageAgent{Tool: worker.Tool, Model: model, Effort: effort}
			if worker.Tool == stage.Tool {
				choice.Provider = stage.Provider
			} else {
				agentID, _, _ := o.MachineFor(piece)
				machine, err := s.store.RemoteCapabilitiesFor(uid, agentID)
				if _, available := machine.Capabilities.ChatAgent(worker.Tool); err != nil || !available {
					return o, invalid("worker", "That agent is unavailable on the stage’s machine.")
				}
			}
			if !differentWorker(stage, choice) {
				return o, invalid("worker", "Choose a different model or agent to continue this stage.")
			}
			if worker.Tool == "antigravity" && !o.Trust {
				return o, invalid("trust", "Google Antigravity requires folder trust for this outcome.")
			}
			if stageYolo(o, stage) && !terminalproto.ToolTakesYolo(worker.Tool) {
				return o, invalid("yolo", "Choose an agent that supports this stage’s approval mode.")
			}
			replacement = &choice
		} else if replacement != nil && !automatic {
			// Declined, not swapped for another: the person chose the backup the card named.
			agentID, _, _ := o.MachineFor(piece)
			switch s.backupState(uid, agentID, *replacement) {
			case "available":
			case "unavailable":
				return o, invalid("backup", fmt.Sprintf("%s is not available on this stage’s machine, so nothing was started and no other model was tried. Choose another model.", agentWords(*replacement)))
			default:
				return o, invalid("backup", "Reet could not check which agents this stage’s machine has, so nothing was started and its stopped session was left as it is. Try again when the machine is connected.")
			}
		}
		if replacement == nil || automatic && (!stageAutomation(o, stage) || stage.UsageFailover) {
			break
		}
		if err := s.againOnYolo(o, piece); err != nil {
			return o, err
		}
		request, err := newChatID()
		if err != nil {
			return o, err
		}
		held := s.stageWithUsage(uid, piece)
		why := fmt.Sprintf("The working model reached its usage limit. This stage is continuing on %s in the same folder and branch.", agentWords(*replacement))
		updated, err := s.store.ReplaceGafferOutcomeWorkerFor(uid, id, revision, session, piece.ConversationID, why, func(current *store.GafferOutcome) bool {
			settleStoppedOutcome(current)
			row := &current.Sessions[i]
			row.Retire(row.ConversationID)
			row.ConversationID, row.SessionID, row.UnsureRequest = "", "", ""
			row.State, row.Note, row.UpdatedAt = "starting", why, time.Now().UnixMilli()
			if row.Stage == 0 {
				row.RequestID = request
			}
			next := &row.Stages[row.Stage]
			if next.First == nil {
				next.First = &store.GafferStageAgent{Tool: stage.Tool, Model: stage.Model, Effort: stage.Effort, Provider: stage.Provider}
			}
			next.Tool, next.Model, next.Effort, next.Provider = replacement.Tool, replacement.Model, replacement.Effort, replacement.Provider
			next.SessionID, next.ConversationID, next.RequestID, next.State = "", "", request, "pending"
			next.AppliedTool, next.AppliedModel, next.AppliedEffort, next.AppliedAt = "", "", "", 0
			next.ChoiceCheck, next.ChoiceNote, next.EffortNotOffered = "", "", ""
			next.UsageFailover, next.Balanced = true, why
			carryUsage(next, held)
			current.State, current.Note = "starting", ""
			return true
		})
		if err != nil {
			return s.outcomeView(updated), err
		}
		s.endFinishedSession(context.Background(), updated, key, session, "The pipeline switched workers after the model reached its usage limit.")
		s.audit(uid, "gaffer-stage-rebalanced", map[string]any{"outcome": id, "pipeline": key, "stage": stage.Label(), "from": stage.Tool, "to": replacement.Tool, "reason": why, "automatic": automatic})
		s.wakeOutcomes()
		return s.outcomeView(updated), nil
	}
	if moved || worker != nil || named != "" {
		return o, invalid("backup", "This stage has moved on since that card was drawn, so nothing was started. Look at the stage again before choosing.")
	}
	return o, invalid("backup", "There is no further configured backup for this stopped stage.")
}

// rebalanceStopped runs a stage again on its backup when its agent has
// stopped and its plan is now below the person's threshold. A working agent
// is never interrupted: only a session that has ended, or whose agent has
// stopped or failed, is replaced, and only once for a stage.
func (s *Service) rebalanceStopped(ctx context.Context) {
	// One pass at a time: a pass asked for while another runs would end the
	// same session and retry the same stage beside it.
	s.rebalancing.Lock()
	defer s.rebalancing.Unlock()
	rows, err := s.store.BackedGafferOutcomes()
	if err != nil {
		return
	}
	for _, o := range rows {
		for _, piece := range o.Sessions {
			if ctx.Err() != nil {
				return
			}
			if piece.State != "following" || piece.Stage >= len(piece.Stages) || piece.SessionID == "" {
				continue
			}
			stage := piece.Stages[piece.Stage]
			if stage.Backup == nil {
				continue
			}
			// Nothing can start while its machine is away, and what that machine can run is not judged: it is left until then.
			if s.machineAway(o, piece) != "" {
				continue
			}
			running := s.sessionRunning(o.OwnerID, piece.SessionID)
			if !running {
				s.endTried.Delete(piece.SessionID)
			}
			if running {
				// Still there: only an agent that has itself stopped or failed counts.
				g, err := s.store.GafferGoalFor(o.OwnerID, piece.ConversationID)
				status, statusErr := s.store.GafferWorkerStatusFor(o.OwnerID, piece.SessionID)
				if err != nil || statusErr != nil || g.State != "needs_user" || g.ActiveTurnID != "" || g.WaitingOnWorker || !status.Halted() {
					continue
				}
				if status.UsageLimited() {
					if stageAutomation(o, stage) && !stage.UsageFailover {
						_, _ = s.recoverPipelineWorker(o.OwnerID, o.ID, piece.Key, piece.SessionID, o.Revision, nil, "", true)
					}
					continue
				}
			}
			if stage.Rebalanced {
				continue
			}
			next, changed := s.balanceStage(o, piece, stage)
			if !changed || next.Balanced == "" {
				continue
			}
			if _, err := s.chatPrincipal(o.OwnerID); err != nil {
				continue
			}
			if s.againOnYolo(o, piece) != nil {
				continue // left for the person, its session as it is
			}
			key, at, session := piece.Key, piece.Stage, piece.SessionID
			if running {
				// The session is the pipeline's own in hand, so it is ended here
				// and not by the helper that only ends sessions nothing uses.
				// An end that failed is not tried again for a while: each try
				// can hold up the controller for its whole wait.
				if !s.endDue(session) {
					continue
				}
				s.mu.Lock()
				ender, _ := s.starter.(SessionEnder)
				s.mu.Unlock()
				if ender == nil {
					continue
				}
				endCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
				err := ender.EndOutcomeSession(endCtx, o.OwnerID, session)
				cancel()
				// An end the machine has yet to carry out is recorded and
				// answered at once; only a session that still runs after it
				// counts as one that could not be ended.
				if err != nil || s.sessionRunning(o.OwnerID, session) {
					s.endFailed(session)
					continue
				}
				s.endTried.Delete(session)
				s.leftBehind(o.OwnerID, session)
				s.audit(o.OwnerID, "gaffer-session-ended", map[string]any{"outcome": o.ID, "pipeline": key, "session": session, "reason": "Its agent stopped with its plan running low, so the stage is run again on its backup."})
			}
			// Marked in the same write as the retry, so a stage is marked only
			// once it is run again, whatever stops the controller in between.
			current, err := s.store.GafferOutcomeFor(o.OwnerID, o.ID)
			if err != nil {
				continue
			}
			if _, err := s.retryPipeline(o.OwnerID, o.ID, key, current.Revision, func(row *store.GafferOutcomeSession) bool {
				if row.State != "following" || row.Stage != at || at >= len(row.Stages) || row.SessionID != session || row.Stages[at].Rebalanced {
					return false
				}
				row.Stages[at].Rebalanced = true
				return true
			}, ""); err != nil {
				continue
			}
			s.audit(o.OwnerID, "gaffer-stage-rebalanced", map[string]any{"outcome": o.ID, "pipeline": key, "stage": stage.Label(), "from": stage.Tool, "to": next.Tool, "automatic": true, "reason": next.Balanced})
		}
	}
}

// endRetryAfter is how long a session whose end failed is left before the
// controller asks its machine again.
var endRetryAfter = 5 * time.Minute

// endDue reports whether a session may be asked to end now: it is not one
// whose machine failed to end it within endRetryAfter.
func (s *Service) endDue(session string) bool {
	at, failed := s.endTried.Load(session)
	return !failed || time.Since(at.(time.Time)) >= endRetryAfter
}

// endFailed records that a session's machine could not end it just now.
func (s *Service) endFailed(session string) { s.endTried.Store(session, time.Now()) }

// PlanBalance is the scheduling information safe to share with an external
// controller. A nil percentage means no current reading, never zero credit.
type PlanBalance struct {
	Status    string `json:"status"`
	Remaining *int   `json:"remaining_percent,omitempty"`
	Estimated bool   `json:"estimated,omitempty"`
	ResetsAt  int64  `json:"resets_at,omitempty"`
	ReadAt    int64  `json:"read_at,omitempty"`
}

func RemainingBalance(accounts []terminalproto.AgentAccount, tool, model string, below int, now time.Time) PlanBalance {
	// OpenCode reports its Go plan separately from Ollama Cloud. Other
	// providers have no matching allowance in the machine report.
	if tool == "opencode" && model != "" {
		switch {
		case strings.HasPrefix(model, "ollama-cloud/"):
			tool = terminalproto.OllamaAccountTool
		case !strings.HasPrefix(model, "opencode-go/"):
			return PlanBalance{Status: "unknown"}
		}
	}
	f := planForWorker(accounts, store.GafferStageAgent{Tool: tool, Model: model}, now)
	return describeBalance(accounts, tool, below, f)
}

// WindowBalance applies the same freshness and reset rules to one provider window.
func WindowBalance(a terminalproto.AgentAccount, w terminalproto.AccountLimit, below int, now time.Time) PlanBalance {
	w.Label = ""
	a.Limits = []terminalproto.AccountLimit{w}
	accounts := []terminalproto.AgentAccount{a}
	return describeBalance(accounts, a.Tool, below, planLeft(accounts, a.Tool, "", now))
}

func describeBalance(accounts []terminalproto.AgentAccount, tool string, below int, f planFigure) PlanBalance {
	b := PlanBalance{Status: "unknown"}
	if !f.signedIn {
		return b
	}
	for _, a := range accounts {
		if a.Tool == tool && a.State == terminalproto.AccountSignedIn {
			b.ReadAt = a.LimitsAt
			break
		}
	}
	switch {
	case f.stale:
		b.Status = "stale"
	case f.known:
		b.Remaining, b.Estimated, b.ResetsAt = &f.left, f.guess, f.resets
		b.Status = "ok"
		if f.left == 0 {
			b.Status = "exhausted"
		} else if f.left < below {
			b.Status = "low"
		}
	}
	return b
}
