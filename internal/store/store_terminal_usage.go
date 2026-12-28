package store

import (
	"database/sql"
	"errors"
	"sort"
	"strings"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// TerminalSessionUsage is what a chat's agent has reported using. The tokens
// (reasoning tokens too, kept apart from the output) are summed over its
// finished turns; the context figures are its last report, and so is the cost,
// which is the agent's running total, not a sum. CostCurrency is empty when the
// agent never reported a cost; a reported zero has a currency and no amount.
// Reported is false for a session whose agent has said nothing.
type TerminalSessionUsage struct {
	InputTokens   int64  `json:"inputTokens"`
	OutputTokens  int64  `json:"outputTokens"`
	CachedTokens  int64  `json:"cachedTokens"`
	ContextUsed   int64  `json:"contextUsed"`
	ContextSize   int64  `json:"contextSize"`
	ThoughtTokens int64  `json:"thoughtTokens,omitempty"`
	CostMicros    int64  `json:"costMicros,omitempty"`
	CostCurrency  string `json:"costCurrency,omitempty"`
	UpdatedAt     int64  `json:"updatedAt"`
	Reported      bool   `json:"reported"`
}

// TerminalUsageReport is one report from a chat's agent. The cost is the
// agent's total for the session so far, in millionths of CostCurrency; an empty
// CostCurrency means the report carries none.
type TerminalUsageReport struct {
	Input, Output, Cached, Thought int64
	ContextUsed, ContextSize       int64
	CostMicros                     int64
	CostCurrency                   string
}

func (s *Store) migrateTerminalUsage() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS terminal_session_usage(
		user_id INTEGER NOT NULL, session_id TEXT NOT NULL,
		input_tokens INTEGER NOT NULL DEFAULT 0, output_tokens INTEGER NOT NULL DEFAULT 0, cached_tokens INTEGER NOT NULL DEFAULT 0,
		context_used INTEGER NOT NULL DEFAULT 0, context_size INTEGER NOT NULL DEFAULT 0, updated_at INTEGER NOT NULL,
		PRIMARY KEY(user_id, session_id))`)
	if err != nil {
		return err
	}
	// The table has no foreign key, so what an account's sessions reported goes with the account.
	_, err = s.db.Exec(`CREATE TRIGGER IF NOT EXISTS terminal_session_usage_owner AFTER DELETE ON users BEGIN
		DELETE FROM terminal_session_usage WHERE user_id=old.id; END`)
	if err != nil {
		return err
	}
	if err := addUsageColumns(s.db, "terminal_session_usage"); err != nil {
		return err
	}
	// The agent whose count the stored cost is. A row from before has none, which reads as the session's own agent.
	ok, err := hasColumn(s.db, "terminal_session_usage", "cost_tool")
	if err != nil || ok {
		return err
	}
	_, err = s.db.Exec(`ALTER TABLE terminal_session_usage ADD COLUMN cost_tool TEXT NOT NULL DEFAULT ''`)
	return err
}

// addUsageColumns gives a usage table the reasoning-token and cost columns it
// had before they were kept. Rows from before have no reasoning tokens and no
// currency, which reads as no cost reported.
func addUsageColumns(db *sql.DB, table string) error {
	for _, ddl := range []string{"thought_tokens INTEGER NOT NULL DEFAULT 0", "cost_micros INTEGER NOT NULL DEFAULT 0", "cost_currency TEXT NOT NULL DEFAULT ''"} {
		ok, err := hasColumn(db, table, strings.Fields(ddl)[0])
		if err != nil {
			return err
		}
		if !ok {
			if _, err := db.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + ddl); err != nil {
				return err
			}
		}
	}
	return nil
}

// AddTerminalSessionUsage records one report of tokens and context, with no
// cost. See RecordTerminalSessionUsage.
func (s *Store) AddTerminalSessionUsage(uid int64, session string, input, output, cached, contextUsed, contextSize int64) error {
	return s.RecordTerminalSessionUsage(uid, session, TerminalUsageReport{Input: input, Output: output, Cached: cached, ContextUsed: contextUsed, ContextSize: contextSize})
}

func (s *Store) addTerminalSessionUsageAt(uid int64, session string, input, output, cached, contextUsed, contextSize, at int64) error {
	return s.recordTerminalSessionUsageAt(uid, session, TerminalUsageReport{Input: input, Output: output, Cached: cached, ContextUsed: contextUsed, ContextSize: contextSize}, at)
}

// RecordTerminalSessionUsage records one report: token counts (reasoning ones
// too) are added to the session's totals, a context report (size above zero)
// replaces the last, and a cost, which is the agent's running total, replaces
// the last cost. A cost in another currency replaces both, never adds to it.
// A report that carries tokens, or changes the cost, is also dated
// (terminal_usage_events), in the same transaction, with the cost as what it
// added since the last report. It is kept only for a session this account owns.
//
// A cost is a running count for one agent. What a report added is its rise over
// the stored total only while the same agent reports in the same currency and
// the total does not fall; otherwise the count began again and all of it is new.
// A count that began again from a figure above the old total (an agent process
// restarting) cannot be told from a rise, so that part is missed.
func (s *Store) RecordTerminalSessionUsage(uid int64, session string, r TerminalUsageReport) error {
	return s.recordTerminalSessionUsageAt(uid, session, r, now())
}

func (s *Store) recordTerminalSessionUsageAt(uid int64, session string, r TerminalUsageReport, at int64) error {
	if r.Input < 0 || r.Output < 0 || r.Cached < 0 || r.Thought < 0 || r.ContextUsed < 0 || r.ContextSize < 0 || r.CostMicros < 0 {
		return errors.New("usage cannot be negative")
	}
	if r.CostCurrency == "" && r.CostMicros != 0 || r.CostCurrency != "" && !terminalproto.ValidUsageCurrency(r.CostCurrency) {
		return errors.New("a cost needs a currency")
	}
	owned, err := s.TerminalSessionFor(uid, session)
	if err != nil {
		return err
	}
	return s.withTx(func(tx *sql.Tx) error {
		// What the event adds is the rise in the agent's total. A total that falls, arrives in another
		// currency or comes from another agent is a count that started again, so all of it is new.
		added, costChanged := r.CostMicros, r.CostCurrency != ""
		if costChanged {
			var was int64
			var currency, tool string
			err := tx.QueryRow(`SELECT cost_micros, cost_currency, cost_tool FROM terminal_session_usage WHERE user_id=? AND session_id=?`, uid, session).Scan(&was, &currency, &tool)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if currency == "" {
				// No total to compare with. A session removed from the history had one: its dated reports add up to it, from
				// the last change of agent or currency on.
				// shortcut: a count that fell before the removal adds up to more than it was, keep the last count on the event if that shows.
				if err := tx.QueryRow(`SELECT COALESCE(SUM(cost_micros),0) FROM terminal_usage_events WHERE user_id=?4 AND session_id=?1 AND cost_currency=?2 AND tool=?3 AND rowid>COALESCE((SELECT MAX(rowid) FROM terminal_usage_events WHERE user_id=?4 AND session_id=?1 AND cost_currency<>'' AND (cost_currency<>?2 OR tool<>?3)),0)`, session, r.CostCurrency, owned.Tool, uid).Scan(&was); err != nil {
					return err
				}
				if was > 0 {
					currency, tool = r.CostCurrency, owned.Tool
				}
			}
			if currency == r.CostCurrency && (tool == "" || tool == owned.Tool) && r.CostMicros >= was {
				added = r.CostMicros - was
				costChanged = added != 0
			}
		}
		if _, err := tx.Exec(`INSERT INTO terminal_session_usage(user_id,session_id,input_tokens,output_tokens,cached_tokens,thought_tokens,context_used,context_size,cost_micros,cost_currency,cost_tool,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(user_id,session_id) DO UPDATE SET
			input_tokens=input_tokens+excluded.input_tokens, output_tokens=output_tokens+excluded.output_tokens, cached_tokens=cached_tokens+excluded.cached_tokens,
			thought_tokens=thought_tokens+excluded.thought_tokens,
			context_used=CASE WHEN excluded.context_size>0 THEN excluded.context_used ELSE context_used END,
			context_size=CASE WHEN excluded.context_size>0 THEN excluded.context_size ELSE context_size END,
			cost_micros=CASE WHEN excluded.cost_currency<>'' THEN excluded.cost_micros ELSE cost_micros END,
			cost_currency=CASE WHEN excluded.cost_currency<>'' THEN excluded.cost_currency ELSE cost_currency END,
			cost_tool=CASE WHEN excluded.cost_currency<>'' THEN excluded.cost_tool ELSE cost_tool END,
			updated_at=excluded.updated_at`, uid, session, r.Input, r.Output, r.Cached, r.Thought, r.ContextUsed, r.ContextSize, r.CostMicros, r.CostCurrency, owned.Tool, at); err != nil {
			return err
		}
		if r.Input+r.Output+r.Cached+r.Thought == 0 && !costChanged {
			return nil
		}
		event := r
		event.CostMicros = added
		if r.CostCurrency == "" {
			event.CostMicros = 0
		}
		return recordUsageEventTx(tx, uid, owned, event, at)
	})
}

// TerminalSessionUsageFor reads a session's reported usage. A session with no
// report answers the zero value with Reported false.
func (s *Store) TerminalSessionUsageFor(uid int64, session string) (TerminalSessionUsage, error) {
	var u TerminalSessionUsage
	err := s.db.QueryRow(`SELECT input_tokens,output_tokens,cached_tokens,thought_tokens,context_used,context_size,cost_micros,cost_currency,updated_at FROM terminal_session_usage WHERE user_id=? AND session_id=?`, uid, session).
		Scan(&u.InputTokens, &u.OutputTokens, &u.CachedTokens, &u.ThoughtTokens, &u.ContextUsed, &u.ContextSize, &u.CostMicros, &u.CostCurrency, &u.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return u, nil
	}
	u.Reported = err == nil
	return u, err
}

// ClearTerminalSessionContext forgets a session's context figures, which belong to the model that reported them,
// and keeps its token totals. The next context report from the agent replaces them.
func (s *Store) ClearTerminalSessionContext(uid int64, session string) error {
	_, err := s.db.Exec(`UPDATE terminal_session_usage SET context_used=0,context_size=0 WHERE user_id=? AND session_id=?`, uid, session)
	return err
}

// SessionsUsage is what the agents of some sessions reported, added up. Tokens
// and Cost say how many of the Sessions reported each: the rest are missing
// from the sums, not zero in them.
type SessionsUsage struct {
	Sessions     int   `json:"sessions"`
	TokensFrom   int   `json:"tokensFrom"`
	InputTokens  int64 `json:"inputTokens"`
	OutputTokens int64 `json:"outputTokens"`
	CachedTokens int64 `json:"cachedTokens"`
	// ThoughtTokens are the reasoning tokens, which an agent may or may not have counted in its output.
	ThoughtTokens int64         `json:"thoughtTokens"`
	CostFrom      int           `json:"costFrom"`
	Costs         []SessionCost `json:"costs"`
}

// SessionCost is an amount in millionths of one currency.
type SessionCost struct {
	Currency string `json:"currency"`
	Micros   int64  `json:"micros"`
}

// SessionsUsageFor adds up what the given sessions' agents reported. A
// session's total holds only its agent's last count, and goes when the session
// is removed from the history. Its dated reports hold every count, for at least
// 90 days. So each figure is the larger of the two.
func (s *Store) SessionsUsageFor(uid int64, sessions []string) (SessionsUsage, error) {
	out := SessionsUsage{Sessions: len(sessions), Costs: []SessionCost{}}
	sums := map[string]int64{}
	for _, id := range sessions {
		one, err := s.TerminalSessionUsageFor(uid, id)
		if err != nil {
			return out, err
		}
		costs := map[string]int64{}
		if one.CostCurrency != "" {
			costs[one.CostCurrency] = one.CostMicros
		}
		if err := s.addDatedUsage(uid, id, &one, costs); err != nil {
			return out, err
		}
		if one.InputTokens+one.OutputTokens+one.CachedTokens+one.ThoughtTokens > 0 {
			out.TokensFrom++
		}
		if len(costs) > 0 {
			out.CostFrom++
		}
		out.InputTokens += one.InputTokens
		out.OutputTokens += one.OutputTokens
		out.CachedTokens += one.CachedTokens
		out.ThoughtTokens += one.ThoughtTokens
		for currency, micros := range costs {
			sums[currency] += micros
		}
	}
	for currency, micros := range sums {
		out.Costs = append(out.Costs, SessionCost{currency, micros})
	}
	sort.Slice(out.Costs, func(i, j int) bool { return out.Costs[i].Currency < out.Costs[j].Currency })
	return out, nil
}

// addDatedUsage raises a session's figures to what its dated reports add up to.
// Without a total to compare with, a session older than those reports are kept
// may have lost the first of them, so it is left as not reported.
func (s *Store) addDatedUsage(uid int64, session string, one *TerminalSessionUsage, costs map[string]int64) error {
	if !one.Reported {
		var created int64
		err := s.db.QueryRow(`SELECT created_at FROM terminal_sessions WHERE user_id=? AND id=?`, uid, session).Scan(&created)
		if errors.Is(err, sql.ErrNoRows) || err == nil && created < now()-usageEventsKeep.Milliseconds() {
			return nil
		}
		if err != nil {
			return err
		}
	}
	rows, err := s.db.Query(`SELECT cost_currency,SUM(input_tokens),SUM(output_tokens),SUM(cached_tokens),SUM(thought_tokens),SUM(cost_micros) FROM terminal_usage_events WHERE user_id=? AND session_id=? GROUP BY cost_currency`, uid, session)
	if err != nil {
		return err
	}
	defer rows.Close()
	var in, out, cached, thought int64
	for rows.Next() {
		var currency string
		var i, o, c, t, micros int64
		if err := rows.Scan(&currency, &i, &o, &c, &t, &micros); err != nil {
			return err
		}
		in, out, cached, thought = in+i, out+o, cached+c, thought+t
		if currency != "" {
			costs[currency] = max(costs[currency], micros)
		}
	}
	one.InputTokens, one.OutputTokens = max(one.InputTokens, in), max(one.OutputTokens, out)
	one.CachedTokens, one.ThoughtTokens = max(one.CachedTokens, cached), max(one.ThoughtTokens, thought)
	return rows.Err()
}
