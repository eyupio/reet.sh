package gaffer

import (
	"context"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// reconcileMerged ends pipelines whose pull request GitHub has confirmed as
// merged at the commit their folder is at. It runs on the outcome supervisor's
// own cycle, so a merge by someone else during a following stage ends that
// session and moves the pipeline on instead of leaving the agent running.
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
			head := s.readDeliveryHead(ctx, o, piece, true)
			if head.pull != nil && head.pull.Number > 0 {
				s.rememberPull(o, piece, head.pull)
			}
			pull := mergedHead(head)
			if pull == nil {
				continue
			}
			s.completeMerged(ctx, o, piece, pull)
		}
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

// completeMerged records the merge on the pipeline and ends its following
// session. Only the one write that still sees the same following session
// moves it, so a repeated or concurrent reconciliation does nothing twice.
func (s *Service) completeMerged(ctx context.Context, o store.GafferOutcome, item store.GafferOutcomeSession, pull *terminalproto.InspectPull) {
	uid, id, key := o.OwnerID, o.ID, item.Key
	session, conversation := item.SessionID, item.ConversationID
	now := time.Now().UnixMilli()
	why := "The pull request was merged on GitHub: " + pull.URL
	if pull.URL == "" {
		why = "The pull request was merged on GitHub."
	}
	wrote := false
	after, err := s.outcomeStep(uid, id, func(o *store.GafferOutcome) bool {
		wrote = false
		if o.State == "stopped" || o.ArchivedAt > 0 {
			return false
		}
		for i := range o.Sessions {
			row := &o.Sessions[i]
			if row.Key != key || row.State != "following" || row.SessionID != session {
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
				row.State, row.Note, row.UpdatedAt = "delivery_review", deliveryMergedUnreviewedNote, now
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
