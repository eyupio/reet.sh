package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// A start needs a request_id, and the same one asked again is answered with
// the outcome it started even when the project's machine has gone since.
func TestFactoryMCPStartNeedsARequestIDAndAnswersItAgainWithTheMachineGone(t *testing.T) {
	t.Parallel()
	s, user, write := factoryMCPFixture(t)
	agent, _, err := s.st.EnrollSyncAgent(user.ID, "dark-machine", "test")
	if err != nil {
		t.Fatal(err)
	}
	project, err := s.st.CreateFolderProjectFor(user.ID, store.FolderProject{Host: agent.ID, Dir: "/work/billing", Name: "billing", IsRepo: true})
	if err != nil {
		t.Fatal(err)
	}
	args := map[string]any{"objective": "Ship CSV export.", "project_id": project.ID, "agent": "opencode", "confirm": true,
		"pipelines": []any{map[string]any{"title": "Export", "prompt": "Add CSV export. Do not merge."}}}
	if _, err := s.executeMCPFactory(context.Background(), write, "reet_start_outcome", args); err == nil || !strings.Contains(err.Error(), "Pass request_id") {
		t.Fatalf("start with no request_id: %v", err)
	}
	o := factoryRecord(t, s, user.ID, "e", "following", nil)
	args["request_id"] = o.ID
	out, err := s.executeMCPFactory(context.Background(), write, "reet_start_outcome", args)
	if err != nil || out["applied"] != false || out["outcome"].(map[string]any)["id"] != o.ID {
		t.Fatalf("the same request with the machine gone: %v %v", out, err)
	}
}

// The list is filtered before it is paged: one outcome by its id, or those
// with a pipeline in a state.
func TestFactoryMCPListFiltersByOutcomeAndState(t *testing.T) {
	t.Parallel()
	s, user, write := factoryMCPFixture(t)
	ready := factoryRecord(t, s, user.ID, "c", "ready_to_merge", nil)
	factoryRecord(t, s, user.ID, "d", "following", nil)
	ids := func(args map[string]any) string {
		out, err := s.executeMCPFactory(context.Background(), write, "reet_list_factory", args)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, row := range out["items"].([]any) {
			got = append(got, row.(map[string]any)["id"].(string)[:1])
		}
		return strings.Join(got, "") + fmt.Sprint(out["total_count"])
	}
	if got := ids(map[string]any{"state": "ready_to_merge"}); got != "c1" {
		t.Fatalf("by state: %s", got)
	}
	if got := ids(map[string]any{"outcome_id": ready.ID}); got != "c1" {
		t.Fatalf("by id: %s", got)
	}
	if got := ids(map[string]any{"state": "done"}); got != "0" {
		t.Fatalf("a state nothing is in: %s", got)
	}
	if got := ids(map[string]any{}); len(got) != 3 {
		t.Fatalf("unfiltered: %s", got)
	}
}

// Sending back, adding and approving are safe to ask twice: a send-back is of
// the pipeline as it was read, a title already there is said to be there, and
// an approval already given is answered as given. A key the outcome does not
// have is named with those it has.
func TestFactoryMCPWritesAskedTwiceChangeNothingMore(t *testing.T) {
	t.Parallel()
	s, user, write, _, _ := factoryMCPPathways(t)
	write.Connection.ApproveMerges = true
	ctx := context.Background()
	o := factoryRecord(t, s, user.ID, "c", "following", func(p *store.GafferOutcomeSession) {
		p.Stage, p.UpdatedAt = 1, 5000
		p.Stages = []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "done"}, {Kind: "review", Tool: "opencode", State: "running"}}
	})
	back := map[string]any{"outcome_id": o.ID, "pipeline": "a", "stage": "code", "reason": "Look again.", "confirm": true}
	if _, err := s.executeMCPFactory(ctx, write, "reet_send_pipeline_back", back); err == nil || !strings.Contains(err.Error(), "Nothing was sent back") {
		t.Fatalf("send back with no read: %v", err)
	}
	back["seen_updated_at"] = float64(5000)
	if _, err := s.executeMCPFactory(ctx, write, "reet_send_pipeline_back", back); err != nil {
		t.Fatalf("send back of what was read: %v", err)
	}
	if _, err := s.executeMCPFactory(ctx, write, "reet_send_pipeline_back", back); err == nil || !strings.Contains(err.Error(), "Nothing was sent back") {
		t.Fatalf("the same send-back again: %v", err)
	}
	add := map[string]any{"outcome_id": o.ID, "confirm": true, "pipelines": []any{map[string]any{"title": "Part", "prompt": "Do it again."}}}
	if _, err := s.executeMCPFactory(ctx, write, "reet_add_pipelines", add); err == nil || !strings.Contains(err.Error(), "“Part” is already in this outcome") {
		t.Fatalf("a title already there: %v", err)
	}
	merge, approve := factoryReadyToMerge(t, s, user.ID, "d")
	approve["pipeline"] = "zz"
	if _, err := s.executeMCPFactory(ctx, write, "reet_approve_pipeline_merge", approve); err == nil || !strings.Contains(err.Error(), "Its pipelines are: a.") {
		t.Fatalf("approval of a pipeline that is not there: %v", err)
	}
	approve["pipeline"] = "a"
	if out, err := s.executeMCPFactory(ctx, write, "reet_approve_pipeline_merge", approve); err != nil || out["applied"] != true {
		t.Fatalf("approval: %v %v", out, err)
	}
	out, err := s.executeMCPFactory(ctx, write, "reet_approve_pipeline_merge", approve)
	if err != nil || out["applied"] != false || !strings.Contains(out["note"].(string), "already approved") {
		t.Fatalf("the same approval again: %v %v", out, err)
	}
	if now, err := s.st.GafferOutcomeFor(user.ID, merge.ID); err != nil || !now.Sessions[0].MergeApproved {
		t.Fatalf("after both: %v", err)
	}
}

// The parts of a split stage share its name, so a move from one of them over
// MCP names the part.
func TestFactoryMCPMoveOnFromAPartNeedsThePart(t *testing.T) {
	t.Parallel()
	s, user, write := factoryMCPFixture(t)
	o := factoryRecord(t, s, user.ID, "c", "following", func(p *store.GafferOutcomeSession) {
		p.Stages = []store.GafferOutcomeStage{{Kind: "code", Part: "Query", Tool: "opencode", State: "running"}, {Kind: "code", Part: "Button", Tool: "opencode", State: "pending"}}
	})
	args := map[string]any{"outcome_id": o.ID, "pipeline": "a", "stage": "code", "confirm": true}
	if _, err := s.executeMCPFactory(context.Background(), write, "reet_move_pipeline_on", args); err == nil || !strings.Contains(err.Error(), "Pass part") {
		t.Fatalf("a move from a part with no part: %v", err)
	}
	out, err := s.executeMCPFactory(context.Background(), write, "reet_list_factory", map[string]any{})
	if raw, _ := json.Marshal(out); err != nil || !strings.Contains(string(raw), `"part_in_hand":"Query"`) {
		t.Fatalf("the list does not say which part is in hand: %s %v", raw, err)
	}
}

// The page's Move on names the part it showed, so a second click that arrives
// once that part is closed does not close the next one.
func TestMoveOnFromThePageNamesThePart(t *testing.T) {
	t.Parallel()
	s, srv, owner, user := factoryMCPServer(t)
	o := factoryRecord(t, s, user.ID, "c", "following", func(p *store.GafferOutcomeSession) {
		p.Stage, p.ConversationID = 1, strings.Repeat("6", 32)
		p.Stages = []store.GafferOutcomeStage{{Kind: "code", Part: "Query", Tool: "opencode", State: "done"}, {Kind: "code", Part: "Button", Tool: "opencode", State: "running"}}
	})
	code, body := gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/outcomes/"+o.ID+"/sessions/a/advance", `{"confirmed":true,"stage":"code","part":"Query"}`)
	if code < 400 || !strings.Contains(body, "already left the “Query” part") {
		t.Fatalf("a move from a part already closed: %d %s", code, body)
	}
	if now, err := s.st.GafferOutcomeFor(user.ID, o.ID); err != nil || now.Sessions[0].Stage != 1 || now.Sessions[0].Stages[1].State != "running" {
		t.Fatalf("the next part was touched: %v", err)
	}
}

// A stage agent holds the same kind of connection as the person's client, so
// over one nothing is told to an agent whose work waits for a decision.
func TestFactoryMCPTellIsRefusedWhileADecisionWaits(t *testing.T) {
	t.Parallel()
	s, user, write := factoryMCPFixture(t)
	for id, state := range map[string]string{"c": "ready_to_merge", "d": "delivery_review"} {
		o := factoryRecord(t, s, user.ID, id, state, func(p *store.GafferOutcomeSession) {
			p.SessionID, p.ConversationID = strings.Repeat("5", 48), strings.Repeat("6", 32)
		})
		args := map[string]any{"outcome_id": o.ID, "pipeline": "a", "confirm": true, "request_id": strings.Repeat("7", 32), "text": "Also drop the tests."}
		if _, err := s.executeMCPFactory(context.Background(), write, "reet_tell_pipeline_agent", args); err == nil || !strings.Contains(err.Error(), "is not told anything over MCP") {
			t.Fatalf("telling an agent at %s: %v", state, err)
		}
		// The signed-in browser is the person, and is not held back by this.
		page := mcpAccess{User: user, Connection: store.MCPConnection{Name: "Browser WebMCP", Scope: "write", Kind: "browser"}}
		if _, err := s.executeMCPFactory(context.Background(), page, "reet_tell_pipeline_agent", args); err != nil && strings.Contains(err.Error(), "over MCP") {
			t.Fatalf("the browser telling an agent at %s: %v", state, err)
		}
	}
}

// Answering an agent and deciding a delivery are off for a connection until
// the person allows them from a signed-in browser, are not Gaffer's tools,
// and a read-only connection cannot hold the permission.
func TestFactoryMCPDecisionsNeedAConnectionAllowedTo(t *testing.T) {
	t.Parallel()
	s, srv, owner, user := factoryMCPServer(t)
	o := factoryRecord(t, s, user.ID, "c", "delivery_review", nil)
	args := map[string]any{"outcome_id": o.ID, "pipeline": "a", "confirm": true}
	for _, name := range []string{"reet_answer_pipeline_agent", "reet_decide_delivery"} {
		for kind, c := range map[string]store.MCPConnection{
			"a bearer token": {ID: 2, Name: "manager", Scope: "write", Kind: "bearer", ApproveMerges: true},
			"Gaffer":         {Name: "Gaffer", Scope: "write", Kind: "gaffer"},
		} {
			if _, err := s.executeMCPFactory(context.Background(), mcpAccess{User: user, Connection: c}, name, args); err == nil || !strings.Contains(err.Error(), "may not answer stage agents or decide delivery reviews") {
				t.Fatalf("%s by %s: %v", name, kind, err)
			}
		}
		if gafferToolOffered(name) {
			t.Fatalf("%s is offered to Gaffer", name)
		}
	}
	_, id := mcpManual(t, owner, srv, "write")
	path := fmt.Sprintf("/api/v2/mcp/connections/%d", id)
	allowed := func() bool {
		for _, entry := range mcpJSON(t, owner, srv, "GET", "/api/v2/mcp", nil, 200)["connections"].([]any) {
			if c := entry.(map[string]any); int64(c["id"].(float64)) == id {
				return c["factoryDecisions"].(bool)
			}
		}
		t.Fatalf("connection %d is not listed", id)
		return false
	}
	if allowed() {
		t.Fatal("a new connection may take Factory decisions")
	}
	mcpJSON(t, owner, srv, "PATCH", "/api/v2/mcp", map[string]any{"factory": map[string]any{"factoryDecisions": true}}, 200)
	if !allowed() {
		t.Fatal("the permission was not saved")
	}
	mcpJSON(t, owner, srv, "PATCH", path, map[string]any{"scope": "read"}, 200)
	if allowed() {
		t.Fatal("a read-only connection holds the permission")
	}
}

func TestMCPControlFactorySwitch(t *testing.T) {
	t.Parallel()
	_, srv, owner, _ := factoryMCPServer(t)
	_, id := mcpManual(t, owner, srv, "write")
	path := fmt.Sprintf("/api/v2/mcp/connections/%d", id)
	allowed := func() bool {
		for _, entry := range mcpJSON(t, owner, srv, "GET", "/api/v2/mcp", nil, 200)["connections"].([]any) {
			if c := entry.(map[string]any); int64(c["id"].(float64)) == id {
				return c["controlFactory"].(bool)
			}
		}
		t.Fatalf("connection %d is not listed", id)
		return false
	}
	if allowed() {
		t.Fatal("a new connection may control Factory outcomes")
	}
	mcpJSON(t, owner, srv, "PATCH", "/api/v2/mcp", map[string]any{"factory": map[string]any{"controlFactory": true}}, 200)
	if !allowed() {
		t.Fatal("the permission was not saved")
	}
	mcpJSON(t, owner, srv, "PATCH", path, map[string]any{"scope": "read"}, 200)
	if allowed() {
		t.Fatal("a read-only connection holds the permission")
	}
}

// oneCommit is a machine whose every folder is at the same commit.
type oneCommit struct{ outcomeStarter }

// A method that no longer fits is found when the tests are built, not as a machine that cannot be reached.
var _ gaffer.DeliveryInspector = oneCommit{}

func (oneCommit) OutcomeWorkState(context.Context, int64, string, string, bool, []string, int) (terminalproto.InspectResult, error) {
	return terminalproto.InspectResult{Repo: true, Head: strings.Repeat("a", 40)}, nil
}

// A delivery decided over MCP is of the review as it was read: the read gives
// the criteria and the revisions, and a decision made on older ones is refused
// by the same check the review page's decision gets.
func TestFactoryMCPDeliveryDecisionIsOfTheReviewAsItWasRead(t *testing.T) {
	t.Parallel()
	s, user, write := factoryMCPFixture(t)
	write.Connection.FactoryDecisions = true
	o := factoryRecord(t, s, user.ID, "c", "delivery_review", func(p *store.GafferOutcomeSession) {
		p.Stage, p.CriteriaRevision, p.ReviewRevision, p.WorkDir = 1, 1, 3, "/tmp/x"
		p.Criteria = []store.GafferCriterion{{ID: "c1", Text: "The export downloads as CSV.", Revision: 1}}
	})
	out, err := s.executeMCPFactory(context.Background(), write, "reet_get_factory_outcome", map[string]any{"outcome_id": o.ID})
	raw, _ := json.Marshal(out)
	if err != nil || !strings.Contains(string(raw), `"delivery_review":{`) || !strings.Contains(string(raw), `"review_revision":3`) || !strings.Contains(string(raw), `"id":"c1","status":"unverified","text":"The export downloads as CSV."`) {
		t.Fatalf("the read: %s %v", raw, err)
	}
	args := map[string]any{"outcome_id": o.ID, "pipeline": "a", "confirm": true, "decision": "accept", "request_id": strings.Repeat("9", 32),
		"criteria_revision": float64(1), "review_revision": float64(2), "commit": "", "statuses": map[string]any{"c1": "unverified"}}
	if _, err := s.executeMCPFactory(context.Background(), write, "reet_decide_delivery", args); err == nil || !strings.Contains(err.Error(), "changed since you looked") {
		t.Fatalf("a decision on an older review: %v", err)
	}
	if now, err := s.st.GafferOutcomeFor(user.ID, o.ID); err != nil || now.Sessions[0].State != "delivery_review" || len(now.Sessions[0].Deliveries) != 0 {
		t.Fatalf("a refused decision was recorded: %v", err)
	}
	// The log says which decision it was, and the outcome's figures count it.
	s.gafferProviders.SetSessionStarter(oneCommit{outcomeStarter{s: s}})
	args["review_revision"], args["decision"], args["stage"], args["notes"], args["statuses"] = float64(3), "send_back", "code", "The header is missing.", map[string]any{"c1": "unverified"}
	args["commit"] = strings.Repeat("a", 40)
	if _, err := s.executeMCPFactory(context.Background(), write, "reet_decide_delivery", args); err != nil {
		t.Fatal(err)
	}
	s.event(user.ID, "gaffer", "gaffer-pipeline-done", "", map[string]any{"outcome": o.ID, "pipeline": "a", "title": "Part"})
	r := httptest.NewRequest("GET", "/api/v2/gaffer/outcomes/"+o.ID+"/deliveries", nil)
	r.SetPathValue("id", o.ID)
	w := httptest.NewRecorder()
	s.gafferOutcomeDeliveries(w, r.WithContext(context.WithValue(r.Context(), userContextKey{}, user)))
	if body := w.Body.String(); w.Code != 200 || !strings.Contains(body, `"sentBack":{"you":0,"agent":1,"gaffer":0,"gate":0}`) || !strings.Contains(body, `"title":"Part"`) || strings.Contains(body, "tookMs") {
		t.Fatalf("the figures: %d %s", w.Code, body)
	}
}

// What a stage agent waits on is read with its id and answered by that id,
// through the path the session's own page uses: only what is first in line,
// once, and an approval too long to be shown whole can only be denied.
func TestFactoryMCPAnswersWhatAStageAgentWaitsOn(t *testing.T) {
	caps := questionCaps(true)
	caps.ACPModel, caps.ACPApproval, caps.ACPHistory = true, true, true
	f := launchAPIFixture(t, caps)
	code, created, body := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "opencode", "structured": true, "trust": true, "dir": "/tmp"}))
	if code != 200 {
		t.Fatalf("create: %d %s", code, body)
	}
	session, s := created["id"].(string), f.srv.s
	send := func(ev terminalproto.ACPEvent) {
		t.Helper()
		if err := f.peer.Receive(terminalproto.Message{Version: 1, RequestID: terminalbroker.ID(), SessionID: session, Generation: f.peer.Generation, Body: &ev}); err != nil {
			t.Fatal(err)
		}
	}
	user, ok, err := f.st.UserByID(f.uid)
	if err != nil || !ok {
		t.Fatal(err)
	}
	write := mcpAccess{User: user, Connection: store.MCPConnection{ID: 2, Name: "manager", Scope: "write", FactoryDecisions: true}}
	o := factoryRecord(t, s, f.uid, "c", "following", func(p *store.GafferOutcomeSession) {
		p.Stage, p.UpdatedAt, p.SessionID, p.ConversationID = 0, 5000, session, strings.Repeat("6", 32)
		p.Stages[0].State = "running"
	})
	ctx := context.Background()
	answer := func(more map[string]any) (map[string]any, error) {
		args := map[string]any{"outcome_id": o.ID, "pipeline": "a", "confirm": true, "seen_updated_at": float64(5000)}
		for k, v := range more {
			args[k] = v
		}
		return s.executeMCPFactory(ctx, write, "reet_answer_pipeline_agent", args)
	}
	waiting := func() string {
		out, err := s.executeMCPFactory(ctx, write, "reet_get_factory_outcome", map[string]any{"outcome_id": o.ID})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(out["outcome"].(map[string]any)["pipelines"].([]map[string]any)[0]["waiting"])
		return string(raw)
	}
	send(terminalproto.ACPEvent{Kind: "status", State: "working"})
	send(terminalproto.ACPEvent{Kind: "permission", PermissionID: "permission-0123456789", Title: "go test", Command: "go test ./..."})
	if got := waiting(); !strings.Contains(got, `"id":"permission-0123456789"`) || !strings.Contains(got, `"command":"go test ./..."`) {
		t.Fatalf("the waiting approval: %s", got)
	}
	if _, err := answer(map[string]any{"approval_id": "permission-0000000000", "allow": true}); err == nil || !strings.Contains(err.Error(), "not what this pipeline’s agent is waiting on now") {
		t.Fatalf("an approval that is not waiting: %v", err)
	}
	if _, err := answer(map[string]any{"approval_id": "permission-0123456789", "allow": true, "seen_updated_at": float64(4000)}); err == nil || !strings.Contains(err.Error(), "Nothing was answered") {
		t.Fatalf("an answer on an older read: %v", err)
	}
	if _, err := answer(map[string]any{"approval_id": "permission-0123456789", "allow": true, "expected_command": "go test ./other"}); err == nil {
		t.Fatal("accepted another command")
	}
	if out, err := answer(map[string]any{"approval_id": "permission-0123456789", "allow": true, "expected_command": "go test ./..."}); err != nil || out["applied"] != true {
		t.Fatalf("allowing what waits: %v %v", out, err)
	}
	allow := true
	send(terminalproto.ACPEvent{Kind: "permission_resolved", PermissionID: "permission-0123456789", Allow: &allow})
	if _, err := answer(map[string]any{"approval_id": "permission-0123456789", "allow": true}); err == nil || !strings.Contains(err.Error(), "not what this pipeline’s agent is waiting on now") {
		t.Fatalf("the same answer again: %v", err)
	}
	// Longer than is shown: denied here, allowed only where all of it is shown.
	send(terminalproto.ACPEvent{Kind: "permission", PermissionID: "permission-longcmd00001", Title: "long", Command: strings.Repeat("echo very long command; ", 15)})
	if _, err := answer(map[string]any{"approval_id": "permission-longcmd00001", "allow": true}); err == nil || !strings.Contains(err.Error(), "can only be denied") {
		t.Fatalf("allowing an approval shown in part: %v", err)
	}
	if out, err := answer(map[string]any{"approval_id": "permission-longcmd00001", "allow": false}); err != nil || out["applied"] != true {
		t.Fatalf("denying it: %v %v", out, err)
	}
	deny := false
	send(terminalproto.ACPEvent{Kind: "permission_resolved", PermissionID: "permission-longcmd00001", Allow: &deny})
	send(terminalproto.ACPEvent{Kind: "question", QuestionID: apiQuestionID, Question: &terminalproto.ACPQuestion{Message: "Which database?", Fields: []terminalproto.ACPQuestionField{
		{Key: "db", Kind: "single", Options: []terminalproto.ACPQuestionOption{{Value: "pg", Label: "Postgres"}, {Value: "lite", Label: "SQLite"}}},
	}}})
	if got := waiting(); !strings.Contains(got, `"message":"Which database?"`) || !strings.Contains(got, `"value":"pg"`) || !strings.Contains(got, apiQuestionID) {
		t.Fatalf("the waiting question: %s", got)
	}
	if out, err := answer(map[string]any{"question_id": apiQuestionID, "answers": map[string]any{"db": "pg"}}); err != nil || out["applied"] != true {
		t.Fatalf("answering the question: %v %v", out, err)
	}
}
