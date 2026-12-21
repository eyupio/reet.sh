package terminalbroker

import (
	"context"
	"errors"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// VMTemplateCallTimeout is the controller's deadline for a machine to begin making its template again. It answers at
// once and makes it in the background.
var VMTemplateCallTimeout = 30 * time.Second

// ErrVMTemplateUnsupported means the machine does not make its template again for its controller (VMs or terminal
// access off there, or a reet from before vm-agents-v1); nothing was sent.
var ErrVMTemplateUnsupported = errors.New("machine does not make its template again for its controller")

// RebuildVMTemplate asks the machine to make its template again with its agents. The machine's answer is returned
// as it came, a refusal as its Reason, for the caller to word.
func (b *Broker) RebuildVMTemplate(ctx context.Context, uid int64, agent string) (terminalproto.VMTemplateResult, error) {
	p, caps, err := b.machinePeer(uid, agent, terminalproto.VMTemplate{})
	if err != nil {
		return terminalproto.VMTemplateResult{}, err
	}
	if !caps.VMTemplate {
		return terminalproto.VMTemplateResult{}, ErrVMTemplateUnsupported
	}
	body, err := p.ask(ctx, terminalproto.VMTemplate{}, VMTemplateCallTimeout)
	if err != nil {
		return terminalproto.VMTemplateResult{}, err
	}
	r, ok := body.(*terminalproto.VMTemplateResult)
	if !ok {
		return terminalproto.VMTemplateResult{}, ErrMachineAnswer
	}
	return *r, nil
}
