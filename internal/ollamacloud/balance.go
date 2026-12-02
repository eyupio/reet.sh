package ollamacloud

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// BalanceResult is the response for the current plan, independent of the
// selected usage-history window. LastGoodAt identifies retained figures.
type BalanceResult struct {
	State      State    `json:"state"`
	CheckedAt  int64    `json:"checkedAt"`
	LastGoodAt int64    `json:"lastGoodAt,omitempty"`
	RetryAfter int      `json:"retryAfter,omitempty"`
	Credits    *Balance `json:"credits,omitempty"`
}

type Balance struct {
	IncludedUSD  *float64       `json:"includedUsd,omitempty"`
	AllowanceUSD *float64       `json:"allowanceUsd,omitempty"`
	RenewsAt     string         `json:"renewsAt,omitempty"`
	PurchasedUSD float64        `json:"purchasedUsd"`
	Session      *BalanceWindow `json:"session,omitempty"`
	Weekly       *BalanceWindow `json:"weekly,omitempty"`
}

type BalanceWindow struct {
	RemainingPercent float64 `json:"remainingPercent"`
	ResetsAt         string  `json:"resetsAt"`
}

// Balance serialises refreshes of the shared snapshot. A failed read keeps
// the last figures from the same configured key and carries its own state.
func (c *Client) Balance(ctx context.Context) BalanceResult {
	c.balanceMu.Lock()
	defer c.balanceMu.Unlock()
	now := c.now()
	if now.Before(c.balanceUntil) {
		return c.balance
	}
	result := BalanceResult{CheckedAt: now.UnixMilli()}
	result.State, result.Credits, result.RetryAfter = c.readBalance(ctx)
	ttl := failureTTL
	switch result.State {
	case StateOK:
		ttl = cacheTTL
		result.LastGoodAt = result.CheckedAt
	case StateUnavailable, StateRateLimited:
		result.Credits, result.LastGoodAt = c.balance.Credits, c.balance.LastGoodAt
		if result.RetryAfter > int(ttl/time.Second) {
			ttl = time.Duration(result.RetryAfter) * time.Second
		}
	}
	if ctx.Err() == nil {
		c.balance, c.balanceUntil = result, now.Add(ttl)
	}
	return result
}

func (c *Client) readBalance(ctx context.Context) (State, *Balance, int) {
	if c.apiKey == "" {
		return StateNoKey, nil, 0
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.balanceURL, nil)
	if err != nil {
		return StateUnavailable, nil, 0
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("User-Agent", "reet.sh")
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return StateUnavailable, nil, 0
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return StateUnauthorised, nil, 0
	case http.StatusTooManyRequests:
		retry, _ := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After")))
		return StateRateLimited, nil, max(0, min(retry, 3600))
	case http.StatusOK:
		body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
		if err == nil && len(body) <= maxResponseBytes {
			if balance := parseBalance(body); balance != nil {
				return StateOK, balance, 0
			}
		}
	}
	return StateUnavailable, nil, 0
}

func parseBalance(body []byte) *Balance {
	type window struct {
		Percent *float64 `json:"remaining_percent"`
		Reset   string   `json:"resets_at"`
	}
	var doc struct {
		Included *struct {
			Balance   *float64 `json:"balance_usd"`
			Allowance *float64 `json:"allowance_usd"`
			Period    *struct {
				From  string `json:"from"`
				Until string `json:"until"`
			} `json:"period"`
			Session *window `json:"session"`
			Weekly  *window `json:"weekly"`
		} `json:"included"`
		Purchased *struct {
			Balance *float64 `json:"balance_usd"`
		} `json:"purchased"`
	}
	if json.Unmarshal(body, &doc) != nil || doc.Included == nil || doc.Purchased == nil || doc.Purchased.Balance == nil || *doc.Purchased.Balance < 0 {
		return nil
	}
	i := doc.Included
	out := &Balance{PurchasedUSD: *doc.Purchased.Balance}
	if i.Balance != nil && i.Allowance != nil && i.Period != nil {
		from, fromErr := time.Parse(time.RFC3339, i.Period.From)
		until, untilErr := time.Parse(time.RFC3339, i.Period.Until)
		if fromErr != nil || untilErr != nil || !until.After(from) || *i.Balance < 0 || *i.Allowance < 0 {
			return nil
		}
		out.IncludedUSD, out.AllowanceUSD, out.RenewsAt = i.Balance, i.Allowance, until.UTC().Format(time.RFC3339)
		return out
	}
	asWindow := func(w *window) *BalanceWindow {
		if w == nil || w.Percent == nil || *w.Percent < 0 || *w.Percent > 100 {
			return nil
		}
		at, err := time.Parse(time.RFC3339, w.Reset)
		if err != nil {
			return nil
		}
		return &BalanceWindow{RemainingPercent: *w.Percent, ResetsAt: at.UTC().Format(time.RFC3339)}
	}
	out.Session, out.Weekly = asWindow(i.Session), asWindow(i.Weekly)
	if out.Session == nil && out.Weekly == nil {
		return nil
	}
	return out
}
