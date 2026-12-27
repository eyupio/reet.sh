package gaffer

import (
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
)

// An outcome remembers the issue it was started from, which has to be one of
// its project's repository.
func TestOutcomeRemembersItsGitHubIssue(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	refused := func(err error) bool { return err != nil && strings.Contains(err.Error(), "GitHub issue") }
	r.in.Issue = &store.GafferIssue{Repo: "acme/site", Number: 9, Title: "Export"}
	if _, err := r.s.CreateOutcome(r.p.UserID, r.in); !refused(err) {
		t.Fatal(err, "an issue was taken for a project with no known repository")
	}
	if err := r.st.SetFolderProjectRemoteFor(r.p.UserID, r.project.ID, r.project.Host, r.project.Dir, "Acme/site", time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string]store.GafferIssue{
		"another repository": {Repo: "acme/other", Number: 9, Title: "Export"},
		"no number":          {Repo: "acme/site", Title: "Export"},
		"two lines":          {Repo: "acme/site", Number: 9, Title: "Export\nit"},
		"no title":           {Repo: "acme/site", Number: 9, Title: " "},
		"no revision":        {Repo: "acme/site", Number: 9, Title: "Export", Revision: "not one"},
	} {
		r.in.Issue = &bad
		if _, err := r.s.CreateOutcome(r.p.UserID, r.in); !refused(err) {
			t.Error(name, err)
		}
	}
	r.in.Issue = &store.GafferIssue{Repo: "acme/site", Number: 9, Title: " Export ", Revision: "0a1b"}
	made, err := r.s.CreateOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	if want := (store.GafferIssue{Repo: "Acme/site", Number: 9, Title: "Export", Revision: "0a1b"}); made.Issue == nil || *made.Issue != want {
		t.Fatalf("%+v", made.Issue)
	}
}

// The stage that raises the pull request is told to name the issue: to close it
// when it is the outcome's one pipeline, and only to name it when there are more.
func TestThePullRequestNamesItsGitHubIssue(t *testing.T) {
	item := store.GafferOutcomeSession{Prompt: strings.Repeat("Do it. ", MaxOutcomePromptBytes/7), Stages: []store.GafferOutcomeStage{{Kind: "code"}, {Kind: "pr"}, {Kind: "babysit"}}}
	o := store.GafferOutcome{Issue: &store.GafferIssue{Repo: "acme/site", Number: 9, Title: "Export"}, Sessions: []store.GafferOutcomeSession{item}}
	prompt := func(n int) string {
		t.Helper()
		text, ok := stagePrompt(o, item, n)
		if !ok || len(text) > MaxOutcomePromptBytes {
			t.Fatal(ok, len(text))
		}
		return text
	}
	if got := prompt(1); !strings.Contains(got, "“Closes acme/site#9”") {
		t.Fatal(got[len(got)-600:])
	}
	for _, n := range []int{0, 2} {
		if strings.Contains(prompt(n), "acme/site#9") {
			t.Error("stage", n, "raises no pull request")
		}
	}
	o.Sessions = append(o.Sessions, item)
	if got := prompt(1); !strings.Contains(got, "“For acme/site#9”") || strings.Contains(got, "Closes acme/site#9") {
		t.Fatal(got[len(got)-600:])
	}
	o.Issue = nil
	if got := prompt(1); strings.Contains(got, "GitHub issue") {
		t.Fatal(got[len(got)-600:])
	}
}
