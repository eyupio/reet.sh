package terminalbroker

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"reflect"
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

// OnProjectStart sets fn to run before a new session of a project is reserved, or a VM for it asked for, so that what its
// machine has still to delete of the project's variables is gone first. Its error refuses the start. It may wait for the
// machine.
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
	id, err := b.st.SessionProjectFor(uid, agent, projectID, dir)
	if err != nil {
		return VarsUnread(err)
	}
	if id == "" {
		return nil
	}
	return b.clearVars(ctx, uid, id, agent)
}

func (b *Broker) clearVars(ctx context.Context, uid int64, project, agent string) error {
	b.mu.Lock()
	clear := b.projectStart
	b.mu.Unlock()
	if clear == nil {
		return nil
	}
	return clear(ctx, uid, project, agent)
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

// startedAgain is what a session that is started again is given, and what its page said before and says after.
type startedAgain struct {
	given     []store.ProjectVariable
	had, gets *store.StartVariables
}

// sessionVars is createVars for a session that is about to be started again, as they are now. Until its machine answers it
// may have either these or what it had, so where they differ its page says neither until startedWith.
func (b *Broker) sessionVars(uid int64, p *Peer, s store.TerminalSession) (id, names string, again startedAgain, err error) {
	if id, names, err = b.varsNow(uid, p, sessionProject(s), s.Dir); err != nil {
		return "", "", again, err
	}
	if again.given, err = b.st.SessionStartingWithFor(uid, s.AgentID, s.ID, id, names); err != nil {
		return "", "", again, VarsUnread(err)
	}
	again.had, _ = b.st.SessionVariablesSaidFor(uid, s.ID)
	again.gets, _ = b.varsSaid(uid, s.AgentID, sessionProject(s), s.Dir, id, names)
	if !reflect.DeepEqual(again.had, again.gets) {
		if err := b.st.SaySessionVariablesFor(uid, s.ID, nil); err != nil {
			return "", "", again, VarsUnread(err)
		}
	}
	return id, names, again, nil
}

// startedWith records that the session runs with what it was sent. One that fails leaves what it had on record too, and the
// session listed for that.
func (b *Broker) startedWith(uid int64, session string, again startedAgain) {
	_ = b.st.SessionStartedWithFor(uid, session, again.given)
	_ = b.st.SaySessionVariablesFor(uid, session, again.gets)
}

// stillHas puts back what the session's page said, where it goes on as it was: its machine was never asked, or said no before
// it stopped anything. Any other refusal leaves the page with nothing, as the machine may have gone back to the old side with
// the new variables, also where it was locked as it switched.
// shortcut: the new side checks trust and variables once more after the old one stopped, and answers the same. Something has
// to change in that moment for it to refuse only then. Have the machine say which it was if that is ever seen.
func (b *Broker) stillHas(uid int64, session string, again startedAgain, reply terminalproto.Message, err error) {
	var vars *ProjectVarsError
	r, _ := reply.Body.(*terminalproto.Result)
	before := r != nil && (errors.As(err, &vars) || r.Code == terminalproto.ACPTrustRequired || strings.Contains(r.Detail, "so nothing was stopped"))
	if before || errors.Is(err, ErrNoRoom) {
		_ = b.st.SaySessionVariablesFor(uid, session, again.had)
	}
}

// varsNotRead stands for a preview that could not be worked out, which must not look like one of no variables.
var varsNotRead = &store.StartVariables{Doubt: "reet could not read which variables this gets."}

// StartVars is what a session in dir on agent would be given of its project's variables if it was started now, or why that
// would be refused. It is worked out as the start itself does it, and asks no machine. nil is nothing to say, as where the
// machine is away: the start is refused for that.
func (b *Broker) StartVars(uid int64, agent, projectID, dir string) *store.StartVariables {
	p, err := b.peer(uid, agent, true)
	if err != nil {
		// A VM that is shut down is started first, and its sessions are given what it is.
		host, source, repo, err := b.st.VMSourceFor(uid, agent)
		if err != nil {
			return varsNotRead
		}
		if host == "" {
			return nil
		}
		return b.vmInDoubt(uid, agent, b.VMStartVars(uid, host, source, repo), false)
	}
	id, names, err := b.varsNow(uid, p, projectID, dir)
	if err != nil {
		return varsRefused(err)
	}
	said, err := b.varsSaid(uid, agent, projectID, dir, id, names)
	if err != nil {
		return varsNotRead
	}
	return b.vmInDoubt(uid, agent, said, true)
}

// SessionVars is what the page of a session says that it was given, with what its VM may hold now.
func (b *Broker) SessionVars(uid int64, session string) (*store.StartVariables, error) {
	said, err := b.st.SessionVariablesSaidFor(uid, session)
	if err != nil {
		return nil, err
	}
	s, err := b.st.TerminalSessionFor(uid, session)
	if err != nil || !s.State.ReservesQuota() {
		return said, err
	}
	if said = b.vmInDoubt(uid, s.AgentID, said, false); said == varsNotRead {
		return nil, errors.New("what its microVM may hold could not be read")
	}
	return said, nil
}

// vmInDoubt adds to said what reet cannot be sure of where agent is a VM: that it still holds what was removed or replaced,
// and, before a start in one that runs, that it has all that the start is to get. It may be all that there is to say.
func (b *Broker) vmInDoubt(uid int64, agent string, said *store.StartVariables, starting bool) *store.StartVariables {
	var names, doubts []string
	if said != nil {
		if said.Refused != "" || said.Doubt != "" {
			return said
		}
		names = said.Names
	}
	lacks, old, err := b.st.VMVariablesInDoubtFor(uid, agent, names)
	if err != nil {
		return varsNotRead
	}
	if starting && len(lacks) > 0 {
		doubts = append(doubts, "This microVM may not have "+strings.Join(lacks, ", ")+" yet. Stop it and start it on Machines, or start in a new one.")
	}
	if old {
		doubts = append(doubts, "This microVM may still hold variables that were removed or replaced. Stop it if it runs, then start it on Machines to clear them.")
	}
	if len(doubts) == 0 {
		return said
	}
	if said == nil {
		said = &store.StartVariables{}
	}
	said.Doubt = strings.Join(doubts, " ")
	return said
}

// VMStartVars is StartVars for a VM that host would make for the project projectID, or else for its repository repo.
func (b *Broker) VMStartVars(uid int64, host, projectID, repo string) *store.StartVariables {
	id, names, err := b.vmVarsNow(uid, host, projectID, repo)
	if errors.Is(err, ErrOffline) {
		return &store.StartVariables{Refused: b.machineName(uid, host) + " is not connected."}
	}
	if err != nil {
		return varsRefused(err)
	}
	said, err := b.vmVarsSaid(uid, host, projectID, repo, id, names)
	if err != nil {
		return varsNotRead
	}
	return said
}

func varsRefused(err error) *store.StartVariables {
	var refused *ProjectVarsError
	if !errors.As(err, &refused) {
		return nil
	}
	return &store.StartVariables{Refused: refused.Sentence}
}

// varsSaid is what a person is told of a start that gets the variables names of the project id, "" for none. Then it is
// told why, where a project that the start looks like has some.
func (b *Broker) varsSaid(uid int64, agent, projectID, dir, id, names string) (*store.StartVariables, error) {
	if id != "" {
		return &store.StartVariables{Project: b.projectName(uid, id), Names: strings.Split(names, ",")}, nil
	}
	host, source, repo, err := b.st.VMSourceFor(uid, agent)
	if err != nil {
		return nil, err
	}
	if host != "" {
		return b.vmVarsSaid(uid, host, source, repo, "", "")
	}
	if missed, err := b.st.VariablesMissedFor(uid, agent, projectID, dir); err != nil || !missed {
		return nil, err
	}
	why := ""
	switch {
	case dir == "":
		why = "it starts in the home folder, for no project"
	case strings.Contains(dir, "/.reet/worktrees/"):
		why = "reet is not certain which project its worktree was made from"
	}
	return &store.StartVariables{Why: why}, nil
}

func (b *Broker) vmVarsSaid(uid int64, host, projectID, repo, id, names string) (*store.StartVariables, error) {
	if id != "" {
		return &store.StartVariables{Project: b.projectName(uid, id), Names: strings.Split(names, ",")}, nil
	}
	if missed, err := b.st.VMVariablesMissedFor(uid, host, projectID, repo); err != nil || !missed {
		return nil, err
	}
	if projectID != "" {
		return &store.StartVariables{Why: "its project is not on " + b.machineName(uid, host) + " any more"}, nil
	}
	return &store.StartVariables{Why: "more than one project on " + b.machineName(uid, host) + " is of " + repo}, nil
}

func (b *Broker) varsNow(uid int64, p *Peer, projectID, dir string) (id, names string, err error) {
	agent := p.key.agent
	// In a VM it is the project that the VM was made from. The VM was handed the values as it started, and refuses the
	// session itself where it has none for one of the names.
	id, names, err = b.st.VariablesOfVMFor(uid, agent)
	inVM := id != ""
	if err == nil && !inVM {
		id, names, err = b.st.VariablesProjectFor(uid, agent, projectID, dir)
	}
	if err != nil {
		return "", "", VarsUnread(err)
	}
	if other, err := b.st.VMOfAnotherProjectFor(uid, agent); err != nil {
		return "", "", VarsUnread(err)
	} else if other {
		// Its machine starts it again for no other project's variables, but does start it without any.
		what := "Start in a new microVM."
		if names == "" {
			what = "Start in a new microVM, or stop this one and then start it on Machines in reet, which offers that after about five minutes."
		}
		return "", "", &ProjectVarsError{Sentence: "This microVM may still hold the variables of another project of its repository, so nothing was started in it. " + what}
	}
	if id == "" {
		return "", "", nil
	}
	caps, err := b.st.RemoteCapabilitiesFor(uid, agent)
	if err != nil || caps.Generation != p.Generation {
		return "", "", ErrOffline
	}
	if !caps.Capabilities.ProjectVars || !caps.Capabilities.ProjectVarsStart {
		if inVM {
			return "", "", &ProjectVarsError{Sentence: b.machineName(uid, agent) + "'s reet is too old to give this session " + b.projectName(uid, id) + "'s variables. Run reet agent vm prepare on the machine that hosts it, then start in a new microVM.", Err: ErrProjectVarsUnsupported}
		}
		return "", "", b.varsTooOld(uid, agent, "this session", id)
	}
	if err := b.varsTooMany(uid, id, names); err != nil {
		return "", "", err
	}
	return id, names, nil
}

// VMVars is the project whose variables host is to give a VM and their names, "" for none: of the project projectID that the
// VM is made for, or else of its repository repo. What host has still to delete of the project's goes first, for which it
// may wait. An error is a ProjectVarsError, or ErrOffline: the VM must not be asked for without them.
func (b *Broker) VMVars(ctx context.Context, uid int64, host, projectID, repo string) (project, names string, err error) {
	id, err := b.st.VMProjectFor(uid, host, projectID, repo)
	if err != nil {
		return "", "", VarsUnread(err)
	}
	if id == "" {
		return "", "", nil
	}
	clearing, cancel := context.WithTimeout(ctx, ProjectVarsCallTimeout) // for all of them, however many there are
	defer cancel()
	if err := b.clearVars(clearing, uid, id, host); err != nil {
		return "", "", err
	}
	return b.vmVarsNow(uid, host, projectID, repo) // after the wait, in which they may have changed
}

// vmVarsNow is VMVars with nothing asked of host.
func (b *Broker) vmVarsNow(uid int64, host, projectID, repo string) (project, names string, err error) {
	if project, names, err = b.st.VMVariablesProjectFor(uid, host, projectID, repo); err != nil {
		return "", "", VarsUnread(err)
	}
	if project == "" {
		return "", "", nil
	}
	if !b.Ready(uid, host) && !b.Locked(uid, host) {
		return "", "", ErrOffline // what it can do is not known then, which is not that it is too old
	}
	caps, err := b.st.RemoteCapabilitiesFor(uid, host)
	if err != nil {
		return "", "", VarsUnread(err)
	}
	if !caps.Capabilities.ProjectVars || !caps.Capabilities.ProjectVarsVM {
		return "", "", b.varsTooOld(uid, host, "a microVM", project)
	}
	return project, names, b.varsTooMany(uid, project, names)
}

// VMVarsAgain is VMVars for vm, a VM that is about to be started again.
func (b *Broker) VMVarsAgain(ctx context.Context, uid int64, vm string) (project, names string, err error) {
	host, source, repo, err := b.st.VMSourceFor(uid, vm)
	if err != nil {
		return "", "", VarsUnread(err)
	}
	return b.VMVars(ctx, uid, host, source, repo)
}

// VarsUnread refuses a start whose project's variables could not be looked up.
func VarsUnread(err error) error {
	return &ProjectVarsError{Sentence: "reet could not read whether this project has variables, so nothing was started. Try again.", Err: err}
}

func (b *Broker) varsTooOld(uid int64, agent, what, projectID string) error {
	return &ProjectVarsError{Sentence: b.machineName(uid, agent) + "'s reet is too old to give " + what + " " + b.projectName(uid, projectID) + "'s variables. Update it.", Err: ErrProjectVarsUnsupported}
}

// varsTooMany refuses more names than a machine takes. It refuses more itself, so its own are fewer: it lost some, and was
// given others since.
func (b *Broker) varsTooMany(uid int64, projectID, names string) error {
	if terminalproto.ValidVarNames(names) {
		return nil
	}
	return &ProjectVarsError{Sentence: fmt.Sprintf("%s lists more than the %d variables a project may have, so nothing was started. Remove those it does not need.", b.projectName(uid, projectID), terminalproto.MaxProjectVars)}
}

func (b *Broker) projectName(uid int64, id string) string {
	if p, err := b.st.FolderProjectFor(uid, id); err == nil {
		return p.Name
	}
	return "its project"
}

// varsRefusal is agent's refusal of a start with the variables of the project vars where they are the reason, or nil. A VM's
// own words may name no project (terminalhost.ProjectVarsError), and its reet may be from before it looked for the
// variables in what the VM was handed.
func (b *Broker) varsRefusal(uid int64, agent, vars string, code terminalproto.ResultCode, detail string) *ProjectVarsError {
	const unnamed = "reet could not give this session its project's variables. "
	if code != terminalproto.ACPUnavailable || !(vars != "" && strings.Contains(detail, vars) || strings.HasPrefix(detail, unnamed)) {
		return nil
	}
	host, _, _, _ := b.st.VMSourceFor(uid, agent)
	if why, ok := strings.CutPrefix(detail, unnamed); ok && vars != "" {
		return &ProjectVarsError{Sentence: "reet could not give this session the variables of project " + b.projectName(uid, vars) + ". " + why}
	}
	if before, name, ok := strings.Cut(detail, "This machine has no value for "); ok && host != "" {
		detail = before + "The machine that hosts this microVM did not hand it " + strings.TrimSuffix(name, ". Add it again.") + ". Stop the microVM and then start it on Machines in reet, which offers that after about five minutes."
	}
	if vars == "" {
		return &ProjectVarsError{Sentence: detail}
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
