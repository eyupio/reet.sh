package terminalbroker

import (
	"context"
	"errors"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// ErrRepoIssuesUnsupported means the machine did not report the repo-issues
// capability (an older reet there, gh missing, or terminal access off);
// nothing was sent.
var ErrRepoIssuesUnsupported = errors.New("machine does not support reading GitHub issues")

// RepoIssues asks the machine for a repository's labelled issues, or for one
// issue whole, as its gh sign-in sees them. It is sent only to a connection
// that reported the capability. A refusal comes back as its Reason.
func (b *Broker) RepoIssues(ctx context.Context, uid int64, agent string, req terminalproto.RepoIssues) (terminalproto.RepoIssuesResult, error) {
	p, caps, err := b.machinePeer(uid, agent, req)
	if err != nil {
		return terminalproto.RepoIssuesResult{}, err
	}
	if !caps.RepoIssues {
		return terminalproto.RepoIssuesResult{}, ErrRepoIssuesUnsupported
	}
	body, err := p.ask(ctx, req, RepoListCallTimeout)
	if err != nil {
		return terminalproto.RepoIssuesResult{}, err
	}
	r, ok := body.(*terminalproto.RepoIssuesResult)
	if !ok {
		return terminalproto.RepoIssuesResult{}, ErrMachineAnswer
	}
	return *r, nil
}
