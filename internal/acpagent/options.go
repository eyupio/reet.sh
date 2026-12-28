//go:build linux || darwin

package acpagent

import (
	"io"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// Options is one chat session's connector-owned launch data. No controller
// argument beyond these fields reaches the process.
type Options struct {
	// Agent is the adapter profile from the registry.
	Agent Spec
	// NativeTerminal enables a reviewed same-process native TUI companion.
	NativeTerminal bool
	// Binary overrides the spec command (tests and explicit installs).
	Binary string
	Dir    string
	Home   string
	Model  string
	Effort string
	// Provider is the billing source to apply once the session is open, before
	// Model and Effort. Empty keeps the agent's own choice. It is ignored when
	// Resume is set: a reattach restores what the agent stored.
	Provider string
	Trust    bool
	// MCP is reet's own MCP server for this chat (a Factory stage's two skill
	// tools). It is passed at session/new or session/load only when the agent's
	// initialize answer says it takes an HTTP MCP server; otherwise the agent is
	// given none, as before. Its token is a credential: it reaches the agent in
	// the request's Authorization header and nowhere else.
	MCP *terminalproto.SessionMCP
	// Questions lets the session accept typed agent questions (elicitation/create).
	// It is off in every launch today: the form capability is not advertised to
	// the adapter, and a question that arrives anyway is cancelled.
	Questions bool
	// Resume is the agent's own session id to load instead of creating a new
	// session. The load replay is delivered through OnEvent.
	Resume string
	// BaseEnv is the parent environment the allowlist is selected from. The
	// connector passes its own environment; tests pass a controlled slice.
	BaseEnv []string
	// Random supplies the server password; nil uses crypto/rand.
	Random io.Reader
	// PermissionTimeout closes an unanswered card and cancels the turn.
	PermissionTimeout time.Duration
	// StillWorkingAfter emits one notice when the model has been silent.
	StillWorkingAfter time.Duration
	// TurnTimeout cancels a prompt that has gone silent: no agent event for this
	// long, with no outstanding approval or tool. Active tools may be quiet;
	// MaxTurn still bounds the whole turn.
	TurnTimeout time.Duration
	// MaxTurn is the hard wall-clock cap on one prompt, however active.
	MaxTurn time.Duration
	// ForceStopGrace is how long an agent has to end a turn after it is asked to
	// cancel. After that the chat is ended explicitly instead of staying busy.
	ForceStopGrace time.Duration
	// BackgroundHold is how long a tool call left running at the end of a turn
	// keeps the chat from reading as finished. Zero uses the protocol's limit.
	BackgroundHold time.Duration
	// OnReady, when set, is called once from Start after the session is open
	// and any session/load replay has been delivered through OnEvent, and
	// before the events Start emits itself: the interrupted-tool closes of a
	// load and the first idle status. A caller that drops the replay opens its
	// gate here so those events still reach it.
	OnReady func()
	// OnEvent receives bounded structured events in order. It must not block
	// indefinitely; the connector's sender has its own deadline.
	OnEvent func(Event)
}

func (o Options) permissionTimeout() time.Duration {
	if o.PermissionTimeout > 0 {
		return o.PermissionTimeout
	}
	return terminalproto.RequestAnswerLimit
}
func (o Options) backgroundHold() time.Duration {
	if o.BackgroundHold > 0 {
		return o.BackgroundHold
	}
	return terminalproto.BackgroundHoldLimit
}
func (o Options) stillWorkingAfter() time.Duration {
	if o.StillWorkingAfter > 0 {
		return o.StillWorkingAfter
	}
	return 20 * time.Second
}
func (o Options) forceStopGrace() time.Duration {
	if o.ForceStopGrace > 0 {
		return o.ForceStopGrace
	}
	return 15 * time.Second
}
func (o Options) turnTimeout() time.Duration {
	if o.TurnTimeout > 0 {
		return o.TurnTimeout
	}
	return 10 * time.Minute
}
func (o Options) maxTurn() time.Duration {
	if o.MaxTurn > 0 {
		return o.MaxTurn
	}
	if d := 2 * time.Hour; d > o.turnTimeout() {
		return d
	}
	return o.turnTimeout()
}

// Event is the package's event shape, kept independent of the wire protocol so
// the client can be tested without a connector. The connector maps it to a
// terminalproto.ACPEvent.
type Event struct {
	Preview      *Preview
	Kind         string
	MessageID    string
	ToolCallID   string
	PermissionID string
	// QuestionID and Question carry a typed question (kind "question"). The
	// connector does not forward these kinds yet.
	QuestionID string
	Question   *Question
	Title      string
	ToolKind   string
	Status     string
	State      string
	Text       string
	Command    string
	Path       string
	Diff       string
	Additions  int
	Deletions  int
	DurationMs int64
	Locations  []string
	Allow      *bool
	Bad        bool
	Truncated  bool
	Reason     string
	Detail     string
	// Asked is when an approval or question began its wait for an answer.
	Asked time.Time
	// Code names a known reason a status carries ("login" today), so the browser
	// can say what to do instead of showing a generic failure.
	Code string
	// Usage is the agent's own report of tokens and context (kind "usage").
	Usage *Usage
	// Background is how many tool calls an ended turn left running (an idle status only).
	Background int
}

func boolPtr(v bool) *bool { return &v }
