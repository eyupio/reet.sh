# Local AI agent setup discovery

`reet setup scan` is the first slice of portable setup management.
It is available without a server, account, token or network connection.

```sh
reet setup scan
reet setup scan --json
reet setup scan --project /path/to/project
reet setup scan --components --json
reet setup scan --export-policy --json
```

The default checks known global paths under the user's home directory and looks
for commands on PATH. `--project` additionally checks known locations directly
inside the selected project. It does not search child projects or parent folders.
A relative project path is resolved from the current directory. The project
argument must resolve to a directory; a final symlink is rejected. No project is
inspected implicitly just because the command runs inside one.

## Discovery coverage

| Agent | Command on PATH | Default global locations | Project locations |
| --- | --- | --- | --- |
| Claude Code | `claude` | `~/.claude`, `~/.claude.json`, `~/.claude/CLAUDE.md` | `.claude`, `CLAUDE.md`, `.mcp.json` |
| Codex | `codex` | `~/.codex`, `~/.codex/AGENTS.md` | `.codex`, shared `AGENTS.md` |
| OpenCode | `opencode` | `~/.config/opencode`, `~/.config/opencode/AGENTS.md` | `.opencode`, `opencode.json`, `opencode.jsonc` |
| Pi | `pi` | `~/.pi/agent`, `~/.pi/agent/AGENTS.md` | `.pi` |
| Cursor | `cursor` | `~/.cursor` | `.cursor`, `.cursorrules` |

Skill folders are not Setup locations. Skills come from your reet library, which puts every Active skill on
every machine, so a Setup neither captures nor restores them.

Gemini CLI is retired. reet no longer discovers, reads or restores its settings, MCP servers or
instructions under `~/.gemini`, and nothing on a machine is changed or deleted because of it. Setup history
that already recorded Gemini CLI is kept.

`CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `PI_CODING_AGENT_DIR`, `OPENCODE_CONFIG_DIR` and
`XDG_CONFIG_HOME` override the corresponding
global directory, including its instruction file. OpenCode honours `XDG_CONFIG_HOME` (with `/opencode` appended)
and additionally reports `OPENCODE_CONFIG_DIR` and `OPENCODE_CONFIG` when set.
Overrides must be absolute paths; a relative override is reported as an error
without falling back to the default. An unexpanded `~` is not an absolute path.
The default `~/.claude.json` location is also checked independently.

These are known location checks, not exhaustive platform/application discovery.
For example, Cursor's full desktop application preferences and agent session
storage outside these locations are not inventoried. Custom locations not listed
above are not discovered. No backup or restore coverage is claimed on any OS.

## Interpreting the report

An agent is `detected` when its command is available on PATH or an agent-specific
expected file/directory exists. This is not a health check or proof of installation:
configuration can remain after uninstalling an application, and a same-named
command could belong to another program. Shared skills/instructions do not alone
identify Codex. Executable and location observations are always reported separately.

`not_detected` means none of the checked agent-specific paths or executable names
was found. `unknown` means discovery found no positive evidence but encountered
an error, symlink or unexpected file type. A detected agent may still have errors
on individual locations; inspect those observations rather than treating the
agent state as a completeness assertion.

Location states:

- `present`: metadata matches the expected regular file or directory. Contents
  and directory readability were not checked.
- `missing`: the path was not found.
- `symlink`: the final path entry is a symlink; its target was not inspected.
- `error`: metadata lookup failed or an override was invalid.
- `unsupported`: the path exists with an unexpected type, such as a file where
  a configuration directory was expected.

The default scanner does not walk directories or read files. Normal OS path resolution
can traverse symlinks in ancestor directories; this metadata-only scan is not an
archive containment mechanism. Later backup collection requires separate path
containment and credential-classification checks.

## Output and limitations

Default JSON uses `schema_version: 1` with capture time, runtime OS/architecture, optional
project path, agent observations, capabilities and limitations. Each adapter's
capabilities are `discovery: metadata_only`, `backup: not_implemented` and
`restore: not_implemented`. Consumers must inspect the schema version before
interpreting the report. Paths may contain private project/user names, so review
reports before sharing them.

Per-location discovery issues remain in successful output so one inaccessible
agent does not hide other observations. Invalid command arguments, an invalid
project/home directory and output failures return command errors. Scripted users
should inspect location/executable states in JSON for incomplete observations.

Without `--components`, MCP definitions and configuration contents are not read.
Without `--probe-versions`, application versions are not collected and agents are
never executed. Package provenance and conversation history are not collected; the
Codex memory database is captured only by an explicit snapshot.
The scanner installs nothing and sends no reports to a server. The report
is inventory metadata, not a recoverable backup. Existing `reet scan` and
`reet backup` retain their existing meanings.

## Opt-in component summaries (S1a/S1b)

`--components` reads selected configuration files locally and returns schema v2.
The original metadata-only schema v1 remains unchanged without the flag. The
capability becomes `metadata_and_config_summary`; backup and restore remain
`not_implemented`.

| Agent | Selected configuration sources | Supported summary |
| --- | --- | --- |
| Claude Code | `~/.claude.json`; `settings.json` and `settings.local.json` under discovered global/project config directories; project `.mcp.json` | Selected settings and top-level `mcpServers` |
| Codex | `config.toml` under discovered global/project config directories | TOML settings and `mcp_servers` |
| OpenCode | `opencode.json` / `opencode.jsonc` under discovered config directories and project root; explicit `OPENCODE_CONFIG` | JSON/JSONC settings and `mcp` |
| Pi | `settings.json` under discovered global/project config directories | Selected settings; no built-in MCP parser claimed |
| Cursor | `mcp.json` under discovered global/project config directories | `mcpServers` |

Path overrides from discovery are honoured. No directory walking, nested project
config evaluation, include expansion, shell evaluation, network calls or provider
authentication occurs. Each source is observed independently: agent-specific merge
precedence and effective configuration are not resolved.

Settings flags record the presence of selected top-level model/defaultModel,
hooks, permissions and packages fields; they do not validate their values. Top-level
`env` fields are counted. MCP summaries report names, transport shape, argument
count, and environment/header field counts. Commands, URLs, arguments, environment
values, headers, unknown values and raw parser errors are never returned.

For Codex, `approval_policy` / `sandbox_mode` also set the permissions-field flag;
OpenCode recognises its singular `permission` setting. Codex MCP summaries support
stdio commands and HTTP URLs, `env`, `env_vars`, `http_headers`,
`env_http_headers` and `bearer_token_env_var`. Environment/header reference names
are counted without being returned or resolved. The bearer-token reference adds
to `reference_fields` without adding to environment/header map counts.

Whole-value `${NAME}` and `{env:NAME}` strings count as reference-shaped fields;
this does not prove an agent resolves that syntax or that the environment variable
exists. Mixed templates, defaults and other values count conservatively as
literals. Counts cover selected environment/header fields only and cannot prove
that other fields are free of secrets. This is not a sanitised configuration export.
MCP names and source paths are identifiers and may still contain private information.

A source is `parsed`, `missing`, `error`, `symlink` or `unsupported`. Parsed means
strict JSON was decoded, not that the agent configuration is valid. MCP state
distinguishes `absent_in_file`, `parsed`, `partial`, `unsupported` and
`not_supported_by_adapter`. Never interpret errors, unsupported formats or missing
files as a complete absence of MCP servers across the user's setup.

Reads are limited to regular files up to 1 MiB. Duplicate keys and invalid format
syntax are rejected. JSON/JSONC parsing rejects nesting over 64 levels, over
20,000 values and trailing data. JSONC allows line/block comments and trailing
commas; quoted strings are preserved and duplicate keys remain errors. TOML uses
the pinned `github.com/pelletier/go-toml/v2` parser (v2.4.3), which limits value
nesting during decoding; the decoded tree then receives the same inventory
depth/node limits, including dotted table/key depth. MCP maps over 256
entries are rejected; names over 256 bytes are omitted with a partial diagnostic.
Symlink files are skipped; opens are confined to the selected parent directory
and checked against the observed inode/size/mtime. Unix opens are nonblocking to
avoid hanging if a file is replaced with a FIFO. This is best-effort observation,
not a transactional snapshot or a hardened archive collector.

Current fixtures validate declared JSON, TOML and JSONC shapes rather than installed
agent release versions. Other formats remain unsupported. Verified package provenance,
content capture, encrypted snapshots and restore verification remain later stages.

## Opt-in export policy declarations (S1c)

```sh
reet setup scan --export-policy --json
reet setup scan --components --export-policy --json
```

`--export-policy` adds schema v2 `export_policy` declarations to each agent and
sets `export_policies: true`. It is independent of `--components` and reads no
configuration contents. The default metadata-only schema v1 remains unchanged
without the flag. Policies describe intended selection for a future encrypted
snapshot; no setup export, backup or restore command is implemented.

Each known configuration or MCP source has a `SourceExportPolicy` with its path,
scope, format and observed source state. A source policy lists the component
kinds that apply to it:

| Component | Selection | Handling |
| --- | --- | --- |
| `settings` | `include` or `opt_in` | `portable` |
| `mcp` | `include` or `opt_in` | `portable` |
| unknown source format or unsupported adapter | `unsupported` | `not_implemented` |

`settings.local.json` is `opt_in` because it is machine-specific. MCP declarations
follow their source's selection. For a present location, a `SourceExportPolicy`'s
`observed` value is the state of that exact candidate file, not the containing
directory. Missing, symlink, error and unsupported location states are inherited
without inspecting targets.

Field states are explicit:

- `include`: selected with the component.
- `encrypted_only`: selected only when portable credentials are explicitly chosen
  for an encrypted snapshot.
- `reference_only`: the reference name is preserved; the referenced value is never
  read or resolved.
- `exclude`: never copied, even with credentials.

`unlisted_fields` is always `exclude`, so a settings file is never copied
generically. `*.command` and similar entries describe fields inside each MCP
declaration. URL and literal environment/header values are `encrypted_only`;
reference fields such as `env_vars`, `env_http_headers` and
`bearer_token_env_var` are `reference_only` where a format defines them.
Hooks, credential helpers, project history, account identities, provider secrets
and unknown fields are not selected by default. Commands and arguments are classed
as launch parameters; only URLs and environment/header values receive the
`encrypted_only` classification, so review command and argument values before any
future export.

Component kinds not tied to one parsed file are classified separately for every
agent:

| Class | Selection | Handling |
| --- | --- | --- |
| instructions | include | portable |
| skills | exclude | library |
| behaviour | unsupported | not_implemented |
| memory | include | portable |
| history | opt_in | not_implemented |
| credentials | include | references_only |
| hooks | exclude | never |
| caches | exclude | never |

Discovered global and project instruction files (`CLAUDE.md`, `AGENTS.md`,
`.cursorrules`) are selected as whole bounded text. They stay inside the
encrypted payload, can be restored or verified, and are never printed by preview, list
or inspect. Shared project `AGENTS.md` may be used by more than one agent, so restore it
deliberately. Other or unlisted instruction locations are not inventoried. These classes make the other gaps explicit rather than implying that
reusable memory, history or hooks can already be exported. The Codex memory database is
copied consistently; other memory stores remain unsupported. `history` is an intended opt-in;
`credentials` covers preserved references plus explicit literal values when
`--include-credentials` is chosen. Device-bound keychains or sessions still require
fresh authentication. No class policy is a claim
that its adapter or restore path exists.

Policy paths and field names may identify private projects, services or settings,
so review a report before sharing it. No configuration values, commands, URLs,
environment values, headers or credential material are returned. Unknown formats
and unsupported adapters remain explicit. The policy is not a sanitised
configuration export, a backup manifest or evidence that restoration is supported.


## Backup preview (S2a)

```sh
reet setup backup --preview
reet setup backup --preview --json
reet setup backup --preview --project /path/to/project
```

`--preview` applies the export policies to the discovered sources and reports the
selection without writing an archive. It emits schema v1 with a policy version,
captured OS/architecture, per-agent selected components, included field names,
credential-bearing field names, preserved reference names, excluded field names,
unknown-field counts, MCP declaration counts and a SHA-256 digest of each selected component. It also lists omissions with fixed reasons such as `source_opt_in`,
`source_symlink`, `file_too_large`, `credentials_not_selected`,
`excluded_by_policy`, `unlisted_fields`, `declarations_without_selected_fields`,
`invalid_mcp_declarations`, `skill_symlink`, `skill_manifest_missing`,
`skill_too_large` and `skill_too_many_files`.

The preview reads only present, regular, supported files and keeps selected values
in memory. It never prints selected values. Opt-in sources such as
`settings.local.json` are not read. Credential-bearing fields are counted but not
selected; reference names are kept without resolving their values. Component
classes not yet implemented are listed with their policy, not collected.

This is not a backup or a manifest. Writing snapshots, encryption, key/passphrase
management, S3 delivery, restore planning, execution, verification and cross-OS
translation remain unimplemented. Digests cover selected component content only;
they are not file digests, repository provenance or proof that a setup can be
restored. Run `reet setup backup --preview` before `reet setup backup` writes
anything; writing still returns an explicit not-implemented error.

## Encrypted local setup snapshots (S2b)

```sh
reet setup backup --password-file ~/.config/reet/setup.pass
reet setup backup --password-file - --json
reet setup backup --password-file FILE --dir /path/to/snapshots
```

Without `--preview`, `reet setup backup` applies the same policy-driven selection
and writes one encrypted local snapshot. The passphrase must be at least 12
characters and comes from a regular file, standard input (`-`), or an interactive
terminal prompt (with confirmation); there is no command-line passphrase value and
no stored key. A passphrase file must be a regular file, not a symlink, and at most
4 KiB. The passphrase is not written to the snapshot, logs or output.

Snapshots are written atomically with mode 0600 into a directory with mode 0700.
The default directory is `REET_SETUP_DIR` when set, otherwise the user config
directory under `reet/setup`; `--dir` overrides both. The writer refuses a
snapshot directory that is a symlink or not a directory. Each file is named
`setup-<UTC timestamp>-<nonce>.reetsetup`.

The existing shared archive primitive encrypts the gzip-compressed JSON payload
with AES-256-GCM and an Argon2id-derived key. The clear archive header contains
only the snapshot ID, kind `setup`, target `setup`, recorded time, format version,
payload size, payload SHA-256, protection and compression. Source paths, selected
settings values, MCP declarations and omission details stay inside the encrypted
payload. The writer opens the sealed bytes before writing and opens the file on
disk again afterwards; a mismatch fails and removes the file.

The encrypted payload includes the policy preview, selected settings/MCP content,
selected project instruction text, the omissions report and optional software evidence.
It holds no skill folders. A Setup saved before skills moved to the library may hold
some: restoring it writes none of them, nor any skills CLI lock file, and says once
`Skipped skill folders; your skills come from your library.` `--probe-versions` records bounded
application `--version` reports and `--inspect-installation` records local Node package
associations; both are opt-in because probing executes the discovered executable.
Software evidence deliberately omits executable and metadata paths, and it is not
authenticated provenance.

Credential-bearing values, opt-in sources, memory other than the Codex database,
history, hooks and caches remain excluded by default. The snapshot is not a complete AI setup: cross-OS translation and runtime health verification remain unimplemented. `--preview` remains read-only.

`--include-credentials` explicitly includes literal values from the policy's
`encrypted_only` fields in the encrypted payload. It is rejected with `--preview`
because preview never contains credential values. OS keychains, device-bound sessions
and unlisted credential stores remain excluded and require fresh authentication after a
restore. The writer still emits no values; `inspect`, `verify`, restore results and
journals contain names, counts and digests only. Treat the passphrase and rollback copies
as sensitive.

## Optional S3 delivery and fetch (S2e)

```sh
reet setup backup --s3 --password-file FILE
reet setup fetch --s3 SNAPSHOT
reet setup fetch --s3 --profile NAME
reet setup remote list
reet setup remote test
reet setup remote prune --keep 10 --apply
reet setup remote delete --yes SNAPSHOT
```

`--s3` uploads the sealed snapshot after the local write and reads it back to verify
the bytes. `reet setup fetch --s3` downloads a snapshot to the local snapshot directory
after checking its clear header and snapshot identity; it writes mode 0600 and refuses
to overwrite an existing local file. `--profile NAME` resolves the snapshot ID from the
newest local profile revision. `reet setup remote list` reads object metadata under the
configured prefix without downloading or opening snapshots. `remote test` writes, reads
and deletes a small object under the prefix to check PutObject/GetObject/DeleteObject
permissions without touching snapshots. `remote prune` is a dry run
unless `--apply`, keeps the newest objects and protects snapshots referenced by local
profile revisions. `remote delete --yes` deletes one remote object and refuses a
profile-referenced snapshot. The object key is
`REET_SETUP_S3_PREFIX/<snapshot-id>.reetsetup` (default prefix `reet/setup/`).

Configuration is environment-only for this slice: `REET_SETUP_S3_ENDPOINT`,
`REET_SETUP_S3_BUCKET`, `REET_SETUP_S3_ACCESS_KEY`, `REET_SETUP_S3_SECRET_KEY`, optional
`REET_SETUP_S3_REGION`, `REET_SETUP_S3_PREFIX` and `REET_SETUP_S3_PATH_STYLE`. Keep those
values out of shell history and logs. Remote listing, deletion, retention/pruning,
destination testing, credential escrow and UI are not implemented. A successful upload
or fetch is not proof that a setup can be restored.

## Listing and inspecting local snapshots (S2c)

```sh
reet setup list
reet setup list --json --dir /path/to/snapshots
reet setup inspect setup-20261022T120000Z-a1b2c3d4
reet setup inspect --password-file FILE --json setup-20261022T120000Z-a1b2c3d4
```

`reet setup list` reads clear archive headers without a passphrase. It lists regular
`.reetsetup` files by recorded time, newest first, with ID, path, size, protection
and compression. Symlinks, temporary `.reet-setup-*` files, invalid headers and other
archive kinds are reported as skipped; unrelated files are ignored. A missing
directory is an empty list, not an error.

`reet setup inspect` accepts a snapshot ID (resolved under `--dir`,
`REET_SETUP_DIR` or the default directory) or a `.reetsetup` path. It always shows
the clear header. With `--password-file FILE` (or `-`) it opens and verifies the
encrypted payload, then reports the policy preview and per-source summaries: path,
component, field/declaration counts and recorded digest. It never prints selected
values, file contents or credential material. A wrong passphrase or damaged archive
fails without partial output. Flags must come before the snapshot argument.

Neither command writes, restores or repairs anything. Listing does not prove that a
snapshot is complete or restorable, and inspection does not verify application health
or cross-OS compatibility. S3 delivery, restore planning/execution and post-restore
verification remain unimplemented.

## Restore planning (S3)

```sh
reet setup restore                              # interactive wizard
reet setup restore --password-file FILE SNAPSHOT
reet setup restore --password-file FILE --project /path/to/project --json SNAPSHOT
```

`reet setup restore` with no arguments runs a local wizard: choose a local profile,
fetch its snapshot from S3 if available, enter the passphrase, review the plan,
confirm apply, choose merge/skip/replace for conflicts and see verification results. The
flag-driven command opens and verifies the snapshot, discovers the destination
metadata-only, and prints a plan. It writes nothing without `--apply`.
With `--probe-versions` and/or `--inspect-installation`, it compares the snapshot's
recorded application/package evidence with the destination and adds compatibility
warnings; warnings do not block apply. If the snapshot and destination OS/architecture
differ, the plan and verify report that cross-OS mapping is unverified rather than
claiming a translation.

Global sources are mapped to the destination's known agent locations by agent,
scope and file name. Project sources require `--project`; without it they are listed
as `project_not_selected`. A source with no matching destination location is
`destination_location_not_found` rather than being written to a guessed path. The map
is based on declared locations and names, not a full cross-OS path translation.

Each planned file is `create` when missing, `conflict` when a destination source
already exists, or `blocked` when the destination is a symlink, unreadable or an
unexpected type. Conflicts are not merged or resolved yet. Omitted policy records and
unsupported classes remain in the plan's unsupported list. The plan fingerprint is a
SHA-256 of the snapshot identity, destination facts, actions and unsupported entries;
it contains no selected values.

No files, installers, hooks, package managers or authentication flows run without
`--apply`, and a plan is not a promise that a working setup can be restored.

### Applying a create-only plan

```sh
reet setup restore --apply --password-file FILE SNAPSHOT
reet setup restore --apply --on-conflict skip --password-file FILE SNAPSHOT
reet setup restore --apply --on-conflict merge --password-file FILE SNAPSHOT
reet setup restore --apply --on-conflict replace --password-file FILE SNAPSHOT
reet setup restore --apply --on-conflict skip \
  --conflict /home/me/.claude.json=replace --password-file FILE SNAPSHOT
```

`--apply` is a local confirmation. Without a conflict policy, it writes only when every
action is `create`; any `conflict` or `blocked` action refuses the whole run before
writing. `--on-conflict skip` leaves conflicting destinations unchanged and creates
the other files. `--on-conflict merge` keeps every other setting and server in a
conflicting settings file and changes only the saved ones; an instruction or memory file
cannot be merged and is skipped with a note, and a destination that does not parse is
refused. `--on-conflict replace` copies each conflicting destination to a
mode-0600 rollback copy beside the journal, then writes only the saved settings, so
everything else in that file is removed. Merge keeps the same rollback copy. Repeat `--conflict
PATH=merge|skip|replace` to override the global policy for exact destination paths shown in
the plan; a choice that does not match a conflict is refused. Blocked actions such as
symlinks still refuse the run.

Destinations are rechecked after the plan, and a changed destination invalidates the
run. It writes the selected settings and MCP declarations as a new JSON, JSONC or TOML
file with mode 0600, creating missing parent directories with mode 0700. Existing JSONC
comments are not preserved. Each written file is parsed again and compared with the
selected content; a mismatch removes it.

A journal is written atomically under the snapshot directory (`--dir`,
`REET_SETUP_DIR` or the default). It records destinations, states, rollback-copy paths
and errors, never selected values. If a later write fails, files created by that run
are removed, replaced files are restored from their rollback copies, and the journal
records `failed`/`rolled_back` or `rollback_failed`. Successful rollback copies are
kept for a future rollback command. `--apply` does not run installers, hooks, package
managers or authentication, and it does not verify runtime health.

A per-file conflict choice, merge, a rollback command, dependency/version resolution,
cross-OS translation and post-restore verification remain unimplemented. Applying a
plan is not the complete setup milestone.

## Verifying a restored setup (S4b)

```sh
reet setup verify --password-file FILE SNAPSHOT
reet setup verify --password-file FILE --project /path/to/project --json SNAPSHOT
```

`reet setup verify` opens and verifies the snapshot, discovers the destination and
compares the selected settings fields and MCP declarations with the mapped
destination files. Extra destination fields are ignored. Each component is
`verified`, `missing`, `changed`, `blocked` or `unsupported`; `changed` lists field or
declaration names, never values. Project sources need `--project`. When the snapshot
recorded software evidence, `--probe-versions` and `--inspect-installation` compare
destination versions, packages and installation associations and give guidance for
missing agents, unknown versions or mismatches. These flags are opt-in because probing
executes the discovered executable; no installer, hook or authentication flow runs.

Verification never repairs, rewrites, rolls back or runs an agent. It does not check
application versions, installation provenance, authentication, MCP health, hooks or
runtime behaviour, and it is not proof that the setup works on this machine or another
OS. It also reports the snapshot's omitted/unsupported classes so they are not silently
treated as verified.

## Rolling back an applied setup (S4c)

```sh
reet setup rollback --journal FILE --password-file FILE SNAPSHOT
reet setup rollback --last --password-file FILE SNAPSHOT
reet setup rollback --journal FILE
reet setup journals --json
```

`reet setup journals` lists local apply/rollback records with snapshot ID, state,
timestamps and created/replaced/skipped counts. It reads journal files only and does not
open snapshots or destinations; invalid journals are reported as skipped.

If an apply is interrupted, `reet setup restore --resume JOURNAL SNAPSHOT` checks the
already-applied actions against the snapshot and continues only the pending actions.
It refuses a journal whose applied files changed after the interruption. A failure while
resuming rolls back the journal's actions.

`reet setup rollback` reverses a completed apply journal. `--last` chooses the newest
completed journal for the supplied snapshot. It requires the snapshot and
its passphrase so the journal can be checked against the snapshot content. Before
changing anything it verifies the snapshot ID, each recorded applied digest and every
current destination; it refuses if a destination changed after the apply. Rollback
copies must be regular files in the journal's directory with the expected digest.
`--journal FILE` on its own, with no snapshot, checks the journal's own applied and
rollback-copy digests instead; it reverses a [fleet setup copy](fleet-setup.md), which
has no snapshot on the machine, the same way.

Created files are removed and replaced files are restored from their rollback copies.
Skipped conflicts are left alone. The journal becomes `rolled_back`; running the same
rollback again is a no-op. A failed or already failed apply journal is refused. If an
operating-system error interrupts rollback, the journal records `rollback_failed` and
the operation is best-effort rather than a filesystem transaction. Rollback copies are
left in place for inspection.

Rollback does not run installers, hooks, package managers or authentication and does
not verify runtime health. Per-file conflict choices, runtime health checks,
dependency/version resolution, S3 delivery and cross-OS translation remain
unimplemented.

## Local health guidance (S4i)

```sh
reet setup health
reet setup health --json
reet setup health --probe-versions --inspect-installation
```

`reet setup health` reports conservative local evidence per agent: executable presence,
optional bounded version reports and optional local package evidence. Checks are
`pass`, `warn`, `fail` or `info`, with a summary. It never authenticates, installs,
repairs, runs hooks or contacts a service; `--probe-versions` executes the discovered
executable exactly as the scan probe does.

Credential stores, OS keychains, device-bound sessions, memory other than the Codex
database, history and hooks are not checked. After restoring on another machine, authenticate again. Health guidance is not
runtime health and does not prove that an agent or MCP server works.

## Support matrix

```sh
reet setup support
reet setup support --json
```

`support` reports what this build can discover, select and restore for each agent:
settings, MCP, instructions, skills, memory, history, credential references and file/field
restore. It is deliberately conservative: a file copy is not runtime verification, and
memory outside the Codex database, history, hooks, caches, keychains and device-bound
sessions remain unsupported.
The JSON form is versioned for scripts.

## Named local profiles (S5a)

```sh
reet setup profile            # interactive wizard
reet                         # choose Setups for profile, snapshot and restore commands
reet setup profile save work
reet setup profile save --password-file FILE work SNAPSHOT
reet setup profile save --exclude-kind instructions --machine laptop work2
reet setup profile save --exclude-kind skills work3
reet setup profile list
reet setup profile show work
reet setup profile rename work personal
reet setup profile remove --yes personal
reet setup profile push --server https://reet.example work
reet setup profile pull --server https://reet.example work
reet setup restore --profile work --password-file FILE
reet setup verify --profile work --password-file FILE
```

`reet setup profile` with no subcommand runs an interactive wizard: it offers to create a
snapshot if none exists, lets you choose one, asks whether to record preview/software
evidence (default yes for an existing snapshot), saves a named profile and offers to push
it to the server. If the env-file token is rejected, a previously saved token is tried
before prompting for a replacement. The sync prompt uses
`REET_URL`/`REET_TOKEN`, saved `reet configure` defaults, a saved token, `REET_ENV_FILE`
or a `.env` in the current directory (only `REET_URL` and `REET_TOKEN` are read). If the
server rejects the token, the wizard asks for a personal API token, saves it and retries
once. `profile save NAME` uses the newest local snapshot
and records its clear header (ID, digest and time) without needing a passphrase. Pass `SNAPSHOT` to choose one explicitly,
or `--password-file` to open the encrypted payload and also record the policy preview and
software evidence. It appends an explicit revision and never stores selected values. Repeat `--exclude-kind settings|mcp|instructions|skills` or
`--exclude-source PATH` to omit components when a profile is used by restore or verify.
Add `--machine NAME` or `--project PATH` to scope those exclusions to a machine or
project; restore/verify apply a machine scope with `--machine NAME` and a project scope
with `--project PATH`.
Saving the same name again creates a new revision; taking a new backup does not change an
existing profile. `profile list` and `profile show` are local and need no passphrase. `profile rename`
keeps revision history; `profile remove --yes` deletes only the profile file and keeps
snapshots. `profile push`/`pull` store the profile on a reet server using `REET_URL`,
`REET_TOKEN`, saved defaults/token, `.env`/`REET_ENV_FILE`, `--env-file` or
`--server`/`--token`; the payload contains no selected values. (The one place a
controller ever holds setup text is a [fleet setup copy](fleet-setup.md) while it runs,
deleted when it ends and after 24 hours at most.) Pull writes
a mode-0600 local profile and does not download the snapshot. The web **Profiles** page
shows each agent's stored components for revisions with a recorded preview: settings
field names, MCP server names, instruction sources, installed skill folders with file
counts and recorded source, encrypted-field names, omissions and software evidence. Credential values and
skill file contents are never shown; newer previews record MCP server names, while older
revisions show counts. The page also lists revision metadata,
overrides and history, and can rename or delete the server copy or add a server revision
with changed global exclusions. These edits affect the server copy only; local profiles
change after a pull, and renaming does not rename the local profile. Profile creation,
push and pull remain CLI-only.
`restore --profile`, `verify --profile`, `inspect --profile`, `rollback --profile` and
`fetch --s3 --profile` use the newest revision's snapshot unless `--revision N` selects
an older one; restore/verify apply its overrides.

Profiles are local named snapshot revisions. They carry no skill folders: the library is
where skills live, and it puts every Active skill on every machine. An older revision's
skill folders are shown but never restored. Broader memory/history adapters, web profile editing and verified
cross-OS restore remain unimplemented.

## Pruning local snapshots (S2f)

```sh
reet setup prune --keep 10
reet setup prune --keep 10 --apply
```

`prune` is a dry run unless `--apply` is given. It keeps the newest `--keep` local
`reetsetup` files and never removes a snapshot referenced by any profile revision or
restore journal. Journals, profiles, rollback copies and remote objects are left in
place. The result lists planned/removed paths and protected snapshots. It does not prune
S3 objects.

## Opt-in application version probes

```sh
reet setup scan --probe-versions --json
reet setup scan --components --probe-versions --json
```

`--probe-versions` explicitly invokes each discovered absolute executable path
with one fixed argument, `--version`. It does not use commands from configuration
files or a shell. Commands inherit the current environment and working directory;
they may perform their own file/network operations. This flag is opt-in precisely
because an executable's behaviour cannot be guaranteed by metadata discovery.

Each command has a three-second timeout and at most 8 KiB of stdout retained.
Stderr and unrecognised stdout are discarded. Only a recognised three-part version
token (optionally with prerelease/build metadata) from the first line is returned.
This may still identify a private build. Unix cancellation terminates the process
group; elsewhere cancellation targets the direct process. Waiting for inherited
output pipes is bounded. This is a bounded probe, not an execution sandbox.
Interrupting the scan cancels the active probe and prevents subsequent probes.

An opt-in report uses schema v2 and `version_probes: true`, with separate
`application_version` observations and a `version: command_report_only` capability.
The observation distinguishes `reported`, `not_detected`, `unknown`, `error` and
`timeout`. A missing executable does not prove the agent is uninstalled; a failed
probe does not invalidate other inventory results. Individual probe failures are
reported in otherwise successful output; user cancellation returns a command error.

The source is explicitly `executable --version`, and `install_method` remains
`unknown`. A same-named executable can be a different program, so reported versions
are not verified provenance. Do not interpret them as a signature, package-manager
record or guarantee of a reproducible installation. Existing controller environment
`version` fields describe the reet reporter; they are not repurposed for agent
application versions. These local observations are not yet uploaded through MCP.

## Opt-in installation evidence

```sh
reet setup scan --inspect-installation --json
reet setup scan --components --inspect-installation --probe-versions --json
```

`--inspect-installation` reads local Node package metadata without invoking agents,
package managers, lifecycle scripts or network requests. It is independent of
configuration reads and version probes; the default metadata-only scan is unchanged.
Reports use schema v2, `installation_inspection: true`, and a separate `installation`
observation per agent. The installation capability is `local_node_package_evidence`
for the four supported adapters and `not_supported` for Cursor.

| Agent | Recognised package name |
| --- | --- |
| Claude Code | `@anthropic-ai/claude-code` |
| Codex | `@openai/codex` |
| OpenCode | `@opencode/cli`, legacy `opencode-ai` |
| Pi | `@earendil-works/pi-coding-agent`, legacy `@mariozechner/pi-coding-agent` |

Inspection resolves the executable's symlinks, then checks up to six directories,
starting with its containing directory, for the nearest `package.json`. It stops
at that boundary even if the package is unrelated or malformed. Metadata must be
a regular non-symlink file, at most 1 MiB, and valid bounded JSON without duplicate
keys. Its package name must match the adapter, its version must be a recognised
three-part token, and its explicit `bin` map entry for the discovered command must
identify the same regular file. The declared path must remain within the package
root, including through symlinks. Inspection rechecks executable identity, size
and modification time before returning a match; this is an observation, not an
atomic snapshot or proof that executable bytes are unmodified.

`matched` records `kind: node_package`, the recognised package/version, metadata
path and `evidence: package_bin_matches_executable`. Other results are
`not_detected`, `unknown` or `error` with fixed diagnostic codes. Unknown package
names, other metadata values and raw filesystem/parser errors are never returned.
Reported paths and prerelease/build version identifiers may still be private.

Local metadata can be edited or forged. `manager` always remains `unknown` because
npm, pnpm, Yarn, Bun and manual copies can share these layouts. A package version
is distinct from the application's `--version` report; neither overwrites the
other. Matching a wrapper does not inspect its native payload or dependencies.
Native installers, OS package receipts, Windows command shims, string-form `bin`
entries, Cursor packaging, signatures and registry authenticity are not verified.
Failure to find supported metadata does not imply the agent is uninstalled.
These observations must not automatically select an installer or authorise restore.

Package names and bin-map conventions were checked against the public npm registry
metadata on 22 October 2026. Tests use synthetic local fixtures; no installed
package code or registry payload is executed by the inspector or those tests.
