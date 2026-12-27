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
	} {
		r.in.Issue = &bad
		if _, err := r.s.CreateOutcome(r.p.UserID, r.in); !refused(err) {
			t.Error(name, err)
		}
	}
	r.in.Issue = &store.GafferIssue{Repo: "acme/site", Number: 9, Title: " Export "}
	made, err := r.s.CreateOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	if want := (store.GafferIssue{Repo: "Acme/site", Number: 9, Title: "Export"}); made.Issue == nil || *made.Issue != want {
		t.Fatalf("%+v", made.Issue)
	}
}
