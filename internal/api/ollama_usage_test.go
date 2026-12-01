package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/ollamacloud"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/store/storetest"
)

type fakeOllama struct {
	result       ollamacloud.Result
	ranges       []ollamacloud.Range
	balance      ollamacloud.BalanceResult
	balanceCalls int
}

func (f *fakeOllama) Balance(context.Context) ollamacloud.BalanceResult {
	f.balanceCalls++
	return f.balance
}

func (f *fakeOllama) Usage(_ context.Context, r ollamacloud.Range) ollamacloud.Result {
	f.ranges = append(f.ranges, r)
	out := f.result
	out.Range = r
	return out
}

func ollamaFixture(t *testing.T, reader ollamaUsageReader) (*Server, *store.Store, int64, string) {
	t.Helper()
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	uid, _ := st.DefaultOwner()
	srv := New(st, deadFetcher(t), "", WithAuthMode(AuthAccounts), WithPublicURL("https://reet.example"))
	srv.s.ollama = reader
	t.Cleanup(func() { srv.Close(); st.Close() })
	return srv, st, uid, terminalLogin(t, st, uid)
}

func ollamaDo(t *testing.T, srv *Server, cookie, path string) (int, map[string]any, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Origin", "https://reet.example")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out, rec.Body.String()
}

func TestOllamaUsageMapsTheProviderAnswer(t *testing.T) {
	usd, input, cached, output := 0.0142, int64(90000), int64(30000), int64(12000)
	reader := &fakeOllama{result: ollamacloud.Result{
		State: ollamacloud.StateOK, CheckedAt: time.UnixMilli(1_700_000_000_000),
		From: time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC), Until: time.Date(2026, 11, 28, 0, 30, 0, 0, time.UTC),
		Totals: &ollamacloud.Totals{RequestCount: 12, UsageUSD: &usd, InputTokens: &input, CachedInputTokens: &cached, OutputTokens: &output},
	}}
	srv, _, _, cookie := ollamaFixture(t, reader)
	code, out, body := ollamaDo(t, srv, cookie, "/api/v2/ollama/usage?range=7d")
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	if out["state"] != "ok" || out["range"] != "7d" || out["checkedAt"] != float64(1_700_000_000_000) || out["sentence"] != "These are Ollama Cloud's own totals for this window." {
		t.Fatalf("answer %s", body)
	}
	if out["from"] != "2026-11-27T00:00:00Z" || out["until"] != "2026-11-28T00:30:00Z" {
		t.Fatalf("window %s", body)
	}
	totals, _ := out["totals"].(map[string]any)
	want := map[string]any{"requestCount": float64(12), "usageUsd": 0.0142, "inputTokens": float64(90000), "cachedInputTokens": float64(30000), "outputTokens": float64(12000)}
	for key, value := range want {
		if totals[key] != value {
			t.Fatalf("totals %s = %v, want %v (%s)", key, totals[key], value, body)
		}
	}
	if len(reader.ranges) != 1 || reader.ranges[0] != ollamacloud.Range7d {
		t.Fatalf("ranges %v", reader.ranges)
	}
}

func TestOllamaUsageKeepsMissingFieldsOutAndReportsZeroRequests(t *testing.T) {
	reader := &fakeOllama{result: ollamacloud.Result{
		State: ollamacloud.StateOK, CheckedAt: time.UnixMilli(1_700_000_000_000),
		From: time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC), Until: time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC),
		Totals: &ollamacloud.Totals{RequestCount: 0},
	}}
	srv, _, _, cookie := ollamaFixture(t, reader)
	code, out, body := ollamaDo(t, srv, cookie, "/api/v2/ollama/usage?range=24h")
	if code != http.StatusOK || out["sentence"] != "Ollama Cloud reported no requests in this window." {
		t.Fatalf("%d %s", code, body)
	}
	totals, _ := out["totals"].(map[string]any)
	if totals["requestCount"] != float64(0) {
		t.Fatalf("request count: %s", body)
	}
	for _, key := range []string{"usageUsd", "inputTokens", "cachedInputTokens", "outputTokens"} {
		if _, present := totals[key]; present {
			t.Fatalf("missing %s was invented: %s", key, body)
		}
	}
}

func TestOllamaUsageMapsEveryFailureState(t *testing.T) {
	for _, tc := range []struct {
		name     string
		result   ollamacloud.Result
		state    string
		retry    any
		sentence string
	}{
		{"no key", ollamacloud.Result{State: ollamacloud.StateNoKey}, "no_key", nil, "Ollama Cloud usage is not configured; set OLLAMA_API_KEY on the reet server."},
		{"unauthorised", ollamacloud.Result{State: ollamacloud.StateUnauthorised}, "unauthorised", nil, "Ollama Cloud refused the request; check that OLLAMA_API_KEY is valid and that ollama.com is reachable."},
		{"rate limited", ollamacloud.Result{State: ollamacloud.StateRateLimited, RetryAfter: 15}, "rate_limited", float64(15), "Ollama Cloud asked reet to slow down."},
		{"rate limited no retry", ollamacloud.Result{State: ollamacloud.StateRateLimited}, "rate_limited", nil, "Ollama Cloud asked reet to slow down."},
		{"unavailable", ollamacloud.Result{State: ollamacloud.StateUnavailable}, "unavailable", nil, "Ollama Cloud usage could not be read just now; reet shows no figures rather than guessing."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.result.CheckedAt = time.UnixMilli(1_700_000_000_000)
			srv, _, _, cookie := ollamaFixture(t, &fakeOllama{result: tc.result})
			code, out, body := ollamaDo(t, srv, cookie, "/api/v2/ollama/usage?range=30d")
			if code != http.StatusOK || out["state"] != tc.state || out["range"] != "30d" || out["sentence"] != tc.sentence {
				t.Fatalf("%d %s", code, body)
			}
			if out["retryAfter"] != tc.retry {
				t.Fatalf("retryAfter %v, want %v (%s)", out["retryAfter"], tc.retry, body)
			}
			if _, present := out["totals"]; present {
				t.Fatalf("failure carried totals: %s", body)
			}
			if strings.Contains(body, "ollama-secret") {
				t.Fatalf("key leaked: %s", body)
			}
		})
	}
}

func TestOllamaUsageWithoutAReaderSaysNoKeyWithoutARequest(t *testing.T) {
	srv, _, _, cookie := ollamaFixture(t, nil)
	code, out, body := ollamaDo(t, srv, cookie, "/api/v2/ollama/usage?range=24h")
	if code != http.StatusOK || out["state"] != "no_key" || out["range"] != "24h" {
		t.Fatalf("%d %s", code, body)
	}
	if _, present := out["totals"]; present {
		t.Fatalf("no-key answer carried totals: %s", body)
	}
}

func TestOllamaUsageDefaultsAnUnknownRangeTo24h(t *testing.T) {
	reader := &fakeOllama{result: ollamacloud.Result{State: ollamacloud.StateUnavailable, CheckedAt: time.UnixMilli(1)}}
	srv, _, _, cookie := ollamaFixture(t, reader)
	for _, path := range []string{"/api/v2/ollama/usage", "/api/v2/ollama/usage?range=1y"} {
		code, out, body := ollamaDo(t, srv, cookie, path)
		if code != http.StatusOK || out["range"] != "24h" {
			t.Fatalf("%s: %d %s", path, code, body)
		}
	}
	if len(reader.ranges) != 2 || reader.ranges[0] != ollamacloud.Range24h || reader.ranges[1] != ollamacloud.Range24h {
		t.Fatalf("ranges %v", reader.ranges)
	}
}

func TestOllamaBalanceNeedsANonViewerAndReadsNoHistory(t *testing.T) {
	reader := &fakeOllama{balance: ollamacloud.BalanceResult{State: ollamacloud.StateOK,
		Credits: &ollamacloud.Balance{PurchasedUSD: 25, Weekly: &ollamacloud.BalanceWindow{RemainingPercent: 40, ResetsAt: "2026-12-05T18:00:00Z"}}}}
	srv, st, _, cookie := ollamaFixture(t, reader)
	const path = "/api/v2/ollama/balance"
	if code, _, body := ollamaDo(t, srv, "", path); code != http.StatusUnauthorized {
		t.Fatalf("anonymous balance: %d %s", code, body)
	}
	viewer, err := st.CreateUser("ollama-balance-viewer@example.test", "Viewer", "viewer", auth.HashToken("unused"))
	if err != nil {
		t.Fatal(err)
	}
	if code, _, body := ollamaDo(t, srv, terminalLogin(t, st, viewer.ID), path); code != http.StatusForbidden || reader.balanceCalls != 0 {
		t.Fatalf("viewer balance: %d %s", code, body)
	}
	code, out, body := ollamaDo(t, srv, cookie, path)
	credits, _ := out["credits"].(map[string]any)
	if code != http.StatusOK || credits["purchasedUsd"] != float64(25) || reader.balanceCalls != 1 || len(reader.ranges) != 0 {
		t.Fatalf("plan balance: %d %s", code, body)
	}
}

func TestOllamaUsageNeedsANonViewerAccountSession(t *testing.T) {
	reader := &fakeOllama{result: ollamacloud.Result{State: ollamacloud.StateUnavailable, CheckedAt: time.UnixMilli(1)}}
	srv, st, _, cookie := ollamaFixture(t, reader)
	if code, _, body := ollamaDo(t, srv, "", "/api/v2/ollama/usage?range=24h"); code != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d %s", code, body)
	}
	viewer, err := st.CreateUser("ollama-viewer@example.test", "Viewer", "viewer", auth.HashToken("unused"))
	if err != nil {
		t.Fatal(err)
	}
	if code, _, body := ollamaDo(t, srv, terminalLogin(t, st, viewer.ID), "/api/v2/ollama/usage?range=24h"); code != http.StatusForbidden {
		t.Fatalf("viewer: %d %s", code, body)
	}
	// The owner still reads it.
	if code, _, body := ollamaDo(t, srv, cookie, "/api/v2/ollama/usage?range=24h"); code != http.StatusOK {
		t.Fatalf("owner: %d %s", code, body)
	}
}
