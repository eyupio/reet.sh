package terminalbroker

import (
	"context"
	"errors"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// ProjectWorkCallTimeout is the controller's deadline for a merge or discard of a VM's work. The machine answers
// timed_out at 25 seconds; this leaves room for that answer.
var ProjectWorkCallTimeout = 30 * time.Second

// ErrProjectWorkUnsupported means the machine does not merge a VM's work for its controller (terminal access off
// there, or a reet from before project-work-v1); nothing was sent.
var ErrProjectWorkUnsupported = errors.New("machine does not merge work for its controller")

// ProjectWork asks the machine to merge into its folder, or discard, the work a VM brought back beside it. It is sent
// only to a connection that offered it. The machine's answer is returned as it came, a refusal as its Reason with
// the machine's own sentence; without one the work was merged or discarded. A machine that does not answer in time
// is ErrMachineTimeout, and may have done it all the same.
func (b *Broker) ProjectWork(ctx context.Context, uid int64, agent string, req terminalproto.ProjectWork) (terminalproto.ProjectWorkResult, error) {
	p, caps, err := b.machinePeer(uid, agent, req)
	if err != nil {
		return terminalproto.ProjectWorkResult{}, err
	}
	if !caps.ProjectWork {
		return terminalproto.ProjectWorkResult{}, ErrProjectWorkUnsupported
	}
	body, err := p.ask(ctx, req, ProjectWorkCallTimeout)
	if err != nil {
		return terminalproto.ProjectWorkResult{}, err
	}
	r, ok := body.(*terminalproto.ProjectWorkResult)
	if !ok {
		return terminalproto.ProjectWorkResult{}, ErrMachineAnswer
	}
	return *r, nil
}
