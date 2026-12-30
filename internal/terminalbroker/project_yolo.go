package terminalbroker

import (
	"context"
	"errors"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// ProjectNoYoloError refuses YOLO in a project that does not allow it. It also refuses it once Allow YOLO is off in
// Settings, in a chat that came back on it and on the way from the agent's terminal to the chat. Nothing was started or
// sent.
// Unread says that trying again can help: the setting could not be read, or YOLO could not be turned off in a chat
// that came back on it.
type ProjectNoYoloError struct {
	Sentence string
	Unread   bool
}

func (e *ProjectNoYoloError) Error() string { return e.Sentence }

// noYoloRefusal is the refusal for an answer of the store's rule, or nil. then follows "does not allow YOLO", and
// undone is what did not happen when the rule could not be read.
func noYoloRefusal(p *store.FolderProject, err error, then, undone string) error {
	if err != nil {
		return &ProjectNoYoloError{Sentence: "reet could not read whether this project allows YOLO, so " + undone + ". Try again.", Unread: true}
	}
	if p != nil {
		return &ProjectNoYoloError{Sentence: p.Name + " does not allow YOLO" + then}
	}
	return nil
}

// NoYoloStart is why a start on YOLO is refused, or nil, given what the store's rule answered for where it would run.
func NoYoloStart(p *store.FolderProject, err error) error {
	return noYoloRefusal(p, err, ". Start on Ask me instead.", "nothing was started")
}

// CheckProjectYolo is why an agent may not start on YOLO in dir on a machine, for a project ("" for none) and with
// extra folders, or nil. A folder it is only to read counts too: YOLO does not keep it from writing there.
func (b *Broker) CheckProjectYolo(uid int64, agent, projectID, dir string, with []terminalproto.WithDir) error {
	if err := NoYoloStart(b.st.NoYoloProjectFor(uid, agent, projectID, dir)); err != nil {
		return err
	}
	for _, d := range with {
		p, err := b.st.NoYoloProjectFor(uid, agent, "", d.Dir)
		if err := noYoloRefusal(p, err, ". Start on Ask me, or leave it out of this session.", "nothing was started"); err != nil {
			return err
		}
	}
	return nil
}

// sessionYoloRefusal is why a session may not be put on YOLO, or started again on it, or nil.
func (b *Broker) sessionYoloRefusal(uid int64, s store.TerminalSession, then string) error {
	p, err := b.sessionNoYolo(uid, s)
	return noYoloRefusal(p, err, then, "nothing was changed")
}

// sessionNoYolo is the project that keeps a session off YOLO, or nil. Every session it is asked of is or was a chat, and
// a chat is started without extra folders (Create.validWith), so its own folder and project are the whole of it.
func (b *Broker) sessionNoYolo(uid int64, s store.TerminalSession) (*store.FolderProject, error) {
	projectID := ""
	if s.ProjectID != nil {
		projectID = *s.ProjectID
	}
	return b.st.NoYoloProjectFor(uid, s.AgentID, projectID, s.Dir)
}

// yoloSettingOff reports whether Allow YOLO is off in Settings. Unlike yoloAllowed it says when the setting could not be
// read, because what its callers do or advise next cannot be taken back.
func (b *Broker) yoloSettingOff(undone string) (bool, error) {
	v, err := b.st.GetSetting("terminal_allow_yolo")
	if err != nil {
		return false, &ProjectNoYoloError{Sentence: "reet could not read whether Settings allows YOLO, so " + undone + ". Try again.", Unread: true}
	}
	return v != "1", nil
}

// yoloRecheckWhy is why a chat that its machine brought back may not stay on YOLO, or "": its project, Settings or that
// machine does not allow it.
func (b *Broker) yoloRecheckWhy(uid int64, s store.TerminalSession, undone string) (string, error) {
	if !s.Yolo {
		// Its machine's switch was off as it connected again, whatever it is now: see BeginRemoteConnectionFor.
		return "YOLO was turned off on this machine", nil
	}
	p, err := b.sessionNoYolo(uid, s)
	if err != nil {
		return "", noYoloRefusal(nil, err, "", undone)
	}
	if p != nil {
		return p.Name + " does not allow YOLO", nil
	}
	off, err := b.yoloSettingOff(undone)
	if err != nil {
		return "", err
	}
	if off {
		return "YOLO is turned off in Settings", nil
	}
	// The machine's own switch, turned off since it connected: it may have brought the chat back asking, without saying so.
	caps, err := b.st.RemoteCapabilitiesFor(uid, s.AgentID)
	if err != nil {
		return "", &ProjectNoYoloError{Sentence: "reet could not read whether this machine allows YOLO, so " + undone + ". Try again.", Unread: true}
	}
	if !caps.Capabilities.Yolo {
		return "YOLO is turned off on this machine", nil
	}
	return "", nil
}

// settleYoloRecheck asks again whether Settings, a chat's project and its machine allow YOLO, once reet restarted on
// that machine and brought the chat back on it, and puts the chat on Ask me when one does not. It is asked before anything that can
// start the agent working; undone is what does not happen when it refuses. The caller has the machine's peer already, so
// a restart after this read fails the caller's own request.
func (b *Broker) settleYoloRecheck(ctx context.Context, uid int64, session, undone string) error {
	s, err := b.st.TerminalSessionFor(uid, session)
	if err != nil || !s.YoloRecheck {
		return err
	}
	l := b.chatLog(uid, session)
	l.settleMu.Lock()
	defer l.settleMu.Unlock()
	// Another message may have settled it while this one waited.
	if s, err = b.st.TerminalSessionFor(uid, session); err != nil || !s.YoloRecheck {
		return err
	}
	why, err := b.yoloRecheckWhy(uid, s, undone)
	if err != nil {
		return err
	}
	if why == "" {
		// A mark that stays only means one more check.
		_ = b.st.ClearYoloRecheckFor(uid, session, true)
		return nil
	}
	err = b.SetChatYolo(ctx, uid, session, false)
	switch {
	case errors.Is(err, ErrACPBusy):
		return err
	case errors.Is(err, ErrACPApprovalUnsupported):
		return &ProjectNoYoloError{Sentence: why + ", and this chat cannot be put on Ask me while it runs, so " + undone + ". End the chat, then continue it on Ask me."}
	case err != nil:
		return &ProjectNoYoloError{Sentence: why + ", and reet could not turn it off in this chat, so " + undone + ". Try again.", Unread: true}
	}
	now := "This chat now asks you first."
	if s.Tool == "codex" && s.AgentMode != "read-only" && s.AgentMode != "workspace-write" {
		// Off YOLO, Codex asks the person only in those two.
		now = "This chat is off YOLO. In “Let Codex decide”, Codex still decides what needs your approval."
	}
	l.publish(terminalproto.ACPEvent{Kind: "notice", Text: "reet restarted on this machine, and " + why + ". " + now})
	return nil
}
