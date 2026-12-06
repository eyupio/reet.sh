package opencodeusage

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func fixture(t *testing.T, messages ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "opencode.db")
	makeStore(t, path, messages...)
	return path
}

func makeStore(t *testing.T, path string, messages ...string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`create table message (id text, time_created integer, data text)`); err != nil {
		t.Fatal(err)
	}
	for _, data := range messages {
		if _, err := db.Exec(`insert into message (id, time_created, data) values (?, 0, ?)`, data, data); err != nil {
			t.Fatal(err)
		}
	}
}

func assistant(id, provider, model string, created int64, input, output, reasoning, read, write int64, cost float64) string {
	return `{"id":"` + id + `","role":"assistant","providerID":"` + provider + `","modelID":"` + model +
		`","cost":` + strconv.FormatFloat(cost, 'f', -1, 64) + `,"tokens":{"input":` + strconv.FormatInt(input, 10) +
		`,"output":` + strconv.FormatInt(output, 10) + `,"reasoning":` + strconv.FormatInt(reasoning, 10) +
		`,"cache":{"read":` + strconv.FormatInt(read, 10) + `,"write":` + strconv.FormatInt(write, 10) +
		`}},"time":{"created":` + strconv.FormatInt(created, 10) + `}}`
}

func TestReadSelectedRangeUsesProfileCalendarDayAndExclusiveEnd(t *testing.T) {
	first := time.Date(2026, 7, 1, 23, 15, 0, 0, time.UTC)
	last := first.Add(time.Hour)
	path := fixture(t, assistant("first", "p", "alpha", first.UnixMilli(), 10, 5, 0, 0, 0, 0),
		assistant("last", "p", "beta", last.UnixMilli(), 80, 50, 0, 0, 0, 0))
	got, err := readRange(path, first.UnixMilli(), last.UnixMilli(), time.FixedZone("BST", 3600))
	if err != nil || got.Messages != 1 || len(got.Days) != 1 || got.Days[0].Date != "2026-07-02" || got.Tokens.Total() != 15 {
		t.Fatalf("bounded history: %+v, %v", got, err)
	}
}

func TestReadSumsAssistantMessagesByDayAndModel(t *testing.T) {
	first := int64(time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC).UnixMilli())
	second := int64(time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC).UnixMilli())
	path := fixture(t,
		assistant("m1", "p", "alpha", first, 10, 5, 2, 3, 1, 0.5),
		assistant("m2", "p", "beta", first, 1, 2, 0, 0, 0, 0.25),
		assistant("m3", "p", "alpha", second, 4, 1, 0, 0, 0, 0.75),
		`{"id":"user","role":"user","time":{"created":`+strconv.FormatInt(second, 10)+`}}`,
		`{"id":"empty","role":"assistant","time":{"created":`+strconv.FormatInt(second, 10)+`}}`,
		`not json`,
	)

	got, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.From != first || got.To != second {
		t.Errorf("range = %d..%d, want %d..%d", got.From, got.To, first, second)
	}
	if got.Messages != 3 {
		t.Errorf("messages = %d, want 3", got.Messages)
	}
	if got.Skipped != 1 {
		t.Errorf("skipped = %d, want 1", got.Skipped)
	}
	wantTokens := Tokens{Input: 15, Output: 8, Reasoning: 2, CacheRead: 3, CacheWrite: 1}
	if got.Tokens != wantTokens {
		t.Errorf("tokens = %+v, want %+v", got.Tokens, wantTokens)
	}
	if got.Cost != 1.5 {
		t.Errorf("cost = %v, want 1.5", got.Cost)
	}
	if len(got.Days) != 2 {
		t.Fatalf("days = %+v, want 2", got.Days)
	}
	if got.Days[0].Date != "2026-11-27" || got.Days[0].Tokens != (Tokens{Input: 11, Output: 7, Reasoning: 2, CacheRead: 3, CacheWrite: 1}) || got.Days[0].Cost != 0.75 || got.Days[0].Messages != 2 {
		t.Errorf("first day = %+v", got.Days[0])
	}
	if got.Days[1].Date != "2026-11-28" || got.Days[1].Tokens != (Tokens{Input: 4, Output: 1}) || got.Days[1].Cost != 0.75 || got.Days[1].Messages != 1 {
		t.Errorf("second day = %+v", got.Days[1])
	}
	if len(got.Models) != 2 {
		t.Fatalf("models = %+v, want 2", got.Models)
	}
	if got.Models[0].Provider != "p" || got.Models[0].Model != "alpha" || got.Models[0].Tokens != (Tokens{Input: 14, Output: 6, Reasoning: 2, CacheRead: 3, CacheWrite: 1}) || got.Models[0].Cost != 1.25 || got.Models[0].Messages != 2 {
		t.Errorf("first model = %+v", got.Models[0])
	}
	if got.Models[1].Model != "beta" || got.Models[1].Tokens != (Tokens{Input: 1, Output: 2}) || got.Models[1].Cost != 0.25 {
		t.Errorf("second model = %+v", got.Models[1])
	}
}

func TestReadCountsADuplicateMessageOnceAndNamesUnknownModels(t *testing.T) {
	at := int64(time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC).UnixMilli())
	path := fixture(t,
		assistant("same", "", "", at, 1, 2, 0, 0, 0, 0.1),
		assistant("same", "", "", at, 1, 2, 0, 0, 0, 0.1),
	)
	got, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Messages != 1 || got.Tokens != (Tokens{Input: 1, Output: 2}) || got.Cost != 0.1 {
		t.Errorf("summary = %+v", got)
	}
	if len(got.Models) != 1 || got.Models[0].Provider != "unknown" || got.Models[0].Model != "unknown" {
		t.Errorf("models = %+v", got.Models)
	}
}

func TestReadClampsNegativeTokensAndIgnoresNegativeCost(t *testing.T) {
	at := int64(time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC).UnixMilli())
	path := fixture(t,
		`{"id":"m","role":"assistant","cost":-1,"tokens":{"input":-5,"output":3},"time":{"created":`+strconv.FormatInt(at, 10)+`}}`,
	)
	got, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Tokens != (Tokens{Output: 3}) || got.Cost != 0 {
		t.Errorf("summary = %+v", got)
	}
}

func TestCollectHonoursTheDataDirectoryAndAnEmptyStore(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "opencode.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`create table message (id text, time_created integer, data text)`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	got, err := Collect(env(map[string]string{"OPENCODE_DATA_DIR": dir}))
	if err != nil {
		t.Fatal(err)
	}
	if got.Directory != dir || got.Messages != 0 || len(got.Days) != 0 || len(got.Models) != 0 {
		t.Errorf("summary = %+v", got)
	}

	got, err = Collect(env(map[string]string{"OPENCODE_DATA_DIR": filepath.Join(dir, "absent")}))
	if err != nil {
		t.Fatal(err)
	}
	if got.Directory != filepath.Join(dir, "absent") || got.Messages != 0 {
		t.Errorf("missing directory summary = %+v", got)
	}
}

func TestCollectUsesTheNewestChannelNamedStore(t *testing.T) {
	dir := t.TempDir()
	at := int64(time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC).UnixMilli())
	makeStore(t, filepath.Join(dir, "opencode-beta.db"), assistant("m1", "p", "alpha", at, 2, 3, 0, 0, 0, 0.2))

	got, err := Collect(env(map[string]string{"OPENCODE_DATA_DIR": dir}))
	if err != nil {
		t.Fatal(err)
	}
	if got.Directory != dir || got.Messages != 1 || got.Tokens != (Tokens{Input: 2, Output: 3}) {
		t.Errorf("summary = %+v", got)
	}
}

func TestCollectDoesNotReadAnotherStoreForAMissingOverride(t *testing.T) {
	dir := t.TempDir()
	makeStore(t, filepath.Join(dir, "opencode-beta.db"), assistant("m1", "p", "alpha", 1, 2, 3, 0, 0, 0, 0.2))

	got, err := Collect(env(map[string]string{"OPENCODE_DATA_DIR": dir, "OPENCODE_DB": "wanted.db"}))
	if err != nil {
		t.Fatal(err)
	}
	if got.Messages != 0 || got.Tokens != (Tokens{}) {
		t.Errorf("a missing explicit store must read nothing, got %+v", got)
	}
}

func TestDiscoverPrefersTheOverrides(t *testing.T) {
	dir, db, ok := Discover(env(map[string]string{
		"HOME": "/home/person", "XDG_DATA_HOME": "/data", "OPENCODE_DATA_DIR": "/chosen", "OPENCODE_DB": "store.db",
	}))
	if !ok || dir != "/chosen" || db != "/chosen/store.db" {
		t.Errorf("discover = %q %q %v", dir, db, ok)
	}
	dir, db, ok = Discover(env(map[string]string{"HOME": "/home/person"}))
	if !ok || dir != "/home/person/.local/share/opencode" || db != "/home/person/.local/share/opencode/opencode.db" {
		t.Errorf("default discover = %q %q %v", dir, db, ok)
	}
	dir, db, ok = Discover(env(map[string]string{"XDG_DATA_HOME": "/data"}))
	if !ok || dir != "/data/opencode" || db != "/data/opencode/opencode.db" {
		t.Errorf("XDG discover = %q %q %v", dir, db, ok)
	}
	dir, db, ok = Discover(env(map[string]string{"OPENCODE_DB": "/somewhere/store.db"}))
	if !ok || dir != "/somewhere" || db != "/somewhere/store.db" {
		t.Errorf("absolute store discover = %q %q %v", dir, db, ok)
	}
}

func TestReadRefusesACorruptStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "opencode.db")
	if err := os.WriteFile(path, []byte("not a database"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(path); err == nil {
		t.Fatal("want an error for a corrupt store")
	}
}

func TestReadUsesTheVersionTwoMessageTable(t *testing.T) {
	at := int64(time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC).UnixMilli())
	path := filepath.Join(t.TempDir(), "opencode.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, schema := range []string{
		`create table message (id text, time_created integer, data text)`,
		`create table session_message (id text, session_id text, type text, seq integer, time_created integer, time_updated integer, data text)`,
	} {
		if _, err := db.Exec(schema); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`insert into message (id, time_created, data) values ('legacy', 0, ?)`, assistant("legacy", "p", "old", at, 1, 0, 0, 0, 0, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`insert into session_message (id, session_id, type, seq, time_created, time_updated, data) values ('new', 's', 'assistant', 1, ?, ?, ?)`, at, at, assistant("new", "p", "current", at, 2, 3, 0, 0, 0, 0.4)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`insert into session_message (id, session_id, type, seq, time_created, time_updated, data) values ('user', 's', 'user', 2, ?, ?, '{}')`, at, at); err != nil {
		t.Fatal(err)
	}
	db.Close()

	got, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Messages != 1 || got.Tokens != (Tokens{Input: 2, Output: 3}) || got.Cost != 0.4 {
		t.Errorf("summary = %+v", got)
	}
	if len(got.Models) != 1 || got.Models[0].Model != "current" {
		t.Errorf("models = %+v", got.Models)
	}
}

// A store with tables but none this reader knows is a layout it cannot read, which is not the same as no usage.
func TestReadOfAStoreWithAnUnknownLayoutIsNotReadable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "opencode.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`create table session (id text)`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	got, err := Read(path)
	if !errors.Is(err, ErrUnknownLayout) {
		t.Fatalf("an unknown layout read as %+v, %v; want ErrUnknownLayout", got, err)
	}
	if _, err := Collect(env(map[string]string{"OPENCODE_DATA_DIR": filepath.Dir(path)})); !errors.Is(err, ErrUnknownLayout) {
		t.Fatalf("Collect: %v", err)
	}
}

// A store opencode has made but not yet written anything to has no tables, and no usage.
func TestReadOfAStoreWithNoTablesIsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "opencode.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`pragma user_version = 1`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	got, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Messages != 0 || len(got.Days) != 0 || len(got.Models) != 0 {
		t.Errorf("summary = %+v", got)
	}
}

func TestRealOpencodeUsageIfSet(t *testing.T) {
	dir := os.Getenv("REET_OPENCODE_DATA_DIR")
	if dir == "" {
		t.Skip("set REET_OPENCODE_DATA_DIR to read a real opencode store")
	}
	got, err := Collect(env(map[string]string{"OPENCODE_DATA_DIR": dir}))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("directory=%s range=%d..%d messages=%d skipped=%d tokens=%+v cost=%v days=%d models=%d",
		got.Directory, got.From, got.To, got.Messages, got.Skipped, got.Tokens, got.Cost, len(got.Days), len(got.Models))
}
