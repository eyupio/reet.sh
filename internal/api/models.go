package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// Model lists read from the machine and cached per account, machine and tool.
// A read is never allowed to block a launch: there is no launch path here.

const (
	modelsRefreshLimit  = 6
	modelsRefreshWindow = time.Minute
	// modelsFreshFor is how long a listed answer is served before a page view reads the machine again.
	modelsFreshFor = 24 * time.Hour
	// modelsRetryAfter is how long a failed read is served before a page view tries again: a listing that
	// times out would otherwise hold up every one.
	modelsRetryAfter = 5 * time.Minute
)

const (
	sentenceModelsUpdate      = "Update reet on that machine to read its models."
	sentenceModelsOff         = "Models are switched off on that machine."
	sentenceModelsBusy        = "That machine is already reading its models. Try again in a moment."
	sentenceModelsUnsupported = "reet can’t read this agent’s models; showing suggestions."
	sentenceModelsFailed      = "That machine couldn't read its models."
)

// errModelsUpdate means the capabilities we read were stale and the machine is
// an older connector after all; the answer is the update sentence, not a
// cached failure.
var errModelsUpdate = errors.New("machine needs an update to list models")

func (s *server) registerModelRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v2/machines/{agentId}/models", s.terminal(s.sameOriginRead(s.machineModels)))
	mux.HandleFunc("POST /api/v2/machines/{agentId}/models/refresh", s.terminal(s.machineModelsRefresh))
	mux.HandleFunc("GET /api/v2/models", s.terminal(s.sameOriginRead(s.modelsList)))
}

// modelLimits bounds person-pressed refreshes per account, machine and agent. Allow
// and Hit run under one lock, so concurrent requests cannot both take the
// last slot.
type modelLimits struct {
	mu      sync.Mutex
	refresh *auth.Limiter
}

func (l *modelLimits) take(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.refresh.Allow(key) {
		return false
	}
	l.refresh.Hit(key)
	return true
}

func (s *server) modelLimitState() *modelLimits {
	s.modelsOnce.Do(func() {
		s.modelsLimits = &modelLimits{refresh: auth.NewLimiter(modelsRefreshLimit, modelsRefreshWindow)}
	})
	return s.modelsLimits
}

type modelView struct {
	Tool      string                     `json:"tool"`
	State     string                     `json:"state"`
	Models    []terminalproto.ModelEntry `json:"models"`
	More      bool                       `json:"more"`
	Source    string                     `json:"source"`
	Version   string                     `json:"version"`
	FetchedAt *int64                     `json:"fetchedAt"`
	CheckedAt *int64                     `json:"checkedAt"`
	Reason    string                     `json:"reason"`
	Sentence  string                     `json:"sentence"`
}

type modelsListEntry struct {
	AgentID   string                     `json:"agentId"`
	Host      string                     `json:"host"`
	State     string                     `json:"state"`
	Models    []terminalproto.ModelEntry `json:"models"`
	More      bool                       `json:"more"`
	Source    string                     `json:"source"`
	Version   string                     `json:"version"`
	FetchedAt *int64                     `json:"fetchedAt"`
	CheckedAt *int64                     `json:"checkedAt"`
	Reason    string                     `json:"reason"`
	Sentence  string                     `json:"sentence"`
}

// modelsSource says where a list came from. A list read before models-detail-v1 keeps the old words, which is
// how modelsCurrent knows it has no names or efforts.
func modelsSource(tool string, detail bool) string {
	if !detail {
		return "opencode models"
	}
	return terminalproto.ToolName(tool) + "’s own list"
}

// modelsCurrent reports whether a cached row still answers for a machine that can be asked.
func modelsCurrent(row store.MachineModels, detail bool, now time.Time) bool {
	switch row.State {
	case store.MachineModelsListed:
		return now.Sub(time.UnixMilli(row.FetchedAt)) < modelsFreshFor && row.Source == modelsSource(row.Tool, detail)
	case store.MachineModelsFailed:
		// Signing in or installing the agent puts these right, and asking again costs the machine little.
		if row.Reason == terminalproto.ModelsSignedOut || row.Reason == terminalproto.ModelsNotInstalled {
			return false
		}
		return now.Sub(time.UnixMilli(row.CheckedAt)) < modelsRetryAfter
	}
	// "unsupported" and "off" may be from before the machine's reet or its switch changed.
	return false
}

func modelsSentence(tool, state string, reason terminalproto.ModelsReason, host string) string {
	switch state {
	case "update":
		return sentenceModelsUpdate
	case "offline":
		return sentenceMachineOffline
	case "busy":
		return sentenceModelsBusy
	case store.MachineModelsOff:
		return sentenceModelsOff
	case store.MachineModelsUnsupported:
		return sentenceModelsUnsupported
	case store.MachineModelsListed:
		if host != "" {
			return "Models read from " + host + "."
		}
		return "Models read from that machine."
	}
	switch reason {
	case terminalproto.ModelsTimedOut:
		return sentenceMachineTimeout
	case terminalproto.ModelsConflict:
		return sentenceModelsBusy
	case terminalproto.ModelsSignedOut:
		return "Sign in to " + terminalproto.ToolName(tool) + " on that machine to read its models."
	}
	return sentenceModelsFailed
}

func machineModelsView(row store.MachineModels, host string) modelView {
	models := row.Models
	if models == nil {
		models = []terminalproto.ModelEntry{}
	}
	v := modelView{
		Tool: row.Tool, State: row.State, Models: models, More: row.More,
		Source: row.Source, Version: row.AgentVersion, Reason: string(row.Reason),
		Sentence: modelsSentence(row.Tool, row.State, row.Reason, host),
	}
	if row.FetchedAt != 0 {
		at := row.FetchedAt
		v.FetchedAt = &at
	}
	if row.CheckedAt != 0 {
		at := row.CheckedAt
		v.CheckedAt = &at
	}
	return v
}

func machineModelsStatus(tool, state string, reason terminalproto.ModelsReason, host string) modelView {
	return machineModelsView(store.MachineModels{Tool: tool, State: state, Reason: reason}, host)
}

// cachedModelsStatus overlays a connectivity or capability state on the last
// good cached row, so an offline/off/update machine still shows its age and
// list instead of an empty answer.
func (s *server) cachedModelsStatus(uid int64, agent, tool, state string, reason terminalproto.ModelsReason, host string) modelView {
	if row, ok, err := s.st.MachineModelsFor(uid, agent, tool); err == nil && ok {
		row.State, row.Reason = state, reason
		return machineModelsView(row, host)
	}
	return machineModelsStatus(tool, state, reason, host)
}

func modelsListEntryFor(row store.MachineModels, host string) modelsListEntry {
	v := machineModelsView(row, host)
	return modelsListEntry{
		AgentID: row.AgentID, Host: host, State: v.State, Models: v.Models, More: v.More,
		Source: v.Source, Version: v.Version, FetchedAt: v.FetchedAt, CheckedAt: v.CheckedAt,
		Reason: v.Reason, Sentence: v.Sentence,
	}
}

func modelsQuery(r *http.Request) (string, bool) {
	q, ok := machineQuery(r, "tool")
	if !ok {
		return "", false
	}
	tool := q.Get("tool")
	return tool, terminalproto.ValidToolV2(tool)
}

func machineModelsRow(tool string, detail bool, result terminalproto.ModelsResult, now int64) store.MachineModels {
	row := store.MachineModels{Tool: tool, Reason: result.Reason, CheckedAt: now}
	switch result.Reason {
	case "":
		row.State = store.MachineModelsListed
		row.Models = result.Models
		row.More = result.More
		row.Source = modelsSource(tool, detail)
		row.AgentVersion = result.Version
		row.FetchedAt = now
	case terminalproto.ModelsOff:
		row.State = store.MachineModelsOff
	case terminalproto.ModelsUnsupported:
		row.State = store.MachineModelsUnsupported
	default:
		row.State = store.MachineModelsFailed
	}
	return row
}

// readMachineModels makes one bounded read and records its outcome. A listed
// answer replaces the cache; any other answer keeps the last good list. The
// row is read back so the caller reports what was actually stored. "Busy" says
// nothing about the list, so it is answered and not recorded.
func (s *server) readMachineModels(ctx context.Context, uid int64, agent, tool string, detail, refresh bool) (store.MachineModels, error) {
	callCtx, cancel := context.WithTimeout(ctx, terminalbroker.ModelsCallTimeout)
	defer cancel()
	var result terminalproto.ModelsResult
	var err error
	if refresh {
		result, err = s.terminals.ModelsRefresh(callCtx, uid, agent, tool)
	} else {
		result, err = s.terminals.Models(callCtx, uid, agent, tool)
	}
	now := time.Now().UnixMilli()
	var row store.MachineModels
	if errors.Is(err, context.Canceled) {
		// The browser went away; do not turn its request into a failed cache.
		return store.MachineModels{}, err
	}
	if err != nil {
		switch {
		case errors.Is(err, terminalbroker.ErrModelsUnsupported):
			return store.MachineModels{}, errModelsUpdate
		case errors.Is(err, terminalbroker.ErrOffline):
			return store.MachineModels{}, err
		case errors.Is(err, terminalbroker.ErrModelsOff):
			row = store.MachineModels{Tool: tool, State: store.MachineModelsOff, Reason: terminalproto.ModelsOff, CheckedAt: now}
		case errors.Is(err, terminalbroker.ErrMachineTimeout), errors.Is(err, context.DeadlineExceeded):
			row = store.MachineModels{Tool: tool, State: store.MachineModelsFailed, Reason: terminalproto.ModelsTimedOut, CheckedAt: now}
		case errors.Is(err, terminalbroker.ErrConflict):
			row = store.MachineModels{Tool: tool, State: store.MachineModelsFailed, Reason: terminalproto.ModelsConflict, CheckedAt: now}
		default:
			row = store.MachineModels{Tool: tool, State: store.MachineModelsFailed, CheckedAt: now}
		}
	} else {
		row = machineModelsRow(tool, detail, result, now)
	}
	row.AgentID = agent
	if row.Reason == terminalproto.ModelsConflict {
		return row, nil
	}
	if err := s.st.UpsertMachineModelsFor(uid, row); err != nil {
		return store.MachineModels{}, err
	}
	stored, ok, err := s.st.MachineModelsFor(uid, agent, tool)
	if err != nil {
		return store.MachineModels{}, err
	}
	if !ok {
		return row, nil
	}
	return stored, nil
}

// currentMachineModels answers from kept, the cached row if found, while it is
// current. Otherwise a machine that can be asked is read once, synchronously.
// One that cannot, or is busy, answers with its last good list where it has
// one, and else with why there is none, which is not stored.
func (s *server) currentMachineModels(ctx context.Context, uid int64, agent, tool string, kept store.MachineModels, found bool) (store.MachineModels, error) {
	without := func(state string, reason terminalproto.ModelsReason) store.MachineModels {
		if found && (kept.State == store.MachineModelsListed || len(kept.Models) > 0) {
			return kept
		}
		return store.MachineModels{AgentID: agent, Tool: tool, State: state, Reason: reason}
	}
	caps, err := s.st.RemoteCapabilitiesFor(uid, agent)
	if errors.Is(err, store.ErrRemoteNotFound) {
		return without("update", ""), nil
	}
	if err != nil {
		return store.MachineModels{}, err
	}
	detail := caps.Capabilities.ModelsDetail
	switch {
	case caps.Capabilities.ModelsOff:
		return without(store.MachineModelsOff, terminalproto.ModelsOff), nil
	case !caps.Capabilities.ListsModels(tool):
		return without("update", ""), nil
	case found && modelsCurrent(kept, detail, time.Now()):
		return kept, nil
	case !s.terminals.Ready(uid, agent):
		return without("offline", ""), nil
	}
	// Shared: a page that opens while the machine's lists are filled waits for that read, and is not told it is busy.
	// The read is the server's own, so one caller that goes away does not end it for the others.
	read := s.modelReads.DoChan(modelsKey(uid, agent, tool), func() (any, error) {
		return s.readMachineModels(s.baseContext(), uid, agent, tool, detail, false)
	})
	var row store.MachineModels
	select {
	case <-ctx.Done():
		return store.MachineModels{}, ctx.Err()
	case done := <-read:
		row, err = done.Val.(store.MachineModels), done.Err
	}
	switch {
	case errors.Is(err, errModelsUpdate):
		return without("update", ""), nil
	case errors.Is(err, terminalbroker.ErrOffline):
		return without("offline", ""), nil
	case err != nil:
		return store.MachineModels{}, err
	case row.Reason == terminalproto.ModelsConflict:
		return without(row.State, row.Reason), nil
	}
	return row, nil
}

func modelsKey(uid int64, agent, tool string) string {
	return strconv.FormatInt(uid, 10) + "/" + agent + "/" + tool
}

// kickModels reads, in the background, the lists of a connected machine's agents that are missing or old, one after
// another. It runs when a machine connects and when an agent asks over MCP or the API what the machine can run: neither
// opens a page, which is what else reads them. Unlike a page view it leaves any answer without a list alone for
// modelsRetryAfter, so an agent that asks often does not start a signed-out agent each time.
func (s *server) kickModels(uid int64, agent string) {
	// The lock Close cancels under, so workers is never added to once it is waited for.
	s.skillCopyMu.Lock()
	defer s.skillCopyMu.Unlock()
	if s.ctx == nil || s.ctx.Err() != nil || s.st.Fenced() || !s.terminals.Ready(uid, agent) {
		return
	}
	s.workers.Add(1)
	go func() {
		defer s.workers.Done()
		ran := false
		fill := func() (any, error) {
			ran = true
			s.fillModels(uid, agent)
			return nil, nil
		}
		key := modelsKey(uid, agent, "")
		_, _, _ = s.modelReads.Do(key, fill)
		if !ran {
			// It joined a fill that began before this call, and what the machine has may have changed since.
			_, _, _ = s.modelReads.Do(key, fill)
		}
	}()
}

func (s *server) fillModels(uid int64, agent string) {
	caps, err := s.st.RemoteCapabilitiesFor(uid, agent)
	if err != nil {
		return
	}
	for _, tool := range terminalproto.LaunchTools() {
		if s.ctx.Err() != nil {
			return
		}
		if !slices.Contains(caps.Capabilities.Tools, tool) || !caps.Capabilities.ListsModels(tool) {
			continue
		}
		row, found, err := s.st.MachineModelsFor(uid, agent, tool)
		tried := found && row.State != store.MachineModelsListed && time.Since(time.UnixMilli(row.CheckedAt)) < modelsRetryAfter
		if err != nil || tried {
			continue
		}
		// What it could not read is stored as such, or is asked for again by the next page or connection.
		// The read itself ends with the server; waiting for it here keeps its answer from being stored after Close.
		_, _ = s.currentMachineModels(context.Background(), uid, agent, tool, row, found)
	}
}

// machineModels serves the cache while it is current, and otherwise asks a
// machine that can be asked.
func (s *server) machineModels(w http.ResponseWriter, r *http.Request) {
	tool, ok := modelsQuery(r)
	agent := r.PathValue("agentId")
	if !ok || !terminalproto.ValidID(agent) {
		terminalError(w, terminalproto.ErrInvalid)
		return
	}
	uid := s.uid(r)
	host := s.machineHost(uid, agent)
	if host == "" {
		// Another account's id is answered as an offline machine.
		writeJSON(w, http.StatusOK, machineModelsStatus(tool, "offline", "", host))
		return
	}
	row, found, err := s.st.MachineModelsFor(uid, agent, tool)
	if err != nil {
		terminalError(w, err)
		return
	}
	row, err = s.currentMachineModels(r.Context(), uid, agent, tool, row, found)
	if err != nil {
		terminalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, machineModelsView(row, host))
}

// machineModelsRefresh is the person-pressed read. It is rate limited per
// account, machine and agent, and is the only path that audits.
func (s *server) machineModelsRefresh(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Tool string `json:"tool"`
	}
	if !terminalJSON(w, r, &in) {
		return
	}
	agent := r.PathValue("agentId")
	if !terminalproto.ValidID(agent) || !terminalproto.ValidToolV2(in.Tool) {
		terminalError(w, terminalproto.ErrInvalid)
		return
	}
	uid := s.uid(r)
	host := s.machineHost(uid, agent)
	if host == "" {
		writeJSON(w, http.StatusOK, machineModelsStatus(in.Tool, "offline", "", host))
		return
	}
	caps, err := s.st.RemoteCapabilitiesFor(uid, agent)
	if errors.Is(err, store.ErrRemoteNotFound) {
		writeJSON(w, http.StatusOK, s.cachedModelsStatus(uid, agent, in.Tool, "update", "", host))
		return
	}
	if err != nil {
		terminalError(w, err)
		return
	}
	switch {
	case caps.Capabilities.ModelsOff:
		writeJSON(w, http.StatusOK, s.cachedModelsStatus(uid, agent, in.Tool, "off", terminalproto.ModelsOff, host))
		return
	case !caps.Capabilities.ListsModels(in.Tool):
		writeJSON(w, http.StatusOK, s.cachedModelsStatus(uid, agent, in.Tool, "update", "", host))
		return
	case !s.terminals.Ready(uid, agent):
		writeJSON(w, http.StatusOK, s.cachedModelsStatus(uid, agent, in.Tool, "offline", "", host))
		return
	}
	if !s.modelLimitState().take(modelsKey(uid, agent, in.Tool)) {
		writeErrCode(w, http.StatusTooManyRequests, "models_rate_limited", "", sentenceSlowDown, "")
		return
	}
	row, err := s.readMachineModels(r.Context(), uid, agent, in.Tool, caps.Capabilities.ModelsDetail, true)
	switch {
	case errors.Is(err, errModelsUpdate):
		writeJSON(w, http.StatusOK, machineModelsStatus(in.Tool, "update", "", host))
		return
	case errors.Is(err, terminalbroker.ErrOffline):
		writeJSON(w, http.StatusOK, machineModelsStatus(in.Tool, "offline", "", host))
		return
	case err != nil:
		terminalError(w, err)
		return
	}
	count := 0
	if row.State == store.MachineModelsListed {
		count = len(row.Models)
	}
	s.event(uid, eventSource(r), "machine-models-read", "", map[string]any{
		"machine": agent, "tool": in.Tool, "state": row.State, "count": count,
	})
	if row.State == store.MachineModelsFailed && row.Reason == terminalproto.ModelsConflict {
		writeErrCode(w, http.StatusConflict, "models_busy", "", sentenceModelsBusy, "")
		return
	}
	writeJSON(w, http.StatusOK, machineModelsView(row, host))
}

// modelsList reports every machine's list for one agent, as machineModels does
// for one machine. The machines are read side by side, so the answer waits for
// the slowest (at most terminalbroker.ModelsCallTimeout), and one that cannot
// be read leaves the others' lists whole. Unknown hosts are omitted, so no
// other account's row can appear.
func (s *server) modelsList(w http.ResponseWriter, r *http.Request) {
	tool, ok := modelsQuery(r)
	if !ok {
		terminalError(w, terminalproto.ErrInvalid)
		return
	}
	uid := s.uid(r)
	rows, err := s.st.MachineModelsAllFor(uid, tool)
	if err != nil {
		terminalError(w, err)
		return
	}
	agents, err := s.st.SyncAgentsFor(uid)
	if err != nil {
		terminalError(w, err)
		return
	}
	cached := make(map[string]store.MachineModels, len(rows))
	for _, row := range rows {
		cached[row.AgentID] = row
	}
	out := make([]modelsListEntry, len(agents))
	var wg sync.WaitGroup
	for i, a := range agents {
		wg.Go(func() {
			kept, found := cached[a.ID]
			row, err := s.currentMachineModels(r.Context(), uid, a.ID, tool, kept, found)
			if err != nil {
				if row = kept; !found {
					row = store.MachineModels{AgentID: a.ID, Tool: tool, State: store.MachineModelsFailed}
				}
			}
			out[i] = modelsListEntryFor(row, a.Host)
		})
	}
	wg.Wait()
	writeJSON(w, http.StatusOK, map[string]any{"machines": out})
}
