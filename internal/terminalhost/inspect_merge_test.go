package terminalhost

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// A merged pull request whose branch GitHub deleted is still read by its number,
// or found among the branch's closed pull requests and then read by number.
func TestInspectFindsAMergedPullRequestAfterItsBranchIsGone(t *testing.T) {
	home, repo := inspectRepo(t)
	bin := filepath.Join(home, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(home, "gh.log")
	merged := `{"number":9,"title":"Build","url":"https://github.com/o/r/pull/9","state":"MERGED","mergedAt":"2026-11-04T09:00:00Z","headRefOid":"` + strings.Repeat("b", 40) + `","headRefName":"feature","statusCheckRollup":[]}`
	os.WriteFile(filepath.Join(bin, "merged.json"), []byte(merged), 0600)
	os.WriteFile(filepath.Join(bin, "list.json"), []byte(`[{"number":9,"createdAt":"2026-11-01T10:00:00Z"}]`), 0600)
	script := "#!/bin/sh\necho \"$*\" >> " + log + "\ncase \"$1 $2\" in\n" +
		"  'pr view') case \"$3\" in feature) echo 'no pull requests found' >&2; exit 1 ;; 9) cat " + filepath.Join(bin, "merged.json") + " ;; *) echo 'no pull requests found' >&2; exit 1 ;; esac ;;\n" +
		"  'pr list') cat " + filepath.Join(bin, "list.json") + " ;;\n" +
		"esac\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	git := inspectOriginRepo(t, repo)

	r := inspectGitHub(context.Background(), repo, git, terminalproto.InspectResult{Branch: "feature"}, nil, 0)
	assertInspect(t, r)
	if r.Pull == nil || r.Pull.Number != 9 || r.Pull.State != "MERGED" || r.Pull.MergedAt == 0 || r.Pull.HeadOID != strings.Repeat("b", 40) {
		t.Fatalf("merged pull after branch deletion: %+v", r.Pull)
	}
	calls := strings.Join(ghCalls(t, log), "\n")
	if !strings.Contains(calls, "pr list") || !strings.Contains(calls, "pr view 9") || !strings.Contains(calls, "--state all") {
		t.Fatalf("fallback calls: %q", calls)
	}

	// Once the controller knows the number, the branch is not asked about at all.
	os.WriteFile(log, nil, 0600)
	r = inspectGitHub(context.Background(), repo, git, terminalproto.InspectResult{Branch: "feature"}, nil, 9)
	assertInspect(t, r)
	if r.Pull == nil || r.Pull.Number != 9 || r.Reason != "" {
		t.Fatalf("known pull number: %+v", r)
	}
	calls = strings.Join(ghCalls(t, log), "\n")
	if strings.Contains(calls, "pr list") || !strings.Contains(calls, "pr view 9") {
		t.Fatalf("known number calls: %q", calls)
	}

	// A detached checkout after the branch is gone is still read by number.
	r = inspectGitHub(context.Background(), repo, git, terminalproto.InspectResult{}, nil, 9)
	assertInspect(t, r)
	if r.Pull == nil || r.Pull.Number != 9 || r.Reason != "" {
		t.Fatalf("known number on detached head: %+v", r)
	}
}

// A closed pull request is never reported as merged, and a temporary GitHub
// failure is an unreadable answer rather than a merge.
func TestInspectClosedUnmergedAndFailedPullReads(t *testing.T) {
	home, repo := inspectRepo(t)
	bin := filepath.Join(home, "bin")
	os.Mkdir(bin, 0700)
	fail := filepath.Join(home, "fail")
	closed := `{"number":7,"title":"Build","url":"https://github.com/o/r/pull/7","state":"CLOSED","mergedAt":null,"headRefOid":"` + strings.Repeat("a", 40) + `","statusCheckRollup":[]}`
	os.WriteFile(filepath.Join(bin, "closed.json"), []byte(closed), 0600)
	script := "#!/bin/sh\n" +
		"if [ -f " + fail + " ]; then cat " + fail + " >&2; exit 1; fi\n" +
		"case \"$1 $2\" in\n" +
		"  'pr view') cat " + filepath.Join(bin, "closed.json") + " ;;\n" +
		"  'pr list') echo '[]' ;;\n" +
		"esac\n"
	os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0700)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	git := inspectOriginRepo(t, repo)

	r := inspectGitHub(context.Background(), repo, git, terminalproto.InspectResult{Branch: "feature"}, nil, 0)
	assertInspect(t, r)
	if r.Pull == nil || r.Pull.State != "CLOSED" || r.Pull.MergedAt != 0 {
		t.Fatalf("closed unmerged pull: %+v", r.Pull)
	}

	for _, message := range []string{"network unavailable", "API rate limit exceeded"} {
		os.WriteFile(fail, []byte(message), 0600)
		r = inspectGitHub(context.Background(), repo, git, terminalproto.InspectResult{Branch: "feature"}, nil, 7)
		assertInspect(t, r)
		if r.Pull != nil || r.Reason != "github_unavailable" {
			t.Fatalf("failed read (%q) reported as a merge: %+v", message, r)
		}
	}
}
