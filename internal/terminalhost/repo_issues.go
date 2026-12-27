package terminalhost

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// repoIssueJQ trims one issue on the machine, before anything is read. A pull
// request is an issue to GitHub's API, and is marked so that it is left out.
const repoIssueJQ = `{number, title, author: (.user.login // ""), updatedAt: .updated_at, state, labels: [.labels[].name], pull: (.pull_request != null)`

// ghIssue is what repoIssueJQ leaves of an issue.
type ghIssue struct {
	Number    int      `json:"number"`
	Title     string   `json:"title"`
	Author    string   `json:"author"`
	UpdatedAt string   `json:"updatedAt"`
	State     string   `json:"state"`
	Labels    []string `json:"labels"`
	Pull      bool     `json:"pull"`
	Text      string   `json:"text"`
}

// RepoIssues lists the open issues of req.Repo that carry req.Label, or reads
// the one req.Number names. list runs gh (ExecGHList); check is the sign-in
// check (ExecGH), run only to say why gh failed, since this is asked again and
// again.
func RepoIssues(ctx context.Context, req terminalproto.RepoIssues, check, list GHRunner) terminalproto.RepoIssuesResult {
	refuse := func(reason terminalproto.RepoListReason) terminalproto.RepoIssuesResult {
		return terminalproto.RepoIssuesResult{Reason: reason}
	}
	if check == nil || list == nil {
		return refuse(terminalproto.RepoListFailed)
	}
	ctx, cancel := context.WithTimeout(ctx, repoListTimeout)
	defer cancel()
	args := []string{"api", "--hostname", "github.com", "--method", "GET", "repos/" + req.Repo + "/issues"}
	if req.Number > 0 {
		// One character more than fits says that the text was longer.
		args[len(args)-1] += "/" + strconv.Itoa(req.Number)
		args = append(args, "--jq", `[`+repoIssueJQ+`, text: ((.body // "")[0:`+strconv.Itoa(terminalproto.MaxIssueTextBytes+1)+`])}]`)
	} else {
		args = append(args, "-f", "state=open", "-f", "labels="+req.Label, "-f", "sort=updated", "-f", "direction=desc",
			"-f", "per_page="+strconv.Itoa(repoListPage), "--jq", `[.[] | `+repoIssueJQ+`}]`)
	}
	out, err := list(ctx, args...)
	if err != nil {
		if errors.Is(err, errGHMissing) {
			return refuse(terminalproto.RepoListDenied)
		}
		if ctx.Err() == nil {
			if _, err = check(ctx, "auth", "status", "--hostname", "github.com"); err != nil && ctx.Err() == nil {
				return refuse(terminalproto.RepoListNotSignedIn)
			}
		}
		if ctx.Err() != nil {
			return refuse(terminalproto.RepoListTimedOut)
		}
		return refuse(terminalproto.RepoListFailed)
	}
	var read []ghIssue
	if json.Unmarshal(out, &read) != nil || len(read) > repoListPage {
		return refuse(terminalproto.RepoListFailed)
	}
	result := terminalproto.RepoIssuesResult{More: req.Number == 0 && len(read) == repoListPage}
	titles := terminalproto.MaxIssueListTitleRunes
	if req.Number > 0 {
		titles = terminalproto.MaxIssueTitleRunes
	}
	for _, i := range read {
		if i.Pull || i.Number < 1 || slices.ContainsFunc(result.Issues, func(have terminalproto.RepoIssue) bool { return have.Number == i.Number }) {
			continue
		}
		if len(result.Issues) == terminalproto.MaxRepoIssues {
			result.More = true
			break
		}
		issue := terminalproto.RepoIssue{Number: i.Number, Title: issueLine(i.Title, titles), Author: issueLine(i.Author, 100), Open: i.State == "open",
			Labelled: slices.ContainsFunc(i.Labels, func(l string) bool { return strings.EqualFold(l, req.Label) })}
		if at, err := time.Parse(time.RFC3339, i.UpdatedAt); err == nil && at.Unix() > 0 {
			issue.UpdatedAt = at.Unix()
		}
		issue.Text, issue.Cut = issueText(i.Text)
		result.Issues = append(result.Issues, issue)
	}
	// A pull request's number names no issue.
	if req.Number > 0 && len(result.Issues) == 0 {
		return refuse(terminalproto.RepoListFailed)
	}
	return result
}

// issueLine is s on one line, cut at n characters, without what plain text may not hold.
func issueLine(s string, n int) string {
	kept := []rune(inspectPlain(strings.Join(strings.Fields(s), " "), 4*n))
	if len(kept) > n {
		kept = append(kept[:n-1], '…')
	}
	return string(kept)
}

// issueText is an issue's text with plain line breaks and without what plain
// text may not hold, and whether it was cut to fit.
func issueText(s string) (string, bool) {
	var out strings.Builder
	for _, r := range strings.ReplaceAll(s, "\r\n", "\n") {
		if r != '\n' && r != '\t' && !terminalproto.ValidPlainText(string(r), 1) {
			continue
		}
		if out.Len()+utf8.RuneLen(r) > terminalproto.MaxIssueTextBytes {
			return out.String(), true
		}
		out.WriteRune(r)
	}
	// gh was asked for one character more than fits: that many means it cut the rest.
	return out.String(), utf8.RuneCountInString(s) > terminalproto.MaxIssueTextBytes
}
