## PARITY-8: a machine reads the Claude Code and Codex adapter versions before a chat is offered (6 December 2026)

Follow-up to PARITY-7, whose "hint is dormant" note this supersedes (PARITY-7.md is left as written).

- `structuredAgents` (internal/scan/agent_terminal_control.go) reads the version of `claude-agent-acp` and
  `codex-acp` with `adapterVersion`: the existing bounded package.json reader in internal/setup, which follows the
  command's symlinks to the nearest package and accepts it only if its name is the adapter's and its `bin` entry for
  the command is that file. Nothing runs. The version goes in the existing `version` field, so `Describe` marks an
  old adapter `incompatible` and the web hint from PARITY-7 shows before a start. No wire field was added.
- `setup.nodePackageNames` knows `@agentclientprotocol/claude-agent-acp` and `@agentclientprotocol/codex-acp`,
  keyed by command. Any doubt reports no version, as before, and the start-time version gate is unchanged.
- Covered: a global npm install (relative symlink in `<prefix>/bin`), a further symlink to it (`~/.local/bin`), and
  any layout whose symlinks end at the package's declared bin. Not covered, so no version: shims that are scripts or
  binaries rather than symlinks (pnpm, Volta, Windows), a copied binary, and the deprecated native per-platform
  codex-acp from another publisher (its platform package owns the command; current codex-acp 2.x is JavaScript).
- Tests: internal/scan/adapter_version_test.go.
