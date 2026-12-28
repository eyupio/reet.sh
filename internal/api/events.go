package api

import (
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/eyupio/reet.sh/internal/store"
)

func (s *server) event(userID int64, source, action, skillID string, detail any) {
	// A lost audit row is always logged: the trail is no use if it can lose
	// rows without a word.
	if err := s.st.AddEventFor(userID, source, action, skillID, detail); err != nil {
		log.Printf("event store action=%s error=%v", action, err)
	}
}

// mcpClientKey holds the name of the MCP connection a request was made for.
// Only the MCP endpoint's own in-process dispatch sets it.
type mcpClientKey struct{}

// eventSource says where a change came from by how its request signed in,
// never by a header the caller chose: "mcp" for a call the MCP endpoint
// made, "token" for a personal API token, "operator" for an operator token,
// and "ui" for the rest.
func eventSource(r *http.Request) string {
	if _, ok := r.Context().Value(mcpClientKey{}).(string); ok {
		return "mcp"
	}
	if _, ok := operatorFrom(r); ok {
		return "operator"
	}
	if usedAPIToken(r) {
		return "token"
	}
	return "ui"
}

// eventRequest records a change with the source its request signed in as, and
// the MCP connection's name for a call the MCP endpoint made. What any other
// caller says of itself in X-Reet-Source or X-Reet-Client, as the stdio MCP
// bridge does, is kept as a claim and named one.
func (s *server) eventRequest(r *http.Request, action, skillID string, detail any) {
	source := eventSource(r)
	key, client := "client", ""
	if source == "mcp" {
		client, _ = r.Context().Value(mcpClientKey{}).(string)
	} else {
		key, client = "claimedClient", strings.TrimSpace(r.Header.Get("X-Reet-Client"))
		if client == "" && strings.EqualFold(r.Header.Get("X-Reet-Source"), "mcp") {
			client = "mcp"
		}
		if len(client) > 100 {
			client = client[:100]
		}
	}
	if client != "" {
		switch d := detail.(type) {
		case nil:
			detail = map[string]any{key: client}
		case map[string]any:
			d[key] = client
			detail = d
		case map[string]string:
			merged := make(map[string]any, len(d)+1)
			for k, v := range d {
				merged[k] = v
			}
			merged[key] = client
			detail = merged
		default:
			detail = map[string]any{"detail": detail, key: client}
		}
	}
	s.event(s.uid(r), source, action, skillID, detail)
}

func (s *server) events(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 20
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	if limit > 100 {
		limit = 100
	}
	before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	after, _ := strconv.ParseInt(q.Get("after"), 10, 64)
	// exclude=scan,machine leaves those sources out; at most eight are read.
	var exclude []string
	for _, source := range strings.Split(q.Get("exclude"), ",") {
		if source = strings.TrimSpace(source); source != "" && len(source) <= 32 && len(exclude) < 8 {
			exclude = append(exclude, source)
		}
	}
	events, hasMore, err := s.st.ListEventsPageFor(s.uid(r), store.EventQuery{
		Limit: limit, SkillID: q.Get("skill"), Action: q.Get("action"), Source: q.Get("source"), Exclude: exclude,
		Before: before, After: after,
	})
	if err != nil {
		writeFault(w, "could not read the activity", err)
		return
	}
	out := map[string]any{"events": events, "has_more": hasMore, "next_before": nil, "next_after": nil}
	if len(events) > 0 {
		out["next_before"] = events[0].ID
		out["next_after"] = events[0].ID
		oldest, newest := events[0].ID, events[0].ID
		for _, ev := range events {
			if ev.ID < oldest {
				oldest = ev.ID
			}
			if ev.ID > newest {
				newest = ev.ID
			}
		}
		out["next_before"] = oldest
		out["next_after"] = newest
	}
	writeJSON(w, 200, out)
}
