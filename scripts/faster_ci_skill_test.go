package scripts

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const fasterCI = "../internal/api/builtin_skills/reet-faster-ci/"

func runScript(t *testing.T, dir, name string, args ...string) (string, error) {
	t.Helper()
	if _, err := exec.LookPath(name); err != nil {
		t.Skipf("%s unavailable", name)
	}
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// People copy the scripts in recipes.md as they stand, so they are run as they stand.
func TestTheFasterCIRecipesWork(t *testing.T) {
	recipes, err := os.ReadFile(filepath.Join(fasterCI, "recipes.md"))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	names := map[string]string{
		"# Says which jobs a pull request needs":         "scripts/ci-scope.sh",
		`script=$(realpath "$(dirname "$0")/ci-scope.sh`: "scripts/ci-scope.test.sh",
		"# Prints the test files of shard":               "scripts/ci-shard.sh",
	}
	for _, block := range regexp.MustCompile("(?s)```bash\n(.*?)```").FindAllStringSubmatch(string(recipes), -1) {
		for mark, name := range names {
			if strings.Contains(block[1], mark) {
				ciWrite(t, root, name, block[1])
				delete(names, mark)
			}
		}
	}
	if len(names) != 0 {
		t.Fatalf("recipes.md no longer has %v", names)
	}
	if out, err := runScript(t, root, "bash", "scripts/ci-scope.test.sh"); err != nil {
		t.Fatalf("the scope recipe fails its own cases: %v\n%s", err, out)
	}

	ciWrite(t, root, "scripts/ci-test-times.txt", "300 tests/e2e/a.spec.ts\n200 tests/e2e/b c.spec.ts\n9 tests/e2e/gone.spec.ts\n")
	for _, file := range []string{"a", "b c", "d", "e"} {
		ciWrite(t, root, "tests/e2e/"+file+".spec.ts", "")
	}
	for shard, want := range map[string]string{"1": "tests/e2e/a.spec.ts", "2": "tests/e2e/b c.spec.ts tests/e2e/d.spec.ts tests/e2e/e.spec.ts"} {
		out, err := runScript(t, root, "bash", "scripts/ci-shard.sh", shard, "2")
		if got := strings.Join(strings.Fields(out), " "); err != nil || got != want {
			t.Errorf("shard %s of 2 = %q (%v), want %q", shard, got, err, want)
		}
	}
	if out, err := runScript(t, root, "bash", "scripts/ci-shard.sh", "5", "5"); err == nil {
		t.Errorf("an empty shard passed: %s", out)
	}
}

// The base for a push to the default branch, asked of a gh that answers from these runs through the recipe's own --jq.
func TestTheFasterCIBaseIsTheLastRunUnlessItFailed(t *testing.T) {
	recipes, err := os.ReadFile(filepath.Join(fasterCI, "recipes.md"))
	if err != nil {
		t.Fatal(err)
	}
	recipe := regexp.MustCompile("(?s)```bash\n(gh api [^`]*max_by.*?)```").FindStringSubmatch(string(recipes))
	if recipe == nil {
		t.Fatal("recipes.md no longer says how to find the base")
	}
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq unavailable")
	}
	run := func(number, event, conclusion string) string {
		return `{"run_number":` + number + `,"event":"` + event + `","conclusion":"` + conclusion + `","head_sha":"sha` + number + `"}`
	}
	for name, tc := range map[string]struct{ runs, want string }{
		"a run replaced in the queue is passed over": {run("8", "push", "cancelled") + "," + run("7", "push", "success"), "sha7"},
		"a run that failed leaves no base":           {run("8", "push", "failure") + "," + run("7", "push", "success"), ""},
		"so does one behind a replaced run":          {run("8", "push", "cancelled") + "," + run("7", "push", "timed_out") + "," + run("6", "push", "success"), ""},
		"a later run is not a base":                  {run("10", "push", "success") + "," + run("7", "push", "success"), "sha7"},
		"a fork's branch called main is not ours":    {run("8", "pull_request", "success") + "," + run("7", "push", "success"), "sha7"},
		"nothing earlier leaves no base":             {"", ""},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			ciWrite(t, root, "runs.json", `{"workflow_runs":[`+tc.runs+`]}`)
			script := `gh() { while [ "$1" != --jq ]; do shift; done; jq -r "$2" runs.json; }` + "\nGITHUB_REPOSITORY=o/r GITHUB_RUN_NUMBER=9\n" + recipe[1]
			out, err := runScript(t, root, "bash", "-euc", script)
			if got := strings.TrimSpace(out); err != nil || got != tc.want {
				t.Errorf("base = %q (%v), want %q", got, err, tc.want)
			}
		})
	}
}

// One commit: an earlier run holds it for 30 s, lint waits 10 s and runs 60 s, then e2e waits 120 s for a runner and runs
// 300 s. A job cancelled in the queue has a start and an end, but never ran.
func TestTheFasterCITimingsTellWaitingFromRunning(t *testing.T) {
	saved := filepath.Join(t.TempDir(), "runs.json")
	job := func(name, conclusion, created, started, completed string) string {
		return `{"name":"` + name + `","conclusion":"` + conclusion + `","labels":["pool"],"steps":[],"created_at":"2026-01-01T10:` + created +
			`Z","started_at":"2026-01-01T10:` + started + `Z","completed_at":"2026-01-01T10:` + completed + `Z"}`
	}
	runs := `[{"sha":"a","runs":[{"id":1,"name":"CI","created_at":"2026-01-01T10:00:00Z","run_attempt":1,"jobs":[` +
		job("lint", "success", "00:30", "00:40", "01:40") + "," + job("e2e", "success", "01:40", "03:40", "08:40") +
		"," + job("gone", "cancelled", "00:30", "00:30", "09:00") +
		`,{"name":"off","conclusion":"skipped","labels":[],"steps":null,"created_at":null,"started_at":null,"completed_at":null}]}]}]`
	if err := os.WriteFile(saved, []byte(runs), 0644); err != nil {
		t.Fatal(err)
	}
	script, err := filepath.Abs(filepath.Join(fasterCI, "ci-timings.py"))
	if err != nil {
		t.Fatal(err)
	}
	out, err := runScript(t, "", "python3", script, "--from", saved)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{"last job's end: 8m40s", "for an earlier run: 2m40s", "chain of jobs, running: 6m00s", "| CI / e2e | 1 | 2m00s |", "| pool | 2 | 1m05s | 2m00s | 6.0 |", "call this a sample"} {
		if !strings.Contains(out, want) {
			t.Errorf("the report has no %q:\n%s", want, out)
		}
	}
}
