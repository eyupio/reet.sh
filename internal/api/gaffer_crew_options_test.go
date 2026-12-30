package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// crewMachine is a project on a machine that runs Claude Code, Codex and
// OpenCode as chats. Claude Code lists 15 models and offers three efforts,
// Codex is reported signed out, and OpenCode has never listed its models.
type crewMachine struct {
	s       *server
	user    store.User
	write   mcpAccess // a connection the owner allowed to choose the crew
	off     mcpAccess // the same connection with the switch off
	project string
	agent   string
}

func newCrewMachine(t *testing.T) crewMachine {
	t.Helper()
	s, user, write, _, _ := factoryMCPPathways(t)
	return crewMachineOn(t, s, user, write)
}

// crewMachineOn gives a controller the project and machine of newCrewMachine.
func crewMachineOn(t *testing.T, s *server, user store.User, write mcpAccess) crewMachine {
	t.Helper()
	caps := launchCaps("claude", "codex", "opencode")
	caps.ACP, caps.ACPHistory, caps.ACPImages, caps.ACPApproval, caps.ShellDir = true, true, true, true, true
	caps.AgentsV2, caps.ACPLiveControls, caps.ACPStartOptions, caps.ACPAgentOptions = true, true, true, true
	agents := []terminalproto.ACPAgent{
		{Tool: "claude", Adapter: "claude-agent-acp", State: "available", MinimumVersion: "1", Options: []terminalproto.ACPAgentOption{{ID: "effort", Category: terminalproto.AgentOptionThoughtLevel, Values: []string{"default", "low", "medium", "high"}}}},
		{Tool: "codex", Adapter: "codex-acp", State: "available", MinimumVersion: "1", Options: []terminalproto.ACPAgentOption{{ID: "reasoning_effort", Category: terminalproto.AgentOptionThoughtLevel, Values: []string{"low", "medium", "high", "xhigh", "max", "ultra"}}}},
		{Tool: "opencode", Adapter: "opencode", State: "available", MinimumVersion: "1.19.5"},
	}
	caps.ACPAgents = &agents
	// Both gated chats are switched on, so Codex is listed even with no sign-in found.
	profile, err := s.st.ProfileFor(user.ID)
	if err != nil {
		t.Fatal(err)
	}
	profile.ChatAgents = map[string]bool{"claude": true, "codex": true}
	if err = s.st.SaveProfileFor(user.ID, profile); err != nil {
		t.Fatal(err)
	}
	machine, _, err := s.st.EnrollSyncAgent(user.ID, "crew-machine", "test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.st.BeginRemoteConnectionFor(user.ID, machine.ID, strings.Repeat("2", 32), caps); err != nil {
		t.Fatal(err)
	}
	project, err := s.st.CreateFolderProjectFor(user.ID, store.FolderProject{Host: machine.ID, Dir: "/work/crew", Name: "crew", IsRepo: true})
	if err != nil {
		t.Fatal(err)
	}
	var models []terminalproto.ModelEntry
	for i := 1; i <= 15; i++ {
		models = append(models, terminalproto.ModelEntry{ID: fmt.Sprintf("model-%02d", i), Provider: "anthropic"})
	}
	if err = s.st.UpsertMachineModelsFor(user.ID, store.MachineModels{AgentID: machine.ID, Tool: "claude", State: store.MachineModelsListed, Models: models, FetchedAt: 1, CheckedAt: 1}); err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{"model-14", "model-03"} {
		if _, _, err = s.st.AddModelFavouriteFor(user.ID, "claude", m); err != nil {
			t.Fatal(err)
		}
	}
	accounts := []terminalproto.AgentAccount{
		{Tool: "claude", State: terminalproto.AccountSignedIn, Method: "subscription", Account: "person@example.test", Plan: "max", LimitsState: terminalproto.AccountLimitsRead, Limits: []terminalproto.AccountLimit{{Kind: "session", Label: "5h", UsedPercent: 40}}, LimitsAt: time.Now().UnixMilli()},
		{Tool: "codex", State: terminalproto.AccountNone, LimitsState: terminalproto.AccountLimitsNotAsked},
	}
	if err = s.st.SaveMachineAccountsFor(user.ID, machine.ID, accounts, time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if _, err = s.st.SetGafferCrewFor(user.ID, store.GafferCrew{
		Heavy:    store.GafferCrewTier{Tool: "opencode", Model: "big", Backup: &store.GafferStageAgent{Tool: "claude"}, More: []store.GafferStageAgent{{Tool: "opencode", Model: "spare"}}},
		Standard: store.GafferCrewTier{Tool: "opencode", Model: "mid"},
	}); err != nil {
		t.Fatal(err)
	}
	on := write
	on.Connection.ChooseCrew = true
	return crewMachine{s: s, user: user, write: on, off: write, project: project.ID, agent: machine.ID}
}

// listOpenCodeModels gives the machine a whole list of one model for OpenCode, the only agent whose list is
// every name it takes, so the only one a model is refused for.
func listOpenCodeModels(t *testing.T, m crewMachine) {
	t.Helper()
	if err := m.s.st.UpsertMachineModelsFor(m.user.ID, store.MachineModels{AgentID: m.agent, Tool: "opencode", State: store.MachineModelsListed, Models: []terminalproto.ModelEntry{{ID: "listed"}}, FetchedAt: 1, CheckedAt: 1}); err != nil {
		t.Fatal(err)
	}
}

func TestCrewOptionsListWhatTheMachineCanRun(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	options, saved, note, err := m.s.crewOptions(m.user.ID, m.project)
	if err != nil {
		t.Fatal(err)
	}
	var tools []string
	by := map[string]crewOption{}
	for _, o := range options {
		tools = append(tools, o.Tool)
		by[o.Tool] = o
	}
	// No sign-in found for Codex does not leave it out: it may be signed in some other way, and a start does not ask.
	slices.Sort(tools)
	if !reflect.DeepEqual(tools, []string{"claude", "codex", "opencode"}) {
		t.Fatalf("agents: %v", tools)
	}
	if !by["codex"].SignInNotFound || by["claude"].SignInNotFound || by["opencode"].SignInNotFound {
		t.Fatalf("sign-in not found: %+v", options)
	}
	claude, opencode := by["claude"], by["opencode"]
	// Favourites first, capped at twelve with the rest counted.
	if claude.Name != "Claude Code" || len(claude.Models) != 12 || claude.MoreModels != 3 || claude.Models[0] != "model-14" || claude.Models[1] != "model-03" || claude.Models[2] != "model-01" || !claude.ModelsListed {
		t.Fatalf("claude: %+v", claude)
	}
	if !reflect.DeepEqual(claude.Efforts, []string{"low", "medium", "high"}) || !claude.EffortsListed {
		t.Fatalf("claude efforts: %+v", claude.Efforts)
	}
	// A machine that has never listed an agent's models: the agent is there, with no models, and the note says so.
	// It names no efforts for it either, which reads as not listed rather than as no effort setting.
	if opencode.ModelsListed || len(opencode.Models) != 0 || opencode.Models == nil || opencode.EffortsListed || len(opencode.Efforts) != 0 {
		t.Fatalf("opencode: %+v", opencode)
	}
	if !strings.Contains(note, "not listed") {
		t.Fatalf("note: %q", note)
	}
	if !reflect.DeepEqual(saved, []string{"standard", "heavy"}) {
		t.Fatalf("saved tiers: %v", saved)
	}
	// Nothing about plan usage or the signed-in account is in them.
	raw, _ := json.Marshal(options)
	var rows []map[string]any
	_ = json.Unmarshal(raw, &rows)
	for _, row := range rows {
		var keys []string
		for k := range row {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		if want := []string{"efforts", "effortsListed", "models", "modelsListed", "modelsPartial", "moreModels", "name", "tool"}; !reflect.DeepEqual(keys, want) {
			t.Fatalf("keys: %v", keys)
		}
	}
	// Codex offers a "max" effort of its own, so the plan is looked for by its key and its sign-in method, not by that word.
	for _, leak := range []string{"person@example.test", "subscription", "plan", "limit", "40"} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("usage or identity in crew options (%q): %s", leak, raw)
		}
	}
}

func TestCrewOptionsOfAMachineThatHasNotAnswered(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	machine, _, err := m.s.st.EnrollSyncAgent(m.user.ID, "silent", "test")
	if err != nil {
		t.Fatal(err)
	}
	project, err := m.s.st.CreateFolderProjectFor(m.user.ID, store.FolderProject{Host: machine.ID, Dir: "/work/silent", Name: "silent"})
	if err != nil {
		t.Fatal(err)
	}
	options, _, note, err := m.s.crewOptions(m.user.ID, project.ID)
	if err != nil || len(options) != 0 || options == nil || !strings.Contains(note, "leave crew out") {
		t.Fatalf("%+v %q %v", options, note, err)
	}
	if _, _, _, err = m.s.crewOptions(m.user.ID, "nope"); err == nil {
		t.Fatal("a project that is not there")
	}
}

func TestCrewOptionsOverMCPAndTheRoute(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	ctx := context.Background()
	out, err := m.s.executeMCPFactory(ctx, m.off, "reet_list_crew_options", map[string]any{"project_id": m.project})
	if err != nil {
		t.Fatal(err)
	}
	agents := out["agents"].([]map[string]any)
	if len(agents) != 3 || agents[0]["tool"] != "claude" || agents[0]["more_models"] != 3 || agents[0]["models_listed"] != true || !reflect.DeepEqual(out["saved_tiers"], []string{"standard", "heavy"}) {
		t.Fatalf("answer: %v", out)
	}
	// An agent with no sign-in found says so, over MCP only, and the answer says what that does and does not mean.
	flagged := 0
	for _, a := range agents {
		if a["sign_in_not_found"] == true {
			flagged++
			if a["tool"] != "codex" {
				t.Fatalf("flagged: %v", a)
			}
		}
	}
	if flagged != 1 || !strings.Contains(out["note"].(string), "no sign-in was found") {
		t.Fatalf("sign-in not found: %v", out)
	}
	if !mcpFactoryReads["reet_list_crew_options"] || gafferToolReturnsSessionText("reet_list_crew_options") {
		t.Fatal("crew options are a Factory read with no session text")
	}
	viewer := mcpAccess{User: store.User{ID: m.user.ID, Role: "viewer"}, Connection: store.MCPConnection{ID: 3, Name: "viewer", Scope: "write"}}
	if _, err := m.s.executeMCPFactory(ctx, viewer, "reet_list_crew_options", map[string]any{"project_id": m.project}); err == nil {
		t.Fatal("a viewer read crew options")
	}
	if _, err := m.s.executeMCPFactory(ctx, m.off, "reet_list_crew_options", map[string]any{"project_id": "nope"}); err == nil || !strings.Contains(err.Error(), "reet_list_factory_projects") {
		t.Fatalf("missing project: %v", err)
	}
}

func TestCrewOptionsRoute(t *testing.T) {
	t.Parallel()
	s, srv, owner, user := factoryMCPServer(t)
	machine, _, err := s.st.EnrollSyncAgent(user.ID, "m", "test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.st.BeginRemoteConnectionFor(user.ID, machine.ID, strings.Repeat("3", 32), terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "test", TerminalEnabled: true, TerminalControl: true, Readiness: terminalproto.Ready, ACP: true}); err != nil {
		t.Fatal(err)
	}
	project, err := s.st.CreateFolderProjectFor(user.ID, store.FolderProject{Host: machine.ID, Dir: "/work/x", Name: "x"})
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/v2/gaffer/crew-options?project=" + project.ID
	code, body := gafferClient(t, owner, srv, "GET", path, "")
	var got struct {
		Agents     []crewOption `json:"agents"`
		SavedTiers []string     `json:"savedTiers"`
		Note       *string      `json:"note"`
	}
	if code != 200 || json.Unmarshal([]byte(body), &got) != nil || len(got.Agents) != 1 || got.Agents[0].Tool != "opencode" || got.SavedTiers == nil || got.Note == nil {
		t.Fatalf("%d %s", code, body)
	}
	if code, _ := gafferClient(t, owner, srv, "GET", "/api/v2/gaffer/crew-options?project=nope", ""); code != 404 {
		t.Fatalf("missing project: %d", code)
	}
	if code, _ := gafferClient(t, &http.Client{}, srv, "GET", path, ""); code != 401 {
		t.Fatalf("signed out: %d", code)
	}
	password, _ := auth.HashPassword("long-enough-password")
	v, err := s.st.CreateUser("viewer-crew@example.test", "viewer", "viewer", password)
	if err != nil {
		t.Fatal(err)
	}
	viewer := &http.Client{Jar: mustJar(t)}
	if code, _ := gafferClient(t, viewer, srv, "POST", "/api/v2/auth/sign-in", `{"email":"`+v.Email+`","password":"long-enough-password"}`); code != 200 {
		t.Fatal(code)
	}
	if code, _ := gafferClient(t, viewer, srv, "GET", path, ""); code != 403 {
		t.Fatalf("viewer: %d", code)
	}
}

func crewOrder(header string) string {
	return mcpWorkOrder("objective: Ship CSV export.\n"+header, "## Pipeline: Export API\nstages: code, review, test\ntiers: code=heavy (parses input), review=standard, test=light\n\nAdd the export.\n")
}

func crewStart(m crewMachine, access mcpAccess, header string) (map[string]any, error) {
	return m.s.executeMCPFactory(context.Background(), access, "reet_start_outcome", map[string]any{"work_order": crewOrder(header), "project_id": m.project, "agent": "opencode", "confirm": true, "request_id": startRequest()})
}

func crewOutcomes(t *testing.T, m crewMachine) []store.GafferOutcome {
	t.Helper()
	rows, err := m.s.st.GafferOutcomesFor(m.user.ID)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// With the switch off, a start is as it was, and the note adds one sentence.
func TestMCPCrewIsNotAppliedWithTheSwitchOff(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	out, err := crewStart(m, m.off, "crew: heavy=claude/model-02/high\n")
	if err != nil {
		t.Fatal(err)
	}
	if out["note"] != workOrderCrewNote+" "+workOrderCrewAllowNote+" "+mcpOutcomeMore {
		t.Fatalf("note: %q", out["note"])
	}
	o, _ := m.s.st.GafferOutcomeFor(m.user.ID, crewOutcomes(t, m)[0].ID)
	if code := o.Sessions[0].Stages[0]; code.Tool != "opencode" || code.Model != "big" || !code.FromCrew {
		t.Fatalf("code stage: %+v", code)
	}
	// The check without project_id says the same, and carries no crew answer.
	check, err := m.s.executeMCPFactory(context.Background(), m.off, "reet_check_work_order", map[string]any{"work_order": mcpWorkOrder("objective: x\ncrew: heavy=claude\n", mcpOrderBody)})
	if err != nil || check["note"] != workOrderCrewNote+" "+workOrderCrewAllowNote+" "+mcpDeliveryNote || check["crew"] != nil {
		t.Fatalf("check: %v %v", check, err)
	}
	// Gaffer's own tools and Browser WebMCP have no switch, so they are not told to ask for it.
	for _, kind := range []string{"gaffer", "browser"} {
		own := m.off
		own.Connection = store.MCPConnection{Kind: kind, Scope: "write", Name: kind}
		check, err := m.s.executeMCPFactory(context.Background(), own, "reet_check_work_order", map[string]any{"work_order": mcpWorkOrder("objective: x\ncrew: heavy=claude\n", mcpOrderBody)})
		if err != nil || check["note"] != workOrderCrewNote+" "+mcpDeliveryNote {
			t.Fatalf("%s check: %v %v", kind, check, err)
		}
		started, err := m.s.executeMCPFactory(context.Background(), own, "reet_start_outcome", map[string]any{"work_order": mcpWorkOrder("objective: Own "+kind+".\ncrew: heavy=claude\n", mcpOrderBody), "project_id": m.project, "agent": "opencode", "confirm": true, "request_id": startRequest()})
		if err != nil || started["note"] != mcpDeliveryNote+" "+workOrderCrewNote+" "+mcpOutcomeMore {
			t.Fatalf("%s start: %v %v", kind, started, err)
		}
	}
	// An add takes no crew either way; with the switch off it is ignored as before.
	add, err := m.s.executeMCPFactory(context.Background(), m.off, "reet_add_pipelines", map[string]any{"outcome_id": o.ID, "confirm": true, "work_order": mcpWorkOrder("objective: More.\ncrew: heavy=claude\n", "## Pipeline: More\n\nDo more.\n")})
	if err != nil || add["note"] != workOrderCrewNote+" "+mcpOutcomeMore {
		t.Fatalf("add: %v %v", add, err)
	}
}

func TestMCPCrewIsAppliedWithTheSwitchOn(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	before, _ := m.s.st.GafferCrewFor(m.user.ID)
	out, err := crewStart(m, m.write, "crew: heavy=claude/model-02/high > opencode/x, light=claude\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out["note"].(string), "applied") || strings.Contains(out["note"].(string), workOrderCrewNote) {
		t.Fatalf("note: %v", out["note"])
	}
	o, _ := m.s.st.GafferOutcomeFor(m.user.ID, crewOutcomes(t, m)[0].ID)
	if o.Yolo || o.Trust || o.Sessions[0].AutoMerge {
		t.Fatalf("an MCP start gained YOLO, trust or auto-merge: %+v", o)
	}
	code, review, test := o.Sessions[0].Stages[0], o.Sessions[0].Stages[1], o.Sessions[0].Stages[2]
	// The heavy tier is the work order's, with its own backups and reason.
	if code.Tool != "claude" || code.Model != "model-02" || code.Effort != "high" || code.FromCrew || code.TierWhy != "parses input" || code.TierWhyFrom != gaffer.TierWhyFromWorkOrder ||
		!reflect.DeepEqual(code.Backup, &store.GafferStageAgent{Tool: "opencode", Model: "x"}) || len(code.More) != 0 {
		t.Fatalf("code stage: %+v", code)
	}
	// A tier the order does not name keeps the saved crew.
	if review.Tool != "opencode" || review.Model != "mid" || !review.FromCrew {
		t.Fatalf("review stage: %+v", review)
	}
	// A suggested tier with no backups named keeps the saved ones, here none.
	if test.Tool != "claude" || test.Backup != nil {
		t.Fatalf("test stage: %+v", test)
	}
	after, _ := m.s.st.GafferCrewFor(m.user.ID)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("the saved crew changed: %+v", after)
	}
	events, _ := m.s.st.ListEventsFor(m.user.ID, 20, "")
	found := false
	for _, e := range events {
		found = found || e.Action == "mcp-factory-control" && strings.Contains(e.Detail, `"connection":"manager"`) && strings.Contains(e.Detail, `"chose_crew":true`)
	}
	if !found {
		t.Fatalf("no Activity event names the connection and the crew: %+v", events)
	}
}

// verifyOrder is a work order with default stages. A pipeline with criteria
// is given its verify stage after the crew is applied, so it must still take
// the crew of its tier like any other stage.
func verifyOrder(header string, criteria bool) string {
	body := "## Pipeline: Export API\n\nAdd the export.\n"
	if criteria {
		body += "\n### Criteria\n- It exports CSV\n- It is tested\n"
	}
	return mcpWorkOrder("objective: Ship CSV export.\n"+header, body)
}

// verifyOf checks the order, starts it, and returns the verify stages the
// outcome saved and the ones the check planned.
func verifyOf(t *testing.T, m crewMachine, order string) (saved []store.GafferOutcomeStage, planned []map[string]any) {
	t.Helper()
	ctx := context.Background()
	check, err := m.s.executeMCPFactory(ctx, m.write, "reet_check_work_order", map[string]any{"work_order": order, "project_id": m.project, "agent": "opencode"})
	if err != nil || check["would_start"] != true {
		t.Fatalf("check: %v %v", check, err)
	}
	for _, st := range check["plan"].([]map[string]any)[0]["stages"].([]map[string]any) {
		if st["kind"] == "verify" {
			planned = append(planned, st)
		}
	}
	if _, err = m.s.executeMCPFactory(ctx, m.write, "reet_start_outcome", map[string]any{"work_order": order, "project_id": m.project, "agent": "opencode", "confirm": true, "request_id": startRequest()}); err != nil {
		t.Fatal(err)
	}
	o, _ := m.s.st.GafferOutcomeFor(m.user.ID, crewOutcomes(t, m)[0].ID)
	for _, st := range o.Sessions[0].Stages {
		if st.Kind == "verify" {
			saved = append(saved, st)
		}
	}
	return saved, planned
}

// A work order that names the heavy tier gives it to the verify stage too,
// whether the check plans it or a start saves it.
func TestMCPCrewReachesTheVerifyStage(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	saved, planned := verifyOf(t, m, verifyOrder("crew: heavy=claude/model-02/high\n", true))
	if len(saved) != 1 || saved[0].Tool != "claude" || saved[0].Model != "model-02" || saved[0].Effort != "high" || saved[0].FromCrew {
		t.Fatalf("saved verify stage: %+v", saved)
	}
	if len(planned) != 1 || planned[0]["agent"] != "claude" || planned[0]["model"] != "model-02" || planned[0]["effort"] != "high" {
		t.Fatalf("planned verify stage: %+v", planned)
	}
}

// With no crew line, the verify stage takes the saved crew's heavy tier.
func TestMCPVerifyStageKeepsTheSavedCrewWithNoCrewLine(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	saved, planned := verifyOf(t, m, verifyOrder("", true))
	if len(saved) != 1 || saved[0].Tool != "opencode" || saved[0].Model != "big" || !saved[0].FromCrew {
		t.Fatalf("saved verify stage: %+v", saved)
	}
	if len(planned) != 1 || planned[0]["agent"] != "opencode" || planned[0]["model"] != "big" {
		t.Fatalf("planned verify stage: %+v", planned)
	}
}

// A work order with no criteria has no verify stage, crew or not.
func TestMCPNoVerifyStageWithoutCriteria(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	saved, planned := verifyOf(t, m, verifyOrder("crew: standard=claude/model-02/high\n", false))
	if len(saved) != 0 || len(planned) != 0 {
		t.Fatalf("verify stages: %+v %+v", saved, planned)
	}
}

// A suggested tier keeps the saved backups for it, except one that is the
// suggested first choice itself.
func TestMCPCrewKeepsTheSavedBackups(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	if _, err := crewStart(m, m.write, "crew: heavy=claude\n"); err != nil {
		t.Fatal(err)
	}
	o, _ := m.s.st.GafferOutcomeFor(m.user.ID, crewOutcomes(t, m)[0].ID)
	code := o.Sessions[0].Stages[0]
	if code.Tool != "claude" || !reflect.DeepEqual(code.Backup, &store.GafferStageAgent{Tool: "opencode", Model: "spare"}) || len(code.More) != 0 {
		t.Fatalf("code stage: %+v", code)
	}
}

// An agent the machine names no efforts for takes an effort over MCP: it is
// checked when the stage starts, never refused here on an empty list.
func TestMCPCrewTakesAnEffortWhereNoneIsListed(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	if _, err := crewStart(m, m.write, "crew: heavy=opencode/x/high\n"); err != nil {
		t.Fatal(err)
	}
}

// An effort only a chat agent offers, such as Codex's ultra, is read as the
// effort of a crew member and applied over MCP when the machine lists it.
func TestMCPCrewAppliesAnEffortOnlyAChatAgentOffers(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	accounts := []terminalproto.AgentAccount{{Tool: "codex", State: terminalproto.AccountSignedIn, Method: "subscription", LimitsState: terminalproto.AccountLimitsNotAsked}}
	if err := m.s.st.SaveMachineAccountsFor(m.user.ID, m.agent, accounts, time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if _, err := crewStart(m, m.write, "crew: heavy=codex/gpt-5/ultra\n"); err != nil {
		t.Fatal(err)
	}
	o, _ := m.s.st.GafferOutcomeFor(m.user.ID, crewOutcomes(t, m)[0].ID)
	if code := o.Sessions[0].Stages[0]; code.Tool != "codex" || code.Model != "gpt-5" || code.Effort != "ultra" {
		t.Fatalf("code stage: %+v", code)
	}
}

// A model with slashes is checked whole against the machine's list, and a
// partial list refuses nothing it does not hold, and says it is partial.
func TestMCPCrewChecksModelsWithSlashes(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	list := []terminalproto.ModelEntry{{ID: "anthropic/claude-sonnet-4-5", Provider: "anthropic"}}
	if err := m.s.st.UpsertMachineModelsFor(m.user.ID, store.MachineModels{AgentID: m.agent, Tool: "opencode", State: store.MachineModelsListed, Models: list, FetchedAt: 1, CheckedAt: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := crewStart(m, m.write, "crew: heavy=opencode/anthropic/claude-sonnet-4-5/high\n"); err != nil {
		t.Fatalf("a listed slashed model: %v", err)
	}
	_, err := crewStart(m, m.write, "crew: heavy=claude > opencode/anthropic/claude-opus-9\n")
	if err == nil || !strings.Contains(err.Error(), "The model anthropic/claude-opus-9 for backup 1 of the heavy tier") || !strings.Contains(err.Error(), "anthropic/claude-sonnet-4-5") {
		t.Fatalf("an unlisted slashed model: %v", err)
	}
	if err := m.s.st.UpsertMachineModelsFor(m.user.ID, store.MachineModels{AgentID: m.agent, Tool: "opencode", State: store.MachineModelsListed, Models: list, More: true, FetchedAt: 2, CheckedAt: 2}); err != nil {
		t.Fatal(err)
	}
	if _, err := crewStart(m, m.write, "crew: heavy=opencode/anthropic/claude-opus-9\n"); err != nil {
		t.Fatalf("a model a partial list does not hold: %v", err)
	}
	options, _, note, err := m.s.crewOptions(m.user.ID, m.project)
	at := slices.IndexFunc(options, func(o crewOption) bool { return o.Tool == "opencode" })
	if err != nil || at < 0 || !options[at].ModelsPartial || !strings.Contains(note, "partial") {
		t.Fatalf("partial list: %+v %q %v", options, note, err)
	}
}

func TestMCPCrewRefusals(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	listOpenCodeModels(t, m)
	for _, tc := range []struct{ name, crew, want string }{
		{"not on the machine", "heavy=cline", "Cline"},
		{"not on the machine, as a backup", "heavy=claude > cline", "Cline"},
		{"model not listed", "heavy=opencode/model-99", "model-99"},
		{"effort not offered", "heavy=claude/model-01/max", "max"},
	} {
		_, err := crewStart(m, m.write, "crew: "+tc.crew+"\n")
		if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "Nothing was started.") {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	if n := len(crewOutcomes(t, m)); n != 0 {
		t.Fatalf("a refusal started %d outcomes", n)
	}
	// The refusal says what to choose from.
	_, err := crewStart(m, m.write, "crew: heavy=claude/model-02/max\n")
	if err == nil || !strings.Contains(err.Error(), "low, medium, high") {
		t.Fatalf("efforts to choose from: %v", err)
	}
	_, err = crewStart(m, m.write, "crew: heavy=cline/x/ultra\n")
	if err == nil || !strings.Contains(err.Error(), "Claude Code (claude), Codex (codex), OpenCode (opencode)") {
		t.Fatalf("agents to choose from: %v", err)
	}
}

// Claude Code takes an alias its list does not hold: the list is partial, refuses nothing, and leaves a starred
// alias on offer. A list a failed read left behind is treated the same.
func TestMCPCrewTakesANameTheAgentsListDoesNotHold(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	if _, _, err := m.s.st.AddModelFavouriteFor(m.user.ID, "claude", "opus"); err != nil {
		t.Fatal(err)
	}
	listOpenCodeModels(t, m)
	if err := m.s.st.UpsertMachineModelsFor(m.user.ID, store.MachineModels{AgentID: m.agent, Tool: "opencode", State: store.MachineModelsFailed, Reason: terminalproto.ModelsTimedOut, CheckedAt: 2}); err != nil {
		t.Fatal(err)
	}
	options, _, note, err := m.s.crewOptions(m.user.ID, m.project)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range options {
		if o.Tool == "claude" && (!o.ModelsListed || !o.ModelsPartial || !slices.Contains(o.Models, "opus") || slices.Contains(o.all, "opus") || !strings.Contains(note, "partial")) {
			t.Fatalf("claude: %+v %q", o, note)
		}
		if o.Tool == "opencode" && (!o.ModelsListed || !o.ModelsPartial || !reflect.DeepEqual(o.Models, []string{"listed"})) {
			t.Fatalf("opencode: %+v", o)
		}
	}
	if _, err := crewStart(m, m.write, "crew: heavy=claude/opus/high > opencode/unlisted\n"); err != nil {
		t.Fatal(err)
	}
}

// A model named for an agent whose models were never listed is not refused
// for being unknown: there is no list to check it against.
func TestMCPCrewTakesAModelWhereNoListIsKept(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	if _, err := crewStart(m, m.write, "crew: heavy=opencode/anything\n"); err != nil {
		t.Fatal(err)
	}
	o, _ := m.s.st.GafferOutcomeFor(m.user.ID, crewOutcomes(t, m)[0].ID)
	if code := o.Sessions[0].Stages[0]; code.Tool != "opencode" || code.Model != "anything" {
		t.Fatalf("code stage: %+v", code)
	}
}

func TestMCPAddPipelinesRefusesACrewWithTheSwitchOn(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	if _, err := crewStart(m, m.write, ""); err != nil {
		t.Fatal(err)
	}
	o := crewOutcomes(t, m)[0]
	_, err := m.s.executeMCPFactory(context.Background(), m.write, "reet_add_pipelines", map[string]any{"outcome_id": o.ID, "confirm": true, "work_order": mcpWorkOrder("objective: More.\ncrew: heavy=claude\n", mcpOrderBody)})
	if err == nil || !strings.Contains(err.Error(), "tiers:") {
		t.Fatalf("add: %v", err)
	}
	after, _ := m.s.st.GafferOutcomeFor(m.user.ID, o.ID)
	if len(after.Sessions) != 1 {
		t.Fatalf("pipelines were added: %d", len(after.Sessions))
	}
	// Continuing with a crew is refused by the parser, as on paste.
	_, err = m.s.executeMCPFactory(context.Background(), m.write, "reet_add_pipelines", map[string]any{"outcome_id": o.ID, "confirm": true, "work_order": mcpWorkOrder("continues: "+o.ID+"\ncrew: heavy=claude\n", mcpOrderBody)})
	if err == nil || !strings.Contains(err.Error(), "tiers:") {
		t.Fatalf("continues: %v", err)
	}
}

func TestMCPCheckValidatesTheCrewForAProject(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	ctx := context.Background()
	check := func(access mcpAccess, crew string) map[string]any {
		t.Helper()
		out, err := m.s.executeMCPFactory(ctx, access, "reet_check_work_order", map[string]any{"work_order": mcpWorkOrder("objective: x\ncrew: "+crew+"\n", mcpOrderBody), "project_id": m.project})
		if err != nil || out["ok"] != true {
			t.Fatalf("check: %v %v", out, err)
		}
		return out["crew"].(map[string]any)
	}
	if got := check(m.write, "heavy=claude/model-01/high"); got["allowed"] != true || len(got["problems"].([]string)) != 0 {
		t.Fatalf("good crew: %v", got)
	}
	if got := check(m.off, "heavy=cline"); got["allowed"] != false || len(got["problems"].([]string)) != 1 || !strings.Contains(got["problems"].([]string)[0], "Cline") {
		t.Fatalf("not on the machine: %v", got)
	}
	if got := check(m.write, "heavy=codex"); len(got["problems"].([]string)) != 0 {
		t.Fatalf("no sign-in found is not a problem: %v", got)
	}
	if got := check(m.write, "heavy=claude/model-99/max > cline"); len(got["problems"].([]string)) != 2 {
		t.Fatalf("two problems: %v", got)
	}
	_ = gaffer.MaxWorkOrderBackups
}

// The permission is given from a signed-in browser, as the merge switch is,
// and a read-only connection does not keep it.
func TestMCPCrewChoiceIsSetOnlyFromASignedInBrowser(t *testing.T) {
	t.Parallel()
	s, srv, owner, _ := factoryMCPServer(t)
	token, id := mcpManual(t, owner, srv, "write")
	path := fmt.Sprintf("/api/v2/mcp/connections/%d", id)
	listed := func() (crew, merges bool) {
		t.Helper()
		for _, entry := range mcpJSON(t, owner, srv, "GET", "/api/v2/mcp", nil, 200)["connections"].([]any) {
			if c := entry.(map[string]any); int64(c["id"].(float64)) == id {
				return c["chooseCrew"].(bool), c["approveMerges"].(bool)
			}
		}
		t.Fatalf("connection %d is not listed", id)
		return
	}
	if crew, _ := listed(); crew {
		t.Fatal("a new connection may choose the crew")
	}
	if status, _ := doClient(t, http.DefaultClient, srv, "PATCH", "/api/v2/mcp", `{"factory":{"chooseCrew":true}}`, "Content-Type", "application/json", "Authorization", "Bearer "+token); status != 401 && status != 403 {
		t.Fatalf("the token changed its own permission: %d", status)
	}
	mcpJSON(t, owner, srv, "PATCH", "/api/v2/mcp", map[string]any{"factory": map[string]any{"chooseCrew": true}}, 200)
	if crew, merges := listed(); !crew || merges {
		t.Fatalf("saved: crew %v merges %v", crew, merges)
	}
	_, c, ok, err := s.st.MCPUser(auth.HashToken(token), time.Now().UnixMilli())
	if err != nil || !ok || !c.ChooseCrew {
		t.Fatalf("credential: %+v %v %v", c, ok, err)
	}
	mcpJSON(t, owner, srv, "PATCH", path, map[string]any{"scope": "read"}, 200)
	if crew, _ := listed(); crew {
		t.Fatal("a read-only connection holds the permission")
	}
}

// An agent the machine found no sign-in for is still offered, and a work order
// may name it: the sign-in may be an API key, which the machine's files do not
// show, and a start does not ask. The stage runs on it as the order said.
func TestMCPCrewTakesAnAgentWithNoSignInFound(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	if _, err := crewStart(m, m.write, "crew: heavy=codex/gpt-5/high\n"); err != nil {
		t.Fatal(err)
	}
	o, _ := m.s.st.GafferOutcomeFor(m.user.ID, crewOutcomes(t, m)[0].ID)
	if code := o.Sessions[0].Stages[0]; code.Tool != "codex" || code.Model != "gpt-5" || code.Effort != "high" {
		t.Fatalf("code stage: %+v", code)
	}
}

// A machine that finds no sign-in for Claude Code or OpenCode, as one that
// signs them in by API key does, still offers both. The note says what that
// means once, not once for each agent.
func TestCrewOptionsOfferAgentsTheMachineFoundNoSignInFor(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	var accounts []terminalproto.AgentAccount
	for _, tool := range []string{"claude", "codex", "opencode"} {
		accounts = append(accounts, terminalproto.AgentAccount{Tool: tool, State: terminalproto.AccountNone, LimitsState: terminalproto.AccountLimitsNotAsked})
	}
	if err := m.s.st.SaveMachineAccountsFor(m.user.ID, m.agent, accounts, time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	out, err := m.s.executeMCPFactory(context.Background(), m.off, "reet_list_crew_options", map[string]any{"project_id": m.project})
	if err != nil {
		t.Fatal(err)
	}
	var tools []string
	for _, a := range out["agents"].([]map[string]any) {
		if a["sign_in_not_found"] != true {
			t.Fatalf("not flagged: %v", a)
		}
		tools = append(tools, a["tool"].(string))
	}
	slices.Sort(tools)
	if !reflect.DeepEqual(tools, []string{"claude", "codex", "opencode"}) || strings.Count(out["note"].(string), "no sign-in was found") != 1 {
		t.Fatalf("agents %v note %q", tools, out["note"])
	}
}

// A model whose last slash part is not an effort the agent offers is read whole,
// and the check says so with the line. It is advice only: the order still reads,
// the crew has no problem, the dry run would start, and a start goes ahead as written.
func TestMCPCheckNotesAModelThatEndsInAMistypedEffort(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	check := func(crew string) map[string]any {
		t.Helper()
		out, err := m.s.executeMCPFactory(context.Background(), m.write, "reet_check_work_order", map[string]any{"work_order": crewOrder("crew: " + crew + "\n"), "project_id": m.project, "agent": "opencode"})
		if err != nil || out["ok"] != true || out["would_start"] != true {
			t.Fatalf("check %q: %v %v", crew, out, err)
		}
		if p := out["problems"].([]gaffer.WorkOrderProblem); len(p) != 0 || len(out["crew"].(map[string]any)["problems"].([]string)) != 0 {
			t.Fatalf("a note became a problem for %q: %v", crew, out)
		}
		return out
	}
	note := func(out map[string]any) string { s, _ := out["note"].(string); return s }
	const tail = " If you meant one, correct it; the start still goes ahead as written."
	got := note(check("heavy=codex/gpt-6.1-sol/extreme"))
	if want := "Line 4, heavy: “extreme” was read as part of the model name “gpt-6.1-sol/extreme”, not as an effort. Codex offers these efforts: low, medium, high, xhigh, max, ultra." + tail; !strings.Contains(got, want) {
		t.Fatalf("note: %q", got)
	}
	// A backup is named as one.
	got = note(check("heavy=claude > codex/gpt-6.1-sol/extreme"))
	if want := "Line 4, heavy backup 1: “extreme” was read as part of the model name “gpt-6.1-sol/extreme”, not as an effort. Codex offers"; !strings.Contains(got, want) {
		t.Fatalf("backup note: %q", got)
	}
	// An effort the agent offers, a model with no slash, and OpenCode's provider/model say nothing.
	for _, crew := range []string{"heavy=codex/gpt-6.1-sol/high", "heavy=codex/gpt-6.1-sol", "heavy=claude/model-01/high", "heavy=opencode/anthropic/claude-sonnet-4-5", "heavy=opencode/anthropic/claude-sonnet-4-5/high"} {
		if got := note(check(crew)); strings.Contains(got, "was read as part of the model name") {
			t.Fatalf("%s was noted: %q", crew, got)
		}
	}
	// A start of the same order is not refused, and runs on the model as written.
	if _, err := crewStart(m, m.write, "crew: heavy=codex/gpt-6.1-sol/extreme\n"); err != nil {
		t.Fatalf("a start was refused over a note: %v", err)
	}
	o, _ := m.s.st.GafferOutcomeFor(m.user.ID, crewOutcomes(t, m)[0].ID)
	if code := o.Sessions[0].Stages[0]; code.Tool != "codex" || code.Model != "gpt-6.1-sol/extreme" || code.Effort != "" {
		t.Fatalf("code stage: %+v", code)
	}
}

// Which entries are noted is decided by what the machine lists, so an agent that
// lists no efforts is never noted, and neither are OpenCode and Cline, whose
// models hold slashes as a matter of course.
func TestCrewNotesOnlyWhereEffortsAreListedAndSlashesAreNotNormal(t *testing.T) {
	t.Parallel()
	listed := func(tool string, efforts ...string) crewOption {
		return crewOption{Tool: tool, Name: terminalproto.ToolName(tool), Efforts: efforts, EffortsListed: len(efforts) > 0}
	}
	crew := func(tool, model string) map[string]gaffer.WorkOrderMember {
		return map[string]gaffer.WorkOrderMember{"light": {Tool: tool, Model: model}}
	}
	for name, c := range map[string]struct {
		options []crewOption
		crew    map[string]gaffer.WorkOrderMember
		want    int
	}{
		"efforts listed":                   {[]crewOption{listed("claude", "low", "high")}, crew("claude", "opus/extreme"), 1},
		"efforts not listed":               {[]crewOption{listed("claude")}, crew("claude", "opus/extreme"), 0},
		"OpenCode, efforts listed":         {[]crewOption{listed("opencode", "low", "high")}, crew("opencode", "anthropic/claude-sonnet-4-5"), 0},
		"Cline, efforts listed":            {[]crewOption{listed("cline", "low", "high")}, crew("cline", "cline-pass/deepseek-v4"), 0},
		"no slash in the model":            {[]crewOption{listed("claude", "low", "high")}, crew("claude", "opus"), 0},
		"last part is an offered effort":   {[]crewOption{listed("claude", "low", "high")}, crew("claude", "opus/high"), 0},
		"a model the machine's list holds": {[]crewOption{{Tool: "claude", Name: "Claude Code", Efforts: []string{"low"}, EffortsListed: true, ModelsListed: true, all: []string{"vendor/odd"}}}, crew("claude", "vendor/odd"), 0},
		"an agent the machine cannot run":  {[]crewOption{listed("claude", "low")}, crew("codex", "gpt/extreme"), 0},
	} {
		if got := crewNotes(c.crew, c.options, 4); len(got) != c.want {
			t.Errorf("%s: %d notes, want %d: %v", name, len(got), c.want, got)
		}
	}
}

// The paste check says it too, in its notes, when the order names the project.
func TestWorkOrderCheckRouteNotesAModelThatEndsInAMistypedEffort(t *testing.T) {
	t.Parallel()
	s, srv, owner, user := factoryMCPServer(t)
	crewMachineOn(t, s, user, mcpAccess{User: user, Connection: store.MCPConnection{ID: 2, Name: "manager", Scope: "write"}})
	code, answer, body := checkWorkOrder(t, owner, srv, workOrderText("project: crew\ncrew: standard=codex/gpt-6.1-sol/extreme\n"))
	want := "Line 5, standard: “extreme” was read as part of the model name “gpt-6.1-sol/extreme”, not as an effort. Codex offers these efforts: low, medium, high, xhigh, max, ultra. If you meant one, correct it; the start still goes ahead as written."
	if code != 200 || answer.Order == nil || len(answer.Problems) != 0 || !slices.Contains(answer.Notes, want) {
		t.Fatalf("%d %s", code, body)
	}
	_, answer, body = checkWorkOrder(t, owner, srv, workOrderText("project: crew\ncrew: standard=codex/gpt-6.1-sol/high\n"))
	if answer.Order == nil || len(answer.Notes) != 0 {
		t.Fatalf("a valid effort was noted: %s", body)
	}
}

// An effort named for an agent that lists none is advice, not a problem: nothing can say it is wrong,
// and the stage starts on the nearest level the agent offers.
func TestCrewNotesAnEffortForAnAgentThatListsNone(t *testing.T) {
	t.Parallel()
	none := crewOption{Tool: "opencode", Name: "OpenCode"}
	crew := map[string]gaffer.WorkOrderMember{"heavy": {Tool: "opencode", Model: "opencode/big-pickle", Effort: "ultra"}}
	got := crewNotes(crew, []crewOption{none}, 4)
	want := "Line 4, heavy: OpenCode lists no efforts on this machine, so “ultra” is not checked. The stage starts on the nearest level the agent offers, or on its own default."
	if len(got) != 1 || got[0] != want {
		t.Fatalf("notes: %q", got)
	}
	// No effort, or an effort the agent lists, says nothing.
	crew["heavy"] = gaffer.WorkOrderMember{Tool: "opencode", Model: "opencode/big-pickle"}
	if got := crewNotes(crew, []crewOption{none}, 4); len(got) != 0 {
		t.Fatalf("no effort was noted: %q", got)
	}
	listed := crewOption{Tool: "opencode", Name: "OpenCode", Efforts: []string{"low"}, EffortsListed: true}
	crew["heavy"] = gaffer.WorkOrderMember{Tool: "opencode", Model: "opencode/big-pickle", Effort: "low"}
	if got := crewNotes(crew, []crewOption{listed}, 4); len(got) != 0 {
		t.Fatalf("a listed effort was noted: %q", got)
	}
}

// listClaudeEfforts gives Claude Code's models levels of their own: one takes more than the agent's chat describes,
// one fewer, one none and one the same as the agent. The rest say nothing.
func listClaudeEfforts(t *testing.T, m crewMachine) {
	t.Helper()
	models := []terminalproto.ModelEntry{
		{ID: "more", Provider: "anthropic", Efforts: []string{"low", "medium", "high", "xhigh"}},
		{ID: "fewer", Provider: "anthropic", Efforts: []string{"low"}},
		{ID: "none", Provider: "anthropic", Efforts: []string{}},
		{ID: "same", Provider: "anthropic", Efforts: []string{"low", "medium", "high"}},
	}
	for i := 1; i <= 15; i++ {
		models = append(models, terminalproto.ModelEntry{ID: fmt.Sprintf("model-%02d", i), Provider: "anthropic"})
	}
	if err := m.s.st.UpsertMachineModelsFor(m.user.ID, store.MachineModels{AgentID: m.agent, Tool: "claude", State: store.MachineModelsListed, Models: models, FetchedAt: 1, CheckedAt: 1}); err != nil {
		t.Fatal(err)
	}
}

// A model's own levels are given where they differ from the agent's, to a client and to the page's prompt alike.
func TestCrewOptionsGiveEachModelsOwnEfforts(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	listClaudeEfforts(t, m)
	options, _, _, err := m.s.crewOptions(m.user.ID, m.project)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{"more": {"low", "medium", "high", "xhigh"}, "fewer": {"low"}, "none": {}}
	if !reflect.DeepEqual(options[0].ModelEfforts, want) {
		t.Fatalf("model efforts: %+v", options[0].ModelEfforts)
	}
	out, err := m.s.executeMCPFactory(context.Background(), m.off, "reet_list_crew_options", map[string]any{"project_id": m.project})
	if err != nil {
		t.Fatal(err)
	}
	rows := out["agents"].([]map[string]any)
	if !reflect.DeepEqual(rows[0]["model_efforts"], want) {
		t.Fatalf("over MCP: %+v", rows[0])
	}
	if _, ok := rows[1]["model_efforts"]; ok {
		t.Fatalf("an agent whose models say nothing: %+v", rows[1])
	}
}

// With agent, a client pages through every model the list holds, each with its own levels where they differ.
func TestCrewOptionsPageThroughOneAgentsModels(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	listClaudeEfforts(t, m)
	seen := map[string]any{}
	for offset := 0.0; ; {
		out, err := m.s.executeMCPFactory(context.Background(), m.off, "reet_list_crew_options", map[string]any{"project_id": m.project, "agent": "claude", "limit": 8.0, "offset": offset})
		if err != nil {
			t.Fatal(err)
		}
		if out["tool"] != "claude" || !reflect.DeepEqual(out["efforts"], []string{"low", "medium", "high"}) || out["total_count"] != 19 || out["models"] != nil || out["agents"] != nil {
			t.Fatalf("page: %+v", out)
		}
		for _, item := range out["items"].([]any) {
			row := item.(map[string]any)
			seen[row["model"].(string)] = row["efforts"]
		}
		if out["has_more"] != true {
			break
		}
		offset = float64(out["next_offset"].(int))
	}
	if len(seen) != 19 || !reflect.DeepEqual(seen["fewer"], []string{"low"}) || !reflect.DeepEqual(seen["none"], []string{}) || seen["same"] != nil || seen["model-01"] != nil {
		t.Fatalf("models: %+v", seen)
	}
	if _, err := m.s.executeMCPFactory(context.Background(), m.off, "reet_list_crew_options", map[string]any{"project_id": m.project, "agent": "cline"}); err == nil || !strings.Contains(err.Error(), "claude, codex, opencode") {
		t.Fatalf("an agent the machine cannot run: %v", err)
	}
}

// A level the chosen model takes is not refused for being missing from the agent's one list. One it does not take is
// noted, not refused, where the agent offers it.
func TestCrewEffortsAreJudgedByTheModelChosen(t *testing.T) {
	t.Parallel()
	m := newCrewMachine(t)
	listClaudeEfforts(t, m)
	options, _, _, err := m.s.crewOptions(m.user.ID, m.project)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		model, effort, problem, note string
	}{
		"the model takes more":       {"more", "xhigh", "", ""},
		"the model takes fewer":      {"fewer", "high", "", "Line 4, heavy: the machine's list gives fewer these efforts: low. “high” is not one, so the stage starts on the nearest lower level, or on the agent's default."},
		"the model takes none":       {"none", "high", "", "Line 4, heavy: the machine's list says none takes no effort, so the stage starts on the agent's default, not “high”."},
		"neither offers it":          {"fewer", "max", "Claude Code does not offer max effort for fewer on this machine, for the heavy tier. Choose one of: low, or leave the effort out.", ""},
		"the list does not say":      {"model-01", "xhigh", "Claude Code does not offer xhigh effort on this machine, for the heavy tier. Choose one of: low, medium, high, or leave the effort out.", ""},
		"no model named":             {"", "xhigh", "Claude Code does not offer xhigh effort on this machine, for the heavy tier. Choose one of: low, medium, high, or leave the effort out.", ""},
		"the model takes no effort":  {"none", "max", "Claude Code does not offer max effort for none on this machine, for the heavy tier. Leave the effort out.", ""},
		"the same as the agent list": {"same", "high", "", ""},
	} {
		crew := map[string]gaffer.WorkOrderMember{"heavy": {Tool: "claude", Model: c.model, Effort: c.effort}}
		if got := strings.Join(crewProblems(crew, options), "|"); got != c.problem {
			t.Errorf("%s: problems %q, want %q", name, got, c.problem)
		}
		if got := strings.Join(crewNotes(crew, options, 4), "|"); got != c.note {
			t.Errorf("%s: notes %q, want %q", name, got, c.note)
		}
	}
	// OpenCode's chat lists no level before its model is chosen: the model's own are what a level is checked by.
	if err := m.s.st.UpsertMachineModelsFor(m.user.ID, store.MachineModels{AgentID: m.agent, Tool: "opencode", State: store.MachineModelsListed, Models: []terminalproto.ModelEntry{{ID: "a/b", Provider: "a", Efforts: []string{"high", "max"}}}, FetchedAt: 1, CheckedAt: 1}); err != nil {
		t.Fatal(err)
	}
	if options, _, _, err = m.s.crewOptions(m.user.ID, m.project); err != nil {
		t.Fatal(err)
	}
	if got := crewNotes(map[string]gaffer.WorkOrderMember{"heavy": {Tool: "opencode", Model: "a/b", Effort: "max"}}, options, 4); len(got) != 0 {
		t.Errorf("a level the model takes was noted: %q", got)
	}
}
