package gaffer

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
)

// A pipeline can wait for another of its outcome to be done before it starts
// (store.GafferOutcomeSession.After). It only ever waits for one planned
// before it, so no two can wait for each other.

// orderAfter records which pipeline each planned one starts after, by key.
// earlier are the pipelines the outcome already has.
func orderAfter(items []OutcomeSession, pieces, earlier []store.GafferOutcomeSession) error {
	known := slices.Clone(earlier)
	for i := range pieces {
		if title := strings.TrimSpace(items[i].After); title != "" {
			at := slices.IndexFunc(known, func(row store.GafferOutcomeSession) bool { return row.Title == title })
			if at < 0 {
				return invalid("after", "“"+pieces[i].Title+"” can only start after a pipeline that comes before it in this outcome. Choose one of those, or let it start at once.")
			}
			pieces[i].After = known[at].Key
		}
		known = append(known, pieces[i])
	}
	return nil
}

// waitsForAnother reports whether the pipeline must not start yet because the
// one it starts after is not done, and records why. proceed is then
// runOutcomeSession's answer. A pipeline that has begun waits for nothing.
func (s *Service) waitsForAnother(ctx context.Context, o store.GafferOutcome, item store.GafferOutcomeSession) (wait, proceed bool) {
	if item.After == "" || item.SessionID != "" || item.UnsureRequest != "" || item.WorkDir != "" || item.Stage > 0 {
		return false, true
	}
	wrote := false
	note, state := "Blocked: the pipeline it starts after is no longer in this outcome. Start it without that one, or stop it.", ""
	for _, row := range o.Sessions {
		if row.Key != item.After {
			continue
		}
		state = row.State
		switch state {
		case "done":
			if item.Place != "after" {
				return false, true
			}
			// In line from here on: read again, so what follows sees it as it now is.
			_, err := s.outcomeStep(o.OwnerID, o.ID, setOutcomeSession(item.Key, "waiting", "Waiting its turn.", &wrote, func(row *store.GafferOutcomeSession) { row.Place = "" }))
			return true, err == nil
		case "failed", "unfollowed", "cancelled":
			note = "Blocked: “" + row.Title + "” stopped before it was done. This starts by itself if you try that one again and it finishes. You can also start this without it, or stop it."
		default:
			note = "Waiting for “" + row.Title + "” to be done. This starts by itself then."
		}
	}
	if item.Place != "after" || item.Note != note {
		if _, err := s.outcomeStep(o.OwnerID, o.ID, setOutcomeSession(item.Key, "waiting", note, &wrote, func(row *store.GafferOutcomeSession) { row.Place = "after" })); err != nil {
			return true, false
		}
	}
	return true, passOver(ctx, item.Key, placeRecheck*outcomeFollowEvery)
}

// QueuePipeline is the person deciding about a pipeline that waits for
// another: it starts without waiting any longer, or is stopped before it began.
func (s *Service) QueuePipeline(uid int64, id, key string, revision int64, choice string) (store.GafferOutcome, error) {
	if _, err := s.chatPrincipal(uid); err != nil {
		return store.GafferOutcome{}, err
	}
	start := choice == "start"
	if start {
		if err := s.outcomesReady(); err != nil {
			return store.GafferOutcome{}, err
		}
	}
	found := false
	o, err := s.store.UpdateGafferOutcomeFor(uid, id, revision, func(o *store.GafferOutcome) bool {
		for i := range o.Sessions {
			row := &o.Sessions[i]
			if row.Key != key || row.State != "waiting" || row.Place != "after" {
				continue
			}
			row.UpdatedAt, found = time.Now().UnixMilli(), true
			if start {
				row.After, row.Place, row.Note = "", "", "Waiting its turn."
			} else {
				row.State, row.Note = "cancelled", "Not started: you stopped it while it waited for another pipeline."
			}
			return true
		}
		return false
	})
	if err != nil {
		return s.outcomeView(o), err
	}
	if !found {
		return s.outcomeView(o), invalid("after", "This pipeline is not waiting for another one any more.")
	}
	s.wakeOutcomes()
	return s.outcomeView(o), nil
}
