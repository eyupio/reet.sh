package terminalbroker

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// ProjectVarsCallTimeout is the controller's deadline for a machine to save or delete a project's variables.
var ProjectVarsCallTimeout = 30 * time.Second

var (
	// ErrProjectVarsUnsupported means the machine runs a reet without the feature the request needs; nothing was sent.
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

// ProjectVarsError refuses a start that could not be given its project's variables, or whose project's removed ones
// are not deleted yet. Nothing was started.
type ProjectVarsError struct {
	Sentence string
	Err      error
}

func (e *ProjectVarsError) Error() string { return e.Sentence }
func (e *ProjectVarsError) Unwrap() error { return e.Err }

// OnProjectStart sets fn to run before a new session of a project is reserved, so that what its machine has still to
// delete of the project's variables is gone first. Its error refuses the start. It may wait for the machine.
func (b *Broker) OnProjectStart(fn func(ctx context.Context, uid int64, projectID, agent string) error) {
	b.mu.Lock()
	b.projectStart = fn
	b.mu.Unlock()
}

// clearProjectVars runs OnProjectStart's hook for a start that is not on record.
func (b *Broker) clearProjectVars(ctx context.Context, uid int64, agent, request string, in terminalproto.Create) error {
	if _, err := b.st.TerminalOperationFor(uid, agent, "create", request); !errors.Is(err, store.ErrRemoteNotFound) {
		return err
	}
	return b.clearVarsIn(ctx, uid, agent, in.ProjectID, startDir(in))
}

// clearSessionVars is clearProjectVars for a session that is about to be started again.
func (b *Broker) clearSessionVars(ctx context.Context, uid int64, s store.TerminalSession) error {
	return b.clearVarsIn(ctx, uid, s.AgentID, sessionProject(s), s.Dir)
}

func (b *Broker) clearVarsIn(ctx context.Context, uid int64, agent, projectID, dir string) error {
	b.mu.Lock()
	clear := b.projectStart
	b.mu.Unlock()
	if clear == nil {
		return nil
	}
	id, err := b.st.SessionProjectFor(uid, agent, projectID, dir)
	if err != nil {
		return varsUnread(err)
	}
	if id == "" {
		return nil
	}
	return clear(ctx, uid, id, agent)
}

// sessionProject is the project a session was started for, "" for none.
func sessionProject(s store.TerminalSession) string {
	if s.ProjectID == nil {
		return ""
	}
	return *s.ProjectID
}

// startDir is the folder a create starts in, a desk's own included.
func startDir(in terminalproto.Create) string { return cmp.Or(in.Dir, in.Desk.Dir) }

// createVars is the project whose variables a start gets and their names, "" for none: what the request was recorded with,
// or for a new one what there is now. A machine that would not give them is refused here, never sent the start without them.
func (b *Broker) createVars(uid int64, p *Peer, request string, in terminalproto.Create) (id, names string, err error) {
	agent := p.key.agent
	op, err := b.st.TerminalOperationFor(uid, agent, "create", request)
	if err == nil && op.Create != nil {
		return op.Create.Vars, op.Create.VarNames, nil
	}
	if !errors.Is(err, store.ErrRemoteNotFound) {
		return "", "", err
	}
	return b.varsNow(uid, p, in.ProjectID, startDir(in))
}

// sessionVars is createVars for a session that is about to be started again, as they are now. given is those, for
// SessionStartedWithFor once its machine says that it runs with them; until then it may have either.
func (b *Broker) sessionVars(uid int64, p *Peer, s store.TerminalSession) (id, names string, given []store.ProjectVariable, err error) {
	if id, names, err = b.varsNow(uid, p, sessionProject(s), s.Dir); err != nil {
		return "", "", nil, err
	}
	if given, err = b.st.SessionStartingWithFor(uid, s.AgentID, s.ID, id, names); err != nil {
		return "", "", nil, varsUnread(err)
	}
	return id, names, given, nil
}

func (b *Broker) varsNow(uid int64, p *Peer, projectID, dir string) (id, names string, err error) {
	agent := p.key.agent
	if err := NoVMVars(b.st.VariablesOfVMFor(uid, agent)); err != nil {
		return "", "", err
	}
	id, names, err = b.st.VariablesProjectFor(uid, agent, projectID, dir)
	if err != nil {
		return "", "", varsUnread(err)
	}
	if id == "" {
		return "", "", nil
	}
	caps, err := b.st.RemoteCapabilitiesFor(uid, agent)
	if err != nil || caps.Generation != p.Generation {
		return "", "", ErrOffline
	}
	if !caps.Capabilities.ProjectVars || !caps.Capabilities.ProjectVarsStart {
		return "", "", b.varsTooOld(uid, agent, id)
	}
	if !terminalproto.ValidVarNames(names) {
		// A machine refuses more, so its own are fewer: it lost some, and was given others since.
		return "", "", &ProjectVarsError{Sentence: fmt.Sprintf("%s lists more than the %d variables a project may have, so nothing was started. Remove those it does not need.", b.projectName(uid, id), terminalproto.MaxProjectVars)}
	}
	return id, names, nil
}

// NoVMVars is why no VM may be made or woken, and no session started in one, for a project with variables: they would be
// missing there and nothing would say so. It takes what VMVariablesProjectFor and VariablesOfVMFor answer.
//
// shortcut: refused, not given. Part 3 of project variables (docs/superpowers/specs/2026-12-31-project-variables-design.md)
// replaces this: VMMake then carries the project and its names, and the host hands the VM the values.
func NoVMVars(project, _ string, err error) error {
	if err != nil {
		return varsUnread(err)
	}
	if project == "" {
		return nil
	}
	return &ProjectVarsError{Sentence: "reet cannot give a microVM this project's variables yet. Remove them, or open the project on the machine itself."}
}

func varsUnread(err error) error {
	return &ProjectVarsError{Sentence: "reet could not read whether this project has variables, so nothing was started. Try again.", Err: err}
}

func (b *Broker) varsTooOld(uid int64, agent, projectID string) error {
	return &ProjectVarsError{Sentence: b.machineName(uid, agent) + "'s reet is too old to give this session " + b.projectName(uid, projectID) + "'s variables. Update it.", Err: ErrProjectVarsUnsupported}
}

func (b *Broker) projectName(uid int64, id string) string {
	if p, err := b.st.FolderProjectFor(uid, id); err == nil {
		return p.Name
	}
	return "its project"
}

// varsRefusal is the machine's refusal of a start with the variables of the project vars where they are the reason, or nil.
func (b *Broker) varsRefusal(uid int64, vars string, code terminalproto.ResultCode, detail string) *ProjectVarsError {
	if vars == "" || code != terminalproto.ACPUnavailable || !strings.Contains(detail, vars) {
		return nil
	}
	return &ProjectVarsError{Sentence: strings.ReplaceAll(detail, vars, b.projectName(uid, vars))}
}

// varsNotice is what a machine tells a chat with its project's name for the id, which is all that the machine knows, where
// it says that the chat could not be given its variables (terminalhost.ProjectVarsError).
func (b *Broker) varsNotice(uid int64, text string) string {
	_, after, _ := strings.Cut(text, "the variables of project ")
	if id, _, ok := strings.Cut(after, ". "); ok && terminalproto.ValidID(id) {
		return strings.ReplaceAll(text, id, b.projectName(uid, id))
	}
	return text
}
