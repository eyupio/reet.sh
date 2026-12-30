package gaffer

import (
	"context"
	"errors"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// A delivery review is the decision on finished work, against the acceptance
// criteria the person agreed before it started. A pipeline with criteria
// stops for it before it merges or is called done. The decision is tied to
// the criteria revision and the Git commit that were looked at. Gaffer takes
// it only after a verify stage, on that stage's evidence and GitHub's checks
// (see outcome_verify.go); a model's words alone never decide it, nor does an
// MCP connection unless the person allowed that connection to. Accepting a
// delivery is not approving a merge: that stays its own action.

const (
	deliveryWaitNote = "Delivery review. The work is ready for your decision against the criteria you agreed. Nothing merges until you accept it."

	// Said from a verify stage's end until Gaffer has read GitHub.
	deliveryLookNote = "Delivery review. Gaffer is looking at GitHub's checks before it decides. You can accept the delivery or send it back now."

	deliveryChangedNote = "Delivery review. The work changed after you accepted it: a new commit arrived, the criteria were reworded, or the commit could not be read. Nothing merges until you accept what is there now."

	deliveryMergedUnreviewedNote = "Delivery review. The pull request was merged on GitHub, but you had not accepted that commit against the criteria as they are now. Nothing was merged again. Review what was merged."
	// The merge stage stopped without merging, at the commit that was accepted.
	deliveryNotMergedNote = "Delivery review. The merge stage ended without merging the pull request; its last message says why. Accept the delivery to ask for the merge again, or send it back."

	maxEvidenceTextBytes  = 1000
	maxDeliveryNotesBytes = 2000
	// maxDeliverySentBackBytes bounds what a sent-back stage is told, so the
	// stage's boundary still fits in its prompt beside a handover.
	maxDeliverySentBackBytes = 2400
	deliveryReadWait         = 20 * time.Second
	// deliveryBusyWait is how long a delivery read waits before asking a
	// machine that is already reading another GitHub view again.
	deliveryBusyWait = 200 * time.Millisecond
)

// Statuses of a criterion and states of the reviewed commit.
const (
	CriterionPassed     = "passed"
	CriterionNeedsWork  = "needs_work"
	CriterionUnverified = "unverified"

	commitVerified    = "verified"
	commitNone        = "none"
	commitUnverified  = "unverified"
	commitUnreachable = "unreachable"
)

// DeliveryConflict is a write refused because the review is no longer what
// the person was shown: someone decided first, the criteria or evidence
// changed, or a new commit arrived. Code says which, for the page.
type DeliveryConflict struct{ Code, Message string }

func (e *DeliveryConflict) Error() string { return e.Message }

func deliveryConflict(code, message string) error { return &DeliveryConflict{code, message} }

// DeliveryInspector reads the Git state of the folder a pipeline works in,
// from the machine: the commit it is at and, when github is set, its pull
// request and checks. It is the same bounded, read-only read the session page
// uses, addressed by the controller's own record of the folder.
type DeliveryInspector interface {
	OutcomeWorkState(ctx context.Context, uid int64, agentID, dir string, github bool, required []string, pull int) (terminalproto.InspectResult, error)
}

// awaitsDelivery reports whether a pipeline stops for the person's delivery
// review before it merges or finishes.
func awaitsDelivery(item store.GafferOutcomeSession) bool {
	return len(item.Criteria) > 0 && !item.DeliveryAccepted
}

// acceptedStillStands reports whether a pipeline about to merge is still the
// delivery that was accepted: the same commit, read from the machine now, the
// same criteria, and a pull request GitHub would let merge. When it is not,
// the note says why. wait says the merge only waits for checks still running,
// and the acceptance stands. A pipeline with no criteria is held on the
// project's required checks alone (requiredChecksHold).
// feedback names what holds the merge back when it is all the worker's to put
// right on the accepted commit (a conflict with the base branch, failing
// checks, open threads, a change request), for the merge gate to send it back
// with (4D-2); otherwise none.
func (s *Service) acceptedStillStands(ctx context.Context, o store.GafferOutcome, item store.GafferOutcomeSession) (stands bool, note string, wait bool, feedback []string) {
	if len(item.Criteria) == 0 {
		stands, note, wait = s.requiredChecksHold(ctx, o, item)
		return stands, note, wait, nil
	}
	if !item.DeliveryAccepted {
		return true, "", false, nil
	}
	for i := len(item.Deliveries) - 1; i >= 0; i-- {
		if d := item.Deliveries[i]; d.Decision == "accept" {
			head := s.readDeliveryHead(ctx, o, item, true)
			if !head.decidable() || head.commit != d.Commit || d.CriteriaRevision != item.CriteriaRevision {
				return false, deliveryChangedNote, false, nil
			}
			// An override counts only while the project still allows them.
			policy, excused := s.deliveryPolicy(o), d.Override
			if !policy.AllowOverride {
				excused = nil
			}
			stands, note, wait = mergeGateHolds(head, policy, excused)
			// With auto-merge on, or not known to be off, GitHub could merge a
			// resolved conflict before anyone reviews it: that is the person's.
			if facts := mergeFacts(head, policy, excused); !stands && !wait && facts.hard == "" && (facts.conflict == "" || autoMergeOff(head.pull)) {
				feedback = facts.against("commit " + commitShort(head.commit))
			}
			return stands, note, wait, feedback
		}
	}
	return false, deliveryChangedNote, false, nil
}

// gateSendsBack is the merge gate sending an accepted pipeline back to its
// work stage, with what GitHub's pull request holds against the merge
// (against), counted against the send-back limit like any other. It reports
// whether it did; past the limit, or with no stage to do again, it does not,
// and the delivery goes back to the person instead.
func (s *Service) gateSendsBack(uid int64, o store.GafferOutcome, item store.GafferOutcomeSession, against []string) bool {
	stage := deliveryView(o, item, deliveryHead{}).DefaultStage
	if item.SendBacks >= maxSendBacks || stage == "" || len(against) == 0 {
		return false
	}
	request, err := newChatID()
	if err != nil {
		return false
	}
	commit := ""
	for i := len(item.Deliveries) - 1; i >= 0 && commit == ""; i-- {
		if item.Deliveries[i].Decision == "accept" {
			commit = item.Deliveries[i].Commit
		}
	}
	said := heldBackWords(against)
	how := ""
	if strings.HasPrefix(against[0], conflictsWords) {
		how = conflictHowWords
	}
	words := "Sent back from the merge gate of commit " + commitShort(commit) + how + ". " + said + putRightWords(against) + " The delivery is reviewed again before it merges."
	decision := store.GafferDeliveryDecision{RequestID: request, Decision: "send_back", Commit: commit, CriteriaRevision: item.CriteriaRevision, ByName: mergeGateName, At: time.Now().UnixMilli(), Notes: said, Stage: stage}
	at := item.Stage
	check := func(_ store.GafferOutcome, row store.GafferOutcomeSession) error {
		// Still the accepted delivery waiting at its merge, with no merge session started.
		if !controllerHolds(row.State) || row.Stage != at || row.SessionID != "" || row.UnsureRequest != "" || !row.DeliveryAccepted {
			return errDeliveryReplay
		}
		return nil
	}
	record := func(row *store.GafferOutcomeSession) {
		row.Deliveries = append(row.Deliveries, decision)
		trimDeliveries(row)
		row.ReviewRevision++
	}
	if _, err := s.sendPipelineBack(uid, o.ID, item.Key, stage, sentByGate, func(string) string { return words }, check, record, nil); err != nil {
		return false
	}
	s.audit(uid, "gaffer-delivery-sent-back", map[string]any{"outcome": o.ID, "pipeline": item.Key, "commit": commit, "criteriaRevision": item.CriteriaRevision, "stage": stage, "by": "gate", "title": item.Title})
	return true
}

// putRightWords asks the worker to put right what holds the merge back. A push
// closes no review thread and withdraws no change request, so it is told to.
func putRightWords(against []string) string {
	words := " Put that right on this branch and push."
	if slices.ContainsFunc(against, func(one string) bool {
		return strings.HasPrefix(one, threadsWords) || one == changesWords
	}) {
		words += " Then answer each open review thread on GitHub and resolve the ones you dealt with, and ask a reviewer who wanted changes to look again."
	}
	return words
}

// threadsWords begins what open review threads are called among the pieces
// held against a merge, and changesWords is a change request.
const (
	threadsWords = "the pull request has "
	changesWords = "a reviewer asked for changes on the pull request"
)

// heldBackWords is what GitHub's pull request holds against the merge, in a sentence.
func heldBackWords(against []string) string {
	return "GitHub's pull request holds the merge back: " + namesAnd(against) + "."
}

// commitShort is a commit as the words a worker is told give it.
func commitShort(commit string) string {
	if len(commit) > 12 {
		return commit[:12]
	}
	return commit
}

// mergeGateName is who a send-back by the merge gate is recorded as.
const mergeGateName = "Merge gate"

// projectPolicy is a project's delivery policy as the gates read it. unread
// marks one that could not be read, which holds every delivery: the default
// is not always stricter, since it does not wait for a check the project
// names that has not reported.
type projectPolicy struct {
	store.DeliveryPolicy
	unread bool
}

// policyUnreadWords is what holds a delivery whose project's policy could not be read.
const policyUnreadWords = "the project's delivery policy could not be read (was the project removed?)"

// deliveryPolicy is the delivery policy of the outcome's project, or an
// unread one when the project cannot be read: removed, say (the person's
// choice, 20 December 2026: the delivery is held for them).
func (s *Service) deliveryPolicy(o store.GafferOutcome) projectPolicy {
	project, err := s.store.FolderProjectFor(o.OwnerID, o.ProjectID)
	if err != nil {
		return projectPolicy{unread: true}
	}
	return projectPolicy{DeliveryPolicy: project.DeliveryPolicy}
}

// conflictsWords begins what a conflict is called among the pieces held
// against a merge, and conflictHowWords is how its agent is told to put it
// right: with a merge commit, since others may already have the branch. The
// how is part of the first sentence, so a full prompt does not cut it off and
// the send-back log leaves it out (sendBackReason).
const (
	conflictsWords   = "the pull request conflicts with its base branch"
	conflictHowWords = " to resolve a conflict: " + conflictSteps
	conflictSteps    = "fetch the base branch, merge it into this branch, keep what both sides meant, and push, with no rebase or force-push; do not merge the pull request itself"
)

// conflictUnknownWords is the wait while GitHub works out whether the pull
// request conflicts, as it does for a while after its base branch moves.
const conflictUnknownWords = "Ready to merge. Waiting for GitHub to say whether the pull request conflicts with its base branch."

// mergeFacts is what holds an accepted delivery's merge back now: policyFor,
// less what the acceptance overrode, and a conflict with the base branch,
// which no override excuses. A conflict is only the merge gate's to weigh:
// policyFor also feeds acceptance and pipelines with no criteria, whose merge
// agent may resolve one itself.
func mergeFacts(head deliveryHead, policy projectPolicy, excused *store.GafferDeliveryOverride) policyFacts {
	facts := policyFor(head, policy).excuse(excused)
	if openAtHead(head) && facts.hard == "" && head.pull.Mergeable == "CONFLICTING" {
		facts.conflict = conflictsWords
		if head.pull.Base != "" {
			facts.conflict += " " + quoted([]string{head.pull.Base})[0]
		}
	}
	return facts
}

// autoMergeOff reports whether GitHub said auto-merge is off. It comes with
// the review threads, from a read that can fail on its own.
func autoMergeOff(pull *terminalproto.InspectPull) bool {
	return pull.Threads != nil && !pull.AutoMerge
}

// openAtHead reports whether the pull request is open at the reviewed commit:
// GitHub's word on conflicts is of no other.
func openAtHead(head deliveryHead) bool {
	return head.atHead() && strings.EqualFold(head.pull.State, "open")
}

// mergeGateHolds reports whether GitHub's pull request lets an accepted
// delivery merge (mergeFacts). Checks still running, or GitHub still working
// out whether there is a conflict, with nothing else against the merge, only
// make it wait (wait), and the acceptance stands.
func mergeGateHolds(head deliveryHead, policy projectPolicy, excused *store.GafferDeliveryOverride) (holds bool, note string, wait bool) {
	facts := mergeFacts(head, policy, excused)
	if against := facts.against("the commit you accepted"); len(against) > 0 {
		said := namesAnd(against)
		said = "Delivery review. " + strings.ToUpper(said[:1]) + said[1:] + ". "
		if facts.conflict != "" {
			if head.pull.AutoMerge {
				said += "Auto-merge is on for it, so GitHub could merge the fix before you review it: turn auto-merge off on GitHub first. Then send it back, and its agent is told to resolve the conflict. "
			} else if !autoMergeOff(head.pull) {
				// The agent is not told of the conflict while this is so (heldForSendBack), so the person's notes must.
				said += "reet could not read whether auto-merge is on for it. If it is, GitHub could merge the fix before you review it: check on GitHub, and turn it off first. Send it back, and say in your notes to merge the base branch in and resolve the conflict. "
			} else {
				said += "Send it back, and its agent is told to resolve the conflict. "
			}
		}
		return false, said + "Nothing merges until you accept the delivery again.", false
	}
	if facts.headUnknown {
		return false, headUnknownWords, true
	}
	running := quoted(facts.running)
	switch len(running) {
	case 0:
		if openAtHead(head) && head.pull.Mergeable == "UNKNOWN" {
			return false, conflictUnknownWords, true
		}
		return true, "", false
	case 1:
		return false, "Ready to merge. Waiting for the check " + running[0] + " to finish on the commit you accepted." + facts.cappedWords(), true
	}
	return false, "Ready to merge. Waiting for the checks " + namesAnd(running) + " to finish on the commit you accepted." + facts.cappedWords(), true
}

// requiredChecksHold is the merge gate of a pipeline with no acceptance
// criteria: the project's required checks on the commit its folder is at, and
// nothing else of the policy (the person's choice, 21 December 2026; threads
// and change requests stay the merge stage's to weigh). A check still running
// or not reported, or a folder the machine cannot read now, makes the merge
// wait (wait); a failing check, or what policyFor holds against any delivery
// (an open pull request at another commit, say), holds it for the person
// (stands false). A pipeline with no folder yet, one that is not a Git
// repository, or one with no open pull request has no checks to wait for.
func (s *Service) requiredChecksHold(ctx context.Context, o store.GafferOutcome, item store.GafferOutcomeSession) (stands bool, note string, wait bool) {
	if item.WorkDir == "" {
		return true, "", false
	}
	head := s.readDeliveryHead(ctx, o, item, true)
	switch head.state {
	case commitNone:
		return true, "", false
	case commitVerified:
	default:
		return false, "Ready to merge. " + head.note, true
	}
	if p := head.pull; !head.githubUnread && (p == nil || p.MergedAt > 0 || strings.EqualFold(p.State, "merged") || strings.EqualFold(p.State, "closed")) {
		// No open pull request (none yet, or one merged or closed earlier): no
		// checks of this work to wait for, and nothing would end such a wait.
		// The merge stage raises or merges what is there, as before.
		return true, "", false
	}
	at := "commit " + commitShort(head.commit)
	facts := policyFor(head, s.deliveryPolicy(o))
	facts.threads, facts.changes = 0, false
	if against := facts.against(at); len(against) > 0 {
		said := namesAnd(against)
		return false, "Merge held. " + strings.ToUpper(said[:1]) + said[1:] + ". Approve the merge again once that is put right, or send the pipeline back.", false
	}
	if facts.headUnknown {
		return false, headUnknownWords, true
	}
	switch running := quoted(facts.running); len(running) {
	case 0:
		return true, "", false
	case 1:
		return false, "Ready to merge. Waiting for the check " + running[0] + " to finish on " + at + "." + facts.cappedWords(), true
	default:
		return false, "Ready to merge. Waiting for the checks " + namesAnd(running) + " to finish on " + at + "." + facts.cappedWords(), true
	}
}

// policyFacts is what the project's delivery policy (its defaults are the
// person's choice, docs/handoffs/stage-4.md) finds against a delivery. hard is
// what no override excuses: the project's policy could not be read, GitHub's
// pull request could not be asked about, or it is at another commit. The rest an override names: the failing required
// checks (every check, unless the policy names some), the review threads open
// and a change request, where the policy does not allow them. running are the
// required checks still running or not reported yet, which only make the
// merge wait. capped marks a required check not reported by a machine that
// cut its list of checks without putting the named ones first (one that
// predates inspect-required-v1), so the check may be past that cut.
type policyFacts struct {
	hard             string
	failing, running []string
	threads          int
	changes, capped  bool
	// headUnknown marks a pull request GitHub gave no head commit for, so
	// none of its checks can be read as the work's: the merge waits.
	headUnknown bool
	// conflict says the pull request conflicts with its base branch. Only
	// mergeFacts sets it.
	conflict string
}

// headUnknownWords is the wait of a pull request whose head commit GitHub did
// not give.
const headUnknownWords = "Ready to merge. Waiting for GitHub to say which commit the pull request is at, so its checks can be read."

// cappedWords is what a wait adds when a required check may be past the
// machine's cap (the person's choice, 21 December 2026).
func (f policyFacts) cappedWords() string {
	if !f.capped {
		return ""
	}
	return " This machine reports only its first " + strconv.Itoa(terminalproto.MaxInspectChecks) + " checks, so a required check may be past them. Update reet on the machine."
}

// policyFor reads the facts from GitHub's pull request at head. What an older
// machine does not report is not held against it; a pull request GitHub could
// not be asked about is, since nothing then says it may merge, and so is one
// GitHub gave no head commit for, whose checks are then not the work's.
func policyFor(head deliveryHead, policy projectPolicy) policyFacts {
	if policy.unread {
		return policyFacts{hard: policyUnreadWords}
	}
	if head.githubUnread {
		return policyFacts{hard: "GitHub could not be asked about this work's pull request"}
	}
	p := head.pull
	if p == nil {
		// No pull request on GitHub yet: no check the project requires has
		// reported, so each is waited for.
		if head.githubAsked {
			return policyFacts{running: policy.Checks()}
		}
		return policyFacts{}
	}
	if p.HeadOID != "" && p.HeadOID != head.commit {
		return policyFacts{hard: "GitHub's pull request is not at that commit: push it if it is the newer one, or review what is on GitHub"}
	}
	f := policyFacts{headUnknown: p.HeadOID == ""}
	live := liveChecks(head)
	names := slices.Sorted(maps.Keys(live))
	if required := policy.Checks(); len(required) > 0 && head.atHead() {
		names = slices.Sorted(slices.Values(required))
	}
	for _, name := range names {
		tone := "pending" // a required check not reported yet
		if check, ok := live[name]; ok {
			tone = checkTone(check.State)
		} else if p.More && !p.RequiredFirst {
			f.capped = true
		}
		switch tone {
		case "bad":
			f.failing = append(f.failing, name)
		case "pending":
			f.running = append(f.running, name)
		}
	}
	if p.Threads != nil && !policy.AllowOpenThreads {
		f.threads = p.Threads.Open
	}
	// The pull request's own review decision stands when the counts of the
	// second read are absent.
	f.changes = !policy.AllowChangesRequested && (p.Reviews != nil && p.Reviews.ChangesRequested > 0 || strings.EqualFold(p.Review, "CHANGES_REQUESTED"))
	return f
}

// excuse drops what an override named: the checks it named, threads up to
// the number then open, and a change request. Anything new still counts.
func (f policyFacts) excuse(o *store.GafferDeliveryOverride) policyFacts {
	if o == nil {
		return f
	}
	f.failing = slices.DeleteFunc(slices.Clone(f.failing), func(name string) bool { return slices.Contains(o.Checks, name) })
	if f.threads <= o.Threads {
		f.threads = 0
	}
	f.changes = f.changes && !o.ChangesRequested
	return f
}

// overridable reports whether an override could excuse everything the facts
// hold against a delivery: something, and nothing hard.
func (f policyFacts) overridable() bool {
	return f.hard == "" && (len(f.failing) > 0 || f.threads > 0 || f.changes)
}

// against names every piece of it, each failing check "on at" (the commit as
// the words call it).
func (f policyFacts) against(at string) []string {
	if f.hard != "" {
		return []string{strings.Replace(f.hard, "that commit", at, 1)}
	}
	var out []string
	if f.conflict != "" {
		out = append(out, f.conflict) // first, so that no clip of the list loses it
	}
	switch failing := quoted(f.failing); len(failing) {
	case 0:
	case 1:
		out = append(out, "the check "+failing[0]+" fails on "+at)
	default:
		out = append(out, "the checks "+namesAnd(failing)+" fail on "+at)
	}
	switch {
	case f.threads == 1:
		out = append(out, threadsWords+"a review thread open")
	case f.threads > 1:
		out = append(out, threadsWords+strconv.Itoa(f.threads)+" review threads open")
	}
	if f.changes {
		out = append(out, changesWords)
	}
	return out
}

// quoted is each check name in quotation marks, clipped for a sentence.
func quoted(names []string) []string {
	out := make([]string, len(names))
	for i, name := range names {
		out[i] = "“" + clipBytes(name, 80) + "”"
	}
	return out
}

// namesAnd is "a", "a and b" or "a, b and c".
func namesAnd(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// acceptedAt reports whether the delivery was accepted at commit, under the
// criteria it has now. A pipeline with no criteria has nothing to hold.
func acceptedAt(item store.GafferOutcomeSession, commit string) bool {
	if len(item.Criteria) == 0 {
		return true
	}
	for i := len(item.Deliveries) - 1; item.DeliveryAccepted && i >= 0; i-- {
		if d := item.Deliveries[i]; d.Decision == "accept" {
			return d.Commit == commit && d.CriteriaRevision == item.CriteriaRevision
		}
	}
	return false
}

// acceptedCommit is the commit of the acceptance that stands, or empty when
// nothing is accepted or the work is not in a Git repository.
func acceptedCommit(item store.GafferOutcomeSession) string {
	for i := len(item.Deliveries) - 1; item.DeliveryAccepted && i >= 0; i-- {
		if d := item.Deliveries[i]; d.Decision == "accept" {
			return d.Commit
		}
	}
	return ""
}

// pinnedMerge holds a merge stage to the commit that was accepted. The gate
// reads the pull request only before the stage starts, so GitHub is asked to
// refuse any commit that arrives after it.
func pinnedMerge(commit string) string {
	return "\nOnly commit " + commit + " was accepted, so merge only that one: give `gh pr merge` the option `--match-head-commit " + commit + "`. If the pull request is at another commit, or needs a change pushed first (a conflict, say), do not merge it. This stage is then finished without a merge: say so and stop, and the delivery is reviewed again."
}

// mergedAsAccepted compares what GitHub has once the merge stage is done with
// the commit that was accepted. back says why the delivery goes back to the
// person, and merged whether another commit was already merged. unread is said
// when the pull request could not be read; the pipeline then finishes.
func (s *Service) mergedAsAccepted(ctx context.Context, o store.GafferOutcome, item store.GafferOutcomeSession, commit string) (back string, merged bool, unread string) {
	head := s.readDeliveryHead(ctx, o, item, true)
	p := head.pull
	if p == nil || p.HeadOID == "" {
		if head.state == commitVerified && !head.githubAsked && !head.githubUnread {
			return "", false, "" // no GitHub repository, so no pull request to compare
		}
		return "", false, " reet could not check which commit was merged; you accepted " + commitShort(commit) + "."
	}
	merged = p.MergedAt > 0 || strings.EqualFold(p.State, "merged")
	switch {
	case merged && p.HeadOID == commit:
		return "", true, ""
	case merged && head.atHead():
		return deliveryMergedUnreviewedNote, true, ""
	case merged:
		return mergedUnreviewedNote(mergedAtWords(p)), true, ""
	case p.HeadOID != commit || head.commit != commit:
		return deliveryChangedNote, false, ""
	}
	return deliveryNotMergedNote, false, ""
}

// mergedAtWords says where a pull request merged that its pipeline's folder is not at.
func mergedAtWords(p *terminalproto.InspectPull) string {
	return " It merged at " + commitShort(p.HeadOID) + ", which this pipeline's folder is not at."
}

// mergedUnreviewedNote is a delivery that merged with nobody having accepted
// it. elsewhere is mergedAtWords, or "" when the folder is at what merged.
func mergedUnreviewedNote(elsewhere string) string {
	if elsewhere != "" {
		elsewhere = strings.TrimSuffix(elsewhere, ".") + ", so it cannot be accepted here: send it back to have it put right, or stop following it to leave it as it is."
	}
	return deliveryMergedUnreviewedNote + elsewhere
}

// mergedPull is the pipeline's pull request when GitHub says it is already
// merged, at the commit the folder is at now or after the work was done
// (mergedElsewhere, which gives the words), read from the machine; nil when it
// is not, or cannot be read.
func (s *Service) mergedPull(ctx context.Context, o store.GafferOutcome, item store.GafferOutcomeSession) (pull *terminalproto.InspectPull, elsewhere string) {
	head := s.readDeliveryHead(ctx, o, item, true)
	if pull = mergedHead(head); pull != nil {
		return pull, ""
	}
	return mergedElsewhere(head, item)
}

// mergedElsewhere is the pull request of head when GitHub says it was merged
// at a commit the folder is not at, after the last of the pipeline's work was
// done, and the words for where: someone updated the branch on GitHub and then
// merged it. One merged earlier does not count: work done since still needs
// merging.
func mergedElsewhere(head deliveryHead, item store.GafferOutcomeSession) (*terminalproto.InspectPull, string) {
	p := head.pull
	if head.state != commitVerified || p == nil || p.MergedAt == 0 || p.HeadOID == "" || p.HeadOID == head.commit {
		return nil, ""
	}
	if slices.ContainsFunc(item.Stages, func(st store.GafferOutcomeStage) bool {
		return st.Kind != "merge" && st.Kind != "verify" && max(st.StartedAt, st.EndedAt) >= p.MergedAt
	}) {
		return nil, ""
	}
	return p, mergedAtWords(p)
}

// mergedHead is the pull request of head when GitHub says it is merged at the
// commit the folder is at, and nil otherwise. A closed pull request that was
// not merged is never read as merged.
func mergedHead(head deliveryHead) *terminalproto.InspectPull {
	if p := head.pull; head.atHead() && (p.MergedAt > 0 || strings.EqualFold(p.State, "merged")) {
		return p
	}
	return nil
}

// hasWorkStage reports whether a pipeline has a stage other than the merge
// and the verify: work whose delivery can be reviewed and sent back to.
func hasWorkStage(stages []store.GafferOutcomeStage) bool {
	for _, stage := range stages {
		if stage.Kind != "merge" && stage.Kind != "verify" {
			return true
		}
	}
	return false
}

// CriterionInput is one criterion as the person wrote it. ID names the
// criterion being kept or reworded; empty makes a new one.
type CriterionInput struct {
	ID   string `json:"id,omitempty"`
	Text string `json:"text"`
}

func validCriterionText(text string) bool {
	return text != "" && len(text) <= store.MaxGafferCriterionText && store.ValidWorkerText(text) && !strings.ContainsAny(text, "\n\r\t")
}

// newCriteria turns what the person wrote into the saved criteria at
// revision. A criterion that names a known ID keeps it, and keeps its own
// revision unless its wording changed; blank rows are dropped.
func newCriteria(old []store.GafferCriterion, items []CriterionInput, revision int) ([]store.GafferCriterion, error) {
	known := map[string]store.GafferCriterion{}
	for _, c := range old {
		known[c.ID] = c
	}
	out, used := []store.GafferCriterion{}, map[string]bool{}
	for _, item := range items {
		text := strings.TrimSpace(item.Text)
		if text == "" {
			continue
		}
		if !validCriterionText(text) {
			return nil, invalid("criteria", "Write each acceptance criterion on one line, in up to "+strconv.Itoa(store.MaxGafferCriterionText)+" bytes of plain text.")
		}
		if len(out) >= store.MaxGafferCriteria {
			return nil, invalid("criteria", "A pipeline has at most "+strconv.Itoa(store.MaxGafferCriteria)+" acceptance criteria.")
		}
		c := store.GafferCriterion{Text: text, Revision: revision}
		if item.ID != "" {
			have, ok := known[item.ID]
			if !ok || used[item.ID] {
				return nil, invalid("criteria", "One of those criteria is no longer part of this pipeline. Reload the review and edit it again.")
			}
			c.ID = have.ID
			if have.Text == text {
				c.Revision = have.Revision
			}
		} else {
			id, err := newChatID()
			if err != nil {
				return nil, err
			}
			c.ID = id
		}
		used[c.ID] = true
		out = append(out, c)
	}
	return out, nil
}

// planCriteria are the criteria a pipeline is approved with.
func planCriteria(texts []string) ([]store.GafferCriterion, error) {
	items := make([]CriterionInput, 0, len(texts))
	for _, text := range texts {
		items = append(items, CriterionInput{Text: text})
	}
	return newCriteria(nil, items, 1)
}

// criteriaPrompt tells a stage's agent what the person will review the
// delivery against. Empty for a pipeline with no criteria.
func criteriaPrompt(criteria []store.GafferCriterion) string {
	if len(criteria) == 0 {
		return ""
	}
	return "\n\nAcceptance criteria the person agreed for this work, and will review the delivery against:" + criteriaList(criteria)
}

// criteriaList is the criteria one to a line, numbered from 1.
func criteriaList(criteria []store.GafferCriterion) string {
	text := ""
	for i, c := range criteria {
		text += "\n" + strconv.Itoa(i+1) + ". " + c.Text
	}
	return text
}

// checkTone classes a GitHub check state as good, bad or pending, as the
// session page does.
func checkTone(state string) string {
	switch state {
	case "SUCCESS", "NEUTRAL", "SKIPPED":
		return "good"
	case "FAILURE", "ERROR", "TIMED_OUT", "CANCELLED", "ACTION_REQUIRED", "STARTUP_FAILURE":
		return "bad"
	}
	return "pending"
}

// liveChecks are GitHub's checks of the reviewed commit by name, or none when
// its pull request is at another commit. Checks that share a name, as the
// jobs of a matrix do, read as the worst of them: one failure is a failure,
// and one still running is not yet a pass.
func liveChecks(head deliveryHead) map[string]terminalproto.InspectCheck {
	live := map[string]terminalproto.InspectCheck{}
	if !head.atHead() {
		return live
	}
	rank := map[string]int{"good": 0, "pending": 1, "bad": 2}
	for _, check := range head.pull.Checks {
		if have, ok := live[check.Name]; !ok || rank[checkTone(check.State)] > rank[checkTone(have.State)] {
			live[check.Name] = check
		}
	}
	return live
}

// deliveryHead is what the machine said about the folder a pipeline works in.
type deliveryHead struct {
	state, note, commit string
	branch, remote      string
	pull                *terminalproto.InspectPull
	// githubUnread marks a GitHub repository whose pull request could not be
	// looked up, which is not the same as there being none. githubAsked marks
	// a GitHub repository whose pull request was looked up: with pull nil,
	// GitHub said there is none.
	githubUnread, githubAsked bool
}

// atHead reports whether GitHub's pull request is at the reviewed commit, so
// its checks are checks of that commit.
func (h deliveryHead) atHead() bool {
	return h.state == commitVerified && h.pull != nil && h.pull.HeadOID != "" && h.pull.HeadOID == h.commit
}

// decidable reports whether a decision can name what was looked at.
func (h deliveryHead) decidable() bool { return h.state == commitVerified || h.state == commitNone }

// readDeliveryHead asks the pipeline's machine where its folder stands. Every
// failure is a state the page can show; none is read as "nothing changed".
func (s *Service) readDeliveryHead(ctx context.Context, o store.GafferOutcome, item store.GafferOutcomeSession, github bool) deliveryHead {
	if item.WorkDir == "" {
		return deliveryHead{state: commitUnverified, note: "This pipeline has not started work in a folder yet."}
	}
	s.mu.Lock()
	inspector, _ := s.starter.(DeliveryInspector)
	s.mu.Unlock()
	if inspector == nil {
		return deliveryHead{state: commitUnreachable, note: "Remote sessions are disabled on this controller, so the reviewed commit cannot be read."}
	}
	// The project's named checks go with a GitHub read, so a machine that
	// knows them reports them first and its cap on checks drops none.
	var required []string
	if github {
		if policy := s.deliveryPolicy(o); !policy.unread {
			required = policy.Checks()
		}
	}
	ctx, cancel := context.WithTimeout(ctx, deliveryReadWait)
	defer cancel()
	var got terminalproto.InspectResult
	for {
		var err error
		agentID, _, _ := o.MachineFor(item)
		got, err = inspector.OutcomeWorkState(ctx, o.OwnerID, agentID, item.WorkDir, github, required, item.PullNumber)
		if err != nil {
			return deliveryHead{state: commitUnreachable, note: "The machine could not be asked for the commit this work is at. Try again when it is online."}
		}
		if got.Reason != "busy" {
			break
		}
		// The machine reads one GitHub view at a time, and a session list's
		// background pull read may hold it. Wait for that read rather than
		// call the folder unreadable.
		select {
		case <-ctx.Done():
			return deliveryHead{state: commitUnreachable, note: "The machine could not read this folder just now. Try again in a moment."}
		case <-time.After(deliveryBusyWait):
		}
	}
	head := deliveryHead{branch: got.Branch, remote: got.Remote, pull: got.Pull, githubUnread: github && got.Reason == "github_unavailable" && got.Remote != ""}
	head.githubAsked = github && got.Remote != "" && !head.githubUnread
	switch {
	case got.Reason == "not_repo":
		// "Not a repository" is also what a machine says of a folder whose Git
		// it could not read. Only a project reet itself knows is not one is
		// decided without a commit; for a repository it is a failed read.
		if project, err := s.store.FolderProjectFor(o.OwnerID, o.ProjectID); err != nil || project.IsRepo {
			head.state, head.note = commitUnverified, "The machine could not read this folder's Git state, so the commit this work is at is not known. Look again in a moment."
			break
		}
		head.state, head.note = commitNone, "This folder is not a Git repository, so the decision is recorded without a commit."
	case got.Head != "" && terminalproto.ValidCommit(got.Head):
		head.state, head.commit = commitVerified, got.Head
		if mergedAndLeft(got, item) {
			head.commit = got.Pull.HeadOID
		}
	case got.Repo:
		head.state, head.note = commitUnverified, "The machine did not report the commit this work is at. Update reet on that machine, then look again."
	default:
		head.state, head.note = commitUnreachable, "The machine could not read this folder just now. Try again in a moment."
	}
	return head
}

// mergedAndLeft reports whether the pull request was merged and the folder then
// moved to the branch it merged into, as `gh pr merge --delete-branch` leaves
// it. The work is then the commit that merged, not wherever that branch is now.
// Work started again since the merge is new work, read from the folder.
func mergedAndLeft(got terminalproto.InspectResult, item store.GafferOutcomeSession) bool {
	p := got.Pull
	if p == nil || p.MergedAt == 0 || p.HeadOID == "" || got.Branch == "" || got.Branch != p.Base {
		return false
	}
	return !slices.ContainsFunc(item.Stages, func(st store.GafferOutcomeStage) bool {
		return st.Kind != "merge" && st.Kind != "verify" && st.StartedAt > p.MergedAt
	})
}

// DeliveryPull is the pull request of the reviewed work, as GitHub has it.
type DeliveryPull struct {
	Number     int    `json:"number"`
	URL        string `json:"url"`
	State      string `json:"state"`
	HeadCommit string `json:"headCommit,omitempty"`
	// AtHead is whether GitHub's copy is at the reviewed commit. When it is
	// not, its checks say nothing about that commit.
	AtHead bool `json:"atHead"`
}

type DeliveryCheck struct {
	Name  string `json:"name"`
	State string `json:"state"`
	Tone  string `json:"tone"`
	URL   string `json:"url,omitempty"`
}

// DeliveryEvidenceView is one piece of evidence as it stands now. Historical
// marks evidence of an earlier commit or an earlier wording of its criterion,
// which is shown and never counted. Unverified marks evidence that would
// count but could not be checked: a check GitHub no longer reports for the
// reviewed commit, or any evidence while the commit itself cannot be read.
type DeliveryEvidenceView struct {
	store.GafferEvidence
	Historical bool `json:"historical"`
	Unverified bool `json:"unverified"`
}

type DeliveryCriterionView struct {
	ID       string                 `json:"id"`
	Text     string                 `json:"text"`
	Status   string                 `json:"status"`
	Evidence []DeliveryEvidenceView `json:"evidence"`
}

// DeliveryReviewView is one pipeline's delivery review as the person is shown
// it: the criteria with their status and evidence for the commit the machine
// reports now, and the decisions already recorded.
type DeliveryReviewView struct {
	OutcomeID string `json:"outcomeId"`
	Key       string `json:"key"`
	Title     string `json:"title"`
	State     string `json:"state"`
	// Open is whether the pipeline is waiting for a delivery decision.
	Open             bool                           `json:"open"`
	CriteriaRevision int                            `json:"criteriaRevision"`
	ReviewRevision   int                            `json:"reviewRevision"`
	Commit           string                         `json:"commit"`
	CommitState      string                         `json:"commitState"`
	CommitNote       string                         `json:"commitNote"`
	Branch           string                         `json:"branch,omitempty"`
	Remote           string                         `json:"remote,omitempty"`
	Pull             *DeliveryPull                  `json:"pull,omitempty"`
	Checks           []DeliveryCheck                `json:"checks"`
	Criteria         []DeliveryCriterionView        `json:"criteria"`
	Decisions        []store.GafferDeliveryDecision `json:"decisions"`
	// Accepted is whether the delivery in hand was accepted, AcceptedCommit
	// the commit that was, and AcceptedCurrent whether that is still the
	// commit and criteria the pipeline is at.
	Accepted        bool   `json:"accepted"`
	AcceptedCommit  string `json:"acceptedCommit"`
	AcceptedCurrent bool   `json:"acceptedCurrent"`
	// Stages are the stages a delivery can be sent back to, DefaultStage the
	// one offered first, and Next what accepting leads to: "ready_to_merge"
	// (the merge still waits for its own approval), "merge" or "done".
	Stages       []string `json:"stages"`
	DefaultStage string   `json:"defaultStage"`
	Next         string   `json:"next"`
	// PolicyAgainst names what the project's delivery policy holds against
	// accepting the delivery now; CanOverride says the person may accept it
	// anyway, giving a reason.
	PolicyAgainst []string `json:"policyAgainst,omitempty"`
	CanOverride   bool     `json:"canOverride,omitempty"`
}

// counts reports whether evidence is of the commit and the wording under
// review. unknown is set when that cannot be told because the commit could
// not be read.
func evidenceCounts(ev store.GafferEvidence, c store.GafferCriterion, head deliveryHead) (counts, unknown bool) {
	if ev.CriteriaRevision < c.Revision {
		return false, false
	}
	switch head.state {
	case commitVerified:
		return ev.Commit == head.commit, false
	case commitNone:
		return ev.Commit == "", false
	}
	return false, true
}

// criterionView works out one criterion's status from the evidence that
// counts. A reviewer's latest note or artefact is their present verdict; a
// check is read from GitHub as it is now, never from what was saved.
func criterionView(c store.GafferCriterion, evidence []store.GafferEvidence, head deliveryHead) DeliveryCriterionView {
	view := DeliveryCriterionView{ID: c.ID, Text: c.Text, Status: CriterionUnverified, Evidence: []DeliveryEvidenceView{}}
	live := liveChecks(head)
	manual, good, bad, unsure := "", false, false, false
	for _, ev := range evidence {
		if ev.CriterionID != c.ID {
			continue
		}
		item := DeliveryEvidenceView{GafferEvidence: ev}
		counts, unknown := evidenceCounts(ev, c, head)
		switch {
		case unknown:
			item.Unverified = true
		case !counts:
			item.Historical = true
		case ev.Kind == "check":
			check, ok := live[ev.Name]
			if !ok {
				item.Unverified, unsure = true, true
				break
			}
			item.State, item.URL, item.Verdict = check.State, check.URL, ""
			switch checkTone(check.State) {
			case "good":
				item.Verdict, good = CriterionPassed, true
			case "bad":
				item.Verdict, bad = CriterionNeedsWork, true
			default:
				unsure = true
			}
		default:
			manual = ev.Verdict
		}
		view.Evidence = append(view.Evidence, item)
	}
	switch {
	case manual == CriterionNeedsWork || bad:
		view.Status = CriterionNeedsWork
	case unsure:
		view.Status = CriterionUnverified
	case manual == CriterionPassed || good:
		view.Status = CriterionPassed
	}
	return view
}

func deliveryView(o store.GafferOutcome, item store.GafferOutcomeSession, head deliveryHead) DeliveryReviewView {
	view := DeliveryReviewView{OutcomeID: o.ID, Key: item.Key, Title: item.Title, State: item.State, Open: item.State == "delivery_review" && o.ArchivedAt == 0,
		CriteriaRevision: item.CriteriaRevision, ReviewRevision: item.ReviewRevision, Commit: head.commit, CommitState: head.state, CommitNote: head.note,
		Branch: head.branch, Remote: head.remote, Checks: []DeliveryCheck{}, Criteria: []DeliveryCriterionView{}, Decisions: []store.GafferDeliveryDecision{}, Stages: []string{}}
	if head.pull != nil {
		view.Pull = &DeliveryPull{Number: head.pull.Number, URL: head.pull.URL, State: head.pull.State, HeadCommit: head.pull.HeadOID, AtHead: head.atHead()}
		// Each name once, as evidence would read it: the worst of the checks
		// that share it.
		live, listed := liveChecks(head), map[string]bool{}
		for _, named := range head.pull.Checks {
			check, ok := live[named.Name]
			if !ok || listed[named.Name] {
				continue
			}
			listed[named.Name] = true
			view.Checks = append(view.Checks, DeliveryCheck{Name: check.Name, State: check.State, Tone: checkTone(check.State), URL: check.URL})
		}
	}
	for _, c := range item.Criteria {
		view.Criteria = append(view.Criteria, criterionView(c, item.Evidence, head))
	}
	view.Decisions = append(view.Decisions, item.Deliveries...)
	if item.DeliveryAccepted {
		for i := len(item.Deliveries) - 1; i >= 0; i-- {
			if d := item.Deliveries[i]; d.Decision == "accept" {
				view.Accepted, view.AcceptedCommit = true, d.Commit
				view.AcceptedCurrent = head.decidable() && d.Commit == head.commit && d.CriteriaRevision == item.CriteriaRevision
				break
			}
		}
	}
	at := item.Stage
	if at >= len(item.Stages) {
		at = len(item.Stages) - 1
	}
	for i := 0; i <= at; i++ {
		kind, label := item.Stages[i].Kind, item.Stages[i].Label()
		// The merge and the verify are not work to do again: sent back to
		// either, a pipeline would come straight back with nothing changed.
		if kind == "merge" || kind == "verify" {
			continue
		}
		// Parts of a split stage share its label and are offered once.
		if len(view.Stages) == 0 || view.Stages[len(view.Stages)-1] != label {
			view.Stages = append(view.Stages, label)
		}
		if kind == "code" {
			view.DefaultStage = kind
		}
	}
	if view.DefaultStage == "" && len(view.Stages) > 0 {
		view.DefaultStage = view.Stages[len(view.Stages)-1]
	}
	view.Next = "done"
	if item.Stage < len(item.Stages) && item.Stages[item.Stage].Kind == "merge" && item.Stages[item.Stage].State != "done" {
		view.Next = "ready_to_merge"
		if item.MergeApproved || MergesByItself(o, item) {
			view.Next = "merge"
		}
	}
	return view
}

// LiveStatuses are the criteria's statuses by id, and whether they were read
// from a branch just now: only when the machine reported the commit. A folder
// that is not a repository has no branch to read them from.
func (v DeliveryReviewView) LiveStatuses() (map[string]string, bool) {
	return v.statuses(), v.CommitState == commitVerified
}

// withoutEvidenceNow is the numbers of the criteria with no evidence for the
// commit in hand, which an MCP connection cannot accept a delivery without.
func withoutEvidenceNow(v DeliveryReviewView) []string {
	var out []string
	for i, c := range v.Criteria {
		if !slices.ContainsFunc(c.Evidence, func(e DeliveryEvidenceView) bool { return !e.Historical }) {
			out = append(out, strconv.Itoa(i+1))
		}
	}
	return out
}

func (v DeliveryReviewView) statuses() map[string]string {
	out := map[string]string{}
	for _, c := range v.Criteria {
		out[c.ID] = c.Status
	}
	return out
}

// withoutEvidence is an outcome as the Factory page reads it every few
// seconds: the criteria and the decisions, which Home and the list show, and
// not the evidence, which only the review itself shows and reads for itself.
func withoutEvidence(o store.GafferOutcome) store.GafferOutcome {
	sessions := append([]store.GafferOutcomeSession(nil), o.Sessions...)
	for i := range sessions {
		sessions[i].Evidence = nil
	}
	o.Sessions = sessions
	return o
}

// deliveryPipeline reads one pipeline of an outcome the account owns. An
// outcome of another account, or a key the outcome does not have, is not
// found: nothing says it exists.
func (s *Service) deliveryPipeline(uid int64, id, key string) (store.User, store.GafferOutcome, store.GafferOutcomeSession, error) {
	if _, err := s.chatPrincipal(uid); err != nil {
		return store.User{}, store.GafferOutcome{}, store.GafferOutcomeSession{}, err
	}
	user, ok, err := s.store.UserByID(uid)
	if err != nil || !ok {
		return store.User{}, store.GafferOutcome{}, store.GafferOutcomeSession{}, store.ErrNotFound
	}
	o, err := s.store.GafferOutcomeFor(uid, id)
	if err != nil {
		return user, o, store.GafferOutcomeSession{}, err
	}
	o = s.outcomeView(o)
	for _, piece := range o.Sessions {
		if piece.Key == key {
			return user, o, piece, nil
		}
	}
	return user, o, store.GafferOutcomeSession{}, store.ErrNotFound
}

// DeliveryReview reads one pipeline's delivery review. A pipeline with
// criteria has its machine asked for the commit and pull request; one without
// has nothing to review and no machine is asked.
func (s *Service) DeliveryReview(ctx context.Context, uid int64, id, key string) (DeliveryReviewView, error) {
	_, o, item, err := s.deliveryPipeline(uid, id, key)
	if err != nil {
		return DeliveryReviewView{}, err
	}
	return s.deliveryRead(ctx, o, item), nil
}

func (s *Service) deliveryRead(ctx context.Context, o store.GafferOutcome, item store.GafferOutcomeSession) DeliveryReviewView {
	head := deliveryHead{state: commitUnverified}
	if len(item.Criteria) > 0 {
		head = s.readDeliveryHead(ctx, o, item, true)
	}
	return s.policyView(o, head, deliveryView(o, item, head))
}

// policyView adds to an open review what the project's delivery policy holds
// against accepting it now, and whether the person can override that.
func (s *Service) policyView(o store.GafferOutcome, head deliveryHead, view DeliveryReviewView) DeliveryReviewView {
	if !view.Open || !head.decidable() {
		return view
	}
	policy := s.deliveryPolicy(o)
	facts := policyFor(head, policy)
	view.PolicyAgainst = facts.against("this commit")
	view.CanOverride = policy.AllowOverride && facts.overridable()
	return view
}

// deliveryAfter is the review after a write, against the machine's answer
// that write was made on: one write asks the machine once.
func (s *Service) deliveryAfter(uid int64, id, key string, head deliveryHead) (store.GafferOutcome, DeliveryReviewView, error) {
	_, o, item, err := s.deliveryPipeline(uid, id, key)
	if err != nil {
		return o, DeliveryReviewView{}, err
	}
	return o, s.policyView(o, head, deliveryView(o, item, head)), nil
}

func actorName(u store.User) string {
	if name := strings.TrimSpace(u.Name); name != "" {
		return name
	}
	return u.Email
}

// DeliveryCriteriaInput is the person editing a pipeline's criteria, on the
// criteria revision they were shown.
type DeliveryCriteriaInput struct {
	CriteriaRevision int              `json:"criteriaRevision"`
	Criteria         []CriterionInput `json:"criteria"`
}

// SetDeliveryCriteria replaces a pipeline's acceptance criteria. Evidence
// recorded against a wording that changed stops counting. A pipeline that
// never had criteria can be given some while it is still at work, and then
// stops for a delivery review like any other.
func (s *Service) SetDeliveryCriteria(ctx context.Context, uid int64, id, key string, in DeliveryCriteriaInput) (DeliveryReviewView, error) {
	_, o, item, err := s.deliveryPipeline(uid, id, key)
	if err != nil {
		return DeliveryReviewView{}, err
	}
	if o.ArchivedAt > 0 {
		return DeliveryReviewView{}, errOutcomeArchived
	}
	if len(item.Stages) == 0 {
		return DeliveryReviewView{}, invalid("criteria", "Acceptance criteria belong to a pipeline with stages.")
	}
	if len(in.Criteria) > 2*store.MaxGafferCriteria {
		return DeliveryReviewView{}, invalid("criteria", "A pipeline has at most "+strconv.Itoa(store.MaxGafferCriteria)+" acceptance criteria.")
	}
	var refused error
	ended := false
	after, err := s.outcomeStep(uid, id, func(o *store.GafferOutcome) bool {
		refused, ended = nil, false
		for i := range o.Sessions {
			row := &o.Sessions[i]
			if row.Key != key {
				continue
			}
			if o.ArchivedAt > 0 {
				refused = errOutcomeArchived
				return false
			}
			if row.CriteriaRevision != in.CriteriaRevision {
				refused = deliveryConflict("delivery_criteria_changed", "The criteria changed since you looked. Look at them again before editing.")
				return false
			}
			if !hasWorkStage(row.Stages) {
				refused = invalid("criteria", "Acceptance criteria need a stage of work before the merge, and this pipeline only merges.")
				return false
			}
			// Once the merge stage has started the review can no longer hold
			// anything: criteria changed now would be recorded and never enforced.
			if row.Stage < len(row.Stages) && row.Stages[row.Stage].Kind == "merge" && row.State != "delivery_review" && row.State != "ready_to_merge" {
				refused = invalid("criteria", "This pipeline's merge has started, so its criteria can no longer change. Send it back to review it against others.")
				return false
			}
			switch row.State {
			case "starting", "advancing":
				// The controller is deciding where this pipeline goes next, on
				// the criteria it read: they do not change under it.
				refused = invalid("criteria", "This pipeline is moving to its next stage. Edit its criteria again in a moment.")
				return false
			case "waiting", "following", "delivery_review", "unfollowed":
			case "ready_to_merge":
				// Past its delivery review: criteria can be reworded, not begun.
				if len(row.Criteria) == 0 {
					refused = invalid("criteria", "This pipeline is already waiting for its merge. Send it back to give it acceptance criteria.")
					return false
				}
			default:
				refused = invalid("criteria", "This pipeline has finished or was not started, so its criteria can no longer change.")
				return false
			}
			next, err := newCriteria(row.Criteria, in.Criteria, row.CriteriaRevision+1)
			if err != nil {
				refused = err
				return false
			}
			if len(next) == 0 && row.State == "delivery_review" {
				refused = invalid("criteria", "This delivery is waiting for your decision. Accept it or send it back before removing every criterion.")
				return false
			}
			same := len(next) == len(row.Criteria)
			for j := 0; same && j < len(next); j++ {
				same = next[j].ID == row.Criteria[j].ID && next[j].Text == row.Criteria[j].Text
			}
			if same {
				return false
			}
			row.Criteria, row.CriteriaRevision, row.UpdatedAt = next, row.CriteriaRevision+1, time.Now().UnixMilli()
			ended = reviewTaken(row)
			return true
		}
		refused = store.ErrNotFound
		return false
	})
	if refused != nil {
		return DeliveryReviewView{}, refused
	}
	if err != nil {
		return DeliveryReviewView{}, err
	}
	if ended {
		s.auditPipeline(after, key) // It waits for the person from now on.
	}
	return s.DeliveryReview(ctx, uid, id, key)
}

// DeliveryEvidenceInput is the reviewer recording evidence against one
// criterion, on the review they were shown.
type DeliveryEvidenceInput struct {
	RequestID      string `json:"requestId"`
	ReviewRevision int    `json:"reviewRevision"`
	CriterionID    string `json:"criterionId"`
	Kind           string `json:"kind"`
	Verdict        string `json:"verdict,omitempty"`
	Text           string `json:"text,omitempty"`
	URL            string `json:"url,omitempty"`
	Name           string `json:"name,omitempty"`
}

// artefactLink accepts only a link inside the pipeline's own GitHub
// repository, as the machine named it: a run, an artefact, a commit, a file.
// It answers the link as it is kept. The path is judged decoded, because a
// browser reads an encoded dot segment as the real thing, and a path that
// climbs, or hides a separator in an encoding, is refused.
func artefactLink(raw, remote string) (string, bool) {
	if remote == "" || len(raw) > 2048 || strings.ContainsAny(raw, " \t\r\n\\") {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != "github.com" || u.User != nil || u.Opaque != "" {
		return "", false
	}
	if lower := strings.ToLower(u.EscapedPath()); strings.Contains(lower, "%2f") || strings.Contains(lower, "%5c") {
		return "", false
	}
	for _, segment := range strings.Split(u.Path, "/") {
		if segment == "." || segment == ".." {
			return "", false
		}
	}
	if !strings.HasPrefix(strings.ToLower(u.Path), "/"+strings.ToLower(remote)+"/") {
		return "", false
	}
	return u.String(), true
}

// AddDeliveryEvidence records evidence against a criterion at the commit the
// machine reports now. A note is the reviewer's own and is kept as such; an
// artefact is a link inside the pipeline's repository; a check is one GitHub
// reports for the reviewed commit, whose state is read from the machine and
// never taken from the request.
func (s *Service) AddDeliveryEvidence(ctx context.Context, uid int64, id, key string, in DeliveryEvidenceInput) (DeliveryReviewView, error) {
	user, o, item, err := s.deliveryPipeline(uid, id, key)
	if err != nil {
		return DeliveryReviewView{}, err
	}
	if !store.ValidGafferOutcomeID(in.RequestID) {
		return DeliveryReviewView{}, invalid("requestId", "A request ID is 32 lowercase hexadecimal characters.")
	}
	for _, ev := range item.Evidence {
		if ev.ID == in.RequestID {
			// Asked for before under this request: it is already recorded.
			// The same request with other content is not that evidence.
			if ev.CriterionID != in.CriterionID || ev.Kind != in.Kind || ev.Text != strings.TrimSpace(in.Text) || in.Kind == "check" && ev.Name != in.Name || in.Kind != "check" && ev.Verdict != in.Verdict {
				return DeliveryReviewView{}, deliveryConflict("delivery_request_reused", "That request already recorded different evidence. Reload the review and add it again.")
			}
			return s.deliveryRead(ctx, o, item), nil
		}
	}
	if o.ArchivedAt > 0 {
		return DeliveryReviewView{}, errOutcomeArchived
	}
	if item.State != "delivery_review" {
		return DeliveryReviewView{}, deliveryConflict("delivery_closed", "This delivery is not waiting for a decision any more. Look at it again.")
	}
	if item.ReviewRevision != in.ReviewRevision {
		return DeliveryReviewView{}, deliveryConflict("delivery_changed", "This review changed since you looked. Look at it again before adding to it.")
	}
	found := false
	for _, c := range item.Criteria {
		found = found || c.ID == in.CriterionID
	}
	if !found {
		return DeliveryReviewView{}, invalid("criterionId", "That criterion is not part of this pipeline.")
	}
	text := strings.TrimSpace(in.Text)
	if text != "" && (len(text) > maxEvidenceTextBytes || !store.ValidWorkerText(text)) {
		return DeliveryReviewView{}, invalid("text", "Write the note in up to 1,000 UTF-8 bytes of plain text.")
	}
	verdict := in.Verdict
	if in.Kind != "check" && verdict != CriterionPassed && verdict != CriterionNeedsWork {
		return DeliveryReviewView{}, invalid("verdict", "Say whether this shows the criterion passed or needs work.")
	}
	switch in.Kind {
	case "note":
		if text == "" {
			return DeliveryReviewView{}, invalid("text", "Write what you checked.")
		}
	case "artefact", "check":
	default:
		return DeliveryReviewView{}, invalid("kind", "Evidence is a reviewer note, an artefact link or a GitHub check.")
	}
	head := s.readDeliveryHead(ctx, o, item, true)
	if !head.decidable() {
		return DeliveryReviewView{}, deliveryConflict("delivery_head_unverified", head.note)
	}
	ev := store.GafferEvidence{ID: in.RequestID, CriterionID: in.CriterionID, Kind: in.Kind, Verdict: verdict, Text: text, Commit: head.commit, CriteriaRevision: item.CriteriaRevision, By: uid, ByName: actorName(user), At: time.Now().UnixMilli()}
	switch in.Kind {
	case "artefact":
		link, ok := artefactLink(in.URL, head.remote)
		if !ok {
			return DeliveryReviewView{}, invalid("url", "Link an artefact inside this pipeline's own repository on github.com, by https.")
		}
		ev.URL = link
	case "check":
		if !head.atHead() {
			return DeliveryReviewView{}, invalid("name", "GitHub has no pull request at the reviewed commit, so none of its checks can be evidence for it yet. Push the work, then look again.")
		}
		check, ok := liveChecks(head)[in.Name]
		if ok = ok && in.Name != ""; ok {
			ev.Name, ev.State, ev.URL, ev.Verdict = check.Name, check.State, check.URL, ""
		}
		if !ok {
			return DeliveryReviewView{}, invalid("name", "GitHub reports no check of that name for the reviewed commit.")
		}
	}
	var refused error
	ended := false
	after, err := s.outcomeStep(uid, id, func(o *store.GafferOutcome) bool {
		refused, ended = nil, false
		for i := range o.Sessions {
			row := &o.Sessions[i]
			if row.Key != key {
				continue
			}
			for _, have := range row.Evidence {
				if have.ID == ev.ID {
					return false
				}
			}
			if o.ArchivedAt > 0 || row.State != "delivery_review" {
				refused = deliveryConflict("delivery_closed", "This delivery is not waiting for a decision any more. Look at it again.")
				return false
			}
			if row.ReviewRevision != in.ReviewRevision || row.CriteriaRevision != ev.CriteriaRevision {
				refused = deliveryConflict("delivery_changed", "This review changed since you looked. Look at it again before adding to it.")
				return false
			}
			if !addEvidence(row, ev) {
				refused = invalid("evidence", "This review holds as much evidence for this commit as it can. Decide on what is recorded.")
				return false
			}
			row.UpdatedAt = time.Now().UnixMilli()
			ended = reviewTaken(row)
			return true
		}
		refused = store.ErrNotFound
		return false
	})
	if refused != nil {
		return DeliveryReviewView{}, refused
	}
	if err != nil {
		return DeliveryReviewView{}, err
	}
	if ended {
		s.auditPipeline(after, key) // It waits for the person from now on.
	}
	_, view, err := s.deliveryAfter(uid, id, key, head)
	return view, err
}

// trimDeliveries keeps a pipeline's decisions to store.MaxGafferDeliveries,
// dropping the oldest that are not acceptances first: an acceptance outlives
// the trim, so a request sent again and an audit still find what was accepted
// (4D-3). Acceptances go, oldest first, only when they alone are over it.
func trimDeliveries(row *store.GafferOutcomeSession) {
	for len(row.Deliveries) > store.MaxGafferDeliveries {
		// The newest entry is the decision just recorded, so it is never the one dropped.
		at := max(slices.IndexFunc(row.Deliveries[:len(row.Deliveries)-1], func(d store.GafferDeliveryDecision) bool { return d.Decision != "accept" }), 0)
		row.Deliveries = slices.Delete(slices.Clone(row.Deliveries), at, at+1)
	}
}

// addEvidence adds ev to a pipeline's evidence. The oldest evidence of other
// commits makes room. Evidence of ev's commit is never dropped, since losing
// one could turn a criterion that needs work into one that passed, and nor is
// that of the commit last accepted, so an audit still finds what the
// acceptance rested on (4D-3): false, with row unchanged, when there is no
// room left.
func addEvidence(row *store.GafferOutcomeSession, ev store.GafferEvidence) bool {
	accepted := ""
	for i := len(row.Deliveries) - 1; i >= 0 && accepted == ""; i-- {
		if row.Deliveries[i].Decision == "accept" {
			accepted = row.Deliveries[i].Commit
		}
	}
	kept := append(slices.Clone(row.Evidence), ev)
	for j := 0; len(kept) > store.MaxGafferEvidence && j < len(kept); {
		if kept[j].Commit != ev.Commit && (accepted == "" || kept[j].Commit != accepted) {
			kept = append(kept[:j], kept[j+1:]...)
			continue
		}
		j++
	}
	if len(kept) > store.MaxGafferEvidence {
		return false
	}
	row.Evidence = kept
	return true
}

// verifyEvidence is a verify stage's verdicts as evidence, one per criterion,
// at the commit the machine reports now. A criterion with no verdict is
// recorded as not reported. None is made while the commit cannot be read:
// evidence of an unknown commit would never count.
func (s *Service) verifyEvidence(o store.GafferOutcome, item store.GafferOutcomeSession, verdicts []stageVerdict) []store.GafferEvidence {
	head := s.readDeliveryHead(context.Background(), o, item, false)
	if !head.decidable() {
		return nil
	}
	given := map[int]stageVerdict{}
	for _, v := range verdicts {
		given[v.Criterion] = v
	}
	out, now := []store.GafferEvidence{}, time.Now().UnixMilli()
	for i, c := range item.Criteria {
		v, ok := given[i+1]
		if !ok {
			v = stageVerdict{Verdict: CriterionUnverified, Note: "The verify agent did not report on this criterion."}
		}
		id, err := newChatID()
		if err != nil {
			return nil
		}
		out = append(out, store.GafferEvidence{ID: id, CriterionID: c.ID, Kind: "note", Verdict: v.Verdict, Text: v.Note, Commit: head.commit, CriteriaRevision: item.CriteriaRevision, ByName: verifyAuthor, At: now})
	}
	return out
}

// verifyAuthor names a verify stage's evidence in the review.
const verifyAuthor = "Gaffer verify"

// DeliveryDecisionInput is the person's decision on a delivery, with what
// they were shown when they made it: the criteria revision, the review
// revision, the commit and each criterion's status.
type DeliveryDecisionInput struct {
	RequestID        string            `json:"requestId"`
	Decision         string            `json:"decision"`
	CriteriaRevision int               `json:"criteriaRevision"`
	ReviewRevision   int               `json:"reviewRevision"`
	Commit           string            `json:"commit"`
	Statuses         map[string]string `json:"statuses"`
	Notes            string            `json:"notes,omitempty"`
	Stage            string            `json:"stage,omitempty"`
	Confirmed        bool              `json:"confirmed"`
	// Override is the person's reason for accepting against the project's
	// delivery policy, where the project allows it. Only the person's own
	// route passes it: MCP never sets it, and Gaffer does not decide here.
	Override string `json:"override,omitempty"`
	// Overriding is what the review the person overrode said the policy held
	// against the delivery (policyAgainst). An override is refused when the
	// policy now holds anything more, so it never excuses a blocker the
	// person was not shown.
	Overriding []string `json:"overriding,omitempty"`
	// ByMCP marks a decision an MCP connection made, which is held to the
	// send-back limit. It is never read from a request body.
	ByMCP bool `json:"-"`
	// Log writes the decision to the activity log once it is recorded: an
	// acceptance before the pipeline's next step is logged, a send-back once
	// the session it left is ended. A repeat is not logged.
	Log func(store.GafferDeliveryDecision) `json:"-"`
}

// by is who sends the pipeline back with this decision.
func (in DeliveryDecisionInput) by() string {
	if in.ByMCP {
		return sentByMCP
	}
	return sentByPerson
}

// errDeliveryReplay marks a write that found its own request already recorded.
var errDeliveryReplay = errors.New("delivery decision already recorded")

func sameDecision(d store.GafferDeliveryDecision, in DeliveryDecisionInput, notes string) bool {
	return d.Decision == in.Decision && d.Commit == in.Commit && d.CriteriaRevision == in.CriteriaRevision && d.Notes == notes && (in.Stage == "" || d.Stage == in.Stage) &&
		(d.Override == nil || d.Override.Reason == strings.TrimSpace(in.Override))
}

func recordedDecision(item store.GafferOutcomeSession, request string) (store.GafferDeliveryDecision, bool) {
	for _, d := range item.Deliveries {
		if d.RequestID == request {
			return d, true
		}
	}
	return store.GafferDeliveryDecision{}, false
}

// sentBackWords is what the agent of a sent-back stage is told: the criteria
// that need work with the reviewer's note on each, the criteria nobody
// verified, what GitHub's pull request holds against the merge (held), and the
// reviewer's own notes.
func sentBackWords(view DeliveryReviewView, held []string, notes string) string {
	return sentBackFrom("the person's delivery review", view, held, notes)
}

// heldAgainst is what a worker is told GitHub holds against the merge of the commit under review: nothing of a pull
// request that is not open at it.
func heldAgainst(head deliveryHead, facts policyFacts) []string {
	if !openAtHead(head) || facts.hard != "" {
		return nil
	}
	return facts.against("commit " + commitShort(head.commit))
}

// heldForSendBack is heldAgainst for a send-back to stage that a person or an MCP connection asked for, a conflict with
// the base branch included. A stage that pushes nothing is not told. Nor is any stage told of a conflict
// unless auto-merge is known to be off: GitHub could merge the fix before anyone reviews it, and the merge gate's note says so.
func (s *Service) heldForSendBack(o store.GafferOutcome, head deliveryHead, stage string) []string {
	if stagePushesNothing(stage) || !openAtHead(head) {
		return nil
	}
	facts := mergeFacts(head, s.deliveryPolicy(o), nil)
	if !autoMergeOff(head.pull) {
		facts.conflict = ""
	}
	return heldAgainst(head, facts)
}

// stagePushesNothing is whether a stage is not one to put a pull request right in: a plan or design writes no code, and
// a merge merges the commit that was approved.
func stagePushesNothing(kind string) bool {
	return kind == "plan" || kind == "design" || kind == "merge"
}

// withHeld adds what GitHub holds against the merge to what a sent-back stage is told. GitHub's list gives way to the
// words before it, down to 200 bytes: the agent can read the rest on GitHub.
func withHeld(text string, held []string) string {
	if len(held) == 0 {
		return text
	}
	right := putRightWords(held)
	if strings.HasPrefix(held[0], conflictsWords) {
		right += " To resolve the conflict, " + conflictSteps + "."
	}
	most := maxDeliverySentBackBytes - len(" ") - len(right)
	text = clipTo(text, most-200)
	return text + " " + clipBytes(heldBackWords(held), min(900, most-len(text))) + right
}

// sentBackFrom is sentBackWords for a send-back that came from elsewhere, with
// what GitHub's pull request holds against the merge (held), if anything.
func sentBackFrom(from string, view DeliveryReviewView, held []string, notes string) string {
	short := view.Commit
	if len(short) > 12 {
		short = short[:12]
	}
	text := "Sent back from " + from
	if short != "" {
		text += " of commit " + short
	}
	text += "."
	var failed, unsure []string
	for i, c := range view.Criteria {
		line := strconv.Itoa(i+1) + ". " + c.Text
		switch c.Status {
		case CriterionNeedsWork:
			for j := len(c.Evidence) - 1; j >= 0; j-- {
				ev := c.Evidence[j]
				if ev.Historical || ev.Unverified || ev.Verdict != CriterionNeedsWork {
					continue
				}
				if ev.Kind == "check" {
					line += " (GitHub check “" + ev.Name + "” failed)"
				} else if ev.Text != "" {
					line += " (reviewer: " + clipBytes(ev.Text, 300) + ")"
				}
				break
			}
			failed = append(failed, line)
		case CriterionUnverified:
			unsure = append(unsure, line)
		}
	}
	work := ""
	if len(failed) > 0 {
		work = " These acceptance criteria need work: " + strings.Join(failed, " ")
	}
	if notes != "" {
		notes = " The reviewer's notes: " + clipBytes(notes, 900)
	}
	// What the reviewer wrote comes first: a full prompt keeps only the beginning of these words, as the history does.
	text = withHeld(text+notes+work, held)
	if len(unsure) > 0 {
		text += " These were not verified, so show how each is met: " + strings.Join(unsure, " ")
	}
	return clipTo(text, maxDeliverySentBackBytes)
}

// DecideDelivery records the person's decision on a delivery: accept it, or
// send it back. The decision is of the review they were shown, so the commit
// is read from the machine again and the statuses worked out again first, and
// the write itself re-checks the pipeline's state and both revisions. The
// same request asked again answers the decision it already recorded; two
// people deciding at once leave one decision.
//
// Accepting lets the pipeline carry on to what comes next. It approves no
// merge: a pipeline whose merge waits for the person still waits for it.
// The bool reports whether this call recorded the decision, rather than
// answering one an earlier call recorded.
func (s *Service) DecideDelivery(ctx context.Context, uid int64, id, key string, in DeliveryDecisionInput) (store.GafferOutcome, DeliveryReviewView, store.GafferDeliveryDecision, bool, error) {
	none := store.GafferDeliveryDecision{}
	user, o, item, err := s.deliveryPipeline(uid, id, key)
	if err != nil {
		return o, DeliveryReviewView{}, none, false, err
	}
	if !store.ValidGafferOutcomeID(in.RequestID) {
		return o, DeliveryReviewView{}, none, false, invalid("requestId", "A request ID is 32 lowercase hexadecimal characters.")
	}
	if in.Decision != "accept" && in.Decision != "send_back" {
		return o, DeliveryReviewView{}, none, false, invalid("decision", "Accept the delivery or send it back.")
	}
	notes := strings.TrimSpace(in.Notes)
	if notes != "" && (len(notes) > maxDeliveryNotesBytes || !store.ValidWorkerText(notes)) {
		return o, DeliveryReviewView{}, none, false, invalid("notes", "Write the notes in up to 2,000 UTF-8 bytes of plain text.")
	}
	if in.Commit != "" && !terminalproto.ValidCommit(in.Commit) || in.Stage != "" && stageIndex(in.Stage) < 0 && !slices.ContainsFunc(item.Stages, func(st store.GafferOutcomeStage) bool { return st.Label() == in.Stage }) || len(in.Statuses) > store.MaxGafferCriteria {
		return o, DeliveryReviewView{}, none, false, invalid("decision", "Reload this delivery review and decide again.")
	}
	replay := func() (store.GafferOutcome, DeliveryReviewView, store.GafferDeliveryDecision, bool, error) {
		_, o, item, err := s.deliveryPipeline(uid, id, key)
		if err != nil {
			return o, DeliveryReviewView{}, none, false, err
		}
		d, ok := recordedDecision(item, in.RequestID)
		if !ok {
			return o, DeliveryReviewView{}, none, false, store.ErrGafferOutcomeBusy
		}
		if !sameDecision(d, in, notes) {
			return o, DeliveryReviewView{}, none, false, deliveryConflict("delivery_request_reused", "That request already recorded a different decision. Reload the review and decide again.")
		}
		return withoutEvidence(o), s.deliveryRead(ctx, o, item), d, false, nil
	}
	if _, ok := recordedDecision(item, in.RequestID); ok {
		return replay()
	}
	if !in.Confirmed {
		return o, DeliveryReviewView{}, none, false, invalid("decision", "Confirm the decision before it is recorded.")
	}
	if o.ArchivedAt > 0 {
		return o, DeliveryReviewView{}, none, false, errOutcomeArchived
	}
	closed := deliveryConflict("delivery_closed", "This delivery has already been decided, or is no longer waiting for a decision. Look at it again.")
	changed := deliveryConflict("delivery_changed", "The evidence or a check changed since you looked. Look at the review again before deciding.")
	criteriaChanged := deliveryConflict("delivery_criteria_changed", "The acceptance criteria changed since you looked. Look at the review again before deciding.")
	if item.State != "delivery_review" {
		return o, DeliveryReviewView{}, none, false, closed
	}
	if item.CriteriaRevision != in.CriteriaRevision {
		return o, DeliveryReviewView{}, none, false, criteriaChanged
	}
	if item.ReviewRevision != in.ReviewRevision {
		return o, DeliveryReviewView{}, none, false, changed
	}
	if err := s.outcomesReady(); err != nil {
		return o, DeliveryReviewView{}, none, false, err
	}
	// What the machine says now, not what the page was told: the head, and
	// GitHub's checks, which a check given as evidence is read from.
	head := s.readDeliveryHead(ctx, o, item, true)
	if !head.decidable() {
		return o, DeliveryReviewView{}, none, false, deliveryConflict("delivery_head_unverified", head.note)
	}
	if head.commit != in.Commit {
		return o, DeliveryReviewView{}, none, false, deliveryConflict("delivery_head_changed", "The work is at a different commit from the one you reviewed. Look at the review again before deciding.")
	}
	view := deliveryView(o, item, head)
	statuses := view.statuses()
	if len(statuses) != len(in.Statuses) {
		return o, DeliveryReviewView{}, none, false, changed
	}
	for id, status := range statuses {
		if in.Statuses[id] != status {
			return o, DeliveryReviewView{}, none, false, changed
		}
	}
	reason := strings.TrimSpace(in.Override)
	var override *store.GafferDeliveryOverride
	if in.Decision == "accept" {
		// The project's delivery policy holds an acceptance to what the merge
		// gate holds a merge to. A check still running does not refuse it,
		// since the merge gate waits for it (the person's choice, 20 December
		// 2026). Where the project allows it, the person can override it with
		// a reason; Gaffer and MCP never pass one.
		policy := s.deliveryPolicy(o)
		facts := policyFor(head, policy)
		if against := facts.against("the commit you reviewed"); len(against) > 0 {
			said := "This delivery cannot be accepted yet: " + namesAnd(against) + ". The project's delivery policy holds it back until that is put right."
			switch {
			case reason == "" || !facts.overridable():
				return o, DeliveryReviewView{}, none, false, deliveryConflict("delivery_policy", said)
			case !policy.AllowOverride:
				return o, DeliveryReviewView{}, none, false, deliveryConflict("delivery_policy", said+" This project does not allow overriding it.")
			case len(reason) > maxDeliveryNotesBytes || !store.ValidWorkerText(reason):
				return o, DeliveryReviewView{}, none, false, invalid("override", "Write the reason in up to 2,000 UTF-8 bytes of plain text.")
			}
			for _, now := range facts.against("this commit") {
				if !slices.Contains(in.Overriding, now) {
					return o, DeliveryReviewView{}, none, false, deliveryConflict("delivery_policy_changed", "What the project's delivery policy holds against this delivery changed since you looked: "+now+". Look again before overriding it.")
				}
			}
			override = &store.GafferDeliveryOverride{Reason: reason, Checks: facts.failing, Threads: facts.threads, ChangesRequested: facts.changes}
		}
		// A person may accept a criterion nobody recorded evidence for: the
		// page asks them first, naming how many are not Passed.
		if bare := withoutEvidenceNow(view); in.ByMCP && len(bare) > 0 {
			return o, DeliveryReviewView{}, none, false, invalid("decision", "Add evidence for "+criteriaNamed(bare)+" before accepting: a note on what you checked is enough.")
		}
	}
	decision := store.GafferDeliveryDecision{RequestID: in.RequestID, Decision: in.Decision, Commit: head.commit, CriteriaRevision: item.CriteriaRevision, By: uid, ByName: actorName(user), At: time.Now().UnixMilli(), Notes: notes, Statuses: statuses, Override: override}
	for _, c := range view.Criteria {
		if c.Status == CriterionNeedsWork {
			decision.Failed = append(decision.Failed, c.ID)
		}
	}
	// check is the conditional part of the write: the pipeline is still
	// waiting, on the review and criteria the decision was made on, this
	// request has not been recorded, and nobody stopped the outcome while
	// GitHub was read. It runs on the record being written, and record then
	// notes the decision on it.
	stopped := o.State == "stopped"
	check := func(o store.GafferOutcome, row store.GafferOutcomeSession) error {
		if _, ok := recordedDecision(row, in.RequestID); ok {
			return errDeliveryReplay
		}
		if row.State != "delivery_review" {
			return closed
		}
		if row.CriteriaRevision != in.CriteriaRevision {
			return criteriaChanged
		}
		if row.ReviewRevision != in.ReviewRevision {
			return changed
		}
		if o.State == "stopped" && !stopped {
			return deliveryConflict("delivery_stopped", "This outcome was stopped while your decision was being recorded, so nothing was recorded. Decide again if you still want the work to carry on.")
		}
		return nil
	}
	record := func(row *store.GafferOutcomeSession) {
		row.Deliveries = append(row.Deliveries, decision)
		trimDeliveries(row)
		reviewTaken(row)
	}
	log := func() {
		if err == nil && in.Log != nil {
			in.Log(decision)
		}
	}
	if in.Decision == "send_back" {
		if notes == "" && len(decision.Failed) == 0 {
			return o, DeliveryReviewView{}, none, false, invalid("notes", "Say what needs to change, or record which criterion needs work, before sending this back.")
		}
		decision.Stage = in.Stage
		if decision.Stage == "" {
			decision.Stage = view.DefaultStage
		}
		offered := false
		for _, kind := range view.Stages {
			offered = offered || kind == decision.Stage
		}
		if !offered {
			return o, DeliveryReviewView{}, none, false, invalid("stage", "Choose a stage this pipeline has done to send the delivery back to. The merge is not one of them.")
		}
		words := sentBackWords(view, s.heldForSendBack(o, head, decision.Stage), notes)
		_, err = s.sendPipelineBack(uid, id, key, decision.Stage, in.by(), func(string) string { return words }, check, record, nil)
		log()
	} else {
		var refused error
		s.accepting.Lock()
		_, err = s.outcomeStep(uid, id, func(o *store.GafferOutcome) bool {
			refused = nil
			for i := range o.Sessions {
				row := &o.Sessions[i]
				if row.Key != key {
					continue
				}
				if o.ArchivedAt > 0 {
					refused = errOutcomeArchived
					return false
				}
				if refused = check(*o, *row); refused != nil {
					return false
				}
				record(row)
				// Accepting is the person asking for the work to carry on, as
				// approving a merge is; it approves no merge itself.
				settleStoppedOutcome(o)
				row.DeliveryAccepted, row.State, row.Note, row.UpdatedAt = true, "advancing", "You accepted the delivery. Moving on.", time.Now().UnixMilli()
				o.State = "starting"
				return true
			}
			refused = store.ErrNotFound
			return false
		})
		if refused != nil {
			err = refused
		}
		log()
		s.accepting.Unlock()
	}
	if errors.Is(err, errDeliveryReplay) {
		return replay()
	}
	if err != nil {
		return o, DeliveryReviewView{}, none, false, err
	}
	s.wakeOutcomes()
	o, after, err := s.deliveryAfter(uid, id, key, head)
	return withoutEvidence(o), after, decision, err == nil, err
}
