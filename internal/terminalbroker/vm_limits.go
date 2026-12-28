package terminalbroker

import (
	"context"
	"errors"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// VMLimitsCallTimeout is the controller's deadline for a machine to save its VM limits.
var VMLimitsCallTimeout = 30 * time.Second

// ErrVMLimitsUnsupported means the machine does not change its VM limits for its controller (VMs or terminal access
// off there, or a reet from before vm-limits-v1); nothing was sent.
var ErrVMLimitsUnsupported = errors.New("machine does not change its VM limits for its controller")

// SetVMLimits asks the machine to change its VM limits. The machine's answer is returned as it came, a refusal as its
// Reason, for the caller to word.
func (b *Broker) SetVMLimits(ctx context.Context, uid int64, agent string, limits terminalproto.VMLimits) (terminalproto.VMLimitsResult, error) {
	p, caps, err := b.machinePeer(uid, agent, limits)
	if err != nil {
		return terminalproto.VMLimitsResult{}, err
	}
	if !caps.VMLimits {
		return terminalproto.VMLimitsResult{}, ErrVMLimitsUnsupported
	}
	body, err := p.ask(ctx, limits, VMLimitsCallTimeout)
	if err != nil {
		return terminalproto.VMLimitsResult{}, err
	}
	r, ok := body.(*terminalproto.VMLimitsResult)
	if !ok {
		return terminalproto.VMLimitsResult{}, ErrMachineAnswer
	}
	return *r, nil
}
