// Package ollamacloud reads Ollama Cloud usage for the controller's account.
// The API key is held only here, never passed to a handler, a response or a log.
package ollamacloud

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	cacheTTL          = 60 * time.Second
	failureTTL        = 30 * time.Second
	requestTimeout    = 10 * time.Second
	maxResponseBytes  = 1 << 20
	defaultBaseURL    = "https://ollama.com/api/usage"
	defaultBalanceURL = "https://ollama.com/api/balance"
)

// State is the outcome of a read, as the Usage page names it.
type State string

const (
	StateOK           State = "ok"
	StateNoKey        State = "no_key"
	StateUnauthorised State = "unauthorised"
	StateRateLimited  State = "rate_limited"
	StateUnavailable  State = "unavailable"
)

// Range is one of the three windows Ollama Cloud documents.
type Range string

const (
	Range24h Range = "24h"
	Range7d  Range = "7d"
	Range30d Range = "30d"
)

// ParseRange accepts only the documented ranges.
func ParseRange(s string) (Range, bool) {
	switch Range(s) {
	case Range24h, Range7d, Range30d:
		return Range(s), true
	}
	return "", false
}

// Totals is the provider's account total for a range. Optional fields stay nil
// when the provider omitted them, so a missing figure is not shown as zero.
type Totals struct {
	RequestCount      int64
	UsageUSD          *float64
	InputTokens       *int64
	CachedInputTokens *int64
	OutputTokens      *int64
}

// Result is one read. Only an ok result carries a window and totals.
type Result struct {
	State      State
	Range      Range
	CheckedAt  time.Time
	From       time.Time
	Until      time.Time
	Totals     *Totals
	RetryAfter int
}

// failureEntry keeps a failed read out of the provider's way for a short
// window, so a page refresh during an outage or rate limit cannot hammer it.
type failureEntry struct {
	result Result
	expiry time.Time
}

// Client reads the account's usage. It caches successful reads per range for
// cacheTTL and failures for failureTTL (or longer when the provider sends a
// Retry-After).
type Client struct {
	apiKey       string
	baseURL      string
	balanceURL   string
	http         *http.Client
	now          func() time.Time
	mu           sync.Mutex
	success      map[Range]Result
	failure      map[Range]failureEntry
	balanceMu    sync.Mutex
	balance      BalanceResult
	balanceUntil time.Time
}

// New returns a client for the key. A blank key makes every read no_key
// without a request; the key is never logged or returned.
func New(apiKey string) *Client {
	return &Client{
		apiKey:     strings.TrimSpace(apiKey),
		baseURL:    defaultBaseURL,
		balanceURL: defaultBalanceURL,
		http: &http.Client{
			Timeout: requestTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		now:     time.Now,
		success: map[Range]Result{},
		failure: map[Range]failureEntry{},
	}
}

// Usage reads one range. Provider and network outcomes are states, not errors.
func (c *Client) Usage(ctx context.Context, r Range) Result {
	checkedAt := c.now()
	base := Result{State: StateUnavailable, Range: r, CheckedAt: checkedAt}
	if c.apiKey == "" {
		base.State = StateNoKey
		return base
	}
	if cached, ok := c.cached(r, checkedAt); ok {
		return cached
	}
	if cached, ok := c.cachedFailure(r, checkedAt); ok {
		return cached
	}
	fail := func() Result {
		c.rememberFailure(base)
		return base
	}

	endpoint, err := url.Parse(c.baseURL)
	if err != nil {
		return fail()
	}
	q := endpoint.Query()
	q.Set("range", string(r))
	q.Set("scope", "self")
	endpoint.RawQuery = q.Encode()

	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return fail()
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("User-Agent", "reet.sh")
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return fail()
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
		if err != nil || len(body) > maxResponseBytes {
			return fail()
		}
		result, ok := parse(body, r, checkedAt)
		if !ok {
			return fail()
		}
		c.store(result)
		return result
	case http.StatusUnauthorized, http.StatusForbidden:
		base.State = StateUnauthorised
	case http.StatusTooManyRequests:
		base.State = StateRateLimited
		if seconds, err := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After"))); err == nil && seconds > 0 {
			base.RetryAfter = seconds
		}
	}
	return fail()
}

func (c *Client) cached(r Range, now time.Time) (Result, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	result, ok := c.success[r]
	if !ok || now.Sub(result.CheckedAt) >= cacheTTL {
		return Result{}, false
	}
	return result, true
}

func (c *Client) cachedFailure(r Range, now time.Time) (Result, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.failure[r]
	if !ok || !now.Before(entry.expiry) {
		return Result{}, false
	}
	return entry.result, true
}

// rememberFailure keeps the provider's state for failureTTL, or longer when a
// rate limit names a positive Retry-After.
func (c *Client) rememberFailure(result Result) {
	ttl := failureTTL
	if retry := time.Duration(result.RetryAfter) * time.Second; retry > ttl {
		ttl = retry
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.failure[result.Range] = failureEntry{result: result, expiry: result.CheckedAt.Add(ttl)}
}

func (c *Client) store(result Result) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.success[result.Range] = result
	delete(c.failure, result.Range)
}

type providerTotals struct {
	RequestCount      *int64   `json:"request_count"`
	UsageUSD          *float64 `json:"usage_usd"`
	InputTokens       *int64   `json:"input_tokens"`
	CachedInputTokens *int64   `json:"cached_input_tokens"`
	OutputTokens      *int64   `json:"output_tokens"`
}

type providerResponse struct {
	Range  string          `json:"range"`
	Scope  string          `json:"scope"`
	From   string          `json:"from"`
	Until  string          `json:"until"`
	Totals *providerTotals `json:"totals"`
}

// parse validates the documented shape. Anything surprising is unavailable
// rather than a guessed figure.
func parse(body []byte, want Range, checkedAt time.Time) (Result, bool) {
	var p providerResponse
	if err := json.Unmarshal(body, &p); err != nil {
		return Result{}, false
	}
	got, ok := ParseRange(p.Range)
	if !ok || got != want || p.Scope != "self" {
		return Result{}, false
	}
	from, err := time.Parse(time.RFC3339, p.From)
	if err != nil {
		return Result{}, false
	}
	until, err := time.Parse(time.RFC3339, p.Until)
	if err != nil {
		return Result{}, false
	}
	if p.Totals == nil || p.Totals.RequestCount == nil || *p.Totals.RequestCount < 0 {
		return Result{}, false
	}
	totals := &Totals{RequestCount: *p.Totals.RequestCount}
	if v := p.Totals.UsageUSD; v != nil {
		if *v < 0 {
			return Result{}, false
		}
		totals.UsageUSD = v
	}
	for _, field := range []struct {
		value *int64
		dst   **int64
	}{
		{p.Totals.InputTokens, &totals.InputTokens},
		{p.Totals.CachedInputTokens, &totals.CachedInputTokens},
		{p.Totals.OutputTokens, &totals.OutputTokens},
	} {
		if field.value == nil {
			continue
		}
		if *field.value < 0 {
			return Result{}, false
		}
		*field.dst = field.value
	}
	return Result{State: StateOK, Range: want, CheckedAt: checkedAt, From: from, Until: until, Totals: totals}, true
}
