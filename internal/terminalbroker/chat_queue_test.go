package terminalbroker

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func TestSteeringEchoDoesNotReopenCompletedTurn(t *testing.T) {
	l := newChatLog()
	l.publish(terminalproto.ACPEvent{Kind: "status", State: "working"})
	l.publish(terminalproto.ACPEvent{Kind: "status", State: "idle"})
	completed := l.completedAt
	l.publishSteered("injected just before completion")
	if l.running || l.lastState != "finished" || l.completedAt != completed {
		t.Fatal("steering echo reopened completed turn")
	}
	if last := l.events[len(l.events)-1]; last.Kind != "user" || last.Text != "injected just before completion" {
		t.Fatal("steering echo missing", last)
	}
}

func TestQueuePausesAfterAgentFailureUntilExplicitRetry(t *testing.T) {
	prompts := 0
	b, _, uid, agent := chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) { c.ACPLiveControls = true }, nil, func(m terminalproto.Message) (terminalproto.Body, bool) {
		switch m.Body.(type) {
		case *terminalproto.ACPControl:
			return terminalproto.ACPControlResult{Controls: terminalproto.ACPControls{Options: []terminalproto.ACPSetting{}}}, true
		case *terminalproto.ACPPrompt:
			prompts++
		}
		return nil, true
	})
	s := chatSession(t, b, uid, agent)
	b.publishChat(uid, s.ID, terminalproto.ACPEvent{Kind: "status", State: "error", Detail: "provider quota"})
	if err := b.st.EnqueueTerminalFor(uid, s.ID, ID(), "next", nil); err != nil {
		t.Fatal(err)
	}
	b.stepChatQueue(uid, s.ID)
	q, _ := b.st.TerminalQueueFor(uid, s.ID)
	if prompts != 0 || len(q) != 1 || q[0].State != "failed" {
		t.Fatal("failed provider drained the queue", prompts, q)
	}
	if err := b.st.ChangeTerminalQueueFor(uid, s.ID, q[0].ID, q[0].Revision, "retry", "", false); err != nil {
		t.Fatal(err)
	}
	b.stepChatQueue(uid, s.ID)
	if prompts != 1 {
		t.Fatal("explicit retry stayed paused")
	}
}

func TestQueueWaitsForActualTurnAfterStop(t *testing.T) {
	working := true
	prompts, cancels := 0, 0
	b, _, uid, agent := chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) { c.ACPLiveControls = true }, nil, func(m terminalproto.Message) (terminalproto.Body, bool) {
		switch m.Body.(type) {
		case *terminalproto.ACPControl:
			return terminalproto.ACPControlResult{Controls: terminalproto.ACPControls{Working: working, Options: []terminalproto.ACPSetting{}}}, true
		case *terminalproto.ACPPrompt:
			prompts++
		case *terminalproto.ACPCancel:
			cancels++
		}
		return nil, true
	})
	s := chatSession(t, b, uid, agent)
	id := ID()
	if err := b.st.EnqueueTerminalFor(uid, s.ID, id, "next", nil); err != nil {
		t.Fatal(err)
	}
	q, _ := b.st.TerminalQueueFor(uid, s.ID)
	if err := b.st.ChangeTerminalQueueFor(uid, s.ID, id, q[0].Revision, "stop", "", false); err != nil {
		t.Fatal(err)
	}
	b.stepChatQueue(uid, s.ID)
	if cancels != 1 || prompts != 0 {
		t.Fatal("stop did not precede delivery", cancels, prompts)
	}
	b.publishChat(uid, s.ID, terminalproto.ACPEvent{Kind: "status", State: "cancelled"})
	b.stepChatQueue(uid, s.ID)
	if prompts != 0 {
		t.Fatal("early cancelled event dispatched a new turn")
	}
	working = false
	b.stepChatQueue(uid, s.ID)
	if prompts != 1 || cancels != 1 {
		t.Fatal("did not deliver once when actually idle", prompts, cancels)
	}
	if err := b.st.EnqueueTerminalFor(uid, s.ID, id, "next", nil); err != nil {
		t.Fatal(err)
	}
	b.stepChatQueue(uid, s.ID)
	if prompts != 1 {
		t.Fatal("HTTP retry duplicated delivery")
	}
}

// A stop whose acknowledgement is lost or refused must not turn the person's
// message into a failure they have to retry. The stop is asked again, and the
// message goes by itself once the turn is over.
func TestTransientStopFailureKeepsTheMessageAndSendsWhenTheTurnEnds(t *testing.T) {
	working := true
	prompts, cancels := 0, 0
	b, _, uid, agent := chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) { c.ACPLiveControls = true }, nil, func(m terminalproto.Message) (terminalproto.Body, bool) {
		switch m.Body.(type) {
		case *terminalproto.ACPControl:
			return terminalproto.ACPControlResult{Controls: terminalproto.ACPControls{Working: working, Options: []terminalproto.ACPSetting{}}}, true
		case *terminalproto.ACPPrompt:
			prompts++
		case *terminalproto.ACPCancel:
			cancels++
			if cancels == 1 {
				return terminalproto.Result{Code: terminalproto.Conflict}, true
			}
		}
		return nil, true
	})
	s := chatSession(t, b, uid, agent)
	id := ID()
	if err := b.st.EnqueueTerminalFor(uid, s.ID, id, "next", nil); err != nil {
		t.Fatal(err)
	}
	q, _ := b.st.TerminalQueueFor(uid, s.ID)
	if err := b.st.ChangeTerminalQueueFor(uid, s.ID, id, q[0].Revision, "stop", "", false); err != nil {
		t.Fatal(err)
	}
	b.stepChatQueue(uid, s.ID)
	q, _ = b.st.TerminalQueueFor(uid, s.ID)
	if len(q) != 1 || q[0].State != "queued" || q[0].Intent != "stop" || prompts != 0 {
		t.Fatalf("a transient stop failure lost the message: %d prompts %+v", prompts, q)
	}
	working = false
	b.stepChatQueue(uid, s.ID)
	if q, _ := b.st.TerminalQueueFor(uid, s.ID); prompts != 1 || len(q) != 0 {
		t.Fatalf("the message did not go once the turn was over: %d prompts %+v", prompts, q)
	}
}

func TestQueueSteeringOutcomesNeverResendUncertainty(t *testing.T) {
	for _, outcome := range []string{"injected", "promptRequired", "rejected", "unknown"} {
		t.Run(outcome, func(t *testing.T) {
			prompts, steers := 0, 0
			b, _, uid, agent := chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) { c.ACPLiveControls = true }, nil, func(m terminalproto.Message) (terminalproto.Body, bool) {
				switch op := m.Body.(type) {
				case *terminalproto.ACPControl:
					answer := terminalproto.ACPControlResult{Controls: terminalproto.ACPControls{Working: true, Steering: true, Options: []terminalproto.ACPSetting{}}}
					if op.Action == "steer" {
						steers++
						answer.Outcome = outcome
					}
					return answer, true
				case *terminalproto.ACPPrompt:
					prompts++
				}
				return nil, true
			})
			s := chatSession(t, b, uid, agent)
			id := ID()
			if err := b.st.EnqueueTerminalFor(uid, s.ID, id, "urgent", nil); err != nil {
				t.Fatal(err)
			}
			q, _ := b.st.TerminalQueueFor(uid, s.ID)
			if err := b.st.ChangeTerminalQueueFor(uid, s.ID, id, q[0].Revision, "send", "", false); err != nil {
				t.Fatal(err)
			}
			b.stepChatQueue(uid, s.ID)
			b.stepChatQueue(uid, s.ID)
			if steers != 1 {
				t.Fatal("steering repeated", steers)
			}
			want := 0
			if outcome == "promptRequired" {
				want = 1
			}
			if prompts != want {
				t.Fatal("unsafe prompt fallback", prompts)
			}
			q, _ = b.st.TerminalQueueFor(uid, s.ID)
			if outcome == "unknown" && (len(q) != 1 || q[0].State != "uncertain") {
				t.Fatal("uncertain message lost", q)
			}
			if outcome == "rejected" && (len(q) != 1 || q[0].State != "failed") {
				t.Fatal("refusal lost", q)
			}
		})
	}
}

func TestQueueWillNotPassWaitingOrUncertainMessage(t *testing.T) {
	waiting := true
	prompts := 0
	b, _, uid, agent := chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) { c.ACPLiveControls = true }, nil, func(m terminalproto.Message) (terminalproto.Body, bool) {
		switch m.Body.(type) {
		case *terminalproto.ACPControl:
			return terminalproto.ACPControlResult{Controls: terminalproto.ACPControls{Waiting: waiting, Options: []terminalproto.ACPSetting{}}}, true
		case *terminalproto.ACPPrompt:
			prompts++
		}
		return nil, true
	})
	s := chatSession(t, b, uid, agent)
	for range 2 {
		if err := b.st.EnqueueTerminalFor(uid, s.ID, ID(), "queued", nil); err != nil {
			t.Fatal(err)
		}
	}
	b.stepChatQueue(uid, s.ID)
	if prompts != 0 {
		t.Fatal("queue passed waiting approval")
	}
	q, _ := b.st.TerminalQueueFor(uid, s.ID)
	ok, err := b.st.TransitionTerminalQueueFor(uid, s.ID, q[0], "sending", "wait", "", "old-controller")
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if err := b.st.RecoverTerminalQueueFor(uid, s.ID, b.queueOwner); err != nil {
		t.Fatal(err)
	}
	waiting = false
	b.stepChatQueue(uid, s.ID)
	if prompts != 0 {
		t.Fatal("queue passed uncertain delivery")
	}
	q, _ = b.st.TerminalQueueFor(uid, s.ID)
	if len(q) != 2 || q[0].State != "uncertain" {
		t.Fatal(q)
	}
}

func TestEnqueueChatSendsAtOnceWhenIdleAndQueuesWhenWorking(t *testing.T) {
	working := false
	prompts := 0
	b, _, uid, agent := chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) { c.ACPLiveControls = true }, nil, func(m terminalproto.Message) (terminalproto.Body, bool) {
		switch m.Body.(type) {
		case *terminalproto.ACPControl:
			return terminalproto.ACPControlResult{Controls: terminalproto.ACPControls{Working: working, Options: []terminalproto.ACPSetting{}}}, true
		case *terminalproto.ACPPrompt:
			prompts++
		}
		return nil, true
	})
	s := chatSession(t, b, uid, agent)
	if err := b.EnqueueChat(uid, s.ID, ID(), "hello", nil); err != nil {
		t.Fatal(err)
	}
	if prompts != 1 {
		t.Fatalf("idle message waited for the queue worker: %d prompts", prompts)
	}
	if q, _ := b.st.TerminalQueueFor(uid, s.ID); len(q) != 0 {
		t.Fatalf("delivered message stayed in the queue: %+v", q)
	}
	working = true
	if err := b.EnqueueChat(uid, s.ID, ID(), "next", nil); err != nil {
		t.Fatal(err)
	}
	if prompts != 1 {
		t.Fatalf("message for a working agent was sent directly: %d prompts", prompts)
	}
	q, _ := b.st.TerminalQueueFor(uid, s.ID)
	if len(q) != 1 || q[0].State != "queued" {
		t.Fatalf("busy message was not queued: %+v", q)
	}
}

func TestAFencedControllerDeliversNoQueuedMessageUntilTheLift(t *testing.T) {
	prompts := 0
	b, _, uid, agent := chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) { c.ACPLiveControls = true }, nil, func(m terminalproto.Message) (terminalproto.Body, bool) {
		switch m.Body.(type) {
		case *terminalproto.ACPControl:
			return terminalproto.ACPControlResult{Controls: terminalproto.ACPControls{Options: []terminalproto.ACPSetting{}}}, true
		case *terminalproto.ACPPrompt:
			prompts++
		}
		return nil, true
	})
	s := chatSession(t, b, uid, agent)
	if err := b.st.EnqueueTerminalFor(uid, s.ID, ID(), "next", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := b.st.SetFence(""); err != nil {
		t.Fatal(err)
	}
	b.stepChatQueue(uid, s.ID)
	if q, _ := b.st.TerminalQueueFor(uid, s.ID); prompts != 0 || len(q) != 1 || q[0].State != "queued" {
		t.Fatal("a queued message was delivered while fenced", prompts, q)
	}
	if _, err := b.st.LiftFence(); err != nil {
		t.Fatal(err)
	}
	b.stepChatQueue(uid, s.ID)
	if prompts != 1 {
		t.Fatalf("after the lift %d prompts were sent, want 1", prompts)
	}
}

func TestQueueRetriesWhenControlReadConflicts(t *testing.T) {
	prompts, controls := 0, 0
	b, _, uid, agent := chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) { c.ACPLiveControls = true }, nil, func(m terminalproto.Message) (terminalproto.Body, bool) {
		switch m.Body.(type) {
		case *terminalproto.ACPControl:
			controls++
			if controls == 1 {
				// The machine may be temporarily at its control-request limit.
				return terminalproto.Result{Code: terminalproto.Conflict}, true
			}
			return terminalproto.ACPControlResult{Controls: terminalproto.ACPControls{}}, true
		case *terminalproto.ACPPrompt:
			prompts++
		}
		return nil, true
	})
	s := chatSession(t, b, uid, agent)
	if err := b.st.EnqueueTerminalFor(uid, s.ID, ID(), "follow on", nil); err != nil {
		t.Fatal(err)
	}
	b.stepChatQueue(uid, s.ID)
	if prompts != 0 {
		t.Fatalf("conflicting read still sent the message: %d prompts", prompts)
	}
	q, _ := b.st.TerminalQueueFor(uid, s.ID)
	if len(q) != 1 || q[0].State != "queued" || q[0].Note != "" {
		t.Fatalf("transient overload lost the queued message: %+v", q)
	}
	b.stepChatQueue(uid, s.ID)
	if prompts != 1 {
		t.Fatalf("recovered control capacity did not send exactly once: %d", prompts)
	}
}

func TestQueueFailsWhenSessionEnds(t *testing.T) {
	b, p, uid, agent := chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) { c.ACPLiveControls = true }, nil, nil)
	s := chatSession(t, b, uid, agent)
	if err := b.st.EnqueueTerminalFor(uid, s.ID, ID(), "follow on", nil); err != nil {
		t.Fatal(err)
	}
	if err := b.st.ObserveTerminalStateFor(uid, agent, s.ID, p.Generation, terminalproto.Exited, nil); err != nil {
		t.Fatal(err)
	}
	q, err := b.ChatQueue(uid, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(q) != 1 || q[0].State != "failed" || q[0].Note != "The session ended before this message was sent. Reconnect it, then retry." {
		t.Fatalf("queued message outlived its session: %+v", q)
	}
}

// A stage instruction is admitted at up to 8,000 bytes. It is delivered whole
// to a machine that negotiated long messages, and refused as a plain failure,
// never as an uncertain delivery, by one that did not: nothing left the
// controller, so there is nothing for the person to check.
func TestQueueDeliversLongInstructionOnlyToAMachineThatTakesIt(t *testing.T) {
	long := strings.Repeat("review the change. ", 200)
	if len(long) <= terminalproto.MaxChatPromptBytes || len(long) > terminalproto.MaxLongChatPromptBytes {
		t.Fatal("fixture is not a long instruction", len(long))
	}
	for _, takesLong := range []bool{true, false} {
		got := ""
		b, _, uid, agent := chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) { c.ACPLiveControls, c.ACPLongPrompt = true, takesLong }, nil, func(m terminalproto.Message) (terminalproto.Body, bool) {
			switch body := m.Body.(type) {
			case *terminalproto.ACPControl:
				return terminalproto.ACPControlResult{Controls: terminalproto.ACPControls{Options: []terminalproto.ACPSetting{}}}, true
			case *terminalproto.ACPPrompt:
				got = body.Text
			}
			return nil, true
		})
		s := chatSession(t, b, uid, agent)
		if err := b.st.EnqueueTerminalFor(uid, s.ID, ID(), long, nil); err != nil {
			t.Fatal(err)
		}
		b.stepChatQueue(uid, s.ID)
		q, _ := b.st.TerminalQueueFor(uid, s.ID)
		if takesLong {
			if got != long || len(q) != 0 && q[0].State != "sent" {
				t.Fatal("long instruction was not delivered", len(got), q)
			}
			continue
		}
		if got != "" || len(q) != 1 || q[0].State != "failed" || q[0].Note != ErrACPLongPromptUnsupported.Error() {
			t.Fatal("long instruction to an older machine was not a plain failure", len(got), q)
		}
	}
}

// A message queued while the agent works goes by itself once the turn ends.
// Nobody has to open the session, press Stop and send, or retry.
func TestAMessageQueuedForABusyAgentGoesWhenItsTurnEndsWithNobodyActing(t *testing.T) {
	working := true
	prompts := 0
	b, _, uid, agent := chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) { c.ACPLiveControls = true }, nil, func(m terminalproto.Message) (terminalproto.Body, bool) {
		switch m.Body.(type) {
		case *terminalproto.ACPControl:
			return terminalproto.ACPControlResult{Controls: terminalproto.ACPControls{Working: working, Options: []terminalproto.ACPSetting{}}}, true
		case *terminalproto.ACPPrompt:
			prompts++
		}
		return nil, true
	})
	s := chatSession(t, b, uid, agent)
	if err := b.st.EnqueueTerminalFor(uid, s.ID, ID(), "next step", nil); err != nil {
		t.Fatal(err)
	}
	b.stepChatQueue(uid, s.ID)
	if q, _ := b.st.TerminalQueueFor(uid, s.ID); prompts != 0 || len(q) != 1 || q[0].State != "queued" {
		t.Fatalf("while the agent works: %d prompts %+v", prompts, q)
	}
	working = false
	b.stepChatQueue(uid, s.ID)
	if q, _ := b.st.TerminalQueueFor(uid, s.ID); prompts != 1 || len(q) != 0 {
		t.Fatalf("after the turn ended: %d prompts %+v", prompts, q)
	}
}

// The agent looked free and then answered that it was busy: it began a turn
// in between. The message was not taken, so it is still waiting for the turn
// to end and goes then. It is not a failure the person has to retry.
func TestAMessageTheAgentWasTooBusyToTakeStaysQueuedAndGoesLater(t *testing.T) {
	busy := true
	prompts := 0
	b, _, uid, agent := chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) { c.ACPLiveControls = true }, nil, func(m terminalproto.Message) (terminalproto.Body, bool) {
		switch m.Body.(type) {
		case *terminalproto.ACPControl:
			return terminalproto.ACPControlResult{Controls: terminalproto.ACPControls{Options: []terminalproto.ACPSetting{}}}, true
		case *terminalproto.ACPPrompt:
			prompts++
			if busy {
				return terminalproto.Result{Code: terminalproto.Conflict}, true
			}
		}
		return nil, true
	})
	s := chatSession(t, b, uid, agent)
	if err := b.st.EnqueueTerminalFor(uid, s.ID, ID(), "next step", nil); err != nil {
		t.Fatal(err)
	}
	b.stepChatQueue(uid, s.ID)
	q, _ := b.st.TerminalQueueFor(uid, s.ID)
	if prompts != 1 || len(q) != 1 || q[0].State != "queued" || q[0].Intent != "wait" {
		t.Fatalf("a busy agent made the message a failure: %d prompts %+v", prompts, q)
	}
	busy = false
	b.stepChatQueue(uid, s.ID)
	if q, _ := b.st.TerminalQueueFor(uid, s.ID); prompts != 2 || len(q) != 0 {
		t.Fatalf("the message did not go once the agent was free: %d prompts %+v", prompts, q)
	}
	// The conversation shows the message once, with no "not sent" in between.
	shown, _, _, cancel := b.SubscribeChat(uid, s.ID)
	defer cancel()
	for i, event := range shown {
		if (event.Kind == "user") != (i == 0) || event.Kind == "notice" {
			t.Fatalf("the conversation after a busy first try: %+v", shown)
		}
	}
	if len(shown) == 0 {
		t.Fatal("the delivered message is not shown")
	}
}

// A message that failed is known not to have been delivered, and stays for
// the person to retry or remove. It does not hold back what was queued after
// it: Gaffer's next instruction, or the person's next message, still goes.
func TestAFailedMessageDoesNotHoldBackTheNextOne(t *testing.T) {
	prompts := []string{}
	b, _, uid, agent := chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) { c.ACPLiveControls = true }, nil, func(m terminalproto.Message) (terminalproto.Body, bool) {
		switch op := m.Body.(type) {
		case *terminalproto.ACPControl:
			return terminalproto.ACPControlResult{Controls: terminalproto.ACPControls{Options: []terminalproto.ACPSetting{}}}, true
		case *terminalproto.ACPPrompt:
			prompts = append(prompts, op.Text)
		}
		return nil, true
	})
	s := chatSession(t, b, uid, agent)
	if err := b.st.EnqueueTerminalFor(uid, s.ID, ID(), "first", nil); err != nil {
		t.Fatal(err)
	}
	q, _ := b.st.TerminalQueueFor(uid, s.ID)
	if ok, err := b.st.TransitionTerminalQueueFor(uid, s.ID, q[0], "failed", "wait", "The agent refused this message.", b.queueOwner); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if err := b.EnqueueChat(uid, s.ID, ID(), "second", nil); err != nil {
		t.Fatal(err)
	}
	b.stepChatQueue(uid, s.ID)
	q, _ = b.st.TerminalQueueFor(uid, s.ID)
	if len(prompts) != 1 || prompts[0] != "second" || len(q) != 1 || q[0].State != "failed" || q[0].Text != "first" {
		t.Fatalf("the failed message held the next one back: prompts %v queue %+v", prompts, q)
	}
}

// A turn that will not stop is ended by ending the agent's process, and the
// chat is then reconnected in place. "Stop and send" already said what comes
// next, so it goes without another press; an ordinary message waits for one.
func TestStopAndSendGoesOnceTheChatItEndedIsReconnected(t *testing.T) {
	for _, tc := range []struct {
		action string
		state  terminalproto.SessionState
		ended  bool // a person ended the chat, so it is never reconnected
		want   int
	}{
		{"stop", terminalproto.Exited, false, 1},
		{"stop", terminalproto.Lost, false, 1},
		{"stop", terminalproto.Exited, true, 0},
		{"", terminalproto.Exited, false, 0},
	} {
		working, gone := true, false
		prompts := 0
		b, p, uid, agent := chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) { c.ACPLiveControls, c.ChatReattach = true, true }, nil, func(m terminalproto.Message) (terminalproto.Body, bool) {
			switch m.Body.(type) {
			case *terminalproto.ACPControl:
				if gone {
					return terminalproto.Result{Code: terminalproto.NotFound}, true
				}
				return terminalproto.ACPControlResult{Controls: terminalproto.ACPControls{Working: working, Options: []terminalproto.ACPSetting{}}}, true
			case *terminalproto.ACPPrompt:
				prompts++
			}
			return nil, true
		})
		s := chatSession(t, b, uid, agent)
		id := ID()
		if err := b.st.EnqueueTerminalFor(uid, s.ID, id, "next", nil); err != nil {
			t.Fatal(err)
		}
		if tc.action != "" {
			q, _ := b.st.TerminalQueueFor(uid, s.ID)
			if err := b.st.ChangeTerminalQueueFor(uid, s.ID, id, q[0].Revision, tc.action, "", false); err != nil {
				t.Fatal(err)
			}
			b.stepChatQueue(uid, s.ID)
			// The machine has lost the process before its row says so.
			gone = true
			b.stepChatQueue(uid, s.ID)
		}
		if err := b.st.ObserveTerminalStateFor(uid, agent, s.ID, p.Generation, tc.state, nil); err != nil {
			t.Fatal(err)
		}
		if tc.ended {
			if _, err := b.st.RequestTerminalEndFor(uid, agent, s.ID, ID()); err != nil {
				t.Fatal(err)
			}
		}
		if err := b.failQueueIfClosed(uid, s.ID); err != nil {
			t.Fatal(err)
		}
		q, err := b.st.TerminalQueueFor(uid, s.ID)
		if err != nil || len(q) != 1 || tc.want == 1 && q[0].Note != "The chat ended. This is sent when it is reconnected." {
			t.Fatalf("%+v: queue of the closed chat %+v %v", tc, q, err)
		}
		gone, working = false, false
		if !tc.ended {
			if err := b.st.ObserveTerminalStateFor(uid, agent, s.ID, p.Generation, terminalproto.Running, nil); err != nil {
				t.Fatal(err)
			}
		}
		b.stepChatQueue(uid, s.ID)
		b.stepChatQueue(uid, s.ID)
		if q, err = b.st.TerminalQueueFor(uid, s.ID); err != nil {
			t.Fatal(err)
		}
		if prompts != tc.want || len(q) != 1-tc.want || tc.want == 0 && q[0].State != "failed" {
			t.Fatalf("%+v: %d prompts, queue %+v", tc, prompts, q)
		}
	}
}

// A machine that brings a chat back by itself also brings back its queue,
// whether or not a browser has the chat open.
func TestAChatTheMachineReopensDrainsItsQueue(t *testing.T) {
	var prompts atomic.Int32
	b, p, uid, agent := chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) { c.ACPLiveControls, c.ChatReattach = true, true }, nil, func(m terminalproto.Message) (terminalproto.Body, bool) {
		switch m.Body.(type) {
		case *terminalproto.ACPControl:
			return terminalproto.ACPControlResult{Controls: terminalproto.ACPControls{Options: []terminalproto.ACPSetting{}}}, true
		case *terminalproto.ACPPrompt:
			prompts.Add(1)
		}
		return nil, true
	})
	s := chatSession(t, b, uid, agent)
	b.publishChat(uid, s.ID, terminalproto.ACPEvent{Kind: "user", Text: "earlier"})
	b.chatLog(uid, s.ID)
	if err := b.st.EnqueueTerminalFor(uid, s.ID, ID(), "next", nil); err != nil {
		t.Fatal(err)
	}
	q, _ := b.st.TerminalQueueFor(uid, s.ID)
	if err := b.st.ChangeTerminalQueueFor(uid, s.ID, q[0].ID, q[0].Revision, "stop", "", false); err != nil {
		t.Fatal(err)
	}
	for _, state := range []terminalproto.SessionState{terminalproto.Lost, terminalproto.Running} {
		if err := b.observe(p, uid, agent, s.ID, p.Generation, state, nil); err != nil {
			t.Fatal(err)
		}
	}
	for deadline := time.Now().Add(5 * time.Second); prompts.Load() == 0; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the message still waits in a chat that is running again")
		}
	}
}

// Messages written while a chat was still starting were written before its
// opening turn failed, so they wait for the person like any queued message.
func TestAMessageSentOnAfterAFailedTurnStillWaits(t *testing.T) {
	prompts := 0
	b, _, uid, agent := chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) { c.ACPLiveControls = true }, nil, func(m terminalproto.Message) (terminalproto.Body, bool) {
		switch m.Body.(type) {
		case *terminalproto.ACPControl:
			return terminalproto.ACPControlResult{Controls: terminalproto.ACPControls{Options: []terminalproto.ACPSetting{}}}, true
		case *terminalproto.ACPPrompt:
			prompts++
		}
		return nil, true
	})
	s := chatSession(t, b, uid, agent)
	b.publishChat(uid, s.ID, terminalproto.ACPEvent{Kind: "status", State: "error", Detail: "sign in"})
	if err := b.EnqueueChat(uid, s.ID, ID(), "held by the start", nil); err != nil {
		t.Fatal(err)
	}
	if q, _ := b.st.TerminalQueueFor(uid, s.ID); prompts != 0 || len(q) != 1 || q[0].State != "failed" {
		t.Fatalf("%d prompts, queue %+v", prompts, q)
	}
}

func TestANewTurnForgetsThatTheLastOneWasGivenUpOn(t *testing.T) {
	l := newChatLog()
	l.publish(terminalproto.ACPEvent{Kind: "status", State: "working"})
	l.publish(terminalproto.ACPEvent{Kind: "status", State: "idle", Background: 1, Code: terminalproto.ACPCodeUnwatched})
	l.publishEvent(terminalproto.ACPEvent{Kind: "user", Text: "next"}, false)
	l.publish(terminalproto.ACPEvent{Kind: "status", State: "working"})
	l.publish(terminalproto.ACPEvent{Kind: "status", State: "idle"})
	if l.lastState != "finished" {
		t.Fatalf("a clean turn ended as %q", l.lastState)
	}
}

func TestAMessageTypedAfterAFailedTurnIsSent(t *testing.T) {
	prompts := 0
	b, _, uid, agent := chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) { c.ACPLiveControls = true }, nil, func(m terminalproto.Message) (terminalproto.Body, bool) {
		switch m.Body.(type) {
		case *terminalproto.ACPControl:
			return terminalproto.ACPControlResult{Controls: terminalproto.ACPControls{Options: []terminalproto.ACPSetting{}}}, true
		case *terminalproto.ACPPrompt:
			prompts++
		}
		return nil, true
	})
	s := chatSession(t, b, uid, agent)
	b.publishChat(uid, s.ID, terminalproto.ACPEvent{Kind: "status", State: "error", Detail: "provider quota"})
	if err := b.EnqueueTypedChat(uid, s.ID, ID(), "I fixed the quota, go on", nil); err != nil {
		t.Fatal(err)
	}
	if q, _ := b.st.TerminalQueueFor(uid, s.ID); prompts != 1 || len(q) != 0 {
		t.Fatalf("%d prompts, queue %+v", prompts, q)
	}
}

// The machine's events and its answer travel apart, so a short turn can be over
// before the sent message is shown. Showing it must not start that turn again.
func TestAQueuedMessageShownAfterItsTurnDoesNotReopenIt(t *testing.T) {
	var (
		b       *Broker
		uid     int64
		agent   string
		session string
	)
	b, _, uid, agent = chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) { c.ACPLiveControls = true }, nil, func(m terminalproto.Message) (terminalproto.Body, bool) {
		switch m.Body.(type) {
		case *terminalproto.ACPControl:
			return terminalproto.ACPControlResult{Controls: terminalproto.ACPControls{Options: []terminalproto.ACPSetting{}}}, true
		case *terminalproto.ACPPrompt:
			b.publishChat(uid, session, terminalproto.ACPEvent{Kind: "status", State: "working"})
			b.publishChat(uid, session, terminalproto.ACPEvent{Kind: "status", State: "idle"})
		}
		return nil, true
	})
	s := chatSession(t, b, uid, agent)
	session = s.ID
	if err := b.EnqueueChat(uid, s.ID, ID(), "quick", nil); err != nil {
		t.Fatal(err)
	}
	l := b.chatLog(uid, s.ID)
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.running || l.lastState != "finished" {
		t.Fatalf("running %v, state %q", l.running, l.lastState)
	}
}

// The queue's own pass is an hour away here, so only the end of the turn can
// have sent the message.
func TestTheEndOfATurnSendsTheNextQueuedMessage(t *testing.T) {
	for _, state := range []string{"idle", "cancelled"} {
		t.Run(state, func(t *testing.T) {
			var working atomic.Bool
			var asked, prompts atomic.Int32
			working.Store(true)
			b, _, uid, agent := chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) { c.ACPLiveControls = true }, nil, func(m terminalproto.Message) (terminalproto.Body, bool) {
				switch m.Body.(type) {
				case *terminalproto.ACPControl:
					asked.Add(1)
					return terminalproto.ACPControlResult{Controls: terminalproto.ACPControls{Working: working.Load(), Options: []terminalproto.ACPSetting{}}}, true
				case *terminalproto.ACPPrompt:
					prompts.Add(1)
				}
				return nil, true
			})
			b.queueEvery = time.Hour
			s := chatSession(t, b, uid, agent)
			if err := b.EnqueueChat(uid, s.ID, ID(), "next", nil); err != nil {
				t.Fatal(err)
			}
			// Once for the request, once for the worker's first pass.
			if !eventually(t, func() bool { return asked.Load() >= 2 }) || prompts.Load() != 0 {
				t.Fatal("the message went during the turn")
			}
			working.Store(false)
			b.publishChat(uid, s.ID, terminalproto.ACPEvent{Kind: "status", State: state})
			if !eventually(t, func() bool { return prompts.Load() == 1 }) {
				t.Fatal("the end of the turn did not send the message")
			}
		})
	}
}

// Stop is said before the turn has ended. "Send now" must not put its message
// into that turn, where the agent refuses it and the person has to retry it.
func TestSendNowWaitsOutATurnBeingStopped(t *testing.T) {
	working := true
	steers, prompts := 0, 0
	b, _, uid, agent := chatFixtureScript(t, nil, func(c *terminalproto.Capabilities) { c.ACPLiveControls = true }, nil, func(m terminalproto.Message) (terminalproto.Body, bool) {
		switch op := m.Body.(type) {
		case *terminalproto.ACPControl:
			answer := terminalproto.ACPControlResult{Controls: terminalproto.ACPControls{Working: working, Steering: true, Options: []terminalproto.ACPSetting{}}}
			if op.Action == "steer" {
				steers++
				answer.Outcome = "rejected"
			}
			return answer, true
		case *terminalproto.ACPPrompt:
			prompts++
		}
		return nil, true
	})
	s := chatSession(t, b, uid, agent)
	id := ID()
	b.publishChat(uid, s.ID, terminalproto.ACPEvent{Kind: "status", State: "working"})
	if err := b.st.EnqueueTerminalFor(uid, s.ID, id, "next", nil); err != nil {
		t.Fatal(err)
	}
	q, _ := b.st.TerminalQueueFor(uid, s.ID)
	if err := b.st.ChangeTerminalQueueFor(uid, s.ID, id, q[0].Revision, "send", "", false); err != nil {
		t.Fatal(err)
	}
	b.publishChat(uid, s.ID, terminalproto.ACPEvent{Kind: "status", State: "cancelled"})
	b.stepChatQueue(uid, s.ID)
	if q, _ := b.st.TerminalQueueFor(uid, s.ID); steers != 0 || len(q) != 1 || q[0].State != "queued" {
		t.Fatalf("the message went into a turn being stopped: %d steers %+v", steers, q)
	}
	working = false
	b.stepChatQueue(uid, s.ID)
	if prompts != 1 || steers != 0 {
		t.Fatal("the message did not go once the turn had ended", prompts, steers)
	}
}
