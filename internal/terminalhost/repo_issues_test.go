package terminalhost

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

var issuesOf = terminalproto.RepoIssues{Repo: "acme/site", Label: "reet"}

func TestRepoIssuesListsTheLabelledIssues(t *testing.T) {
	var calls [][]string
	got := RepoIssues(context.Background(), issuesOf, uncheckedSignIn(t), pages(&calls,
		`[{"number":9,"title":"Export  as\u001b CSV","author":"ada","updatedAt":"2026-12-27T10:00:00Z","state":"open","labels":["bug","Reet"],"pull":false},
		  {"number":8,"title":"A pull request","author":"bo","updatedAt":"2026-12-27T09:00:00Z","state":"open","labels":["reet"],"pull":true}]`))
	want := terminalproto.RepoIssuesResult{Issues: []terminalproto.RepoIssue{{Number: 9, Title: "Export as CSV", Author: "ada", UpdatedAt: 1798365600, Open: true, Labelled: true}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if len(calls) != 1 || !slices.Contains(calls[0], "repos/acme/site/issues") || !slices.Contains(calls[0], "labels=reet") || !slices.Contains(calls[0], "state=open") {
		t.Fatalf("gh was run as %q", calls)
	}
}

// uncheckedSignIn is a sign-in check that must not be run: a listing that worked does not ask again.
func uncheckedSignIn(t *testing.T) GHRunner {
	return func(context.Context, ...string) ([]byte, error) { t.Error("the sign-in was checked"); return nil, nil }
}

func TestRepoIssuesListingIsBounded(t *testing.T) {
	page := func(n int) string {
		var rows []ghIssue
		for i := range n {
			rows = append(rows, ghIssue{Number: i + 1, Title: strings.Repeat("é", 300), State: "open", Labels: []string{"reet"}})
		}
		out, _ := json.Marshal(rows)
		return string(out)
	}
	for n, more := range map[int]bool{terminalproto.MaxRepoIssues: false, terminalproto.MaxRepoIssues + 1: true, repoListPage: true} {
		var calls [][]string
		got := RepoIssues(context.Background(), issuesOf, signedIn, pages(&calls, page(n)))
		if len(got.Issues) != terminalproto.MaxRepoIssues || got.More != more {
			t.Fatalf("%d issues: %d kept, more %v", n, len(got.Issues), got.More)
		}
		if _, err := terminalproto.Encode(terminalproto.Message{Version: terminalproto.Version, RequestID: strings.Repeat("a", 24), Generation: 1, Body: got}); err != nil {
			t.Fatal(err)
		}
	}
	// A page of pull requests hides issues that come after it, so it says there may be more.
	var calls [][]string
	if got := RepoIssues(context.Background(), issuesOf, signedIn, pages(&calls, strings.ReplaceAll(page(repoListPage), `"pull":false`, `"pull":true`))); len(got.Issues) != 0 || !got.More {
		t.Fatalf("a page of pull requests: %+v", got)
	}
}

// One issue is read whole, and says whether it is still open and labelled.
func TestRepoIssuesReadsOneIssue(t *testing.T) {
	one := issuesOf
	one.Number = 9
	var calls [][]string
	got := RepoIssues(context.Background(), one, signedIn, pages(&calls,
		`[{"number":9,"title":"Export","author":"","updatedAt":"x","state":"closed","labels":[],"pull":false,"text":"One\r\n\ttwo\u0007"}]`))
	if want := (terminalproto.RepoIssue{Number: 9, Title: "Export", Text: "One\n\ttwo"}); len(got.Issues) != 1 || got.Issues[0] != want || got.More {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if !slices.Contains(calls[0], "repos/acme/site/issues/9") {
		t.Fatalf("gh was run as %q", calls)
	}
	// Text over the limit is cut between characters, and says so.
	long, _ := json.Marshal([]ghIssue{{Number: 9, Title: "Long", State: "open", Text: strings.Repeat("a", terminalproto.MaxIssueTextBytes-1) + "éé"}})
	got = RepoIssues(context.Background(), one, signedIn, pages(new([][]string), string(long)))
	if i := got.Issues[0]; !i.Cut || i.Text != strings.Repeat("a", terminalproto.MaxIssueTextBytes-1) {
		t.Fatalf("cut %v, %d bytes", i.Cut, len(i.Text))
	}
	// So does text that fits only because its line breaks got shorter: gh had cut it already.
	long, _ = json.Marshal([]ghIssue{{Number: 9, Title: "Long", State: "open", Text: strings.Repeat("a\r\n", terminalproto.MaxIssueTextBytes/3) + "a\r\n"}})
	if got = RepoIssues(context.Background(), one, signedIn, pages(new([][]string), string(long))); !got.Issues[0].Cut {
		t.Fatal("cut text did not say so")
	}
	if got = RepoIssues(context.Background(), one, signedIn, pages(new([][]string), `[{"number":9,"pull":true}]`)); got.Reason != terminalproto.RepoListFailed {
		t.Fatalf("a pull request's number: %+v", got)
	}
}

func TestRepoIssuesRefusals(t *testing.T) {
	failing := func(err error) GHRunner {
		return func(context.Context, ...string) ([]byte, error) { return nil, err }
	}
	exit := failing(errors.New("exit status 1"))
	for name, tc := range map[string]struct {
		check, list GHRunner
		want        terminalproto.RepoListReason
	}{
		"not signed in":    {exit, exit, terminalproto.RepoListNotSignedIn},
		"no such issues":   {signedIn, exit, terminalproto.RepoListFailed},
		"gh missing":       {signedIn, failing(errGHMissing), terminalproto.RepoListDenied},
		"output cut short": {signedIn, failing(errGHOutputTooLong), terminalproto.RepoListFailed},
		"not JSON":         {signedIn, pages(new([][]string), "HTTP 502"), terminalproto.RepoListFailed},
		"no runners":       {nil, nil, terminalproto.RepoListFailed},
	} {
		if got := RepoIssues(context.Background(), issuesOf, tc.check, tc.list); got.Reason != tc.want || len(got.Issues) != 0 {
			t.Errorf("%s: got %+v, want reason %q", name, got, tc.want)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	waiting := func(ctx context.Context, _ ...string) ([]byte, error) { <-ctx.Done(); return nil, ctx.Err() }
	if got := RepoIssues(ctx, issuesOf, waiting, waiting); got.Reason != terminalproto.RepoListTimedOut {
		t.Fatalf("out of time: %+v", got)
	}
}
