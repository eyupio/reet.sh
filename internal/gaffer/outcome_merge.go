package gaffer

import (
	"context"
	"sync"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// reconcileMerged ends pipelines whose pull request GitHub has confirmed as
// merged at the commit their folder is at. It runs on the outcome supervisor's
// own cycle, so a merge by someone else during a following stage ends that
// session and moves the pipeline on instead of leaving the agent running. One
// made by hand while the pipeline waits at Ready to merge moves it on too.
func (s *Service) reconcileMerged(ctx context.Context) {
	s.reconciling.Lock()
	defer s.reconciling.Unlock()
	rows, err := s.store.FollowedGafferOutcomes()
	if err != nil {
		return
	}
	for _, o := range rows {
		if ctx.Err() != nil {
			return
		}
		if o.State == "stopped" {
			continue
		}
		if _, err := s.chatPrincipal(o.OwnerID); err != nil {
			continue
		}
		for _, piece := range o.Sessions {
			if ctx.Err() != nil {
				return
			}
			if piece.State != "following" || piece.WorkDir == "" || piece.SessionID == "" {
				continue
			}
			s.reconcilePipeline(ctx, o, piece)
		}
	}
	s.reconcileReady(ctx)
}

// reconcileReady looks for a merge made by hand on one pipeline at Ready to merge a machine, the one asked about longest
// ago, and on each at most once every checksEvery: a machine reads one GitHub view at a time, and a merge just approved
// needs it too. The machines are asked side by side, so that one that is slow holds up no other.
func (s *Service) reconcileReady(ctx context.Context) {
	rows, err := s.store.ReadyGafferOutcomes()
	if err != nil || ctx.Err() != nil {
		return
	}
	type look struct {
		at   time.Time
		id   string
		o    store.GafferOutcome
		item store.GafferOutcomeSession
	}
	asked, due, next := map[string]time.Time{}, time.Now().Add(-checksEvery), map[string]look{}
	for _, o := range rows {
		if o.State == "stopped" {
			continue
		}
		if _, err := s.chatPrincipal(o.OwnerID); err != nil {
			continue
		}
		for _, piece := range o.Sessions {
			if piece.State != "ready_to_merge" || piece.WorkDir == "" {
				continue
			}
			id := o.ID + " " + piece.Key
			asked[id] = s.readyAsked[id]
			machine, _, _ := o.MachineFor(piece)
			if first, ok := next[machine]; asked[id].Before(due) && (!ok || asked[id].Before(first.at)) {
				next[machine] = look{asked[id], id, o, piece}
			}
		}
	}
	s.readyAsked = asked
	var wg sync.WaitGroup
	for _, one := range next {
		asked[one.id] = time.Now()
		wg.Go(func() { s.reconcilePipeline(ctx, one.o, one.item) })
	}
	wg.Wait()
}

// reconcilePipeline asks GitHub about one pipeline and records its merge.
func (s *Service) reconcilePipeline(ctx context.Context, o store.GafferOutcome, piece store.GafferOutcomeSession) {
	head := s.readDeliveryHead(ctx, o, piece, true)
	if head.pull != nil && head.pull.Number > 0 {
		s.rememberPull(o, piece, head.pull)
	}
	if pull := mergedHead(head); pull != nil {
		s.completeMerged(ctx, o, piece, pull, "")
	} else if pull, at := mergedElsewhere(head, piece); pull != nil && piece.State == "ready_to_merge" {
		s.completeMerged(ctx, o, piece, pull, at)
	}
}

// rememberPull keeps the pull request number and address on the pipeline, so
// GitHub can be asked for it by number after the branch is deleted.
func (s *Service) rememberPull(o store.GafferOutcome, item store.GafferOutcomeSession, pull *terminalproto.InspectPull) {
	if item.PullNumber == pull.Number && item.PullURL == pull.URL {
		return
	}
	_, _ = s.outcomeStep(o.OwnerID, o.ID, func(o *store.GafferOutcome) bool {
		for i := range o.Sessions {
			row := &o.Sessions[i]
			if row.Key != item.Key {
				continue
			}
			if row.PullNumber == pull.Number && row.PullURL == pull.URL {
				return false
			}
			row.PullNumber, row.PullURL = pull.Number, pull.URL
			return true
		}
		return false
	})
}

// completeMerged records the merge on the pipeline and ends the session it
// has. Only the one write that still sees the pipeline as it was read moves
// it, so a repeated or concurrent reconciliation does nothing twice. elsewhere
// says where it merged when that is not the commit its folder is at.
func (s *Service) completeMerged(ctx context.Context, o store.GafferOutcome, item store.GafferOutcomeSession, pull *terminalproto.InspectPull, elsewhere string) {
	uid, id, key := o.OwnerID, o.ID, item.Key
	session, conversation := item.SessionID, item.ConversationID
	now := time.Now().UnixMilli()
	why := "The pull request was merged on GitHub: " + pull.URL
	if pull.URL == "" {
		why = "The pull request was merged on GitHub."
	}
	why += elsewhere
	wrote := false
	after, err := s.outcomeStep(uid, id, func(o *store.GafferOutcome) bool {
		wrote = false
		if o.State == "stopped" || o.ArchivedAt > 0 {
			return false
		}
		for i := range o.Sessions {
			row := &o.Sessions[i]
			if row.Key != key || row.State != item.State || row.SessionID != session {
				continue
			}
			row.PullNumber, row.PullURL = pull.Number, pull.URL
			if len(row.Stages) == 0 {
				row.State, row.Note, row.UpdatedAt = "done", why, now
				wrote = true
				return true
			}
			if row.Stage >= len(row.Stages) {
				return false
			}
			// The merge proves every stage up to the merge stage is finished;
			// any stage planned after the merge still runs. Once the pipeline
			// has moved past its merge stage, a later merge is old news and
			// must not cut a post-merge stage short.
			mergeAt, passedMerge := -1, false
			for i := 0; i < len(row.Stages); i++ {
				if row.Stages[i].Kind != "merge" {
					continue
				}
				if i < row.Stage {
					passedMerge = true
					continue
				}
				mergeAt = i
			}
			if passedMerge && mergeAt < 0 {
				return false
			}
			last := row.Stage
			if mergeAt >= row.Stage {
				last = mergeAt
			}
			for i := row.Stage; i <= last; i++ {
				stage := &row.Stages[i]
				if stage.State == "done" {
					continue
				}
				stage.State, stage.EndedAt, stage.ClosedBy = "done", now, "github"
				if stage.Summary == "" {
					stage.Summary = clipBytes("Pull request merged on GitHub: "+pull.URL, maxHandoverBytes)
				}
			}
			stage := row.Stages[last]
			if stage.Kind == "merge" && len(row.Criteria) > 0 && !acceptedAt(*row, pull.HeadOID) {
				row.DeliveryAccepted, row.MergeApproved = false, false
				row.ReviewRevision++
				row.Stage = last
				row.State, row.Note, row.UpdatedAt = "delivery_review", mergedUnreviewedNote(elsewhere), now
				wrote = true
				return true
			}
			row.Stage = last
			row.State, row.Note, row.UpdatedAt = "advancing", why, now
			if o.State != "starting" {
				o.State = "starting"
			}
			wrote = true
			return true
		}
		return false
	})
	if err != nil || !wrote {
		return
	}
	// Logged before the session is ended, which can take a while: the log keeps the order in which things happened.
	s.auditPipeline(after, key)
	s.stopPipelineGoal(uid, conversation, why)
	s.endFinishedSession(ctx, after, key, session, why)
	s.wakeOutcomes()
}
