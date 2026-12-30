package gaffer

import (
	"encoding/json"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
)

// logged is an activity log written a minute at a time: at, source, action and detail.
type logged struct{ rows []store.Event }

func (l *logged) add(minute int64, source, action string, detail map[string]any) {
	b, _ := json.Marshal(detail)
	l.rows = append(l.rows, store.Event{ID: int64(len(l.rows) + 1), At: minute * 60_000, Source: source, Action: action, Detail: string(b)})
}

func (l *logged) gaffer(minute int64, action string, more ...any) {
	d := map[string]any{"outcome": "o1", "pipeline": "p1"}
	for i := 0; i+1 < len(more); i += 2 {
		d[more[i].(string)] = more[i+1]
	}
	l.add(minute, "gaffer", action, d)
}

func onlyDelivery(t *testing.T, l *logged) DeliveryFigures {
	t.Helper()
	got := deliveriesIn(l.rows)
	if len(got) != 1 {
		t.Fatalf("deliveries: %+v", got)
	}
	return got[0]
}

const minute = int64(60_000)

func TestADeliverysTimeWaitsAndSendBacksComeFromItsEvents(t *testing.T) {
	l := &logged{}
	l.gaffer(10, "gaffer-stage-started", "stage", "code", "index", 0, "session", "s1")
	l.gaffer(20, "gaffer-goal-held", "conversation", "c1")
	l.gaffer(25, "gaffer-goal-needs-you", "conversation", "c1") // the same wait, still open
	l.gaffer(30, "gaffer-goal-released", "conversation", "c1")
	l.gaffer(40, "gaffer-stage-handed-over", "stage", "code", "session", "s1")
	l.gaffer(41, "gaffer-stage-started", "stage", "review", "index", 1, "session", "s2")
	l.gaffer(50, "gaffer-pipeline-waiting-delivery")
	l.add(65, "ui", "gaffer-delivery-sent-back", map[string]any{"outcome": "o1", "pipeline": "p1", "stage": "code"})
	l.gaffer(66, "gaffer-stage-started", "stage", "code", "index", 0, "session", "s3")
	l.gaffer(80, "gaffer-pipeline-waiting-merge")
	l.add(90, "ui", "gaffer-pipeline-merge-approved", map[string]any{"outcome": "o1", "pipeline": "p1", "session": "p1"})
	l.gaffer(91, "gaffer-stage-started", "stage", "merge", "index", 2, "session", "s4")
	l.gaffer(100, "gaffer-pipeline-done", "title", "Add CSV export")
	d := onlyDelivery(t, l)
	if d.TookMs == nil || *d.TookMs != 90*minute || d.WaitedMs != 35*minute || d.Waits != 3 {
		t.Fatalf("time %v, waited %d in %d waits", d.TookMs, d.WaitedMs/minute, d.Waits)
	}
	if d.SentBack != (SentBackBy{You: 1}) || d.Title != "Add CSV export" || d.FinishedAt != 100*minute {
		t.Fatalf("%+v", d)
	}
	// The key in a merge approval's "session" is not a session.
	if len(d.sessions) != 4 {
		t.Fatalf("sessions %v", d.sessions)
	}
}

// Every way a person ends a wait closes it, also those that name only the conversation.
func TestEveryAnswerEndsAWait(t *testing.T) {
	for name, answer := range map[string]func(*logged){
		"released": func(l *logged) { l.gaffer(30, "gaffer-goal-released", "conversation", "c1") },
		"resumed": func(l *logged) {
			l.add(30, "ui", "gaffer-goal-controlled", map[string]any{"conversation": "c1", "action": "resume"})
		},
		"a new budget": func(l *logged) { l.add(30, "ui", "gaffer-goal-access-reviewed", map[string]any{"conversation": "c1"}) },
		"moved on": func(l *logged) {
			l.add(30, "ui", "gaffer-pipeline-moved-on", map[string]any{"outcome": "o1", "pipeline": "p1"})
		},
		"tried again": func(l *logged) {
			l.add(30, "ui", "gaffer-pipeline-retried", map[string]any{"outcome": "o1", "pipeline": "p1"})
		},
		"a backup": func(l *logged) { l.gaffer(30, "gaffer-stage-rebalanced", "automatic", false) },
		"the outcome is stopped": func(l *logged) {
			l.add(30, "ui", "gaffer-outcome-following-stopped", map[string]any{"outcome": "o1"})
		},
		"the outcome is stopped over MCP": func(l *logged) {
			l.add(30, "mcp", "mcp-factory-control", map[string]any{"outcome": "o1", "pipeline": "", "tool": "reet_stop_outcome"})
		},
		"your agent acts": func(l *logged) {
			l.add(30, "mcp", "mcp-factory-control", map[string]any{"outcome": "o1", "pipeline": "p1", "tool": "reet_move_pipeline_on"})
		},
	} {
		l := &logged{}
		l.gaffer(10, "gaffer-stage-started", "stage", "code", "index", 0, "session", "s1")
		l.gaffer(20, "gaffer-goal-needs-you", "conversation", "c1")
		answer(l)
		l.gaffer(100, "gaffer-pipeline-done")
		if d := onlyDelivery(t, l); d.WaitedMs != 10*minute || d.Waits != 1 {
			t.Errorf("%s: waited %d min in %d waits", name, d.WaitedMs/minute, d.Waits)
		}
	}
	// Pausing the follow-up, or telling the agent something, does not answer it.
	l := &logged{}
	l.gaffer(10, "gaffer-stage-started", "stage", "code", "index", 0, "session", "s1")
	l.gaffer(20, "gaffer-goal-needs-you", "conversation", "c1")
	l.add(25, "ui", "gaffer-goal-controlled", map[string]any{"conversation": "c1", "action": "pause"})
	l.add(26, "mcp", "mcp-factory-control", map[string]any{"outcome": "o1", "pipeline": "p1", "tool": "reet_tell_pipeline_agent", "message": "m"})
	l.gaffer(30, "gaffer-goal-released", "conversation", "c1")
	l.gaffer(40, "gaffer-pipeline-done")
	if d := onlyDelivery(t, l); d.WaitedMs != 10*minute {
		t.Errorf("waited %d min", d.WaitedMs/minute)
	}
}

// "Moved on" is logged once the move is made, and can come after what it led to.
func TestAMoveLoggedLateDoesNotEndTheWaitItLedTo(t *testing.T) {
	for _, waiting := range []string{"gaffer-pipeline-waiting-delivery", "gaffer-pipeline-waiting-merge"} {
		for name, late := range map[string]func(*logged){
			"moved on": func(l *logged) {
				l.add(21, "ui", "gaffer-pipeline-moved-on", map[string]any{"outcome": "o1", "pipeline": "p1"})
			},
			"moved on over MCP": func(l *logged) {
				l.add(21, "mcp", "mcp-factory-control", map[string]any{"outcome": "o1", "pipeline": "p1", "tool": "reet_move_pipeline_on"})
			},
			"handed over":    func(l *logged) { l.gaffer(21, "gaffer-stage-handed-over", "stage", "verify", "by", "person") },
			"Gaffer decided": func(l *logged) { l.gaffer(21, "gaffer-decision", "choice", "move", "failed", false) },
			"released":       func(l *logged) { l.gaffer(21, "gaffer-goal-released", "conversation", "c1") },
		} {
			l := &logged{}
			l.gaffer(10, "gaffer-stage-started", "stage", "verify", "index", 0, "session", "s1", "conversation", "c1")
			l.gaffer(20, waiting)
			late(l)
			l.add(50, "ui", map[string]string{"gaffer-pipeline-waiting-delivery": "gaffer-delivery-accepted", "gaffer-pipeline-waiting-merge": "gaffer-pipeline-merge-approved"}[waiting], map[string]any{"outcome": "o1", "pipeline": "p1"})
			l.gaffer(60, "gaffer-pipeline-done")
			if d := onlyDelivery(t, l); d.WaitedMs != 30*minute || d.Waits != 1 {
				t.Errorf("%s, %s: waited %d min in %d waits", waiting, name, d.WaitedMs/minute, d.Waits)
			}
		}
	}
}

// The wait before is still told from the one in hand, and is the person's only when they ended it.
func TestTheWaitBeforeALateMoveIsCountedOnItsOwn(t *testing.T) {
	for name, c := range map[string]struct {
		before        string
		late          func(*logged)
		waited, waits int64
	}{
		"the person moved it on": {"gaffer-goal-needs-you", func(l *logged) { l.gaffer(21, "gaffer-stage-handed-over", "by", "person") }, 40, 2},
		"Gaffer moved it on": {"gaffer-goal-needs-you", func(l *logged) {
			l.gaffer(21, "gaffer-stage-handed-over", "by", "auto")
			l.gaffer(21, "gaffer-decision", "choice", "move", "failed", false)
		}, 30, 1},
		"tried again": {"gaffer-pipeline-stopped", func(l *logged) {
			l.add(21, "ui", "gaffer-pipeline-retried", map[string]any{"outcome": "o1", "pipeline": "p1"})
		}, 40, 2},
		"tried again over MCP": {"gaffer-pipeline-stopped", func(l *logged) {
			l.add(21, "mcp", "mcp-factory-control", map[string]any{"outcome": "o1", "pipeline": "p1", "tool": "reet_retry_pipeline"})
		}, 40, 2},
		"nothing says": {"gaffer-goal-needs-you", func(*logged) {}, 40, 2},
	} {
		l := &logged{}
		l.gaffer(5, "gaffer-stage-started", "stage", "verify", "index", 0, "session", "s1")
		l.gaffer(10, c.before)
		l.gaffer(20, "gaffer-pipeline-waiting-merge")
		c.late(l)
		l.gaffer(50, "gaffer-pipeline-merge-approved")
		l.gaffer(60, "gaffer-pipeline-done")
		if d := onlyDelivery(t, l); d.WaitedMs != c.waited*minute || int64(d.Waits) != c.waits {
			t.Errorf("%s: waited %d min in %d waits", name, d.WaitedMs/minute, d.Waits)
		}
	}
}

// A merge allowed for the whole run is not logged as an answer: the stop after it, once tried again, ends the wait.
func TestAStopLeavesTheDecisionItCameFrom(t *testing.T) {
	l := &logged{}
	l.gaffer(5, "gaffer-stage-started", "stage", "code", "index", 0, "session", "s1")
	l.gaffer(10, "gaffer-pipeline-waiting-merge")
	l.gaffer(20, "gaffer-pipeline-stopped")
	l.add(30, "ui", "gaffer-pipeline-retried", map[string]any{"outcome": "o1", "pipeline": "p1"})
	l.gaffer(330, "gaffer-stage-started", "stage", "merge", "index", 1, "session", "s2")
	l.gaffer(340, "gaffer-pipeline-done")
	if d := onlyDelivery(t, l); d.WaitedMs != 20*minute || d.Waits != 1 {
		t.Errorf("waited %d min in %d waits", d.WaitedMs/minute, d.Waits)
	}
}

// What is left of a hold that Gaffer has just answered is not a wait of the person's.
func TestAHoldGafferAnsweredIsNotCountedBeforeADecision(t *testing.T) {
	l := &logged{}
	l.gaffer(5, "gaffer-stage-started", "stage", "code", "index", 0, "session", "s1")
	l.gaffer(10, "gaffer-goal-held", "conversation", "c1")
	l.gaffer(11, "gaffer-decision", "choice", "answer", "failed", false)
	l.gaffer(11, "gaffer-pipeline-waiting-delivery")
	l.rows[len(l.rows)-1].At += 10_000
	l.gaffer(41, "gaffer-delivery-accepted")
	l.gaffer(50, "gaffer-pipeline-done")
	if d := onlyDelivery(t, l); d.WaitedMs != 30*minute-10_000 || d.Waits != 1 {
		t.Errorf("waited %d ms in %d waits", d.WaitedMs, d.Waits)
	}
}

// So can the acceptance of a delivery, after the wait for its merge.
func TestAnAcceptanceLoggedLateDoesNotEndTheWaitForTheMerge(t *testing.T) {
	for name, late := range map[string]func(*logged){
		"page": func(l *logged) { l.gaffer(21, "gaffer-delivery-accepted") },
		"MCP": func(l *logged) {
			l.add(21, "mcp", "mcp-factory-control", map[string]any{"outcome": "o1", "pipeline": "p1", "tool": "reet_decide_delivery", "decision": "accept"})
		},
	} {
		l := &logged{}
		l.gaffer(5, "gaffer-stage-started", "stage", "verify", "index", 0, "session", "s1")
		l.gaffer(10, "gaffer-pipeline-waiting-delivery")
		l.gaffer(20, "gaffer-pipeline-waiting-merge")
		late(l)
		l.gaffer(50, "gaffer-pipeline-merge-approved")
		l.gaffer(60, "gaffer-pipeline-done")
		if d := onlyDelivery(t, l); d.WaitedMs != 40*minute || d.Waits != 2 {
			t.Errorf("%s: waited %d min in %d waits", name, d.WaitedMs/minute, d.Waits)
		}
	}
}

func TestWhatGafferDecidedIsNotAWaitForThePerson(t *testing.T) {
	l := &logged{}
	l.gaffer(10, "gaffer-stage-started", "stage", "code", "index", 0, "session", "s1")
	l.gaffer(20, "gaffer-goal-needs-you", "conversation", "c1")
	l.gaffer(21, "gaffer-stage-handed-over", "stage", "code", "by", "auto")
	l.gaffer(22, "gaffer-decision", "choice", "move", "failed", false)
	l.gaffer(23, "gaffer-goal-needs-you", "conversation", "c1")
	l.gaffer(24, "gaffer-stage-rebalanced", "automatic", true)
	l.gaffer(25, "gaffer-goal-needs-you", "conversation", "c1")
	l.gaffer(26, "gaffer-stage-rebalanced") // older, by the controller itself
	l.gaffer(30, "gaffer-goal-needs-you", "conversation", "c1")
	l.gaffer(31, "gaffer-decision", "failed", true) // left to the person
	l.gaffer(40, "gaffer-goal-released", "conversation", "c1")
	l.gaffer(50, "gaffer-pipeline-waiting-delivery")
	l.gaffer(51, "gaffer-delivery-sent-back", "by", "gaffer", "stage", "code")
	l.gaffer(52, "gaffer-stage-started", "stage", "code", "index", 0, "session", "s2")
	l.gaffer(60, "gaffer-delivery-sent-back", "by", "gate", "stage", "code")
	l.gaffer(61, "gaffer-stage-started", "stage", "code", "index", 0, "session", "s3")
	l.gaffer(70, "gaffer-pipeline-done")
	d := onlyDelivery(t, l)
	if d.WaitedMs != 10*minute || d.Waits != 1 || d.SentBack != (SentBackBy{Gaffer: 1, Gate: 1}) {
		t.Fatalf("waited %d min in %d, %+v", d.WaitedMs/minute, d.Waits, d.SentBack)
	}
}

func TestADeliverySentBackAfterItWasDoneDoesNotCountTheTimeBetween(t *testing.T) {
	l := &logged{}
	l.gaffer(10, "gaffer-stage-started", "stage", "code", "index", 0, "session", "s1")
	l.gaffer(30, "gaffer-pipeline-done")
	l.add(500, "ui", "gaffer-pipeline-sent-back", map[string]any{"outcome": "o1", "pipeline": "p1", "stage": "code"})
	if got := deliveriesIn(l.rows); len(got) != 0 {
		t.Fatalf("at work again, so not finished: %+v", got)
	}
	l.gaffer(501, "gaffer-stage-started", "stage", "code", "index", 0, "session", "s2")
	l.gaffer(510, "gaffer-pipeline-done")
	if d := onlyDelivery(t, l); *d.TookMs != 30*minute || d.SentBack.You != 1 || d.FinishedAt != 510*minute {
		t.Fatalf("took %d min, %+v", *d.TookMs/minute, d)
	}
}

func TestADeliveryWhoseStartIsNotInTheLogHasNoTime(t *testing.T) {
	for name, first := range map[string]func(*logged){
		"a later stage first": func(l *logged) { l.gaffer(10, "gaffer-stage-started", "stage", "review", "index", 1, "session", "s2") },
		"a hand-over before a start": func(l *logged) {
			l.gaffer(9, "gaffer-stage-handed-over", "stage", "code")
			l.gaffer(10, "gaffer-stage-started", "stage", "review", "session", "s2")
		},
		"a send-back before a start": func(l *logged) {
			l.gaffer(9, "gaffer-pipeline-sent-back", "stage", "code")
			l.gaffer(10, "gaffer-stage-started", "stage", "code", "index", 0, "session", "s2")
		},
		"a session nobody followed first": func(l *logged) {
			l.gaffer(9, "gaffer-pipeline-stopped", "session", "s1")
			l.gaffer(10, "gaffer-stage-started", "stage", "code", "index", 0, "session", "s2")
		},
		"no start": func(l *logged) { l.gaffer(10, "gaffer-pipeline-waiting-merge") },
	} {
		l := &logged{}
		first(l)
		l.gaffer(20, "gaffer-pipeline-done")
		if d := onlyDelivery(t, l); d.TookMs != nil {
			t.Errorf("%s: %d", name, *d.TookMs)
		}
	}
	// What is logged after it was done says nothing about its start.
	late := &logged{}
	late.gaffer(10, "gaffer-stage-started", "stage", "code", "index", 0, "session", "s1")
	late.gaffer(20, "gaffer-pipeline-done")
	late.gaffer(21, "gaffer-goal-needs-you", "conversation", "c1")
	if d := onlyDelivery(t, late); d.TookMs == nil || *d.TookMs != 10*minute || d.WaitedMs != 0 {
		t.Errorf("%+v", d)
	}
	// A first start that failed is not a missing one.
	l := &logged{}
	l.gaffer(5, "gaffer-pipeline-stopped")
	l.gaffer(10, "gaffer-stage-started", "stage", "code", "session", "s1")
	l.gaffer(20, "gaffer-pipeline-done")
	if d := onlyDelivery(t, l); d.TookMs == nil || *d.TookMs != 10*minute || d.WaitedMs != 0 {
		t.Errorf("%+v", d)
	}
}

// An agent's decision was logged without saying which it was before it was recorded; what started next tells.
func TestWhatAnAgentDecidedOnADeliveryIsCounted(t *testing.T) {
	for name, c := range map[string]struct {
		decision, next string
		want           int
	}{"says sent back": {"send_back", "code", 1}, "says accepted": {"accept", "merge", 0}, "older, sent back": {"", "code", 1}, "older, accepted": {"", "merge", 0}} {
		l := &logged{}
		l.gaffer(10, "gaffer-stage-started", "stage", "code", "index", 0, "session", "s1")
		l.gaffer(20, "gaffer-pipeline-waiting-delivery")
		detail := map[string]any{"outcome": "o1", "pipeline": "p1", "tool": "reet_decide_delivery"}
		if c.decision != "" {
			detail["decision"] = c.decision
		}
		l.add(30, "mcp", "mcp-factory-control", detail)
		l.gaffer(31, "gaffer-stage-started", "stage", c.next, "session", "s2")
		l.gaffer(40, "gaffer-pipeline-done")
		if d := onlyDelivery(t, l); d.SentBack != (SentBackBy{Agent: c.want}) || d.WaitedMs != 10*minute {
			t.Errorf("%s: %+v, waited %d", name, d.SentBack, d.WaitedMs/minute)
		}
	}
	l := &logged{}
	l.gaffer(10, "gaffer-stage-started", "stage", "code", "index", 0, "session", "s1")
	l.add(30, "mcp", "mcp-factory-control", map[string]any{"outcome": "o1", "pipeline": "p1", "tool": "reet_send_pipeline_back"})
	l.gaffer(31, "gaffer-stage-started", "stage", "code", "index", 0, "session", "s2")
	l.gaffer(40, "gaffer-pipeline-done")
	if d := onlyDelivery(t, l); d.SentBack.Agent != 1 {
		t.Errorf("%+v", d.SentBack)
	}
}

// One hold can cover several requests, and is logged once: it ends when the goal is released.
func TestAHeldGoalWaitsUntilItIsReleased(t *testing.T) {
	for name, c := range map[string]struct {
		answer   func(*logged)
		released int64
		waited   int64
		waits    int
	}{
		"one of two answered over MCP": {func(l *logged) {
			l.add(21, "mcp", "mcp-factory-control", map[string]any{"outcome": "o1", "pipeline": "p1", "tool": "reet_answer_pipeline_agent"})
		}, 50, 30, 1},
		"Gaffer answers, then an approval waits": {func(l *logged) { l.gaffer(25, "gaffer-decision", "choice", "answer", "failed", false) }, 50, 25, 1},
		"Gaffer answers the only one":            {func(l *logged) { l.gaffer(25, "gaffer-decision", "choice", "answer", "failed", false) }, 25, 0, 0},
	} {
		l := &logged{}
		l.gaffer(10, "gaffer-stage-started", "stage", "code", "index", 0, "session", "s1")
		l.gaffer(20, "gaffer-goal-held", "conversation", "c1")
		c.answer(l)
		l.gaffer(c.released, "gaffer-goal-released", "conversation", "c1")
		l.gaffer(60, "gaffer-pipeline-done")
		if d := onlyDelivery(t, l); d.WaitedMs != c.waited*minute || d.Waits != c.waits {
			t.Errorf("%s: waited %d min in %d waits", name, d.WaitedMs/minute, d.Waits)
		}
	}
}

// A session that started and was never followed was paid for all the same.
func TestASessionNobodyFollowedIsCounted(t *testing.T) {
	l := &logged{}
	l.gaffer(10, "gaffer-stage-started", "stage", "code", "index", 0, "session", "s1")
	l.gaffer(20, "gaffer-pipeline-stopped", "session", "s2")
	l.gaffer(25, "gaffer-session-ended", "session", "s3")
	l.add(30, "ui", "gaffer-pipeline-retried", map[string]any{"outcome": "o1", "pipeline": "p1"})
	l.gaffer(31, "gaffer-stage-started", "stage", "review", "index", 1, "session", "s4")
	l.gaffer(40, "gaffer-pipeline-done")
	if d := onlyDelivery(t, l); len(d.sessions) != 4 {
		t.Fatalf("sessions %v", d.sessions)
	}
}
