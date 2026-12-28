package gaffer

import (
	"cmp"
	"encoding/json"
	"slices"

	"github.com/eyupio/reet.sh/internal/store"
)

// DeliveryFigures is what one delivery took: a pipeline whose stages are all
// done, worked out from the activity log each time it is read. What the log or
// an agent did not say is left out, never given as zero.
type DeliveryFigures struct {
	Outcome    string `json:"outcome"`
	Pipeline   string `json:"pipeline"`
	Title      string `json:"title,omitempty"`
	FinishedAt int64  `json:"finishedAt"`
	// TookMs is from the first stage starting to the pipeline being done. Time
	// it stood done before it was sent back again is not in it. Nil when the
	// log does not hold its start.
	TookMs *int64 `json:"tookMs,omitempty"`
	// WaitedMs is how much of that it stood waiting for the person, in Waits
	// separate waits. A stop that Gaffer decided is not one.
	WaitedMs int64      `json:"waitedMs"`
	Waits    int        `json:"waits"`
	SentBack SentBackBy `json:"sentBack"`
	// Usage is what the agents of its sessions reported.
	Usage store.SessionsUsage `json:"usage"`

	sessions []string
}

// SentBackBy counts the times a delivery was sent back, by who did it: the
// person, an agent of theirs over MCP, Gaffer's verify stage or the merge gate.
type SentBackBy struct {
	You    int `json:"you"`
	Agent  int `json:"agent"`
	Gaffer int `json:"gaffer"`
	Gate   int `json:"gate"`
}

// deliveryRun is a pipeline as its events are read, oldest first.
type deliveryRun struct {
	DeliveryFigures
	began   int64 // the start of the span in hand; zero while the pipeline is done or not started
	took    int64 // the spans before it
	partial bool  // something happened before the first start the log holds
	waiting int64 // since when the wait in hand
	held    bool  // that wait is an agent's question or approval, which ends only when its goal is released
	// answer notes that Gaffer has answered a held question. The hold ends at
	// the next look; one that lasts longer is another request, for the person.
	answer bool
	// deciding is what the wait asks a decision on, a delivery or a merge.
	// Nothing hands over, moves on or answers an agent from there, so what says
	// so belongs to the step before: it is logged once the step is made, and
	// the controller can log where the step led first.
	deciding string
	// before is how long the wait before that one stood, until its late line
	// says whose it was.
	before  int64
	stopped bool  // a stage stopped, so a missing start may be one that never came about
	halted  bool  // the person stopped its outcome; a launch in flight then may still answer, and say that it is not followed
	stoodAt int64 // when it last stopped or failed; zero once it moves again
	done    bool
	// decided is an agent's decision on a delivery that the log does not
	// name: a delivery stops for one only before its merge or at its end, so
	// any other stage starting next means that it was sent back.
	decided bool
}

func (r *deliveryRun) wait(at int64) {
	if r.waiting == 0 && r.began != 0 {
		r.waiting = at
	}
	r.answer = false
}

// noStart notes that the log begins part-way through the pipeline: it is at work with no start before it.
func (r *deliveryRun) noStart() { r.partial = r.partial || r.began == 0 && !r.done }

// decide starts the wait for a decision on a delivery or a merge.
func (r *deliveryRun) decide(at int64, what string) {
	r.noStart()
	if r.waiting != 0 && (r.deciding == "" || r.deciding == "delivery" && what == "merge") {
		r.settle(true)
		if !r.justAnswered(at) {
			r.before = at - r.waiting
		}
		r.waiting, r.held = 0, false
	}
	r.wait(at)
	r.deciding = what
}

// justAnswered is whether the wait in hand is only the hold that Gaffer's own answer is about to end.
func (r *deliveryRun) justAnswered(at int64) bool {
	return r.answer && at-r.waiting <= 2*heldGoalRecheck.Milliseconds()
}

// settle counts the wait before the one in hand, unless Gaffer ended it.
func (r *deliveryRun) settle(theirs bool) {
	if r.before != 0 && theirs {
		r.WaitedMs += r.before
		r.Waits++
	}
	r.before = 0
}

// moved ends the wait of a step the pipeline has left. When the wait for the decision that followed is in hand, it is
// the one before it.
func (r *deliveryRun) moved(at int64, theirs bool) {
	if r.deciding != "" {
		r.settle(theirs)
		return
	}
	r.answered(at, theirs)
}

// answered ends the wait in hand. theirs is false when Gaffer, not the person, ended it.
func (r *deliveryRun) answered(at int64, theirs bool) {
	r.settle(true)
	if r.waiting != 0 && theirs && !r.justAnswered(at) {
		r.WaitedMs += at - r.waiting
		r.Waits++
	}
	r.waiting, r.held, r.answer, r.deciding = 0, false, false, ""
}

func (r *deliveryRun) sentBack(at int64, count *int, theirs bool) {
	if !r.stopped {
		r.noStart()
	}
	r.answered(at, theirs)
	*count++
	r.decided = false
	if r.done {
		r.done, r.began = false, at
	}
}

// mcpAnswers are the MCP tools that settle what a pipeline waits for. An answer
// to its agent is not one: more may be waiting, and the goal's release says when
// none is.
var mcpAnswers = map[string]bool{"reet_move_pipeline_on": true, "reet_retry_pipeline": true}

// deliveriesIn is the figures of each pipeline that is done at the end of the events.
func deliveriesIn(events []store.Event) []DeliveryFigures {
	out := []DeliveryFigures{}
	for _, run := range runsIn(events) {
		if run.done {
			out = append(out, run.DeliveryFigures)
		}
	}
	return out
}

// runsIn reads an account's Factory events, oldest first, and returns every
// pipeline they name as it stands at the end of them.
func runsIn(events []store.Event) []*deliveryRun {
	runs := map[string]*deliveryRun{}
	var order []*deliveryRun
	talks := map[string]*deliveryRun{} // by conversation, for the answers that name nothing else
	for _, ev := range events {
		var d struct {
			Outcome, Pipeline, Conversation, Session, Stage, Title, By, Action, Tool, Decision, Choice string

			Index     *int
			Failed    bool
			Automatic *bool
		}
		if json.Unmarshal([]byte(ev.Detail), &d) != nil {
			continue
		}
		if ev.Action == "gaffer-outcome-following-stopped" || d.Tool == "reet_stop_outcome" {
			// Stopped by the person: nothing is asked of them any more, and what was at work stands still.
			for _, run := range order {
				if run.Outcome == d.Outcome {
					run.answered(ev.At, true)
					run.halted = true
					if !run.done && run.stoodAt == 0 && (run.began != 0 || run.partial) {
						run.stoodAt = ev.At
					}
				}
			}
			continue
		}
		run := talks[d.Conversation]
		if d.Outcome != "" && d.Pipeline != "" {
			key := d.Outcome + " " + d.Pipeline
			if run = runs[key]; run == nil {
				run = &deliveryRun{DeliveryFigures: DeliveryFigures{Outcome: d.Outcome, Pipeline: d.Pipeline}}
				runs[key], order = run, append(order, run)
			}
			if d.Conversation != "" {
				talks[d.Conversation] = run
			}
		}
		if run == nil {
			continue
		}
		if d.Title != "" {
			run.Title = d.Title
		}
		switch ev.Action {
		// What is logged once a pipeline moves. Trying it again is not that: it may be logged after the next failure.
		case "gaffer-stage-started", "gaffer-pipeline-waiting-delivery", "gaffer-pipeline-waiting-merge", "gaffer-pipeline-done":
			run.stoodAt, run.halted = 0, false
		}
		switch ev.Action {
		case "gaffer-stage-started":
			run.answered(ev.At, true)
			if run.decided && d.Stage != "merge" {
				run.SentBack.Agent++
			}
			run.decided = false
			if run.began == 0 {
				run.began = ev.At
				run.partial = run.partial || run.took == 0 && d.Index != nil && *d.Index > 0
			}
			run.done = false
			run.uses(d.Session)
		case "gaffer-stage-handed-over":
			run.noStart()
			run.moved(ev.At, d.By != "auto")
			run.uses(d.Session)
		case "gaffer-goal-held":
			run.noStart()
			run.held = run.held || run.waiting == 0
			run.wait(ev.At)
		case "gaffer-goal-needs-you", "gaffer-goal-limit":
			run.noStart()
			run.wait(ev.At)
		case "gaffer-pipeline-waiting-delivery":
			run.decide(ev.At, "delivery")
		case "gaffer-pipeline-waiting-merge":
			run.decide(ev.At, "merge")
		case "gaffer-pipeline-stopped":
			// It has left any decision, which not every way of settling one logs.
			run.settle(true)
			run.deciding = ""
			run.stopped, run.stoodAt = true, ev.At
			if d.Session != "" {
				run.noStart() // it started, and only was not followed: since when is not logged
			}
			if !run.halted || d.Session == "" {
				run.wait(ev.At)
			}
			run.uses(d.Session)
		case "gaffer-session-ended":
			run.uses(d.Session)
		case "gaffer-stage-rebalanced":
			run.moved(ev.At, d.Automatic != nil && !*d.Automatic)
		case "gaffer-pipeline-retried":
			run.halted = false
			run.moved(ev.At, true)
		case "gaffer-goal-released", "gaffer-goal-started", "gaffer-goal-access-reviewed", "gaffer-goal-controller",
			"gaffer-pipeline-moved-on":
			run.moved(ev.At, true)
		case "gaffer-pipeline-merge-approved":
			run.answered(ev.At, true)
		case "gaffer-goal-controlled":
			if d.Action == "resume" {
				run.answered(ev.At, true)
			}
		case "gaffer-decision":
			if d.Failed {
				break
			}
			if run.deciding != "" {
				run.settle(false)
				break
			}
			again := run.held && d.Choice == "answer"
			run.answered(ev.At, false)
			if again {
				run.waiting, run.held, run.answer = ev.At, true, true
			}
		case "gaffer-delivery-accepted":
			if run.deciding == "merge" {
				run.settle(d.By != "gaffer")
			} else {
				run.answered(ev.At, d.By != "gaffer")
			}
		case "gaffer-delivery-sent-back":
			switch d.By {
			case "gate":
				run.sentBack(ev.At, &run.SentBack.Gate, true)
			case "gaffer":
				run.sentBack(ev.At, &run.SentBack.Gaffer, false)
			default:
				run.sentBack(ev.At, &run.SentBack.You, true)
			}
		case "gaffer-pipeline-sent-back":
			run.sentBack(ev.At, &run.SentBack.You, true)
		case "mcp-factory-control":
			switch {
			case d.Tool == "reet_send_pipeline_back" || d.Tool == "reet_decide_delivery" && d.Decision == "send_back":
				run.sentBack(ev.At, &run.SentBack.Agent, true)
			case d.Tool == "reet_decide_delivery":
				if run.deciding == "merge" {
					run.settle(true)
				} else {
					run.answered(ev.At, true)
				}
				run.decided = d.Decision == ""
			case d.Tool == "reet_approve_pipeline_merge":
				run.answered(ev.At, true)
			case mcpAnswers[d.Tool]:
				run.moved(ev.At, true)
			}
		case "gaffer-pipeline-done":
			run.answered(ev.At, true)
			if run.began != 0 {
				run.took += ev.At - run.began
			}
			run.noStart()
			run.began, run.done, run.decided, run.FinishedAt = 0, true, false, ev.At
		}
	}
	for _, run := range order {
		if !run.partial {
			run.TookMs = &run.took
		}
	}
	return order
}

func (r *deliveryRun) uses(session string) {
	for _, have := range r.sessions {
		if have == session {
			return
		}
	}
	if session != "" {
		r.sessions = append(r.sessions, session)
	}
}

// deliveryEvents are the actions deliveriesIn reads.
var deliveryEvents = []string{
	"gaffer-outcome-following-stopped", "gaffer-session-ended", "gaffer-stage-started", "gaffer-stage-handed-over", "gaffer-stage-rebalanced", "gaffer-decision",
	"gaffer-goal-needs-you", "gaffer-goal-limit", "gaffer-goal-held", "gaffer-goal-released", "gaffer-goal-started", "gaffer-goal-access-reviewed", "gaffer-goal-controlled", "gaffer-goal-controller",
	"gaffer-pipeline-waiting-delivery", "gaffer-pipeline-waiting-merge", "gaffer-pipeline-merge-approved", "gaffer-pipeline-moved-on", "gaffer-pipeline-retried", "gaffer-pipeline-sent-back", "gaffer-pipeline-stopped", "gaffer-pipeline-done",
	"gaffer-delivery-accepted", "gaffer-delivery-sent-back", "mcp-factory-control",
}

// OutcomeDeliveries is the figures of an outcome's finished pipelines.
func (s *Service) OutcomeDeliveries(uid int64, id string) ([]DeliveryFigures, error) {
	o, err := s.store.GafferOutcomeFor(uid, id)
	if err != nil {
		return nil, err
	}
	events, err := s.store.ActionEventsFor(uid, o.CreatedAt-60_000, deliveryEvents)
	if err != nil {
		return nil, err
	}
	out := []DeliveryFigures{}
	for _, d := range deliveriesIn(events) {
		if d.Outcome != id {
			continue
		}
		if d.Usage, err = s.store.SessionsUsageFor(uid, d.sessions); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// FinishedDelivery is one row of the Usage page's Factory section.
type FinishedDelivery struct {
	DeliveryFigures
	// Kept is whether reet still has the pipeline, so that it can be opened.
	Kept bool `json:"kept"`
}

// PeriodDeliveries is what the account's Factory finished in a period.
type PeriodDeliveries struct {
	// Since is the oldest thing the account's activity log holds; zero when it holds nothing.
	Since int64 `json:"since"`
	// Stopped is the pipelines that stopped or failed in the period and have not moved since. They are in no other figure.
	Stopped    int                `json:"stopped"`
	Deliveries []FinishedDelivery `json:"deliveries"`
}

// DeliveriesIn is the pipelines that finished in [from, to), newest first.
func (s *Service) DeliveriesIn(uid, from, to int64) (PeriodDeliveries, error) {
	out := PeriodDeliveries{Deliveries: []FinishedDelivery{}}
	var err error
	if out.Since, err = s.store.EventsSinceFor(uid); err != nil {
		return out, err
	}
	// The whole log is read: a delivery can have started long before the period, and one sent back after it belongs to a later one.
	events, err := s.store.ActionEventsFor(uid, 0, deliveryEvents)
	if err != nil {
		return out, err
	}
	outcomes, err := s.store.GafferOutcomesFor(uid)
	if err != nil {
		return out, err
	}
	kept := map[string]string{}
	for _, o := range outcomes {
		for _, piece := range o.Sessions {
			kept[o.ID+" "+piece.Key] = piece.Title
		}
	}
	for _, run := range runsIn(events) {
		if !run.done {
			if from <= run.stoodAt && run.stoodAt < to {
				out.Stopped++
			}
			continue
		}
		if run.FinishedAt < from || run.FinishedAt >= to {
			continue
		}
		d := FinishedDelivery{DeliveryFigures: run.DeliveryFigures}
		title, ok := kept[d.Outcome+" "+d.Pipeline]
		d.Kept, d.Title = ok, cmp.Or(d.Title, title)
		if d.Usage, err = s.store.SessionsUsageFor(uid, d.sessions); err != nil {
			return out, err
		}
		out.Deliveries = append(out.Deliveries, d)
	}
	slices.SortStableFunc(out.Deliveries, func(a, b FinishedDelivery) int { return cmp.Compare(b.FinishedAt, a.FinishedAt) })
	return out, nil
}
