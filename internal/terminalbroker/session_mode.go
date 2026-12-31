package terminalbroker

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

var (
	// ErrSessionModeBusy means a turn is running or an approval or question
	// is waiting, here or on the machine; nothing was switched.
	ErrSessionModeBusy = errors.New("Wait for the agent to finish or answer what it is asking, then switch.")
	// ErrSessionModeUnsupported means the machine did not negotiate
	// session-mode-v1, so it was not asked.
	ErrSessionModeUnsupported = errors.New("Update reet on this machine to switch between Gaffer and the agent’s TUI.")
	// ErrSessionModeNoSession means the row has no agent session id to
	// load, because the session began in the agent's TUI.
	ErrSessionModeNoSession = errors.New("This session started in the agent’s TUI, so Gaffer cannot pick up its conversation.")
	// ErrSessionModeTrust is the structured create's trust refusal: the folder
	// has OpenCode plugins or AGY hooks and the switch did not carry the person's trust.
	ErrSessionModeTrust = errors.New("This folder has agent plugins. Start only in a folder you trust.")
	// ErrSessionModeFailed means the machine could not start the other mode.
	// It restored the previous one, or ended the session and says so itself.
	ErrSessionModeFailed = errors.New("The session could not be switched. Try again, or end it and start a new session.")
	// ErrSessionModeEnded means the switch failed and the session is no
	// longer running: the machine could neither start the other mode nor
	// restore the previous one, so trying again cannot help.
	ErrSessionModeEnded = errors.New("The session could not be switched and has ended. Start a new session or continue it with history.")
	// ErrSessionModeNoConversation means a chat has no recorded agent
	// session id, which the agent's TUI needs to open the conversation.
	ErrSessionModeNoConversation = errors.New("This session has no saved conversation yet, so it cannot move to the agent’s TUI.")
	// ErrFolderUnknown means the session's worktree is not on record, so its
	// agent was not started again, by a switch or a reconnect.
	ErrFolderUnknown = errors.New("The machine has not said which folder this session works in. Update reet on it, or reconnect it, and try again.")
)

// sessionModeTrustError is ErrSessionModeTrust carrying the machine's
// ACPTrustError, so a caller can show the plugin files it names.
type sessionModeTrustError struct{ trust *ACPTrustError }

func (e sessionModeTrustError) Error() string   { return ErrSessionModeTrust.Error() }
func (e sessionModeTrustError) Unwrap() []error { return []error{ErrSessionModeTrust, e.trust} }

// The terminal size a switch to the agent's TUI starts with, the same a
// create uses by default (the web's createTerminal and project runs); the
// first attachment resizes it.
const (
	switchCols = 100
	switchRows = 30
)

// sessionModeCallTimeout bounds a switch's acknowledgement. The machine stops
// one process, starts the other and may restore the first before it answers,
// all within terminalproto.SessionModeTimeout; the controller waits that long
// and a margin, so its own deadline never loses an answer.
var sessionModeCallTimeout = terminalproto.SessionModeTimeout + 15*time.Second

// afterSessionModeRead runs after a switch first reads the row and before it
// claims the switch slot; tests use it to change the row in between.
var afterSessionModeRead = func() {}

// claimSwitch marks a session as switching, so a second switch of it is
// refused before it touches the first one's ring. It reports false when one
// is already running; release with releaseSwitch.
func (b *Broker) claimSwitch(uid int64, session string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	k := chatKey{uid, session}
	if _, held := b.switching[k]; held {
		return false
	}
	if b.switching == nil {
		b.switching = map[chatKey]struct{}{}
	}
	b.switching[k] = struct{}{}
	return true
}

// switchInFlight reports whether a switch of the session holds its slot.
func (b *Broker) switchInFlight(uid int64, session string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, held := b.switching[chatKey{uid, session}]
	return held
}

func (b *Broker) releaseSwitch(uid int64, session string) {
	b.mu.Lock()
	delete(b.switching, chatKey{uid, session})
	b.mu.Unlock()
}

// chatBusy reports whether the controller's ring for a chat shows a running
// turn, a pending approval or a waiting question. Work an ended turn left
// running does not count and does not refuse the switch: the web client's
// switch dialog says it will stop, and the controller requires no confirmation.
func (b *Broker) chatBusy(uid int64, session string) bool {
	b.mu.Lock()
	l := b.chats[chatKey{uid, session}]
	b.mu.Unlock()
	if l == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.running || len(l.pending) > 0 || len(l.questions) > 0
}

// SwitchSessionMode moves a running session of a chat agent between Gaffer
// (chat) and the agent's TUI (terminal) under the same row. The machine is
// asked only when it negotiated session-mode-v1 for that agent, the row has the
// agent's session id to carry across, and the chat is idle. The row and its rings
// change only after the machine acknowledges the switch.
func (b *Broker) SwitchSessionMode(ctx context.Context, uid int64, session, to string, trust bool) error {
	if to != terminalproto.SessionModeTerminal && to != terminalproto.SessionModeChat {
		return terminalproto.ErrInvalid
	}
	s, err := b.st.TerminalSessionFor(uid, session)
	if err != nil {
		return err
	}
	if done, err := switchable(s, to); done || err != nil {
		return err
	}
	// A chat turned off cannot be opened, but a running one can always leave for its TUI, so
	// that direction reads the machine's own record, not the one with the chat masked.
	if to == terminalproto.SessionModeChat && b.st.ChatOffFor(uid, s.Tool) {
		return ErrChatOff
	}
	p, err := b.peer(uid, s.AgentID, true)
	if err != nil {
		return err
	}
	read := b.st.RemoteCapabilitiesFor
	if to == terminalproto.SessionModeTerminal {
		read = b.st.RemoteCapabilitiesRawFor
	}
	caps, err := read(uid, s.AgentID)
	if err != nil || caps.Generation != p.Generation {
		return ErrOffline
	}
	chat, ok := caps.Capabilities.ChatAgent(s.Tool)
	supported := caps.Capabilities.SessionModeFor(s.Tool) && ok && chat.History
	if !supported {
		return ErrSessionModeUnsupported
	}
	if err := b.switchReady(uid, s, to, caps.Capabilities); err != nil {
		return err
	}
	afterSessionModeRead()
	if !b.claimSwitch(uid, session) {
		return ErrSessionModeBusy
	}
	defer b.releaseSwitch(uid, session)
	// Before the row is read again, as this may wait for the machine.
	if err := b.clearSessionVars(ctx, uid, s); err != nil {
		return err
	}
	// Decide from the row as it is now that this switch holds the slot: an
	// earlier switch (another tab) may have finished since the first read.
	if s, err = b.st.TerminalSessionFor(uid, session); err != nil {
		return err
	}
	if done, err := switchable(s, to); done || err != nil {
		return err
	}
	if err := b.switchReady(uid, s, to, caps.Capabilities); err != nil {
		return err
	}
	if b.unplaced(uid, s) {
		return ErrFolderUnknown
	}
	b.mu.Lock()
	gate := b.reattachGate
	b.mu.Unlock()
	if gate != nil {
		if err := gate(uid, s); err != nil {
			return err
		}
	}
	if s.Structured && b.chatBusy(uid, session) {
		return ErrSessionModeBusy
	}
	in := terminalproto.SessionMode{To: to, Tool: s.Tool, Dir: s.Dir, Yolo: s.Yolo, ACPSessionID: s.ACPSessionID,
		Trust: trust && to == terminalproto.SessionModeChat}
	var given []store.ProjectVariable
	if in.Vars, in.VarNames, given, err = b.sessionVars(uid, p, s); err != nil {
		return err
	}
	if to == terminalproto.SessionModeTerminal {
		in.Cols, in.Rows = switchCols, switchRows
	}
	// The TUI has no model called "default": the chat adapter's placeholder is left out.
	if terminalproto.ValidModel(s.Model) && !(to == terminalproto.SessionModeTerminal && s.Model == terminalproto.AdapterDefaultModel) {
		in.Model = s.Model
	}
	// Only a machine that negotiated the feature is sent the field, and only a level the target takes.
	if caps.Capabilities.SessionModeEffort && terminalproto.ValidEffort(s.Effort) {
		if to == terminalproto.SessionModeTerminal && terminalproto.ToolTakesEffortLevel(s.Tool, s.Effort) ||
			to == terminalproto.SessionModeChat && caps.Capabilities.ACPLiveControls {
			in.Effort = s.Effort
		}
	}
	// A switch to the terminal sends none: the TUI keeps its own source, and the row keeps ours for the way back.
	if to == terminalproto.SessionModeChat && caps.Capabilities.ACPProviderKeep && terminalproto.ToolTakesProvider(s.Tool) && terminalproto.ValidProvider(s.Provider) {
		in.Provider = s.Provider
	}
	if terminalproto.ValidTitle(s.Title) {
		in.Title = s.Title
	}
	if s.Yolo && s.YoloRecheck {
		// switchReady has just asked, so the chat need not be asked again at its next message.
		_ = b.st.ClearYoloRecheckFor(uid, session, true)
	}
	if to == terminalproto.SessionModeChat {
		// The session/load replay streams before the acknowledgement; the
		// ring must be new and exist before the request is sent.
		b.closeChat(uid, session)
		b.chatLog(uid, session)
	}
	// Once sent, the switch runs on the machine whether or not the browser
	// stays: a cancelled request (a locked phone, a reload) must not leave the
	// row in the old mode, so the wait and the writes after the answer are
	// bounded by sessionModeCallTimeout alone.
	ctx = context.WithoutCancel(ctx)
	// A fresh request id every call: the machine refuses a reused one as a
	// conflict even when the earlier switch succeeded.
	reply, err := p.callWithin(ctx, terminalproto.Message{RequestID: ID(), SessionID: session, Body: &in}, sessionModeCallTimeout)
	if err == nil {
		// Set while the slot is held: a report the observation loop or Receive reads after the slot is
		// released, but which came before this answer, says what the session was and undoes nothing.
		p.fence(session)
		if changed, ok := reply.Body.(*terminalproto.SessionChanged); ok && !changed.State.ReservesQuota() {
			// The machine says the session is gone: record it as the
			// observation loop would.
			code := changed.ExitCode
			if code == nil {
				code = changed.ExitStatus
			}
			_ = b.st.ObserveTerminalStateFor(uid, s.AgentID, session, p.Generation, changed.State, code)
		}
		if err = sessionModeAck(reply); err != nil {
			var vars *ProjectVarsError
			if r, ok := reply.Body.(*terminalproto.Result); ok {
				vars = b.varsRefusal(uid, s.AgentID, in.Vars, r.Code, r.Detail)
			}
			ended := p.switchedSessionEnded(session)
			switch {
			case vars != nil && ended:
				// One went as the switch ran, so neither side could be started again.
				err = &ProjectVarsError{Sentence: vars.Sentence + " The session has ended. Start a new session or continue it with history.", Err: ErrSessionModeEnded}
			case vars != nil:
				err = vars
			case ended:
				// Neither mode could be left running and the machine ended the
				// session: trying again cannot help.
				err = ErrSessionModeEnded
			}
		}
	}
	if err != nil {
		if to == terminalproto.SessionModeChat {
			// The row is still a terminal; a lost reply is settled by the
			// next reconcile, which restores the ring if the chat started.
			b.closeChat(uid, session)
		}
		return err
	}
	// One that fails leaves what it had on record too, and the session listed for that.
	_ = b.st.SessionStartedWithFor(uid, session, given)
	if err := b.st.SetTerminalStructuredFor(uid, session, to == terminalproto.SessionModeChat); err != nil {
		// The row ended or changed meanwhile; it keeps its mode.
		if to == terminalproto.SessionModeChat {
			b.closeChat(uid, session)
		}
		if p.switchedSessionEnded(session) {
			return ErrSessionModeEnded
		}
		return ErrSessionModeFailed
	}
	if !s.Yolo && s.YoloRecheck {
		// The agent was just started asking. Not cleared before that: had the switch failed, the old one would go on.
		_ = b.st.ClearYoloRecheckFor(uid, session, false)
	}
	if to == terminalproto.SessionModeChat {
		b.resetSwitchedAgentMode(uid, s)
		b.restoreSwitchedChat(uid, s)
		b.startChatQueue(uid, session)
	} else {
		b.closeChat(uid, session)
	}
	_ = b.st.AddEventFor(uid, "machine", "session-mode", "", map[string]string{
		"machine": s.AgentID, "tool": s.Tool, "session": session, "mode": to, "yolo": strconv.FormatBool(s.Yolo),
	})
	if to == terminalproto.SessionModeTerminal && s.Yolo {
		// The agent's TUI starts with its YOLO arguments: a YOLO launch like a create's.
		_ = b.st.AddEventFor(uid, "machine", "yolo-launch", "", map[string]string{
			"machine": s.AgentID, "tool": s.Tool, "session": session, "worktree": s.WorktreePath,
		})
	}
	return nil
}

// switchable reports whether a row can switch at all: it must be a running
// session of a chat tool. done is true when it is already in mode to, which
// asks the machine nothing and records nothing.
func switchable(s store.TerminalSession, to string) (done bool, err error) {
	if s.State != terminalproto.Running {
		return false, ErrACPClosed
	}
	if !terminalproto.ReviewedChatTool(s.Tool) {
		return false, ErrACPUnsupported
	}
	return s.Structured == (to == terminalproto.SessionModeChat), nil
}

// switchReady refuses a switch the row cannot make: either mode needs the
// agent session id, and a YOLO session moving to the agent's TUI is a
// YOLO launch the account must still allow, and a YOLO session needs its
// project to allow YOLO and the machine's YOLO switch on. Moving to the chat
// starts the agent on YOLO too, so Settings is asked there as well.
func (b *Broker) switchReady(uid int64, s store.TerminalSession, to string, caps terminalproto.Capabilities) error {
	if !terminalproto.ValidACPSessionIDFor(s.Tool, s.ACPSessionID) {
		if to == terminalproto.SessionModeChat {
			return ErrSessionModeNoSession
		}
		// A chat whose id was never recorded cannot be opened in the TUI.
		return ErrSessionModeNoConversation
	}
	// Every agent but OpenCode stores its conversation at the first finished turn,
	// so a chat with none has nothing for the TUI to resume.
	// shortcut: a restart during a turn that then fails forgets earlier finished turns, so that chat is refused until its next turn finishes; and a first-turn failure is let through after a restart. Keep a stored marker if either bites.
	if to == terminalproto.SessionModeTerminal && s.Tool != "opencode" &&
		(s.CompletedAt == 0 || s.ChatStatus == "failed" && !b.chatFinishedATurn(uid, s.ID)) {
		return ErrSessionModeNoConversation
	}
	if to == terminalproto.SessionModeTerminal && s.Yolo {
		if err := b.yoloAllowed("nothing was changed"); err != nil {
			return err
		}
	}
	// Either way starts the agent again, on YOLO.
	if s.Yolo {
		then := ". Choose Ask me for this chat, then switch."
		if to == terminalproto.SessionModeChat {
			then = ". End this session, then continue it on Ask me."
		}
		if err := b.sessionYoloRefusal(uid, s, then); err != nil {
			return err
		}
		if to == terminalproto.SessionModeChat {
			off, err := b.yoloSettingOff("nothing was changed")
			if err != nil {
				return err
			}
			if off {
				return &ProjectNoYoloError{Sentence: "YOLO is turned off in Settings" + then}
			}
		}
	}
	// The machine's own YOLO switch decides in either direction.
	if s.Yolo && !caps.Yolo {
		return ErrYoloRefused
	}
	return nil
}

// unplaced reports whether s was given a worktree its machine has not named.
// s.Dir is then the project's own folder, where its agent is never started
// again: it would work in the person's checkout.
func (b *Broker) unplaced(uid int64, s store.TerminalSession) bool {
	in, ok := b.st.TerminalCreateFor(uid, s.AgentID, s.ID)
	return s.WorktreePath == "" && ok && in.Worktree != ""
}

// sessionModeSettle bounds how long a failed switch waits for the machine's
// earlier messages (an ended notice sent before the answer) to be recorded.
const sessionModeSettle = 5 * time.Second

// switchedSessionEnded reports whether a session is no longer running once
// everything the machine sent before its answer has been recorded.
func (p *Peer) switchedSessionEnded(session string) bool {
	p.settleObservations(sessionModeSettle)
	s, err := p.b.st.TerminalSessionFor(p.key.uid, session)
	return err == nil && s.State != terminalproto.Running
}

// sessionModeAck maps the machine's answer to a switch: the running session
// is success, a conflict means it was busy (or already switching), and any
// other refusal a sentence.
func sessionModeAck(reply terminalproto.Message) error {
	switch body := reply.Body.(type) {
	case *terminalproto.SessionChanged:
		if body.State == terminalproto.Running {
			return nil
		}
		return ErrSessionModeFailed
	case *terminalproto.Result:
		switch body.Code {
		case terminalproto.Conflict:
			return ErrSessionModeBusy
		case terminalproto.ACPTrustRequired:
			return sessionModeTrustError{trust: &ACPTrustError{Detail: body.Detail}}
		}
		if refusal := acpRefusal(body.Code, body.Detail); refusal != nil {
			return refusal
		}
	}
	return ErrSessionModeFailed
}

// adoptSessionMode makes a running row's mode follow the machine's reconcile
// snapshot: a reported agent session id is a chat, and on a connection
// that negotiated session-mode-v1 a structured row with a known id reported
// without one is the agent's TUI. Closed rows are never touched, and the
// stored acp_session_id is never cleared. A snapshot read when arrived was at,
// before this controller's own switch of the session was answered or while one
// is in flight, changes nothing (fence). It returns the row as adopted.
func (p *Peer) adoptSessionMode(s store.TerminalSession, observed terminalproto.SessionSnapshot, sessionMode bool, at int64) store.TerminalSession {
	if observed.State != terminalproto.Running || p.b.switchInFlight(p.key.uid, s.ID) || p.fenced(s.ID, at) {
		return s
	}
	var structured bool
	switch {
	case observed.ACPSessionID != "" && !s.Structured:
		structured = true
	case observed.ACPSessionID == "" && s.Structured && s.ACPSessionID != "" && sessionMode:
		structured = false
	default:
		return s
	}
	if err := p.b.st.SetTerminalStructuredFor(p.key.uid, s.ID, structured); err != nil {
		return s
	}
	s.Structured = structured
	if structured {
		p.b.resetSwitchedAgentMode(p.key.uid, s)
	} else {
		p.b.closeChat(p.key.uid, s.ID)
	}
	return s
}

// adoptLateChat settles a row whose switch to chat was answered after the
// call gave up: a running answer with an agent session id, for a running
// terminal row on a connection that negotiated session-mode-v1, means the
// machine runs the chat. Closed rows and the stored id are never touched, and
// nothing is adopted while a switch of the session is in flight.
func (p *Peer) adoptLateChat(session string, changed *terminalproto.SessionChanged) {
	p.adoptLateChatAt(session, changed, 0)
}

// adoptLateChatAt is adoptLateChat for a report read when arrived was at; one
// read before this controller's own switch of the session was answered is
// older than the switch and changes nothing (fence).
func (p *Peer) adoptLateChatAt(session string, changed *terminalproto.SessionChanged, at int64) {
	if changed.State != terminalproto.Running || changed.ACPSessionID == "" || p.fenced(session, at) {
		return
	}
	if p.b.switchInFlight(p.key.uid, session) {
		// The switch in flight settles the row from its own answer; an
		// answer read now is older than it and must not flip the row first.
		return
	}
	s, err := p.b.st.TerminalSessionFor(p.key.uid, session)
	if err != nil {
		return
	}
	matches := s.AgentID == p.key.agent && s.State == terminalproto.Running
	valid := matches && !s.Structured && s.ACPSessionID == changed.ACPSessionID
	if !valid {
		return
	}
	caps, err := p.b.st.RemoteCapabilitiesFor(p.key.uid, p.key.agent)
	validCaps := err == nil && caps.Generation == p.Generation && caps.Capabilities.SessionMode
	if !validCaps {
		return
	}
	if p.b.st.SetTerminalStructuredFor(p.key.uid, session, true) != nil {
		return
	}
	s.Structured = true
	// The ring first: a reader that sees the row as a chat must find its ring, and the store write is slow.
	p.b.restoreSwitchedChat(p.key.uid, s)
	p.b.resetSwitchedAgentMode(p.key.uid, s)
}

// adoptLateTerminal settles a chat row the machine reports running with no
// agent session id, on a connection that negotiated session-mode-v1 and
// acp-history-v1: a chat there always reports its id, so the machine runs the
// agent's TUI (a switch to it answered late, or a restart that kept the TUI a
// cut-short switch had started). The reconcile applies the same rule
// (adoptSessionMode). Closed rows and the stored id are never touched, and
// nothing is changed while a switch of the session is in flight.
func (p *Peer) adoptLateTerminal(session string, changed *terminalproto.SessionChanged) {
	p.adoptLateTerminalAt(session, changed, 0)
}

// adoptLateTerminalAt is adoptLateTerminal for a report read when arrived was
// at, under the same fence as adoptLateChatAt.
func (p *Peer) adoptLateTerminalAt(session string, changed *terminalproto.SessionChanged, at int64) {
	// A shell's every report comes here: one with no chat ring is no chat row's, and costs no read.
	if changed.State != terminalproto.Running || changed.ACPSessionID != "" || !p.b.chatExists(p.key.uid, session) || p.b.switchInFlight(p.key.uid, session) || p.fenced(session, at) {
		return
	}
	s, err := p.b.st.TerminalSessionFor(p.key.uid, session)
	if err != nil || s.AgentID != p.key.agent || s.State != terminalproto.Running || !s.Structured || s.ACPSessionID == "" {
		return
	}
	caps, err := p.b.st.RemoteCapabilitiesFor(p.key.uid, p.key.agent)
	if err != nil || caps.Generation != p.Generation || !caps.Capabilities.SessionMode || !caps.Capabilities.ACPHistory {
		return
	}
	if p.b.st.SetTerminalStructuredFor(p.key.uid, session, false) != nil {
		return
	}
	p.b.closeChat(p.key.uid, session)
}

// fence marks the session as switched by this controller now: every report
// read so far is older than the switch.
func (p *Peer) fence(session string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.fences == nil {
		p.fences = map[string]int64{}
	}
	p.fences[session] = p.arrived.Load()
}

// fenced reports whether a report read when arrived was at is older than this
// controller's last switch of the session.
func (p *Peer) fenced(session string, at int64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	fence, ok := p.fences[session]
	return ok && at <= fence
}

func (p *Peer) dropFence(session string) {
	p.mu.Lock()
	delete(p.fences, session)
	p.mu.Unlock()
}

// resetSwitchedAgentMode stores the mode a chat opened by a switch really
// starts in: the adapter ignores the mode the row was last left in.
func (b *Broker) resetSwitchedAgentMode(uid int64, s store.TerminalSession) {
	_ = b.st.RecordTerminalAgentModeFor(uid, s.ID, b.startAgentMode(uid, s.AgentID, s.Tool))
}
