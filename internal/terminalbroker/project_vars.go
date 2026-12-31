package terminalbroker

import (
	"context"
	"errors"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// ProjectVarsCallTimeout is the controller's deadline for a machine to save or delete a project's variables.
var ProjectVarsCallTimeout = 30 * time.Second

var (
	// ErrProjectVarsUnsupported means the machine runs a reet from before project-vars-v1; nothing was sent.
	ErrProjectVarsUnsupported = errors.New("machine does not keep projects' variables")
	// ErrProjectVarsOff means the machine is connected with terminal access off, or cannot run terminals; nothing was sent.
	ErrProjectVarsOff = errors.New("terminal access is off on that machine")
)

// ProjectVarsReady is why SetProjectVars would send the machine nothing now, or nil.
func (b *Broker) ProjectVarsReady(uid int64, agent string) error {
	_, err := b.projectVarsPeer(uid, agent)
	return err
}

func (b *Broker) projectVarsPeer(uid int64, agent string) (*Peer, error) {
	p, err := b.peer(uid, agent, true)
	if err != nil {
		if p, _ := b.peer(uid, agent, false); p != nil && !errors.Is(err, ErrLocked) {
			p.mu.Lock()
			defer p.mu.Unlock()
			if !p.enabled {
				return nil, ErrProjectVarsOff
			}
		}
		return nil, err
	}
	caps, err := b.st.RemoteCapabilitiesFor(uid, agent)
	if err != nil || caps.Generation != p.Generation {
		return nil, ErrOffline
	}
	if !caps.Capabilities.ProjectVars {
		return nil, ErrProjectVarsUnsupported
	}
	return p, nil
}

// SetProjectVars asks the machine to set or remove a project's variables. req may hold a secret, which goes in that one
// message and nowhere else. The machine's answer is returned as it came, a refusal as its Reason, for the caller to
// word. An error is Unheard whenever the message may have reached the machine.
func (b *Broker) SetProjectVars(ctx context.Context, uid int64, agent string, req terminalproto.ProjectVars) (terminalproto.ProjectVarsResult, error) {
	var none terminalproto.ProjectVarsResult
	if err := validWorktreeRequest(req); err != nil {
		return none, err
	}
	p, err := b.projectVarsPeer(uid, agent)
	if err != nil {
		return none, err
	}
	body, err := p.ask(ctx, req, ProjectVarsCallTimeout)
	switch {
	case err == nil:
	case errors.Is(err, ErrLocked), errors.Is(err, ErrNoRoom), Unheard(err):
		return none, err
	default:
		return none, errReplyLost{} // A send that failed part way, or a caller that stopped waiting.
	}
	if r, ok := body.(*terminalproto.Result); ok && r.Code == terminalproto.Denied {
		return none, store.LockedError{Was: ErrDenied} // What a locked machine says to a controller from before the lock.
	}
	r, ok := body.(*terminalproto.ProjectVarsResult)
	if !ok {
		return none, ErrMachineAnswer
	}
	return *r, nil
}
