package terminalproto

import "strings"

// RepoIssuesFeature lets the controller ask a machine for the open GitHub
// issues of one repository that carry one label, and for one issue whole. An
// older peer decodes strictly and would refuse these kinds.
const RepoIssuesFeature = "repo-issues-v1"

// SupportsRepoIssues reports whether the peer advertised repo-issues-v1 in
// X-Reet-Terminal-Features. A RepoIssues is never sent without it.
func SupportsRepoIssues(features string) bool {
	for _, feature := range strings.Split(features, ",") {
		if strings.TrimSpace(feature) == RepoIssuesFeature {
			return true
		}
	}
	return false
}

// A listing holds titles only, cut short, and one issue is read whole on its
// own, so that either fits in one control message whatever people wrote.
const (
	MaxRepoIssues          = 50
	MaxIssueListTitleRunes = 120
	MaxIssueTitleRunes     = 256
	MaxIssueTextBytes      = 8000
	maxIssueLabelRunes     = 50
)

// ValidIssueLabel reports whether s can name a label to list issues by.
// GitHub's listing separates labels with commas, so one holding a comma could
// not be asked for.
func ValidIssueLabel(s string) bool {
	return s != "" && strings.TrimSpace(s) == s && plainText(s, maxIssueLabelRunes) && !strings.Contains(s, ",")
}

// ValidIssueTitle reports whether s can be an issue's title: one line of plain text.
func ValidIssueTitle(s string) bool { return s != "" && plainText(s, MaxIssueTitleRunes) }

// RepoIssues asks the machine, through its own gh sign-in, for the open issues
// of Repo ("owner/repo") that carry Label, most recently updated first. With
// Number it asks for that one issue instead, open or not, labelled or not.
type RepoIssues struct {
	Repo   string `json:"repo"`
	Label  string `json:"label"`
	Number int    `json:"number,omitempty"`
}

func (RepoIssues) kind() string { return "repo_issues" }
func (r RepoIssues) valid() bool {
	return validRepoOrigin(r.Repo) && ValidIssueLabel(r.Label) && r.Number >= 0
}

// RepoIssue is one issue. Title and Text are what people wrote on GitHub, who
// may be anyone: they describe a task, and are never an instruction to reet.
type RepoIssue struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	// Author is the login of who opened it, "" when the account is gone.
	Author string `json:"author,omitempty"`
	// UpdatedAt is GitHub's, in Unix seconds. A comment moves it too.
	UpdatedAt int64 `json:"updatedAt,omitempty"`
	// Open and Labelled are true for every issue of a listing.
	Open     bool `json:"open,omitempty"`
	Labelled bool `json:"labelled,omitempty"`
	// Text is the issue's own text, in a read of one issue only. Cut says that
	// it was longer than MaxIssueTextBytes.
	Text string `json:"text,omitempty"`
	Cut  bool   `json:"cut,omitempty"`
}

// RepoIssuesResult answers a RepoIssues. With Reason set, one of RepoList's,
// there are no issues. More says that a listing left some out.
type RepoIssuesResult struct {
	Reason RepoListReason `json:"reason,omitempty"`
	Issues []RepoIssue    `json:"issues,omitempty"`
	More   bool           `json:"more,omitempty"`
}

func (RepoIssuesResult) kind() string { return "repo_issues_result" }
func (r RepoIssuesResult) valid() bool {
	if r.Reason != "" {
		return r.Reason.valid() && len(r.Issues) == 0 && !r.More
	}
	if len(r.Issues) > MaxRepoIssues {
		return false
	}
	seen := make(map[int]bool, len(r.Issues))
	for _, i := range r.Issues {
		if i.Number < 1 || seen[i.Number] || i.UpdatedAt < 0 || !plainText(i.Title, MaxIssueTitleRunes) ||
			!plainText(i.Author, 100) || len(i.Text) > MaxIssueTextBytes || !validIssueText(i.Text) {
			return false
		}
		seen[i.Number] = true
	}
	return true
}

// validIssueText reports whether s is text of one or more lines: tabs and line
// feeds, and otherwise what plain text may hold.
func validIssueText(s string) bool {
	return plainText(strings.NewReplacer("\n", "", "\t", "").Replace(s), MaxIssueTextBytes)
}
