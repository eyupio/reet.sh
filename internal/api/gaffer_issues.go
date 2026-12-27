package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// GitHub issues on the Factory page (docs/handoffs/stage-5.md, 5B). A project
// with an issue label has its machine list the open issues with that label
// every couple of minutes, through the machine's own gh sign-in, and they wait
// there until the person starts one. Reading starts nothing, writes nothing on
// GitHub, and never sees a GitHub credential.

const issueReadEvery = 2 * time.Minute

// issueRead is how the last read of a project went. It is kept in memory: a
// restarted server reads again at once.
type issueRead struct {
	repo, label string
	at          int64  // when issues were last read
	problem     string // why the last try read none, as a sentence
	more        bool
	// changed is what became of the issues that outcomes were started from.
	changed map[string]issueChange
}

// issueChange is how the issue of an outcome at work differs from when it was
// started: "edited", "unlabelled" or "closed".
type issueChange struct {
	OutcomeID string   `json:"outcomeId"`
	Number    int      `json:"number"`
	What      []string `json:"what"`
	updatedAt int64    // of the issue when it was last read whole
}

type issueReads struct {
	mu   sync.Mutex
	last map[string]issueRead // by project
	// nudge wakes the worker when a label was set, or an issue was found changed.
	nudge chan struct{}
	// ready is closed when the worker's first read is over. Only tests wait for it.
	ready chan struct{}
}

func (s *server) nudgeIssues() {
	select {
	case s.issues.nudge <- struct{}{}:
	default:
	}
}

func (s *server) issueWorker() {
	ticker := time.NewTicker(issueReadEvery)
	defer ticker.Stop()
	s.readIssues(time.Now())
	close(s.issues.ready)
	for {
		select {
		case <-s.stop:
			return
		case <-ticker.C:
		case <-s.issues.nudge:
		}
		s.readIssues(time.Now())
	}
}

// readIssues reads each project with a label once, four machines at a time.
func (s *server) readIssues(now time.Time) {
	if s.st.Fenced() {
		return
	}
	projects, err := s.st.IssueProjects()
	if err != nil {
		return
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)
	for _, item := range projects {
		slots <- struct{}{}
		wg.Add(1)
		go func() {
			defer func() { <-slots; wg.Done() }()
			s.readProjectIssues(item.UserID, item.Project, now)
		}()
	}
	wg.Wait()
}

// readProjectIssues reads one project's issues and notes how it went. When
// they cannot be read, the ones already listed stay and the page says why.
func (s *server) readProjectIssues(uid int64, p store.FolderProject, now time.Time) {
	result, problem := s.askIssues(s.baseContext(), uid, p, 0)
	if problem == "" {
		if err := s.st.SaveGitHubIssuesFor(uid, p.Repo(), p.IssueLabel, result.Issues); err != nil {
			problem = "reet couldn't save the issues it read. It tries again in a few minutes."
		}
	}
	s.issues.mu.Lock()
	read := s.issues.last[p.ID]
	s.issues.mu.Unlock()
	if read.repo != p.Repo() || read.label != p.IssueLabel {
		// What was said under another label is not true of this one.
		read = issueRead{repo: p.Repo(), label: p.IssueLabel}
	}
	changed := read.changed
	if problem == "" {
		changed = s.readStartedIssues(uid, p, result.Issues, changed)
	}
	s.issues.mu.Lock()
	defer s.issues.mu.Unlock()
	if read.problem = problem; problem == "" {
		read.at, read.more, read.changed = now.UnixMilli(), result.More, changed
	}
	s.issues.last[p.ID] = read
}

// readStartedIssues reads the issue of each outcome still at work, and says how
// it differs from when it was started. One that is listed as it was last read is
// not read again; one that cannot be read keeps what was last said of it.
func (s *server) readStartedIssues(uid int64, p store.FolderProject, listed []terminalproto.RepoIssue, last map[string]issueChange) map[string]issueChange {
	outcomes, err := s.st.GafferOutcomesFor(uid)
	if err != nil {
		return last
	}
	out := map[string]issueChange{}
	for _, o := range outcomes {
		if o.Issue == nil || o.ProjectID != p.ID || !strings.EqualFold(o.Issue.Repo, p.Repo()) || o.Finished() {
			continue
		}
		was, known := last[o.ID]
		if known {
			out[o.ID] = was
		}
		if known && slices.ContainsFunc(listed, func(i terminalproto.RepoIssue) bool {
			return i.Number == o.Issue.Number && i.UpdatedAt == was.updatedAt
		}) {
			continue
		}
		result, problem := s.askIssues(s.baseContext(), uid, p, o.Issue.Number)
		if problem != "" || len(result.Issues) != 1 {
			continue
		}
		issue, now := result.Issues[0], issueChange{OutcomeID: o.ID, Number: o.Issue.Number}
		if o.Issue.Revision != "" && o.Issue.Revision != issueRevision(issue) {
			now.What = append(now.What, "edited")
		}
		if !issue.Open {
			// The only pipeline's own merge closes it: that is no news.
			if only := o.Sessions[0]; len(o.Sessions) > 1 || only.Stage >= len(only.Stages) || only.Stages[only.Stage].Kind != "merge" {
				now.What = append(now.What, "closed")
			}
		} else if !issue.Labelled {
			now.What = append(now.What, "unlabelled")
		}
		now.updatedAt = issue.UpdatedAt
		out[o.ID] = now
	}
	return out
}

// issueRevision tells one wording of an issue from another. A comment or a
// label does not change it.
func issueRevision(i terminalproto.RepoIssue) string {
	sum := sha256.Sum256([]byte(i.Title + "\x00" + i.Text))
	return hex.EncodeToString(sum[:8])
}

// askIssues asks the project's machine for its labelled issues, or for one
// whole. problem is why there is no answer, "" when there is one.
func (s *server) askIssues(ctx context.Context, uid int64, p store.FolderProject, number int) (result terminalproto.RepoIssuesResult, problem string) {
	if p.Repo() == "" {
		return result, "reet doesn't know this project's GitHub repository. Its folder needs a github.com remote named origin."
	}
	names, err := s.machineNames(uid)
	if err != nil {
		return result, "reet couldn't read this account's machines. Try again in a moment."
	}
	result, err = s.terminals.RepoIssues(ctx, uid, p.Host, terminalproto.RepoIssues{Repo: p.Repo(), Label: p.IssueLabel, Number: number})
	if err != nil || result.Reason != "" {
		return result, issuesProblem(err, result.Reason, machineLabel(names, p.Host), p.Repo())
	}
	return result, ""
}

func issuesProblem(err error, reason terminalproto.RepoListReason, machine, repo string) string {
	switch {
	case errors.Is(err, terminalbroker.ErrRepoIssuesUnsupported):
		return machine + " can't read GitHub issues. Update reet there, and check that the GitHub CLI is installed and terminal access is on."
	case errors.Is(err, terminalbroker.ErrMachineTimeout):
		return machine + " didn't answer in time."
	case errors.Is(err, terminalproto.ErrInvalid), errors.Is(err, terminalbroker.ErrMachineAnswer):
		return machine + " gave an answer reet couldn't read."
	case err != nil:
		return machine + " is offline. Issues are read again when it's back."
	}
	switch reason {
	case terminalproto.RepoListNotSignedIn:
		return machine + " isn't signed in to GitHub. Run gh auth login there."
	case terminalproto.RepoListDenied:
		return machine + " refused to read issues: terminal access is off there, or the GitHub CLI is missing."
	case terminalproto.RepoListBusy:
		return machine + " is already reading issues. Try again in a moment."
	case terminalproto.RepoListTimedOut:
		return "GitHub didn't answer " + machine + " in time."
	}
	return machine + " couldn't read issues from " + repo + ". Its GitHub sign-in may not reach that repository."
}

// issuesView is the Factory page's list of issues.
type issuesView struct {
	ProjectID   string              `json:"projectId"`
	ProjectName string              `json:"projectName"`
	Repo        string              `json:"repo"`
	Label       string              `json:"label"`
	ReadAt      int64               `json:"readAt"`
	Problem     string              `json:"problem,omitempty"`
	More        bool                `json:"more,omitempty"`
	Issues      []store.GitHubIssue `json:"issues"`
	Changed     []issueChange       `json:"changed,omitempty"`
}

// issuesFor is uid's list, nil when no project has a label.
func (s *server) issuesFor(uid int64) (*issuesView, error) {
	p, err := s.st.IssueProjectFor(uid)
	if errors.Is(err, store.ErrFolderProjectNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	issues, err := s.st.GitHubIssuesFor(uid, p.Repo(), p.IssueLabel)
	if err != nil {
		return nil, err
	}
	v := &issuesView{ProjectID: p.ID, ProjectName: p.Name, Repo: p.Repo(), Label: p.IssueLabel, Issues: issues}
	s.issues.mu.Lock()
	defer s.issues.mu.Unlock()
	if read := s.issues.last[p.ID]; read.repo == v.Repo && read.label == v.Label {
		v.ReadAt, v.Problem, v.More = read.at, read.problem, read.more
		for _, change := range read.changed {
			if len(change.What) > 0 {
				v.Changed = append(v.Changed, change)
			}
		}
		slices.SortFunc(v.Changed, func(a, b issueChange) int { return a.Number - b.Number })
	}
	return v, nil
}

func issueNumber(w http.ResponseWriter, r *http.Request) (int, bool) {
	n, err := strconv.Atoi(r.PathValue("number"))
	if err != nil || n < 1 {
		writeErr(w, http.StatusNotFound, "That issue is not in the list.")
		return 0, false
	}
	return n, true
}

// gafferIssue reads one issue whole, as it is on GitHub now, for the outcome
// form. One that was closed or lost its label meanwhile is refused.
func (s *server) gafferIssue(w http.ResponseWriter, r *http.Request) {
	number, ok := issueNumber(w, r)
	if !ok {
		return
	}
	uid := s.uid(r)
	p, err := s.st.IssueProjectFor(uid)
	if err != nil {
		writeErr(w, http.StatusNotFound, "No project shows GitHub issues now.")
		return
	}
	// A number alone could name another repository's issue, if the label moved to another project since the page was read.
	if !strings.EqualFold(r.URL.Query().Get("repo"), p.Repo()) {
		writeErr(w, http.StatusConflict, "Another project shows GitHub issues now. Choose the issue from the new list.")
		return
	}
	result, problem := s.askIssues(r.Context(), uid, p, number)
	if problem != "" {
		writeErr(w, http.StatusConflict, problem)
		return
	}
	if len(result.Issues) != 1 {
		writeErr(w, http.StatusConflict, "That issue couldn't be read. Try again in a moment.")
		return
	}
	issue := result.Issues[0]
	name := "Issue #" + strconv.Itoa(number)
	if !issue.Open {
		s.nudgeIssues()
		writeErr(w, http.StatusConflict, name+" is closed on GitHub now.")
		return
	}
	if !issue.Labelled {
		s.nudgeIssues()
		writeErr(w, http.StatusConflict, name+" no longer has the label "+p.IssueLabel+".")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"projectId": p.ID, "repo": p.Repo(), "number": number, "title": issue.Title, "author": issue.Author, "text": issue.Text, "cut": issue.Cut, "revision": issueRevision(issue)})
}

// gafferIssueHide puts an issue out of sight, or brings it back. Nothing is
// written on GitHub.
func (s *server) gafferIssueHide(w http.ResponseWriter, r *http.Request) {
	number, ok := issueNumber(w, r)
	if !ok {
		return
	}
	var in struct {
		Repo   string `json:"repo"`
		Hidden *bool  `json:"hidden"`
	}
	if !decodeStrictJSON(w, r, 512, &in, "That choice is invalid.") {
		return
	}
	if in.Hidden == nil {
		writeErr(w, http.StatusBadRequest, "Say whether the issue is hidden.")
		return
	}
	if err := s.st.HideGitHubIssueFor(s.uid(r), in.Repo, number, *in.Hidden); errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "That issue is not in the list any more.")
		return
	} else if err != nil {
		writeErr(w, http.StatusInternalServerError, "The issue was not changed. Try again.")
		return
	}
	s.eventRequest(r, "gaffer-issue-hidden", "", map[string]any{"repo": in.Repo, "issue": number, "hidden": *in.Hidden})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"hidden": *in.Hidden})
}
