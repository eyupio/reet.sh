package terminalproto

import (
	"bytes"
	"strings"
	"testing"
)

func TestRepoIssuesValid(t *testing.T) {
	one := func(edit func(*RepoIssue)) RepoIssuesResult {
		i := RepoIssue{Number: 7, Title: "Export as CSV", Author: "ada", UpdatedAt: 1700000000, Open: true, Labelled: true, Text: "First line\n\tand more"}
		edit(&i)
		return RepoIssuesResult{Issues: []RepoIssue{i}}
	}
	for name, tc := range map[string]struct {
		body Body
		ok   bool
	}{
		"a listing":            {RepoIssues{Repo: "acme/site", Label: "good first issue"}, true},
		"one issue":            {RepoIssues{Repo: "acme/site", Label: "reet", Number: 7}, true},
		"no repository":        {RepoIssues{Label: "reet"}, false},
		"a path":               {RepoIssues{Repo: "acme/site/x", Label: "reet"}, false},
		"no label":             {RepoIssues{Repo: "acme/site"}, false},
		"two labels":           {RepoIssues{Repo: "acme/site", Label: "reet,bug"}, false},
		"label of two lines":   {RepoIssues{Repo: "acme/site", Label: "reet\nbug"}, false},
		"negative number":      {RepoIssues{Repo: "acme/site", Label: "reet", Number: -1}, false},
		"no issues":            {RepoIssuesResult{}, true},
		"an issue":             {one(func(*RepoIssue) {}), true},
		"no number":            {one(func(i *RepoIssue) { i.Number = 0 }), false},
		"title of two lines":   {one(func(i *RepoIssue) { i.Title = "a\nb" }), false},
		"control character":    {one(func(i *RepoIssue) { i.Text = "a\x1b[31m" }), false},
		"text over the limit":  {one(func(i *RepoIssue) { i.Text = strings.Repeat("a", MaxIssueTextBytes+1) }), false},
		"the same issue twice": {RepoIssuesResult{Issues: []RepoIssue{{Number: 1}, {Number: 1}}}, false},
		"too many":             {RepoIssuesResult{Issues: make([]RepoIssue, MaxRepoIssues+1)}, false},
		"a reason":             {RepoIssuesResult{Reason: RepoListNotSignedIn}, true},
		"an unknown reason":    {RepoIssuesResult{Reason: "nope"}, false},
		"a reason and issues":  {RepoIssuesResult{Reason: RepoListFailed, Issues: []RepoIssue{{Number: 1}}}, false},
	} {
		encoded, err := Encode(testMessage(tc.body))
		if (err == nil) != tc.ok {
			t.Errorf("%s: err = %v, want ok %v", name, err, tc.ok)
			continue
		}
		if err != nil {
			continue
		}
		if _, err = Decode(encoded); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	encoded, _ := Encode(testMessage(RepoIssues{Repo: "acme/site", Label: "reet"}))
	if _, err := Decode(bytes.Replace(encoded, []byte(`"label":`), []byte(`"token":"x","label":`), 1)); err == nil {
		t.Fatal("unknown request field accepted")
	}
}

// Whatever people wrote, a full listing and the longest issue each fit in one
// control message. JSON writes "<" as six characters, the longest there is.
func TestRepoIssuesFitOneMessage(t *testing.T) {
	full := RepoIssuesResult{More: true}
	for i := range MaxRepoIssues {
		full.Issues = append(full.Issues, RepoIssue{Number: 1000000 + i, Title: strings.Repeat("<", MaxIssueListTitleRunes), Author: strings.Repeat("a", 39), UpdatedAt: 9999999999, Open: true, Labelled: true})
	}
	longest := RepoIssuesResult{Issues: []RepoIssue{{Number: 1, Title: strings.Repeat("<", MaxIssueTitleRunes), Text: strings.Repeat("<", MaxIssueTextBytes), Cut: true}}}
	for name, body := range map[string]Body{"a full listing": full, "the longest issue": longest} {
		if _, err := Encode(testMessage(body)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestRepoIssuesCapability(t *testing.T) {
	feats := WorktreeFeature + "," + RepoIssuesFeature
	caps := Capabilities{ProtocolVersion: Version, OS: "linux", OSUser: "u", TerminalEnabled: true, Readiness: Ready, TerminalControl: true, Launch: true, Worktree: true, RepoIssues: true}
	if err := caps.ValidateFor(feats); err != nil {
		t.Fatal(err)
	}
	if err := caps.ValidateFor(WorktreeFeature + "," + RepoListFeature); err == nil {
		t.Fatal("repoIssues accepted without the negotiated feature")
	}
	if SupportsRepoIssues("repo-list-v1, repo-issues-v10") || !SupportsRepoIssues("repo-list-v1, repo-issues-v1") {
		t.Fatal("feature token")
	}
}
