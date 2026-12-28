package terminalbroker

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

var ErrInspectUnsupported = errors.New("Update reet on this machine to inspect session files and GitHub status.")

var (
	// inspectCallTimeout is the controller's deadline for one inspect request.
	inspectCallTimeout = 16 * time.Second
	// inspectBusyWait is how long to wait before asking a machine again that is
	// already inspecting another folder or reading GitHub.
	inspectBusyWait = 200 * time.Millisecond
	// inspectBusyBudget bounds how long a busy machine is asked again. The
	// machine answers a GitHub inspect by 14 s, so this covers one other read.
	inspectBusyBudget = 20 * time.Second
)

// InspectSession binds every view to an account-owned session's workspace: its
// own worktree, or, for a terminal in a shared checkout, the checkout its
// machine says it is working in now.
func (b *Broker) InspectSession(ctx context.Context, uid int64, session, view, path string) (terminalproto.InspectResult, error) {
	if (terminalproto.Inspect{Dir: "/", View: view, Path: path}).Validate() != nil {
		return terminalproto.InspectResult{}, terminalproto.ErrInvalid
	}
	s, err := b.st.TerminalSessionFor(uid, session)
	if err != nil {
		return terminalproto.InspectResult{}, ErrDenied
	}
	dir := s.WorktreePath
	if dir == "" {
		dir = s.Dir
	}
	// A later session can work in a worktree an earlier one made, with only Dir to say so.
	shared := s.WorktreePath == "" && !strings.Contains(s.Dir, "/.reet/worktrees/")
	req := terminalproto.Inspect{Dir: dir, View: view, Path: path}
	if shared && !s.Structured {
		req.Session = s.ID
	}
	if dir == "" && req.Session == "" {
		return terminalproto.InspectResult{Reason: "unavailable"}, nil
	}
	p, caps, err := b.machinePeer(uid, s.AgentID, req)
	if err != nil {
		return terminalproto.InspectResult{}, err
	}
	if !caps.Inspect {
		return terminalproto.InspectResult{}, ErrInspectUnsupported
	}
	if !caps.InspectFollow {
		req.Session = ""
	}
	if dir == "" && req.Session == "" {
		return terminalproto.InspectResult{Reason: "unavailable"}, nil
	}
	result, err := askInspect(ctx, p, req)
	if shared && result.Pull != nil && finishedBefore(result.Pull, s.CreatedAt) {
		result.Pull, result.Reason = nil, InspectEarlierPull
	}
	return result, err
}

// InspectEarlierPull is the controller's own reason for leaving out a pull
// request: a shared checkout stays on whatever branch it was last used for, so
// one merged or closed before the session began is not the session's.
const InspectEarlierPull = "earlier_pull"

func finishedBefore(p *terminalproto.InspectPull, started int64) bool {
	finished := max(p.MergedAt, p.ClosedAt)
	return finished > 0 && finished < started
}

// askInspect sends an inspect request and asks again while the machine says
// another inspect holds its slot.
func askInspect(ctx context.Context, p *Peer, req terminalproto.Inspect) (terminalproto.InspectResult, error) {
	deadline := time.NewTimer(inspectBusyBudget)
	defer deadline.Stop()
	for {
		body, err := p.ask(ctx, req, inspectCallTimeout)
		if err != nil {
			return terminalproto.InspectResult{}, err
		}
		result, ok := body.(*terminalproto.InspectResult)
		if !ok {
			return terminalproto.InspectResult{}, ErrMachineAnswer
		}
		if result.Reason != "busy" {
			return *result, nil
		}
		select {
		case <-ctx.Done():
			return *result, nil
		case <-deadline.C:
			return *result, nil
		case <-time.After(inspectBusyWait):
		}
	}
}

// InspectFolder reads the status of a folder on the account's machine: for a
// saved project's folder (the controller's own record, never a browser path),
// to learn which GitHub repository its origin is. Sent only to a connection
// that reported the inspect capability.
func (b *Broker) InspectFolder(ctx context.Context, uid int64, agent, dir string) (terminalproto.InspectResult, error) {
	return b.InspectFolderView(ctx, uid, agent, dir, "status", nil, 0)
}

// InspectFolderView is InspectFolder for the status or the GitHub view. The
// folder is the controller's own record of where a pipeline works, on a
// machine the account owns. required names the checks a project requires, for
// the GitHub view: they are sent only to a machine that reported
// inspect-required-v1, and an older one is asked as before (its answer has no
// InspectPull.RequiredFirst). pull names a pull request by its number when the
// controller knows one, sent only to a machine that reported inspect-pull-v1.
func (b *Broker) InspectFolderView(ctx context.Context, uid int64, agent, dir, view string, required []string, pull int) (terminalproto.InspectResult, error) {
	if view != "status" && view != "github" {
		return terminalproto.InspectResult{}, terminalproto.ErrInvalid
	}
	if view != "github" {
		required, pull = nil, 0
	}
	req := terminalproto.Inspect{Dir: dir, View: view, Required: required, Pull: pull}
	p, caps, err := b.machinePeer(uid, agent, req)
	if err != nil {
		return terminalproto.InspectResult{}, err
	}
	if !caps.Inspect {
		return terminalproto.InspectResult{}, ErrInspectUnsupported
	}
	if !caps.InspectRequired {
		req.Required = nil
	}
	if !caps.InspectPull {
		req.Pull = 0
	}
	body, err := p.ask(ctx, req, inspectCallTimeout)
	if err != nil {
		return terminalproto.InspectResult{}, err
	}
	result, ok := body.(*terminalproto.InspectResult)
	if !ok {
		return terminalproto.InspectResult{}, ErrMachineAnswer
	}
	return *result, nil
}
