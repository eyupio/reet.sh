package terminalbroker

import (
	"errors"
	"reflect"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func TestRepoIssuesIsForwardedAndNeedsTheCapability(t *testing.T) {
	caps := repoListCapabilities()
	caps.RepoIssues = true
	f := browseFixture(t, caps)
	req := terminalproto.RepoIssues{Repo: "acme/site", Label: "reet"}
	want := terminalproto.RepoIssuesResult{Issues: []terminalproto.RepoIssue{{Number: 7, Title: "Export", Open: true, Labelled: true}}}
	f.answering(func(terminalproto.Body) terminalproto.Body { return want })
	if got, err := f.b.RepoIssues(t.Context(), f.uid, f.agent, req); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, err)
	}
	if sent := f.sentRequests(); len(sent) != 1 || !reflect.DeepEqual(sent[0], req) {
		t.Fatalf("request not forwarded exactly: %+v", sent)
	}
	// A machine that lists repositories but shipped before issues is never asked.
	old := browseFixture(t, repoListCapabilities())
	if _, err := old.b.RepoIssues(t.Context(), old.uid, old.agent, req); !errors.Is(err, ErrRepoIssuesUnsupported) || len(old.sentRequests()) != 0 {
		t.Fatalf("err = %v, sent %d", err, len(old.sentRequests()))
	}
}
