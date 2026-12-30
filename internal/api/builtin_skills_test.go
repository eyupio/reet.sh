package api

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"gopkg.in/yaml.v3"
)

var contractTopics = []string{"continuing.md", "mcp.md", "pathways.md", "tiers-and-crew.md", "work-order.md", "work-report.md"}

func TestIntegrationSkillServesTopics(t *testing.T) {
	srv := newAccountsSrv(t, "")
	files := func(slug string) []string {
		code, raw := do(t, srv, "GET", "/eyupio/"+slug+"/.well-known/agent-skills/index.json", "")
		var index struct{ Skills []struct{ Files []string } }
		if code != 200 || json.Unmarshal([]byte(raw), &index) != nil || len(index.Skills) != 1 {
			t.Fatalf("%s index: %d %s", slug, code, raw)
		}
		return index.Skills[0].Files
	}
	want := append([]string{"SKILL.md"}, contractTopics...)
	if got := files("factory-contract"); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("factory-contract lists %v, want %v", got, want)
	}
	for _, name := range want {
		if code, body := do(t, srv, "GET", "/eyupio/factory-contract/.well-known/agent-skills/factory-contract/"+name, ""); code != 200 || body == "" {
			t.Errorf("%s: %d", name, code)
		}
	}
	if got := files("reet-babysit"); len(got) != 1 || got[0] != "SKILL.md" {
		t.Fatalf("reet-babysit lists %v", got)
	}
}

// A skill's folders are served at their paths, and an image arrives byte for byte.
func TestBuiltinSkillServesNestedFiles(t *testing.T) {
	srv := newAccountsSrv(t, "")
	base := "/eyupio/reet-unslop/.well-known/agent-skills/"
	_, index := do(t, srv, "GET", base+"index.json", "")
	for _, name := range []string{"agents/openai.yaml", "references/passes.md", "references/refs/unslop-hero-after.webp", "scripts/story.mjs"} {
		want, err := builtinSkills.ReadFile("builtin_skills/reet-unslop/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(index, `"`+name+`"`) {
			t.Errorf("the index does not list %s: %s", name, index)
		}
		if code, body := do(t, srv, "GET", base+"reet-unslop/"+name, ""); code != 200 || body != string(want) {
			t.Errorf("%s: %d with %d bytes, want %d", name, code, len(body), len(want))
		}
	}
}

var fileLink = regexp.MustCompile(`\]\(([^)#:]+)\)`)

func TestBuiltinSkillLinksResolve(t *testing.T) {
	for _, sk := range builtinMetadata() {
		full, _ := builtinSkill(builtinOwner, sk.Name)
		pages := map[string]string{"SKILL.md": full.Content}
		for name, body := range full.Files {
			if strings.HasSuffix(name, ".md") {
				pages[name] = string(body)
			}
		}
		for page, body := range pages {
			for _, m := range fileLink.FindAllStringSubmatch(body, -1) {
				if strings.HasPrefix(m[1], "/") {
					continue // a page on this server
				}
				target := path.Join(path.Dir(page), m[1])
				if _, ok := full.Files[target]; !ok && target != "SKILL.md" {
					t.Errorf("%s: %s links %s, which the skill does not have", sk.Name, page, m[1])
				}
			}
		}
	}
}

func contractTopic(t *testing.T, name string) string {
	t.Helper()
	b, err := builtinSkills.ReadFile("builtin_skills/factory-contract/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestIntegrationSkillExampleParses(t *testing.T) {
	doc := contractTopic(t, "work-order.md")
	_, rest, ok := strings.Cut(doc, "\n```markdown\n")
	block, _, closed := strings.Cut(rest, "\n```\n")
	if !ok || !closed {
		t.Fatal("work-order.md has no fenced markdown block")
	}
	want, err := os.ReadFile("../gaffer/testdata/workorder_example.md")
	if err != nil {
		t.Fatal(err)
	}
	if block+"\n" != string(want) {
		t.Fatalf("the first block of work-order.md differs from the fixture:\n%s", block)
	}
	if _, problems := gaffer.ParseWorkOrder(block); len(problems) > 0 {
		t.Fatalf("the example does not parse: %v", problems)
	}
	entry := contractTopic(t, "SKILL.md")
	_, mini, _ := strings.Cut(entry, "```markdown\n")
	mini, _, _ = strings.Cut(mini, "\n```")
	if _, problems := gaffer.ParseWorkOrder(mini); len(problems) > 0 {
		t.Fatalf("the smallest work order in SKILL.md does not parse: %v", problems)
	}
}

func TestIntegrationSkillLimits(t *testing.T) {
	doc := contractTopic(t, "work-order.md")
	labels := map[string]string{
		"pipelines": "Pipelines in one work order", "objective_bytes": "Objective (bytes)", "brief_bytes": "Pipeline brief (bytes)",
		"parts": "Parts in one split stage (at most)", "part_brief_bytes": "Part brief (bytes)", "criteria": "Criteria in one pipeline",
		"criterion_bytes": "One criterion (bytes)", "title_runes": "Pipeline or part title (characters)",
		"backups": "Backups for one tier of the crew", "tier_why_bytes": "A tier's reason (bytes)",
	}
	limits := gaffer.WorkOrderLimits()
	if len(labels) != len(limits) {
		t.Fatalf("the test knows %d limits, gaffer has %d", len(labels), len(limits))
	}
	for key, n := range limits {
		if row := fmt.Sprintf("| %s | %d |", labels[key], n); !strings.Contains(doc, row) {
			t.Errorf("work-order.md lacks the row %q", row)
		}
	}
}

var topicLink = regexp.MustCompile(`\]\(([a-z-]+\.md)\)`)

func TestIntegrationSkillLinksResolve(t *testing.T) {
	linked := map[string]bool{}
	for _, m := range topicLink.FindAllStringSubmatch(contractTopic(t, "SKILL.md"), -1) {
		if _, err := builtinSkills.ReadFile("builtin_skills/factory-contract/" + m[1]); err != nil {
			t.Errorf("SKILL.md links %s, which is not embedded", m[1])
		}
		linked[m[1]] = true
	}
	for _, name := range contractTopics {
		if !linked[name] {
			t.Errorf("SKILL.md does not link %s", name)
		}
	}
}

func TestIntegrationSkillListsBuiltins(t *testing.T) {
	entries, err := builtinSkills.ReadDir("builtin_skills")
	if err != nil {
		t.Fatal(err)
	}
	entry := contractTopic(t, "SKILL.md")
	for _, e := range entries {
		if e.Name() != "factory-contract" && e.Name() != "factory-controller" && !strings.Contains(entry, e.Name()) {
			t.Errorf("SKILL.md does not name %s", e.Name())
		}
	}
}

func TestIntegrationSkillEveryWorkOrderShownParses(t *testing.T) {
	tells, backs := 0, 0
	for _, name := range append([]string{"SKILL.md"}, contractTopics...) {
		rest := contractTopic(t, name)
		for {
			_, after, ok := strings.Cut(rest, "```markdown\n---\nreet: work-order/")
			if !ok {
				break
			}
			block, tail, _ := strings.Cut(after, "\n```")
			order, problems := gaffer.ParseWorkOrder("---\nreet: work-order/" + block)
			if len(problems) > 0 {
				t.Errorf("%s: a work order shown there does not parse: %v", name, problems)
			}
			tells, backs = tells+len(order.Tells), backs+len(order.SendBacks)
			rest = tail
		}
	}
	// continuing.md shows a Tell and a Send back the parser reads as such, not as text.
	if tells == 0 || backs == 0 {
		t.Errorf("the topics show %d Tell and %d Send back sections that parse; want at least one of each", tells, backs)
	}
}

// The entry point stays short, and names the second address once.
func TestIntegrationSkillEntryIsShort(t *testing.T) {
	entry := contractTopic(t, "SKILL.md")
	if n := strings.Count(entry, "\n"); n >= 120 {
		t.Errorf("SKILL.md has %d lines; keep it under 120", n)
	}
	if n := strings.Count(entry, "/skills/integrated-outcome"); n != 1 {
		t.Errorf("SKILL.md names /skills/integrated-outcome %d times, want once", n)
	}
}

func TestIntegrationSkillReportExampleIsTheGolden(t *testing.T) {
	doc := contractTopic(t, "work-report.md")
	_, rest, _ := strings.Cut(doc, "\n```markdown\n")
	block, _, _ := strings.Cut(rest, "\n```\n")
	want, err := os.ReadFile("../gaffer/testdata/workreport_golden.md")
	if err != nil {
		t.Fatal(err)
	}
	if block+"\n" != string(want) {
		t.Fatalf("the example in work-report.md differs from the golden report:\n%s", block)
	}
}

// Every crew:, tiers: and tier: example in the topics, fenced or inline, is
// one the parser takes: backups after >, and a tier's reason in brackets.
func TestIntegrationSkillEveryCrewAndTierExampleParses(t *testing.T) {
	span := regexp.MustCompile("`((?:crew|tiers?): [^`<]+)`|(?m)^((?:crew|tiers?): [^<\n]+)$")
	seen := map[string]int{}
	for _, name := range []string{"SKILL.md", "tiers-and-crew.md", "work-order.md", "mcp.md", "continuing.md"} {
		for _, m := range span.FindAllStringSubmatch(contractTopic(t, name), -1) {
			line := strings.Join(strings.Fields(m[1]+m[2]), " ")
			if strings.Contains(line, " or ") {
				continue // a sentence about the form, such as tier: light, standard or heavy
			}
			key, _, _ := strings.Cut(line, ":")
			crew, tiers, part := "", "", ""
			switch key {
			case "crew":
				crew = line + "\n"
			case "tiers":
				tiers = line + "\n"
			default:
				part = "\n### Part: code / A\n" + line + "\n\nOne.\n\n### Part: code / B\n\nTwo.\n"
			}
			order := "---\nreet: work-order/1\nobjective: Do it\n" + crew + "---\n\n## Pipeline: One\nstages: plan, design, code, review, test, pr\n" + tiers + "\nBrief.\n" + part
			if _, problems := gaffer.ParseWorkOrder(order); len(problems) > 0 {
				t.Errorf("%s: %q does not parse: %v", name, line, problems)
			}
			seen[key]++
			if strings.Contains(line, ">") {
				seen["backups"]++
			}
			if strings.Contains(line, "(") {
				seen["reasons"]++
			}
		}
	}
	for _, key := range []string{"crew", "tiers", "tier", "backups", "reasons"} {
		if seen[key] == 0 {
			t.Errorf("no %s example was found in the topics: %v", key, seen)
		}
	}
}

func TestFactoryControllerSkillIsServed(t *testing.T) {
	srv := newAccountsSrv(t, "")
	base := "/eyupio/factory-controller/.well-known/agent-skills/factory-controller/"
	code, body := do(t, srv, "GET", base+"SKILL.md", "")
	if code != 200 {
		t.Fatalf("SKILL.md: %d", code)
	}
	for _, want := range []string{"name: factory-controller", "control: true", "reet_list_events", "gaffer-goal-controller"} {
		if !strings.Contains(body, want) {
			t.Errorf("SKILL.md lacks %q", want)
		}
	}
	for _, m := range topicLink.FindAllStringSubmatch(body, -1) {
		if code, _ := do(t, srv, "GET", base+m[1], ""); code != 200 {
			t.Errorf("%s links %s: %d", "SKILL.md", m[1], code)
		}
	}
}

// The skills CLI reads a skill's front matter as YAML and drops the skill when that fails, so `use` then falls back to
// downloading the page. An unquoted ": " in a description did exactly that to factory-controller.
func TestBuiltinSkillFrontMatterIsValidYAML(t *testing.T) {
	entries, err := builtinSkills.ReadDir("builtin_skills")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		raw, err := builtinSkills.ReadFile("builtin_skills/" + e.Name() + "/SKILL.md")
		if err != nil {
			t.Errorf("%s: %v", e.Name(), err)
			continue
		}
		front, _, ok := strings.Cut(strings.TrimPrefix(string(raw), "---\n"), "\n---\n")
		if !ok {
			t.Errorf("%s: no front matter", e.Name())
			continue
		}
		var meta struct{ Name, Description string }
		if err := yaml.Unmarshal([]byte(front), &meta); err != nil {
			t.Errorf("%s: front matter is not YAML (quote the description or avoid ': '): %v", e.Name(), err)
		} else if meta.Name != e.Name() || meta.Description == "" {
			t.Errorf("%s: name %q or description %q is wrong", e.Name(), meta.Name, meta.Description)
		}
	}
}

// A person's one answer covers every reet skill, so every skill must ask, send and stop in the same words.
func TestBuiltinSkillsShareOneFeedbackSection(t *testing.T) {
	want, err := builtinSkills.ReadFile("builtin_skills/reet-faster-ci/feedback.md")
	if err != nil {
		t.Fatal(err)
	}
	entries, err := builtinSkills.ReadDir("builtin_skills")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		raw, err := builtinSkills.ReadFile("builtin_skills/" + e.Name() + "/SKILL.md")
		if err != nil {
			t.Fatal(err)
		}
		// buddyLoad refuses a library copy over this size.
		if len(raw) > 12000 {
			t.Errorf("%s: SKILL.md is %d bytes; a session loads at most 12000", e.Name(), len(raw))
		}
		switch e.Name() {
		case "factory-contract", "factory-controller": // held to the code by the tests above
		case "ruthless-ux-ui-designer": // only points at reet-ux-ui
			if !strings.Contains(string(raw), "/eyupio/reet-ux-ui") {
				t.Errorf("%s does not point at reet-ux-ui", e.Name())
			}
		case "reet-faster-ci":
			if !strings.Contains(string(raw), "](feedback.md)") {
				t.Errorf("%s does not link feedback.md", e.Name())
			}
		default:
			if !strings.HasSuffix(string(raw), "\n\n"+string(want)) {
				t.Errorf("%s: SKILL.md does not end with the text of reet-faster-ci/feedback.md", e.Name())
			}
		}
	}
}

// An agent picks a skill by its description alone.
func TestBuiltinSkillDescriptionsSayWhenToUseThem(t *testing.T) {
	for _, sk := range builtinMetadata() {
		if !strings.Contains(sk.Description, "Use when") {
			t.Errorf("%s: the description does not say when to use it: %s", sk.Name, sk.Description)
		}
		if n := len(sk.Description); n > 1024 {
			t.Errorf("%s: the description has %d bytes; the skill format allows 1024", sk.Name, n)
		}
	}
}
