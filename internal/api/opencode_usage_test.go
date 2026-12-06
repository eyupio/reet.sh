package api

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestOpencodeUsageReadsTheControllerStore(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "opencode.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`create table message (id text primary key, time_created integer, data text)`); err != nil {
		t.Fatal(err)
	}
	data := `{"role":"assistant","providerID":"ollama-cloud","modelID":"deepseek","cost":0.5,"tokens":{"input":10,"output":5,"reasoning":1,"cache":{"read":3,"write":2}},"time":{"created":1795884781098}}`
	if _, err := db.Exec(`insert into message (id, time_created, data) values ('msg_1', 1795884781098, ?)`, data); err != nil {
		t.Fatal(err)
	}
	db.Close()
	t.Setenv("OPENCODE_DATA_DIR", dir)

	f := launchAPIFixture(t, chatCaps())
	code, out, body := f.do(t, f.cookie, "GET", "/api/v2/usage/opencode", nil)
	if code != 200 {
		t.Fatalf("opencode usage %d %s", code, body)
	}
	if out["directory"] != dir || out["messages"] != float64(1) || out["cost"] != 0.5 {
		t.Fatalf("summary: %s", body)
	}
	tokens, _ := out["tokens"].(map[string]any)
	if tokens["input"] != float64(10) || tokens["output"] != float64(5) || tokens["reasoning"] != float64(1) || tokens["cacheRead"] != float64(3) || tokens["cacheWrite"] != float64(2) {
		t.Fatalf("tokens: %s", body)
	}
	if code, _, _ := f.do(t, "", "GET", "/api/v2/usage/opencode", nil); code != 401 {
		t.Fatalf("anonymous read: %d", code)
	}
}

// A store this version of reet cannot read is said to be unreadable, with the reason, and is not shown as no usage.
func TestOpencodeUsageSaysWhyAnUnknownStoreLayoutCannotBeRead(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "opencode.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`create table session (id text)`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	t.Setenv("OPENCODE_DATA_DIR", dir)

	f := launchAPIFixture(t, chatCaps())
	code, out, body := f.do(t, f.cookie, "GET", "/api/v2/usage/opencode", nil)
	if code != 500 {
		t.Fatalf("an unreadable store answered %d %s", code, body)
	}
	if msg, _ := out["error"].(string); msg != "opencode usage could not be read: the store has no message table this version of reet reads" || out["code"] != "opencode_store_unreadable" {
		t.Fatalf("reason: %s", body)
	}
}
