// Package opencodeusage reads the usage opencode keeps on the machine running
// reet: the assistant messages in its local SQLite store. It projects only the
// usage columns and JSON paths, counts each assistant message once, and skips
// entries it cannot read instead of failing the whole read.
package opencodeusage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const (
	// busyTimeout is how long, in milliseconds, reading waits for opencode to
	// finish a write.
	busyTimeout = "250"
	// readTimeout bounds the whole read. A large store still answers from the
	// message table alone.
	readTimeout = 30 * time.Second
)

// ErrUnknownLayout means the store has tables but none that hold the assistant
// messages this reader knows, as a version of opencode that moved them again
// would leave it. Its usage is unknown, not zero.
var ErrUnknownLayout = errors.New("the store has no message table this version of reet reads")

// Tokens is the usage breakdown opencode stores for an assistant message.
type Tokens struct {
	Input      int64 `json:"input"`
	Output     int64 `json:"output"`
	Reasoning  int64 `json:"reasoning"`
	CacheRead  int64 `json:"cacheRead"`
	CacheWrite int64 `json:"cacheWrite"`
}

// Total is every token bucket added up. opencode's own `total` field is the
// same sum, so it is not read separately.
func (t Tokens) Total() int64 {
	return t.Input + t.Output + t.Reasoning + t.CacheRead + t.CacheWrite
}

func (t *Tokens) add(o Tokens) {
	t.Input += o.Input
	t.Output += o.Output
	t.Reasoning += o.Reasoning
	t.CacheRead += o.CacheRead
	t.CacheWrite += o.CacheWrite
}

func (t Tokens) nonZero() bool {
	return t.Input != 0 || t.Output != 0 || t.Reasoning != 0 || t.CacheRead != 0 || t.CacheWrite != 0
}

func (t Tokens) clamp() Tokens {
	return Tokens{
		Input:      max(0, t.Input),
		Output:     max(0, t.Output),
		Reasoning:  max(0, t.Reasoning),
		CacheRead:  max(0, t.CacheRead),
		CacheWrite: max(0, t.CacheWrite),
	}
}

// Day is one calendar day's usage, in UTC. The date is YYYY-MM-DD.
type Day struct {
	Date     string  `json:"date"`
	Tokens   Tokens  `json:"tokens"`
	Cost     float64 `json:"cost"`
	Messages int     `json:"messages"`
}

// Model is one provider and model's usage.
type Model struct {
	Provider string  `json:"provider"`
	Model    string  `json:"model"`
	Tokens   Tokens  `json:"tokens"`
	Cost     float64 `json:"cost"`
	Messages int     `json:"messages"`
}

// Summary is the whole store's usage, with the directory it was read from.
// From and To are the counted messages' earliest and latest times in epoch
// milliseconds; both are zero when nothing was counted. Skipped counts entries
// that could not be read and were left out.
type Summary struct {
	Directory string  `json:"directory"`
	From      int64   `json:"from"`
	To        int64   `json:"to"`
	Days      []Day   `json:"days"`
	Models    []Model `json:"models"`
	Tokens    Tokens  `json:"tokens"`
	Cost      float64 `json:"cost"`
	Messages  int     `json:"messages"`
	Skipped   int     `json:"skipped"`
}

// Discover finds opencode's data directory and store. OPENCODE_DATA_DIR names
// the directory; otherwise XDG_DATA_HOME/opencode or ~/.local/share/opencode.
// OPENCODE_DB may name an absolute store or one relative to the directory.
// It returns false when no home or data directory is known.
func Discover(getenv func(string) string) (dir, db string, ok bool) {
	named := strings.TrimSpace(getenv("OPENCODE_DB"))
	if filepath.IsAbs(named) {
		db = filepath.Clean(named)
		return filepath.Dir(db), db, true
	}
	if d := strings.TrimSpace(getenv("OPENCODE_DATA_DIR")); d != "" {
		dir = filepath.Clean(d)
	} else if x := strings.TrimSpace(getenv("XDG_DATA_HOME")); x != "" {
		dir = filepath.Join(x, "opencode")
	} else if h := strings.TrimSpace(getenv("HOME")); h != "" {
		dir = filepath.Join(h, ".local", "share", "opencode")
	} else {
		return "", "", false
	}
	if named != "" {
		db = filepath.Join(dir, named)
	} else {
		db = filepath.Join(dir, "opencode.db")
	}
	return dir, db, true
}

// Collect finds and reads the store. A missing directory or store is an empty
// summary, not an error; a store that is there but unreadable is an error.
func Collect(getenv func(string) string) (Summary, error) {
	return CollectRange(getenv, 0, 0, time.UTC)
}

// CollectRange reports activity in [from, to) in milliseconds. A zero end
// preserves the whole-store report used by earlier clients.
func CollectRange(getenv func(string) string, from, to int64, zone *time.Location) (Summary, error) {
	dir, db, ok := Discover(getenv)
	if !ok {
		return Summary{}, nil
	}
	summary := Summary{Directory: dir}
	if !exists(db) {
		// An explicit OPENCODE_DB names one store; if it is absent, reading a
		// different file would quietly show another channel's data.
		if strings.TrimSpace(getenv("OPENCODE_DB")) != "" {
			return summary, nil
		}
		db = newestStore(dir)
		if db == "" {
			return summary, nil
		}
		summary.Directory = filepath.Dir(db)
	}
	read, err := readRange(db, from, to, zone)
	if err != nil {
		return Summary{Directory: summary.Directory}, err
	}
	read.Directory = summary.Directory
	return read, nil
}

// newestStore finds a channel-named store when opencode.db is absent. The
// newest regular *.db file is the one opencode is likely using.
func newestStore(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var newest string
	var newestAt time.Time
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".db") {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if info.ModTime().After(newestAt) {
			newest, newestAt = filepath.Join(dir, entry.Name()), info.ModTime()
		}
	}
	return newest
}

// Read sums the assistant messages in the store at path. Rows whose JSON is
// not a usable assistant message are counted in Summary.Skipped; a row may
// appear more than once, and only the first is counted. The daily buckets are
// UTC days.
func Read(path string) (Summary, error) {
	return readRange(path, 0, 0, time.UTC)
}

func readRange(path string, from, to int64, zone *time.Location) (Summary, error) {
	ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
	defer cancel()
	query := url.Values{"_pragma": {"busy_timeout(" + busyTimeout + ")"}}
	query.Set("mode", "ro")
	// immutable skips the WAL, so it is only safe when neither sidecar exists.
	if !exists(path+"-wal") && !exists(path+"-shm") {
		query.Set("immutable", "1")
	}
	dsn := url.URL{Scheme: "file", Path: path, RawQuery: query.Encode()}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return Summary{}, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	// opencode 1.x keeps assistant messages in message; 2.x moved them to
	// session_message, and a migrated store may still carry the legacy table.
	statement, err := messageQuery(ctx, db)
	if err != nil {
		return Summary{}, err
	}
	summary := Summary{Days: []Day{}, Models: []Model{}}
	if statement == "" {
		return summary, nil
	}
	var args []any
	if to > 0 {
		// Prefer the assistant message timestamp, as the full-store reader
		// does, and admit only matching rows before reading their JSON.
		statement = `select id, time_created, data from (
			select id, time_created, data, case when json_valid(data) then
				case when cast(json_extract(data, '$.time.created') as integer) > 0
				then cast(json_extract(data, '$.time.created') as integer) else time_created end
			else time_created end as occurred_at from (` + statement + `)
		) where occurred_at >= ? and occurred_at < ?`
		args = []any{from, to}
	}
	rows, err := db.QueryContext(ctx, statement, args...)
	if err != nil {
		return Summary{}, err
	}
	defer rows.Close()

	days := map[string]*Day{}
	models := map[string]*Model{}
	seen := map[string]struct{}{}
	for rows.Next() {
		var id string
		var columnTime int64
		var data string
		if err := rows.Scan(&id, &columnTime, &data); err != nil {
			summary.Skipped++
			continue
		}
		var message messageData
		if json.Unmarshal([]byte(data), &message) != nil {
			summary.Skipped++
			continue
		}
		if message.Role != "" && message.Role != "assistant" {
			continue
		}
		// Deduplicate only usable rows, so a malformed copy cannot hide a later
		// good one with the same id.
		if id != "" {
			if _, duplicate := seen[id]; duplicate {
				continue
			}
			seen[id] = struct{}{}
		}
		at := message.Time.Created
		if at <= 0 {
			at = columnTime
		}
		if at <= 0 {
			summary.Skipped++
			continue
		}
		tokens := message.tokens()
		if !tokens.nonZero() && message.Cost <= 0 {
			continue
		}
		cost := message.Cost
		if cost < 0 {
			cost = 0
		}
		provider, model := message.ProviderID, message.ModelID
		if provider == "" {
			provider = "unknown"
		}
		if model == "" {
			model = "unknown"
		}

		summary.Messages++
		summary.Tokens.add(tokens)
		summary.Cost += cost
		if summary.From == 0 || at < summary.From {
			summary.From = at
		}
		if at > summary.To {
			summary.To = at
		}
		date := time.UnixMilli(at).In(zone).Format("2006-01-02")
		day := days[date]
		if day == nil {
			day = &Day{Date: date}
			days[date] = day
		}
		day.Tokens.add(tokens)
		day.Cost += cost
		day.Messages++

		key := provider + "\x00" + model
		entry := models[key]
		if entry == nil {
			entry = &Model{Provider: provider, Model: model}
			models[key] = entry
		}
		entry.Tokens.add(tokens)
		entry.Cost += cost
		entry.Messages++
	}
	if err := rows.Err(); err != nil {
		return summary, err
	}
	for _, day := range days {
		summary.Days = append(summary.Days, *day)
	}
	sort.Slice(summary.Days, func(i, j int) bool { return summary.Days[i].Date < summary.Days[j].Date })
	for _, model := range models {
		summary.Models = append(summary.Models, *model)
	}
	sort.Slice(summary.Models, func(i, j int) bool {
		left, right := summary.Models[i], summary.Models[j]
		if left.Tokens.Total() != right.Tokens.Total() {
			return left.Tokens.Total() > right.Tokens.Total()
		}
		if left.Cost != right.Cost {
			return left.Cost > right.Cost
		}
		if left.Provider != right.Provider {
			return left.Provider < right.Provider
		}
		return left.Model < right.Model
	})
	return summary, nil
}

// messageQuery picks the assistant-message table this store has. Version 2's
// session_message wins when both remain, because new sessions are written
// there. json_valid keeps malformed version 1 rows visible to the Skipped
// count; the role filter keeps user messages, which carry no usage, out. A
// store with tables but neither of these is ErrUnknownLayout.
func messageQuery(ctx context.Context, db *sql.DB) (string, error) {
	for _, candidate := range []struct{ table, query string }{
		{"session_message", `select id, time_created, data from session_message where type = 'assistant'`},
		{"message", `select id, time_created, data from message where json_valid(data) = 0 or json_extract(data, '$.role') = 'assistant'`},
	} {
		var found int
		if err := db.QueryRowContext(ctx, `select count(*) from sqlite_master where type = 'table' and name = ?`, candidate.table).Scan(&found); err != nil {
			return "", err
		}
		if found > 0 {
			return candidate.query, nil
		}
	}
	// A store with no tables has had nothing written yet, and has no usage. One
	// with tables that are not these is a layout this reader does not know.
	var tables int
	if err := db.QueryRowContext(ctx, `select count(*) from sqlite_master where type = 'table'`).Scan(&tables); err != nil {
		return "", err
	}
	if tables > 0 {
		return "", ErrUnknownLayout
	}
	return "", nil
}

type messageData struct {
	Role       string  `json:"role"`
	ProviderID string  `json:"providerID"`
	ModelID    string  `json:"modelID"`
	Cost       float64 `json:"cost"`
	Tokens     *struct {
		Input     int64 `json:"input"`
		Output    int64 `json:"output"`
		Reasoning int64 `json:"reasoning"`
		Cache     *struct {
			Read  int64 `json:"read"`
			Write int64 `json:"write"`
		} `json:"cache"`
	} `json:"tokens"`
	Time struct {
		Created int64 `json:"created"`
	} `json:"time"`
}

func (m messageData) tokens() Tokens {
	if m.Tokens == nil {
		return Tokens{}
	}
	tokens := Tokens{Input: m.Tokens.Input, Output: m.Tokens.Output, Reasoning: m.Tokens.Reasoning}
	if m.Tokens.Cache != nil {
		tokens.CacheRead = m.Tokens.Cache.Read
		tokens.CacheWrite = m.Tokens.Cache.Write
	}
	return tokens.clamp()
}

// exists is true for a path that is there, of whatever kind.
func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}
