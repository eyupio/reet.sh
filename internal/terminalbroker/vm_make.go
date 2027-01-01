package terminalbroker

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// VMMakeCallTimeout is the controller's deadline for a VM. The machine
// answers timed_out at 3 minutes; this leaves room for that answer.
var VMMakeCallTimeout = 3*time.Minute + 15*time.Second

// ErrVMMakeUnsupported means the machine does not offer to make VMs for its
// controller (VMs off there, or a reet from before vm-make-v1), or does not
// copy folders into them (no vm-copy-v1 agreed); nothing was sent.
var ErrVMMakeUnsupported = errors.New("machine does not make VMs for its controller")

// MakeVM asks the machine to make a VM called req.Name, start it and enrol
// it under itself. It is sent only to a connection that offered it. The
// machine's answer is returned as it came, a refusal as its Reason, for the
// caller to word: without one the VM runs and is enrolled, and with one the
// machine has removed whatever it made. A machine that does not answer in
// time is ErrMachineTimeout, and may have made the VM all the same. With
// req.Again the machine starts the VM of that name it kept, and makes none.
// req.Project and VarNames are what VMVars gave for it.
func (b *Broker) MakeVM(ctx context.Context, uid int64, agent string, req terminalproto.VMMake) (terminalproto.VMMakeResult, error) {
	p, caps, err := b.machinePeer(uid, agent, req)
	if err != nil {
		return terminalproto.VMMakeResult{}, err
	}
	if !b.mayChange(uid) {
		return terminalproto.VMMakeResult{}, ErrReadOnly
	}
	// Starting one again is its own offer, and so is a copy: a machine from
	// before it would refuse a field it does not know.
	if !caps.VMMake || req.Again && !caps.VMAgain || req.Copy != nil && (caps.VMHost == nil || !caps.VMHost.Copy) {
		return terminalproto.VMMakeResult{}, ErrVMMakeUnsupported
	}
	if req.Project != "" && !(caps.ProjectVars && caps.ProjectVarsVM) {
		return terminalproto.VMMakeResult{}, b.varsTooOld(uid, agent, "a microVM", req.Project)
	}
	if err := b.clearVars(ctx, uid, terminalproto.SharedVMVarsPrefix+agent, agent); err != nil {
		return terminalproto.VMMakeResult{}, err
	}
	// On record before it is asked, as an answer may be lost, and taken back only where the VM was surely not started.
	at, err := b.st.VMStartingWithFor(uid, agent, req.Name, req.Project, req.VarNames, time.Now().UnixMilli())
	if err != nil {
		return terminalproto.VMMakeResult{}, VarsUnread(err)
	}
	notStarted := func() {
		if err := b.st.VMNotStartedFor(uid, agent, req.Name, at); err != nil {
			log.Printf("terminal: could not forget what %s was not started with: %v", req.Name, err)
		}
	}
	body, err := p.ask(ctx, req, VMMakeCallTimeout)
	if err != nil {
		if errors.Is(err, ErrLocked) || errors.Is(err, ErrNoRoom) {
			notStarted()
		}
		return terminalproto.VMMakeResult{}, err
	}
	r, ok := body.(*terminalproto.VMMakeResult)
	if !ok {
		return terminalproto.VMMakeResult{}, ErrMachineAnswer
	}
	switch r.Reason {
	case terminalproto.VMMakeBusy, terminalproto.VMMakeDenied:
		notStarted() // Unlike one that failed, which may have started and stayed.
	case "":
		if !req.Again || r.Booted {
			if err := b.st.VMBootedFor(uid, agent, req.Name, at); err != nil {
				log.Printf("terminal: could not forget what %s was started with before: %v", req.Name, err)
			}
		}
	}
	return *r, nil
}
