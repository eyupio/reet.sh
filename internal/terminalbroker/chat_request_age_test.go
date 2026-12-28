package terminalbroker

import (
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// A request that first arrives late says how long it has waited, and closes when its machine closes it, also after a
// controller restart and when an older machine sends it again with no age.
func TestALateRequestClosesWhenItsMachineClosesIt(t *testing.T) {
	b, p, uid, agent := chatFixture(t)
	s := chatSession(t, b, uid, agent)
	e := terminalproto.ACPEvent{Kind: "permission", PermissionID: "permission-0123456789", Title: "x", ToolKind: "execute", Command: "ls", WaitingMs: 120000}
	q := terminalproto.ACPEvent{Kind: "question", QuestionID: brokerQuestionID, Question: brokerQuestion(), WaitingMs: 120000}
	want := time.Now().UnixMilli() + 180000
	check := func(when string) {
		t.Helper()
		r := attentionOf(t, b, uid, s.ID)
		for _, at := range []int64{r.PendingPermission.ClosesAt, r.PendingQuestion.ClosesAt} {
			if d := at - want; d < 0 || d > 1000 {
				t.Fatalf("%s: off %d", when, d)
			}
		}
	}
	// Seen first with no age, as before an update: the age that comes with the next send puts the time right.
	bare, bareQ := e, q
	bare.WaitingMs, bareQ.WaitingMs = 0, 0
	receive(t, p, s.ID, bare)
	receive(t, p, s.ID, bareQ)
	receive(t, p, s.ID, e)
	receive(t, p, s.ID, q)
	check("first")
	b.chatLog(uid, s.ID).close()
	b.mu.Lock()
	delete(b.chats, chatKey{uid, s.ID})
	b.mu.Unlock()
	attentionOf(t, b, uid, s.ID)
	e.WaitingMs, q.WaitingMs = 0, 0 // an older machine's resend
	receive(t, p, s.ID, e)
	receive(t, p, s.ID, q)
	check("restart")
}
