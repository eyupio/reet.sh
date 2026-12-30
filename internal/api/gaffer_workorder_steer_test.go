package api

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/store"
)

// steerOutcome is a running outcome whose pipelines stand as a pasted
// follow-up finds them: one at its review stage, two of one title in different
// letter case, one finished and one waiting for its delivery review.
func steerOutcome(t *testing.T, st *store.Store, uid int64, id string, yolo bool) store.GafferOutcome {
	t.Helper()
	stages := func() []store.GafferOutcomeStage {
		return []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "done"}, {Kind: "review", Tool: "opencode", State: "in_progress"}, {Kind: "test", Tool: "opencode"}}
	}
	piece := func(key, title string) store.GafferOutcomeSession {
		return store.GafferOutcomeSession{Key: key, Title: title, Prompt: "Do it.", RequestID: strings.Repeat(key, 32), Stage: 1, Stages: stages()}
	}
	o, err := st.CreateGafferOutcomeFor(uid, store.GafferOutcome{ID: id, Objective: "Ship CSV export.", AgentID: "machine-1", ProjectID: "project-1", Dir: "/work/billing", Tool: "opencode", MaxReviews: 8, Hours: 24,
		Sessions: []store.GafferOutcomeSession{piece("a", "Reports / exports"), piece("b", "Twin"), piece("c", "twin"), piece("d", "Finished"), piece("e", "Reviewing")}})
	if err != nil {
		t.Fatal(err)
	}
	o, err = st.UpdateGafferOutcomeFor(uid, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
		o.State, o.Yolo = "following", yolo
		for i, state := range []string{"following", "following", "following", "done", "delivery_review"} {
			o.Sessions[i].State = state
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

type steerAnswer struct {
	Problems []struct {
		Line int
		Text string
	} `json:"problems"`
	Steering []map[string]any `json:"steering"`
}

func checkSteer(t *testing.T, call func(string) (int, string), text string) steerAnswer {
	t.Helper()
	code, body := call(text)
	var a steerAnswer
	if code != 200 || json.Unmarshal([]byte(body), &a) != nil {
		t.Fatalf("%d %s", code, body)
	}
	return a
}

func TestWorkOrderCheckResolvesSteering(t *testing.T) {
	st, srv, owner := templateServer(t)
	o := steerOutcome(t, st, 1, strings.Repeat("a", 32), false)
	call := func(text string) (int, string) {
		code, _, body := checkWorkOrder(t, owner, srv, text)
		return code, body
	}
	head := "---\nreet: work-order/1\ncontinues: " + o.ID + "\n---\n"
	a := checkSteer(t, call, head+"\n## Send back: REPORTS / EXPORTS / Code\n\nThe permission check is missing.\n\n## Tell: reports / exports\n\nUse the CSV writer.\n")
	want := []map[string]any{
		{"kind": "sendBack", "pipelineKey": "a", "pipelineTitle": "Reports / exports", "stage": "code", "stageInHand": "review", "stageIndex": float64(1), "text": "The permission check is missing.", "line": float64(6)},
		{"kind": "tell", "pipelineKey": "a", "pipelineTitle": "Reports / exports", "stage": "", "stageInHand": "review", "stageIndex": float64(1), "text": "Use the CSV writer.", "line": float64(10)},
	}
	if len(a.Problems) != 0 || len(a.Steering) != 2 {
		t.Fatalf("clean: %+v", a)
	}
	for i := range want {
		for k, v := range want[i] {
			if a.Steering[i][k] != v {
				t.Fatalf("steering %d %s: %v, want %v (%+v)", i, k, a.Steering[i][k], v, a.Steering[i])
			}
		}
	}
	// A plain continuation still answers an empty steering list.
	if a := checkSteer(t, call, head+"\n## Pipeline: More\n\nDo more.\n"); len(a.Problems) != 0 || a.Steering == nil || len(a.Steering) != 0 {
		t.Fatalf("no steering: %+v", a)
	}
	for _, tc := range []struct {
		name, section string
		has           string
	}{
		{"no such pipeline", "## Tell: Nowhere\n\nHello.\n", "no pipeline called “Nowhere”"},
		{"two of that title", "## Tell: TWIN\n\nHello.\n", "2 pipelines called “TWIN”"},
		{"finished", "## Tell: Finished\n\nHello.\n", "finished or was stopped"},
		{"finished, sent back", "## Send back: Finished / code\n\nAgain.\n", "finished or was stopped"},
		{"no such stage", "## Send back: Reports / exports / deploy\n\nAgain.\n", "no “deploy” stage"},
		{"a stage not reached", "## Send back: Reports / exports / test\n\nAgain.\n", "has not reached the test stage"},
		{"waiting for the delivery review", "## Send back: Reviewing / code\n\nAgain.\n", "delivery review"},
	} {
		a := checkSteer(t, call, head+"\n"+tc.section)
		if len(a.Problems) != 1 || a.Problems[0].Line != 6 || !strings.Contains(a.Problems[0].Text, tc.has) || len(a.Steering) != 0 {
			t.Errorf("%s: %+v", tc.name, a)
		}
	}
	// Telling a pipeline in its delivery review is the person's to do in reet, as on the Factory page.
	if a := checkSteer(t, call, head+"\n## Tell: Reviewing\n\nHello.\n"); len(a.Problems) != 0 || len(a.Steering) != 1 {
		t.Fatalf("tell in delivery review: %+v", a)
	}
	yolo := steerOutcome(t, st, 1, strings.Repeat("b", 32), true)
	a = checkSteer(t, call, "---\nreet: work-order/1\ncontinues: "+yolo.ID+"\n---\n\n## Tell: Reports / exports\n\nHello.\n")
	if len(a.Problems) != 1 || a.Problems[0].Line != 6 || !strings.Contains(a.Problems[0].Text, "YOLO") {
		t.Fatalf("yolo: %+v", a)
	}
}

// A tell or send-back made from a pasted work order names the stage the
// person was shown; once the pipeline has left it, nothing is applied.
// Without that stage the routes behave as they always have.
func TestTellAndSendBackRefuseAMovedPipeline(t *testing.T) {
	st, srv, owner, _, _ := pathwayStart(t)
	o := steerOutcome(t, st, 1, strings.Repeat("a", 32), false)
	base := "/api/v2/gaffer/outcomes/" + o.ID + "/sessions/"
	tell := func(key, extra string) (int, string) {
		return gafferClient(t, owner, srv, "POST", base+key+"/tell", `{"requestId":"`+strings.Repeat("1", 32)+`","text":"Hello."`+extra+`}`)
	}
	back := func(key, extra string) (int, string) {
		return gafferClient(t, owner, srv, "POST", base+key+"/back", `{"stage":"code","reason":"Again.","confirmed":true`+extra+`}`)
	}
	// Telling first: a send-back moves the pipeline.
	for _, step := range []struct {
		name string
		call func(string, string) (int, string)
	}{{"tell", tell}, {"back", back}} {
		name, call := step.name, step.call
		code, body := call("a", `,"stageInHand":"code"`)
		if code != 409 || !strings.Contains(body, "moved on since the work order was read: it was at the code stage and is now at the review stage") {
			t.Fatalf("%s moved: %d %s", name, code, body)
		}
		// The index tells a stage of the same name apart, as the parts of a split stage are.
		if code, body := call("a", `,"stageInHand":"review","stageIndex":2`); code != 409 || !strings.Contains(body, "moved on") {
			t.Fatalf("%s at another index: %d %s", name, code, body)
		}
		// Pipelines a and b stand alike: one is asked with the stage shown, the other without.
		seenCode, seen := call("a", `,"stageInHand":"review","stageIndex":1`)
		plainCode, plain := call("b", "")
		if strings.Contains(seen, "moved on") || seenCode != plainCode {
			t.Fatalf("%s as shown: %d %s, without the stage: %d %s", name, seenCode, seen, plainCode, plain)
		}
	}
}

// An outcome put on YOLO after the work order was read is not steered from
// it: a tell or send-back that names the stage seen is refused with the
// check's own sentence. The Factory page's buttons name no stage and are
// judged as they always were.
func TestSteeringAsSeenRefusesAYoloOutcome(t *testing.T) {
	st, srv, owner, _, _ := pathwayStart(t)
	if err := st.SetSetting(yoloSettingKey, "1"); err != nil {
		t.Fatal(err)
	}
	o := steerOutcome(t, st, 1, strings.Repeat("a", 32), true)
	base := "/api/v2/gaffer/outcomes/" + o.ID + "/sessions/"
	seen := `,"stageInHand":"review","stageIndex":1`
	tell := func(key, extra string) (int, string) {
		return gafferClient(t, owner, srv, "POST", base+key+"/tell", `{"requestId":"`+strings.Repeat("1", 32)+`","text":"Hello."`+extra+`}`)
	}
	back := func(key, extra string) (int, string) {
		return gafferClient(t, owner, srv, "POST", base+key+"/back", `{"stage":"code","reason":"Again.","confirmed":true`+extra+`}`)
	}
	for name, call := range map[string]func(string, string) (int, string){"tell": tell, "back": back} {
		if code, body := call("a", seen); code != 409 || !strings.Contains(body, gaffer.SteerYoloRefusal) {
			t.Fatalf("%s as seen: %d %s", name, code, body)
		}
		if _, body := call("b", ""); strings.Contains(body, "YOLO") {
			t.Fatalf("%s from the Factory page: %s", name, body)
		}
	}
	// The Factory page's own send-back still goes through on YOLO.
	if code, body := back("c", ""); code != 200 {
		t.Fatalf("plain send-back: %d %s", code, body)
	}
}

// A merge held at its gate is sent back on the Factory page. A page that
// showed it held is refused once it is not, and a pasted work order says where to go.
func TestAHeldMergeIsSentBackOnlyWhileItIsHeld(t *testing.T) {
	st, srv, owner, _, _ := pathwayStart(t)
	o := steerOutcome(t, st, 1, strings.Repeat("a", 32), false)
	back := func() (int, string) {
		return gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/outcomes/"+o.ID+"/sessions/a/back", `{"stage":"code","reason":"Again.","confirmed":true,"heldMerge":true}`)
	}
	if code, body := back(); code != 409 || !strings.Contains(body, "The merge is no longer waiting") {
		t.Fatalf("not held: %d %s", code, body)
	}
	at := 0
	if _, err := st.UpdateGafferOutcomeFor(o.OwnerID, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
		row := &o.Sessions[0]
		at = len(row.Stages)
		row.Stages = append(row.Stages, store.GafferOutcomeStage{Kind: "merge", Tool: row.Stages[0].Tool, State: "pending", RequestID: strings.Repeat("9", 32)})
		o.State, row.State, row.Stage, row.SessionID, row.ConversationID, row.MergeApproved = "starting", "starting", at, "", "", true
		return true
	}); err != nil {
		t.Fatal(err)
	}
	// A pasted work order sends it back too, and says that it was read as held. A Tell still has no agent to go to.
	code, _, body := checkWorkOrder(t, owner, srv, "---\nreet: work-order/1\ncontinues: "+o.ID+"\n---\n\n## Send back: Reports / exports / Code\n\nAgain.\n")
	if code != 200 || !strings.Contains(body, `"stageInHand":"merge","stageIndex":`+strconv.Itoa(at)+`,"heldMerge":true`) {
		t.Fatalf("pasted: %d %s", code, body)
	}
	code, _, body = checkWorkOrder(t, owner, srv, "---\nreet: work-order/1\ncontinues: "+o.ID+"\n---\n\n## Tell: Reports / exports\n\nHurry.\n")
	if code != 200 || strings.Contains(body, `"heldMerge"`) || !strings.Contains(body, "it cannot be told") {
		t.Fatalf("told: %d %s", code, body)
	}
	pasted := func(index int) (int, string) {
		return gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/outcomes/"+o.ID+"/sessions/a/back", `{"stage":"code","reason":"Again.","confirmed":true,"stageInHand":"merge","stageIndex":`+strconv.Itoa(index)+`,"heldMerge":true}`)
	}
	if code, body := pasted(at - 1); code != 409 {
		t.Fatalf("another stage: %d %s", code, body)
	}
	if code, body := pasted(at); code != 200 {
		t.Fatalf("held: %d %s", code, body)
	}
	if code, body := pasted(at); code != 409 || !strings.Contains(body, "The merge is no longer waiting") {
		t.Fatalf("no longer held: %d %s", code, body)
	}
}
