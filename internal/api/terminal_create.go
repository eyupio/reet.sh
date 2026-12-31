package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// terminalLaunch is what a browser asks a session to start with.
type terminalLaunch struct {
	AgentID   string `json:"agentId"`
	RequestID string `json:"requestId"`
	Title     string `json:"title"`
	Cols      int    `json:"cols"`
	Rows      int    `json:"rows"`
	Tool      string `json:"tool"`
	Base      string `json:"base"`
	// PullLatest overrides, for this one start, whether an isolated session
	// starts from GitHub's latest commit for Base (true) or this machine's
	// copy (false). Absent uses the project's setting, else the account's.
	PullLatest *bool  `json:"pullLatest"`
	Effort     string `json:"effort"`
	// Provider is the billing source a Cline chat or terminal session starts on.
	Provider string `json:"provider"`
	Yolo     bool   `json:"yolo"`
	Resume   bool   `json:"resume"`
	Model    string `json:"model"`
	Dir      string `json:"dir"`
	Prompt   string `json:"prompt"`
	// Worktree is a run token chosen by the caller (the Projects run
	// derives it), never generated here: a retried request must carry the
	// same token so the machine adopts the worktree it already made.
	Worktree string `json:"worktree"`
	Project  string `json:"project"`
	// ProjectID is the folder project the session belongs to, checked
	// here and recorded by the controller only; the machine never sees it.
	ProjectID string `json:"projectId"`
	// Structured starts a reviewed chat; trust confirms the repository
	// plugin warning, which OpenCode is the only reviewed tool to read. Both
	// are controller-side choices and are never inferred by the machine.
	Structured bool   `json:"structured"`
	Trust      bool   `json:"trust"`
	ResumeACP  string `json:"resumeAcp"`
	// TitleOrigin says who named a supplied title: the client may claim
	// "prompt" or "fallback" only for the exact title the controller would
	// have chosen. Anything else, or no claim, is the person's own title.
	TitleOrigin string `json:"titleOrigin"`
	// DeskPane is the desk pane a plain shell is opened for (New tab and
	// Split on a desk). On a machine with desk-shell-v1 it goes as
	// Create.Desk.Pane, so the shell keeps that pane's own command history
	// there; an older machine starts the plain shell without it. It only
	// names a history file under the machine user's own ~/.reet folder.
	DeskPane string `json:"deskPane"`
	// With names other saved projects on the same machine for the agent
	// to have as well, each marked "change" (the default) or "reference".
	With []struct {
		ProjectID string `json:"projectId"`
		Label     string `json:"label"`
	} `json:"with"`
	// images are uploaded files the opening prompt names, each by its path on the machine. The route takes none: the
	// browser writes them into the prompt it sends. A start has them once its machine does (sendImages).
	images []string
	// desk is set for a create that is sent again, to what it was sent with: DeskPane would be read by what the machine
	// can do now, and another create is a conflict.
	desk *terminalproto.DeskRef
}

// launchCreate is the create a launch asks for by itself, before its project and its worktree are looked up.
func launchCreate(in terminalLaunch) (terminalproto.Create, error) {
	if in.DeskPane != "" && !terminalproto.ValidID(in.DeskPane) {
		return terminalproto.Create{}, &projectRefusal{http.StatusBadRequest, "desk_invalid", "deskPane", "That desk pane can't be used.", ""}
	}
	create := terminalproto.Create{Title: in.Title, Cols: in.Cols, Rows: in.Rows, Tool: in.Tool, Model: in.Model, Dir: in.Dir, Prompt: in.Prompt, Worktree: in.Worktree, Project: in.Project, ProjectID: in.ProjectID, Base: in.Base, Effort: in.Effort, Provider: in.Provider, Yolo: in.Yolo, Resume: in.Resume, Structured: in.Structured, Trust: in.Trust, ResumeACP: in.ResumeACP}
	if in.PullLatest != nil {
		create.PullLatest = map[bool]string{true: "yes", false: "no"}[*in.PullLatest]
	}
	// A session started without a title is named from its prompt, or its agent
	// and folder, and the name's owner is recorded with it. Both depend only on
	// the request, so a retry whose reply was lost asks for the same session
	// under the same name and origin.
	create.Title, create.TitleOrigin = terminalproto.ResolveTitle(in.Title, in.TitleOrigin, in.Tool, in.Prompt, in.Dir)
	if len(in.images) > 0 {
		create.Prompt = gaffer.OutcomePromptImages(in.Prompt, in.images)
		if len(create.Prompt) > terminalproto.MaxPromptBytes {
			return terminalproto.Create{}, &projectRefusal{http.StatusUnprocessableEntity, "prompt_too_long", "prompt", "The image paths push the opening prompt past 8,000 bytes. Shorten the prompt or remove an image.", ""}
		}
	}
	return create, nil
}

// resolveLaunch is the create a launch comes to, or why it cannot start. It asks no machine and wakes none.
func (s *server) resolveLaunch(uid int64, in terminalLaunch) (terminalproto.Create, error) {
	create, err := launchCreate(in)
	if err != nil {
		return terminalproto.Create{}, err
	}
	// The machine, the project and the worktree resolve as on every session route. The project is checked before
	// any machine is asked, so an unknown project is refused the same way whether the machine is online or not.
	plan := s.resolveSessionStart(startAsk{uid: uid, agentID: in.AgentID, requestID: in.RequestID, create: create})
	if b := plan.Blocking; b != nil {
		if b.Err != nil {
			return terminalproto.Create{}, b.Err
		}
		return terminalproto.Create{}, &projectRefusal{http.StatusConflict, b.Code, b.Field, b.Message, ""}
	}
	create = plan.Create
	if len(in.With) > 0 {
		if err := s.terminalCreateWith(uid, in, &create); err != nil {
			return terminalproto.Create{}, err
		}
	}
	if in.desk != nil {
		create.Desk = *in.desk
	} else {
		s.terminalCreateDeskPane(uid, in.AgentID, in.DeskPane, &create)
	}
	return create, nil
}

// createFromLaunch starts the session a launch asks for. Its error is one terminalCreateError answers.
func (s *server) createFromLaunch(ctx context.Context, uid int64, in terminalLaunch) (store.TerminalSession, error) {
	create, err := s.resolveLaunch(uid, in)
	if err != nil {
		return store.TerminalSession{}, err
	}
	// Last of the server's own checks, so a start refused for its project boots nothing. What the broker refuses
	// (the session limit, a launch it will not send) is still found after the VM is back.
	if _, asleep := s.wakeKeptVM(ctx, uid, in.AgentID); asleep != "" {
		return store.TerminalSession{}, &projectRefusal{http.StatusConflict, "vm_not_started", "agentId", asleep, ""}
	}
	session, started, err := s.terminals.CreateSession(ctx, uid, in.AgentID, in.RequestID, create)
	if err != nil {
		return store.TerminalSession{}, err
	}
	if started && create.Tool != "" {
		s.auditTerminalLaunch(uid, in.AgentID, create, session)
	}
	return session, nil
}

// createFailure is a refusal of a create as data, for a start whose request was answered before it was made.
type createFailure struct{ Code, Field, Sentence, Detail string }

// createFailureOf is what the create route answers for err, read back from that answer so the two cannot differ.
func (s *server) createFailureOf(err error, uid int64, agent, tool string) createFailure {
	capture := &replyCapture{header: http.Header{}}
	s.terminalCreateError(capture, err, uid, agent, tool)
	var reply struct{ Code, Field, Error, Detail string }
	_ = json.Unmarshal(capture.body.Bytes(), &reply)
	return createFailure{Code: reply.Code, Field: reply.Field, Sentence: reply.Error, Detail: reply.Detail}
}

// startFailureOf is why the start of launch failed with err. It says what the create route does, but what that route
// leaves to its answer's status, which nobody who reads a start has, gets a code and a sentence for a person.
func (s *server) startFailureOf(err error, uid int64, launch *terminalLaunch) createFailure {
	why := s.createFailureOf(err, uid, launch.AgentID, launch.Tool)
	switch {
	case why.Code != "":
		return why
	case s.createUnanswered(uid, launch):
		return createFailure{Code: "machine_unavailable", Sentence: sentenceNeverHeard}
	case errors.Is(err, store.ErrTerminalCapacity):
		why.Code = "session_limit"
	case errors.Is(err, store.ErrRemoteNotFound):
		why.Code = "unknown_machine"
	case errors.Is(err, terminalbroker.ErrDenied):
		why.Code = "machine_refused"
	case errors.Is(err, terminalproto.ErrInvalid):
		why.Code = "invalid_launch"
	case errors.Is(err, terminalbroker.ErrNoRoom):
		why.Code = "machine_unavailable"
	case errors.Is(err, terminalbroker.ErrConflict), errors.Is(err, store.ErrTerminalConflict):
		return createFailure{Code: "request_changed", Sentence: "That request changed. Start it again."}
	default:
		why.Code = "machine_unavailable"
	}
	why.Sentence = runMemberSentences[why.Code]
	return why
}
