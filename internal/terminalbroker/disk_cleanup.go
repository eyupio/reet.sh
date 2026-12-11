package terminalbroker

import (
	"context"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func (b *Broker) DiskCleanup(ctx context.Context, uid int64, agent string, in terminalproto.DiskCleanup) (terminalproto.DiskCleanupResult, error) {
	p, err := b.peer(uid, agent, true)
	if err != nil {
		return terminalproto.DiskCleanupResult{}, err
	}
	caps, err := b.st.RemoteCapabilitiesFor(uid, agent)
	if err != nil || caps.Generation != p.Generation {
		return terminalproto.DiskCleanupResult{}, ErrNotSent
	}
	if !caps.Capabilities.DiskCleanup {
		return terminalproto.DiskCleanupResult{State: "unsupported"}, nil
	}
	if caps.Capabilities.Locked {
		return terminalproto.DiskCleanupResult{State: "denied"}, nil
	}
	body, err := p.ask(ctx, in, 8*time.Second)
	if err != nil {
		return terminalproto.DiskCleanupResult{}, err
	}
	if result, ok := body.(*terminalproto.DiskCleanupResult); ok {
		return *result, nil
	}
	if result, ok := body.(*terminalproto.Result); ok && (result.Code == terminalproto.Denied || result.Code == terminalproto.Locked) {
		return terminalproto.DiskCleanupResult{State: "denied"}, nil
	}
	return terminalproto.DiskCleanupResult{}, ErrMachineAnswer
}
