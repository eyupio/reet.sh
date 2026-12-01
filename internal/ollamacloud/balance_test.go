package ollamacloud

import (
	"context"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

const balanceBody = `{"included":{"balance_usd":0,"allowance_usd":60,"period":{"from":"2026-11-15T09:30:00Z","until":"2026-12-15T09:30:00Z"}},"purchased":{"balance_usd":25}}`
const legacyBalanceBody = `{"included":{"session":{"remaining_percent":0,"resets_at":"2026-12-01T22:00:00Z"},"weekly":{"remaining_percent":40,"resets_at":"2026-12-03T09:00:00Z"}},"purchased":{"balance_usd":0}}`

func TestBalanceUsesTheCurrentAccountAndKeepsLastGoodDuringBackoff(t *testing.T) {
	var calls atomic.Int32
	c, server := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api/balance" || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "Bearer "+testKey {
			t.Errorf("unexpected balance request %s %s", r.Method, r.URL)
		}
		if calls.Add(1) == 2 {
			w.Header().Set("Retry-After", "120")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		fmt.Fprint(w, balanceBody)
	})
	c.balanceURL = server.URL + "/api/balance"
	now := time.Date(2026, 12, 1, 21, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }
	got := c.Balance(context.Background())
	if got.State != StateOK || got.LastGoodAt != got.CheckedAt || got.Credits == nil || *got.Credits.IncludedUSD != 0 || *got.Credits.AllowanceUSD != 60 || got.Credits.PurchasedUSD != 25 || got.Credits.RenewsAt != "2026-12-15T09:30:00Z" {
		t.Fatalf("balance: %+v", got)
	}
	now = now.Add(time.Minute)
	limited := c.Balance(context.Background())
	if limited.State != StateRateLimited || limited.RetryAfter != 120 || limited.Credits == nil || limited.LastGoodAt != got.LastGoodAt {
		t.Fatalf("limited balance: %+v", limited)
	}
	now = now.Add(90 * time.Second)
	if c.Balance(context.Background()).State != StateRateLimited || calls.Load() != 2 {
		t.Fatal("balance ignored provider backoff")
	}
}

func TestParseLegacyBalanceKeepsZeroRemaining(t *testing.T) {
	got := parseBalance([]byte(legacyBalanceBody))
	if got == nil || got.IncludedUSD != nil || got.PurchasedUSD != 0 || got.Session == nil || got.Session.RemainingPercent != 0 || got.Weekly == nil || got.Weekly.RemainingPercent != 40 {
		t.Fatalf("legacy balance: %+v", got)
	}
	if parseBalance([]byte(`{"included":{},"purchased":{"balance_usd":0}}`)) != nil {
		t.Fatal("empty allowance was accepted")
	}
}
