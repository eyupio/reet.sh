package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/store"
)

const workOrderNotRunning = "No running outcome of yours has that id. Copy a fresh report from the outcome and use its id."

// gafferWorkOrderCheck reads a pasted work order and says what it would do.
// It starts nothing and makes no model request.
func (s *server) gafferWorkOrderCheck(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Text string `json:"text"`
	}
	// A newline is two bytes of JSON; the parser holds the text itself to its limit.
	r.Body = http.MaxBytesReader(w, r.Body, 2*gaffer.MaxWorkOrderBytes+1024)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeErr(w, 413, "The work order is over 64 KB. Shorten the briefs.")
			return
		}
		writeErr(w, 400, "That work order request is invalid.")
		return
	}
	uid := s.uid(r)
	order, problems := gaffer.ParseWorkOrder(in.Text)
	out := map[string]any{"order": nil, "problems": []gaffer.WorkOrderProblem{}, "projectId": "", "pathwayId": "", "notes": []string{}, "steering": []workOrderSteer{}}
	w.Header().Set("Cache-Control", "no-store")
	if len(problems) > 0 {
		out["problems"] = problems
		writeJSON(w, 200, out)
		return
	}
	var notes []string
	if order.Project != "" {
		id, note, err := s.workOrderProject(uid, order.Project)
		if err != nil {
			writeErr(w, 500, "Your projects could not be read.")
			return
		}
		out["projectId"] = id
		if note != "" {
			notes = append(notes, note)
		}
		if id != "" && len(order.Crew) > 0 {
			// Advice only, so a machine whose crew options cannot be read leaves it out.
			if options, _, _, err := s.crewOptions(uid, id); err == nil {
				notes = append(notes, crewNotes(order.Crew, options, gaffer.WorkOrderCrewLine(in.Text))...)
			}
		}
	}
	if order.Pathway != "" {
		p, problem, err := s.workOrderPathway(uid, order.Pathway)
		if err != nil {
			gafferError(w, err)
			return
		}
		out["pathwayId"] = p.ID
		if problem != "" {
			problems = append(problems, gaffer.WorkOrderProblem{Line: 0, Text: problem})
		}
	}
	if order.Continues != "" {
		o, running, err := s.workOrderRunning(uid, order.Continues)
		if err != nil {
			gafferOutcomeError(w, err)
			return
		}
		if !running {
			problems = append(problems, gaffer.WorkOrderProblem{Line: 0, Text: workOrderNotRunning})
		} else {
			steering, steerProblems := workOrderSteering(o, order)
			problems = append(append(problems, steerProblems...), gaffer.WorkOrderAfterProblems(o, order)...)
			out["steering"] = steering
		}
	}
	if len(problems) > 0 {
		out["problems"], out["steering"] = problems, []workOrderSteer{}
		writeJSON(w, 200, out)
		return
	}
	if notes != nil {
		out["notes"] = notes
	}
	out["order"] = order
	writeJSON(w, 200, out)
}

// workOrderSteer is one tell or send-back of a work order as it would apply
// to the outcome now. StageInHand and StageIndex are sent back with it when
// the person confirms, so a pipeline that has moved on since, to the next
// part of a split stage included, is not steered.
type workOrderSteer struct {
	Kind          string `json:"kind"` // tell or sendBack
	PipelineKey   string `json:"pipelineKey"`
	PipelineTitle string `json:"pipelineTitle"`
	Stage         string `json:"stage"` // the stage sent back to; empty for a tell
	StageInHand   string `json:"stageInHand"`
	StageIndex    int    `json:"stageIndex"`
	// HeldMerge says the stage in hand is a merge that has not started. It is sent back with the rest, so a merge that has started since is not ended.
	HeldMerge bool   `json:"heldMerge,omitempty"`
	Text      string `json:"text"`
	Line      int    `json:"line"`
}

// workOrderSteering resolves a work order's tells and send-backs against the
// outcome as it stands: titles and stage names in any letter case, never the
// first of two pipelines with one title. Each problem has its section's line.
func workOrderSteering(o store.GafferOutcome, order gaffer.WorkOrder) ([]workOrderSteer, []gaffer.WorkOrderProblem) {
	steering, problems := []workOrderSteer{}, []gaffer.WorkOrderProblem{}
	type action struct {
		back               bool
		title, stage, text string
		line               int
	}
	var actions []action
	for _, t := range order.Tells {
		actions = append(actions, action{false, t.Pipeline, "", t.Text, t.Line})
	}
	for _, b := range order.SendBacks {
		actions = append(actions, action{true, b.Pipeline, b.Stage, b.Reason, b.Line})
	}
	slices.SortStableFunc(actions, func(a, b action) int { return a.line - b.line })
	titles := []string{}
	for _, piece := range o.Sessions {
		titles = append(titles, piece.Title)
	}
	for _, a := range actions {
		problem := func(text string) { problems = append(problems, gaffer.WorkOrderProblem{Line: a.line, Text: text}) }
		done := "told anything"
		if a.back {
			done = "sent back"
		}
		if o.Yolo {
			problem(gaffer.SteerYoloRefusal)
			continue
		}
		var found []store.GafferOutcomeSession
		for _, piece := range o.Sessions {
			if strings.EqualFold(piece.Title, a.title) {
				found = append(found, piece)
			}
		}
		if len(found) == 0 {
			problem("This outcome has no pipeline called “" + a.title + "”. Its pipelines are: " + strings.Join(titles, ", ") + ".")
			continue
		}
		if len(found) > 1 {
			problem("This outcome has " + strconv.Itoa(len(found)) + " pipelines called “" + a.title + "”, so which one is meant cannot be told. Do this one on the Factory page.")
			continue
		}
		piece := found[0]
		row := workOrderSteer{Kind: "tell", PipelineKey: piece.Key, PipelineTitle: piece.Title, StageInHand: gaffer.StageInHand(piece), StageIndex: piece.Stage, Text: a.text, Line: a.line}
		switch piece.State {
		case "following", "ready_to_merge":
		case "delivery_review":
			if a.back {
				problem("“" + piece.Title + "” is waiting for your delivery review. Send it back from the review, so the decision and its reasons are recorded.")
				continue
			}
		case "done", "failed", "cancelled", "stopped", "unfollowed":
			problem("“" + piece.Title + "” has finished or was stopped, so it cannot be " + done + ". Try it again on the Factory page first.")
			continue
		default:
			if row.HeldMerge = a.back && gaffer.HeldAtMerge(o, piece); row.HeldMerge {
				break
			}
			problem("“" + piece.Title + "” has no stage at work right now, so it cannot be " + done + ". Paste this again once it has started.")
			continue
		}
		if a.back {
			row.Kind = "sendBack"
			at, target, labels := min(piece.Stage, len(piece.Stages)-1), -1, []string{}
			for i, st := range piece.Stages {
				if strings.EqualFold(st.Label(), a.stage) && target < 0 {
					target, row.Stage = i, st.Label()
				}
				if !slices.Contains(labels, st.Label()) {
					labels = append(labels, st.Label())
				}
			}
			switch {
			case target < 0:
				problem("“" + piece.Title + "” has no “" + a.stage + "” stage. Its stages are: " + strings.Join(labels, ", ") + ".")
				continue
			case target > at:
				problem("“" + piece.Title + "” has not reached the " + row.Stage + " stage yet. Send it back to the stage in hand, " + piece.Stages[at].Label() + ", or one before it.")
				continue
			}
		}
		steering = append(steering, row)
	}
	return steering, problems
}

// workOrderProject finds the project a work order names, in any letter case.
// The id is empty, with a note, when none or more than one of the person's
// projects has that name.
func (s *server) workOrderProject(uid int64, name string) (id, note string, err error) {
	rows, err := s.st.ListFolderProjectsFor(uid)
	if err != nil {
		return "", "", err
	}
	var found []string
	for _, p := range rows {
		if strings.EqualFold(p.Name, name) {
			found = append(found, p.ID)
		}
	}
	switch len(found) {
	case 1:
		return found[0], "", nil
	case 0:
		return "", "No project of yours is called “" + name + "”. Choose a project when you approve it.", nil
	}
	return "", "More than one project of yours is called “" + name + "” (the names differ only in letter case). Choose a project when you approve it.", nil
}

// workOrderPathway finds the switched-on pathway a work order names, by id or
// by name in any case. With none, the problem says which are on.
func (s *server) workOrderPathway(uid int64, name string) (found store.GafferPathway, problem string, err error) {
	rows, err := s.gafferProviders.Pathways(uid)
	if err != nil {
		return found, "", err
	}
	on := []string{}
	for _, p := range rows {
		if !p.Enabled {
			continue
		}
		on = append(on, p.Name)
		if found.ID == "" && (p.ID == name || strings.EqualFold(p.Name, name)) {
			found = p
		}
	}
	if found.ID != "" {
		return found, "", nil
	}
	problem = "No pathway called “" + name + "” is switched on."
	if len(on) > 0 {
		problem += " The ones that are: " + strings.Join(on, ", ") + "."
	}
	return found, problem, nil
}

// workOrderRunning reads an outcome of the person's and says whether it can
// still be continued. One answer for not yours, not there, archived and finished, so
// nothing leaks. An error is a fault reading the store, never "not there".
func (s *server) workOrderRunning(uid int64, id string) (store.GafferOutcome, bool, error) {
	o, err := s.gafferProviders.Outcome(uid, id)
	if errors.Is(err, store.ErrNotFound) {
		return o, false, nil
	}
	if err != nil {
		return o, false, err
	}
	return o, o.ArchivedAt == 0 && o.State != "stopped" && !o.Finished(), nil
}

// gafferWorkReport is an outcome as the Markdown an outside agent reads.
func (s *server) gafferWorkReport(w http.ResponseWriter, r *http.Request) {
	o, err := s.gafferProviders.WorkReportOutcome(s.uid(r), r.PathValue("id"))
	if err != nil {
		gafferOutcomeError(w, err)
		return
	}
	live := s.workReportLive(r.Context(), s.uid(r), o)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(gaffer.WorkReport(o, gaffer.WorkReportOptions{Handovers: true, Criteria: true, Live: live})))
}

// workReportLive asks for the delivery review of each pipeline that has
// criteria and waits in or is past its review, as the review page does and
// all at once, so the wait is the review's own. A pipeline whose read fails
// is left out: the report prints what was recorded for it.
func (s *server) workReportLive(ctx context.Context, uid int64, o store.GafferOutcome) map[string]map[string]string {
	live := map[string]map[string]string{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, piece := range o.Sessions {
		if len(piece.Criteria) == 0 || piece.State != "delivery_review" && piece.State != "ready_to_merge" && piece.State != "done" {
			continue
		}
		wg.Go(func() {
			view, err := s.gafferProviders.DeliveryReview(ctx, uid, o.ID, piece.Key)
			if err != nil {
				return
			}
			if statuses, ok := view.LiveStatuses(); ok {
				mu.Lock()
				live[piece.Key] = statuses
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return live
}
