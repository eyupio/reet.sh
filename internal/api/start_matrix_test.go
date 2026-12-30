package api

// Stage 3A of the roadmap: the same request sent through every route that can
// start it, with what each route resolved and what the machine was sent laid
// side by side. These tests characterise behaviour as it is; a difference
// listed in a want* slice below is a recorded difference, not an endorsement.
// docs/handoffs/start-matrix.md explains each one. When stage 3B changes a
// route, the difference leaves its list in the same change.

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/meta"
	"github.com/eyupio/reet.sh/internal/sealed"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/store/storetest"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const (
	matrixPrompt = "Explain how to run this project's tests. Do not change files."
	matrixModel  = "cheap/coder"
	matrixEffort = "high"
	matrixDir    = "/work/billing"
)

// startAsGafferAndWait calls reet_start_agent_session as Gaffer does (in the app), then asks the tool again with the
// request id its answer carries until the start has ended. It answers the start's session and applied, and
// already_started as the first answer carried it (an ask again names the id, so it is never a repeated call), or the
// start's refusal or failure as an error.
func startAsGafferAndWait(ctx context.Context, s *server, uid int64, args map[string]any) (map[string]any, error) {
	access, ok := gafferToolHost{s}.access(uid)
	if !ok {
		return nil, fmt.Errorf("no Gaffer access for %d", uid)
	}
	first, err := s.executeMCPStartSession(ctx, access, args)
	if err != nil {
		return nil, err
	}
	rid, _ := first["request_id"].(string)
	again := maps.Clone(args)
	again["request_id"] = rid
	out := first
	for deadline := time.Now().Add(20 * time.Second); out["state"] == startStarting; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("the start under %s is still starting", rid)
		}
		if out, err = s.executeMCPStartSession(ctx, access, again); err != nil {
			return nil, err
		}
	}
	if out["state"] != startStarted {
		return nil, fmt.Errorf("%v", out["sentence"])
	}
	answer := map[string]any{"request_id": rid, "session": out["session"], "href": out["href"]}
	var applied []startApplied
	raw, _ := json.Marshal(out["applied"])
	if json.Unmarshal(raw, &applied) == nil && len(applied) > 0 {
		answer["applied"] = applied
	}
	if first["already_started"] == true {
		answer["already_started"] = true
	}
	return answer, nil
}

// recordingStarter is the controller's own starter, with each launch the
// Factory loop resolved kept before it becomes a create.
type recordingStarter struct {
	outcomeStarter
	mu       sync.Mutex
	launches []gaffer.OutcomeLaunch
}

func (r *recordingStarter) StartOutcomeSession(ctx context.Context, uid int64, in gaffer.OutcomeLaunch) (string, string, error) {
	r.mu.Lock()
	r.launches = append(r.launches, in)
	r.mu.Unlock()
	return r.outcomeStarter.StartOutcomeSession(ctx, uid, in)
}

func (r *recordingStarter) asked() []gaffer.OutcomeLaunch {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.launches)
}

type startMatrix struct {
	*launchAPI
	starter *recordingStarter
	project store.FolderProject
	write   mcpAccess
}

// newStartMatrix is one account with one machine that runs OpenCode chats
// with start options, one git project on it, a Gaffer provider (so the Factory
// runs) and a recording peer for every create the machine is sent.
func newStartMatrix(t *testing.T) *startMatrix {
	t.Helper()
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	uid, _ := st.DefaultOwner()
	agent, _, err := st.EnrollSyncAgent(uid, "laptop", "test")
	if err != nil {
		t.Fatal(err)
	}
	seal, _ := sealed.NewSealer(strings.Repeat("gaffer-test-", 8), "test")
	srv := New(st, meta.Fetcher{}, "", WithAuthMode(AuthAccounts), WithRemoteTerminals(true), WithPublicURL("https://reet.example"), WithGafferProviders(seal))
	t.Cleanup(func() { srv.Close() })
	model := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(model.Close)
	if _, err = srv.s.gafferProviders.Save(gaffer.Principal{UserID: uid, CanUseLocal: true}, gaffer.Input{Name: "Brains", Kind: "openai_compatible", BaseURL: model.URL, LocalOnly: true, Enabled: true, MakeDefault: true, Model: "fake-model"}); err != nil {
		t.Fatal(err)
	}
	caps := chatCaps()
	caps.AgentsV2, caps.ACPLiveControls, caps.ACPStartOptions = true, true, true
	caps.Worktree, caps.ACPWorktree, caps.BaseFresh = true, true, true
	caps.ACPAgents = &[]terminalproto.ACPAgent{{Tool: "opencode", Adapter: "opencode", State: "available", MinimumVersion: "1.19.5"}}
	f := launchAPIPeer(t, srv, st, agent, caps)
	project, err := st.CreateFolderProjectFor(uid, store.FolderProject{Host: agent.ID, Dir: matrixDir, Name: "billing", IsRepo: true})
	if err != nil {
		t.Fatal(err)
	}
	user, _, err := st.UserByID(uid)
	if err != nil {
		t.Fatal(err)
	}
	m := &startMatrix{launchAPI: f, project: project, starter: &recordingStarter{outcomeStarter: outcomeStarter{srv.s}},
		write: mcpAccess{User: user, Connection: store.MCPConnection{ID: 2, Name: "manager", Scope: "write"}}}
	srv.s.gafferProviders.SetSessionStarter(m.starter)
	return m
}

// waitSent waits for the machine to have been sent n creates.
func (m *startMatrix) waitSent(t *testing.T, n int) []terminalproto.Create {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		if sent := m.sent(); len(sent) >= n {
			return sent
		}
		if time.Now().After(deadline) {
			t.Fatalf("the machine was sent %d creates, want %d; the loop asked for %+v", len(m.sent()), n, m.starter.asked())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// launchView is what a create asks of the machine, with the request's own
// ids and the terminal's size left out.
type launchView struct {
	Tool, Model, Effort, Provider, Dir, Base, Project, With string
	Worktree, Yolo, Trust, Structured, Resume, MCP          bool
	Prompt                                                  string
}

func viewOf(c terminalproto.Create) launchView {
	return launchView{Tool: c.Tool, Model: c.Model, Effort: c.Effort, Provider: c.Provider, Dir: c.Dir, Base: c.Base, Project: c.Project, With: c.With,
		Worktree: c.Worktree != "", Yolo: c.Yolo, Trust: c.Trust, Structured: c.Structured, Resume: c.Resume, MCP: c.MCP != nil, Prompt: c.Prompt}
}

// differences names each field two values of one struct type disagree on, as
// "Field: a | b".
func differences(a, b any) []string {
	va, vb := reflect.ValueOf(a), reflect.ValueOf(b)
	var out []string
	for i := range va.NumField() {
		x, y := va.Field(i).Interface(), vb.Field(i).Interface()
		if !reflect.DeepEqual(x, y) {
			out = append(out, fmt.Sprintf("%s: %v | %v", va.Type().Field(i).Name, x, y))
		}
	}
	return out
}

func sameDifferences(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s differ by\n  %s\nwant the recorded\n  %s", what, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// sessionView is what the controller keeps about a started session.
type sessionView struct {
	Tool, Model, Effort, Project string
	Yolo                         bool
}

func (m *startMatrix) session(t *testing.T, id string) sessionView {
	t.Helper()
	sessions, err := m.st.TerminalSessionsFor(m.uid)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range sessions {
		if s.ID == id {
			v := sessionView{Tool: s.Tool, Model: s.Model, Effort: s.Effort, Yolo: s.Yolo}
			if s.ProjectID != nil {
				v.Project = *s.ProjectID
			}
			return v
		}
	}
	t.Fatalf("no session %s in %+v", id, sessions)
	return sessionView{}
}

// One direct session: OpenCode in the billing project, with a model, an effort
// and a prompt, through Start an agent's HTTP route and Gaffer's own tool, and
// then the same call again as a client that lost the answer would send it.
func TestStartMatrixDirectSession(t *testing.T) {
	t.Parallel()
	m := newStartMatrix(t)
	request := terminalbroker.ID()
	start := launchBody(m.agent.ID, request, map[string]any{
		"tool": "opencode", "structured": true, "dir": matrixDir, "projectId": m.project.ID, "model": matrixModel, "effort": matrixEffort, "prompt": matrixPrompt})
	status, out, body := m.create(t, start)
	if status != 200 {
		t.Fatalf("HTTP start: %d %s", status, body)
	}
	viaHTTP, _ := out["id"].(string)
	args := map[string]any{"machine": m.agent.ID, "agent": "opencode", "where": "machine", "folder": matrixDir, "model": matrixModel, "effort": matrixEffort, "prompt": matrixPrompt}
	turn := gaffer.WithToolCall(context.Background(), "conversation-1", "turn-1")
	answer, err := startAsGafferAndWait(turn, m.srv.s, m.uid, args)
	if err != nil {
		t.Fatalf("Gaffer start: %v", err)
	}
	viaGaffer := answer["session"].(map[string]any)["id"].(string)
	sent := m.waitSent(t, 2)
	sameDifferences(t, "the creates Start an agent and Gaffer's tool sent", differences(viewOf(sent[0]), viewOf(sent[1])), nil)
	sameDifferences(t, "the sessions Start an agent and Gaffer's tool recorded", differences(m.session(t, viaHTTP), m.session(t, viaGaffer)), nil)
	// What each route reserved is what the machine was sent.
	for i, id := range []string{viaHTTP, viaGaffer} {
		reserved, ok := m.st.TerminalCreateFor(m.uid, m.agent.ID, id)
		reserved.TitleOrigin = ""
		if !ok {
			t.Fatalf("nothing reserved for %s", id)
		}
		sameDifferences(t, fmt.Sprintf("route %d's reserved and sent creates", i), differences(viewOf(reserved), viewOf(sent[i])), nil)
	}
	// The shared resolution, given what Start an agent was sent, resolves to
	// the create Start an agent sent: the comparison its handler is moved
	// onto it with.
	asked := terminalproto.Create{Tool: "opencode", Structured: true, Dir: matrixDir, ProjectID: m.project.ID, Model: matrixModel, Effort: matrixEffort, Prompt: matrixPrompt}
	plan := m.srv.s.resolveSessionStart(startAsk{uid: m.uid, agentID: m.agent.ID, requestID: request, create: asked})
	if plan.Blocking != nil || len(plan.Applied) != 0 {
		t.Fatalf("the shared resolution of Start an agent's request: %+v", plan)
	}
	sameDifferences(t, "the shared resolution and Start an agent's create", differences(viewOf(plan.Create), viewOf(sent[0])), nil)
	// The same request again: each route answers the session it started. Gaffer's
	// tool keys its request on the turn and the arguments.
	if status, out, body = m.create(t, start); status != 200 || out["id"] != viaHTTP {
		t.Fatalf("HTTP retry: %d %s", status, body)
	}
	again, err := startAsGafferAndWait(turn, m.srv.s, m.uid, args)
	if err != nil || again["session"].(map[string]any)["id"] != viaGaffer || again["already_started"] != true {
		t.Fatalf("Gaffer retry: %v %v", again, err)
	}
	if sent := m.sent(); len(sent) != 2 {
		t.Fatalf("a retry of both routes sent %d creates in all, want 2", len(sent))
	}
	// The same words in a later turn are a new request.
	if _, err = startAsGafferAndWait(gaffer.WithToolCall(context.Background(), "conversation-1", "turn-2"), m.srv.s, m.uid, args); err != nil {
		t.Fatalf("Gaffer start in a later turn: %v", err)
	}
	m.waitSent(t, 3)
	// With a starred default and no model or effort named, Gaffer's tool starts
	// on the star, as a Factory stage does, and says it filled them in. Start an
	// agent fills it in the browser, so its server leaves a blank as sent.
	m.starDefault(t)
	delete(args, "model")
	delete(args, "effort")
	answer, err = startAsGafferAndWait(turn, m.srv.s, m.uid, args)
	if err != nil {
		t.Fatalf("Gaffer start without a model: %v", err)
	}
	if last := m.waitSent(t, 4)[3]; last.Model != matrixModel || last.Effort != matrixEffort {
		t.Fatalf("Gaffer's tool started on %q %q, want the starred default", last.Model, last.Effort)
	}
	want := []startApplied{{"model", matrixModel, "your starred default"}, {"effort", matrixEffort, "your starred default"}}
	if !reflect.DeepEqual(answer["applied"], want) {
		t.Fatalf("Gaffer's answer says it filled in %v, want %v", answer["applied"], want)
	}
	asked.Model, asked.Effort = "", ""
	if plan = m.srv.s.resolveSessionStart(startAsk{uid: m.uid, agentID: m.agent.ID, requestID: terminalbroker.ID(), create: asked}); plan.Create.Model != "" || plan.Create.Effort != "" {
		t.Fatalf("Start an agent's resolution filled in %q %q", plan.Create.Model, plan.Create.Effort)
	}
}

// The delivery fixture: one pipeline of two stages, code and review, with two
// criteria, in the billing project, whose crew line suggests a heavy-tier
// model for the review. The account starred cheap/coder at high effort as
// OpenCode's default and saved no crew.
const matrixOrder = "---\nreet: work-order/1\nobjective: Ship CSV export.\nproject: billing\ncrew: heavy=opencode/deep/reviewer\n---\n\n## Pipeline: Export API\nstages: code, review\n\nAdd the export.\n\n### Criteria\n- It exports CSV\n- It is tested\n"

func (m *startMatrix) starDefault(t *testing.T) {
	t.Helper()
	if _, _, err := m.st.AddModelFavouriteFor(m.uid, "opencode", matrixModel); err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.st.SetModelFavouriteDefaultFor(m.uid, "opencode", matrixModel); err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.st.SetModelFavouriteDefaultEffortFor(m.uid, "opencode", matrixEffort); err != nil {
		t.Fatal(err)
	}
}

// matrixHTTPBody is what New Factory outcome sends for matrixOrder once it
// has read it: the crew suggestion in place on the heavy stages (the dialog
// applies it, web/src/lib/gafferOutcome.ts workOrderCrew), the verify stage
// the criteria add among them (withVerify), the other stage left to the
// outcome's agent, and the limits the person last used, which the dialog
// remembers in the browser.
func (m *startMatrix) matrixHTTPBody(request string) map[string]any {
	return map[string]any{"objective": "Ship CSV export.", "projectId": m.project.ID, "tool": "opencode", "model": "", "provider": "", "trust": false, "yolo": false,
		"autoReport": false, "automation": false, "balanceBelow": 0, "autoMerge": false, "maxReviews": 8, "hours": 12, "confirmed": true, "requestId": request,
		"sessions": []any{map[string]any{"title": "Export API", "prompt": "Add the export.", "criteria": []string{"It exports CSV", "It is tested"},
			"stages": []any{
				map[string]any{"kind": "code", "tool": "", "model": "", "tier": "standard"},
				map[string]any{"kind": "review", "tool": "opencode", "model": "deep/reviewer", "tier": "heavy"},
				map[string]any{"kind": "verify", "tool": "opencode", "model": "deep/reviewer", "tier": "heavy"},
			}}}}
}

// outcomeView is what an outcome was saved with, ids and times left out.
type outcomeView struct {
	AgentID, ProjectID, Dir, Tool, Model, Effort string
	Yolo, Trust, AutoMerge, EachInVM, Controlled bool
	MaxReviews, Hours                            int
	Stages                                       string
	Criteria                                     int
}

func stageWord(st store.GafferOutcomeStage) string {
	word := st.Label() + "=" + st.Tool + "/" + st.Model + "/" + st.Effort
	if st.Backup != nil {
		word += ">" + st.Backup.Tool
	}
	for _, sk := range st.SkillGuidance {
		word += "+" + sk.ID
	}
	return word
}

func outcomeOf(o store.GafferOutcome) outcomeView {
	v := outcomeView{AgentID: o.AgentID, ProjectID: o.ProjectID, Dir: o.Dir, Tool: o.Tool, Model: o.Model, Effort: o.Effort, Yolo: o.Yolo, Trust: o.Trust,
		EachInVM: o.EachInVM, Controlled: o.ControllerID != 0, MaxReviews: o.MaxReviews, Hours: o.Hours}
	var words []string
	for _, piece := range o.Sessions {
		v.AutoMerge = v.AutoMerge || piece.AutoMerge
		v.Criteria += len(piece.Criteria)
		for _, st := range piece.Stages {
			words = append(words, stageWord(st))
		}
	}
	v.Stages = strings.Join(words, " ")
	return v
}

// view is the run's outcome and first launch with its own machine and
// project ids named alike, since each route runs in a fixture of its own.
func (r deliveryRun) view() (outcomeView, launchOf) {
	o, l := outcomeOf(r.outcome), launchViewOf(r.launch)
	name := strings.NewReplacer(r.m.agent.ID, "machine", r.m.project.ID, "project")
	o.AgentID, o.ProjectID, l.ProjectID, l.LinkProjectID = name.Replace(o.AgentID), name.Replace(o.ProjectID), name.Replace(l.ProjectID), name.Replace(l.LinkProjectID)
	return o, l
}

// launchOf is what the Factory loop asked the starter for, ids left out.
type launchOf struct {
	Title, Tool, Model, Effort, Provider, Dir, ProjectID, LinkProjectID string
	Trust, Yolo                                                         bool
}

func launchViewOf(l gaffer.OutcomeLaunch) launchOf {
	return launchOf{Title: l.Title, Tool: l.Tool, Model: l.Model, Effort: l.Effort, Provider: l.Provider, Dir: l.Dir, ProjectID: l.ProjectID, LinkProjectID: l.LinkProjectID, Trust: l.Trust, Yolo: l.Yolo}
}

// deliveryRun is one route's answer for matrixOrder: the saved outcome, the
// first stage's launch as the loop resolved it, and the create sent.
type deliveryRun struct {
	m       *startMatrix
	outcome store.GafferOutcome
	launch  gaffer.OutcomeLaunch
	create  terminalproto.Create
}

func (m *startMatrix) delivered(t *testing.T, o store.GafferOutcome) deliveryRun {
	t.Helper()
	sent := m.waitSent(t, 1)
	return deliveryRun{m: m, outcome: o, launch: m.starter.asked()[0], create: sent[0]}
}

func deliveryByHTTP(t *testing.T) (deliveryRun, map[string]any) {
	m := newStartMatrix(t)
	m.starDefault(t)
	request := strings.Repeat("a", 32)
	status, check, body := m.do(t, m.cookie, "POST", "/api/v2/gaffer/outcomes/check", m.matrixHTTPBody(request))
	if status != 200 {
		t.Fatalf("HTTP check: %d %s", status, body)
	}
	status, _, body = m.do(t, m.cookie, "POST", "/api/v2/gaffer/outcomes", m.matrixHTTPBody(request))
	if status != 201 {
		t.Fatalf("HTTP create: %d %s", status, body)
	}
	o, err := m.st.GafferOutcomeFor(m.uid, request)
	if err != nil {
		t.Fatal(err)
	}
	run := m.delivered(t, o)
	// Asked again with the same request id, it answers the same outcome.
	if status, out, body := m.do(t, m.cookie, "POST", "/api/v2/gaffer/outcomes", m.matrixHTTPBody(request)); status != 201 || out["id"] != request {
		t.Fatalf("HTTP retry: %d %s", status, body)
	}
	if rows, _ := m.st.GafferOutcomesFor(m.uid); len(rows) != 1 {
		t.Fatalf("a retry made %d outcomes", len(rows))
	}
	return run, check
}

func deliveryByMCP(t *testing.T, chooseCrew bool) (deliveryRun, map[string]any) {
	m := newStartMatrix(t)
	m.starDefault(t)
	m.write.Connection.ChooseCrew = chooseCrew
	ctx := context.Background()
	check, err := m.srv.s.executeMCPFactory(ctx, m.write, "reet_check_work_order", map[string]any{"work_order": matrixOrder, "project_id": m.project.ID, "agent": "opencode"})
	if err != nil {
		t.Fatalf("MCP check: %v", err)
	}
	args := map[string]any{"work_order": matrixOrder, "project_id": m.project.ID, "agent": "opencode", "confirm": true, "request_id": strings.Repeat("b", 32)}
	out, err := m.srv.s.executeMCPFactory(ctx, m.write, "reet_start_outcome", args)
	if err != nil || out["applied"] != true {
		t.Fatalf("MCP start: %v %v", out, err)
	}
	rows, _ := m.st.GafferOutcomesFor(m.uid)
	o, err := m.st.GafferOutcomeFor(m.uid, rows[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	run := m.delivered(t, o)
	if again, err := m.srv.s.executeMCPFactory(ctx, m.write, "reet_start_outcome", args); err != nil || again["applied"] != false {
		t.Fatalf("MCP retry: %v %v", again, err)
	}
	if rows, _ := m.st.GafferOutcomesFor(m.uid); len(rows) != 1 {
		t.Fatalf("a retry made %d outcomes", len(rows))
	}
	return run, check
}

// The two-stage delivery with criteria through New Factory outcome's HTTP
// routes and the MCP check and start, with and without the connection's
// switch to choose the crew.
func TestStartMatrixDelivery(t *testing.T) {
	t.Parallel()
	viaHTTP, httpCheck := deliveryByHTTP(t)
	viaMCP, mcpCheck := deliveryByMCP(t, false)
	viaCrew, crewCheck := deliveryByMCP(t, true)
	httpOutcome, httpLaunch := viaHTTP.view()
	for _, c := range []struct {
		name string
		run  deliveryRun
		want []string
	}{{"MCP", viaMCP, wantDeliveryMCPDifferences}, {"MCP with the crew switch", viaCrew, wantDeliveryCrewDifferences}} {
		outcome, launch := c.run.view()
		sameDifferences(t, "the outcomes New Factory outcome and "+c.name+" saved", differences(httpOutcome, outcome), c.want)
		sameDifferences(t, "the first launch New Factory outcome and "+c.name+" resolved", differences(httpLaunch, launch), nil)
		sameDifferences(t, "the first create New Factory outcome and "+c.name+" sent", differences(viewOf(viaHTTP.create), viewOf(c.run.create)), nil)
	}
	// Each check said what its start then did, stage by stage, with the limits
	// it would take.
	var said []string
	for _, st := range mcpCheck["plan"].([]map[string]any)[0]["stages"].([]map[string]any) {
		said = append(said, fmt.Sprintf("%s=%s/%s/%s", st["name"], st["agent"], st["model"], st["effort"]))
	}
	mcpOutcome, _ := viaMCP.view()
	if strings.Join(said, " ") != mcpOutcome.Stages {
		t.Errorf("the MCP check said %q, and the start saved %q", said, mcpOutcome.Stages)
	}
	said = nil
	for _, row := range httpCheck["pipelines"].([]any)[0].(map[string]any)["stages"].([]any) {
		st := row.(map[string]any)
		said = append(said, fmt.Sprintf("%s=%s/%s/%s", st["stage"], st["agent"], st["model"], st["effort"]))
	}
	if strings.Join(said, " ") != httpOutcome.Stages {
		t.Errorf("New Factory outcome's check said %q, and the start saved %q", said, httpOutcome.Stages)
	}
	if limits := mcpCheck["limits"].(map[string]any); limits["max_reviews"] != 12 || limits["hours"] != 24 {
		t.Errorf("the MCP check's limits: %v", limits)
	}
	if limits := httpCheck["limits"].(map[string]any); limits["maxReviews"] != float64(8) || limits["hours"] != float64(12) {
		t.Errorf("New Factory outcome's check's limits: %v", limits)
	}
	// The MCP check marks the stage whose crew suggestion it did not apply,
	// with what was asked; with the switch on, nothing is marked.
	review := mcpCheck["plan"].([]map[string]any)[0]["stages"].([]map[string]any)[1]
	if asked, _ := review["requested"].(map[string]any); asked["agent"] != "opencode" || asked["model"] != "deep/reviewer" || review["changed"] != workOrderCrewNote {
		t.Errorf("the ignored crew suggestion is not marked: %v", review)
	}
	for _, st := range crewCheck["plan"].([]map[string]any)[0]["stages"].([]map[string]any) {
		if st["requested"] != nil {
			t.Errorf("an applied crew is marked as changed: %v", st)
		}
	}
}

// Recorded: an MCP start takes fixed limits of 12 reviews and 24 hours
// (gaffer_factory_mcp.go mcpStartInput), not the person's; and without the
// connection's crew switch it ignores the work order's crew, which New Factory
// outcome applies, so the review and verify run on the starred default instead.
var wantDeliveryMCPDifferences = []string{
	"MaxReviews: 8 | 12",
	"Hours: 12 | 24",
	"Stages: code=opencode/cheap/coder/high review=opencode/deep/reviewer/high verify=opencode/deep/reviewer/high | code=opencode/cheap/coder/high review=opencode/cheap/coder/high verify=opencode/cheap/coder/high",
}

// Recorded: with the switch on, only the fixed limits differ. The verify stage
// takes the work order's heavy suggestion on both routes: MCP gives it on the
// server, and New Factory outcome sends the verify stage the criteria add with
// the rest (VERIFY-CREW-4C), so neither leaves it on the code stage's worker.
var wantDeliveryCrewDifferences = []string{
	"MaxReviews: 8 | 12",
	"Hours: 12 | 24",
}

// continuationRun starts matrixOrder through New Factory outcome, then adds
// one pipeline of code and review with a criterion through add.
func continuationRun(t *testing.T, add func(m *startMatrix, o store.GafferOutcome) error) deliveryRun {
	m := newStartMatrix(t)
	m.starDefault(t)
	m.reply = reportsItsWorktree(nil)
	request := strings.Repeat("c", 32)
	if status, _, body := m.do(t, m.cookie, "POST", "/api/v2/gaffer/outcomes", m.matrixHTTPBody(request)); status != 201 {
		t.Fatalf("HTTP create: %d %s", status, body)
	}
	m.waitSent(t, 1)
	o, err := m.st.GafferOutcomeFor(m.uid, request)
	if err != nil {
		t.Fatal(err)
	}
	if err = add(m, o); err != nil {
		t.Fatalf("add: %v", err)
	}
	if err = add(m, o); err == nil {
		t.Error("a second add of the same pipeline was accepted")
	}
	sent := m.waitSent(t, 2)
	if o, err = m.st.GafferOutcomeFor(m.uid, request); err != nil || len(o.Sessions) != 2 {
		t.Fatalf("after adding: %d pipelines, %v", len(o.Sessions), err)
	}
	o.Sessions = o.Sessions[1:]
	return deliveryRun{m: m, outcome: o, launch: m.starter.asked()[1], create: sent[1]}
}

func continuesOrder(id string) string {
	return "---\nreet: work-order/1\ncontinues: " + id + "\n---\n\n## Pipeline: Export button\nstages: code, review\n\nAdd the button.\n\n### Criteria\n- It has a button\n"
}

// A continuation: one pipeline added to the running outcome through New
// Factory outcome's add route and MCP's reet_add_pipelines.
func TestStartMatrixContinuation(t *testing.T) {
	t.Parallel()
	viaHTTP := continuationRun(t, func(m *startMatrix, o store.GafferOutcome) error {
		status, _, body := m.do(t, m.cookie, "POST", "/api/v2/gaffer/outcomes/"+o.ID+"/sessions", map[string]any{"revision": o.Revision, "confirmed": true,
			"sessions": []any{map[string]any{"title": "Export button", "prompt": "Add the button.", "criteria": []string{"It has a button"},
				"stages": []any{map[string]any{"kind": "code", "tool": "", "model": "", "tier": "standard"}, map[string]any{"kind": "review", "tool": "", "model": "", "tier": "heavy"}}}}})
		if status != 200 {
			return fmt.Errorf("%d %s", status, body)
		}
		return nil
	})
	viaMCP := continuationRun(t, func(m *startMatrix, o store.GafferOutcome) error {
		_, err := m.srv.s.executeMCPFactory(context.Background(), m.write, "reet_add_pipelines", map[string]any{"outcome_id": o.ID, "confirm": true, "work_order": continuesOrder(o.ID)})
		return err
	})
	httpOutcome, httpLaunch := viaHTTP.view()
	mcpOutcome, mcpLaunch := viaMCP.view()
	sameDifferences(t, "the pipelines New Factory outcome and MCP added", differences(httpOutcome, mcpOutcome), nil)
	sameDifferences(t, "the added pipeline's launch New Factory outcome and MCP resolved", differences(httpLaunch, mcpLaunch), nil)
	sameDifferences(t, "the added pipeline's create New Factory outcome and MCP sent", differences(viewOf(viaHTTP.create), viewOf(viaMCP.create)), nil)
}

// A stage changed or added on the page, on an agent the machine cannot chat with, is refused with the start's own code.
func TestStartMatrixStageAgentUnavailable(t *testing.T) {
	t.Parallel()
	m := newStartMatrix(t)
	o := stageAPIOutcome(t, m.st, []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode"}, {Kind: "pr", Tool: "opencode"}}, "following", 0)
	o, err := m.st.UpdateGafferOutcomeFor(m.uid, o.ID, o.Revision, func(o *store.GafferOutcome) bool { o.AgentID = m.project.Host; return true })
	if err != nil {
		t.Fatal(err)
	}
	stage := map[string]any{"revision": o.Revision, "worker": map[string]any{"tool": "claude"}}
	path := "/api/v2/gaffer/outcomes/" + o.ID + "/sessions/a/stages"
	if status, _, out := m.do(t, m.cookie, "POST", path+"/1", stage); status != 422 || !strings.Contains(out, "agent_unavailable") || !strings.Contains(out, "The stage was left as it was.") {
		t.Errorf("a stage changed: %d %s", status, out)
	}
	stage["kind"] = "review"
	if status, _, out := m.do(t, m.cookie, "POST", path, stage); status != 422 || !strings.Contains(out, "agent_unavailable") || !strings.Contains(out, "No stage was added.") {
		t.Errorf("a stage added: %d %s", status, out)
	}
}

// The saved crew puts a stage on an agent the machine cannot chat with: every check, start and add says so, in the
// same words, before anything is saved.
func TestStartMatrixCrewAgentUnavailable(t *testing.T) {
	t.Parallel()
	m := newStartMatrix(t)
	body := m.matrixHTTPBody(strings.Repeat("e", 32))
	delete(body["sessions"].([]any)[0].(map[string]any), "stages")
	delete(body["sessions"].([]any)[0].(map[string]any), "criteria")
	status, _, out := m.do(t, m.cookie, "POST", "/api/v2/gaffer/outcomes", body)
	var saved store.GafferOutcome
	if err := json.Unmarshal([]byte(out), &saved); status != 201 || err != nil || saved.ID == "" {
		t.Fatalf("the outcome to add to: %d %s", status, out)
	}
	if _, err := m.srv.s.gafferProviders.SaveCrew(m.uid, store.GafferCrew{Heavy: store.GafferCrewTier{Tool: "claude"}}); err != nil {
		t.Fatal(err)
	}
	stages := []any{map[string]any{"kind": "code", "tier": "heavy"}}
	body["requestId"] = strings.Repeat("d", 32)
	body["sessions"].([]any)[0].(map[string]any)["stages"] = stages
	add := map[string]any{"revision": saved.Revision, "confirmed": true, "sessions": []any{map[string]any{"title": "Docs", "prompt": "Document it. Do not merge.", "stages": stages}}}
	for path, request := range map[string]map[string]any{"/check": body, "": body, "/" + saved.ID + "/sessions": add} {
		if status, _, out := m.do(t, m.cookie, "POST", "/api/v2/gaffer/outcomes"+path, request); status != 422 || !strings.Contains(out, "agent_unavailable") || !strings.Contains(out, "runs on Claude Code (your saved heavy crew)") {
			t.Errorf("%q: %d %s", path, status, out)
		}
	}
	order := strings.Replace(matrixOrder, "crew: heavy=opencode/deep/reviewer\n", "", 1)
	args := map[string]any{"work_order": order, "project_id": m.project.ID, "agent": "opencode"}
	checked, err := m.srv.s.executeMCPFactory(context.Background(), m.write, "reet_check_work_order", args)
	if refusal, _ := checked["start_refusal"].(string); err != nil || checked["would_start"] != false || !strings.Contains(refusal, "runs on Claude Code (your saved heavy crew)") {
		t.Errorf("the MCP check: %v %v", checked["start_refusal"], err)
	}
	args["confirm"], args["request_id"] = true, strings.Repeat("f", 32)
	if _, err := m.srv.s.executeMCPFactory(context.Background(), m.write, "reet_start_outcome", args); err == nil || !strings.Contains(err.Error(), "runs on Claude Code (your saved heavy crew)") {
		t.Errorf("the MCP start: %v", err)
	}
	if _, err := m.srv.s.executeMCPFactory(context.Background(), m.write, "reet_add_pipelines", map[string]any{"outcome_id": saved.ID, "confirm": true, "pipelines": []any{map[string]any{"title": "Docs", "prompt": "Document it. Do not merge.", "stages": []any{"code"}, "tiers": map[string]any{"code": "heavy"}}}}); err == nil || !strings.Contains(err.Error(), "runs on Claude Code (your saved heavy crew)") || !strings.Contains(err.Error(), "Nothing was added.") {
		t.Errorf("the MCP add: %v", err)
	}
	rows, err := m.st.GafferOutcomesFor(m.uid)
	if err != nil || len(rows) != 1 || len(rows[0].Sessions) != len(saved.Sessions) {
		t.Errorf("saved: %+v %v", rows, err)
	}
}

// An agent the machine cannot chat with: the MCP start refuses before saving,
// while New Factory outcome's create saves the outcome and leaves the refusal
// to the launch. The dialog itself only offers the machine's agents.
func TestStartMatrixUnavailableAgent(t *testing.T) {
	t.Parallel()
	m := newStartMatrix(t)
	body := m.matrixHTTPBody(strings.Repeat("e", 32))
	body["tool"] = "claude"
	// New Factory outcome's check and create refuse it before saving, as the MCP start does.
	for _, path := range []string{"/api/v2/gaffer/outcomes/check", "/api/v2/gaffer/outcomes"} {
		if status, _, out := m.do(t, m.cookie, "POST", path, body); status != 422 || !strings.Contains(out, "agent_unavailable") || !strings.Contains(out, "Nothing was started") {
			t.Fatalf("%s for an agent the machine cannot run: %d %s", path, status, out)
		}
	}
	// An outcome whose pipelines each work in a microVM starts from the VM's own image, not this machine, so this
	// machine's report does not refuse it here.
	body["eachInVm"] = true
	if _, _, out := m.do(t, m.cookie, "POST", "/api/v2/gaffer/outcomes/check", body); strings.Contains(out, "agent_unavailable") {
		t.Fatalf("a microVM outcome was judged on the machine's agents: %s", out)
	}
	delete(body, "eachInVm")
	// So is a stage that names one, while the outcome's own agent is fine.
	body["tool"] = "opencode"
	body["sessions"].([]any)[0].(map[string]any)["stages"].([]any)[1].(map[string]any)["tool"] = "codex"
	if status, _, out := m.do(t, m.cookie, "POST", "/api/v2/gaffer/outcomes", body); status != 422 || !strings.Contains(out, "a codex chat") {
		t.Fatalf("a stage on an agent the machine cannot run: %d %s", status, out)
	}
	args := map[string]any{"work_order": matrixOrder, "project_id": m.project.ID, "agent": "claude", "confirm": true, "request_id": strings.Repeat("f", 32)}
	if _, err := m.srv.s.executeMCPFactory(context.Background(), m.write, "reet_start_outcome", args); err == nil || !strings.Contains(err.Error(), "Nothing was started") {
		t.Fatalf("the MCP start: %v", err)
	}
	if rows, _ := m.st.GafferOutcomesFor(m.uid); len(rows) != 0 {
		t.Fatalf("outcomes: %d", len(rows))
	}
}

// Gaffer's tool and the starred default on a repeat: a repeat in the same turn
// answers the session started even when the star changed in between, and an
// effort taken from the star that the agent does not confirm is dropped and
// the start asked for once more. An effort the call named is never dropped.
func TestStartMatrixGafferDefaultsOnRetry(t *testing.T) {
	t.Parallel()
	m := newStartMatrix(t)
	m.starDefault(t)
	args := map[string]any{"machine": m.agent.ID, "agent": "opencode", "where": "machine", "folder": matrixDir, "prompt": matrixPrompt}
	turn := gaffer.WithToolCall(context.Background(), "conversation-1", "turn-1")
	first, err := startAsGafferAndWait(turn, m.srv.s, m.uid, args)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.st.SetModelFavouriteDefaultEffortFor(m.uid, "opencode", "low"); err != nil {
		t.Fatal(err)
	}
	again, err := startAsGafferAndWait(turn, m.srv.s, m.uid, args)
	if err != nil || again["already_started"] != true || again["session"].(map[string]any)["id"] != first["session"].(map[string]any)["id"] {
		t.Fatalf("a repeat after the star changed: %v %v", again, err)
	}
	m.mu.Lock()
	m.reply = func(op terminalproto.Create) terminalproto.Body {
		if op.Effort != "" {
			return terminalproto.Result{Code: terminalproto.ACPUnavailable, Detail: terminalproto.ACPEffortUnconfirmedDetail}
		}
		return terminalproto.SessionChanged{State: terminalproto.Running}
	}
	m.mu.Unlock()
	later := gaffer.WithToolCall(context.Background(), "conversation-1", "turn-2")
	out, err := startAsGafferAndWait(later, m.srv.s, m.uid, args)
	if err != nil {
		t.Fatalf("a start whose starred effort was not confirmed: %v", err)
	}
	if s := out["session"].(map[string]any); s["model"] != matrixModel || s["effort"] != "" {
		t.Fatalf("it started on %v %v, want the starred model and no effort", s["model"], s["effort"])
	}
	if want := []startApplied{{"model", matrixModel, "your starred default"}}; !reflect.DeepEqual(out["applied"], want) {
		t.Fatalf("it says it filled in %v, want %v", out["applied"], want)
	}
	// The same call again answers that session, not a third.
	before := len(m.sent())
	if again, err := startAsGafferAndWait(later, m.srv.s, m.uid, args); err != nil || again["session"].(map[string]any)["id"] != out["session"].(map[string]any)["id"] {
		t.Fatalf("a repeat of the start without the effort: %v %v", again, err)
	}
	if len(m.sent()) != before {
		t.Fatalf("a repeat sent %d more creates", len(m.sent())-before)
	}
	args["effort"] = "high"
	if _, err := startAsGafferAndWait(gaffer.WithToolCall(context.Background(), "conversation-1", "turn-3"), m.srv.s, m.uid, args); err == nil {
		t.Fatal("an effort the call named was dropped")
	}
}

// An MCP start cannot name limits. It takes the ones the person last started
// an outcome with in New Factory outcome, else 12 reviews and 24 hours, and
// its check says which.
func TestStartMatrixMCPTakesThePersonsLastLimits(t *testing.T) {
	t.Parallel()
	m := newStartMatrix(t)
	ctx := context.Background()
	limits := func() map[string]any {
		t.Helper()
		check, err := m.srv.s.executeMCPFactory(ctx, m.write, "reet_check_work_order", map[string]any{"work_order": matrixOrder, "project_id": m.project.ID, "agent": "opencode"})
		if err != nil {
			t.Fatalf("MCP check: %v", err)
		}
		return check["limits"].(map[string]any)
	}
	if got, want := limits(), (map[string]any{"max_reviews": 12, "hours": 24, "from": "reet's default"}); !reflect.DeepEqual(got, want) {
		t.Fatalf("before any outcome: %v, want %v", got, want)
	}
	if status, _, body := m.do(t, m.cookie, "POST", "/api/v2/gaffer/outcomes", m.matrixHTTPBody(strings.Repeat("a", 32))); status != 201 {
		t.Fatalf("HTTP create: %d %s", status, body)
	}
	if got, want := limits(), (map[string]any{"max_reviews": 8, "hours": 12, "from": "your last New Factory outcome"}); !reflect.DeepEqual(got, want) {
		t.Fatalf("after New Factory outcome: %v, want %v", got, want)
	}
	first := mustNewestOutcome(t, m)
	args := map[string]any{"work_order": matrixOrder, "project_id": m.project.ID, "agent": "opencode", "confirm": true, "request_id": strings.Repeat("b", 32)}
	if out, err := m.srv.s.executeMCPFactory(ctx, m.write, "reet_start_outcome", args); err != nil || out["applied"] != true {
		t.Fatalf("MCP start: %v %v", out, err)
	}
	o, err := m.st.GafferOutcomeFor(m.uid, mustNewestOutcome(t, m))
	if err != nil || o.MaxReviews != 8 || o.Hours != 12 {
		t.Fatalf("the MCP outcome saved %d reviews and %d hours, want 8 and 12: %v", o.MaxReviews, o.Hours, err)
	}
	// Pipelines added to an older outcome choose no limits, so they leave the
	// person's last choice as it is.
	if err := m.st.SetFactoryLimitsFor(m.uid, 5, 6); err != nil {
		t.Fatal(err)
	}
	older, err := m.st.GafferOutcomeFor(m.uid, first)
	if err != nil {
		t.Fatal(err)
	}
	status, _, body := m.do(t, m.cookie, "POST", "/api/v2/gaffer/outcomes/"+first+"/sessions", map[string]any{"revision": older.Revision, "confirmed": true,
		"sessions": []any{map[string]any{"title": "Export button", "prompt": "Add the button.", "criteria": []string{"It has a button"},
			"stages": []any{map[string]any{"kind": "code", "tool": "", "model": "", "tier": "standard"}}}}})
	if status != 200 {
		t.Fatalf("HTTP add: %d %s", status, body)
	}
	if got, want := limits(), (map[string]any{"max_reviews": 5, "hours": 6, "from": "your last New Factory outcome"}); !reflect.DeepEqual(got, want) {
		t.Fatalf("after adding to an older outcome: %v, want %v", got, want)
	}
}

func mustNewestOutcome(t *testing.T, m *startMatrix) string {
	t.Helper()
	rows, err := m.st.GafferOutcomesFor(m.uid)
	if err != nil || len(rows) == 0 {
		t.Fatalf("outcomes: %v %v", rows, err)
	}
	return rows[0].ID
}
