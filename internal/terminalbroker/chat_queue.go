package terminalbroker

import (
	"context"
	"errors"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// Installed once before the broker is published. The callback reads the current
// controller switch, so an MCP/tool path cannot bypass the browser route guard.
func (b *Broker) SetWorkerMessagingPolicy(enabled func() bool) { b.workerMessagingEnabled = enabled }
func (b *Broker) workerDelivery(uid int64, session, id string) error {
	if b.workerMessagingEnabled == nil || !b.workerMessagingEnabled() {
		return ErrOffline
	}
	return b.st.CheckWorkerDelivery(uid, session, id)
}

// Reconciliation is read-only with respect to the worker: no queue is started
// and uncertain deliveries are never automatically resubmitted.
func (b *Broker) ReconcileWorkerQueue(uid int64, session string) error {
	return b.st.RecoverTerminalQueueFor(uid, session, b.queueOwner)
}
func (b *Broker) queueSupported(uid int64, session string) error {
	s, err := b.st.TerminalSessionFor(uid, session)
	if err != nil {
		return err
	}
	archived, err := b.st.TerminalArchivedFor(uid, session)
	if err != nil {
		return err
	}
	if archived {
		return store.ErrRemoteNotFound
	}
	if !s.Structured {
		return ErrACPUnsupported
	}
	caps, err := b.st.RemoteCapabilitiesFor(uid, s.AgentID)
	if err != nil {
		return err
	}
	if !caps.Capabilities.ACPLiveControls {
		return ErrLiveControlsUnsupported
	}
	return nil
}

func (b *Broker) ChatQueue(uid int64, session string) ([]store.TerminalQueuedMessage, error) {
	if err := b.queueSupported(uid, session); err != nil {
		return nil, err
	}
	if err := b.st.RecoverTerminalQueueFor(uid, session, b.queueOwner); err != nil {
		return nil, err
	}
	if err := b.failQueueIfClosed(uid, session); err != nil {
		return nil, err
	}
	b.startChatQueue(uid, session)
	return b.st.TerminalQueueFor(uid, session)
}

// failQueueIfClosed resolves messages that can never be delivered because
// their chat has ended, exited or is ending. A queue left behind by a session
// that stopped would otherwise keep saying it waits for a turn that is over.
func (b *Broker) failQueueIfClosed(uid int64, session string) error {
	s, err := b.st.TerminalSessionFor(uid, session)
	if err != nil {
		return err
	}
	keepStops := false
	switch s.State {
	case terminalproto.Exited, terminalproto.Lost:
		// Stopping a turn can end the agent's process, and the chat is then
		// reconnected in place. "Stop and send" already said to send next.
		if keepStops, err = b.canReattach(uid, s); err != nil {
			return err
		}
	case terminalproto.Ended, terminalproto.EndRequested:
	default:
		return nil
	}
	return b.st.FailQueuedTerminalFor(uid, session, "The session ended before this message was sent. Reconnect it, then retry.", keepStops)
}

// canReattach reports whether a closed chat could still be reconnected in place.
func (b *Broker) canReattach(uid int64, s store.TerminalSession) (bool, error) {
	if !terminalproto.ValidACPSessionIDFor(s.Tool, s.ACPSessionID) {
		return false, nil
	}
	ended, err := b.st.TerminalEndRequestedFor(uid, s.AgentID, s.ID)
	if err != nil || ended {
		return false, err
	}
	caps, err := b.st.RemoteCapabilitiesFor(uid, s.AgentID)
	return err == nil && caps.Capabilities.ChatReattachFor(s.Tool), err
}

func (b *Broker) EnqueueChat(uid int64, session, id, text string, images []string) error {
	return b.enqueueChat(uid, session, id, text, images, false)
}

// EnqueueTypedChat is EnqueueChat for a message a person sends to the open chat
// now, so they have seen how its last turn ended.
func (b *Broker) EnqueueTypedChat(uid int64, session, id, text string, images []string) error {
	return b.enqueueChat(uid, session, id, text, images, true)
}

func (b *Broker) enqueueChat(uid int64, session, id, text string, images []string, typed bool) error {
	if err := b.queueSupported(uid, session); err != nil {
		return err
	}
	s, err := b.st.TerminalSessionFor(uid, session)
	if err != nil {
		return err
	}
	if s.State != terminalproto.Running {
		return ErrACPClosed
	}
	if err := b.st.EnqueueTerminalFor(uid, session, id, text, images); err != nil {
		return err
	}
	// A message sent while the agent is idle is delivered before the request
	// returns, rather than waiting for the queue worker's next pass. The queue
	// still holds it if an earlier message or a busy turn must go first.
	b.deliverQueuedNow(uid, session, id, typed)
	b.startChatQueue(uid, session)
	return nil
}

func (b *Broker) deliverQueuedNow(uid int64, session, id string, typed bool) {
	list, err := b.st.TerminalQueueFor(uid, session)
	if err != nil {
		return
	}
	next, ok := nextQueued(list)
	if !ok || next.ID != id {
		return
	}
	// The pause after a failed turn protects what was queued before it failed.
	// A first message typed after it is the person's decision to go on.
	if typed && next.State == "queued" && next.Intent == "wait" && b.lastTurn(uid, session) == "failed" {
		if b.st.ChangeTerminalQueueFor(uid, session, id, next.Revision, "retry", "", false) != nil {
			return
		}
	}
	b.stepChatQueue(uid, session)
}

// lastTurn is how the chat log last saw the turn: "failed", or "quiet" from the
// moment a stop is asked until the next turn.
func (b *Broker) lastTurn(uid int64, session string) string {
	log := b.chatLog(uid, session)
	log.mu.Lock()
	defer log.mu.Unlock()
	return log.lastState
}

// nextQueued is the message the queue has to deal with next. A message that
// failed is known not to have been delivered and waits for the person to
// retry or remove it; it is passed over, so it does not hold back what was
// queued after it. A message whose delivery is uncertain is not passed: it
// may have been taken, and what follows it could then arrive out of order.
func nextQueued(list []store.TerminalQueuedMessage) (store.TerminalQueuedMessage, bool) {
	for _, item := range list {
		if item.State != "failed" {
			return item, true
		}
	}
	return store.TerminalQueuedMessage{}, false
}

func (b *Broker) ChangeChatQueue(uid int64, session, id string, revision int64, action, text string, acknowledge bool) error {
	if err := b.queueSupported(uid, session); err != nil {
		return err
	}
	if err := b.st.ChangeTerminalQueueFor(uid, session, id, revision, action, text, acknowledge); err != nil {
		return err
	}
	b.deliverQueuedNow(uid, session, id, false)
	b.startChatQueue(uid, session)
	return nil
}

// The machine says a turn is over just before it stops counting as working, so
// a woken worker waits this long. If that was too soon, the next pass has it.
const queueSettle = 100 * time.Millisecond

// One worker per session outlives every browser. Claim revisions are stored
// before handing any bytes to the machine; a lost answer never causes a retry.
func (b *Broker) startChatQueue(uid int64, session string) {
	s, err := b.st.TerminalSessionFor(uid, session)
	if err != nil || s.State != terminalproto.Running {
		if err == nil {
			_ = b.failQueueIfClosed(uid, session)
		}
		return
	}
	b.mu.Lock()
	k := chatKey{uid, session}
	if b.closed || b.queueWorkers[k] != nil {
		b.mu.Unlock()
		return
	}
	wake := make(chan struct{}, 1)
	b.queueWorkers[k] = wake
	b.wg.Add(1)
	b.mu.Unlock()
	go func() {
		defer b.wg.Done()
		defer func() { b.mu.Lock(); delete(b.queueWorkers, k); b.mu.Unlock() }()
		if b.st.RecoverTerminalQueueFor(uid, session, b.queueOwner) != nil {
			return
		}
		ticker := time.NewTicker(b.queueEvery)
		defer ticker.Stop()
		for {
			select {
			case <-b.queueStop:
				return
			default:
			}
			b.stepChatQueue(uid, session)
			s, err := b.st.TerminalSessionFor(uid, session)
			if err != nil || s.State != terminalproto.Running {
				if err == nil {
					_ = b.failQueueIfClosed(uid, session)
				}
				return
			}
			select {
			case <-b.queueStop:
				return
			case <-wake:
				select {
				case <-b.queueStop:
					return
				case <-time.After(queueSettle):
				}
			case <-ticker.C:
			}
		}
	}()
}

func (b *Broker) stepChatQueue(uid int64, session string) {
	// A fenced controller delivers no queued message to a worker. Messages stay
	// queued, and go once the fence is lifted.
	if b.st.Fenced() {
		return
	}
	list, err := b.st.TerminalQueueFor(uid, session)
	if err != nil {
		return
	}
	q, found := nextQueued(list)
	if !found {
		return
	}
	if q.Origin == "companion" && b.workerDelivery(uid, session, q.ID) != nil {
		if q.State == "queued" {
			_, _ = b.st.TransitionTerminalQueueFor(uid, session, q, "removed", q.Intent, "Worker messaging permission no longer allows delivery.", b.queueOwner)
		}
		return
	}
	if q.State != "queued" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	state, err := b.ChatControl(ctx, uid, session, terminalproto.ACPControl{Action: "get"})
	if err != nil {
		if errors.Is(err, ErrACPClosed) && q.Intent != "stop" && q.Intent != "stopping" {
			// Conflict can also mean temporary machine-wide control overload.
			// Only confirmed closure makes delivery permanently impossible. A
			// stop may have closed it; failQueueIfClosed decides once it is recorded.
			_, _ = b.st.TransitionTerminalQueueFor(uid, session, q, "failed", q.Intent, "The session ended before this message was sent. Reconnect it, then retry.", b.queueOwner)
		}
		return
	}
	c := state.Controls
	if c.Configuring {
		return
	}
	if q.Origin == "companion" && b.workerDelivery(uid, session, q.ID) != nil {
		return
	}
	if q.Intent == "stop" && c.Working {
		// Persist the cancellation intent first. On a controller restart we
		// wait for the actual turn to end rather than issuing another stop.
		ok, err := b.st.TransitionTerminalQueueFor(uid, session, q, "queued", "stopping", "Waiting for the current turn to stop.", b.queueOwner)
		if err != nil || !ok {
			return
		}
		q.Revision++
		q.Intent = "stopping"
		if q.Origin == "companion" && b.workerDelivery(uid, session, q.ID) != nil {
			_, _ = b.st.TransitionTerminalQueueFor(uid, session, q, "failed", "wait", "Permission changed before interruption.", b.queueOwner)
			return
		}
		if err := b.CancelChat(ctx, uid, session); err != nil {
			// A timeout or overloaded control path is transient, and a chat
			// that has just closed is failQueueIfClosed's to decide. Keep the stop
			// intent so the next pass asks again, and keep the message queued:
			// it goes by itself once the turn ends (or is found already over)
			// rather than becoming a failure the person has to retry.
			_, _ = b.st.TransitionTerminalQueueFor(uid, session, q, "queued", "stop", "Waiting for the current turn to stop.", b.queueOwner)
			return
		}
		return
	}
	retry := !c.Working && b.lastTurn(uid, session) == "failed"
	// A companion's instruction is the retry: nobody can press Retry on it
	// here, so pausing it would leave the agent unreachable after one failure.
	if retry && q.Intent == "wait" && q.Origin != "companion" {
		_, _ = b.st.TransitionTerminalQueueFor(uid, session, q, "failed", "wait", "The previous turn failed. Check the agent or its settings, then retry this message.", b.queueOwner)
		return
	}
	if c.Waiting || c.Compacting {
		return
	}
	steer := q.Intent == "send" && c.Working
	if c.Working && !steer {
		return
	}
	// The agent refuses a message for a turn that is being stopped. It goes as
	// the next turn instead.
	if steer && b.lastTurn(uid, session) == "quiet" {
		return
	}
	if steer && !c.Steering {
		_, _ = b.st.TransitionTerminalQueueFor(uid, session, q, "failed", "wait", "This agent cannot accept a message during its turn. Retry between turns, or use Stop and send.", b.queueOwner)
		return
	}
	ok, err := b.st.TransitionTerminalQueueFor(uid, session, q, "sending", q.Intent, "Delivering…", b.queueOwner)
	if err != nil || !ok {
		return
	}
	q.Revision++
	q.State = "sending"
	finish := func(state, note string) {
		_, _ = b.st.TransitionTerminalQueueFor(uid, session, q, state, "wait", note, b.queueOwner)
	}
	if q.Origin == "companion" && b.workerDelivery(uid, session, q.ID) != nil {
		finish("failed", "Permission changed before delivery.")
		return
	}
	if steer {
		answer, err := b.ChatControl(ctx, uid, session, terminalproto.ACPControl{Action: "steer", Text: q.Text, Images: q.Images})
		if err != nil {
			if note, ok := neverSent(err); ok {
				finish("failed", note)
				return
			}
			finish("uncertain", "Delivery was not confirmed. Check the conversation before retrying.")
			return
		}
		switch answer.Outcome {
		case "injected":
			b.chatLog(uid, session).publishSteered(queueEcho(q))
			// An injected message is accepted like a prompt, so it can be the
			// first task. As in PromptChat, a naming failure never undoes it.
			_, _ = b.st.RetitleChatFromPrompt(uid, session, q.Text)
			finish("sent", "")
			return
		case "promptRequired": // Explicitly not consumed; safe to submit once as a new turn.
		case "rejected":
			finish("failed", "The agent refused this message during its turn. Retry between turns, or use Stop and send.")
			return
		default:
			finish("uncertain", "The agent did not confirm delivery. Check the conversation before retrying.")
			return
		}
	}
	err = b.promptChat(ctx, uid, session, q.Text, q.Images, true)
	if err == nil {
		finish("sent", "")
		return
	}
	if errors.Is(err, ErrACPBusy) {
		// The agent looked free and answered that it was busy: it began a turn
		// in between. It did not take the message, which therefore still waits
		// for the turn to end, as it would have had the agent been seen
		// working. Making it a failure left it for the person to retry, with
		// everything queued after it, when nothing had gone wrong.
		finish("queued", "The agent was busy. This goes when its turn ends.")
		return
	}
	rejected := errors.Is(err, ErrACPClosed) ||
		errors.Is(err, ErrACPModeUnknown) || errors.Is(err, ErrACPImageUnavailable) ||
		errors.Is(err, ErrACPImagesUnsupported)
	if rejected {
		finish("failed", err.Error())
		return
	}
	if note, ok := neverSent(err); ok {
		finish("failed", note)
		return
	}
	finish("uncertain", "Delivery was not confirmed. Check the conversation before retrying.")
}

// neverSent reports a delivery error that is known to have stopped on the
// controller. Such a message failed; "uncertain" is kept for a message the
// machine may have taken, which is the only case a person has to check.
func neverSent(err error) (string, bool) {
	switch {
	case errors.Is(err, ErrACPLongPromptUnsupported), errors.Is(err, ErrChatOff), errors.As(err, new(*ProjectNoYoloError)):
		return err.Error(), true
	case errors.Is(err, terminalproto.ErrInvalid):
		return "This message is not one the agent can be sent. Nothing was sent; edit it, then retry.", true
	case errors.Is(err, ErrNotSent):
		return "The machine was not connected, so nothing was sent. Retry once it is back.", true
	}
	return "", false
}

func queueEcho(q store.TerminalQueuedMessage) string {
	if q.Text == "" && len(q.Images) > 0 {
		return "Image attached."
	}
	return q.Text
}
