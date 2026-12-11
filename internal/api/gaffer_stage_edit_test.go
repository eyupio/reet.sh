package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
)

// stageAPIOutcome is a pipeline saved under way for the stage routes.
func stageAPIOutcome(t *testing.T, st *store.Store, stages []store.GafferOutcomeStage, state string, at int) store.GafferOutcome {
	t.Helper()
	o, err := st.CreateGafferOutcomeFor(1, store.GafferOutcome{
		ID: strings.Repeat("b", 32), Objective: "Ship CSV export.", AgentID: "machine", ProjectID: "project", Dir: "/work/billing", Tool: "opencode", Trust: true,
		Sessions: []store.GafferOutcomeSession{{Key: "a", Title: "Export API", Prompt: "Do it.", RequestID: strings.Repeat("8", 32), Stages: stages}},
	})
	if err != nil {
		t.Fatal(err)
	}
	o, err = st.UpdateGafferOutcomeFor(1, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
		row := &o.Sessions[0]
		o.State, row.State, row.Stage = "following", state, at
		for i := range row.Stages {
			switch {
			case i < at:
				row.Stages[i].State = "done"
			case i == at && state == "following":
				row.Stages[i].State = "running"
			default:
				row.Stages[i].State = "pending"
			}
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func stageAPIStages(t *testing.T, body string) store.GafferOutcome {
	t.Helper()
	var o struct {
		Sessions []struct {
			Stages []store.GafferOutcomeStage `json:"stages"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal([]byte(body), &o); err != nil {
		t.Fatal(err)
	}
	if len(o.Sessions) != 1 {
		t.Fatalf("sessions: %s", body)
	}
	return store.GafferOutcome{Sessions: []store.GafferOutcomeSession{{Stages: o.Sessions[0].Stages}}}
}

func TestGafferStageRoutesChangeAddAndRemoveAStage(t *testing.T) {
	st, srv, owner, _, _ := pathwayStart(t)
	o := stageAPIOutcome(t, st, []store.GafferOutcomeStage{
		{Kind: "code", Tool: "opencode", State: "running", SessionID: "s"},
		{Kind: "pr", Tool: "opencode", State: "pending"},
	}, "following", 0)
	base := "/api/v2/gaffer/outcomes/" + o.ID + "/sessions/a/stages"

	code, body := gafferClient(t, owner, srv, "POST", base+"/1", `{"revision":`+itoa(o.Revision)+`,"worker":{"tool":"codex","model":"new/reviewer","effort":"low"}}`)
	if code != 200 {
		t.Fatalf("set: %d %s", code, body)
	}
	stages := stageAPIStages(t, body).Sessions[0].Stages
	if len(stages) != 2 || stages[1].Tool != "codex" || stages[1].Model != "new/reviewer" || stages[1].Effort != "low" {
		t.Fatalf("set stages: %+v", stages)
	}

	code, body = gafferClient(t, owner, srv, "POST", base, `{"revision":`+itoa(o.Revision+1)+`,"kind":"review","worker":{"tool":"opencode","model":"reviewer/model"}}`)
	if code != 200 {
		t.Fatalf("add: %d %s", code, body)
	}
	stages = stageAPIStages(t, body).Sessions[0].Stages
	if len(stages) != 3 || stages[0].Kind != "code" || stages[1].Kind != "review" || stages[2].Kind != "pr" {
		t.Fatalf("add stages: %+v", stages)
	}

	code, body = gafferClient(t, owner, srv, "DELETE", base+"/1", `{"revision":`+itoa(o.Revision+2)+`}`)
	if code != 200 {
		t.Fatalf("remove: %d %s", code, body)
	}
	stages = stageAPIStages(t, body).Sessions[0].Stages
	if len(stages) != 2 || stages[0].Kind != "code" || stages[1].Kind != "pr" {
		t.Fatalf("remove stages: %+v", stages)
	}
}

func TestGafferStageRoutesRefuseBadRequests(t *testing.T) {
	st, srv, owner, _, _ := pathwayStart(t)
	o := stageAPIOutcome(t, st, []store.GafferOutcomeStage{
		{Kind: "code", Tool: "opencode", State: "done"},
		{Kind: "review", Tool: "opencode", State: "running", SessionID: "s"},
		{Kind: "pr", Tool: "opencode", State: "pending"},
	}, "following", 1)
	base := "/api/v2/gaffer/outcomes/" + o.ID + "/sessions/a/stages"
	unknown := "/api/v2/gaffer/outcomes/" + strings.Repeat("c", 32) + "/sessions/a/stages/1"

	for name, tc := range map[string]struct {
		method, path, body string
		want               int
	}{
		"set without a revision":    {http.MethodPost, base + "/1", `{"worker":{"tool":"codex"}}`, 400},
		"add without a revision":    {http.MethodPost, base, `{"kind":"review","worker":{"tool":"opencode"}}`, 400},
		"remove without a revision": {http.MethodDelete, base + "/1", `{}`, 400},
		"set unknown outcome":       {http.MethodPost, unknown, `{"revision":1,"worker":{"tool":"codex"}}`, 404},
		"set stale revision":        {http.MethodPost, base + "/1", `{"revision":` + itoa(o.Revision-1) + `,"worker":{"tool":"codex"}}`, 409},
		"add stale revision":        {http.MethodPost, base, `{"revision":` + itoa(o.Revision-1) + `,"kind":"review","worker":{"tool":"opencode"}}`, 409},
		"remove stale revision":     {http.MethodDelete, base + "/1", `{"revision":` + itoa(o.Revision-1) + `}`, 409},
		"set unknown index":         {http.MethodPost, base + "/9", `{"revision":` + itoa(o.Revision) + `,"worker":{"tool":"codex"}}`, 400},
		"remove unknown index":      {http.MethodDelete, base + "/9", `{"revision":` + itoa(o.Revision) + `}`, 400},
		"set a done stage":          {http.MethodPost, base + "/0", `{"revision":` + itoa(o.Revision) + `,"worker":{"tool":"codex"}}`, 422},
		"remove a done stage":       {http.MethodDelete, base + "/0", `{"revision":` + itoa(o.Revision) + `}`, 422},
		"remove the stage in hand":  {http.MethodDelete, base + "/1", `{"revision":` + itoa(o.Revision) + `}`, 422},
	} {
		t.Run(name, func(t *testing.T) {
			code, body := gafferClient(t, owner, srv, tc.method, tc.path, tc.body)
			if code != tc.want {
				t.Fatalf("%s: %d %s", name, code, body)
			}
		})
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestStageModeRefusedWhileControlled(t *testing.T) {
	st, srv, owner, _, _ := pathwayStart(t)
	if err := st.SetSetting(yoloSettingKey, "1"); err != nil {
		t.Fatal(err)
	}
	o := stageAPIOutcome(t, st, []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "running", SessionID: "s"}}, "following", 0)
	o, err := st.UpdateGafferOutcomeFor(1, o.ID, o.Revision, func(o *store.GafferOutcome) bool { o.ControllerID = 7; return true })
	if err != nil {
		t.Fatal(err)
	}
	code, body := gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/outcomes/"+o.ID+"/sessions/a/stages/0/mode", `{"revision":`+itoa(o.Revision)+`,"mode":"yolo","confirmed":true}`)
	if code != 409 || !strings.Contains(body, "Take control first: your agent controls this outcome.") {
		t.Fatalf("%d %s", code, body)
	}
}
