package terminalbroker

import (
	"context"
	"errors"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// VMEndCallTimeout is the controller's deadline for ending a VM. The machine
// answers timed_out at 2 minutes; this leaves room for that answer.
var VMEndCallTimeout = 2*time.Minute + 15*time.Second

// VMBringCallTimeout is the deadline for ending a VM that brings its work back. The machine answers timed_out at 4
// minutes; this leaves room for that answer.
var VMBringCallTimeout = 4*time.Minute + 15*time.Second

// ErrVMEndUnsupported means the machine does not end VMs for its controller
// (terminal access off there, or a reet from before vm-end-v1), or does not
// bring work back (no vm-copy-v1 agreed); nothing was sent.
var ErrVMEndUnsupported = errors.New("machine does not end VMs for its controller")

// EndVM asks the machine to end its VM called req.Name: shut down with its
// disk kept, or destroyed (with req.Bring, once its work has landed beside its
// folder). It is sent only to a connection that offered it.
// The machine's answer is returned as it came, a refusal as its Reason, for
// the caller to word; without one the VM is ended, or was not there. A
// machine that does not answer in time is ErrMachineTimeout, and may have
// ended the VM all the same.
func (b *Broker) EndVM(ctx context.Context, uid int64, agent string, req terminalproto.VMEnd) (terminalproto.VMEndResult, error) {
	p, caps, err := b.machinePeer(uid, agent, req)
	if err != nil {
		// Connected with terminal access off is a machine that does not
		// offer this, not one that is away.
		if q, connected := b.peer(uid, agent, false); connected == nil && !errors.Is(err, ErrLocked) && !errors.Is(err, terminalproto.ErrInvalid) {
			q.mu.Lock()
			off := !q.enabled
			q.mu.Unlock()
			if off {
				return terminalproto.VMEndResult{}, ErrVMEndUnsupported
			}
		}
		return terminalproto.VMEndResult{}, err
	}
	// A bring is asked only where vm-copy-v1 was agreed: a machine without it refuses the field as invalid, which
	// ends its connection.
	if !caps.VMEnd || req.Bring != nil && (caps.VMHost == nil || !caps.VMHost.Copy) {
		return terminalproto.VMEndResult{}, ErrVMEndUnsupported
	}
	limit := VMEndCallTimeout
	if req.Bring != nil {
		limit = VMBringCallTimeout
	}
	body, err := p.ask(ctx, req, limit)
	if err != nil {
		return terminalproto.VMEndResult{}, err
	}
	r, ok := body.(*terminalproto.VMEndResult)
	if !ok {
		return terminalproto.VMEndResult{}, ErrMachineAnswer
	}
	return *r, nil
}
