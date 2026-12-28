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

// A request first sent with no age, as before an update, is put right by the age that comes when it is sent again.
func TestALaterAgeCorrectsWhenARequestCloses(t *testing.T) {
	b, p, uid, agent := chatFixture(t)
	s := chatSession(t, b, uid, agent)
	e := terminalproto.ACPEvent{Kind: "permission", PermissionID: "permission-0123456789", Title: "x", ToolKind: "execute", Command: "ls"}
	receive(t, p, s.ID, e)
	before := attentionOf(t, b, uid, s.ID).PendingPermission.ClosesAt
	e.WaitingMs = 120_000
	receive(t, p, s.ID, e)
	if moved := before - attentionOf(t, b, uid, s.ID).PendingPermission.ClosesAt; moved < 115_000 || moved > 120_000 {
		t.Fatalf("the closing time moved %d ms earlier", moved)
	}
}
