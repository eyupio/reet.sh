package agentaccounts

import (
	"fmt"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const clineUsage = `{"success":true,"data":{"limits":[{"type":"weekly","percentUsed":25},{"type":"five_hour","percentUsed":100,"resetsAt":"2026-11-14T13:00:00Z"},{"type":"monthly","percentUsed":0}]}}`

func TestClineReadsItsOwnPlanBeforeAnySession(t *testing.T) {
	f := newFixture(t)
	token := jwt(map[string]any{"sub": "cline-person", "org_id": "cline-org", "exp": f.now.Add(time.Hour).Unix()})
	f.write(".cline/data/settings/providers.json", fmt.Sprintf(`{"providers":{"openrouter":{"settings":{"apiKey":"unrelated"}},"cline":{"settings":{"apiKey":"older-key","auth":{"accessToken":%q}}}}}`, token))
	f.cline.answer(200, clineUsage)
	if got := f.one("cline", false, false); got.State != terminalproto.AccountSignedIn || f.cline.count() != 0 {
		t.Fatalf("discovery contacted the provider or missed the sign-in: %+v", got)
	}
	got := f.one("cline", true, false)
	request := f.cline.last()
	if request.Method != "GET" || request.URL.Path != "/api/v1/users/me/plan/usage-limits" || request.Header.Get("Authorization") != "Bearer workos:"+token {
		t.Fatalf("unexpected allowance request to %s", request.URL.Path)
	}
	if got.Plan != "ClinePass" || got.AccountKey != providerAccountKey("cline", "cline-person\x00cline-org") || len(got.Limits) != 3 ||
		got.Limits[0].UsedPercent != 100 || got.Limits[1].UsedPercent != 25 || got.Limits[2].UsedPercent != 0 {
		t.Fatalf("ClinePass windows: %+v", got)
	}
}
