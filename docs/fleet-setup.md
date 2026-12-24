# Fleet setup copy

Copy one machine's agent setup onto other machines from the controller. You read the
setup from one machine, review a plan for each machine you want to copy it to, and
then reet applies it one machine at a time. Each machine keeps a journal, so a copy
can be undone.

## What is copied, and what never is

Copied, for Claude Code, Codex, OpenCode and Pi, from the machine's own global
(home-folder) locations only:

- **Global instruction files**: `~/.claude/CLAUDE.md`, `~/.codex/AGENTS.md`,
  `~/.config/opencode/AGENTS.md` and `~/.pi/agent/AGENTS.md` (or where the agent's own
  override variable points), as whole text.
- **Portable settings**, field by field:

| Agent | File | Fields |
| --- | --- | --- |
| Claude Code | `settings.json` | `permissions`, `outputStyle`, `includeCoAuthoredBy`, `cleanupPeriodDays`, `alwaysThinkingEnabled`, `forceLoginMethod` |
| Codex | `config.toml` | `approval_policy`, `sandbox_mode`, `hide_agent_reasoning`, `file_opener`, `tools` |
| OpenCode | `opencode.json` / `opencode.jsonc` | `permission`, `default_agent`, `theme`, `instructions`, `disabled_providers`, `enabled_providers`, `share`, `autoupdate`, `compaction`, `watcher` |
| Pi | `settings.json` | `theme` |

Never copied: skills (your library puts every Active skill on each machine that follows it), MCP
servers and the fields that turn them on, memory, history, project files, model
defaults (`model`, `defaultModel`, `small_model`, `model_provider`, `model_reasoning_*`,
`model_verbosity`, `model_context_window`, `model_max_output_tokens`, `defaultProvider`),
anything that runs a command (hooks, OpenCode's `formatter`, Pi's `packages`, status
lines, credential helpers), environment variables, providers, and every field the setup
export policy keeps back without explicit credential selection. Claude Code's
`~/.claude.json` and `settings.local.json` are not copied: the first holds account state
the agent rewrites all the time, the second is machine-specific.

A file that looks like it holds a credential refuses the whole read: a private key block
or a well-known token shape in any file, and in a settings file also a password, token or
secret written into a command or an address. The check knows shapes, not secrets, so read
what would be copied before you start. The machine checks before it sends anything, and
the controller checks again; the refusal names the agent and file, never the text.

## Which agents and platforms a copy covers

A fleet setup copy needs Linux or macOS on both machines. A machine that runs Windows is
refused as a source (`409 setup_platform`) and left out as a target (code `platform`),
both with `Setup copies work on Linux and macOS machines. That one runs Windows.`

`reet setup support` prints the same table, and `--json` adds `fleet_copy` to each row.

| Agent | Settings | MCP | Instructions | Fleet copy |
| --- | --- | --- | --- | --- |
| Claude Code | supported | supported | supported | supported |
| Codex | supported | supported | supported | supported |
| OpenCode | supported | supported | supported | supported |
| Pi | supported | unsupported | supported | supported |
| Cursor Agent | unsupported | supported | supported | unsupported |
| Cline | unsupported | unsupported | unsupported | unsupported |
| Antigravity | unsupported | unsupported | unsupported | unsupported |
| GitHub Copilot | unsupported | unsupported | unsupported | unsupported |

## Who may copy, and to which machines

Anyone signed in to the browser except a viewer (owners, admins and members) may copy
setups, as for software batches. A machine accepts a copy only when both are true:

1. it runs a reet that negotiated `setup-apply-v1` and `setup-rollback-v1` with this
   controller, with terminal access on (`reet terminal on`), and is not locked; and
2. its local remote-apply opt-in is on: `reet agent allow-apply on`, the same switch that
   lets the library write skills there. The machine reads it again for every plan, apply
   and undo.

The source machine needs `setup-read-v1` and terminal access; reading does not need
allow-apply. Every other machine is left out with a plain reason (see below).

## How a copy runs

1. **Read and review.** reet reads the source machine and asks every chosen machine for a
   dry-run plan. Each machine maps every file by agent, kind and file name to its own
   location; the source's path is only a label and is never written to. Symlinks,
   unreadable files and anything that is not a regular file are `blocked` and left alone.
   Per file the plan says `create`, `merge`, `unchanged` or `blocked`. For settings,
   `merge` keeps the machine's own file and overwrites only the listed fields the source
   has; fields the source does not have are left as they are. For an instruction file,
   `merge` means its text is replaced, and the plan shows the lines added and removed.
   When a machine's own file looks like it holds a credential, the plan shows none of
   its lines: only the source's lines, as added, and the review says so.
2. **Permissions.** Permission settings are copied. The plan flags any machine where the
   copy would let agents do more without asking: a new Claude Code allow rule or extra
   directory, a dropped deny or ask rule, a more permissive `defaultMode`; a Codex
   `approval_policy` further along `untrusted`, `on-request`, `on-failure`, `never`, or a
   `sandbox_mode` further along `read-only`, `workspace-write`, `danger-full-access`; an
   OpenCode permission that becomes more permissive (`deny`, `ask`, `allow`), a new
   `allow`, or a dropped `deny` or `ask`. Also flagged: a change to Codex `tools`; an
   OpenCode `share` further along `disabled`, `manual`, `auto`, `autoupdate` turned on,
   or a change to `instructions`, `default_agent`, `enabled_providers` or
   `disabled_providers`. Anything reet cannot show to be the same or
   narrower counts as wider. A batch with such a machine needs the typed word `copy`.
3. **Apply.** Machines are applied in the order you chose, one at a time. Each machine
   rebuilds its plan and refuses with `changed` if it no longer matches the one you
   reviewed. It writes through the same journal as `reet setup restore`: a rollback copy
   (mode 0600) of every file it changes, a re-check of each file just before it is
   written, and its own writes undone if anything fails. A failed machine stops the batch;
   you then retry it, skip it and continue, or abandon the batch. A machine that was not
   connected when its turn came is skipped (nothing reached it); one whose connection
   dropped after the request went out is a failure, because it may have applied. A retry
   finds the machine's own completed journal and does not write twice. Skipping or abandoning
   such a machine first asks it whether the copy finished: a plan that no longer matches the
   reviewed one means something was written, so reet asks for its journal and records the
   machine as applied (and undoable) instead of skipped. When the machine cannot be asked, it
   is skipped and the member says to look for the journal on the machine. A controller restart
   resumes the batch.
4. **Undo.** Each applied machine can be undone from its journal, once, even after the
   batch has finished. A machine keeps a copy's undo files for 90 days: after each copy it clears its own fleet copy
   journals that finished longer ago than that, and the ones already undone. It leaves the journals of
   `reet setup restore` alone, and keeps a journal whose files could not all be put back. An Undo on a copy whose
   journal is gone answers `setup_no_journal`. The machine refuses if a file changed after the copy. On the
   machine, `reet setup journals` lists the journal and `reet setup rollback --journal FILE`
   reverses it too.

A merged JSON or JSONC settings file keeps the order of its keys, new keys go after the ones it has, and a target that
keeps `opencode.jsonc` is merged into that file rather than a new `opencode.json`. When the copy carries both
`opencode.json` and `opencode.jsonc`, each goes to the file of its own name, so no two files of a copy are written to
one file. Comments in a merged `opencode.jsonc`
or `config.toml` are not kept. The rollback copy keeps the original.

## Where the copied text is held

Apart from a saved setup (below), this is the one place the controller holds setup text. Between the read and the
batch it is in the controller's memory only, for at most 15 minutes and one review per
person. A review nobody comes back to is deleted from memory within 10 minutes after
that, without any further request. A batch then keeps it in its own table (`setup_batch_content`), and it is deleted
when the batch is done or abandoned, and in any case 24 hours after the batch was made (a
batch still waiting then is abandoned with code `expired`). It is never in a controller
backup: every backup copy is taken with SQLite's `VACUUM INTO`, and reet empties that
table in the copy (with `secure_delete`) before it is used. Restoring a backup therefore
abandons any unfinished setup copy, and says so. The batch record itself keeps machine
names, file names, field names and plan fingerprints, never text.

### A saved setup

A person can also keep a reviewed read on purpose, under a name. A saved setup (table `setup_saved`)
holds the same checked items a batch would, so it stays until the person deletes it, and unlike a
batch's text it is part of every controller backup and comes back when a backup is restored.
Nothing else about it is kept longer: the review it was saved from still expires after 15 minutes, and
no answer and no audit event carries its text (the `setup-saved` event records the action, the name and the
number of files). A name is 1 to 64 characters of plain text and is unique for a person without regard to
case. An account keeps up to 50 saved setups; saving over one that exists is always allowed. Anyone who is not a
viewer can save one, list them and delete them.

The controller also remembers how each enrolled machine stood the last time it was compared with the setup (table
`setup_saved_machines`: `same`, `differs`, or `left_out` with the code that says why it was not checked). Saving writes
the machines of the review it was saved from, and the machine it was read from as `same`; saving over a name leaves
every machine it remembered `left_out` with the code `saved_over` and no `checkedAt`, apart from those the new review
answers, so none of them counts as new. Every review of a saved setup updates the machines it reviewed. Nothing compares on a timer.
`checkedAt` is when that review began. One from before the setup's `updatedAt` was made against files it no longer
holds, so the Setups page shows that machine as not checked. A machine keeps its newest answer: a review that began
before the one remembered, and answers after it, changes nothing. An answer dated later than now (the
server's clock stepped back) gives way to a new one.

A copy or an undo that may have changed a machine ends what every saved setup of that person remembered of it: each
answer becomes `left_out` with the code `files_changed`, and its `checkedAt` is when the copy or the undo ended. That
is a copy that was applied, one that failed after it was sent, one skipped or abandoned after its answer was lost, one
the controller stopped in the middle of, and an undo that finished, stopped part way or lost its answer. A machine the
copy never reached keeps its answer, and so does one that refused an undo. A setup with no answer for the machine keeps
having none, so a new machine stays new. The next review of that machine answers for it again.

A machine's read must fit in one control message: about 60 KB of instruction and settings
text in all. When it does not, the largest file is left out (reason `too_large`) until the rest fits, so one large file
does not block the others. A file the machine has but cannot send is named in the same way: a link (`symlink`, reet does
not follow links) or a file reet could not read or parse (`unreadable`). The review lists them under **Left out on
<host>**, and the answer carries them as `leftOut`: `[{"agent","kind","name","reason"}]`, 32 at most. A machine whose
files were all left out is refused as `nothing`, naming the first, or as `too_large` when every one of them was too
large to send. A file that looks like it holds a credential still
refuses the whole read. A saved setup has no left-out list.

## Use it in the web

Open **Setups** and press **Copy to other machines**. You need a signed-in account that is not a viewer.

1. Choose the machine under **Copy from** and press **Read setup**. Nothing is written. With one machine and no other
   to copy to, its setup can still be read and saved. A saved setup is chosen from the
   same list (under **Saved setups**, above **Machines**) and reviewed with **Review setup**; the machine it came from
   does not need to be online. **Copy to…** beside a saved setup on the Setups page opens the dialog on it.
2. Check what would be copied (each file by its plain name and size), then each other machine: **Ready** machines list every
   file as Create, Merge, Unchanged or Blocked, the settings fields that change and the instruction lines added and
   removed. **Already the same** and **Left out** machines say why. A machine where the copy would let agents do more
   without asking carries a warning that names what widens. What counts: Claude Code permissions; Codex approval_policy,
   sandbox_mode and tools; OpenCode permission, share, instructions, default_agent, autoupdate and its provider lists.
   To keep the setup, type a name under **Save this setup on the controller** and press **Save setup**. The review stays
   open, so you can still start a copy.
3. Tick the machines (ready ones start ticked) and put them in order with the arrows, or **Leave out** the ones you don't
   want. Press **Copy to N machines**.
4. The question names the source machine and when it was read, and each machine in order with what happens to it. It asks
   you to type `copy` only when a chosen machine would widen what agents may do.
5. Follow the copy. On a failure it stops: **Retry**, **Skip and continue** or **Abandon copy**. Each finished machine has
   **Undo copy**, which puts back the files from the machine's rollback copy, or says that a file changed since and leaves
   everything as it is. If you reload the page the copy in progress is offered again.

The page itself has three tabs, and the address keeps the open one (`?tab=copies`, `?tab=command-line`). It opens on
**Saved setups**, unless you have none and the command line has some. Without accounts, for a viewer, and while the server's
remote terminals are off (its default), it is only what came from the command line, with no tabs; with them off the page
says that saved setups and recent copies need them.

**Save a setup**, at the top of the page, keeps one machine's setup without starting a copy, in three steps: the machine
(one that can't be read is listed with why), what to keep (each file with its size, all ticked), and a name. Only that
machine is read. Saving under a name already in use is refused until you press **Save over it**. The last step offers
**Copy to other machines**, and the page compares the new setup with your machines when the dialog closes.

- **Saved setups**: each with where and when it was read, its number of files and how each machine stood when it was last
  compared, with how long ago that was. A machine that `matches` or `differs` did so then; one that is `not checked` says
  why. **Compare again** asks every machine. **Review** beside a machine opens the dialog on that machine alone. A copy
  made from a saved setup compares that setup again when its dialog is closed; every other setup says of the machine
  that its files may have changed since, and so does every setup after an undo, until you compare it. The ⋯ menu shows what
  is inside (file names and sizes, never the text), renames the setup, offers it to new machines, one setup at a time,
  and deletes it, which asks first and changes no machine. A setup that is offered lists each new machine until it has
  been compared or copied to, and a line above the tabs names those machines on every tab, with a **Review** of them all.
- **Recent copies**: past copies, newest first, from any browser. **Open** one to follow it or undo a machine.
- **From the command line**: what `reet setup profile push` keeps, as a table, with the command that makes one. Choose a
  name for its contents, restore commands, revisions and exclusions.

## HTTP API

All routes need a signed-in browser session (any role but viewer) and, for `POST`, the
controller's own origin. Request bodies are JSON and refuse unknown fields. Errors are
`{"error": "...", "code": "...", "message": "...", "field": "..."}` with a plain sentence.

### `POST /api/v2/setup/fleet/source`

Reads the source machine and reviews every target. Nothing is written.

Request: `{"agentId": "SOURCE", "targets": ["ID", ...]}`, or `{"savedId": "ID", "targets": [...]}` to review a saved
setup instead (exactly one of `agentId` and `savedId`). With `savedId` no machine is read and none is left out as the
source, so the machine the setup came from is reviewed like any other; `source` then carries `savedId` and `savedName`
and an empty `agentId`. A saved setup is checked again as a read is: a `422 setup_saved_invalid` says it holds
something this version of reet won't copy, and `404 setup_saved_not_found` that it is gone. `targets` is optional;
without it every enrolled machine except the source is reviewed (at most 100).

`"compare": true`, only with `savedId` (`400 setup_request_invalid` otherwise), asks how the machines stand against the
saved setup and remembers it. No review is held, so the one a person has open stays good, and the answer has no
`readId` or `expiresAt`. The page's **Compare** sends it.

Response `200`:

```json
{
  "readId": "...",
  "expiresAt": 1764000000000,
  "source": {"agentId": "...", "host": "studio", "readAt": 1764000000000},
  "items": [{"agent": "claude", "kind": "instructions", "name": "CLAUDE.md", "format": "text", "label": "/home/me/.claude/CLAUDE.md", "bytes": 812}],
  "machines": [{
    "agentId": "...", "host": "laptop",
    "state": "ready",
    "widens": true,
    "fingerprint": "64 hex",
    "files": [{
      "agent": "claude", "kind": "settings", "name": "settings.json",
      "destination": "/home/me/.claude/settings.json",
      "state": "merge",
      "fields": ["permissions"], "widens": ["permissions"]
    }, {
      "agent": "claude", "kind": "instructions", "name": "CLAUDE.md", "state": "merge",
      "added": ["New line."], "removed": ["Old line."], "truncated": false
    }]
  }]
}
```

`machines[].state` is `ready`, `unchanged` (nothing to change: not an error) or
`excluded`, with `code` and `reason`: `same_machine`, `not_enrolled`, `unsupported`
(older reet), `terminal_off`, `locked`, `not_allowed` (allow-apply off), `offline`, `busy`,
`plan_failed`, `unchanged`. A file's `reason` for `blocked` is `no_location`,
`unreadable` or `destination_symlink` / `destination_error` / `destination_unsupported`.
`added` and `removed` hold at most 40 lines each of up to 200 characters; `truncated`
says some were left out. `holdsCredential: true` means the machine's own file looks like
it holds a credential: `removed` is empty and `added` lists every line of the source's
file, so none of that machine's text leaves it. Settings files are only ever described by
field name, never by value. The review returns no setup text other than those diff lines.

Errors: `404 machine_not_found`; `409 setup_unsupported`, `setup_offline`,
`setup_terminal_off`, `setup_locked`, `setup_busy`, `setup_nothing`;
`413 setup_too_large`; `422 setup_credential` (names the file and agent);
`502 setup_read_invalid`, `setup_failed`; `504 setup_timed_out`.

### `POST /api/v2/setup/saved`, `GET /api/v2/setup/saved`, `PATCH` and `DELETE /api/v2/setup/saved/{id}`

`POST` keeps a held review under a name. Request: `{"readId": "...", "name": "work", "replace": false}`. Response `201`:
a saved setup, with the names and sizes of its files and never their text.

```json
{"id": "...", "name": "work", "sourceHost": "studio", "readAt": 1764000000000,
 "items": [{"agent": "claude", "kind": "instructions", "name": "CLAUDE.md", "format": "text", "bytes": 812}],
 "forNewMachines": false, "createdAt": 0, "updatedAt": 0,
 "machines": [{"agentId": "...", "host": "laptop", "state": "differs", "code": "", "checkedAt": 1764000000000}]}
```

`machines` lists enrolled machines only; `state` is `same`, `differs` or `left_out`. The `code` of one left out is that
of the review, `files_changed` when a copy or an undo may have changed the machine since it was compared (`checkedAt`
is then when that was), or `saved_over` when the setup was saved over and the machine has not been compared since (there
is then no `checkedAt`).

`replace: true` overwrites the saved setup of that name (compared without regard to case) and keeps its id. The review
stays held. `GET` answers `{"saved": [...]}`, newest first. `PATCH` takes exactly one of `{"name": "..."}`, which
renames the saved setup, and `{"forNewMachines": true}`, which offers it to new machines (or stops with `false`), and
answers the saved setup; both or neither is `400 setup_request_invalid`. `DELETE` answers `204`. Errors: `410 setup_read_expired`,
`409 setup_saved_exists` (a name already in use and no `replace`), `409 setup_saved_limit` (the account already has 50
saved setups and this would be a new one), `422 setup_saved_name` (no name, or more than 64
characters) and `404 setup_saved_not_found`.

### `POST /api/v2/setup/fleet/batches`

Request: `{"requestId": "16-128 letters, digits, - or _", "readId": "...", "agents": ["ID", ...], "confirm": ""}`.
`agents` is the order to apply in. `confirm` must be exactly `copy` when any included
machine has `widens`; otherwise it is not checked. What counts as widening is listed under step 2 of
[Use it in the web](#use-it-in-the-web).

Response `201` (new) or `200` (a repeated `requestId` answers the batch it made, even
after the review expired): a batch.

```json
{
  "id": "...", "sourceAgentId": "...", "sourceHost": "studio", "readAt": 1764000000000,
  "state": "pending", "widens": false, "contentHeld": true,
  "createdAt": 0, "updatedAt": 0,
  "members": [{
    "position": 0, "agentId": "...", "host": "laptop", "fingerprint": "...",
    "widens": false, "files": [{"agent": "claude", "kind": "settings", "name": "settings.json", "state": "merge", "fields": ["permissions"]}],
    "state": "pending", "code": "", "reason": "", "journal": "", "undoneAt": 0
  }]
}
```

Batch `state`: `pending`, `running`, `stopped` (a machine failed; retry, skip or
abandon), `done`, `abandoned`. Member `state`: `pending`, `running`, `applied` (with
`journal`), `failed` (with `code`), `skipped` (`offline`, `abandoned`, `expired`,
`paused_by_restore`, or the failure it was skipped over), `excluded` (with `code` and
`reason`, as in the review, or `not_reviewed`). Failure codes: the machine's own `changed`,
`not_allowed`, `locked`, `off`, `busy`, `nothing`, `invalid`, `write_failed`,
`timed_out`, or `connection_lost`, `apply_unsupported`, `bad_answer`, `apply_failed`,
`content_expired`. An apply or undo that answers `timed_out` or loses its connection may
still be writing on that machine; until it ends, that machine answers every setup request
`busy`, so a retry never runs beside it.

Errors: `400 setup_request_invalid`, `setup_batch_empty`, `setup_batch_duplicate`;
`409 setup_batch_source_only`, `setup_batch_in_progress`, `setup_batch_empty`;
`410 setup_read_expired`; `422 request_id_required`, `setup_confirm_required`.

### Following and steering a batch

- `GET /api/v2/setup/fleet/batches/active`: the person's pending, running or stopped batch,
  or `null`.
- `GET /api/v2/setup/fleet/batches`: `{"batches":[...]}`, the person's recent batches of any state,
  newest first, at most 20.
- `GET /api/v2/setup/fleet/batches/{batchId}`: one batch.
- `POST .../batches/{batchId}/members/{position}/retry` and `.../skip`: for a failed
  machine. `POST .../batches/{batchId}/abandon`: between machines.
  Errors: `404 setup_batch_not_found`, `409 setup_batch_member_not_failed`,
  `setup_batch_finished`, `setup_batch_running`, `400 software_batch_position_invalid`.
- `POST .../batches/{batchId}/members/{position}/undo`: undoes one applied machine and
  answers the batch, with that member's `undoneAt` set. Errors: `409 setup_undo_done`,
  `setup_undo_unavailable`, `setup_changed` (a file changed after the copy; nothing was
  changed), `setup_no_journal`, `setup_not_allowed`, `setup_locked`, `setup_offline`,
  `setup_unsupported`, `502 setup_failed`.

Each step is audited: `setup-read`, `setup-batch` (start and finish), `setup-batch-retry`,
`setup-batch-skip` (`setup-batch-landed` instead when the skip found that the copy had finished on the machine, which is
then recorded as applied), `setup-batch-abandon` and `setup-batch-undo`. The audit names machines,
files, fields and journals, never text.

## Protocol

Three negotiated features, each its own permission: `setup-read-v1` (read),
`setup-apply-v1` (plan, the dry run, and apply) and `setup-rollback-v1` (undo). A machine
claims each only when the controller advertised it and terminal access is on; a controller
never sends an operation the machine did not negotiate, and a machine treats one as a
protocol error. The message is `setup_fleet` with `op` `read`, `plan`, `apply` or
`rollback`, answered by `setup_fleet_result` with closed reasons only; paths, error text
and file contents other than the read's items stay on the machine.
