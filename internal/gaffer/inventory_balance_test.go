package gaffer

import (
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func TestInventoryBalanceByProvider(t *testing.T) {
	now := time.Now()
	account := func(tool string, used int) terminalproto.AgentAccount {
		return terminalproto.AgentAccount{Tool: tool, State: terminalproto.AccountSignedIn, LimitsState: terminalproto.AccountLimitsRead, LimitsAt: now.UnixMilli(), Limits: []terminalproto.AccountLimit{{Kind: "week", UsedPercent: used}}}
	}
	accounts := []terminalproto.AgentAccount{account("opencode", 0), account("ollama", 100)}
	for model, want := range map[string]string{"opencode-go/x": "ok", "ollama-cloud/x": "exhausted", "opencode/x": "unknown", "other/x": "unknown"} {
		if b := RemainingBalance(accounts, "opencode", model, 20, now); b.Status != want {
			t.Fatal(model, b)
		}
	}
	a := account("codex", 90)
	w := a.Limits[0]
	if b := WindowBalance(a, w, 20, now); b.Status != "low" || *b.Remaining != 10 {
		t.Fatal(b)
	}
	w.ResetsAt = now.Add(-time.Minute).UnixMilli()
	if b := WindowBalance(a, w, 20, now); b.Status != "stale" || b.Remaining != nil {
		t.Fatal(b)
	}
}
