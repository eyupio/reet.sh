package clineusage

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func collect(t *testing.T, root string) Report {
	t.Helper()
	return Collect([]string{root})
}

func wantTotals(t *testing.T, got Totals, input, output, cacheWrite, cacheRead int64) {
	t.Helper()
	if got.Input != input || got.Output != output || got.CacheWrite != cacheWrite || got.CacheRead != cacheRead || got.Total != input+output {
		t.Fatalf("totals = %+v, want input %d output %d cache write %d cache read %d", got, input, output, cacheWrite, cacheRead)
	}
}

func findModel(t *testing.T, report Report, model string) Totals {
	t.Helper()
	for _, row := range report.Models {
		if row.Model == model {
			return row.Totals
		}
	}
	t.Fatalf("model %q not in %+v", model, report.Models)
	return Totals{}
}

// Only a completed, complete request is counted. A partial request, a subagent
// entry, deleted requests, malformed text and a missing counter are each
// skipped and counted; a request with no recorded model still counts, under
// Unknown model, because its tokens are real.
func TestExtensionCountsOnlyCompleteRequests(t *testing.T) {
	report := collect(t, "testdata/extension/skips")
	wantTotals(t, report.Totals, 109, 29, 5, 3)
	if report.Tasks != 1 || report.Skipped != 5 {
		t.Fatalf("tasks %d skipped %d, want 1 and 5", report.Tasks, report.Skipped)
	}
	wantTotals(t, findModel(t, report, "model-a"), 100, 20, 5, 3)
	wantTotals(t, findModel(t, report, UnknownModel), 9, 9, 0, 0)
}

// A request skipped on a day outside the selected period is not a skipped record of that period. A record with no
// date (a file that does not parse) cannot be placed, so it is counted in every period.
func TestSkippedRecordsAreOnlyThoseInTheSelectedPeriod(t *testing.T) {
	day := time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC)
	period := func(root string, from time.Time) Report {
		return CollectRange([]string{root}, from.UnixMilli(), from.AddDate(0, 0, 1).UnixMilli(), time.UTC)
	}
	if got := period("testdata/extension/skips", day); got.Tasks != 1 || got.Skipped != 5 {
		t.Fatalf("the day of the records: tasks %d skipped %d, want 1 and 5", got.Tasks, got.Skipped)
	}
	if got := period("testdata/extension/skips", day.AddDate(0, 0, 1)); got.Tasks != 0 || got.Skipped != 0 {
		t.Fatalf("the next day: tasks %d skipped %d, want 0 and 0", got.Tasks, got.Skipped)
	}

	root := t.TempDir()
	dir := filepath.Join(root, "broken")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, uiMessagesFile), `{not json`)
	if got := period(root, day.AddDate(0, 0, 1)); got.Skipped != 1 {
		t.Fatalf("a file with no date: skipped %d, want 1 in any period", got.Skipped)
	}
}

// A request with no model of its own takes the task's only metadata model; with
// several metadata models it is grouped under the unknown label instead.
func TestExtensionModelFallback(t *testing.T) {
	one := collect(t, "testdata/extension/metadata-one")
	wantTotals(t, one.Totals, 7, 3, 1, 2)
	wantTotals(t, findModel(t, one, "meta-model"), 7, 3, 1, 2)

	many := collect(t, "testdata/extension/metadata-many")
	wantTotals(t, many.Totals, 7, 3, 1, 2)
	wantTotals(t, findModel(t, many, UnknownModel), 7, 3, 1, 2)
}

// When the message metrics add up to the manifest, the session keeps its
// per-request days and models.
func TestCLIIntactMessagesSplitByDayAndModel(t *testing.T) {
	report := collect(t, "testdata/cli/equal")
	wantTotals(t, report.Totals, 300, 30, 10, 20)
	if report.From != "2026-11-05" || report.To != "2026-11-06" || len(report.Days) != 2 {
		t.Fatalf("range %s..%s days %+v", report.From, report.To, report.Days)
	}
	wantTotals(t, report.Days[0].Totals, 100, 10, 5, 5)
	wantTotals(t, report.Days[1].Totals, 200, 20, 5, 15)
	wantTotals(t, findModel(t, report, "m1"), 100, 10, 5, 5)
	wantTotals(t, findModel(t, report, "m2"), 200, 20, 5, 15)
	if report.Tasks != 1 || report.Skipped != 0 {
		t.Fatalf("tasks %d skipped %d", report.Tasks, report.Skipped)
	}
}

// After compaction the message sums exceed the manifest, so the manifest total
// wins and the session is not split across days.
func TestCLICompactedSessionUsesManifest(t *testing.T) {
	report := collect(t, "testdata/cli/compaction")
	wantTotals(t, report.Totals, 300, 30, 10, 20)
	if len(report.Days) != 1 || report.Days[0].Date != "2026-11-05" {
		t.Fatalf("days %+v", report.Days)
	}
	wantTotals(t, findModel(t, report, "manifest-model"), 300, 30, 10, 20)
	if len(report.Models) != 1 {
		t.Fatalf("models %+v, want only the manifest model", report.Models)
	}
}

// A session with only a manifest is still counted.
func TestCLIManifestOnlySessionCounted(t *testing.T) {
	report := collect(t, "testdata/cli/manifestonly")
	wantTotals(t, report.Totals, 50, 5, 1, 2)
	if report.From != "2026-11-05" || report.To != "2026-11-05" || report.Tasks != 1 {
		t.Fatalf("range %s..%s tasks %d", report.From, report.To, report.Tasks)
	}
}

// A malformed file and an empty file beside a healthy task leave the healthy
// task counted and add one each to Skipped.
func TestMalformedNeighboursDoNotHideHealthyTask(t *testing.T) {
	root := t.TempDir()
	write := func(name, body string) {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, uiMessagesFile), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("healthy", `[{"say":"api_req_started","ts":1793872800000,"text":"{\"tokensIn\":10,\"tokensOut\":2,\"cacheWrites\":1,\"cacheReads\":4,\"modelInfo\":{\"id\":\"m\"}}"}]`)
	write("malformed", `{not json`)
	write("empty", "")
	report := collect(t, root)
	wantTotals(t, report.Totals, 10, 2, 1, 4)
	if report.Tasks != 1 || report.Skipped != 2 {
		t.Fatalf("tasks %d skipped %d, want 1 and 2", report.Tasks, report.Skipped)
	}
}

func TestDiscoverHonoursOverridesAndDedupes(t *testing.T) {
	home := t.TempDir()
	config := filepath.Join(home, ".config")

	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("CLINE_DIR", "")
	t.Setenv("CLINE_DATA_DIR", filepath.Join(home, "only-data"))
	got := Discover()
	if len(got) != 1 || got[0] != filepath.Join(home, "only-data") {
		t.Fatalf("CLINE_DATA_DIR roots %v", got)
	}

	t.Setenv("CLINE_DATA_DIR", "")
	t.Setenv("CLINE_DIR", filepath.Join(home, "custom-cline"))
	got = Discover()
	want := []string{
		filepath.Join(config, "Code", "User", "globalStorage", "saoudrizwan.claude-dev", "tasks"),
		filepath.Join(config, "Cursor", "User", "globalStorage", "saoudrizwan.claude-dev", "tasks"),
		filepath.Join(config, "VSCodium", "User", "globalStorage", "saoudrizwan.claude-dev", "tasks"),
		filepath.Join(home, "custom-cline", "data"),
	}
	if len(got) != len(want) {
		t.Fatalf("roots %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("root %d = %q, want %q", i, got[i], want[i])
		}
	}

	t.Setenv("CLINE_DIR", "")
	got = Discover()
	if got[len(got)-1] != filepath.Join(home, ".cline", "data") {
		t.Fatalf("default CLI root %v", got)
	}

	if deduped := dedupe([]string{filepath.Join(home, "a"), filepath.Join(home, "a") + string(filepath.Separator)}); len(deduped) != 1 {
		t.Fatalf("dedupe %v", deduped)
	}
}

// Days run in date order, models by size, and both storage layouts in one root
// are read together.
func TestReportOrderingAndBothLayouts(t *testing.T) {
	report := collect(t, "testdata/root")
	wantTotals(t, report.Totals, 100, 10, 0, 0)
	if report.From != "2026-11-06" || report.To != "2026-11-06" || len(report.Days) != 1 {
		t.Fatalf("range %s..%s days %+v", report.From, report.To, report.Days)
	}
	if len(report.Models) != 2 || report.Models[0].Model != "root-model" || report.Models[1].Model != "root-ext" {
		t.Fatalf("models %+v, want root-model before root-ext by size", report.Models)
	}
	if report.Tasks != 2 {
		t.Fatalf("tasks %d, want 2", report.Tasks)
	}
}

// A truncated manifest does not hide a message file that still has usage: the
// malformed manifest is counted as skipped and the messages are read.
func TestCLITruncatedManifestKeepsReadableMessages(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "sessions", "s1")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "s1.json"), `{"session_id":"s1"`)
	writeFile(t, filepath.Join(dir, "s1.messages.json"), `{"messages":[{"ts":1793872800000,"modelInfo":{"id":"m1"},"metrics":{"inputTokens":10,"outputTokens":2}}]}`)
	report := collect(t, root)
	wantTotals(t, report.Totals, 10, 2, 0, 0)
	wantTotals(t, findModel(t, report, "m1"), 10, 2, 0, 0)
	if report.Tasks != 1 || report.Skipped != 1 {
		t.Fatalf("tasks %d skipped %d, want 1 and 1", report.Tasks, report.Skipped)
	}
}

// A session whose messages carry no metrics contributes no task, so the count
// stays honest when the history has nothing to add.
func TestCLIMessagesWithoutMetricsAreNotATask(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "sessions", "s1")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "s1.json"), `{"session_id":"s1","started_at":"2026-11-05T00:00:00Z"}`)
	writeFile(t, filepath.Join(dir, "s1.messages.json"), `{"messages":[{"ts":1793872800000,"modelInfo":{"id":"m1"}}]}`)
	report := collect(t, root)
	wantTotals(t, report.Totals, 0, 0, 0, 0)
	if report.Tasks != 0 {
		t.Fatalf("tasks %d, want 0", report.Tasks)
	}
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
