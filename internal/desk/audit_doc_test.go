package desk

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The audit is prose, but its IDs, code references, anchors and traceability are
// checked so a later edit cannot quietly break the record it claims to be.
const auditDoc = "../../docs/desk-terminal-ux-audit.md"

var (
	capabilityRow = regexp.MustCompile(`(?m)^\| C-(\d{3}) \|`)
	gapRow        = regexp.MustCompile(`(?m)^\| G-(\d{3}) \|`)
	workHeading   = regexp.MustCompile(`^### (W-\d{3}): .+$`)
	codeReference = regexp.MustCompile("`((?:web|internal|docs|scripts)/[^`\\s]+)` \\(`([^`]+)`\\)")
	markdownLink  = regexp.MustCompile(`\]\(#([^)]+)\)`)
	heading       = regexp.MustCompile(`(?m)^#{2,3} (.+)$`)
)

type auditWork struct {
	id   string
	body string
}

func auditWorkItems(doc string) []auditWork {
	lines := strings.Split(doc, "\n")
	var items []auditWork
	for i, line := range lines {
		match := workHeading.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		body := []string{line}
		for j := i + 1; j < len(lines); j++ {
			if strings.HasPrefix(lines[j], "### ") || strings.HasPrefix(lines[j], "## ") {
				break
			}
			body = append(body, lines[j])
		}
		items = append(items, auditWork{id: match[1], body: strings.Join(body, "\n")})
	}
	return items
}

func readAudit(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(auditDoc)
	if err != nil {
		t.Fatalf("read audit: %v", err)
	}
	return string(data)
}

func auditSlug(title string) string {
	title = strings.ToLower(title)
	var b strings.Builder
	for _, r := range title {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == ' ', r == '-', r == '_':
			b.WriteRune(r)
		}
	}
	return strings.ReplaceAll(b.String(), " ", "-")
}

func TestAuditDocumentSectionsAreInOrder(t *testing.T) {
	doc := readAudit(t)
	sections := []string{
		"## 1. Scope, comparison set and method",
		"## 2. Capability inventory",
		"## 3. Feature matrix",
		"## 4. Gap summary",
		"## 5. P0/P1/P2 work-off plan",
		"## 6. Independent implementation streams",
		"## 7. Product decisions and out-of-repository constraints",
	}
	at := 0
	for _, section := range sections {
		found := strings.Index(doc[at:], section)
		if found < 0 {
			t.Fatalf("section %q is missing or out of order", section)
		}
		at += found + len(section)
	}
}

func TestAuditDocumentAnchorsResolve(t *testing.T) {
	doc := readAudit(t)
	slugs := map[string]bool{}
	for _, match := range heading.FindAllStringSubmatch(doc, -1) {
		slugs[auditSlug(match[1])] = true
	}
	if len(slugs) == 0 {
		t.Fatal("no headings to anchor")
	}
	if len(markdownLink.FindAllStringSubmatch(doc, -1)) == 0 {
		t.Fatal("expected at least one in-document link")
	}
	for _, match := range markdownLink.FindAllStringSubmatch(doc, -1) {
		if !slugs[match[1]] {
			t.Errorf("link #%s has no heading", match[1])
		}
	}
}

func TestAuditCapabilityIDsAreContiguous(t *testing.T) {
	doc := readAudit(t)
	rows := capabilityRow.FindAllStringSubmatch(doc, -1)
	if len(rows) == 0 {
		t.Fatal("no capability rows")
	}
	for i, row := range rows {
		want := fmt.Sprintf("%03d", i+1)
		if row[1] != want {
			t.Fatalf("capability %d is C-%s, want C-%s", i+1, row[1], want)
		}
	}
	if len(rows) != 36 {
		t.Fatalf("capability inventory has %d rows, want 36 (C-001..C-036)", len(rows))
	}
}

func TestAuditInventoryStatusesAreKnown(t *testing.T) {
	doc := readAudit(t)
	for _, line := range strings.Split(doc, "\n") {
		if !strings.HasPrefix(line, "| C-") {
			continue
		}
		cells := strings.Split(line, "|")
		if len(cells) < 5 {
			t.Fatalf("inventory row is too short: %s", line)
		}
		status := strings.TrimSpace(cells[3])
		switch status {
		case "Present", "Partial", "Not found in repo":
		default:
			t.Errorf("capability has unknown status %q: %s", status, line)
		}
	}
}

func TestAuditMatrixValuesAreKnown(t *testing.T) {
	doc := readAudit(t)
	start := strings.Index(doc, "## 3. Feature matrix")
	end := strings.Index(doc, "## 4. Gap summary")
	if start < 0 || end < 0 || end <= start {
		t.Fatal("matrix section is missing")
	}
	known := map[string]bool{"Present": true, "Partial": true, "Absent": true, "Not verified": true}
	rows := 0
	for _, line := range strings.Split(doc[start:end], "\n") {
		if !strings.HasPrefix(line, "| ") || strings.Contains(line, "---") {
			continue
		}
		cells := strings.Split(line, "|")
		if len(cells) != 9 {
			continue
		}
		if strings.TrimSpace(cells[1]) == "Capability" {
			continue
		}
		rows++
		for _, cell := range cells[2:8] {
			value := strings.TrimSpace(cell)
			if !known[value] {
				t.Errorf("matrix has unknown value %q: %s", value, line)
			}
		}
	}
	if rows < 15 {
		t.Fatalf("feature matrix has %d rows, want at least 15", rows)
	}
}

func TestAuditGapsAndWorkItemsAreTraceable(t *testing.T) {
	doc := readAudit(t)
	gaps := gapRow.FindAllStringSubmatch(doc, -1)
	if len(gaps) == 0 {
		t.Fatal("no gap rows")
	}
	gapIDs := map[string]bool{}
	for i, row := range gaps {
		want := fmt.Sprintf("%03d", i+1)
		if row[1] != want {
			t.Fatalf("gap %d is G-%s, want G-%s", i+1, row[1], want)
		}
		gapIDs["G-"+row[1]] = true
	}
	if len(gaps) != 10 {
		t.Fatalf("gap register has %d rows, want 10 (G-001..G-010)", len(gaps))
	}

	work := auditWorkItems(doc)
	if len(work) == 0 {
		t.Fatal("no work items")
	}
	if len(work) != 10 {
		t.Fatalf("work plan has %d items, want 10 (W-001..W-010)", len(work))
	}
	workIDs := map[string]bool{}
	gapClaim := map[string]string{}
	for i, item := range work {
		want := fmt.Sprintf("W-%03d", i+1)
		if item.id != want {
			t.Fatalf("work item %d is %s, want %s", i+1, item.id, want)
		}
		workIDs[item.id] = true
		section := item.body
		for _, label := range []string{"**Gaps:**", "**Behaviour:**", "**Owned files:**", "**Depends on:**", "**Acceptance criteria:**", "**Verification:**"} {
			if !strings.Contains(section, label) {
				t.Errorf("%s is missing %s", item.id, label)
			}
		}
		lower := strings.ToLower(section)
		for _, word := range []string{"**given**", "**when**", "**then**"} {
			if !strings.Contains(lower, word) {
				t.Errorf("%s has no %s clause", item.id, word)
			}
		}
		if !regexp.MustCompile("`[^`]*(?:go test|npm run|node tests/)[^`]*`").MatchString(section) {
			t.Errorf("%s has no runnable verification command", item.id)
		}
		line := regexp.MustCompile(`(?m)^- \*\*Gaps:\*\* (.*)$`).FindStringSubmatch(section)
		if len(line) != 2 {
			t.Errorf("%s has no Gaps line", item.id)
			continue
		}
		if !regexp.MustCompile(`G-\d{3}`).MatchString(line[1]) && !strings.Contains(line[1], "None") {
			t.Errorf("%s names no gap", item.id)
		}
		for _, id := range regexp.MustCompile(`G-\d{3}`).FindAllString(line[1], -1) {
			if !gapIDs[id] {
				t.Errorf("%s links missing gap %s", item.id, id)
			}
			if prev, ok := gapClaim[id]; ok && prev != item.id {
				t.Errorf("%s claims %s, already claimed by %s", item.id, id, prev)
			}
			gapClaim[id] = item.id
		}
	}

	// Each gap row names a work item that exists and claims it back.
	seen := map[string]int{}
	for _, line := range strings.Split(doc, "\n") {
		if !strings.HasPrefix(line, "| G-") {
			continue
		}
		cells := strings.Split(line, "|")
		if len(cells) < 10 {
			t.Fatalf("gap row is too short: %s", line)
		}
		id := strings.TrimSpace(cells[1])
		priority, effort, risk := strings.TrimSpace(cells[2]), strings.TrimSpace(cells[6]), strings.TrimSpace(cells[7])
		if priority != "P0" && priority != "P1" && priority != "P2" {
			t.Errorf("%s has unknown priority %q", id, priority)
		}
		if effort != "S" && effort != "M" && effort != "L" {
			t.Errorf("%s has unknown effort %q", id, effort)
		}
		if !strings.HasPrefix(risk, "Low") && !strings.HasPrefix(risk, "Medium") && !strings.HasPrefix(risk, "High") {
			t.Errorf("%s has unknown risk %q", id, risk)
		}
		linked := strings.TrimSpace(cells[8])
		if !workIDs[linked] {
			t.Errorf("%s links missing work item %q", id, linked)
		}
		if claim, ok := gapClaim[id]; !ok {
			t.Errorf("%s is claimed by no work item", id)
		} else if claim != linked {
			t.Errorf("%s links %s but is claimed by %s", id, linked, claim)
		}
		seen[id]++
	}
	for id, count := range seen {
		if count != 1 {
			t.Errorf("%s appears in %d gap rows, want 1", id, count)
		}
	}
}

func TestAuditCodeReferencesExist(t *testing.T) {
	doc := readAudit(t)
	refs := codeReference.FindAllStringSubmatch(doc, -1)
	if len(refs) == 0 {
		t.Fatal("no code references")
	}
	for _, ref := range refs {
		path, symbol := ref[1], ref[2]
		full := filepath.Join("..", "..", filepath.FromSlash(path))
		body, err := os.ReadFile(full)
		if err != nil {
			t.Errorf("%s does not exist: %v", path, err)
			continue
		}
		if !strings.Contains(string(body), symbol) {
			t.Errorf("%s does not contain %q", path, symbol)
		}
	}
}

func TestAuditUsesRoleLabelsOnly(t *testing.T) {
	doc := readAudit(t)
	for _, role := range []string{"| S |", "| C |", "| E |", "| M |", "| T |"} {
		if !strings.Contains(doc, role) {
			t.Errorf("audit is missing the %s role row", role)
		}
	}
	if regexp.MustCompile(`\]\(https?://`).MatchString(doc) {
		t.Error("audit carries a source URL; the naming rule keeps links in the design record")
	}
}

func TestAuditStaysOutOfThePublicDocsBuild(t *testing.T) {
	data, err := os.ReadFile("../../mkdocs.yml")
	if err != nil {
		t.Fatalf("read mkdocs.yml: %v", err)
	}
	if !strings.Contains(string(data), "\n  desk-terminal-ux-audit.md\n") {
		t.Fatal("audit is not excluded from the public docs build")
	}
}
