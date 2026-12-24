package ollamacloud

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const testKey = "ollama-secret-key-do-not-leak"

const usageBody = `{
  "range": "24h",
  "scope": "self",
  "granularity": "hour",
  "from": "2026-11-27T00:00:00Z",
  "until": "2026-11-28T00:30:00Z",
  "totals": {
    "request_count": 12,
    "usage_usd": 0.0142,
    "input_tokens": 90000,
    "cached_input_tokens": 30000,
    "output_tokens": 12000
  }
}`

func testClient(t *testing.T, handler http.HandlerFunc) (*Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	c := New(testKey)
	c.baseURL = srv.URL + "/api/usage"
	return c, srv
}

func TestUsageMapsTheDocumentedTotals(t *testing.T) {
	var calls atomic.Int32
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodGet || r.URL.Path != "/api/usage" {
			t.Errorf("%s %s", r.Method, r.URL)
		}
		if r.URL.Query().Get("range") != "24h" || r.URL.Query().Get("scope") != "self" {
			t.Errorf("query %s", r.URL.RawQuery)
		}
		if r.Header.Get("Authorization") != "Bearer "+testKey {
			t.Errorf("authorization %q", r.Header.Get("Authorization"))
		}
		if r.Header.Get("User-Agent") != "reet.sh" {
			t.Errorf("user agent %q", r.Header.Get("User-Agent"))
		}
		fmt.Fprint(w, usageBody)
	})
	c.now = func() time.Time { return time.UnixMilli(1_700_000_000_000) }
	got := c.Usage(context.Background(), Range24h)
	if got.State != StateOK || got.Range != Range24h || !got.CheckedAt.Equal(time.UnixMilli(1_700_000_000_000)) {
		t.Fatalf("result %+v", got)
	}
	if got.From.Format(time.RFC3339) != "2026-11-27T00:00:00Z" || got.Until.Format(time.RFC3339) != "2026-11-28T00:30:00Z" {
		t.Fatalf("window %v %v", got.From, got.Until)
	}
	if got.Totals == nil || got.Totals.RequestCount != 12 || got.Totals.UsageUSD == nil || *got.Totals.UsageUSD != 0.0142 || *got.Totals.InputTokens != 90000 || *got.Totals.CachedInputTokens != 30000 || *got.Totals.OutputTokens != 12000 {
		t.Fatalf("totals %+v", got.Totals)
	}
	if calls.Load() != 1 {
		t.Fatalf("calls %d", calls.Load())
	}
}

func TestUsageOmitsMissingOptionalFieldsButKeepsReportedZeros(t *testing.T) {
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"range":"7d","scope":"self","from":"2026-11-21T00:00:00Z","until":"2026-11-28T00:00:00Z","totals":{"request_count":0,"usage_usd":0,"input_tokens":0}}`)
	})
	got := c.Usage(context.Background(), Range7d)
	if got.State != StateOK || got.Totals == nil || got.Totals.RequestCount != 0 {
		t.Fatalf("result %+v", got)
	}
	if got.Totals.UsageUSD == nil || *got.Totals.UsageUSD != 0 || got.Totals.InputTokens == nil || *got.Totals.InputTokens != 0 {
		t.Fatalf("present zeros were dropped: %+v", got.Totals)
	}
	if got.Totals.CachedInputTokens != nil || got.Totals.OutputTokens != nil {
		t.Fatalf("missing fields were invented: %+v", got.Totals)
	}
}

func TestUsageNeverCallsWithABlankKey(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1) }))
	defer srv.Close()
	for _, key := range []string{"", "   ", "\t\n"} {
		c := New(key)
		c.baseURL = srv.URL
		got := c.Usage(context.Background(), Range24h)
		if got.State != StateNoKey {
			t.Fatalf("key %q: %+v", key, got)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("blank key made %d requests", calls.Load())
	}
}

func TestUsageMapsRefusalsAndRateLimits(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		header string
		state  State
		retry  int
	}{
		{"unauthorised", http.StatusUnauthorized, "", StateUnauthorised, 0},
		{"forbidden", http.StatusForbidden, "", StateUnauthorised, 0},
		{"rate limited", http.StatusTooManyRequests, "15", StateRateLimited, 15},
		{"rate limited without retry", http.StatusTooManyRequests, "", StateRateLimited, 0},
		{"rate limited with a date retry", http.StatusTooManyRequests, "Wed, 21 Oct 2026 07:28:00 GMT", StateRateLimited, 0},
		{"rate limited with a zero retry", http.StatusTooManyRequests, "0", StateRateLimited, 0},
		{"bad request", http.StatusBadRequest, "", StateUnavailable, 0},
		{"server error", http.StatusServiceUnavailable, "", StateUnavailable, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				if tc.header != "" {
					w.Header().Set("Retry-After", tc.header)
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, `{"error":"`+testKey+`"}`)
			})
			got := c.Usage(context.Background(), Range30d)
			if got.State != tc.state || got.RetryAfter != tc.retry || got.Range != Range30d {
				t.Fatalf("%+v", got)
			}
			if strings.Contains(fmt.Sprintf("%+v", got), testKey) {
				t.Fatalf("result leaked the key: %+v", got)
			}
		})
	}
}

func TestUsageTurnsMalformedOrUntrustedAnswersIntoUnavailable(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"malformed", `{"range":`},
		{"missing totals", `{"range":"24h","scope":"self","from":"2026-11-27T00:00:00Z","until":"2026-11-28T00:00:00Z"}`},
		{"missing request count", `{"range":"24h","scope":"self","from":"2026-11-27T00:00:00Z","until":"2026-11-28T00:00:00Z","totals":{"usage_usd":1}}`},
		{"wrong field type", `{"range":"24h","scope":"self","from":"2026-11-27T00:00:00Z","until":"2026-11-28T00:00:00Z","totals":{"request_count":"12"}}`},
		{"unknown range", `{"range":"1y","scope":"self","from":"2026-11-27T00:00:00Z","until":"2026-11-28T00:00:00Z","totals":{"request_count":1}}`},
		{"another range", `{"range":"7d","scope":"self","from":"2026-11-27T00:00:00Z","until":"2026-11-28T00:00:00Z","totals":{"request_count":1}}`},
		{"team scope", `{"range":"24h","scope":"team","from":"2026-11-27T00:00:00Z","until":"2026-11-28T00:00:00Z","totals":{"request_count":1}}`},
		{"bad from", `{"range":"24h","scope":"self","from":"yesterday","until":"2026-11-28T00:00:00Z","totals":{"request_count":1}}`},
		{"negative count", `{"range":"24h","scope":"self","from":"2026-11-27T00:00:00Z","until":"2026-11-28T00:00:00Z","totals":{"request_count":-1}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, tc.body) })
			if got := c.Usage(context.Background(), Range24h); got.State != StateUnavailable || got.Totals != nil {
				t.Fatalf("%+v", got)
			}
		})
	}
}

func TestUsageRefusesABodyOverOneMiB(t *testing.T) {
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"padding":"`+strings.Repeat("x", maxResponseBytes)+`"}`)
	})
	if got := c.Usage(context.Background(), Range24h); got.State != StateUnavailable {
		t.Fatalf("%+v", got)
	}
}

func TestUsageCachesSuccessesAndBrieflyCachesFailures(t *testing.T) {
	var calls atomic.Int32
	body := usageBody
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			fmt.Fprint(w, body)
		case 2:
			w.WriteHeader(http.StatusInternalServerError)
		default:
			fmt.Fprint(w, body)
		}
	})
	base := time.UnixMilli(1_700_000_000_000)
	c.now = func() time.Time { return base }
	first := c.Usage(context.Background(), Range24h)
	// Within the minute the cached success answers with its original check time.
	c.now = func() time.Time { return base.Add(30 * time.Second) }
	second := c.Usage(context.Background(), Range24h)
	if calls.Load() != 1 || !second.CheckedAt.Equal(first.CheckedAt) {
		t.Fatalf("calls %d, first %v, second %v", calls.Load(), first.CheckedAt, second.CheckedAt)
	}
	// After the minute it reads again; a failure is held for failureTTL.
	c.now = func() time.Time { return base.Add(61 * time.Second) }
	if got := c.Usage(context.Background(), Range24h); got.State != StateUnavailable {
		t.Fatalf("%+v", got)
	}
	c.now = func() time.Time { return base.Add(62 * time.Second) }
	if got := c.Usage(context.Background(), Range24h); got.State != StateUnavailable || calls.Load() != 2 {
		t.Fatalf("failure was not cached: calls %d, %+v", calls.Load(), got)
	}
	// Once the failure window passes it reads again and can recover.
	c.now = func() time.Time { return base.Add(61*time.Second + failureTTL) }
	if got := c.Usage(context.Background(), Range24h); got.State != StateOK || calls.Load() != 3 {
		t.Fatalf("calls %d, %+v", calls.Load(), got)
	}
}

// A reader who leaves before the provider answers has not seen it fail, so the next one asks. Our own limit, a reader's
// deadline and a broken connection are failures, and are kept for the failure window.
func TestUsageForgetsOnlyAReadItsReaderLeft(t *testing.T) {
	cases := []struct {
		name  string
		first func(t *testing.T, c *Client, srv *httptest.Server, asked <-chan struct{}) context.Context
		then  State
	}{
		{"the reader leaves", func(t *testing.T, _ *Client, _ *httptest.Server, asked <-chan struct{}) context.Context {
			ctx, cancel := context.WithCancel(t.Context())
			go func() { <-asked; cancel() }()
			return ctx
		}, StateOK},
		{"our own limit", func(t *testing.T, c *Client, _ *httptest.Server, _ <-chan struct{}) context.Context {
			c.http.Timeout = 20 * time.Millisecond
			return t.Context()
		}, StateUnavailable},
		{"the reader's deadline", func(t *testing.T, _ *Client, _ *httptest.Server, _ <-chan struct{}) context.Context {
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
			t.Cleanup(cancel)
			return ctx
		}, StateUnavailable},
		{"a broken connection", func(t *testing.T, _ *Client, srv *httptest.Server, asked <-chan struct{}) context.Context {
			go func() { <-asked; srv.CloseClientConnections() }()
			return t.Context()
		}, StateUnavailable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			asked := make(chan struct{})
			c, srv := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) == 1 {
					close(asked)
					<-r.Context().Done()
					return
				}
				fmt.Fprint(w, usageBody)
			})
			if got := c.Usage(tc.first(t, c, srv, asked), Range24h); got.State != StateUnavailable {
				t.Fatalf("first read: %+v", got)
			}
			if got := c.Usage(t.Context(), Range24h); got.State != tc.then {
				t.Fatalf("second read: %+v", got)
			}
		})
	}
}

func TestUsageHonoursALongRetryAfterOverTheShortFailureWindow(t *testing.T) {
	var calls atomic.Int32
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	base := time.UnixMilli(1_700_000_000_000)
	c.now = func() time.Time { return base }
	if got := c.Usage(context.Background(), Range24h); got.State != StateRateLimited || got.RetryAfter != 120 {
		t.Fatalf("%+v", got)
	}
	// Past failureTTL but inside the provider's Retry-After: still cached.
	c.now = func() time.Time { return base.Add(failureTTL + time.Second) }
	if got := c.Usage(context.Background(), Range24h); got.State != StateRateLimited || calls.Load() != 1 {
		t.Fatalf("calls %d, %+v", calls.Load(), got)
	}
	// Past Retry-After it asks again.
	c.now = func() time.Time { return base.Add(121 * time.Second) }
	c.Usage(context.Background(), Range24h)
	if calls.Load() != 2 {
		t.Fatalf("calls %d", calls.Load())
	}
}

func TestUsageCachesEachRangeSeparately(t *testing.T) {
	var calls atomic.Int32
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		query := r.URL.Query().Get("range")
		fmt.Fprintf(w, `{"range":%q,"scope":"self","from":"2026-11-27T00:00:00Z","until":"2026-11-28T00:00:00Z","totals":{"request_count":1}}`, query)
	})
	base := time.UnixMilli(1_700_000_000_000)
	c.now = func() time.Time { return base }
	c.Usage(context.Background(), Range24h)
	c.Usage(context.Background(), Range7d)
	c.Usage(context.Background(), Range24h)
	if calls.Load() != 2 {
		t.Fatalf("calls %d", calls.Load())
	}
}

func TestUsageDoesNotFollowRedirectsAndDoesNotLogTheKey(t *testing.T) {
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(previous) })
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
	})
	if got := c.Usage(context.Background(), Range24h); got.State != StateUnavailable {
		t.Fatalf("%+v", got)
	}
	if strings.Contains(logs.String(), testKey) {
		t.Fatalf("key was logged: %q", logs.String())
	}
}
