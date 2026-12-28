package gaffer

import (
	"encoding/json"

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
}

// noStart notes that the log begins part-way through the pipeline: it is at work with no start before it.
func (r *deliveryRun) noStart() { r.partial = r.partial || r.began == 0 && !r.done }

// answered ends the wait in hand. theirs is false when Gaffer, not the person, ended it.
func (r *deliveryRun) answered(at int64, theirs bool) {
	if r.waiting != 0 && theirs {
		r.WaitedMs += at - r.waiting
		r.Waits++
	}
	r.waiting = 0
}

func (r *deliveryRun) sentBack(at int64, count *int, theirs bool) {
	r.answered(at, theirs)
	*count++
	r.decided = false
	if r.done {
		r.done, r.began = false, at
	}
}

// mcpAnswers are the MCP tools that settle what a pipeline waits for.
var mcpAnswers = map[string]bool{"reet_answer_pipeline_agent": true, "reet_approve_pipeline_merge": true, "reet_move_pipeline_on": true, "reet_retry_pipeline": true}

// deliveriesIn reads an account's Factory events, oldest first, and returns
// the figures of each pipeline that is done at the end of them.
func deliveriesIn(events []store.Event) []DeliveryFigures {
	runs := map[string]*deliveryRun{}
	var order []*deliveryRun
	talks := map[string]*deliveryRun{} // by conversation, for the answers that name nothing else
	for _, ev := range events {
		var d struct {
			Outcome, Pipeline, Conversation, Session, Stage, Title, By, Action, Tool, Decision string

			Index  *int
			Failed bool
		}
		if json.Unmarshal([]byte(ev.Detail), &d) != nil {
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
			run.answered(ev.At, true)
			run.uses(d.Session)
		case "gaffer-goal-needs-you", "gaffer-goal-limit", "gaffer-goal-held", "gaffer-pipeline-waiting-delivery", "gaffer-pipeline-waiting-merge":
			run.noStart()
			run.wait(ev.At)
		case "gaffer-pipeline-stopped":
			run.wait(ev.At)
		case "gaffer-goal-released", "gaffer-goal-started", "gaffer-goal-access-reviewed", "gaffer-goal-controller", "gaffer-stage-rebalanced",
			"gaffer-pipeline-moved-on", "gaffer-pipeline-retried", "gaffer-pipeline-merge-approved":
			run.answered(ev.At, true)
		case "gaffer-goal-controlled":
			if d.Action == "resume" {
				run.answered(ev.At, true)
			}
		case "gaffer-decision":
			if !d.Failed {
				run.answered(ev.At, false)
			}
		case "gaffer-delivery-accepted":
			run.answered(ev.At, d.By != "gaffer")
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
				run.answered(ev.At, true)
				run.decided = d.Decision == ""
			case mcpAnswers[d.Tool]:
				run.answered(ev.At, true)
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
	out := []DeliveryFigures{}
	for _, run := range order {
		if !run.done {
			continue
		}
		if !run.partial {
			run.TookMs = &run.took
		}
		out = append(out, run.DeliveryFigures)
	}
	return out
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
	"gaffer-stage-started", "gaffer-stage-handed-over", "gaffer-stage-rebalanced", "gaffer-decision",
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
