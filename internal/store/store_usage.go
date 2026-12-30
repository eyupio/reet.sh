package store

import (
	"database/sql"
	"encoding/json"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// A dated record of what the agents reported using, for the Usage page.
//
// terminal_session_usage keeps one running total per session and goes when the
// session is archived. terminal_usage_events keeps each report that carried
// tokens, with the time it arrived and the agent, model and machine it came
// from, so totals over a period survive the session being archived and its
// machine being forgotten or revoked. terminal_usage_sessions keeps the
// session's latest title, machine name and project as of its latest report, for
// when the session itself is gone; while it exists, its own title is shown.
// Events older than usageEventsKeep are dropped as new ones are written.

const (
	usageEventsKeep = 90 * 24 * time.Hour
	// usagePruneBatch bounds what one write deletes, so a write after a long
	// quiet spell does not stall; the rest goes with the next writes.
	usagePruneBatch = 500
)

// UsageToolTotal is what one agent reported in a range: tokens summed, the
// sessions that reported, how many of those were Factory stages' sessions,
// and the time of its first report in the range.
type UsageToolTotal struct {
	Tool          string
	Input         int64
	Output        int64
	Cached        int64
	Thought       int64
	Costs         []UsageCost
	Sessions      int
	FactoryStages int
	FirstAt       int64
}

// UsageCost is what agents reported spending in one currency, in millionths of
// it. Currencies are never added to each other, so a total has one per currency
// reported, in the order of their codes, and none when no agent reported a cost.
type UsageCost struct {
	Currency string
	Micros   int64
}

// UsageSession is one session's reports in a range. Archived is true for a
// session that has been removed from the history, or whose machine took it
// with it; State is "" then.
type UsageSession struct {
	ID          string
	Title       string
	Tool        string
	Model       string
	AgentID     string
	Host        string
	ProjectID   *string
	Structured  bool
	State       string
	Archived    bool
	Factory     bool
	Input       int64
	Output      int64
	Cached      int64
	LastAt      int64
	ContextUsed int64
	ContextSize int64
}

// UsageGaffer is what Gaffer's own provider reported for one model in a range.
type UsageGaffer struct {
	Provider string
	Model    string
	Input    int64
	Output   int64
	Replies  int
}

type UsageDay struct {
	Date    string `json:"date"`
	Input   int64  `json:"input"`
	Output  int64  `json:"output"`
	Reports int    `json:"reports"`
}

// UsageDays groups dated agent reports at the person's calendar boundaries.
// Each bucket uses the same account, timestamps and totals as UsageFor.
func (s *Store) UsageDays(uid, from, to int64, zone *time.Location) ([]UsageDay, error) {
	type dayRange struct {
		Date string `json:"date"`
		From int64  `json:"from"`
		To   int64  `json:"to"`
	}
	ranges := []dayRange{}
	for at := from; at < to; {
		t := time.UnixMilli(at).In(zone)
		next := time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, zone).UnixMilli()
		if next <= at {
			// A transition at midnight can normalise to the previous day.
			next = t.Truncate(time.Hour).Add(time.Hour).UnixMilli()
		}
		ranges = append(ranges, dayRange{Date: t.Format("2006-01-02"), From: at, To: min(next, to)})
		at = next
	}
	bounds, err := json.Marshal(ranges)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(`SELECT json_extract(b.value,'$.date'), COALESCE(SUM(e.input_tokens),0),
		COALESCE(SUM(e.output_tokens),0), COALESCE(SUM(`+usageTokenReport+`),0) FROM json_each(?) b
		LEFT JOIN terminal_usage_events e ON e.user_id=? AND e.at>=json_extract(b.value,'$.from') AND e.at<json_extract(b.value,'$.to')
		GROUP BY 1 ORDER BY 1`, string(bounds), uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UsageDay{}
	for rows.Next() {
		var day UsageDay
		if err := rows.Scan(&day.Date, &day.Input, &day.Output, &day.Reports); err != nil {
			return nil, err
		}
		out = append(out, day)
	}
	return out, rows.Err()
}

// UsageReport is an account's usage in a range. Since is the time of its
// earliest kept event at all (0 for none). SessionCount is the sessions that
// reported in the range, each once: a session whose agent changed is counted
// under each agent in Tools, but once here. More says the session list was
// cut.
type UsageReport struct {
	Since        int64
	SessionCount int
	Tools        []UsageToolTotal
	Sessions     []UsageSession
	Gaffer       []UsageGaffer
	More         bool
}

func (s *Store) migrateUsageEvents() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS terminal_usage_events(
		user_id INTEGER NOT NULL, session_id TEXT NOT NULL, agent_id TEXT NOT NULL,
		tool TEXT NOT NULL, model TEXT NOT NULL, structured INTEGER NOT NULL, at INTEGER NOT NULL,
		input_tokens INTEGER NOT NULL, output_tokens INTEGER NOT NULL, cached_tokens INTEGER NOT NULL);
	CREATE INDEX IF NOT EXISTS terminal_usage_events_when ON terminal_usage_events(user_id, at);
	CREATE INDEX IF NOT EXISTS terminal_usage_events_session ON terminal_usage_events(user_id, session_id);
	CREATE TABLE IF NOT EXISTS terminal_usage_sessions(
		user_id INTEGER NOT NULL, session_id TEXT NOT NULL, title TEXT NOT NULL, host TEXT NOT NULL,
		project_id TEXT, updated_at INTEGER NOT NULL, PRIMARY KEY(user_id, session_id));
	CREATE TRIGGER IF NOT EXISTS terminal_usage_events_owner AFTER DELETE ON users BEGIN
		DELETE FROM terminal_usage_events WHERE user_id=old.id;
		DELETE FROM terminal_usage_sessions WHERE user_id=old.id; END;`)
	if err != nil {
		return err
	}
	// An event's cost is what its report added to the session's total, in the currency it was reported in.
	return addUsageColumns(s.db, "terminal_usage_events")
}

// usageTokenReport is true for an event that carries tokens, which is what a
// "report" is counted by: an event that only moved the cost is not another one.
const usageTokenReport = `(e.input_tokens+e.output_tokens+e.cached_tokens+e.thought_tokens>0)`

// recordUsageEventTx dates one report that carried tokens or moved the cost,
// with what the session is now, and drops a bounded batch of the account's
// events that are past keeping, with the titles no kept event needs. The
// report's CostMicros is what it added, not the agent's total.
func recordUsageEventTx(tx *sql.Tx, uid int64, session TerminalSession, r TerminalUsageReport, at int64) error {
	var host string
	if err := tx.QueryRow(`SELECT host FROM sync_agents WHERE id=? AND user_id=?`, session.AgentID, uid).Scan(&host); err != nil && err != sql.ErrNoRows {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO terminal_usage_events(user_id,session_id,agent_id,tool,model,structured,at,input_tokens,output_tokens,cached_tokens,thought_tokens,cost_micros,cost_currency) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		uid, session.ID, session.AgentID, session.Tool, session.Model, session.Structured, at, r.Input, r.Output, r.Cached, r.Thought, r.CostMicros, r.CostCurrency); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO terminal_usage_sessions(user_id,session_id,title,host,project_id,updated_at) VALUES(?,?,?,?,?,?)
		ON CONFLICT(user_id,session_id) DO UPDATE SET title=excluded.title, host=CASE WHEN excluded.host<>'' THEN excluded.host ELSE host END,
			project_id=excluded.project_id, updated_at=MAX(updated_at, excluded.updated_at)`,
		uid, session.ID, session.Title, host, session.ProjectID, at); err != nil {
		return err
	}
	cutoff := at - usageEventsKeep.Milliseconds()
	if _, err := tx.Exec(`DELETE FROM terminal_usage_events WHERE rowid IN (SELECT rowid FROM terminal_usage_events WHERE user_id=? AND at<? LIMIT ?)`, uid, cutoff, usagePruneBatch); err != nil {
		return err
	}
	_, err := tx.Exec(`DELETE FROM terminal_usage_sessions WHERE rowid IN (SELECT rowid FROM terminal_usage_sessions WHERE user_id=? AND updated_at<? LIMIT ?)`, uid, cutoff, usagePruneBatch)
	return err
}

// usageFactorySessions is the account's session ids that a Factory outcome
// names: each stage's session and a followed session's own. Only the outcomes
// the controller still keeps can say so.
const usageFactorySessions = `SELECT json_extract(st.value,'$.sessionId') FROM gaffer_outcomes o, json_each(o.data,'$.sessions') s, json_each(s.value,'$.stages') st WHERE o.user_id=?1 AND json_valid(o.data) AND COALESCE(json_extract(st.value,'$.sessionId'),'')<>''
	UNION SELECT json_extract(s.value,'$.sessionId') FROM gaffer_outcomes o, json_each(o.data,'$.sessions') s WHERE o.user_id=?1 AND json_valid(o.data) AND COALESCE(json_extract(s.value,'$.sessionId'),'')<>''`

// UsageFor reads an account's usage in [from, to): totals per agent, up to
// limit sessions (latest report first) and Gaffer's own replies. It reads only
// the account's own rows.
func (s *Store) UsageFor(uid, from, to int64, limit int) (UsageReport, error) {
	out := UsageReport{Tools: []UsageToolTotal{}, Sessions: []UsageSession{}, Gaffer: []UsageGaffer{}}
	var since sql.NullInt64
	if err := s.db.QueryRow(`SELECT MIN(at) FROM terminal_usage_events WHERE user_id=?`, uid).Scan(&since); err != nil {
		return out, err
	}
	out.Since = since.Int64
	if err := s.db.QueryRow(`SELECT COUNT(DISTINCT session_id) FROM terminal_usage_events WHERE user_id=? AND at>=? AND at<?`, uid, from, to).Scan(&out.SessionCount); err != nil {
		return out, err
	}

	rows, err := s.db.Query(`WITH factory(id) AS (`+usageFactorySessions+`),
		spans AS (SELECT session_id, tool FROM terminal_usage_events WHERE user_id=?1 AND at>=?2 AND at<?3 GROUP BY session_id, tool)
		SELECT e.tool, SUM(e.input_tokens), SUM(e.output_tokens), SUM(e.cached_tokens), SUM(e.thought_tokens), COUNT(DISTINCT e.session_id), MIN(e.at),
			(SELECT COUNT(*) FROM spans p WHERE p.tool=e.tool AND p.session_id IN (SELECT id FROM factory))
		FROM terminal_usage_events e WHERE e.user_id=?1 AND e.at>=?2 AND e.at<?3 GROUP BY e.tool ORDER BY e.tool`, uid, from, to)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var t UsageToolTotal
		if err := rows.Scan(&t.Tool, &t.Input, &t.Output, &t.Cached, &t.Thought, &t.Sessions, &t.FirstAt, &t.FactoryStages); err != nil {
			rows.Close()
			return out, err
		}
		out.Tools = append(out.Tools, t)
	}
	// Next stops on an error as it does at the end; Err tells them apart.
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	costs, err := s.usageCostsBy(uid, from, to, `e.tool`, `FROM terminal_usage_events e`)
	if err != nil {
		return out, err
	}
	for i := range out.Tools {
		out.Tools[i].Costs = costs[out.Tools[i].Tool]
	}

	// SQLite takes a bare column of a MAX() aggregate from the row that holds
	// the maximum, so tool, model and machine are those of the latest report.
	rows, err = s.db.Query(`WITH factory(id) AS (`+usageFactorySessions+`)
		SELECT e.session_id, e.tool, e.model, e.agent_id, e.structured, SUM(e.input_tokens), SUM(e.output_tokens), SUM(e.cached_tokens), MAX(e.at),
			COALESCE(t.title, k.title, ''), COALESCE(a.host, k.host, ''), COALESCE(t.project_id, k.project_id), COALESCE(t.state, ''),
			t.id IS NULL OR EXISTS(SELECT 1 FROM terminal_session_archives x WHERE x.session_id=e.session_id),
			e.session_id IN (SELECT id FROM factory), COALESCE(u.context_used, 0), COALESCE(u.context_size, 0)
		FROM terminal_usage_events e
		LEFT JOIN terminal_sessions t ON t.id=e.session_id AND t.user_id=e.user_id
		LEFT JOIN terminal_usage_sessions k ON k.user_id=e.user_id AND k.session_id=e.session_id
		LEFT JOIN sync_agents a ON a.id=t.agent_id AND a.user_id=e.user_id
		LEFT JOIN terminal_session_usage u ON u.user_id=e.user_id AND u.session_id=e.session_id
		WHERE e.user_id=?1 AND e.at>=?2 AND e.at<?3
		GROUP BY e.session_id ORDER BY MAX(e.at) DESC, e.session_id LIMIT ?4`, uid, from, to, limit+1)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var r UsageSession
		var project sql.NullString
		if err := rows.Scan(&r.ID, &r.Tool, &r.Model, &r.AgentID, &r.Structured, &r.Input, &r.Output, &r.Cached, &r.LastAt, &r.Title, &r.Host, &project, &r.State, &r.Archived, &r.Factory, &r.ContextUsed, &r.ContextSize); err != nil {
			rows.Close()
			return out, err
		}
		if project.Valid {
			r.ProjectID = &project.String
		}
		if r.Archived {
			r.State = ""
		}
		out.Sessions = append(out.Sessions, r)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	if len(out.Sessions) > limit {
		out.Sessions, out.More = out.Sessions[:limit], true
	}

	rows, err = s.db.Query(`SELECT t.provider_name, t.model, SUM(t.input_tokens), SUM(t.output_tokens), COUNT(*)
		FROM gaffer_turns t JOIN gaffer_conversations c ON c.id=t.conversation_id
		WHERE c.user_id=? AND t.usage_reported<>0 AND t.finished_at>=? AND t.finished_at<?
		GROUP BY t.provider_name, t.model ORDER BY SUM(t.input_tokens+t.output_tokens) DESC, t.provider_name, t.model`, uid, from, to)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var g UsageGaffer
		if err := rows.Scan(&g.Provider, &g.Model, &g.Input, &g.Output, &g.Replies); err != nil {
			return out, err
		}
		out.Gaffer = append(out.Gaffer, g)
	}
	return out, rows.Err()
}

// usageCostsBy sums what agents reported spending in [from, to) under each key
// (a SQL expression over the events in from), one entry per currency, in the
// order of the currency codes. A key with no reported cost has no entry.
func (s *Store) usageCostsBy(uid, from, to int64, key, source string) (map[string][]UsageCost, error) {
	rows, err := s.db.Query(`SELECT `+key+`, e.cost_currency, SUM(e.cost_micros) `+source+`
		WHERE e.user_id=? AND e.at>=? AND e.at<? AND e.cost_currency<>'' GROUP BY 1, 2 ORDER BY 1, 2`, uid, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]UsageCost{}
	for rows.Next() {
		var key string
		var c UsageCost
		if err := rows.Scan(&key, &c.Currency, &c.Micros); err != nil {
			return nil, err
		}
		out[key] = append(out[key], c)
	}
	return out, rows.Err()
}

// UsageGroup is what the reports in a range add up to under one agent, model,
// machine or project. Key is what the reports share (empty for none); Name is
// the words for it, which for a machine or project is the last the store has.
// Turns counts the reports that carried tokens. Costs has an entry for each
// currency an agent reported a cost in, and none when none did.
type UsageGroup struct {
	Key, Name                             string
	Input, Output, Cached, Thought, Turns int64
	Costs                                 []UsageCost
}

// UsageGroupsFor sums an account's reports in [from, to) by "agent", "model",
// "machine" or "project", largest first. Any other value is ErrInvalid. The
// sums of every grouping equal the ungrouped total.
func (s *Store) UsageGroupsFor(uid int64, from, to time.Time, by string) ([]UsageGroup, error) {
	var key, name string
	switch by {
	case "agent":
		key, name = `e.tool`, `''`
	case "model":
		key, name = `e.model`, `e.model`
	case "machine":
		key = `e.agent_id`
		name = `COALESCE(NULLIF((SELECT a.host FROM sync_agents a WHERE a.id=e.agent_id AND a.user_id=e.user_id),''),
			(SELECT k2.host FROM terminal_usage_sessions k2 WHERE k2.user_id=e.user_id AND k2.host<>'' AND k2.session_id IN
				(SELECT x.session_id FROM terminal_usage_events x WHERE x.user_id=e.user_id AND x.agent_id=e.agent_id)
				ORDER BY k2.updated_at DESC LIMIT 1), '')`
	case "project":
		key = `COALESCE(t.project_id, k.project_id, '')`
		name = `COALESCE((SELECT p.name FROM folder_projects p WHERE p.user_id=e.user_id AND p.id=` + key + `), '')`
	default:
		return nil, terminalproto.ErrInvalid
	}
	const source = `FROM terminal_usage_events e
		LEFT JOIN terminal_sessions t ON t.id=e.session_id AND t.user_id=e.user_id
		LEFT JOIN terminal_usage_sessions k ON k.user_id=e.user_id AND k.session_id=e.session_id`
	costs, err := s.usageCostsBy(uid, from.UnixMilli(), to.UnixMilli(), key, source)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(`SELECT `+key+`, `+name+`, SUM(e.input_tokens), SUM(e.output_tokens), SUM(e.cached_tokens), SUM(e.thought_tokens), SUM(`+usageTokenReport+`)
		`+source+`
		WHERE e.user_id=? AND e.at>=? AND e.at<? GROUP BY 1 ORDER BY SUM(e.input_tokens+e.output_tokens) DESC, 1`, uid, from.UnixMilli(), to.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UsageGroup{}
	for rows.Next() {
		var g UsageGroup
		if err := rows.Scan(&g.Key, &g.Name, &g.Input, &g.Output, &g.Cached, &g.Thought, &g.Turns); err != nil {
			return nil, err
		}
		g.Costs = costs[g.Key]
		switch {
		case by == "agent":
			g.Name = terminalproto.ToolName(g.Key)
		case g.Name == "" && by == "model":
			g.Name = "No model"
		case g.Name == "":
			g.Name = "No " + by
		}
		out = append(out, g)
	}
	return out, rows.Err()
}
