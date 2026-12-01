package api

import (
	"context"
	"net/http"
	"time"

	"github.com/eyupio/reet.sh/internal/ollamacloud"
)

// Ollama Cloud usage is the instance account's own provider total, read by the
// controller. The key lives in the adapter; this handler never sees it. The
// same access as the Usage page applies: any account session that is not a
// viewer reads the shared instance figure.

type ollamaUsageReader interface {
	Usage(ctx context.Context, r ollamacloud.Range) ollamacloud.Result
	Balance(ctx context.Context) ollamacloud.BalanceResult
}

func (s *server) registerOllamaUsageRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v2/ollama/usage", s.terminalAccess(s.sameOriginRead(s.ollamaUsage), true))
	mux.HandleFunc("GET /api/v2/ollama/balance", s.terminalAccess(s.sameOriginRead(s.ollamaBalance), true))
}

func (s *server) ollamaBalance(w http.ResponseWriter, r *http.Request) {
	if s.ollama == nil {
		writeJSON(w, http.StatusOK, ollamacloud.BalanceResult{State: ollamacloud.StateNoKey, CheckedAt: time.Now().UnixMilli()})
		return
	}
	writeJSON(w, http.StatusOK, s.ollama.Balance(r.Context()))
}

type ollamaUsageTotals struct {
	RequestCount      int64    `json:"requestCount"`
	UsageUSD          *float64 `json:"usageUsd,omitempty"`
	InputTokens       *int64   `json:"inputTokens,omitempty"`
	CachedInputTokens *int64   `json:"cachedInputTokens,omitempty"`
	OutputTokens      *int64   `json:"outputTokens,omitempty"`
}

type ollamaUsageAnswer struct {
	State      string             `json:"state"`
	Range      string             `json:"range"`
	CheckedAt  int64              `json:"checkedAt"`
	Sentence   string             `json:"sentence"`
	From       string             `json:"from,omitempty"`
	Until      string             `json:"until,omitempty"`
	Totals     *ollamaUsageTotals `json:"totals,omitempty"`
	RetryAfter int                `json:"retryAfter,omitempty"`
}

func (s *server) ollamaUsage(w http.ResponseWriter, r *http.Request) {
	rng, ok := ollamacloud.ParseRange(r.URL.Query().Get("range"))
	if !ok {
		rng = ollamacloud.Range24h
	}
	if s.ollama == nil {
		writeJSON(w, http.StatusOK, ollamaNoKeyAnswer(rng))
		return
	}
	result := s.ollama.Usage(r.Context(), rng)
	answer := ollamaUsageAnswer{
		State:     string(result.State),
		Range:     string(result.Range),
		CheckedAt: result.CheckedAt.UnixMilli(),
		Sentence:  ollamaSentence(result),
	}
	if result.State == ollamacloud.StateOK && result.Totals != nil {
		answer.From = result.From.UTC().Format(time.RFC3339)
		answer.Until = result.Until.UTC().Format(time.RFC3339)
		answer.Totals = &ollamaUsageTotals{
			RequestCount:      result.Totals.RequestCount,
			UsageUSD:          result.Totals.UsageUSD,
			InputTokens:       result.Totals.InputTokens,
			CachedInputTokens: result.Totals.CachedInputTokens,
			OutputTokens:      result.Totals.OutputTokens,
		}
	}
	if result.State == ollamacloud.StateRateLimited && result.RetryAfter > 0 {
		answer.RetryAfter = result.RetryAfter
	}
	writeJSON(w, http.StatusOK, answer)
}

func ollamaNoKeyAnswer(r ollamacloud.Range) ollamaUsageAnswer {
	return ollamaUsageAnswer{
		State:     string(ollamacloud.StateNoKey),
		Range:     string(r),
		CheckedAt: time.Now().UnixMilli(),
		Sentence:  ollamaSentence(ollamacloud.Result{State: ollamacloud.StateNoKey}),
	}
}

func ollamaSentence(result ollamacloud.Result) string {
	switch result.State {
	case ollamacloud.StateOK:
		if result.Totals != nil && result.Totals.RequestCount == 0 {
			return "Ollama Cloud reported no requests in this window."
		}
		return "These are Ollama Cloud's own totals for this window."
	case ollamacloud.StateNoKey:
		return "Ollama Cloud usage is not configured; set OLLAMA_API_KEY on the reet server."
	case ollamacloud.StateUnauthorised:
		return "Ollama Cloud refused the request; check that OLLAMA_API_KEY is valid and that ollama.com is reachable."
	case ollamacloud.StateRateLimited:
		return "Ollama Cloud asked reet to slow down."
	}
	return "Ollama Cloud usage could not be read just now; reet shows no figures rather than guessing."
}
