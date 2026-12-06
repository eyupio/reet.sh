package setup

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func TestFleetAllowlistDropsModelDefaultsAndCommandFields(t *testing.T) {
	cases := []struct {
		agent, base string
		want        []string
	}{
		{"claude", "settings.json", []string{"alwaysThinkingEnabled", "cleanupPeriodDays", "forceLoginMethod", "includeCoAuthoredBy", "outputStyle", "permissions"}},
		{"claude", ".claude.json", nil},
		{"claude", "settings.local.json", nil},
		{"codex", "config.toml", []string{"approval_policy", "file_opener", "hide_agent_reasoning", "sandbox_mode", "tools"}},
		{"opencode", "opencode.json", []string{"autoupdate", "compaction", "default_agent", "disabled_providers", "enabled_providers", "instructions", "permission", "share", "theme", "watcher"}},
		{"pi", "settings.json", []string{"theme"}},
		{"cursor", "mcp.json", nil},
	}
	for _, c := range cases {
		if got := FleetSettingsFields(c.agent, c.base); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %s: %v, want %v", c.agent, c.base, got, c.want)
		}
	}
	// The fleet allowlist never takes a model default.
	model := []byte(`{"model":"m","permissions":{"allow":["Read"]}}`)
	if err := ValidateFleetSettings("claude", "json", "settings.json", model); err == nil {
		t.Fatal("the fleet allowlist took a model default")
	}
	for _, refused := range []string{`{"formatter":{}}`, `{"small_model":"x"}`} {
		if ValidateFleetSettings("opencode", "json", "opencode.json", []byte(refused)) == nil {
			t.Fatalf("opencode took %s", refused)
		}
	}
	if ValidateFleetSettings("pi", "json", "settings.json", []byte(`{"packages":["x"]}`)) == nil {
		t.Fatal("pi took packages")
	}
	if ValidateFleetSettings("codex", "toml", "config.toml", []byte("model_reasoning_effort = \"high\"\n")) == nil {
		t.Fatal("codex took a model default")
	}
	if err := ValidateFleetSettings("codex", "toml", "config.toml", []byte("approval_policy = \"never\"\n")); err != nil {
		t.Fatalf("codex approval policy: %v", err)
	}
}

func TestFleetWideningPerAgent(t *testing.T) {
	list := func(v ...string) []any {
		out := []any{}
		for _, s := range v {
			out = append(out, s)
		}
		return out
	}
	perm := func(kv ...any) map[string]any {
		m := map[string]any{}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1]
		}
		return m
	}
	cases := []struct {
		name          string
		agent         string
		before, after map[string]any
		widens        bool
	}{
		{"claude new allow rule", "claude", perm("permissions", perm("allow", list("Read"))), perm("permissions", perm("allow", list("Read", "Bash"))), true},
		{"claude allow rule into an empty file", "claude", map[string]any{}, perm("permissions", perm("allow", list("Read"))), true},
		{"claude fewer allow rules", "claude", perm("permissions", perm("allow", list("Read", "Bash"))), perm("permissions", perm("allow", list("Read"))), false},
		{"claude deny dropped", "claude", perm("permissions", perm("deny", list("Bash"))), perm("permissions", perm()), true},
		{"claude deny added", "claude", perm("permissions", perm()), perm("permissions", perm("deny", list("Bash"))), false},
		{"claude ask dropped", "claude", perm("permissions", perm("ask", list("Bash"))), perm("permissions", perm("ask", list())), true},
		{"claude bypass mode", "claude", perm("permissions", perm("defaultMode", "default")), perm("permissions", perm("defaultMode", "bypassPermissions")), true},
		{"claude plan mode", "claude", perm("permissions", perm("defaultMode", "acceptEdits")), perm("permissions", perm("defaultMode", "plan")), false},
		{"claude unknown mode", "claude", perm("permissions", perm()), perm("permissions", perm("defaultMode", "something")), true},
		{"claude extra directory", "claude", perm("permissions", perm()), perm("permissions", perm("additionalDirectories", list("/srv"))), true},
		{"claude untouched", "claude", perm("permissions", perm("allow", list("Read"))), perm("outputStyle", "x"), false},
		{"codex never asks", "codex", perm("approval_policy", "on-request"), perm("approval_policy", "never"), true},
		{"codex asks more", "codex", perm("approval_policy", "never"), perm("approval_policy", "untrusted"), false},
		{"codex policy where none was", "codex", map[string]any{}, perm("approval_policy", "on-request"), true},
		{"codex full access", "codex", perm("sandbox_mode", "workspace-write"), perm("sandbox_mode", "danger-full-access"), true},
		{"codex read only", "codex", perm("sandbox_mode", "workspace-write"), perm("sandbox_mode", "read-only"), false},
		{"opencode allow everything", "opencode", perm("permission", "ask"), perm("permission", "allow"), true},
		{"opencode new allow tool", "opencode", perm("permission", perm("edit", "ask")), perm("permission", perm("edit", "ask", "bash", "allow")), true},
		{"opencode new ask tool", "opencode", perm("permission", perm("edit", "ask")), perm("permission", perm("edit", "ask", "bash", "ask")), false},
		{"opencode deny dropped", "opencode", perm("permission", perm("bash", perm("rm *", "deny"))), perm("permission", perm("bash", perm())), true},
		{"opencode shares sessions by itself", "opencode", perm("share", "disabled"), perm("share", "auto"), true},
		{"opencode sharing turned off", "opencode", perm("share", "auto"), perm("share", "disabled"), false},
		{"opencode sharing off in a new file", "opencode", map[string]any{}, perm("share", "disabled"), false},
		{"opencode manual sharing in a new file", "opencode", map[string]any{}, perm("share", "manual"), true},
		{"opencode instructions from an address", "opencode", perm("instructions", list()), perm("instructions", list("https://example.test/rules.md")), true},
		{"opencode same instructions", "opencode", perm("instructions", list("a.md")), perm("instructions", list("a.md"), "theme", "dark"), false},
		{"opencode default agent", "opencode", perm("default_agent", "plan"), perm("default_agent", "build"), true},
		{"opencode updates itself", "opencode", perm("autoupdate", false), perm("autoupdate", true), true},
		{"opencode stops updating itself", "opencode", perm("autoupdate", true), perm("autoupdate", false), false},
		{"opencode no updates in a new file", "opencode", map[string]any{}, perm("autoupdate", false), false},
		{"opencode another provider", "opencode", perm("enabled_providers", list("a")), perm("enabled_providers", list("a", "b")), true},
		{"opencode provider no longer disabled", "opencode", perm("disabled_providers", list("a")), perm("disabled_providers", list()), true},
		{"codex web search", "codex", perm("tools", perm("web_search", false)), perm("tools", perm("web_search", true)), true},
		{"codex same tools", "codex", perm("tools", perm("web_search", true)), perm("tools", perm("web_search", true)), false},
		{"opencode deny everything", "opencode", perm("permission", "allow"), perm("permission", "deny"), false},
		{"pi has no permissions", "pi", map[string]any{}, perm("theme", "dark"), false},
	}
	for _, c := range cases {
		got := len(fleetWidens(c.agent, c.before, c.after)) > 0
		if got != c.widens {
			t.Errorf("%s: widens %v, want %v", c.name, got, c.widens)
		}
	}
}

// fleetSource writes a source machine's setup and returns its report.
func fleetSource(t *testing.T) Report {
	t.Helper()
	e := fixture(t)
	writeConfig(t, filepath.Join(e.home, ".claude", "CLAUDE.md"), "Use British spelling.\nRun the tests.\n")
	writeConfig(t, filepath.Join(e.home, ".claude", "settings.json"), `{"model":"big","permissions":{"allow":["Read","Bash(go test:*)"]},"outputStyle":"plain","hooks":{"x":"y"},"env":{"K":"v"},"enabledMcpjsonServers":["a"]}`)
	writeConfig(t, filepath.Join(e.home, ".claude.json"), `{"permissions":{"allow":["Read"]},"oauthAccount":{"x":"y"}}`)
	writeConfig(t, filepath.Join(e.home, ".codex", "config.toml"), "model = \"m\"\napproval_policy = \"on-request\"\n[mcp_servers.x]\ncommand = \"x\"\n")
	writeConfig(t, filepath.Join(e.home, ".pi", "agent", "settings.json"), `{"defaultModel":"m","packages":["p"]}`)
	r, err := discover(e)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func itemNamed(t *testing.T, items []terminalproto.SetupItem, agent, name string) terminalproto.SetupItem {
	t.Helper()
	for _, item := range items {
		if item.Agent == agent && item.Name == name {
			return item
		}
	}
	t.Fatalf("no %s %s in %+v", agent, name, items)
	return terminalproto.SetupItem{}
}

func TestReadFleetCarriesOnlyAllowlistedGlobalSetup(t *testing.T) {
	items, _, err := readFleet(fleetSource(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("items: %+v", items)
	}
	md := itemNamed(t, items, "claude", "CLAUDE.md")
	if md.Kind != "instructions" || md.Format != "text" || md.Content != "Use British spelling.\nRun the tests.\n" || md.SHA256 != terminalproto.SetupItemSHA256(md.Content) || md.Scope != "global" {
		t.Fatalf("instructions: %+v", md)
	}
	settings := itemNamed(t, items, "claude", "settings.json")
	for _, never := range []string{"model", "hooks", "env", "enabledMcpjsonServers", "big"} {
		if strings.Contains(settings.Content, never) {
			t.Fatalf("settings carried %q: %s", never, settings.Content)
		}
	}
	if !strings.Contains(settings.Content, "Bash(go test:*)") || !strings.Contains(settings.Content, "outputStyle") {
		t.Fatalf("settings: %s", settings.Content)
	}
	codex := itemNamed(t, items, "codex", "config.toml")
	if codex.Format != "toml" || strings.Contains(codex.Content, "mcp") || strings.Contains(codex.Content, "model") || !strings.Contains(codex.Content, "approval_policy") {
		t.Fatalf("codex: %+v", codex)
	}
	if err := CheckFleetItems(items); err != nil {
		t.Fatalf("own read does not pass its own check: %v", err)
	}
}

func TestReadFleetRefusesCredentialWithoutEchoingIt(t *testing.T) {
	e := fixture(t)
	token := "ghp_" + strings.Repeat("A1b2", 9)
	writeConfig(t, filepath.Join(e.home, ".codex", "AGENTS.md"), "Use this: "+token+"\n")
	r, err := discover(e)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = readFleet(r)
	var refusal *FleetRefusal
	if !errors.As(err, &refusal) || refusal.Reason != "credential" || refusal.Agent != "codex" || refusal.Name != "AGENTS.md" {
		t.Fatalf("refusal: %v", err)
	}
	if strings.Contains(err.Error(), token) {
		t.Fatal("the refusal echoed the credential")
	}
	// The controller's check refuses the same item, also without echoing it.
	item := terminalproto.SetupItem{Agent: "codex", Scope: "global", Kind: "instructions", Name: "AGENTS.md", Format: "text", Content: token}
	item.SHA256 = terminalproto.SetupItemSHA256(item.Content)
	err = CheckFleetItems([]terminalproto.SetupItem{item})
	if !errors.As(err, &refusal) || refusal.Reason != "credential" || strings.Contains(err.Error(), token) {
		t.Fatalf("check: %v", err)
	}
}

// A password written into an approved command refuses the read and names the
// settings file, so the person knows which file to edit.
func TestReadFleetRefusesAPasswordInAnApprovedCommand(t *testing.T) {
	e := fixture(t)
	writeConfig(t, filepath.Join(e.home, ".claude", "settings.json"), `{"permissions":{"allow":["Bash(PGPASSWORD=Sup3r`+`S3cretPassw0rd psql)"]}}`)
	r, err := discover(e)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = readFleet(r)
	var refusal *FleetRefusal
	if !errors.As(err, &refusal) || refusal.Reason != "credential" || refusal.Agent != "claude" || refusal.Name != "settings.json" {
		t.Fatalf("refusal: %v", err)
	}
	if strings.Contains(err.Error(), "Sup3rS3cret") {
		t.Fatal("the refusal echoed the password")
	}
}

func TestFleetRefusesMoreCredentialShapes(t *testing.T) {
	text := func(content string) terminalproto.SetupItem {
		item := terminalproto.SetupItem{Agent: "codex", Scope: "global", Kind: "instructions", Name: "AGENTS.md", Format: "text", Content: content}
		item.SHA256 = terminalproto.SetupItemSHA256(content)
		return item
	}
	allow := func(rule string) terminalproto.SetupItem {
		return settingsItem(t, "claude", "settings.json", "json", `{"permissions":{"allow":[`+strconv.Quote(rule)+`]}}`)
	}
	refused := []terminalproto.SetupItem{
		text("xoxb-" + "123456789012-1234567890123-AbCdEfGhIjKlMnOpQrStUvWx"),
		text("glpat-" + "AbCdEfGhIjKlMnOpQrSt"),
		text("sk_live_" + "AbCdEfGhIjKlMnOpQrStUvWx"),
		text("npm_" + "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789"),
		text("hf_" + "AbCdEfGhIjKlMnOpQrStUvWxYz01234567"),
		text("Bearer " + "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.c2lnbmF0dXJlc2lnbmF0dXJl"),
		allow("Bash(PGPASSWORD=Sup3r" + "S3cretPassw0rd psql -h db.example.test)"),
		allow("Bash(mytool --token=abcd1234" + "efgh5678 sync)"),
		allow(`Bash(curl -H "Authorization: Bearer 0123456789abcdef` + `0123456789abcdef" https://api.example.test)`),
		allow("Bash(git clone https://deploy:Sup3r" + "S3cretPassw0rd@git.example.test/repo.git)"),
	}
	for _, item := range refused {
		err := CheckFleetItems([]terminalproto.SetupItem{item})
		var refusal *FleetRefusal
		if !errors.As(err, &refusal) || refusal.Reason != "credential" || refusal.Name != item.Name {
			t.Errorf("%s %q: %v", item.Name, item.Content, err)
			continue
		}
		if strings.Contains(err.Error(), item.Content) {
			t.Errorf("%s: the refusal echoed the text", item.Name)
		}
	}
	// A placeholder in an instruction file, and an ordinary approved command, are copied.
	kept := []terminalproto.SetupItem{
		text("Run PGPASSWORD=your-password-here psql\n"),
		text("DATABASE_URL=postgres://user:password@localhost/app\n"),
		allow("Bash(go test:*)"),
		allow("Bash(ssh deploy@host.example.test uptime)"),
	}
	for _, item := range kept {
		if err := CheckFleetItems([]terminalproto.SetupItem{item}); err != nil {
			t.Errorf("%s %q: %v", item.Name, item.Content, err)
		}
	}
}

func fleetTarget(t *testing.T) (environment, Report) {
	t.Helper()
	e := fixture(t)
	r, err := discover(e)
	if err != nil {
		t.Fatal(err)
	}
	return e, r
}

func rediscover(t *testing.T, e environment) Report {
	t.Helper()
	r, err := discover(e)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestPlanFleetMapsByNameIgnoringSourcePathsAndBlocksSymlinks(t *testing.T) {
	items, _, err := readFleet(fleetSource(t))
	if err != nil {
		t.Fatal(err)
	}
	for i := range items {
		items[i].Label = "/somewhere/else/" + items[i].Name
	}
	e, _ := fleetTarget(t)
	// The target's Claude instructions are a symlink: blocked, never followed.
	mkdir(t, filepath.Join(e.home, ".claude"))
	outside := filepath.Join(t.TempDir(), "outside.md")
	writeConfig(t, outside, "elsewhere\n")
	if err := os.Symlink(outside, filepath.Join(e.home, ".claude", "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	plan, err := planFleet(rediscover(t, e), items)
	if err != nil {
		t.Fatal(err)
	}
	states := map[string]string{}
	for _, f := range plan.Files {
		states[f.Agent+" "+f.Name] = f.State
		if f.Destination != "" && !strings.HasPrefix(f.Destination, e.home) {
			t.Fatalf("destination outside the target's own locations: %+v", f)
		}
	}
	want := map[string]string{"claude CLAUDE.md": "blocked", "claude settings.json": "create", "codex config.toml": "create"}
	if !reflect.DeepEqual(states, want) {
		t.Fatalf("states %v, want %v", states, want)
	}
	if _, err := applyFleet(rediscover(t, e), t.TempDir(), "fleet-test", plan.Fingerprint, items); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(outside); string(data) != "elsewhere\n" {
		t.Fatal("the symlink's target was written")
	}
	if _, err := os.Stat("/somewhere/else"); err == nil {
		t.Fatal("a source path was used")
	}
	// An instruction item never lands on a settings file of the same name.
	bad := terminalproto.SetupItem{Agent: "codex", Scope: "global", Kind: "instructions", Name: "config.toml", Format: "text", Content: "x"}
	bad.SHA256 = terminalproto.SetupItemSHA256(bad.Content)
	plan, err = planFleet(rediscover(t, e), []terminalproto.SetupItem{bad})
	if err != nil || plan.Files[0].State != "blocked" || plan.Files[0].Reason != "no_location" {
		t.Fatalf("instructions onto settings: %+v %v", plan.Files, err)
	}
}

func settingsItem(t *testing.T, agent, name, format, content string) terminalproto.SetupItem {
	t.Helper()
	item := terminalproto.SetupItem{Agent: agent, Scope: "global", Kind: "settings", Name: name, Format: format, Content: content}
	item.SHA256 = terminalproto.SetupItemSHA256(content)
	return item
}

func TestApplyFleetMergesFieldsKeepsTargetFieldsAndUndoes(t *testing.T) {
	e, _ := fleetTarget(t)
	path := filepath.Join(e.home, ".claude", "settings.json")
	original := `{"theme":"dark","hooks":{"PreToolUse":[]},"permissions":{"allow":["Read"]},"outputStyle":"plain"}`
	writeConfig(t, path, original)
	mdPath := filepath.Join(e.home, ".claude", "CLAUDE.md")
	writeConfig(t, mdPath, "Old line.\nKept line.\n")
	items := []terminalproto.SetupItem{
		settingsItem(t, "claude", "settings.json", "json", `{"permissions":{"allow":["Read","Bash"]},"outputStyle":"plain","cleanupPeriodDays":30}`),
		{Agent: "claude", Scope: "global", Kind: "instructions", Name: "CLAUDE.md", Format: "text", Content: "Kept line.\nNew line.\n"},
	}
	items[1].SHA256 = terminalproto.SetupItemSHA256(items[1].Content)
	plan, err := planFleet(rediscover(t, e), items)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := planFleet(rediscover(t, e), items)
	if again.Fingerprint != plan.Fingerprint || len(plan.Fingerprint) != 64 {
		t.Fatalf("fingerprint not stable: %s %s", plan.Fingerprint, again.Fingerprint)
	}
	var settings, md terminalproto.SetupFilePlan
	for _, f := range plan.Files {
		if f.Kind == "settings" {
			settings = f
		} else {
			md = f
		}
	}
	if settings.State != "merge" || !reflect.DeepEqual(settings.Fields, []string{"cleanupPeriodDays", "permissions"}) || !reflect.DeepEqual(settings.Widens, []string{"permissions"}) {
		t.Fatalf("settings plan: %+v", settings)
	}
	if md.State != "merge" || !reflect.DeepEqual(md.Added, []string{"New line."}) || !reflect.DeepEqual(md.Removed, []string{"Old line."}) {
		t.Fatalf("instructions plan: %+v", md)
	}
	journals := t.TempDir()
	id, err := applyFleet(rediscover(t, e), journals, "fleet-batch1", plan.Fingerprint, items)
	if err != nil {
		t.Fatal(err)
	}
	if !terminalproto.ValidSetupJournal(id) {
		t.Fatalf("journal id %q", id)
	}
	merged, err := parseSource(mustRead(t, path), "json")
	if err != nil {
		t.Fatal(err)
	}
	if merged["theme"] != "dark" || merged["hooks"] == nil || !sameValue(merged["cleanupPeriodDays"], 30) {
		t.Fatalf("target-only fields were not kept: %v", merged)
	}
	if !sameValue(merged["permissions"], map[string]any{"allow": []any{"Read", "Bash"}}) {
		t.Fatalf("permissions: %v", merged["permissions"])
	}
	if string(mustRead(t, mdPath)) != "Kept line.\nNew line.\n" {
		t.Fatal("instructions not replaced")
	}
	// The journal is one reet setup journals lists.
	list, err := ListRestoreJournals(journals)
	if err != nil || len(list.Journals) != 1 || list.Journals[0].State != "completed" {
		t.Fatalf("journals: %+v %v", list, err)
	}
	// A repeated apply after a lost reply returns the same journal and writes nothing.
	repeat, err := applyFleet(rediscover(t, e), journals, "fleet-batch1", plan.Fingerprint, items)
	if err != nil || repeat != id {
		t.Fatalf("repeat: %q %v", repeat, err)
	}
	// Now everything is unchanged.
	after, _ := planFleet(rediscover(t, e), items)
	for _, f := range after.Files {
		if f.State != "unchanged" {
			t.Fatalf("after apply: %+v", f)
		}
	}
	var refusal *FleetRefusal
	if _, err := applyFleet(rediscover(t, e), journals, "fleet-batch2", after.Fingerprint, items); !errors.As(err, &refusal) || refusal.Reason != "nothing" {
		t.Fatalf("nothing to do: %v", err)
	}

	// Undo restores the exact bytes.
	result, err := RollbackFleet(journals, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Restored) != 2 || string(mustRead(t, path)) != original || string(mustRead(t, mdPath)) != "Old line.\nKept line.\n" {
		t.Fatalf("undo: %+v", result)
	}
	if _, err := RollbackFleet(journals, "restore-nope"); !errors.Is(err, ErrNoJournal) {
		t.Fatalf("missing journal: %v", err)
	}
}

func TestRollbackFleetRefusesAFileChangedSinceTheApply(t *testing.T) {
	e, r := fleetTarget(t)
	items := []terminalproto.SetupItem{settingsItem(t, "codex", "config.toml", "toml", "approval_policy = \"never\"\n")}
	plan, err := planFleet(r, items)
	if err != nil {
		t.Fatal(err)
	}
	journals := t.TempDir()
	id, err := applyFleet(rediscover(t, e), journals, "fleet-x", plan.Fingerprint, items)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(e.home, ".codex", "config.toml")
	applied := mustRead(t, path)
	writeConfig(t, path, "approval_policy = \"untrusted\"\n")
	if _, err := RollbackFleet(journals, id); !errors.Is(err, ErrRollbackChanged) {
		t.Fatalf("changed file: %v", err)
	}
	if string(mustRead(t, path)) != "approval_policy = \"untrusted\"\n" {
		t.Fatal("a refused undo changed the file")
	}
	// The CLI reverses the same journal from the journal alone once the
	// person's edit is gone again.
	writeConfig(t, path, string(applied))
	var out bytes.Buffer
	if err := Run([]string{"rollback", "--journal", filepath.Join(journals, id+".json")}, &out); err != nil {
		t.Fatalf("cli: %v %s", err, out.String())
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("the created file was not removed")
	}
}

func TestApplyFleetRefusesAChangedTargetAndTheMergeChecksItsBase(t *testing.T) {
	e, _ := fleetTarget(t)
	path := filepath.Join(e.home, ".config", "opencode", "opencode.json")
	writeConfig(t, path, `{"theme":"a","permission":"ask"}`)
	items := []terminalproto.SetupItem{settingsItem(t, "opencode", "opencode.json", "json", `{"theme":"b"}`)}
	plan, err := planFleet(rediscover(t, e), items)
	if err != nil {
		t.Fatal(err)
	}
	// A person edits the file after the review: the fingerprint no longer matches.
	writeConfig(t, path, `{"theme":"a","permission":"deny"}`)
	if _, err := applyFleet(rediscover(t, e), t.TempDir(), "fleet-y", plan.Fingerprint, items); !errors.Is(err, ErrFleetChanged) {
		t.Fatalf("changed target: %v", err)
	}
	// The restore merge itself re-checks the base digest before writing.
	plan, err = planFleet(rediscover(t, e), items)
	if err != nil {
		t.Fatal(err)
	}
	writeConfig(t, path, `{"theme":"a","permission":"allow"}`)
	plan.restore.SnapshotID = "fleet-z"
	if _, err := ApplyRestorePlan(plan.restore, RestoreApplyOptions{JournalDir: t.TempDir()}); err == nil || !strings.Contains(err.Error(), "changed after the plan") {
		t.Fatalf("merge base: %v", err)
	}
	if string(mustRead(t, path)) != `{"theme":"a","permission":"allow"}` {
		t.Fatal("a refused merge wrote the file")
	}
}

// A target file that holds what looks like a credential is never quoted in
// its plan: no removed lines, no field values, and the file is marked so the
// review can say why its lines are not shown.
func TestPlanFleetNeverQuotesATargetFileThatHoldsACredential(t *testing.T) {
	token := "ghp_" + strings.Repeat("A1b2", 9)
	e, _ := fleetTarget(t)
	writeConfig(t, filepath.Join(e.home, ".claude", "CLAUDE.md"), "Old line.\ntoken "+token+"\n")
	writeConfig(t, filepath.Join(e.home, ".claude", "settings.json"), `{"outputStyle":"`+token+`","theme":"dark"}`)
	md := terminalproto.SetupItem{Agent: "claude", Scope: "global", Kind: "instructions", Name: "CLAUDE.md", Format: "text", Content: "New line.\n"}
	md.SHA256 = terminalproto.SetupItemSHA256(md.Content)
	items := []terminalproto.SetupItem{md, settingsItem(t, "claude", "settings.json", "json", `{"outputStyle":"plain"}`)}
	plan, err := planFleet(rediscover(t, e), items)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(plan.Files)
	if strings.Contains(string(data), token) || strings.Contains(string(data), "Old line.") {
		t.Fatalf("the plan quotes the target: %s", data)
	}
	for _, f := range plan.Files {
		if f.State != "merge" || !f.HoldsCredential || len(f.Removed) != 0 {
			t.Fatalf("file not marked: %+v", f)
		}
	}
	// Applying still works: the reviewed plan says the file is replaced.
	if _, err := applyFleet(rediscover(t, e), t.TempDir(), "fleet-cred", plan.Fingerprint, items); err != nil {
		t.Fatal(err)
	}
}

// The same holds for a target file with a password written as a plain
// assignment: the file is marked and none of its lines are quoted.
func TestPlanFleetNeverQuotesATargetFileThatHoldsAPlainPassword(t *testing.T) {
	e, _ := fleetTarget(t)
	writeConfig(t, filepath.Join(e.home, ".claude", "CLAUDE.md"), "Old line.\nPGPASSWORD=Sup3r"+"S3cretPassw0rd\n")
	md := terminalproto.SetupItem{Agent: "claude", Scope: "global", Kind: "instructions", Name: "CLAUDE.md", Format: "text", Content: "New line.\n"}
	md.SHA256 = terminalproto.SetupItemSHA256(md.Content)
	plan, err := planFleet(rediscover(t, e), []terminalproto.SetupItem{md})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(plan)
	if strings.Contains(string(data), "Sup3rS3cret") || strings.Contains(string(data), "Old line.") {
		t.Fatalf("the plan quotes the target: %s", data)
	}
	if len(plan.Files) != 1 || !plan.Files[0].HoldsCredential || len(plan.Files[0].Removed) != 0 {
		t.Fatalf("file not marked: %+v", plan.Files)
	}
}

func TestReadFleetNamesFilesItLeavesOut(t *testing.T) {
	e := fixture(t)
	if err := os.MkdirAll(filepath.Join(e.home, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "CLAUDE.md")
	writeConfig(t, outside, "elsewhere\n")
	if err := os.Symlink(outside, filepath.Join(e.home, ".claude", "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	writeConfig(t, filepath.Join(e.home, ".claude", "settings.json"), `{"outputStyle":`)
	writeConfig(t, filepath.Join(e.home, ".codex", "AGENTS.md"), "Run the tests.\n")
	items, left, err := readFleet(rediscover(t, e))
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Agent != "codex" || items[0].Name != "AGENTS.md" {
		t.Fatalf("items: %+v", items)
	}
	want := map[string]string{"CLAUDE.md": "symlink", "settings.json": "unreadable"}
	if len(left) != len(want) {
		t.Fatalf("left out: %+v", left)
	}
	for _, f := range left {
		if f.Agent != "claude" || f.State != "blocked" || want[f.Name] != f.Reason {
			t.Fatalf("left out entry: %+v", f)
		}
	}
}

func TestReadFleetLeavesNothingOutForAMissingFile(t *testing.T) {
	_, left, err := readFleet(fleetSource(t))
	if err != nil || len(left) != 0 {
		t.Fatalf("left %+v err %v", left, err)
	}
}

// settingsCandidate is the path of the fleetCandidates(r) entry with that agent
// and base name.
func settingsCandidate(t *testing.T, r Report, agent, name string) string {
	t.Helper()
	for _, c := range fleetCandidates(r) {
		if c.agent == agent && filepath.Base(c.path) == name {
			return c.path
		}
	}
	t.Fatalf("no candidate %s %s", agent, name)
	return ""
}

func TestFleetMergeKeepsTheOrderOfTheTargetsFile(t *testing.T) {
	e, r := fleetTarget(t)
	path := settingsCandidate(t, r, "opencode", "opencode.json")
	mkdir(t, filepath.Dir(path))
	writeConfig(t, path, `{"zebra":1,"permission":{"bash":{"*":"ask","zeta *":"allow","alpha *":"deny"}},"theme":"dark","alpha":2}`)
	items := []terminalproto.SetupItem{settingsItem(t, "opencode", "opencode.json", "json", `{"theme":"light"}`)}
	plan, err := planFleet(rediscover(t, e), items)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := applyFleet(rediscover(t, e), t.TempDir(), "fleet-order", plan.Fingerprint, items); err != nil {
		t.Fatal(err)
	}
	after := string(mustRead(t, path))
	order := func(parts ...string) {
		t.Helper()
		last := -1
		for _, part := range parts {
			i := strings.Index(after, part)
			if i < 0 || i <= last {
				t.Fatalf("%q is not after the earlier parts in:\n%s", part, after)
			}
			last = i
		}
	}
	order(`"zebra"`, `"permission"`, `"theme"`, `"alpha":`)
	order(`"zeta *"`, `"alpha *"`)
	if !strings.Contains(after, `"theme": "light"`) {
		t.Fatalf("theme not merged:\n%s", after)
	}
}

func TestFleetPlanUsesTheSettingsFileTheTargetHas(t *testing.T) {
	e, r := fleetTarget(t)
	jsonc := settingsCandidate(t, r, "opencode", "opencode.jsonc")
	mkdir(t, filepath.Dir(jsonc))
	writeConfig(t, jsonc, "{\n  // mine\n  \"permission\": {\"bash\": \"allow\"},\n  \"theme\": \"dark\",\n}")
	same := []terminalproto.SetupItem{settingsItem(t, "opencode", "opencode.json", "json", `{"permission":{"bash":"allow"},"theme":"dark"}`)}
	plan, err := planFleet(rediscover(t, e), same)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Files) != 1 || plan.Files[0].State != "unchanged" || filepath.Base(plan.Files[0].Destination) != "opencode.jsonc" {
		t.Fatalf("plan for the same settings: %+v", plan.Files)
	}
	items := []terminalproto.SetupItem{settingsItem(t, "opencode", "opencode.json", "json", `{"permission":{"bash":"allow"},"theme":"light"}`)}
	plan, err = planFleet(rediscover(t, e), items)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Files[0].State != "merge" || filepath.Base(plan.Files[0].Destination) != "opencode.jsonc" {
		t.Fatalf("plan for changed settings: %+v", plan.Files)
	}
	if _, err := applyFleet(rediscover(t, e), t.TempDir(), "fleet-jsonc", plan.Fingerprint, items); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(jsonc), "opencode.json")); err == nil {
		t.Fatal("opencode.json was created beside opencode.jsonc")
	}
	object, err := parseSource(mustRead(t, jsonc), "jsonc")
	if err != nil {
		t.Fatal(err)
	}
	if object["theme"] != "light" || object["permission"] == nil {
		t.Fatalf("merged file: %v", object)
	}
	text := string(mustRead(t, jsonc))
	if strings.Index(text, `"permission"`) > strings.Index(text, `"theme"`) {
		t.Fatalf("order lost:\n%s", text)
	}
}

// A source with both opencode.json and opencode.jsonc sends two items. On a machine with only one of the files
// each item still gets a file of its own, and both are written.
func TestPlanFleetGivesTwoItemsTwoDestinations(t *testing.T) {
	e, r := fleetTarget(t)
	jsonc := settingsCandidate(t, r, "opencode", "opencode.jsonc")
	mkdir(t, filepath.Dir(jsonc))
	writeConfig(t, jsonc, `{"theme":"dark"}`)
	items := []terminalproto.SetupItem{
		settingsItem(t, "opencode", "opencode.json", "json", `{"theme":"light"}`),
		settingsItem(t, "opencode", "opencode.jsonc", "jsonc", `{"share":"manual"}`),
	}
	plan, err := planFleet(rediscover(t, e), items)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Files) != 2 {
		t.Fatalf("plan: %+v", plan.Files)
	}
	seen := map[string]bool{}
	for _, f := range plan.Files {
		if f.State == "blocked" {
			continue
		}
		if seen[f.Destination] {
			t.Fatalf("two items share %s: %+v", f.Destination, plan.Files)
		}
		seen[f.Destination] = true
	}
	if len(plan.restore.Actions) != len(plan.restore.files) {
		t.Fatalf("%d actions for %d files", len(plan.restore.Actions), len(plan.restore.files))
	}
	byName := map[string]terminalproto.SetupFilePlan{}
	for _, f := range plan.Files {
		byName[f.Name] = f
	}
	if f := byName["opencode.jsonc"]; f.State != "merge" || f.Destination != jsonc {
		t.Fatalf("the item named as the file is: %+v", f)
	}
	if f := byName["opencode.json"]; f.State != "create" || filepath.Base(f.Destination) != "opencode.json" {
		t.Fatalf("the other item: %+v", f)
	}
	if _, err := applyFleet(rediscover(t, e), t.TempDir(), "fleet-two", plan.Fingerprint, items); err != nil {
		t.Fatal(err)
	}
	merged, err := parseSource(mustRead(t, jsonc), "jsonc")
	if err != nil || merged["share"] != "manual" || merged["theme"] != "dark" {
		t.Fatalf("opencode.jsonc after the copy: %v %v", merged, err)
	}
	created, err := parseSource(mustRead(t, byName["opencode.json"].Destination), "json")
	if err != nil || created["theme"] != "light" {
		t.Fatalf("opencode.json after the copy: %v %v", created, err)
	}
}

// Should two items ever resolve to one file, the later one is left alone and said to be, never dropped silently.
func TestPlanFleetBlocksAnItemWhoseDestinationIsTaken(t *testing.T) {
	taken := map[string]bool{}
	first := terminalproto.SetupFilePlan{State: "merge", Destination: "/x/opencode.jsonc"}
	second := terminalproto.SetupFilePlan{State: "create", Destination: "/x/opencode.jsonc", Fields: []string{"theme"}, Widens: []string{"share"}}
	claimFleetDestination(taken, &first)
	claimFleetDestination(taken, &second)
	if first.State != "merge" || second.State != "blocked" || second.Reason != "no_location" || second.Fields != nil || second.Widens != nil {
		t.Fatalf("first %+v, second %+v", first, second)
	}
}
