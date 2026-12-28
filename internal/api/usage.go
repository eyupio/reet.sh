package api

import (
	"errors"
	"net/http"
	"strconv"
	"time"
	_ "time/tzdata"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// The Usage page's read: what each agent reported using in a range the
// browser chooses (it knows the person's time zone, so it says where a day
// starts), the sessions behind those figures, and Gaffer's own replies. It
// reads only the controller's own record and asks no machine, so it answers
// while remote terminals are off, as the session list does. Like the session
// list it is for an account browser session that is not a viewer.

const (
	// usageMaxRange is the longest range a read may ask for: 30 days with
	// room for a time-zone change, and the 90 days events are kept.
	usageMaxRange = 92 * 24 * 60 * 60 * 1000
	// usageSessionsMax bounds the session list; the answer says when it was cut.
	usageSessionsMax = 200
)

func (s *server) registerUsageRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v2/usage", s.terminalAccess(s.sameOriginRead(s.usage), true))
	mux.HandleFunc("GET /api/v2/usage/factory", s.terminalAccess(s.sameOriginRead(s.usageFactory), true))
}

type usageAgent struct {
	Tool string `json:"tool"`
	Name string `json:"name"`
	// Reports is what reet can count for the agent: "chat" (it reports tokens
	// in a chat) or "terminal_only" (it has no chat here, and a terminal
	// reports nothing). An agent reet no longer starts that still has
	// figures in the range reports "retired".
	Reports string `json:"reports"`
	Input   int64  `json:"input"`
	Output  int64  `json:"output"`
	Cached  int64  `json:"cached"`
	// Thought is the reasoning tokens agents reported, apart from Output. Costs is what agents themselves
	// reported spending, one entry per currency. Both are left out when nothing was reported, so an agent
	// with neither has no key for the page to show.
	Thought       int64       `json:"thought,omitempty"`
	Costs         []usageCost `json:"costs,omitempty"`
	Sessions      int         `json:"sessions"`
	FactoryStages int         `json:"factoryStages"`
	FirstAt       int64       `json:"firstAt,omitempty"`
}

// usageCost is an amount in millionths of one currency. Currencies are never added to each other.
type usageCost struct {
	Currency string `json:"currency"`
	Micros   int64  `json:"micros"`
}

func usageCosts(in []store.UsageCost) []usageCost {
	var out []usageCost
	for _, c := range in {
		out = append(out, usageCost(c))
	}
	return out
}

type usageGaffer struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Input    int64  `json:"input"`
	Output   int64  `json:"output"`
	Replies  int    `json:"replies"`
}

type usageSession struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Tool        string  `json:"tool"`
	Model       string  `json:"model"`
	AgentID     string  `json:"agentId"`
	Host        string  `json:"host"`
	ProjectID   *string `json:"projectId"`
	Structured  bool    `json:"structured"`
	State       string  `json:"state"`
	Archived    bool    `json:"archived"`
	Factory     bool    `json:"factory"`
	Input       int64   `json:"input"`
	Output      int64   `json:"output"`
	Cached      int64   `json:"cached"`
	LastAt      int64   `json:"lastAt"`
	ContextUsed int64   `json:"contextUsed"`
	ContextSize int64   `json:"contextSize"`
}

type usageGroup struct {
	Key     string      `json:"key"`
	Name    string      `json:"name"`
	Input   int64       `json:"input"`
	Output  int64       `json:"output"`
	Cached  int64       `json:"cached"`
	Thought int64       `json:"thought,omitempty"`
	Costs   []usageCost `json:"costs,omitempty"`
	Turns   int64       `json:"turns"`
}

func usageGroups(in []store.UsageGroup) []usageGroup {
	out := make([]usageGroup, 0, len(in))
	for _, g := range in {
		out = append(out, usageGroup{Key: g.Key, Name: g.Name, Input: g.Input, Output: g.Output, Cached: g.Cached, Thought: g.Thought, Costs: usageCosts(g.Costs), Turns: g.Turns})
	}
	return out
}

func usageReports(tool string) string {
	switch {
	case terminalproto.ReviewedChatTool(tool):
		return "chat"
	case terminalproto.ValidToolV2(tool):
		return "terminal_only"
	}
	return "retired"
}

func (s *server) usage(w http.ResponseWriter, r *http.Request) {
	from, to, zone, ok := readUsageRange(w, r, false, "by")
	if !ok {
		return
	}
	by := "agent"
	if r.URL.Query().Has("by") {
		by = r.URL.Query().Get("by")
	}
	groups, err := s.st.UsageGroupsFor(s.uid(r), time.UnixMilli(from), time.UnixMilli(to), by)
	if errors.Is(err, terminalproto.ErrInvalid) {
		writeErr(w, http.StatusUnprocessableEntity, "usage can be grouped by agent, model, machine or project")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "usage could not be read")
		return
	}
	report, err := s.st.UsageFor(s.uid(r), from, to, usageSessionsMax)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "usage could not be read")
		return
	}
	totals := map[string]usageAgent{}
	for _, t := range report.Tools {
		totals[t.Tool] = usageAgent{Tool: t.Tool, Input: t.Input, Output: t.Output, Cached: t.Cached, Thought: t.Thought, Costs: usageCosts(t.Costs), Sessions: t.Sessions, FactoryStages: t.FactoryStages, FirstAt: t.FirstAt}
	}
	agents := []usageAgent{}
	add := func(tool string) {
		a := totals[tool]
		a.Tool, a.Name, a.Reports = tool, terminalproto.ToolName(tool), usageReports(tool)
		agents = append(agents, a)
		delete(totals, tool)
	}
	for _, tool := range terminalproto.LaunchTools() {
		add(tool)
	}
	// Figures from an agent reet no longer starts still count, after the rest.
	for _, t := range report.Tools {
		if _, left := totals[t.Tool]; left {
			add(t.Tool)
		}
	}
	gaffer := make([]usageGaffer, 0, len(report.Gaffer))
	for _, g := range report.Gaffer {
		gaffer = append(gaffer, usageGaffer(g))
	}
	sessions := make([]usageSession, 0, len(report.Sessions))
	for _, x := range report.Sessions {
		sessions = append(sessions, usageSession(x))
	}
	// sessionCount is each session that reported in the range once; the
	// agents' own counts add a session whose agent changed under each.
	answer := map[string]any{"from": from, "to": to, "since": report.Since, "sessionCount": report.SessionCount, "agents": agents, "gaffer": gaffer, "sessions": sessions, "more": report.More, "by": by, "groups": usageGroups(groups)}
	if r.URL.Query().Has("tz") {
		days, err := s.st.UsageDays(s.uid(r), from, to, zone)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "usage could not be read")
			return
		}
		answer["days"] = days
	}
	writeJSON(w, http.StatusOK, answer)
}

// readUsageRange also accepts the old unbounded source URLs. Bounds on a
// new request are the profile's calendar interval, with daily buckets in tz.
func readUsageRange(w http.ResponseWriter, r *http.Request, allowUnbounded bool, also ...string) (from, to int64, zone *time.Location, ok bool) {
	q, valid := machineQuery(r, append([]string{"from", "to", "tz"}, also...)...)
	if !valid {
		writeErr(w, http.StatusBadRequest, "invalid usage range")
		return 0, 0, nil, false
	}
	if allowUnbounded && !q.Has("from") && !q.Has("to") && !q.Has("tz") {
		return 0, 0, time.UTC, true
	}
	if !q.Has("from") || !q.Has("to") {
		writeErr(w, http.StatusBadRequest, "usage needs a from and a to, in milliseconds")
		return 0, 0, nil, false
	}
	from, fromErr := strconv.ParseInt(q.Get("from"), 10, 64)
	to, toErr := strconv.ParseInt(q.Get("to"), 10, 64)
	if fromErr != nil || toErr != nil || from < 0 || to <= from || to > 253402300799999 || to-from > usageMaxRange {
		writeErr(w, http.StatusBadRequest, "usage covers a range of up to 92 days that ends after it starts")
		return 0, 0, nil, false
	}
	zone = time.UTC
	if q.Get("tz") != "" {
		var err error
		zone, err = time.LoadLocation(q.Get("tz"))
		if err != nil {
			writeErr(w, http.StatusBadRequest, "unknown usage time zone")
			return 0, 0, nil, false
		}
	}
	return from, to, zone, true
}

// usageFactory is the pipelines that finished in a range and what each took.
func (s *server) usageFactory(w http.ResponseWriter, r *http.Request) {
	from, to, _, ok := readUsageRange(w, r, false)
	if !ok {
		return
	}
	found, err := s.gafferProviders.DeliveriesIn(s.uid(r), from, to)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "the Factory figures could not be read")
		return
	}
	writeJSON(w, http.StatusOK, struct {
		From int64 `json:"from"`
		To   int64 `json:"to"`
		gaffer.PeriodDeliveries
	}{from, to, found})
}
