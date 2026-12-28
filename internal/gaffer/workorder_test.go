package gaffer

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func workOrderExample(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/workorder_example.md")
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func mustParseWorkOrder(t *testing.T, text string) WorkOrder {
	t.Helper()
	order, problems := ParseWorkOrder(text)
	if len(problems) != 0 {
		t.Fatalf("problems: %+v", problems)
	}
	return order
}

func TestWorkOrderExample(t *testing.T) {
	order := mustParseWorkOrder(t, workOrderExample(t))
	if order.Objective != "Add CSV export to the reports page" || order.Project != "reports-api" {
		t.Fatalf("header: %+v", order)
	}
	if !reflect.DeepEqual(order.Crew, map[string]WorkOrderMember{"heavy": {Tool: "claude", Model: "opus", Effort: "high"}, "standard": {Tool: "codex"}}) {
		t.Fatalf("crew: %+v", order.Crew)
	}
	if len(order.Sessions) != 1 || order.Sessions[0].Title != "Export endpoint" || len(order.Sessions[0].Criteria) != 2 {
		t.Fatalf("sessions: %+v", order.Sessions)
	}
	type row struct{ Kind, Part, Tier string }
	var got []row
	for _, s := range order.Sessions[0].Stages {
		got = append(got, row{s.Kind, s.Part, s.Tier})
	}
	want := []row{{"plan", "", ""}, {"code", "Streaming writer", "heavy"}, {"code", "Endpoint and auth", "heavy"}, {"review", "", "standard"}, {"test", "", ""}, {"pr", "", ""}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("stages: %+v", got)
	}
}

func TestWorkOrderTolerates(t *testing.T) {
	clean := workOrderExample(t)
	want := mustParseWorkOrder(t, clean)
	crlf := strings.ReplaceAll(clean, "\n", "\r\n")
	fenced := "Here is the work order.\n\n```markdown\n" + clean + "```\n\nTell me what you think.\n"
	// A wrapper longer than any fence inside or after it closes once.
	chatter := "````markdown\n" + clean + "````\n\nThen run:\n\n```sh\nreet status\n```\n"
	for name, text := range map[string]string{"crlf": crlf, "fenced": fenced, "longer wrapper, chatter with code": chatter} {
		if !IsWorkOrder(text) {
			t.Errorf("%s: not recognised", name)
		}
		if got := mustParseWorkOrder(t, text); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: differs: %+v", name, got)
		}
	}
	if !IsWorkOrder(clean) || IsWorkOrder("Add CSV export") || IsWorkOrder("Use reet: work-order/1 for this.") {
		t.Error("recognition")
	}
}

func TestWorkOrderRefuses(t *testing.T) {
	head := "---\nreet: work-order/1\nobjective: Do it\n"
	pipe := func(title string) string { return "\n## Pipeline: " + title + "\n\nThe brief.\n" }
	ok := head + "---\n" + pipe("One")
	repeat := func(s string, n int) string { return strings.Repeat(s, n) }
	var six strings.Builder
	for _, n := range []string{"A", "B", "C", "D", "E", "F"} {
		six.WriteString(pipe(n))
	}
	tests := []struct {
		name, text string
		line       int
		has        string
	}{
		{"version", "---\nreet: work-order/2\nobjective: x\n---\n" + pipe("One"), 2, "work-order/1"},
		{"unknown key", head + "yolo: true\n---\n" + pipe("One"), 4, "yolo"},
		{"duplicate key", head + "objective: Again\n---\n" + pipe("One"), 4, "objective"},
		{"no objective", "---\nreet: work-order/1\n---\n" + pipe("One"), 2, "objective"},
		{"long objective", "---\nreet: work-order/1\nobjective: " + repeat("a", MaxOutcomeObjectiveBytes+1) + "\n---\n" + pipe("One"), 3, "objective"},
		{"no pipeline", head + "---\n", 0, "Pipeline"},
		{"six pipelines", head + "---\n" + six.String(), 26, "at most"},
		{"same title", head + "---\n" + pipe("One") + pipe("One"), 10, "own title"},
		{"stage order", head + "---\n\n## Pipeline: One\nstages: code, plan\n\nBrief.\n", 7, "order"},
		{"unknown stage", head + "---\n\n## Pipeline: One\nstages: deploy\n\nBrief.\n", 7, "deploy"},
		{"bad tier", head + "---\n\n## Pipeline: One\nstages: code\ntiers: code=huge\n\nBrief.\n", 8, "huge"},
		{"tier of absent stage", head + "---\n\n## Pipeline: One\nstages: code\ntiers: review=heavy\n\nBrief.\n", 8, "review"},
		{"unsplittable part", ok + "\n### Part: pr / x\n\nBrief.\n", 10, "pr"},
		{"one part", head + "---\n\n## Pipeline: One\nstages: code\n\nBrief.\n\n### Part: code / x\n\nBrief.\n", 11, "2 to 4"},
		{"unknown section", ok + "\n### Notes\n\nx\n", 10, "Notes"},
		{"other h2", ok + "\n## Something else\n", 10, "Something else"},
		{"h2 in brief", head + "---\n\n## Pipeline: One\n\nBrief\n\n## Another\n\nmore\n", 10, "Another"},
		{"h3 in brief", head + "---\n\n## Pipeline: One\n\nBrief\n\n### Context\n\nmore\n", 10, "Context"},
		{"rule in brief", head + "---\n\n## Pipeline: One\n\nBrief\n---\nmore\n", 9, "---"},
		{"eleven criteria", ok + "\n### Criteria\n\n" + repeat("- one\n", 11), 0, "criteria"},
		{"pathway with stages", head + "pathway: Ship it\n---\n\n## Pipeline: One\nstages: code\n\nBrief.\n", 8, "pathway"},
		{"pathway with crew", head + "pathway: Ship it\ncrew: heavy=claude\n---\n" + pipe("One"), 5, "crew"},
		{"repeated tier", head + "crew: heavy=claude, heavy=codex\n---\n" + pipe("One"), 4, "heavy"},
		{"unknown tier", head + "crew: huge=claude\n---\n" + pipe("One"), 4, "huge"},
		{"unknown agent", head + "crew: heavy=nosuchagent\n---\n" + pipe("One"), 4, "nosuchagent"},
		{"continues with crew", head + "continues: " + strings.Repeat("a", 32) + "\ncrew: heavy=claude\n---\n" + pipe("One"), 5, "tiers:"},
		{"continues with backups", head + "continues: " + strings.Repeat("a", 32) + "\ncrew: heavy=claude > codex\n---\n" + pipe("One"), 5, "tiers:"},
		{"too many backups", head + "crew: heavy=claude > codex > opencode > cline > antigravity\n---\n" + pipe("One"), 4, "at most 3"},
		{"unknown backup", head + "crew: heavy=claude > nosuchagent\n---\n" + pipe("One"), 4, "nosuchagent"},
		{"empty backup", head + "crew: heavy=claude >\n---\n" + pipe("One"), 4, "after >"},
		{"empty backup between", head + "crew: heavy=claude > > codex\n---\n" + pipe("One"), 4, "after >"},
		{"empty model", head + "crew: heavy=claude//high\n---\n" + pipe("One"), 4, "empty part"},
		{"trailing slash", head + "crew: heavy=codex/\n---\n" + pipe("One"), 4, "empty part"},
		{"leading slash", head + "crew: heavy=/codex\n---\n" + pipe("One"), 4, "empty part"},
		{"empty part in a backup", head + "crew: heavy=claude > opencode/anthropic/\n---\n" + pipe("One"), 4, "empty part"},
		{"unclosed reason", head + "---\n\n## Pipeline: One\nstages: code\ntiers: code=heavy (parses input\n\nBrief.\n", 8, "close"},
		{"bracket in reason", head + "---\n\n## Pipeline: One\nstages: code\ntiers: code=heavy (parses (raw) input)\n\nBrief.\n", 8, ")"},
		{"text after reason", head + "---\n\n## Pipeline: One\nstages: code\ntiers: code=heavy (why) now\n\nBrief.\n", 8, ")"},
		{"stray close", head + "---\n\n## Pipeline: One\nstages: code\ntiers: code=heavy)\n\nBrief.\n", 8, ")"},
		{"empty reason", head + "---\n\n## Pipeline: One\nstages: code\ntiers: code=heavy ()\n\nBrief.\n", 8, "reason"},
		{"long reason", head + "---\n\n## Pipeline: One\nstages: code\ntiers: code=heavy (" + repeat("a", MaxTierWhyBytes+1) + ")\n\nBrief.\n", 8, "300"},
		{"long part reason", head + "---\n\n## Pipeline: One\n\nBrief.\n\n### Part: code / A\ntier: heavy (" + repeat("a", MaxTierWhyBytes+1) + ")\n\nOne.\n\n### Part: code / B\n\nTwo.\n", 11, "300"},
		{"unclosed part reason", head + "---\n\n## Pipeline: One\n\nBrief.\n\n### Part: code / A\ntier: heavy (why\n\nOne.\n\n### Part: code / B\n\nTwo.\n", 11, "close"},
		{"two orders", ok + "\n---\nreet: work-order/1\nobjective: Again\n---\n" + pipe("Two"), 10, "one work order"},
		{"unclosed fence", head + "---\n\n## Pipeline: One\n\nBrief\n```\ncode\n\n## Pipeline: Two\n\nMore\n", 9, "never closed"},
		{"wrong fence closes", head + "---\n\n## Pipeline: One\n\nBrief\n```\ncode\n~~~\n\n## Another\n", 9, "never closed"},
		{"short fence closes", head + "---\n\n## Pipeline: One\n\nBrief\n````\ncode\n```\n", 9, "never closed"},
		{"level one heading", head + "---\n\n## Pipeline: One\n\nBrief\n\n# Top\n", 10, "Top"},
		{"chatter before", "Here you go.\n\n" + ok, 1, "on its own"},
		{"empty project", head + "project:\n---\n" + pipe("One"), 4, "project"},
		{"empty pathway", head + "pathway:\n---\n" + pipe("One"), 4, "pathway"},
		{"empty continues", head + "continues:\n---\n" + pipe("One"), 4, "continues"},
		{"long project", head + "project: " + repeat("p", 200) + "\n---\n" + pipe("One"), 4, "project"},
		{"too big", ok + "\n" + repeat("x", MaxWorkOrderBytes), 0, "64"},
		{"capital stages", head + "---\n\n## Pipeline: One\nStages: plan, code\n\nBrief.\n", 7, "reads as a setting. Write it as stages: "},
		{"singular stage", head + "---\n\n## Pipeline: One\nstage: plan, code\n\nBrief.\n", 7, "stages: "},
		{"stages with =", head + "---\n\n## Pipeline: One\nstages = plan, code\n\nBrief.\n", 7, "stages: "},
		{"near miss after a setting", head + "---\n\n## Pipeline: One\nstages: code\n\nTiers: code=heavy\n\nBrief.\n", 9, "tiers: "},
		{"tier on a pipeline", head + "---\n\n## Pipeline: One\ntier: heavy\n\nBrief.\n", 7, "tiers: "},
		{"capital part tier", head + "---\n\n## Pipeline: One\n\nBrief.\n\n### Part: code / A\nTier: heavy\n\nOne.\n\n### Part: code / B\n\nTwo.\n", 11, "tier: "},
		{"part tiers", head + "---\n\n## Pipeline: One\n\nBrief.\n\n### Part: code / A\ntiers: heavy\n\nOne.\n\n### Part: code / B\n\nTwo.\n", 11, "tier: "},
		{"stage tiered twice", head + "---\n\n## Pipeline: One\nstages: code\ntiers: code=heavy, code=light\n\nBrief.\n", 8, "twice"},
		{"empty criteria", ok + "\n### Criteria\n\n", 10, "empty"},
		{"indented unknown heading", ok + "\n   ### Notes\n", 10, "Notes"},
		{"indented h2 in brief", head + "---\n\n## Pipeline: One\n\nBrief\n\n  ## Another\n", 10, "Another"},
		{"chatter with code after a short wrapper", "```markdown\n" + ok + "```\n\nThen run:\n\n```sh\nreet status\n```\n", 10, "longer fence"},
		{"bare block in the last brief", "```markdown\n" + head + "---\n\n## Pipeline: One\n\nDelete old tables except:\n```\nusers\n```\n```\n", 10, "longer fence"},
		{"wrapper closed inside the order", "```markdown\n" + head + "---\n\n## Pipeline: One\n\nBrief\n```\ncode\n```\n\n### Criteria\n- x\n```\n", 10, "longer fence"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, problems := ParseWorkOrder(tc.text)
			if len(problems) != 1 {
				t.Fatalf("want one problem, got %+v", problems)
			}
			if !reflect.DeepEqual(got, WorkOrder{}) {
				t.Fatalf("a refused order returned %+v", got)
			}
			if problems[0].Line != tc.line || !strings.Contains(strings.ToLower(problems[0].Text), strings.ToLower(tc.has)) {
				t.Fatalf("got %+v, want line %d with %q", problems[0], tc.line, tc.has)
			}
		})
	}
}

func TestWorkOrderReusesValidation(t *testing.T) {
	for _, tc := range []struct {
		n   int
		bad bool
	}{{MaxOutcomePromptBytes + 1, true}, {MaxOutcomePromptBytes, false}} {
		text := "---\nreet: work-order/1\nobjective: Do it\n---\n\n## Pipeline: One\n\n" + strings.Repeat("a", tc.n) + "\n"
		_, problems := ParseWorkOrder(text)
		if (len(problems) != 0) != tc.bad {
			t.Errorf("%d bytes: %+v", tc.n, problems)
		}
	}
}

func TestWorkOrderLimits(t *testing.T) {
	got := WorkOrderLimits()
	want := map[string]int{"backups": store.MaxGafferBackups, "tier_why_bytes": MaxTierWhyBytes, "pipelines": MaxOutcomeSessions, "objective_bytes": MaxOutcomeObjectiveBytes, "brief_bytes": MaxOutcomePromptBytes, "parts": MaxStageParts, "part_brief_bytes": maxPartBriefBytes, "criteria": store.MaxGafferCriteria, "criterion_bytes": store.MaxGafferCriterionText, "title_runes": terminalproto.MaxTitleRunes}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
}

func TestWorkOrderAccepts(t *testing.T) {
	head := "---\nreet: work-order/1\nobjective: Do it\n---\n\n## Pipeline: One\n\n"
	for name, brief := range map[string]string{
		"level 4":  "Brief\n\n#### Context\n\nmore",
		"in fence": "Brief\n```\n## Not a heading\n---\n```\nmore",
		"tilde":    "Brief\n~~~\n```\n## x\n~~~\nmore",
		"long":     "Brief\n````\n```\n## x\n````\nmore",
	} {
		order := mustParseWorkOrder(t, head+brief+"\n")
		if len(order.Sessions) != 1 || order.Sessions[0].Prompt != brief {
			t.Errorf("%s: %+v", name, order.Sessions)
		}
	}
	// Setting words further down are brief text; indented headings are sections.
	order := mustParseWorkOrder(t, head+"Brief.\n\nStages: plan first, then code.\n\n  ### Part: code / A\n\nOne.\nTier: is fine here.\n\n ### Part: code / B\ntier: heavy\n\nTwo.\n\n   ### Criteria\n- It works\n")
	if s := order.Sessions[0]; s.Prompt != "Brief.\n\nStages: plan first, then code." || len(s.Criteria) != 1 || len(s.Stages) != 7 || s.Stages[0].Brief != "One.\nTier: is fine here." || s.Stages[1].Tier != "heavy" {
		t.Errorf("settings and indented headings: %+v", order.Sessions)
	}
	// A longer wrapper keeps a bare block in a brief.
	wrapped := mustParseWorkOrder(t, "````markdown\n"+head+"Delete old tables except:\n```\nusers\n```\n````\n")
	if wrapped.Sessions[0].Prompt != "Delete old tables except:\n```\nusers\n```" {
		t.Errorf("longer wrapper: %q", wrapped.Sessions[0].Prompt)
	}
	// BOM and lone carriage returns.
	text := "\ufeff" + strings.ReplaceAll(workOrderExample(t), "\n", "\r")
	if got := mustParseWorkOrder(t, text); !reflect.DeepEqual(got, mustParseWorkOrder(t, workOrderExample(t))) {
		t.Errorf("bom/cr: %+v", got)
	}
	fenced := "Intro.\r\n```markdown\r\n" + strings.ReplaceAll(workOrderExample(t), "\n", "\r\n") + "```\r\nDone.\r\n"
	if got := mustParseWorkOrder(t, fenced); !reflect.DeepEqual(got, mustParseWorkOrder(t, workOrderExample(t))) {
		t.Errorf("fenced crlf: %+v", got)
	}
}

func TestWorkOrderPathwayAndContinues(t *testing.T) {
	pipe := "---\n\n## Pipeline: One\n\nBrief.\n\n### Criteria\n- It works\n"
	order := mustParseWorkOrder(t, "---\nreet: work-order/1\nobjective: Do it\npathway: Ship it\n"+pipe)
	if order.Pathway != "Ship it" || len(order.Sessions) != 1 || len(order.Sessions[0].Stages) != 0 || len(order.Sessions[0].Criteria) != 1 {
		t.Fatalf("pathway: %+v", order)
	}
	id := strings.Repeat("a", 32)
	order = mustParseWorkOrder(t, "---\nreet: work-order/1\ncontinues: "+id+"\n"+pipe)
	if order.Continues != id || order.Objective != "" || len(order.Sessions) != 1 {
		t.Fatalf("continues: %+v", order)
	}
}

func TestWorkOrderJSON(t *testing.T) {
	raw, err := json.Marshal(mustParseWorkOrder(t, workOrderExample(t)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"crew":{"heavy":{"tool":"claude","model":"opus","effort":"high"},"standard":{"tool":"codex"}}`) {
		t.Fatalf("%s", raw)
	}
}

// A check can say which line the crew: header is on, wherever the order sits in a paste.
func TestWorkOrderCrewLine(t *testing.T) {
	head := "---\nreet: work-order/1\nobjective: Do it\nproject: Billing\n"
	pipe := "---\n\n## Pipeline: One\n\nBrief.\n"
	if got := WorkOrderCrewLine(head + "crew: heavy=claude\n" + pipe); got != 5 {
		t.Fatalf("crew line %d, want 5", got)
	}
	// Blank lines before the opening --- count, as the lines of a problem do.
	if got := WorkOrderCrewLine("\n\n" + head + "crew: heavy=claude\n" + pipe); got != 7 {
		t.Fatalf("crew line %d, want 7", got)
	}
	if got := WorkOrderCrewLine("```\n" + head + "crew: heavy=claude\n" + pipe + "```\n"); got != 6 {
		t.Fatalf("crew line %d in a fence, want 6", got)
	}
	if got := WorkOrderCrewLine(head + pipe); got != 0 {
		t.Fatalf("crew line %d with no crew", got)
	}
}

func TestWorkOrderCrewBackups(t *testing.T) {
	head := "---\nreet: work-order/1\nobjective: Do it\n"
	pipe := "---\n\n## Pipeline: One\n\nBrief.\n"
	order := mustParseWorkOrder(t, head+"crew: heavy=claude/opus/high > codex > opencode/x, standard=codex\n"+pipe)
	want := map[string]WorkOrderMember{
		"heavy":    {Tool: "claude", Model: "opus", Effort: "high", Backups: []WorkOrderMember{{Tool: "codex"}, {Tool: "opencode", Model: "x"}}},
		"standard": {Tool: "codex"},
	}
	if !reflect.DeepEqual(order.Crew, want) {
		t.Fatalf("crew: %+v", order.Crew)
	}
	// A backup that is the first choice, or one already named, is no backup.
	order = mustParseWorkOrder(t, head+"crew: heavy=claude/opus > claude/opus > codex > codex\n"+pipe)
	if got := order.Crew["heavy"].Backups; !reflect.DeepEqual(got, []WorkOrderMember{{Tool: "codex"}}) {
		t.Fatalf("repeats kept: %+v", got)
	}
	order = mustParseWorkOrder(t, head+"crew: heavy=claude > claude\n"+pipe)
	if order.Crew["heavy"].Backups != nil {
		t.Fatalf("the first choice as its own backup: %+v", order.Crew["heavy"])
	}
	// As many backups as a tier can have is fine.
	mustParseWorkOrder(t, head+"crew: heavy=claude > codex > opencode > cline\n"+pipe)
	raw, _ := json.Marshal(mustParseWorkOrder(t, head+"crew: heavy=claude > codex\n"+pipe).Crew)
	if string(raw) != `{"heavy":{"tool":"claude","backups":[{"tool":"codex"}]}}` {
		t.Fatalf("json: %s", raw)
	}
}

// A model may hold slashes: with three or more parts the last is the effort
// only when it is one of reet's effort words, and two parts are agent and model.
func TestWorkOrderCrewModelsWithSlashes(t *testing.T) {
	head := "---\nreet: work-order/1\nobjective: Do it\n"
	pipe := "---\n\n## Pipeline: One\n\nBrief.\n"
	for who, want := range map[string]WorkOrderMember{
		"claude/opus/high":                          {Tool: "claude", Model: "opus", Effort: "high"},
		"opencode/anthropic/claude-sonnet-4-5":      {Tool: "opencode", Model: "anthropic/claude-sonnet-4-5"},
		"opencode/anthropic/claude-sonnet-4-5/high": {Tool: "opencode", Model: "anthropic/claude-sonnet-4-5", Effort: "high"},
		"opencode/openrouter/anthropic/opus/max":    {Tool: "opencode", Model: "openrouter/anthropic/opus", Effort: "max"},
		"claude/high":                               {Tool: "claude", Model: "high"},
		"codex/gpt-5/ultra":                         {Tool: "codex", Model: "gpt-5", Effort: "ultra"},
		"claude/opus/default":                       {Tool: "claude", Model: "opus/default"},
		"codex":                                     {Tool: "codex"},
	} {
		if got := mustParseWorkOrder(t, head+"crew: heavy="+who+"\n"+pipe).Crew["heavy"]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, want %+v", who, got, want)
		}
	}
	order := mustParseWorkOrder(t, head+"crew: heavy=claude > opencode/anthropic/claude-sonnet-4-5/low\n"+pipe)
	if got := order.Crew["heavy"].Backups; !reflect.DeepEqual(got, []WorkOrderMember{{Tool: "opencode", Model: "anthropic/claude-sonnet-4-5", Effort: "low"}}) {
		t.Fatalf("backup: %+v", got)
	}
}

func TestWorkOrderTierReasons(t *testing.T) {
	head := "---\nreet: work-order/1\nobjective: Do it\n---\n\n## Pipeline: One\nstages: code, review\n"
	order := mustParseWorkOrder(t, head+"tiers: code=heavy (parses untrusted input, twice), review=standard\n\nBrief.\n")
	type row struct{ Kind, Tier, Why string }
	var got []row
	for _, s := range order.Sessions[0].Stages {
		got = append(got, row{s.Kind, s.Tier, s.TierWhy})
	}
	if want := []row{{"code", "heavy", "parses untrusted input, twice"}, {"review", "standard", ""}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("stages: %+v", got)
	}
	// A part takes its own reason, or the pipeline's for its stage.
	order = mustParseWorkOrder(t, head+"tiers: code=standard (plain glue)\n\nBrief.\n\n### Part: code / A\ntier: heavy (streams rows)\n\nOne.\n\n### Part: code / B\n\nTwo.\n")
	got = nil
	for _, s := range order.Sessions[0].Stages {
		got = append(got, row{s.Kind, s.Tier, s.TierWhy})
	}
	if want := []row{{"code", "heavy", "streams rows"}, {"code", "standard", "plain glue"}, {"review", "", ""}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("parts: %+v", got)
	}
	// The longest reason allowed is taken.
	mustParseWorkOrder(t, head+"tiers: code=heavy ("+strings.Repeat("a", MaxTierWhyBytes)+")\n\nBrief.\n")
}

func TestWorkOrderSteering(t *testing.T) {
	id := strings.Repeat("a", 32)
	head := "---\nreet: work-order/1\ncontinues: " + id + "\n---\n"
	order := mustParseWorkOrder(t, head+"\n## Tell: Export endpoint\n\nUse the CSV writer.\n\n#### Why\n\nNo new dependency.\n\n## Send back: Reports / exports / review\n\nThe review missed the permission check.\n\n## Pipeline: More\n\nDo more.\n")
	wantTells := []WorkOrderTell{{Pipeline: "Export endpoint", Text: "Use the CSV writer.\n\n#### Why\n\nNo new dependency.", Line: 6}}
	wantBacks := []WorkOrderSendBack{{Pipeline: "Reports / exports", Stage: "review", Reason: "The review missed the permission check.", Line: 14}}
	if !reflect.DeepEqual(order.Tells, wantTells) || !reflect.DeepEqual(order.SendBacks, wantBacks) || len(order.Sessions) != 1 {
		t.Fatalf("steering: %+v", order)
	}
	raw, _ := json.Marshal(order)
	if !strings.Contains(string(raw), `"tells":[{"pipeline":"Export endpoint",`) || !strings.Contains(string(raw), `"sendBacks":[{"pipeline":"Reports / exports","stage":"review",`) {
		t.Fatalf("json: %s", raw)
	}
	// Steering alone is a work order, with no pipeline to add.
	only := mustParseWorkOrder(t, head+"\n## Tell: One\n\nStop and say where you are.\n")
	if len(only.Tells) != 1 || only.Sessions == nil || len(only.Sessions) != 0 {
		t.Fatalf("steering only: %+v", only)
	}
	// A fenced heading inside a Tell is its text.
	fenced := mustParseWorkOrder(t, head+"\n## Tell: One\n\n```\n## Pipeline: Not one\n```\n")
	if fenced.Tells[0].Text != "```\n## Pipeline: Not one\n```" || len(fenced.Sessions) != 0 {
		t.Fatalf("fenced: %+v", fenced)
	}
	// The longest text and reason allowed are taken.
	mustParseWorkOrder(t, head+"\n## Tell: One\n\n"+strings.Repeat("a", 8000)+"\n\n## Send back: One / code\n\n"+strings.Repeat("b", maxSendBackReasonBytes)+"\n")
}

func TestWorkOrderSteeringRefuses(t *testing.T) {
	id := strings.Repeat("a", 32)
	head := "---\nreet: work-order/1\ncontinues: " + id + "\n---\n"
	tell := "\n## Tell: One\n\nDo this.\n"
	tests := []struct {
		name, text string
		line       int
		has        string
	}{
		{"tell without continues", "---\nreet: work-order/1\nobjective: Do it\n---\n" + tell, 6, "continues: <outcome id>"},
		{"send back without continues", "---\nreet: work-order/1\nobjective: Do it\n---\n\n## Pipeline: One\n\nBrief.\n\n## Send back: One / code\n\nWhy.\n", 10, "continues: <outcome id>"},
		{"two tells", head + tell + tell, 10, "line 6"},
		{"two tells in another case", head + tell + "\n## Tell: ONE\n\nAnd this.\n", 10, "already tells"},
		{"two send backs", head + "\n## Send back: One / code\n\nWhy.\n\n## Send back: One / review\n\nWhy.\n", 10, "already sends"},
		{"empty tell", head + "\n## Tell: One\n\n## Pipeline: Two\n\nBrief.\n", 6, "write what to tell"},
		{"empty reason", head + "\n## Send back: One / code\n", 6, "say why"},
		{"no title", head + "\n## Tell:\n\nDo this.\n", 6, "## Tell: <pipeline title>"},
		{"no stage", head + "\n## Send back: One\n\nWhy.\n", 6, "last “ / ”"},
		{"empty stage", head + "\n## Send back: One / \n\nWhy.\n", 6, "last “ / ”"},
		{"empty title before the stage", head + "\n## Send back:  / code\n\nWhy.\n", 6, "last “ / ”"},
		{"long tell", head + "\n## Tell: One\n\n" + strings.Repeat("a", 8001) + "\n", 6, "8,000"},
		{"long reason", head + "\n## Send back: One / code\n\n" + strings.Repeat("a", maxSendBackReasonBytes+1) + "\n", 6, "2,000"},
		{"lower case tell", head + "\n## tell: One\n\nDo this.\n", 6, "Write this heading as ## Tell: <pipeline title>"},
		{"hyphenated send back", head + "\n## Send-back: One / code\n\nWhy.\n", 6, "Write this heading as ## Send back: <pipeline title> / <stage name>"},
		{"one-word send back", head + "\n## Sendback: One / code\n\nWhy.\n", 6, "## Send back: <pipeline title> / <stage name>"},
		{"unknown spelling", head + "\n## Tell agent: One\n\nDo this.\n", 6, "not a section"},
		{"h3 in a tell", head + "\n## Tell: One\n\nDo this.\n\n### Context\n\nMore.\n", 10, "Context"},
		{"part under a tell", head + "\n## Pipeline: Two\n\nBrief.\n\n## Tell: One\n\nDo this.\n\n### Part: code / A\n\nOne.\n", 14, "Part"},
		{"criteria under a send back", head + "\n## Send back: One / code\n\nWhy.\n\n### Criteria\n- x\n", 10, "Criteria"},
		{"rule in a tell", head + "\n## Tell: One\n\nDo this.\n---\n", 9, "---"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, problems := ParseWorkOrder(tc.text)
			if len(problems) != 1 {
				t.Fatalf("want one problem, got %+v", problems)
			}
			if !reflect.DeepEqual(got, WorkOrder{}) {
				t.Fatalf("a refused order returned %+v", got)
			}
			if problems[0].Line != tc.line || !strings.Contains(strings.ToLower(problems[0].Text), strings.ToLower(tc.has)) {
				t.Fatalf("got %+v, want line %d with %q", problems[0], tc.line, tc.has)
			}
		})
	}
}

func TestWorkOrderStageAgents(t *testing.T) {
	head := "---\nreet: work-order/1\nobjective: Do it\n---\n\n## Pipeline: One\nstages: code, review\n\nBrief.\n\n"
	order := mustParseWorkOrder(t, head+"### Stage: code\nagent: opencode\nmodel: ollama-cloud/deepseek-v4.1-flash\neffort: turbo\n\n### Stage: review\nagent: claude\neffort: max\n")
	type row struct{ Kind, Tool, Model, Effort string }
	var got []row
	for _, s := range order.Sessions[0].Stages {
		got = append(got, row{s.Kind, s.Tool, s.Model, s.Effort})
	}
	// Any plain effort word is carried; the agent's own list decides at start.
	if want := []row{{"code", "opencode", "ollama-cloud/deepseek-v4.1-flash", "turbo"}, {"review", "claude", "", "max"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("stages: %+v", got)
	}
	// A part names its own agent, or takes its stage's.
	order = mustParseWorkOrder(t, head+"### Part: code / A\nagent: codex\nmodel: gpt-5-codex\neffort: high\n\nOne.\n\n### Part: code / B\n\nTwo.\n\n### Stage: code\nagent: claude\n")
	got = nil
	for _, s := range order.Sessions[0].Stages {
		got = append(got, row{s.Kind, s.Tool, s.Model, s.Effort})
	}
	if want := []row{{"code", "codex", "gpt-5-codex", "high"}, {"code", "claude", "", ""}, {"review", "", "", ""}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("parts: %+v", got)
	}
	for name, tc := range map[string]struct{ text, has string }{
		"no agent":    {"### Stage: code\neffort: high\n", "Name the agent"},
		"bad agent":   {"### Stage: code\nagent: notepad\n", "cannot be"},
		"twice":       {"### Stage: code\nagent: claude\n\n### Stage: code\nagent: codex\n", "twice"},
		"not a stage": {"### Stage: test\nagent: claude\n", "no “test” stage"},
		"empty":       {"### Stage: code\n", "Give this stage an agent"},
		"extra text":  {"### Stage: code\nagent: claude\n\nUse it well.\n", "only agent:"},
		"default":     {"### Stage: code\nagent: claude\neffort: default\n", "one plain word"},
	} {
		if _, problems := ParseWorkOrder(head + tc.text); len(problems) == 0 || !strings.Contains(problems[0].Text, tc.has) {
			t.Errorf("%s: %+v", name, problems)
		}
	}
}

func TestAWorkOrderSaysWhatAPipelineStartsAfter(t *testing.T) {
	read := func(header, second string) (WorkOrder, []WorkOrderProblem) {
		return ParseWorkOrder("---\nreet: work-order/1\n" + header + "---\n\n## Pipeline: API\n\nWrite it.\n\n## Pipeline: Button\n" + second + "\n\nAdd it.\n")
	}
	order, problems := read("objective: x\n", "after: API\nstages: code, pr")
	if len(problems) > 0 || order.Sessions[0].After != "" || order.Sessions[1].After != "API" || order.Sessions[1].Prompt != "Add it." || len(order.Sessions[1].Stages) != 2 {
		t.Fatalf("read: %+v %+v", order.Sessions, problems)
	}
	if order, problems = read("objective: x\npathway: careful\n", "after: API"); len(problems) > 0 || order.Sessions[1].After != "API" {
		t.Fatalf("on a pathway: %+v %+v", order.Sessions, problems)
	}
	for second, want := range map[string]string{
		"after: Button":          "is not a pipeline above this one",
		"after: Nowhere":         "is not a pipeline above this one",
		"after:":                 "Name the pipeline this one starts after",
		"After: API":             "Write it as after: <pipeline title>",
		"after: API\nafter: API": "is given twice",
	} {
		if _, problems = read("objective: x\n", second); len(problems) != 1 || !strings.Contains(problems[0].Text, want) || problems[0].Line < 11 {
			t.Errorf("%q: %+v", second, problems)
		}
	}
	// One that continues an outcome may name a pipeline only that outcome has.
	header := "continues: " + strings.Repeat("a", 32) + "\n"
	o := store.GafferOutcome{Sessions: []store.GafferOutcomeSession{{Title: "Export"}}}
	for title, ok := range map[string]bool{"Export": true, "API": true, "Button": false, "Nowhere": false} {
		order, problems = read(header, "after: "+title)
		if len(problems) > 0 {
			t.Fatalf("%s: %+v", title, problems)
		}
		if got := WorkOrderAfterProblems(o, order); (len(got) == 0) != ok {
			t.Errorf("%s: %+v", title, got)
		}
	}
}
