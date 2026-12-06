//go:build linux || darwin

package scan

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// globalAdapter lays out an adapter as `npm install --global` does: the package
// under <prefix>/lib/node_modules and a relative symlink in <prefix>/bin. A nil
// pkg leaves package.json out; a string pkg is written as is.
func globalAdapter(t *testing.T, prefix, pkgName, command string, pkg any) string {
	t.Helper()
	dir := filepath.Join(prefix, "lib", "node_modules", filepath.FromSlash(pkgName))
	if err := os.MkdirAll(filepath.Join(dir, "dist"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "dist", "index.js"), []byte("#!/usr/bin/env node\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	switch p := pkg.(type) {
	case string:
		if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(p), 0o644); err != nil {
			t.Fatal(err)
		}
	case map[string]any:
		writeJSON(t, filepath.Join(dir, "package.json"), p)
	}
	bin := filepath.Join(prefix, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	target, _ := filepath.Rel(bin, filepath.Join(dir, "dist", "index.js"))
	if err := os.Symlink(target, filepath.Join(bin, command)); err != nil {
		t.Fatal(err)
	}
	return bin
}

func adapterPackage(name, version, command string) map[string]any {
	return map[string]any{"name": name, "version": version, "bin": map[string]any{command: "dist/index.js"}}
}

func agentEntry(t *testing.T, entries []terminalproto.ACPAgent, tool string) terminalproto.ACPAgent {
	t.Helper()
	for _, e := range entries {
		if e.Tool == tool {
			return e
		}
	}
	t.Fatalf("no entry for %s in %+v", tool, entries)
	return terminalproto.ACPAgent{}
}

func TestAnAdapterBelowItsMinimumIsIncompatibleBeforeAChatStarts(t *testing.T) {
	home := t.TempDir()
	prefix := t.TempDir()
	bin := globalAdapter(t, prefix, "@agentclientprotocol/codex-acp", "codex-acp",
		adapterPackage("@agentclientprotocol/codex-acp", "2.5.0", "codex-acp"))
	globalAdapter(t, prefix, "@agentclientprotocol/claude-agent-acp", "claude-agent-acp",
		adapterPackage("@agentclientprotocol/claude-agent-acp", "0.99.0", "claude-agent-acp"))
	// A second symlink, as in ~/.local/bin, pointing at the global one.
	local := t.TempDir()
	if err := os.Symlink(filepath.Join(bin, "claude-agent-acp"), filepath.Join(local, "claude-agent-acp")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", local+string(os.PathListSeparator)+bin)

	entries := structuredAgents(home)
	for tool, want := range map[string][2]string{"codex": {"2.5.0", "2.6.0"}, "claude": {"0.99.0", "0.99.1"}} {
		e := agentEntry(t, entries, tool)
		if e.State != "incompatible" || e.Version != want[0] || e.MinimumVersion != want[1] {
			t.Fatalf("%s: got state %q version %q minimum %q, want incompatible %s below %s",
				tool, e.State, e.Version, e.MinimumVersion, want[0], want[1])
		}
	}
}

func TestAnAdapterAtOrAboveItsMinimumIsOfferedWithItsVersion(t *testing.T) {
	prefix := t.TempDir()
	bin := globalAdapter(t, prefix, "@agentclientprotocol/codex-acp", "codex-acp",
		adapterPackage("@agentclientprotocol/codex-acp", "2.13.0", "codex-acp"))
	globalAdapter(t, prefix, "@agentclientprotocol/claude-agent-acp", "claude-agent-acp",
		adapterPackage("@agentclientprotocol/claude-agent-acp", "0.115.0", "claude-agent-acp"))
	t.Setenv("PATH", bin)

	entries := structuredAgents(t.TempDir())
	for tool, version := range map[string]string{"codex": "2.13.0", "claude": "0.115.0"} {
		e := agentEntry(t, entries, tool)
		if e.State != "available" || e.Version != version {
			t.Fatalf("%s: got state %q version %q, want available %s", tool, e.State, e.Version, version)
		}
	}
}

func TestAnAdapterWithoutReadablePackageEvidenceReportsNoVersion(t *testing.T) {
	prefix := t.TempDir()
	// Codex: no package.json at all. Claude: a garbled one.
	bin := globalAdapter(t, prefix, "@agentclientprotocol/codex-acp", "codex-acp", nil)
	globalAdapter(t, prefix, "@agentclientprotocol/claude-agent-acp", "claude-agent-acp", "{not json")
	t.Setenv("PATH", bin)

	entries := structuredAgents(t.TempDir())
	for _, tool := range []string{"codex", "claude"} {
		e := agentEntry(t, entries, tool)
		if e.State != "available" || e.Version != "" {
			t.Fatalf("%s: got state %q version %q, want available with no version", tool, e.State, e.Version)
		}
	}
}

func TestANativeAdapterBinaryInAnotherPackageReportsNoVersion(t *testing.T) {
	// The deprecated native layout: the command is a platform package's
	// binary, whose package is neither the adapter nor declares the command.
	prefix := t.TempDir()
	dir := filepath.Join(prefix, "lib", "node_modules", "@zed-industries", "codex-acp-linux-x64")
	if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bin", "codex-acp"), []byte("\x7fELF"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeJSON(t, filepath.Join(dir, "package.json"), map[string]any{
		"name": "@zed-industries/codex-acp-linux-x64", "version": "0.16.0",
		"bin": map[string]any{"codex-acp-linux-x64": "bin/codex-acp"},
	})
	bin := filepath.Join(prefix, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "bin", "codex-acp"), filepath.Join(bin, "codex-acp")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)

	e := agentEntry(t, structuredAgents(t.TempDir()), "codex")
	if e.State != "available" || e.Version != "" {
		t.Fatalf("got state %q version %q, want available with no version", e.State, e.Version)
	}
}

func writeJSON(t *testing.T, path string, v any) {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
