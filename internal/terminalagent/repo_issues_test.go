//go:build linux || darwin

package terminalagent

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// Issues are read only when negotiated, only with terminal access on, and for
// what was asked.
func TestRepoIssuesAreReadWhenAllowed(t *testing.T) {
	want := terminalproto.RepoIssuesResult{Issues: []terminalproto.RepoIssue{{Number: 7, Title: "Export", Open: true, Labelled: true}}}
	req := terminalproto.RepoIssues{Repo: "acme/site", Label: "reet"}
	original := readIssues
	t.Cleanup(func() { readIssues = original })
	asked := 0
	readIssues = func(_ context.Context, got terminalproto.RepoIssues, check, list terminalhost.GHRunner) terminalproto.RepoIssuesResult {
		if asked++; got != req || check == nil || list == nil {
			t.Error("read", got)
		}
		return want
	}
	unasked, _, _ := browseConnector(t, repoListFeatures, nil)
	if err := unasked(t.Context(), message("repo-issues-unasked1", &req)); !errors.Is(err, terminalproto.ErrInvalid) {
		t.Fatal(err)
	}
	features := allFeatures + "," + terminalproto.RepoIssuesFeature
	off, got, _ := browseConnector(t, features, func(o *terminalhost.ManagerOptions) { o.Consent = func() error { return errors.New("off") } })
	if err := off(t.Context(), message("repo-issues-denied-1", &req)); err != nil {
		t.Fatal(err)
	}
	if reply := next(t, got, "repo-issues-denied-1"); !reflect.DeepEqual(reply.Body, terminalproto.RepoIssuesResult{Reason: terminalproto.RepoListDenied}) || asked != 0 {
		t.Fatal(reply.Body, asked)
	}
	handle, got, _ := browseConnector(t, features, nil)
	if err := handle(t.Context(), message("repo-issues-request1", &req)); err != nil {
		t.Fatal(err)
	}
	if reply := next(t, got, "repo-issues-request1"); !reflect.DeepEqual(reply.Body, want) || asked != 1 {
		t.Fatal(reply.Body, asked)
	}
}
