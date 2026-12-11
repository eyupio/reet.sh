package gaffer

import (
	"errors"
	"sort"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const workerUsageLimitNote = "The working model reached its usage or credit limit. To continue in this session, switch models or restore the provider’s allowance, then send a message. Gaffer will pick up when the agent runs again."

// Overview contains retained evidence, never a newly generated report or live
// worker/GitHub observation. Delivery acknowledges handoff, not task completion.
type GoalOverview struct {
	Goal               store.GafferGoal `json:"goal"`
	Session            *GoalSession     `json:"session,omitempty"`
	Available          bool             `json:"available"`
	Attention          bool             `json:"attention"`
	Reason             string           `json:"reason,omitempty"`
	WorkerUsageLimited bool             `json:"workerUsageLimited,omitempty"`
	// WorkerUsageLimitedAt is when the worker's own status reported the limit, in milliseconds.
	WorkerUsageLimitedAt int64                `json:"workerUsageLimitedAt,omitempty"`
	Delivery             *store.WorkerMessage `json:"delivery,omitempty"`
}

type GoalSession struct {
	ID      string `json:"id"`
	AgentID string `json:"agentId"`
	Title   string `json:"title"`
	State   string `json:"state"`
}

type GoalOverviewView struct {
	Goals  []GoalOverview `json:"goals"`
	ReadAt int64          `json:"readAt"`
}

func (s *Service) Goals(uid int64) (GoalOverviewView, error) {
	v := GoalOverviewView{Goals: []GoalOverview{}}
	if _, err := s.chatPrincipal(uid); err != nil {
		return v, err
	}
	goals, err := s.store.GafferGoalsFor(uid)
	if err != nil {
		return v, err
	}
	for _, g := range goals {
		row := GoalOverview{Goal: g, Attention: g.State == "needs_user" || g.State == "limit"}
		session, err := s.store.TerminalSessionFor(uid, g.SessionID)
		if err != nil && !errors.Is(err, store.ErrRemoteNotFound) && !errors.Is(err, store.ErrNotFound) {
			return v, err
		}
		if err == nil && session.Structured {
			archived, err := s.store.TerminalArchivedFor(uid, g.SessionID)
			if err != nil {
				return v, err
			}
			row.Session = &GoalSession{ID: session.ID, AgentID: session.AgentID, Title: session.Title, State: string(session.State)}
			row.Available = !archived
		}
		if !row.Available {
			row.Reason = "This session is archived or unavailable. Its retained goal can be reviewed here; use Remove to delete the saved chat and this goal."
			row.Attention = row.Attention || g.State == "active"
		} else {
			if g.State == "active" {
				if session.State != terminalproto.Running {
					row.Reason = "The working session has ended or is unavailable. Review its outcome before choosing further work."
				} else if g.ExpiresAt <= time.Now().UnixMilli() {
					row.Reason = "The time limit has passed. No further goal instructions are authorised."
				} else if err := s.store.CheckGafferGoal(uid, g.ConversationID, g.ID, g.Revision, ""); err != nil {
					row.Reason = "Goal permissions changed. Review the session and its permissions before resuming."
				}
				row.Attention = row.Attention || row.Reason != ""
			}
			if g.PendingID != "" {
				// Reconcile only the retained queue; this never probes/wakes the worker.
				if s.worker != nil {
					if err := s.worker.ReconcileWorkerQueue(uid, g.SessionID); err != nil {
						return v, err
					}
				}
				m, err := s.store.WorkerMessageFor(uid, "gaffer", g.ConversationID, g.SessionID, g.PendingID)
				if err != nil && !errors.Is(err, store.ErrNotFound) {
					return v, err
				}
				if err == nil {
					row.Delivery = &m
					row.Attention = row.Attention || m.State == "uncertain" || m.State == "blocked" || m.State == "removed" && g.State == "active"
				} else {
					row.Attention = true
					row.Reason = "The last instruction's receipt is unavailable. Check the working conversation before continuing."
				}
			}
			if g.State == "needs_user" && !g.WaitingOnWorker && session.State == terminalproto.Running {
				if status, err := s.store.GafferWorkerStatusFor(uid, g.SessionID); err == nil && status.UsageLimited() {
					row.WorkerUsageLimited, row.WorkerUsageLimitedAt, row.Reason = true, status.At, workerUsageLimitNote
				}
			}
		}
		v.Goals = append(v.Goals, row)
	}
	// Scheduler observations update frequently. Sort by actual review evidence,
	// not by polling timestamps, so cards remain steady while being read.
	sort.Slice(v.Goals, func(i, j int) bool {
		a, b := v.Goals[i], v.Goals[j]
		rank := func(r GoalOverview) int {
			if r.Attention {
				return 0
			}
			if r.Goal.State == "active" {
				return 1
			}
			if r.Goal.State == "paused" {
				return 2
			}
			return 3
		}
		if rank(a) != rank(b) {
			return rank(a) < rank(b)
		}
		stamp := func(g store.GafferGoal) int64 {
			if g.LastReviewedAt > 0 {
				return g.LastReviewedAt
			}
			return g.CreatedAt
		}
		if stamp(a.Goal) != stamp(b.Goal) {
			return stamp(a.Goal) > stamp(b.Goal)
		}
		return a.Goal.ConversationID < b.Goal.ConversationID
	})
	v.ReadAt = time.Now().UnixMilli()
	return v, nil
}
