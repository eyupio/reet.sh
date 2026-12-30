package store

import (
	"errors"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func issueNumbers(t *testing.T, s *Store, uid int64, repo, label string) (shown, hidden []int) {
	t.Helper()
	issues, err := s.GitHubIssuesFor(uid, repo, label)
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range issues {
		if i.Hidden {
			hidden = append(hidden, i.Number)
		} else {
			shown = append(shown, i.Number)
		}
	}
	return shown, hidden
}

// Reading the same issues again changes them and adds none; one that is no
// longer listed leaves; one the person hid stays hidden through both.
func TestGitHubIssuesAreOneRowForEachIssue(t *testing.T) {
	s := newStore(t)
	uid, other := projectUser(t, s, "a"), projectUser(t, s, "b")
	save := func(label string, issues ...terminalproto.RepoIssue) {
		t.Helper()
		if err := s.SaveGitHubIssuesFor(uid, "Acme/Site", label, issues); err != nil {
			t.Fatal(err)
		}
	}
	nine := terminalproto.RepoIssue{Number: 9, Title: "Export", Author: "ada", UpdatedAt: 20}
	eight := terminalproto.RepoIssue{Number: 8, Title: "Import", Author: "bo", UpdatedAt: 10}
	save("reet", nine, eight)
	nine.Title, nine.UpdatedAt = "Export as CSV", 30
	save("reet", nine, eight)
	issues, err := s.GitHubIssuesFor(uid, "acme/site", "reet")
	if err != nil || len(issues) != 2 || issues[0] != (GitHubIssue{Number: 9, Title: "Export as CSV", Author: "ada", UpdatedAt: 30}) {
		t.Fatal(issues, err)
	}
	if err := s.HideGitHubIssueFor(uid, "acme/site", 8, true); err != nil {
		t.Fatal(err)
	}
	save("reet", eight)
	if shown, hidden := issueNumbers(t, s, uid, "acme/site", "reet"); len(shown) != 0 || len(hidden) != 1 {
		t.Fatal("an unlabelled issue stayed, or a hidden one came back:", shown, hidden)
	}
	save("reet")
	save("reet", eight)
	if shown, hidden := issueNumbers(t, s, uid, "acme/site", "reet"); len(shown) != 0 || len(hidden) != 1 {
		t.Fatal("a hidden issue that lost its label and got it back was shown:", shown, hidden)
	}
	// Another label or account has none of them, and cannot hide them.
	if shown, hidden := issueNumbers(t, s, uid, "acme/site", "bug"); len(shown)+len(hidden) != 0 {
		t.Fatal(shown, hidden)
	}
	if shown, hidden := issueNumbers(t, s, other, "acme/site", "reet"); len(shown)+len(hidden) != 0 {
		t.Fatal(shown, hidden)
	}
	if err := s.HideGitHubIssueFor(other, "acme/site", 8, false); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

// An issue has one outcome: it leaves the list once started, a second start is
// refused, and deleting the outcome brings it back.
func TestAGitHubIssueHasOneOutcome(t *testing.T) {
	s := newStore(t)
	uid := projectUser(t, s, "a")
	if err := s.SaveGitHubIssuesFor(uid, "acme/site", "reet", []terminalproto.RepoIssue{{Number: 9, Title: "Export"}, {Number: 8, Title: "Import"}}); err != nil {
		t.Fatal(err)
	}
	plan := func(n, number int) GafferOutcome {
		return GafferOutcome{ID: limitID(n), Objective: "Ship it.", Issue: &GafferIssue{Repo: "Acme/site", Number: number, Title: "Export"}, Sessions: []GafferOutcomeSession{{Key: "a", Title: "Part", Prompt: "Do it."}}}
	}
	first, err := s.CreateGafferOutcomeFor(uid, plan(1, 9))
	if err != nil {
		t.Fatal(err)
	}
	if read, err := s.GafferOutcomeFor(uid, first.ID); err != nil || read.Issue == nil || *read.Issue != *first.Issue {
		t.Fatal(read.Issue, err)
	}
	if shown, _ := issueNumbers(t, s, uid, "acme/site", "reet"); len(shown) != 1 || shown[0] != 8 {
		t.Fatal("still listed:", shown)
	}
	if _, err := s.CreateGafferOutcomeFor(uid, plan(2, 9)); !errors.Is(err, ErrGafferIssueStarted) {
		t.Fatal("a second outcome for one issue:", err)
	}
	// The same request asked for twice is still answered by its outcome.
	if again, err := s.CreateGafferOutcomeFor(uid, plan(1, 9)); err != nil || again.ID != first.ID {
		t.Fatal(again.ID, err)
	}
	if _, err := s.CreateGafferOutcomeFor(uid, plan(3, 8)); err != nil {
		t.Fatal("another issue:", err)
	}
	if _, err := s.db.Exec(`DELETE FROM gaffer_outcomes WHERE id=?`, first.ID); err != nil {
		t.Fatal(err)
	}
	if shown, _ := issueNumbers(t, s, uid, "acme/site", "reet"); len(shown) != 1 || shown[0] != 9 {
		t.Fatal("not back in the list:", shown)
	}
}

// One project of an account shows issues, whichever way the label is set.
func TestOneProjectShowsGitHubIssues(t *testing.T) {
	s := newStore(t)
	uid, other := projectUser(t, s, "a"), projectUser(t, s, "b")
	first := mustFP(t, s, uid, FolderProject{Host: "h", Dir: "/a", IssueLabel: " reet "})
	if read, err := s.IssueProjectFor(uid); err != nil || read != first || read.IssueLabel != "reet" {
		t.Fatal(read, err)
	}
	second := mustFP(t, s, uid, fp("h", "/b"))
	second.IssueLabel = "bug"
	if _, err := s.UpdateFolderProjectFor(uid, second, 0); !errors.Is(err, ErrIssueIntakeTaken) {
		t.Fatal("by an edit:", err)
	}
	if _, err := s.CreateFolderProjectFor(uid, FolderProject{Host: "h", Dir: "/c", IssueLabel: "bug"}); !errors.Is(err, ErrIssueIntakeTaken) {
		t.Fatal("by a create:", err)
	}
	mustFP(t, s, other, FolderProject{Host: "h", Dir: "/a", IssueLabel: "reet"})
	if all, err := s.IssueProjects(); err != nil || len(all) != 2 || all[0].UserID == all[1].UserID {
		t.Fatal(all, err)
	}
	first.Name = "Renamed"
	saved, err := s.UpdateFolderProjectFor(uid, first, 0)
	if err != nil || saved.IssueLabel != "reet" {
		t.Fatal("its own edit:", err)
	}
	saved.IssueLabel = ""
	if _, err = s.UpdateFolderProjectFor(uid, saved, 0); err != nil {
		t.Fatal(err)
	}
	if _, err = s.UpdateFolderProjectFor(uid, second, 0); err != nil {
		t.Fatal("after the first was cleared:", err)
	}
	second.IssueLabel = "a,b"
	if _, err = s.UpdateFolderProjectFor(uid, second, 0); !errors.Is(err, ErrFolderProjectInvalid) {
		t.Fatal(err)
	}
}

// An outcome dropped for age keeps its GitHub issue from coming back as a new one: it is under Show hidden, and can be
// brought back and started again. Another account's issue of the same number stays as it was.
func TestAnIssueWhoseOutcomeIsDroppedIsHiddenNotNew(t *testing.T) {
	s := newStore(t)
	uid, other := projectUser(t, s, "a"), projectUser(t, s, "b")
	for _, u := range []int64{uid, other} {
		if err := s.SaveGitHubIssuesFor(u, "acme/site", "reet", []terminalproto.RepoIssue{{Number: 9, Title: "Export"}, {Number: 8, Title: "Import"}}); err != nil {
			t.Fatal(err)
		}
	}
	start := func(n int, issue *GafferIssue) {
		t.Helper()
		o, err := s.CreateGafferOutcomeFor(uid, GafferOutcome{ID: limitID(n), Objective: "Ship it.", Issue: issue, Sessions: []GafferOutcomeSession{{Key: "a", Title: "Part", Prompt: "Do it."}}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.db.Exec(`UPDATE gaffer_outcomes SET created_at=? WHERE id=?`, n, o.ID); err != nil {
			t.Fatal(err)
		}
		if _, err = s.UpdateGafferOutcomeFor(uid, o.ID, o.Revision, func(o *GafferOutcome) bool {
			o.State, o.Sessions[0].State = "settled", "done"
			return true
		}); err != nil {
			t.Fatal(err)
		}
	}
	issue := &GafferIssue{Repo: "Acme/Site", Number: 9, Title: "Export"}
	start(1, issue)
	for n := 2; n <= MaxGafferOutcomes; n++ {
		start(n, nil)
	}
	if shown, hidden := issueNumbers(t, s, uid, "acme/site", "reet"); len(shown) != 1 || shown[0] != 8 || len(hidden) != 0 {
		t.Fatal("before any is dropped:", shown, hidden)
	}
	start(MaxGafferOutcomes+1, nil)
	if _, err := s.GafferOutcomeFor(uid, limitID(1)); err != ErrNotFound {
		t.Fatal("the oldest was kept:", err)
	}
	if shown, hidden := issueNumbers(t, s, uid, "acme/site", "reet"); len(shown) != 1 || shown[0] != 8 || len(hidden) != 1 || hidden[0] != 9 {
		t.Fatal("after its outcome was dropped:", shown, hidden)
	}
	if shown, hidden := issueNumbers(t, s, other, "acme/site", "reet"); len(shown) != 2 || len(hidden) != 0 {
		t.Fatal("another account's:", shown, hidden)
	}
	if err := s.HideGitHubIssueFor(uid, "acme/site", 9, false); err != nil {
		t.Fatal(err)
	}
	start(MaxGafferOutcomes+2, issue)
	// Its label is off when that outcome is dropped, so it is not listed. Labelled again, it is hidden and not new.
	if err := s.SaveGitHubIssuesFor(uid, "acme/site", "reet", []terminalproto.RepoIssue{{Number: 8, Title: "Import"}}); err != nil {
		t.Fatal(err)
	}
	for n := MaxGafferOutcomes + 3; n <= 2*MaxGafferOutcomes+2; n++ {
		start(n, nil)
	}
	if shown, hidden := issueNumbers(t, s, uid, "acme/site", "reet"); len(shown) != 1 || len(hidden) != 0 {
		t.Fatal("while its label is off:", shown, hidden)
	}
	if err := s.SaveGitHubIssuesFor(uid, "acme/site", "reet", []terminalproto.RepoIssue{{Number: 9, Title: "Export"}, {Number: 8, Title: "Import"}}); err != nil {
		t.Fatal(err)
	}
	if shown, hidden := issueNumbers(t, s, uid, "acme/site", "reet"); len(shown) != 1 || shown[0] != 8 || len(hidden) != 1 || hidden[0] != 9 {
		t.Fatal("labelled again:", shown, hidden)
	}
}
