package api

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// The machine list says which machines are connected now, with the last
// health report of one that sent it, and nothing of another account's.
func TestMCPListMachinesSaysWhatAMachineIsAndCanRun(t *testing.T) {
	t.Parallel()
	s, srv, owner, user := factoryMCPServer(t)
	agent, _, _ := s.st.EnrollSyncAgent(user.ID, "studio", "1.0.0")
	_, _ = s.st.BeginRemoteConnectionFor(user.ID, agent.ID, terminalbroker.ID(), launchCaps("claude", "codex"))
	_ = s.st.TouchEnvironmentFor(user.ID, "old-name", "claude", "", "")
	_ = s.st.MergeMachinesFor(user.ID, "old-name", "studio")
	token, _ := mcpManual(t, owner, srv, "read")
	row := mcpData(t, mcpSession(t, srv, token), "reet_list_machines", map[string]any{})["items"].([]any)[0].(map[string]any)
	sync, _ := row["sync"].(map[string]any)
	if fmt.Sprint(row["aliases"]) != "[old-name]" || row["enrolled_via"] != "token" || fmt.Sprint(row["tools"]) != "[claude codex]" ||
		fmt.Sprint(row["chat_tools"]) != "[]" || sync["online"] != true || row["online"] != false {
		t.Fatalf("row: %v", row)
	}
}

func TestMCPListMachinesSaysWhichMachinesAreUp(t *testing.T) {
	t.Parallel()
	s, srv, owner, user := factoryMCPServer(t)
	up, caps := operatorMachine(t, s, user.ID, "up-box")
	if _, _, err := s.st.EnrollSyncAgent(user.ID, "gone-box", "1.0.0"); err != nil {
		t.Fatal(err)
	}
	conn, err := s.healthHub.Connect(user.ID, up.ID, caps.Generation, caps.InstanceID, caps.Capabilities, func(context.Context, terminalproto.Message) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	cpu, total, free, disk, diskFree, uptime := 12.34, 8e9, 2e9, 1e11, 4e10, 3600.0
	conn.Report(terminalproto.HealthReport{SchemaVersion: 1, Sequence: 1, AgentInstanceID: caps.InstanceID, SampledAt: time.Now().UnixMilli(), Scope: "host", CPUPercent: terminalproto.Reading{Value: &cpu},
		Memory: terminalproto.CapacityReading{Total: terminalproto.Reading{Value: &total}, Available: terminalproto.Reading{Value: &free}},
		Disk:   terminalproto.CapacityReading{Total: terminalproto.Reading{Value: &disk}, Available: terminalproto.Reading{Value: &diskFree}}, HostUptimeSeconds: terminalproto.Reading{Value: &uptime}}, time.Now())
	// Over a real read-only connection, so the answer is also checked against the tool's declared output.
	token, _ := mcpManual(t, owner, srv, "read")
	before := time.Now().UnixMilli()
	out := mcpData(t, mcpSession(t, srv, token), "reet_list_machines", map[string]any{})
	rows := map[string]map[string]any{}
	for _, item := range out["items"].([]any) {
		rows[item.(map[string]any)["name"].(string)] = item.(map[string]any)
	}
	if at, _ := out["read_at"].(float64); len(rows) != 2 || int64(at) < before {
		t.Fatalf("machines: %v", out)
	}
	got := rows["up-box"]
	health, _ := got["health"].(map[string]any)
	if got["online"] != true || got["terminal_access"] != true || got["locked"] != false || got["paused"] != false || got["version"] != "1.2.3" ||
		health["cpu_percent"] != 12.3 || health["memory_used_percent"] != 75.0 || health["disk_free_bytes"] != 4e10 || health["uptime_seconds"] != 3600.0 || health["fresh"] != true {
		t.Fatalf("the connected machine: %v", got)
	}
	if gone := rows["gone-box"]; gone["online"] != false || gone["health"] != nil || gone["terminal_access"] != false {
		t.Fatalf("the machine never connected: %v", gone)
	}
	raw := fmt.Sprint(out)
	if strings.Contains(raw, "/home") || strings.Contains(raw, "osUser") {
		t.Fatalf("the list carries more than states: %s", raw)
	}
	other, err := s.st.CreateUser("other@example.test", "Other", "member", "")
	if err != nil {
		t.Fatal(err)
	}
	out, err = s.executeMCP(context.Background(), nil, mcpAccess{User: other, Connection: store.MCPConnection{ID: 4, Scope: "read"}}, "", "reet_list_machines", map[string]any{})
	if err != nil || out["total_count"] != 0 {
		t.Fatalf("another account's list: %v %v", out, err)
	}
}

// Environments come most recently seen first, can leave out those long gone
// and, compact, carry a count in place of each skill's scan report.
func TestMCPListEnvironmentsNewestFirstRecentAndCompact(t *testing.T) {
	ts, st, browser, uid := mcpAccounts(t)
	for _, host := range []string{"a-long-gone", "z-seen-today"} {
		if err := st.TouchEnvironmentFor(uid, host, "reet-server", "", ""); err != nil {
			t.Fatal(err)
		}
	}
	db, err := sql.Open("sqlite", filepath.Join(st.Dir(), "reet.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`UPDATE environments SET last_seen=? WHERE host='a-long-gone'`, time.Now().Add(-40*24*time.Hour).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	token, _ := mcpManual(t, browser, ts, "read")
	session := mcpSession(t, ts, token)
	hosts := func(args map[string]any) (string, map[string]any) {
		items := mcpData(t, session, "reet_list_environments", args)["items"].([]any)
		var got []string
		for _, item := range items {
			got = append(got, item.(map[string]any)["host"].(string))
		}
		return strings.Join(got, ","), items[0].(map[string]any)
	}
	order, first := hosts(map[string]any{})
	if order != "z-seen-today,a-long-gone" {
		t.Fatalf("order: %s", order)
	}
	if content, _ := first["content"].(map[string]any); content["skills"] == nil {
		t.Fatalf("the full row lost its scan report: %v", first)
	}
	if recent, _ := hosts(map[string]any{"seen_within_days": 30}); recent != "z-seen-today" {
		t.Fatalf("seen in 30 days: %s", recent)
	}
	_, compact := hosts(map[string]any{"compact": true})
	if content, _ := compact["content"].(map[string]any); content["state"] != "not_reported" || content["skillCount"] != 0.0 || content["skills"] != nil {
		t.Fatalf("compact: %v", compact)
	}
}

// A saved setup is listed by names, sizes and states: never its text.
func TestMCPListsAndComparesSetupsWithoutTheirText(t *testing.T) {
	s, srv, owner, user := factoryMCPServer(t)
	if _, err := s.st.SaveSetupFor(user.ID, "work", store.SetupBatchSource{Host: "up-box", ReadAt: 42}, []byte(`[{"content":"SECRET-TEXT"}]`), []byte(`[{"agent":"claude","kind":"instructions","name":"CLAUDE.md","bytes":11,"label":"/home/src/CLAUDE.md"}]`), false); err != nil {
		t.Fatal(err)
	}
	token, _ := mcpManual(t, owner, srv, "read")
	session := mcpSession(t, srv, token)
	out := mcpData(t, session, "reet_list_setups", map[string]any{})
	saved, _ := out["saved"].([]any)
	if len(saved) != 1 {
		t.Fatalf("saved: %v", out)
	}
	row := saved[0].(map[string]any)
	files, _ := row["files"].([]any)
	if row["name"] != "work" || row["source_host"] != "up-box" || row["read_at"] != 42.0 || len(files) != 1 {
		t.Fatalf("the saved setup: %v", row)
	}
	file := files[0].(map[string]any)
	if file["agent"] != "claude" || file["kind"] != "instructions" || file["name"] != "CLAUDE.md" || file["bytes"] != 11.0 || file["label"] != nil {
		t.Fatalf("the file: %v", file)
	}
	if raw := fmt.Sprint(out); strings.Contains(raw, "SECRET-TEXT") || strings.Contains(raw, "/home/src") {
		t.Fatalf("the list carries text or a path: %s", raw)
	}
	if profiles, ok := out["profiles"].([]any); !ok || len(profiles) != 0 {
		t.Fatalf("profiles: %v", out["profiles"])
	}
	// A read-only connection has all three, and they are reads.
	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, tool := range tools.Tools {
		switch tool.Name {
		case "reet_list_setups", "reet_compare_setup", "reet_get_setup_copy":
			found[tool.Name] = tool.Annotations.ReadOnlyHint && strings.HasSuffix(tool.Description, "Does not change any machine. Returns {data: object} as structured content and text.")
		}
	}
	if len(found) != 3 || !found["reet_list_setups"] || !found["reet_compare_setup"] || !found["reet_get_setup_copy"] {
		t.Fatalf("setup tools on a read connection: %v", found)
	}
}
