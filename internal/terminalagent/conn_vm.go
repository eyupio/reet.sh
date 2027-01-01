//go:build linux || darwin

package terminalagent

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

var (
	// vmSlot is one VM being made or ended on this machine at a time,
	// whichever connection asked: each start waits for a guest to enrol.
	vmSlot     = make(chan struct{}, 1)
	vmsRunning atomic.Int32
	// vmMakeAnswerAfter is when a VM that is still being made is answered
	// timed_out. It is under the controller's 3 minutes 15 seconds
	// (terminalbroker.VMMakeCallTimeout), so the answer arrives first.
	vmMakeAnswerAfter = 3 * time.Minute
	// vmMakeStopBefore is how long before that the work is told to stop, so
	// it removes what it made and says so itself.
	vmMakeStopBefore = 15 * time.Second
	// vmEndAnswerAfter is under the controller's 2 minutes 15 seconds
	// (terminalbroker.VMEndCallTimeout). A shutdown waits a minute for the
	// guest before the VM is stopped.
	vmEndAnswerAfter = 2 * time.Minute
	// vmBringAnswerAfter is a bring's: under the controller's 4 minutes 15 seconds
	// (terminalbroker.VMBringCallTimeout). The guest gets two minutes to give its work, which is then landed.
	vmBringAnswerAfter = 4 * time.Minute
	// projectWorkSlot is one merge or discard of a VM's work at a time on this machine, whichever connection asked,
	// apart from the VM slot: a merge does not wait for a VM being made.
	projectWorkSlot    = make(chan struct{}, 1)
	projectWorkRunning atomic.Int32
	// projectWorkAnswerAfter is under the controller's 30 seconds (terminalbroker.ProjectWorkCallTimeout).
	projectWorkAnswerAfter = 25 * time.Second
)

func (r *agentReq) handleVMMake(op *terminalproto.VMMake) error {
	callCtx, opts := r.callCtx, r.opts
	if opts.MakeVM == nil || !allowed(opts.Consent) {
		r.reply.Body = terminalproto.VMMakeResult{Reason: terminalproto.VMMakeDenied}
		return r.send(callCtx, r.reply)
	}
	req, makeVM, limit, boots := *op, opts.MakeVM, vmMakeAnswerAfter-vmMakeStopBefore, r.features.Has(terminalproto.ProjectVarsVMFeature)
	return r.aside(callCtx, r.reply, vmSlot, &vmsRunning, vmMakeAnswerAfter,
		terminalproto.VMMakeResult{Reason: terminalproto.VMMakeBusy}, terminalproto.VMMakeResult{Reason: terminalproto.VMMakeTimedOut},
		func(ctx context.Context) terminalproto.Body {
			ctx, cancel := context.WithTimeout(ctx, limit)
			defer cancel()
			result := makeVM(ctx, req)
			// A controller from before project-vars-vm-v1 refuses a field it does not know.
			result.Booted = result.Booted && boots
			return result
		})
}

func (r *agentReq) handleVMEnd(op *terminalproto.VMEnd) error {
	callCtx, opts := r.callCtx, r.opts
	if opts.EndVM == nil || !allowed(opts.Consent) {
		r.reply.Body = terminalproto.VMEndResult{Reason: terminalproto.VMMakeDenied}
		return r.send(callCtx, r.reply)
	}
	req, endVM, sized, after := *op, opts.EndVM, r.features.Has(terminalproto.VMAgainFeature), vmEndAnswerAfter
	if req.Bring != nil {
		after = vmBringAnswerAfter
	}
	// The VM slot, held until the work has ended: a delete cannot be
	// stopped, and no VM is made beside one.
	return r.asideHolding(callCtx, r.reply, vmSlot, &vmsRunning, after, true,
		terminalproto.VMEndResult{Reason: terminalproto.VMMakeBusy}, terminalproto.VMEndResult{Reason: terminalproto.VMMakeTimedOut},
		func(ctx context.Context) terminalproto.Body {
			result := endVM(ctx, req)
			if !sized {
				// A controller from before vm-again-v1 refuses a field it does not know.
				result.DiskBytes = 0
			}
			return result
		})
}

// handleVMTemplate begins making the template again, in the background, and answers at once: the report says when
// it is done.
func (r *agentReq) handleVMTemplate() error {
	if r.opts.RebuildVMTemplate == nil || !allowed(r.opts.Consent) {
		r.reply.Body = terminalproto.VMTemplateResult{Reason: terminalproto.VMMakeDenied}
	} else {
		r.reply.Body = r.opts.RebuildVMTemplate()
	}
	return r.send(r.callCtx, r.reply)
}

// handleVMLimits saves the machine's VM limits, for the VMs started from then on.
func (r *agentReq) handleVMLimits(op *terminalproto.VMLimits) error {
	if r.opts.SetVMLimits == nil || !allowed(r.opts.Consent) {
		r.reply.Body = terminalproto.VMLimitsResult{Reason: terminalproto.VMMakeDenied}
	} else {
		r.reply.Body = r.opts.SetVMLimits(*op)
	}
	return r.send(r.callCtx, r.reply)
}

func (r *agentReq) handleProjectWork(op *terminalproto.ProjectWork) error {
	callCtx, opts := r.callCtx, r.opts
	if opts.ProjectWork == nil || !allowed(opts.Consent) {
		r.reply.Body = terminalproto.ProjectWorkResult{Reason: terminalproto.VMMakeDenied}
		return r.send(callCtx, r.reply)
	}
	req, work := *op, opts.ProjectWork
	// The slot is held until git has finished with the folder, even past the answer: nothing else starts on it then.
	return r.asideHolding(callCtx, r.reply, projectWorkSlot, &projectWorkRunning, projectWorkAnswerAfter, true,
		terminalproto.ProjectWorkResult{Reason: terminalproto.VMMakeBusy}, terminalproto.ProjectWorkResult{Reason: terminalproto.VMMakeTimedOut},
		func(ctx context.Context) terminalproto.Body { return work(ctx, req) })
}
