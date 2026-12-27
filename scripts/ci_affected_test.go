package scripts

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// ciRepo is a small module: b imports a, c's test imports a, d reads a file of the web client and the sources of a.
func ciRepo(t *testing.T) (root string, git func(...string)) {
	t.Helper()
	for _, dependency := range []string{"python3", "git", "go"} {
		if _, err := exec.LookPath(dependency); err != nil {
			t.Skipf("%s unavailable", dependency)
		}
	}
	root = t.TempDir()
	git = func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	for name, body := range map[string]string{
		"go.mod":                    "module example.com/m\n\ngo 1.27\n",
		"internal/a/a.go":           "package a\n",
		"internal/a/testdata/x.txt": "x\n",
		"internal/b/b.go":           "package b\n\nimport _ \"example.com/m/internal/a\"\n",
		"internal/c/c.go":           "package c\n",
		"internal/c/c_test.go":      "package c\n\nimport _ \"example.com/m/internal/b\"\n",
		"internal/d/d.go":           "package d\n",
		"internal/d/d_test.go":      "package d\n\nvar files = []string{\"../../web/src/read.ts\", \"../a/*.go\"}\n",
		"internal/e/e.go":           "package e\n",
		"web/src/read.ts":           "1\n",
		"web/src/other.ts":          "1\n",
		"docs/page.md":              "1\n",
		"Dockerfile":                "FROM scratch\n",
	} {
		ciWrite(t, root, name, body)
	}
	git("init", "-q")
	git("add", "-A")
	git("commit", "-qm", "base")
	return root, git
}

func ciWrite(t *testing.T, root, name, body string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestAPullRequestRunsThePackagesItCanAffect(t *testing.T) {
	root, git := ciRepo(t)
	script, err := filepath.Abs("ci-affected.py")
	if err != nil {
		t.Fatal(err)
	}
	all := []string{"a", "b", "c", "d", "e"}
	for _, tc := range []struct {
		changed string
		want    []string
	}{
		{"internal/a/a.go", []string{"a", "b", "c", "d"}}, // c through its test's import of b; d reads a's sources
		{"internal/a/testdata/x.txt", []string{"a", "b", "c", "d"}},
		{"internal/b/b.go", []string{"b", "c"}},
		{"internal/e/e.go", []string{"e"}},
		{"web/src/read.ts", []string{"d"}},
		{"web/src/other.ts", nil},
		{"docs/page.md", nil},
		{"Dockerfile", all},
		{"something-new/config.json", all},
	} {
		ciWrite(t, root, tc.changed, "package "+filepath.Base(filepath.Dir(tc.changed))+"\n// changed\n")
		git("add", "-A")
		git("commit", "-qm", tc.changed)
		cmd := exec.Command("python3", script, "HEAD^1")
		cmd.Dir = root
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s: %v", tc.changed, err)
		}
		var got []string
		for _, line := range strings.Fields(string(out)) {
			got = append(got, strings.TrimPrefix(line, "example.com/m/internal/"))
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: ran %v, want %v", tc.changed, got, tc.want)
		}
		git("reset", "-q", "--hard", "HEAD^1")
	}
}

// Every suite in a list runs in exactly one shard, and the long ones are spread out.
func TestABrowserListIsSplitByTimeWithNothingLost(t *testing.T) {
	root := t.TempDir()
	ciWrite(t, root, "list.txt", "short 10\nlong 100\nunknown\nmiddle 50\n\nlonger 110\n")
	for _, name := range []string{"short", "long", "unknown", "middle", "longer"} {
		ciWrite(t, root, "web/tests/"+name+".e2e.mjs", "console.log('ran')\n")
	}
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node unavailable")
	}
	script, err := filepath.Abs("run-browser-suites.sh")
	if err != nil {
		t.Fatal(err)
	}
	for shard, want := range map[string][]string{"1": {"longer", "middle", "short"}, "2": {"long", "unknown"}} {
		cmd := exec.Command("sh", script, "--list", "list.txt", "--shard", shard, "--of", "2")
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("shard %s: %v\n%s", shard, err, out)
		}
		var got []string
		for line := range strings.Lines(string(out)) {
			if name, ok := strings.CutPrefix(strings.TrimSpace(line), "::group::"); ok {
				got = append(got, name)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("shard %s ran %v, want %v", shard, got, want)
		}
	}
}
