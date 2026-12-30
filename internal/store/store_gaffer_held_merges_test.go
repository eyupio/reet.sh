package store

import (
	"errors"
	"fmt"
	"testing"
)

// At most three outcomes may be starting. One whose merge only waits for GitHub, or that waits for room, is not, unless another of its pipelines is.
func TestAMergeHeldByGitHubIsNotCountedAsStarting(t *testing.T) {
	row := func(state, place string, held int64) GafferOutcomeSession {
		return GafferOutcomeSession{State: state, Place: place, MergeHeldSince: held}
	}
	held, noRoom := row("starting", "", 5), GafferOutcomeSession{State: "waiting", NoRoom: true}
	for name, c := range map[string]struct {
		rows   []GafferOutcomeSession
		counts bool
	}{
		"held alone":                              {[]GafferOutcomeSession{held}, false},
		"held before its state is written":        {[]GafferOutcomeSession{row("waiting", "", 5)}, false},
		"beside one followed":                     {[]GafferOutcomeSession{held, row("following", "", 0)}, false},
		"beside one in line":                      {[]GafferOutcomeSession{held, row("waiting", "waiting", 0)}, false},
		"beside one waiting for another pipeline": {[]GafferOutcomeSession{held, row("waiting", "after", 0)}, false},
		"waiting for room":                        {[]GafferOutcomeSession{noRoom}, false},
		"waiting for room beside one starting":    {[]GafferOutcomeSession{noRoom, row("starting", "", 0)}, true},
		"sent back while it waited for room":      {[]GafferOutcomeSession{{State: "advancing", NoRoom: true}}, true},
		"beside one starting":                     {[]GafferOutcomeSession{held, row("starting", "", 0)}, true},
		"beside one about to start":               {[]GafferOutcomeSession{held, row("waiting", "", 0)}, true},
		"beside one moving on":                    {[]GafferOutcomeSession{held, row("advancing", "", 0)}, true},
		"sent back, its old wait still written":   {[]GafferOutcomeSession{row("advancing", "", 5)}, true},
	} {
		t.Run(name, func(t *testing.T) {
			s, uid, _, _ := terminalFixture(t)
			add := func(i int) (GafferOutcome, error) {
				rows := make([]GafferOutcomeSession, len(c.rows))
				for i := range rows {
					rows[i] = GafferOutcomeSession{Key: string(rune('a' + i)), Title: "Part"}
				}
				return s.CreateGafferOutcomeFor(uid, GafferOutcome{ID: fmt.Sprintf("%032x", i+1), Objective: "Ship it.", Sessions: rows})
			}
			for i := range MaxGafferOutcomes {
				o, err := add(i)
				if c.counts && i == 3 {
					if !errors.Is(err, ErrGafferOutcomeLimit) {
						t.Fatalf("the fourth: %v", err)
					}
					return
				}
				if err != nil {
					t.Fatalf("outcome %d: %v", i+1, err)
				}
				if _, err = s.UpdateGafferOutcomeFor(uid, o.ID, o.Revision, func(o *GafferOutcome) bool {
					for i, want := range c.rows {
						o.Sessions[i].State, o.Sessions[i].Place, o.Sessions[i].MergeHeldSince, o.Sessions[i].NoRoom = want.State, want.Place, want.MergeHeldSince, want.NoRoom
					}
					return true
				}); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := add(MaxGafferOutcomes); !errors.Is(err, ErrGafferQueueFull) {
				t.Fatalf("past the most that may be open: %v", err)
			}
		})
	}
}
