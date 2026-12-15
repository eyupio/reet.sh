//go:build linux || darwin

package terminalagent

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

var (
	// vmSlot is one VM being made on this machine at a time, whichever
	// connection asked: each start waits for a guest to enrol.
	vmSlot     = make(chan struct{}, 1)
	vmsRunning atomic.Int32
	// vmMakeAnswerAfter is when a VM that is still being made is answered
	// timed_out. It is under the controller's 3 minutes 15 seconds
	// (terminalbroker.VMMakeCallTimeout), so the answer arrives first.
	vmMakeAnswerAfter = 3 * time.Minute
	// vmMakeStopBefore is how long before that the work is told to stop, so
	// it removes what it made and says so itself.
	vmMakeStopBefore = 15 * time.Second
)

func (r *agentReq) handleVMMake(op *terminalproto.VMMake) error {
	callCtx, opts := r.callCtx, r.opts
	if opts.MakeVM == nil || !allowed(opts.Consent) {
		r.reply.Body = terminalproto.VMMakeResult{Reason: terminalproto.VMMakeDenied}
		return r.send(callCtx, r.reply)
	}
	name, makeVM, limit := op.Name, opts.MakeVM, vmMakeAnswerAfter-vmMakeStopBefore
	return r.aside(callCtx, r.reply, vmSlot, &vmsRunning, vmMakeAnswerAfter,
		terminalproto.VMMakeResult{Reason: terminalproto.VMMakeBusy}, terminalproto.VMMakeResult{Reason: terminalproto.VMMakeTimedOut},
		func(ctx context.Context) terminalproto.Body {
			ctx, cancel := context.WithTimeout(ctx, limit)
			defer cancel()
			return makeVM(ctx, name)
		})
}
