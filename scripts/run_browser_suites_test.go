package scripts

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// A suite that hangs is stopped at its own limit and named, a failing one is named as failed, and the rest still run.
func TestAHungBrowserSuiteIsStoppedByNameAndTheRestStillRun(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the shell script targets Linux and macOS")
	}
	for _, dependency := range []string{"sh", "node", "timeout"} {
		if _, err := exec.LookPath(dependency); err != nil {
			t.Skipf("%s unavailable", dependency)
		}
	}
	// The suites below get one second each. A first start of node on a fresh runner can take longer than that, and then
	// the hung suite is stopped before it has written anything.
	if out, err := exec.Command("node", "-e", "0").CombinedOutput(); err != nil {
		t.Fatalf("node does not run: %v\n%s", err, out)
	}
	root := t.TempDir()
	tests := filepath.Join(root, "web", "tests")
	if err := os.MkdirAll(tests, 0755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		// Stands in for Playwright, which writes its record of each browser call to DEBUG_FILE when DEBUG names pw:api.
		"hangs":  "import fs from 'node:fs'; if (process.env.DEBUG.split(',').includes('pw:api')) fs.writeFileSync(process.env.DEBUG_FILE, 'pw:api => page.click started\\n'); console.log('started'); setInterval(() => {}, 1000)\n",
		"fails":  "console.log('broke'); process.exit(1)\n",
		"passes": "console.log('passes ran')\n",
	} {
		if err := os.WriteFile(filepath.Join(tests, name+".e2e.mjs"), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	script, err := filepath.Abs("run-browser-suites.sh")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", script, "hangs", "fails", "passes")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "REET_SUITE_SECONDS=1")
	began := time.Now()
	out, err := cmd.CombinedOutput()
	text := string(out)
	if err == nil {
		t.Fatalf("the run passed with a hung and a failing suite:\n%s", text)
	}
	if time.Since(began) > 30*time.Second {
		t.Fatalf("the hung suite was not stopped at its limit (took %s)", time.Since(began))
	}
	for _, want := range []string{
		"::error title=hangs timed out::web/tests/hangs.e2e.mjs ran for more than 1 s",
		"started",
		"The last browser calls web/tests/hangs.e2e.mjs made",
		"pw:api => page.click started",
		"::error title=fails failed::",
		"passes ran",
		"Failed: hangs fails",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("output lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "title=fails timed out") {
		t.Errorf("an ordinary failure was reported as a time-out:\n%s", text)
	}
}
