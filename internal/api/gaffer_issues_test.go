package api

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func issueCaps() terminalproto.Capabilities {
	caps := repoListCaps()
	caps.RepoIssues = true
	return caps
}

// issueProject is a repository project on the fixture's machine with an issue label.
func issueProject(t *testing.T, f *browseAPI) store.FolderProject {
	t.Helper()
	// The server reads by itself as it starts: a late one would read this project over the test's own reads.
	<-f.srv.s.issues.ready
	p, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent, Dir: "/home/dev/site", Name: "site", IsRepo: true, Origin: "acme/site", IssueLabel: "reet"})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func (f *browseAPI) issueList(t *testing.T) *issuesView {
	t.Helper()
	v, err := f.srv.s.issuesFor(f.uid)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestLabelledIssuesWaitOnTheFactoryPage(t *testing.T) {
	f := browseAPIFixture(t, issueCaps())
	now := time.UnixMilli(1_800_000_000_000)
	f.srv.s.readIssues(now)
	if f.issueList(t) != nil || len(f.sentRequests()) != 0 {
		t.Fatal("issues were read though no project shows them")
	}
	p := issueProject(t, f)
	listing := terminalproto.RepoIssuesResult{Issues: []terminalproto.RepoIssue{{Number: 9, Title: "Export", Author: "ada", UpdatedAt: 5, Open: true, Labelled: true}}, More: true}
	f.answering(func(terminalproto.Body) terminalproto.Body { return listing })
	f.srv.s.readIssues(now)
	f.srv.s.readIssues(now)
	v := f.issueList(t)
	if v == nil || v.ProjectID != p.ID || v.Repo != "acme/site" || v.Label != "reet" || v.ReadAt != now.UnixMilli() || v.Problem != "" || !v.More || len(v.Issues) != 1 || v.Issues[0].Number != 9 {
		t.Fatalf("%+v", v)
	}
	if sent := f.sentRequests(); sent[0] != (terminalproto.RepoIssues{Repo: "acme/site", Label: "reet"}) {
		t.Fatal(sent)
	}
	// A read that fails keeps the list and its time, and says why.
	listing = terminalproto.RepoIssuesResult{Reason: terminalproto.RepoListNotSignedIn}
	f.srv.s.readIssues(now.Add(time.Minute))
	if v = f.issueList(t); v.Problem != "studio isn't signed in to GitHub. Run gh auth login there." || v.ReadAt != now.UnixMilli() || len(v.Issues) != 1 {
		t.Fatalf("%+v", v)
	}
	// Hidden, and brought back.
	hide := func(body string) int { code, _ := f.ask(t, "POST", "/api/v2/gaffer/issues/9/hide", body); return code }
	if code := hide(`{"repo":"acme/site","hidden":true}`); code != 200 || !f.issueList(t).Issues[0].Hidden {
		t.Fatal(code)
	}
	if code := hide(`{"repo":"acme/other","hidden":true}`); code != 404 {
		t.Fatal(code)
	}
	if code := hide(`{"repo":"acme/site"}`); code != 400 {
		t.Fatal(code)
	}
	// Turned off: nothing is shown or read, and the records are kept.
	if code, out := f.patchProject(t, p.ID, map[string]any{"issueLabel": ""}); code != 200 || out["issueLabel"] != nil {
		t.Fatal(code, out)
	}
	sent := len(f.sentRequests())
	f.srv.s.readIssues(now)
	if f.issueList(t) != nil || len(f.sentRequests()) != sent {
		t.Fatal("issues were read after they were turned off")
	}
	if kept, err := f.st.GitHubIssuesFor(f.uid, "acme/site", "reet"); err != nil || len(kept) != 1 || !kept[0].Hidden {
		t.Fatal(kept, err)
	}
}

// An issue is read again when it is started, so what the form shows is what is on GitHub.
func TestAnIssueIsReadWholeBeforeItsOutcome(t *testing.T) {
	f := browseAPIFixture(t, issueCaps())
	if code, _, _ := f.get(t, f.cookie, "/api/v2/gaffer/issues/9?repo=acme/site"); code != 404 {
		t.Fatal("without a project that shows issues:", code)
	}
	p := issueProject(t, f)
	issue := terminalproto.RepoIssue{Number: 9, Title: "Export", Author: "ada", Open: true, Labelled: true, Text: "Please add it.", Cut: true}
	// A refusal has the server read again by itself, while the test goes on.
	var mu sync.Mutex
	f.answering(func(terminalproto.Body) terminalproto.Body {
		mu.Lock()
		defer mu.Unlock()
		return terminalproto.RepoIssuesResult{Issues: []terminalproto.RepoIssue{issue}}
	})
	code, out, raw := f.get(t, f.cookie, "/api/v2/gaffer/issues/9?repo=acme/site")
	if code != 200 || out["projectId"] != p.ID || out["repo"] != "acme/site" || out["text"] != "Please add it." || out["cut"] != true || out["author"] != "ada" || out["revision"] != issueRevision(issue) {
		t.Fatal(code, raw)
	}
	sent := len(f.sentRequests())
	for _, other := range []string{"", "?repo=acme/other"} {
		if code, _, _ = f.get(t, f.cookie, "/api/v2/gaffer/issues/9"+other); code != 409 || len(f.sentRequests()) != sent {
			t.Fatal("an issue of another repository was read:", code)
		}
	}
	mu.Lock()
	issue.Labelled = false
	mu.Unlock()
	if code, out, _ = f.get(t, f.cookie, "/api/v2/gaffer/issues/9?repo=acme/site"); code != 409 || out["error"] != "Issue #9 no longer has the label reet." {
		t.Fatal(code, out)
	}
	mu.Lock()
	issue.Open = false
	mu.Unlock()
	if code, out, _ = f.get(t, f.cookie, "/api/v2/gaffer/issues/9?repo=acme/site"); code != 409 || out["error"] != "Issue #9 is closed on GitHub now." {
		t.Fatal(code, out)
	}
	if code, _, _ = f.get(t, f.cookie, "/api/v2/gaffer/issues/0"); code != 404 {
		t.Fatal(code)
	}
}

func TestIssuesSayWhyTheyCannotBeRead(t *testing.T) {
	old := browseAPIFixture(t, repoListCaps())
	issueProject(t, old)
	old.srv.s.readIssues(time.Now())
	if v := old.issueList(t); !strings.HasPrefix(v.Problem, "studio can't read GitHub issues. Update reet there") || v.ReadAt != 0 || len(old.sentRequests()) != 0 {
		t.Fatalf("an older machine: %+v", v)
	}
	f := browseAPIFixture(t, issueCaps())
	if _, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent, Dir: "/home/dev/x", IssueLabel: "reet"}); err != nil {
		t.Fatal(err)
	}
	f.srv.s.readIssues(time.Now())
	if v := f.issueList(t); !strings.Contains(v.Problem, "doesn't know this project's GitHub repository") || len(f.sentRequests()) != 0 {
		t.Fatalf("no repository: %+v", v)
	}
}

func TestTheIssueLabelIsAProjectSetting(t *testing.T) {
	f := browseAPIFixture(t, issueCaps())
	f.answering(func(terminalproto.Body) terminalproto.Body { return terminalproto.RepoIssuesResult{} })
	first := issueProject(t, f)
	second, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent, Dir: "/home/dev/two"})
	if err != nil {
		t.Fatal(err)
	}
	if code, out := f.patchProject(t, second.ID, map[string]any{"issueLabel": "bug"}); code != 409 || out["code"] != "issues_elsewhere" || out["field"] != "issueLabel" {
		t.Fatal(code, out)
	}
	if code, out := f.patchProject(t, first.ID, map[string]any{"issueLabel": "a,b"}); code != 422 || out["code"] != "invalid_issue_label" {
		t.Fatal(code, out)
	}
	// An edit that says nothing of the label keeps it.
	if code, out := f.patchProject(t, first.ID, map[string]any{"name": "renamed"}); code != 200 || out["issueLabel"] != "reet" {
		t.Fatal(code, out)
	}
}

// Work goes on when its issue changes, and the page says what changed.
func TestAStartedIssueThatChangedIsSaid(t *testing.T) {
	f := browseAPIFixture(t, issueCaps())
	p := issueProject(t, f)
	// The outcome is only put in the store. The server would try to start it, fail, and then rightly read its issue no more.
	f.srv.s.gafferProviders.Close()
	whole := terminalproto.RepoIssue{Number: 9, Title: "Export", Author: "ada", UpdatedAt: 5, Open: true, Labelled: true, Text: "Please add it."}
	listed, down := true, false
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		if body.(terminalproto.RepoIssues).Number == 0 {
			if !listed {
				return terminalproto.RepoIssuesResult{}
			}
			short := whole
			short.Text = ""
			return terminalproto.RepoIssuesResult{Issues: []terminalproto.RepoIssue{short}}
		}
		if down {
			return terminalproto.RepoIssuesResult{Reason: terminalproto.RepoListTimedOut}
		}
		return terminalproto.RepoIssuesResult{Issues: []terminalproto.RepoIssue{whole}}
	})
	o, err := f.st.CreateGafferOutcomeFor(f.uid, store.GafferOutcome{ID: strings.Repeat("a", 32), Objective: "Export", AgentID: f.agent, ProjectID: p.ID, State: "active",
		Issue:    &store.GafferIssue{Repo: "acme/site", Number: 9, Title: "Export", Revision: issueRevision(whole)},
		Sessions: []store.GafferOutcomeSession{{Key: "a", Title: "Export", Prompt: "Do it.", State: "following", Stages: []store.GafferOutcomeStage{{Kind: "code"}, {Kind: "merge"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	said := func() string {
		t.Helper()
		f.srv.s.readIssues(time.Now())
		v := f.issueList(t)
		if len(v.Issues) != 0 {
			t.Fatal("a started issue is still listed")
		}
		if len(v.Changed) == 0 {
			return ""
		}
		if len(v.Changed) != 1 || v.Changed[0].OutcomeID != o.ID || v.Changed[0].Number != 9 {
			t.Fatalf("%+v", v.Changed)
		}
		return strings.Join(v.Changed[0].What, " ")
	}
	if got := said(); got != "" {
		t.Fatal("nothing changed:", got)
	}
	// Listed as it was last read: it is not read whole again.
	sent := len(f.sentRequests())
	if said(); len(f.sentRequests()) != sent+1 {
		t.Fatal(f.sentRequests()[sent:])
	}
	// A comment moves its time and is no change to it.
	whole.UpdatedAt = 6
	if got := said(); got != "" {
		t.Fatal("a comment:", got)
	}
	whole.UpdatedAt, whole.Text = 7, "Please add it, as CSV."
	if got := said(); got != "edited" {
		t.Fatal(got)
	}
	whole.Labelled, listed = false, false
	if got := said(); got != "edited unlabelled" {
		t.Fatal(got)
	}
	whole.Open = false
	if got := said(); got != "edited closed" {
		t.Fatal(got)
	}
	// One that cannot be read now keeps what was last said.
	down = true
	if got := said(); got != "edited closed" {
		t.Fatal(got)
	}
	down = false
	// The project shows another label, which the issue already has: what was said under the old one goes.
	whole.Open, whole.Labelled, listed = true, false, false
	if got := said(); got != "edited unlabelled" {
		t.Fatal(got)
	}
	whole.Labelled, listed = true, true
	if code, out := f.patchProject(t, p.ID, map[string]any{"issueLabel": "next"}); code != 200 {
		t.Fatal(code, out)
	}
	// The server reads by itself when the label is set: that read is over before the test's own.
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(time.Millisecond) {
		f.srv.s.issues.mu.Lock()
		label := f.srv.s.issues.last[p.ID].label
		f.srv.s.issues.mu.Unlock()
		if label == "next" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("a new label was not read")
		}
	}
	if got := said(); got != "edited" {
		t.Fatal("under the new label:", got)
	}
	whole.Open, listed = false, false
	// Put back, or closed by the outcome's own merge: nothing is said.
	whole.Text = "Please add it."
	if _, err := f.st.UpdateGafferOutcomeFor(f.uid, o.ID, o.Revision, func(o *store.GafferOutcome) bool { o.Sessions[0].Stage = 1; return true }); err != nil {
		t.Fatal(err)
	}
	if got := said(); got != "" {
		t.Fatal(got)
	}
}
