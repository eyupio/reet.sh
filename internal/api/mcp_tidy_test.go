package api

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/ref"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func mcpData(t *testing.T, session *mcp.ClientSession, name string, args map[string]any) map[string]any {
	t.Helper()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if result.IsError {
		t.Fatalf("%s returned an error: %s", name, toolText(result))
	}
	structured, ok := result.StructuredContent.(map[string]any)
	if !ok {
		t.Fatalf("%s: unexpected structured content %T", name, result.StructuredContent)
	}
	data, ok := structured["data"].(map[string]any)
	if !ok {
		t.Fatalf("%s: missing data", name)
	}
	return data
}

func mcpError(t *testing.T, session *mcp.ClientSession, name string, args map[string]any) string {
	t.Helper()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return err.Error()
	}
	if !result.IsError {
		t.Fatalf("%s unexpectedly succeeded: %+v", name, result.StructuredContent)
	}
	return toolText(result)
}

func toolText(result *mcp.CallToolResult) string {
	for _, content := range result.Content {
		if text, ok := content.(*mcp.TextContent); ok {
			return text.Text
		}
	}
	return ""
}

func TestMCPTidyTools(t *testing.T) {
	t.Parallel()
	ts, st, browser, uid := mcpAccounts(t)
	if _, err := st.UpsertLocalFor(uid, "seo-audit", store.Patch{}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertLocalFor(uid, "svg-logo-designer", store.Patch{}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertLocalFor(uid, "web-design-builder", store.Patch{}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetMeta("local/svg-logo-designer", "SVG Logo Designer", "", 0, 0, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.SetMeta("local/web-design-builder", "Web Design Builder", "", 0, 0, nil); err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{"rknall/claude-skills/svg-logo-designer", "rknall/claude-skills/web-design-builder", "rknall/claude-skills/svg-logo-designer-copy"} {
		rf, err := ref.Parse(input)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := legacyShelfCopy(t, st, uid, rf); err != nil {
			t.Fatal(err)
		}
		name := "SVG Logo Designer"
		if strings.Contains(input, "web-design") {
			name = "Web Design Builder"
		}
		if err := st.SetMeta(rf.ID, name, "", 0, 0, nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, host := range []string{"container-a", "container-b"} {
		if err := st.TouchEnvironmentFor(uid, host, "reet-server", "", ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.RecordEnvironmentFor(uid, "demo/skills/private", "busy-host", "claude", "", "/skills", ""); err != nil {
		t.Fatal(err)
	}

	token, _ := mcpManual(t, browser, ts, "write")
	session := mcpSession(t, ts, token)

	envs := mcpData(t, session, "reet_list_environments", map[string]any{"agent": "reet-server", "empty_only": true, "limit": 100})
	envItems := envs["items"].([]any)
	if len(envItems) != 2 {
		t.Fatalf("empty reet-server environments: %+v", envItems)
	}
	ids := []string{}
	for _, item := range envItems {
		ids = append(ids, item.(map[string]any)["id"].(string))
	}

	preview := mcpData(t, session, "reet_delete_environment", map[string]any{"ids": ids})
	if preview["dry_run"] != true || len(preview["would_delete"].([]any)) != 2 {
		t.Fatalf("environment dry run: %+v", preview)
	}
	deleted := mcpData(t, session, "reet_delete_environment", map[string]any{"ids": ids, "dry_run": false, "confirm": true})
	if int(deleted["deleted"].(float64)) != 2 {
		t.Fatalf("environment delete: %+v", deleted)
	}
	busyEnvs := mcpData(t, session, "reet_list_environments", map[string]any{"agent": "claude", "empty_only": false, "limit": 100})
	busyID := busyEnvs["items"].([]any)[0].(map[string]any)["id"].(string)
	blocked := mcpError(t, session, "reet_delete_environment", map[string]any{"id": busyID, "dry_run": false, "confirm": true})
	if !strings.Contains(blocked, "environment_has_skills") {
		t.Fatalf("non-empty delete should be refused with a specific code: %s", blocked)
	}
	confirmRequired := mcpError(t, session, "reet_delete_environment", map[string]any{"id": busyID, "dry_run": false})
	if !strings.Contains(confirmRequired, "confirm_required") {
		t.Fatalf("missing confirmation error: %s", confirmRequired)
	}
	forced := mcpData(t, session, "reet_delete_environment", map[string]any{"id": busyID, "dry_run": false, "confirm": true, "force": true})
	if int(forced["deleted"].(float64)) != 1 {
		t.Fatalf("forced delete: %+v", forced)
	}

	// Merge two empty reports back together.
	for _, host := range []string{"merge-from", "merge-to"} {
		if err := st.TouchEnvironmentFor(uid, host, "claude", "", ""); err != nil {
			t.Fatal(err)
		}
	}
	mergedEnvs := mcpData(t, session, "reet_list_environments", map[string]any{"host": "merge-from"})
	fromID := mergedEnvs["items"].([]any)[0].(map[string]any)["id"].(string)
	toEnvs := mcpData(t, session, "reet_list_environments", map[string]any{"host": "merge-to"})
	toID := toEnvs["items"].([]any)[0].(map[string]any)["id"].(string)
	mergePreview := mcpData(t, session, "reet_merge_environments", map[string]any{"from_id": fromID, "to_id": toID})
	if mergePreview["dry_run"] != true {
		t.Fatalf("merge preview: %+v", mergePreview)
	}
	mergeApplied := mcpData(t, session, "reet_merge_environments", map[string]any{"from_id": fromID, "to_id": toID, "dry_run": false, "confirm": true})
	if mergeApplied["dry_run"] != false {
		t.Fatalf("merge apply: %+v", mergeApplied)
	}

	list := mcpData(t, session, "reet_create_list", map[string]any{"name": "Tidy list"})
	listID := int(list["id"].(float64))
	addedLocal := mcpData(t, session, "reet_add_list_skill", map[string]any{"list_id": listID, "id": "local/seo-audit"})
	if int(addedLocal["skillCount"].(float64)) != 1 {
		t.Fatalf("local skill was not added: %+v", addedLocal)
	}
	ambiguous := mcpError(t, session, "reet_add_list_skill", map[string]any{"list_id": listID, "id": "SVG Logo Designer"})
	if !strings.Contains(ambiguous, "ambiguous_skill_id") {
		t.Fatalf("ambiguous id error: %s", ambiguous)
	}
	members := mcpJSON(t, browser, ts, "POST", "/api/v2/lists", map[string]any{"name": "Shared", "visibility": "members"}, 200)
	membersID := int(members["id"].(float64))
	localRefused := mcpError(t, session, "reet_add_list_skill", map[string]any{"list_id": membersID, "id": "local/seo-audit"})
	if !strings.Contains(localRefused, "local_skill_not_allowed_in_list") {
		t.Fatalf("local shared-list error: %s", localRefused)
	}
	bulkLocal := mcpData(t, session, "reet_bulk_update_skills", map[string]any{"ids": []string{"local/seo-audit"}, "add_to_list_id": membersID})
	bulkResults := bulkLocal["results"].([]any)
	if int(bulkLocal["failed"].(float64)) != 1 || bulkResults[0].(map[string]any)["code"] != "local_skill_not_allowed_in_list" {
		t.Fatalf("bulk local shared-list bypass: %+v", bulkLocal)
	}

	batch := mcpData(t, session, "reet_add_list_skills", map[string]any{"list_id": listID, "inputs": []map[string]any{
		{"id": "local/svg-logo-designer", "note": "local copy"},
		{"id": "missing/skill"},
		{"input": "rknall/claude-skills/svg-logo-designer"},
	}})
	if int(batch["added"].(float64)) != 2 || int(batch["failed"].(float64)) != 1 {
		t.Fatalf("batch list add: %+v", batch)
	}
	removed := mcpData(t, session, "reet_remove_list_skill", map[string]any{"list_id": listID, "id": "local/seo-audit"})
	if int(removed["skillCount"].(float64)) != 2 {
		t.Fatalf("remove list skill: %+v", removed)
	}
	updatedList := mcpData(t, session, "reet_update_list", map[string]any{"list_id": listID, "name": "Tidy renamed", "description": "changed"})
	if updatedList["name"] != "Tidy renamed" {
		t.Fatalf("update list: %+v", updatedList)
	}
	deletePreview := mcpData(t, session, "reet_delete_list", map[string]any{"list_id": listID})
	if deletePreview["dry_run"] != true {
		t.Fatalf("delete list preview: %+v", deletePreview)
	}
	mcpData(t, session, "reet_delete_list", map[string]any{"list_id": listID, "dry_run": false, "confirm": true})

	tag := mcpData(t, session, "reet_create_tag", map[string]any{"name": "Tidy tag"})
	tagID := int(tag["id"].(float64))
	bulk := mcpData(t, session, "reet_bulk_update_skills", map[string]any{
		"ids": []string{"local/seo-audit", "demo/skills/private"}, "add_tags": []string{"Bulk"}, "status": "active",
	})
	if int(bulk["updated"].(float64)) != 2 || int(bulk["failed"].(float64)) != 0 {
		t.Fatalf("bulk update: %+v", bulk)
	}
	previewBulk := mcpData(t, session, "reet_bulk_update_skills", map[string]any{"filter": map[string]any{"untagged": true}, "add_tags": []string{"Tidy"}, "dry_run": true})
	if previewBulk["dry_run"] != true {
		t.Fatalf("bulk dry run: %+v", previewBulk)
	}
	renamed := mcpData(t, session, "reet_rename_tag", map[string]any{"tag_id": tagID, "name": "Tidy renamed tag"})
	if int(renamed["affected"].(float64)) != 0 {
		t.Fatalf("rename tag: %+v", renamed)
	}
	tagPreview := mcpData(t, session, "reet_delete_tag", map[string]any{"tag_id": tagID})
	if tagPreview["dry_run"] != true {
		t.Fatalf("delete tag preview: %+v", tagPreview)
	}
	tagDeleted := mcpData(t, session, "reet_delete_tag", map[string]any{"tag_id": tagID, "dry_run": false, "confirm": true})
	if tagDeleted["deleted"] != true {
		t.Fatalf("delete tag: %+v", tagDeleted)
	}

	duplicates := mcpData(t, session, "reet_find_duplicates", map[string]any{})
	groups := duplicates["groups"].([]any)
	foundSVG, foundWeb := false, false
	for _, raw := range groups {
		group := raw.(map[string]any)
		ids := []string{}
		for _, skill := range group["skills"].([]any) {
			ids = append(ids, skill.(map[string]any)["id"].(string))
		}
		joined := strings.Join(ids, " ")
		if strings.Contains(joined, "local/svg-logo-designer") && strings.Contains(joined, "rknall/claude-skills/svg-logo-designer") {
			foundSVG = true
		}
		if strings.Contains(joined, "local/web-design-builder") && strings.Contains(joined, "rknall/claude-skills/web-design-builder") {
			foundWeb = true
		}
	}
	// The web design skill's local row joined its library item, so the two
	// are one skill and not a duplicate; the svg one has a separate copy too.
	if !foundSVG || foundWeb {
		t.Fatalf("duplicate groups: svg=%v web=%v %+v", foundSVG, foundWeb, groups)
	}

	events := mcpData(t, session, "reet_list_events", map[string]any{"source": "mcp", "action": "bulk-update", "limit": 10})
	if len(events["events"].([]any)) == 0 {
		t.Fatalf("no MCP audit events: %+v", events)
	}
	detail := events["events"].([]any)[0].(map[string]any)["detail"].(string)
	if !strings.Contains(detail, "Desktop test") {
		t.Fatalf("MCP client name missing from event detail: %s", detail)
	}

	readToken, _ := mcpManual(t, browser, ts, "read")
	readSession := mcpSession(t, ts, readToken)
	tools, err := readSession.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		if tool.Name == "reet_bulk_update_skills" || tool.Name == "reet_delete_environment" {
			t.Fatalf("read-only connection discovered write tool %s", tool.Name)
		}
	}
	if _, err := readSession.CallTool(context.Background(), &mcp.CallToolParams{Name: "reet_bulk_update_skills", Arguments: map[string]any{"ids": []string{"local/seo-audit"}, "liked": true}}); err == nil {
		t.Fatal("read-only connection called a new write tool")
	}
}

func TestMCPCompactSkillsFitsOnePage(t *testing.T) {
	t.Parallel()
	ts, st, browser, uid := mcpAccounts(t)
	for i := 0; i < 64; i++ {
		if _, err := st.UpsertLocalFor(uid, fmt.Sprintf("compact-skill-%03d", i), store.Patch{}); err != nil {
			t.Fatal(err)
		}
	}
	token, _ := mcpManual(t, browser, ts, "write")
	session := mcpSession(t, ts, token)
	data := mcpData(t, session, "reet_list_skills", map[string]any{"compact": true, "limit": 100})
	if int(data["count"].(float64)) != 65 || int(data["total_count"].(float64)) != 65 {
		t.Fatalf("compact page did not return every skill: count=%v total=%v", data["count"], data["total_count"])
	}
	if data["has_more"] != false {
		t.Fatalf("compact page still has more: %+v", data)
	}
	if _, ok := data["truncated"]; ok {
		t.Fatalf("compact page truncated: %+v", data)
	}
	first := data["items"].([]any)[0].(map[string]any)
	for _, key := range []string{"id", "name", "source", "sourceType", "status", "liked", "tags", "environment_count"} {
		if _, ok := first[key]; !ok {
			t.Fatalf("compact item missing %s: %+v", key, first)
		}
	}
	// The retired stage flags are not part of the compact shape any more.
	for _, key := range []string{"stage", "bookmarked"} {
		if _, ok := first[key]; ok {
			t.Fatalf("compact item still has %s: %+v", key, first)
		}
	}
	if _, ok := first["notes"]; ok {
		t.Fatalf("compact item leaked notes: %+v", first)
	}
}

// legacyShelfCopy puts a source on the shelf the way rows from before names
// were unique sit there, for fixtures that hold more than one source of a
// name: UpsertFor now refuses the second. It writes through its own
// connection, as the store keeps its own private.
func legacyShelfCopy(t *testing.T, st *store.Store, uid int64, r ref.Ref) (store.Skill, error) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(st.Dir(), "reet.db")+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	at := time.Now().UnixMilli()
	if _, err = db.Exec(`INSERT INTO skills(id,source,slug,source_type,url,name,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(id) DO NOTHING`, r.ID, r.Source, r.Slug, r.SourceType, r.URL, r.Slug, at, at); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO shelf(user_id,skill_id,liked,notes,created_at,updated_at) VALUES(?,?,0,'',?,?)`, uid, r.ID, at, at); err != nil {
		t.Fatal(err)
	}
	sk, ok, err := st.GetFor(uid, r.ID)
	if err != nil || !ok {
		t.Fatal("legacy shelf copy missing", err)
	}
	return sk, nil
}

// A change that did not reach a machine is readable by an agent, and a refused
// retry or keep reaches it as the route's own sentence.
func TestMCPSyncStatusAndAction(t *testing.T) {
	ts, st, browser, uid := mcpAccounts(t)
	token, _ := mcpManual(t, browser, ts, "write")
	session := mcpSession(t, ts, token)
	a, _, err := st.EnrollSyncAgent(uid, "laptop", "test")
	if err != nil {
		t.Fatal(err)
	}
	status := mcpData(t, session, "reet_get_sync_status", map[string]any{})
	machines, _ := status["machines"].([]any)
	if len(machines) != 1 {
		t.Fatalf("status: %+v", status)
	}
	m := machines[0].(map[string]any)
	if m["host"] != "laptop" || m["state"] != "needs-update" || status["new_on_machines"] == nil || status["work"] == nil || status["activity"] != nil {
		t.Fatalf("status: %+v", status)
	}
	if text := mcpError(t, session, "reet_sync_action", map[string]any{"action": "retry", "agent_id": a.ID, "names": []string{"demo"}}); !strings.Contains(text, "Update reet on laptop to keep its skills in sync.") || strings.Contains(text, "check resource IDs") {
		t.Fatal(text)
	}
	if text := mcpError(t, session, "reet_sync_action", map[string]any{"action": "keep", "names": []string{"demo"}}); !strings.Contains(text, "demo is not new on any machine.") {
		t.Fatal(text)
	}
	if text := mcpError(t, session, "reet_sync_action", map[string]any{"action": "retry", "names": []string{"demo"}}); text != "retry needs agent_id, the machine to ask." {
		t.Fatal(text)
	}
	if text := mcpError(t, session, "reet_sync_action", map[string]any{"action": "retry", "agent_id": "nope", "names": []string{"demo"}}); !strings.Contains(text, "machine_not_found") {
		t.Fatal(text)
	}
	// A read-only connection is offered the read and not the write.
	readToken, _ := mcpManual(t, browser, ts, "read")
	tools, err := mcpSession(t, ts, readToken).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	offered := map[string]bool{}
	for _, tool := range tools.Tools {
		offered[tool.Name] = true
	}
	if !offered["reet_get_sync_status"] || offered["reet_sync_action"] {
		t.Fatalf("read connection offered: status=%v action=%v", offered["reet_get_sync_status"], offered["reet_sync_action"])
	}
}
