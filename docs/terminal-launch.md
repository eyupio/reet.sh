# Launch requests: starting an agent in a terminal session

A launch request asks a machine to start one of its installed agent CLIs (`claude`,
`codex`, `opencode`, `cline`, `antigravity`, `copilot`) in a chosen folder, with an optional model and an
optional opening prompt, instead of the plain login shell that a terminal session
starts today. It is an optional field set on the existing create-session call
and on [a start that the server carries](#starts-the-server-carries).
Nothing changes for a plain shell: the arguments the connector gives tmux for a
create without a tool are byte-identical to before.

The controller never sends a shell string or a program path. It names a tool id.
The connector looks that id up in a table built into its own binary and decides
the program and arguments itself.

This document describes what the code does. The web form, the page of a start and the
entry points that lead to them are described in [Start an agent session](start-agent-session.md).

## Compatible private extension

After authenticating an agent, the HTTP websocket upgrade advertises
`X-Reet-Terminal-Features: command-history-v1,launch-v1`. A connector that
understands `launch-v1` records it and reports the capability below. An older
connector splits the header on commas and ignores the token it does not know, so
it connects unchanged.

A connector reports `launch:true` and `tools:[...]` in its capabilities only when
all of these hold: `launch-v1` was negotiated, it has the terminal dispatcher, it
was given a tool lister, and it runs on Linux or macOS. `launch` requires
`terminalControl`. `tools` is the sorted, de-duplicated list of preset tool ids
whose binary was found on the connector's `PATH`; it is omitted when empty and
cannot be set without `launch`. The capabilities already reach
`/api/v2/terminal/machines` and `/api/v2/machines/health`, so both show `launch`
and `tools` for a launch-capable machine and omit them for an older one.

The broker checks the stored capabilities for the current connection generation
before it sends any launch field. A peer without `launch` is never sent one and
nothing is reserved. The connector also refuses, with `launch_failed`, a create
that carries a tool on a connection that did not negotiate `launch-v1`; it never
substitutes a shell. There is no protocol version bump, no arbitrary exec
operation and no decoder relaxation. The control frame limit is 64 KiB, so an
8,000-byte prompt still fits when every byte is escaped in JSON.

## Wire fields and limits

`terminalproto.Create` gains four optional flat string fields, so it stays a
comparable struct and `omitempty` keeps a plain create unchanged. They are named
`tool`, not `agent`, because `agentId` already means the machine.

| Field | Meaning | Limits |
| --- | --- | --- |
| `tool` | Tool id | One of `claude`, `codex`, `opencode`; `cline`, `antigravity` and `copilot` under `agents-v2`. `gemini` is retired and refused like any unknown tool |
| `model` | Model id, optional | 1 to 100 bytes; letters, digits and `. _ : / @ + -`; the first character must be a letter or digit |
| `provider` | Billing source, optional | A provider id written like a model id. Only for Cline, and only to a connector that negotiated `terminal-provider-v1`, which the controller sends to a machine that reports `terminalProvider`; an older connector refuses the field as invalid. It becomes `--provider <id>` ahead of `--model`. Cline 3.0.74's captured help lists `-P, --provider <id>` (default `cline`) but not which ids the TUI accepts |
| `dir` | Folder, optional | Absolute; at most 4,096 bytes; valid UTF-8; no control characters |
| `prompt` | Opening prompt, optional | At most 8,000 bytes; valid UTF-8; no control characters except newline; must not begin with `-` |

`model`, `provider`, `dir` or `prompt` without `tool` is refused. Strict decoding is
unchanged: an unknown field is refused. The controller and the connector both
validate; the connector validates again before it starts anything.

The leading `-` rule exists so that a prompt can never be read as a flag by a tool
that takes the prompt after a flag of its own (see the presets).

## What is kept

The opening prompt is kept with the session, in the controller's database, capped at 8,000 bytes (the
limit above). Only the session's owner can read it. The session list carries a 300-character excerpt
(`promptExcerpt`, with `promptMore` when there was more), and a create reply carries the same excerpt
because the row is read back after it is written. The whole text comes from
`GET /api/v2/terminal/sessions/{id}/prompt`, which answers `{"prompt": "..."}` with `Cache-Control: no-store`;
a session that is not the caller's answers 404 "session not found", as the inspect route does, and a malformed id is a
400. Archiving the session clears the prompt, both from the session and from the copy kept with its create
request, so the endpoint then answers an empty prompt and a retry of that create request that carried a
prompt answers a conflict instead of replaying. The prompt is never written to the audit trail or to logs.

## Session titles

`title` is optional on the create call. A request that leaves it out, or sends only spaces, is named by the
controller before anything else is checked, so the browser, the API, a project run and a saved draft
(a draft with a prompt but no title) all name a session the same way. A title that is sent is validated and
kept exactly as sent: 1 to 80 plain characters, as before.

The name is made from the request alone, with no model, no network and no clock, so a retry of a create
whose reply was lost asks for the same session under the same name. It is:

1. **The work the prompt asks for**, if the prompt says anything. The first line with something to say,
   without control characters. Blank lines, code fences, the `Use the {name} skill.` line and lines with
   no letter or digit are skipped. A leading heading, quote or list marker, and leading English filler
   (a greeting, "please", "can you", "I'd like you to", "help me", "let's"), are removed. The name
   ends at the first sentence: a `?` or `!`, or a `.` after a word of three or more characters with no
   full stop in it ("e.g." does not end one), once at least 8 characters have been read. It is trimmed
   of trailing punctuation and an ASCII first letter is capitalised; other scripts are left alone. Over
   60 characters it is cut at the last space (not earlier than the 20th character), or at 60 if there is
   none, and ends in an ellipsis.
2. **Otherwise the agent and folder**: the agent's name ("Claude Code", "Codex", "OpenCode",
   "Cline", "Google Antigravity (AGY)", "GitHub Copilot") or "Terminal" for a plain shell, then · and the last
   part of the folder when there is one and it holds no control or format characters.

The rules live in `terminalproto.PromptTitle` and `terminalproto.AutoTitle`. The browser mirrors them
(`promptTitle` and `titleFor` in `web/src/lib/agentLaunch.ts`) so the title the dialog suggests is the
one the controller would give, and both are tested against the same cases in
`internal/terminalproto/testdata/autotitle.json`. A session that already has a title is never renamed by
this; Rename works as before.

## Structured chats

`terminalproto.Create` also has `structured`, `trust` and `resumeAcp` fields, sent only after `acp-v1` (see
[structured sessions](https://github.com/eyupio/reet.sh/blob/main/docs/structured-sessions.md)). `structured: true` is accepted only with a reviewed chat tool
(`opencode`, `cline`, or Claude Code and Codex for an account that has turned their chats on in Settings > Agents) and without a
worktree, resume, YOLO, base or effort; the machine starts that agent's chat process (`opencode acp`, `cline --acp`, or
the pinned Claude/Codex adapter) instead of tmux. `trust: true` confirms the
repository-plugin warning, which OpenCode is the only reviewed tool to read. `resumeAcp` is a native session id owned by one of the account's closed structured sessions
of the same tool and folder on that machine (OpenCode `ses_…`, Claude and Codex UUIDs, Cline
`<milliseconds>_<5 characters>_cli`); the machine loads its history instead of creating a new session. A structured create reserves the same session record and quota as a shell, but the session has
no terminal: attach, resize, history and command-history requests answer not found. `acp_prompt`, `acp_cancel` and
`acp_permission` carry the chat; `acp_event` carries bounded updates back. The seven conditions and the approval rules are
in [structured sessions](https://github.com/eyupio/reet.sh/blob/main/docs/structured-sessions.md).

## Presets

The table is built into the connector. A tool is offered only if it is in the
table and `exec.LookPath` finds its binary on the connector's `PATH`. The resolved
path must also be absolute and contain only letters, digits and `. _ + @ / -`,
because tmux hands a one-argument command to `sh -c`; a binary at any other path
is treated as not installed. The model and the prompt are each exactly one
argument element. No preset uses an approval-bypass, auto-approve, print, exec or
other one-shot flag unless the person chose YOLO and the machine accepts it. A
test pins the ordinary flags to `--model`, `--prompt`,
`--prompt-interactive` and `--interactive`, and the YOLO flags to the reviewed rows below.

| Tool | Arguments (with a model and a prompt) | Confirmed from |
| --- | --- | --- |
| `claude` | `claude [--dangerously-skip-permissions] [--continue \| --resume <id>] [--effort <level>] [--model <model>] [-- <prompt>]` | `claude --help` on Claude Code 2.1.319, captured in `internal/terminalhost/testdata/help/claude.txt` with the registry tarball and integrity in `sources.json`: "Usage: claude [options] [command] [prompt]", `-c, --continue` ("Continue the most recent conversation in the current directory"), `-r, --resume [value]`, `--dangerously-skip-permissions`, `--effort <level>` and `--model <model>`. The bundled argument parser of 2.1.310 was read to confirm that `--` ends options. Only version and help were run. |
| `codex` | `codex [--ask-for-approval never] [resume --last \| resume <id>] [-c model_reasoning_effort=<level>] [--model <model>] [-- <prompt>]` | `codex --help` and `codex resume --help` on codex-cli 0.166.0, captured in `internal/terminalhost/testdata/help/codex.txt` with the registry tarball and integrity in `sources.json`: `--model`, `-a/--ask-for-approval`, `-c/--config <key=value>` and a `resume` subcommand that takes the same options plus `--last`, with an optional `PROMPT`. Codex has no effort flag, so the level is a `model_reasoning_effort` config override, which the help does not name; the argv was run through the real terminal UI under a pty against a stand-in provider (no account, network or real model) on codex-cli 0.156.1 and 0.166.0, and the provider received the chosen model, effort and approval policy and, for `resume`, the earlier turns (probe report, "Codex terminal probes"). |
| `opencode` | `opencode --model <model> --prompt <prompt>` | https://opencode.ai/docs/cli/: "opencode [project]" starts the terminal UI, with `--prompt` and `--model`. The positional is a project path, so the prompt goes through the flag. |
| `antigravity` | `agy --model <model> --prompt-interactive <prompt>` | Antigravity CLI 1.5.0 captured version/help in `internal/terminalhost/testdata/help/agy.txt`; official archive and verified SHA-256 in `sources.json`. `--prompt` is a print-mode alias and is not used. The `agy` alias distinguishes the CLI from the desktop app. |
| `copilot` | `copilot [--allow-all] [--reasoning-effort <level>] [--model <model>] [--interactive <prompt>]` | `copilot --help`, `copilot help sessions` and `copilot help permissions` on GitHub Copilot CLI 1.0.112, captured in `internal/terminalhost/testdata/help/copilot.txt` with the registry tarballs and integrity in `sources.json`: `-i, --interactive <prompt>` ("Start interactive mode and automatically execute this prompt"), `--model <model>`, `--reasoning-effort <level>` and `--allow-all` ("Enable all permissions"). `-p, --prompt` is "non-interactive mode (exits after completion)" and is not used. Only version and help were run, signed out. |

## Models read from the machine

A connector that negotiated `models-v1` can list the models its agent reports.
With `models-detail-v1` it lists those of every agent reet can launch, with each
model's name and the efforts it takes; an older connector lists only OpenCode's, and the
browser says to update reet there and keeps its suggestions plus Other….
A listed name is a suggestion, not proof that the model works: the launch path
still sends the explicit `Create.Model` under the existing rule and never reads
the list. The machine's local switch is
`reet terminal models on|off|status` (on by default, refused while terminal
access is off). The shared picker in the launch bar, Start an agent and Add project/Project
settings reads this cached list, with favourites, reet's suggestions and
Other… when it cannot. Settings › Agents has no single machine, so its pickers
read the lists of every machine. A machine's
**Settings → Agents** shows each installed agent's state last read (“42 read
3 h ago”, “not supported”, “couldn't read: timed out”, “off”, “offline” or
“update”) and offers Refresh only while the machine is online and
models-capable. See [agent models](agent-models.md) for the command's
environment, limits, cache and API.

## Uploaded images

An image attached in the browser is stored by the machine outside the project and
the browser types its path into the session. reet makes no claim that a particular
agent turns that path into an image attachment: the path is text, and the agent and
model decide what to do with it. Per-agent image-path behaviour at the pinned
versions has not been checked, so the interface says it is a path. See
[terminal workspace](terminal-workspace.md) for the upload limits and privacy.
[A start that the server carries](#starts-the-server-carries) is different: the
server holds its images, sends them to the machine just before the agent starts and
adds their paths to the opening prompt.

With no model the `--model <model>` pair is left out; with no prompt the prompt
part is left out. Claude Code's row was re-confirmed against its 2.1.319 captured help; the other rows were
confirmed on 2026-10-25 from the documentation and source cited, or from the captured help named in their row. A tool whose syntax cannot be confirmed is not
offered. `pi` and `cursor` are not offered for that reason.

### The one-word prompt rule (claude and codex)

`claude` and `codex` take the prompt as an operand after `--`. Their parsers can
still treat the first operand as a subcommand name after `--`: Claude Code's
parser would run `claude purge`, `claude update` or `claude install` for a prompt
that is just `purge`, `update` or `install`. A subcommand name is one word, so for
these two tools a prompt must contain a space or a newline. The same rule is
applied to `codex` as defence in depth; whether codex needs it is not documented
(see "Known limits"). `opencode` takes the prompt as the value of a
flag and is not affected. The controller refuses a one-word prompt before it
sends anything (`prompt_unsupported`), and the connector refuses it again.

## Starting the program

The connector appends the program and its arguments to `tmux new-session` as
separate arguments; tmux runs several arguments directly, without a shell. The
working directory is the resolved `dir`, or the enrolled home when `dir` is empty.
The environment is the existing sanitised allowlist. The model never travels as an
environment variable. `remain-on-exit` stays on, so a session whose agent exits
keeps its exit status.

### Folder policy

When `dir` is given the connector requires it to be absolute, resolves it with
symlinks followed, and requires the result to exist, to be a directory and to lie
within the enrolled home (also resolved; a sibling such as `home-other` is not
inside). The home is the boundary in this change. A refusal is the result code
`launch_failed`. The folder is resolved before any session, receipt or registry
entry is written, so a refused launch leaves nothing behind on the machine.

### tmux argument escaping

Two tmux behaviours would otherwise change what the program receives, so the
connector escapes them:

- `new-session -c` is format-expanded. A folder named `a#(command)` would run
  `command`, and `#S` or `#{...}` would rewrite the path. The connector doubles
  every `#` in the `-c` value so tmux reads it literally.
- tmux reads an argument that ends in `;` as a command separator unless the
  character before it is a backslash, which it replaces by `;`. The connector
  inserts a backslash before a final `;` in every `new-session` argument (`-c`,
  the `-e` value, the program and each argument), so `fix it;` reaches the program
  as `fix it;`. A `;` anywhere else is literal and left alone.

Both were checked with a real tmux and a recording program.

## Errors

| Cause | Status | Code | Sentence |
| --- | --- | --- | --- |
| One-word prompt for `claude` or `codex` | 422 | `prompt_unsupported` | "Write the opening prompt as at least two words." |
| Machine did not negotiate `launch-v1` | 409 | `launch_unsupported` | "Update reet on that machine to start agents." |
| Connector refused and the tool is not in the machine's reported `tools` | 422 | `tool_not_installed` | "That agent isn't installed on that machine." |
| Chat with a tool that is not in the machine's reported `tools` | 422 | `tool_not_installed` | "That agent isn't installed on that machine." |
| Connector refused for any other reason | 422 | `folder_unavailable` | "That folder isn't available on that machine." |
| Malformed request (unknown field, bad tool, model, folder or prompt) | 400 | the existing invalid-request response | |

On the wire the connector has one new result code, `launch_failed`, for a refused
folder, a missing binary or a refused prompt. It does not say which, so the
controller decides between `tool_not_installed` and `folder_unavailable` from the
`tools` the machine reported. If a tool listed in `tools` disappears before the start, the person sees
the folder sentence; the session still ends `lost` and is never shown as running.
A session whose launch was refused is recorded as `lost`, and a replay of that
request id returns the same refusal without contacting the machine.
[A start that the server carries](#starts-the-server-carries) is refused with the same
codes and sentences. One that fails later has a code and a sentence of its own for what
is answered here with a status and no code.

Viewers, API and MCP tokens, and legacy auth modes are blocked by the existing
terminal access checks, exactly as for a plain create. The local consent check is unchanged.

Two things limit how many sessions may be live. A machine runs at most 32, terminals and
chats counted together, and refuses the next one: 409 with no code and "terminal session
limit reached". The browser workspace stops earlier by itself, at 24 on a machine and 64
across the account. The controller counts none.

## Idempotency

The whole `Create` is the idempotency key: the controller stores its JSON with the
create request, and the connector compares the whole value on a retry. The same
request id with the same fields returns the same session and starts nothing
second. The same request id with any changed field, launch or not, is a 409.

[A start that the server carries](#starts-the-server-carries) is known by its id
alone: the same id answers the start that is held, whatever else the request says.

## Where the prompt is kept

Because the whole `Create` is the idempotency record, the opening prompt is stored
in the controller's database row for that create request and in the machine's
private registry file, which is readable only by its owner. It is not written to
the audit trail, to logs or to browser storage. It is on the command line of the
agent process, so other users of that machine can see it in the process list.
Secrets do not belong in a prompt.

The prompt of [a start that the server carries](#starts-the-server-carries) is only
in the server's memory until the start asks the machine for its session.

## Audit

A launch writes one audit event, action `terminal-launch`, source `ui`, with the
detail `machine` (the agent id), `host`, `tool`, `model` and `dir`. The prompt is
never included. The event is written only when the call that learned the session
had started is a create with a tool; a replay of a known outcome and a refusal
write nothing. [A start that the server carries](#starts-the-server-carries) writes
it when its session begins, and a `terminal-upload` event, with the type and a size
bucket, for each image it sends to the machine.

## Starts the server carries

A start is everything between the press and the session: get the code, in a new reet
microVM or on the machine, look at the skills, send the images, start the agent or the
terminal. The server holds it under a request id and runs it by itself, so it goes on
when the page that asked for it is closed. The code is `session_starts.go` and
`start_*.go` in `internal/api`.

| `by` | Asked for with | Can pause | Can be tried again | Takes images and messages |
| --- | --- | --- | --- | --- |
| `browser` | `POST /api/v2/terminal/starts` | An agent in a microVM | Yes | Images for an agent, messages for a chat |
| `mcp` | `reet_start_agent_session` on an MCP connection | No | No | No |
| `gaffer` | The same tool, called by Gaffer | No | No | No |
| `machine` | `reet agent session start` | No | No | No |

The account's browser can read, stop and dismiss all four. Only a `browser` start can
carry YOLO or trust. The other callers read their own starts in a shorter form, in
which a stopped start is `failed`.

The create route (`POST /api/v2/terminal/sessions`) and the clone route
(`POST /api/v2/folder-projects/from-github`) hold no start. **Start an agent** posts a
start, from every page that opens it and from a desk, and then shows the start's page
([Start an agent session](start-agent-session.md#after-you-press-start)). So does
**New terminal** in Sessions and on Home: a start with no `tool`, and with `empty` for a
microVM without code. Home's launch bar and first session guide, the backlog and its
composer, **Continue**, and the clone for a Factory outcome still use those two, and so do
the other shells: a press on a machine in Sessions, **Open terminal** on Machines, a
terminal in an agent's folder and a desk's.

### Routes of a start

The routes are under `/api/v2/terminal/starts`. "The start" is its state, its steps and
what can be done with it. Only `GET {id}` adds `launch` (the prompt and the choices),
`images` (those it still holds), `askedImages` (how many it was posted with), `messages`, and
`askedDir` (for a saved project in a new microVM: the folder that the project had when the
start was posted, or when it was tried again and got the code anew).

| Route | Takes | Answers | Refuses with |
| --- | --- | --- | --- |
| `POST` | The create route's body, with `where` (`vm` or `machine`), `repo`, `from` (`github` or `folder`), `code` (what the page showed that a saved project's new microVM gets: its repository, or the folder that is copied), `empty`, and `images`, the number of images sent before it | 202 the start; 200 when the id is held already | 409 `start_restarted`, `other_code`, `images_missing`; 422 `where_unknown`, `not_in_a_new_place` (it continues a session or links other projects), `empty_for_terminal` (an agent in an empty microVM); 429 `start_limit`, `clone_limit`; 500 `server_error`; 503 `server_closing`; the checks below |
| `GET {id}` | | 200 the whole start | 404 `start_not_held` |
| `POST {id}/stop` | | 200 the start | 404 `start_not_held`; 409 `start_ended` (it started or failed), `start_too_late` (its session has been asked for) |
| `POST {id}/answer` | `pause`: the question it answers, `skills` or `yolo` | 200 the start, which goes on without them | 404 `start_not_held`; 409 `pause_over` |
| `POST {id}/retry` | `requestId`: a new id; `from`: `folder` to copy the project's folder, when `canCopy` is true. No other choice can be changed | 202 the new start, which replaces the old; 200 when the new id is held already | 404 `start_not_held`; 409 `start_restarted`, `retry_unavailable`, `other_code`, `images_gone`; 429 `start_limit`, `clone_limit`; 500 `server_error`; 503 `server_closing`; the checks below |
| `POST {id}/dismiss` | | 204, also when it is not held | 409 `start_running` |
| `POST {id}/messages` | `id`: 16 to 128 letters, digits, `-` and `_`; `text` | 200 the start; the same `id` again is the same message | 404 `start_not_held`; 409 `chat_only`, `messages_full`, `start_ended` (with the start under `start`: once that is `started`, its session is where to send it) |
| `PUT {id}/images/{n}` | One image, before the start is posted; `n` counts from 0 | 204 | 408 `upload_slow`; 409 `images_taken`, `start_restarted`; 413 `upload_too_large`, `images_too_large`, `images_full`; 415 `upload_type`; 429 `upload_busy`, `upload_rate_limited`; 500 `images_unkept`, `server_error` |
| `GET {id}/images/{n}` | | 200 the image | 404 with no code |

Each can also refuse with no code: 400 (malformed), 403 (the terminal access checks), and
415 for a `POST` that is not `application/json`, even one with no body. `GET {id}`,
`GET {id}/images/{n}` and `dismiss` work while terminals are switched off on the server.

A start's id is 32 lower-case hexadecimal characters, so a UUID with hyphens is a 400. An
id that was used and is no longer held is `start_restarted`, whether or not the server
restarted.

`POST` and `retry` first check what can be known without asking a machine, and then hold
nothing when they refuse:

- **With no code to get**, as the create route does: 400 `desk_invalid`;
  403 `yolo_not_allowed`; 404 `project_not_found`, `acp_resume_not_found`; 409
  `vm_destroyed`, `machine_locked`, `yolo_refused` (not in a microVM, which asks),
  `project_no_yolo`, `project_no_yolo_unread` (not in a sleeping microVM, which asks once
  it is back), `project_variables` (the session could not be given its project's
  variables, or removed ones are not deleted there yet; the sentence names the project),
  `launch_unsupported`, `launch_option_unsupported`, `launch_option_needs_update`,
  `resume_unsupported`, `worktree_unsupported`, `acp_worktree_unsupported`,
  `with_unsupported`, `shell_dir_unsupported`, `acp_unavailable`,
  `acp_history_unsupported`, `chat_off`; 422 `project_machine_mismatch`,
  `project_folder_mismatch`, `with_invalid`, `tool_unavailable`, `no_chat_for_tool`,
  `tool_not_installed`, `prompt_unsupported`, `prompt_too_long`. Where the create route
  has only a status, a start has a code: 503 `machine_unavailable` when the machine is
  offline, 400 `invalid_launch` for a launch that is not well formed.
- **In a new microVM, or with a repository to clone**, as the clone route does: 404
  `project_not_found`; 409 `project_limit`, `vm_locked`, `machine_offline`,
  `vm_unsupported`, `repo_clone_unsupported`, `vm_copy_unsupported`; 422
  `empty_needs_vm`, `from_unknown`, `copy_needs_project`, `like_needs_vm`, `no_github`,
  `invalid_repo`, `unknown_machine`. From the first list also `desk_invalid`,
  `yolo_not_allowed`, `launch_option_unsupported`, `chat_off`, `tool_unavailable`,
  `no_chat_for_tool`, `prompt_unsupported` and `prompt_too_long`; and for a new microVM
  409 `project_no_yolo` and `project_no_yolo_unread`.
- **With images, when `where` is `machine`**: 409 `machine_locked`, `uploads_off`,
  `upload_unsupported`; 503 `machine_unavailable`.

What is only found later fails the start, with the `code`, `field`, `sentence` and
`detail` that those routes and the upload routes give. Two codes are a start's own:
`pause_expired` and `images_gone`.

A start is read without the status of those answers, so for what they say with a status
and no code a `browser` start has a code and a sentence for a person:
`machine_unavailable` (the machine cannot be reached, or never said what became of the
session), `session_limit`, `request_changed`, `unknown_machine`, `machine_refused` and
`invalid_launch`. `code` is empty, with a sentence all the same, when the machine took the
request and nothing runs there, and when the server is closing. The other callers' starts
have no code for a session that did not start, and say why in the words that caller is
given.

### States and steps

`state` is `starting`, `paused` (`pause` holds the question and until when it is asked),
`stopping` (the microVM it made is being dealt with), `started`, `failed` or `stopped`.
`canStop`, `canRetry` and `canCopy` say what can be done now. `seen` says that its page was
read since it ended: Home and the bell show a failed start until then.

A start asks `skills` when its microVM has reported none of the library's skills, and
`yolo` when its microVM, or by now its project or the account, does not take YOLO. It
can ask both, one after the other.

`endedAt` is when it started, failed or was stopped, in Unix milliseconds. For one that
started that is when its session was there: messages that waited are handed over after it,
and until they are the start is still `starting`.

A `browser` start that fails, or asks something, tells its person when its page has not read
it in the 10 seconds after: they may have left while it ran. They get a notification in reet
that opens the start's page, never an email ([Notifications](notifications.md)). It names
the agent and the repository or folder, and not the start's title, which may be the prompt's
words. Only `GET {id}` counts as the page reading it, and the listing does not. Nobody is
told of a start that was answered, stopped, dismissed or tried again in that time, or of one
that started. The other callers' starts tell nobody, as whoever
asked reads how they went.

`session` names the session from the moment it is asked for, whatever becomes of it, so
that the two can be shown as one. A session that is named need not run: only a `started`
start says that it did. It is absent until the machine is asked, and when the machine
refused. When the machine refuses the effort that an agent's start took from its person's
starred default, reet asks for a second session without it, and `session` names that one.

When the machine refused the create, its session is taken out of history before the start
is seen as failed, or asks for that second one, so that one refusal is one row. A session
whose create the machine took, or may have taken, is left in the list: when it is `lost` it
can come back with its machine.

`GET /api/v2/terminal/sessions` lists starts under `starts`: those that have not ended,
and, until they are dismissed, those that failed and those that started and still hold a
message that the chat's queue refused. Asked with `?session=<id>`, the listing also
names the start that began that session, until it is dismissed or let go of, so that a
page can say again how it went. Any other is read by its id only. A start's
session may be in the same answer: the two are one, and `session` names it.

`projectId` is the project a start runs in. A start in a new microVM has none until its
code is there; until then `askedProjectId` names the saved project it was asked for, if
there is one.

| Step | A start has it when | `stage` can be |
| --- | --- | --- |
| `machine` | Always | `vm`, `connect`, for a new microVM |
| `code` | It starts in a folder or a project, or gets its code first | `clone`, also for a copy; `resolving`, `worktree`, where there was no code to get and no images are sent |
| `skills` | An agent starts in a new microVM, or in one that follows the library and has reported no skills | `skills` |
| `agent` or `shell` | Always | `starting`, `confirming`; `resolving`, `worktree`, where they are not the code's |

A step is `waiting`, `running`, `done`, `skipped` (the start went on without skills), or
`paused`, `failed` or `stopped` where the start is. `stage` is the newest of a step that
is not done.

A step carries `began` once the step before it is done, and `ended` once it is over
itself, in Unix milliseconds. It carries neither:

- when both are the same moment, as for a machine that was there already;
- when the server does not know them: a machine that reports no launch stages of an agent
  in a terminal never says when a folder that was there already was ready, so once the
  session is there neither `code` nor `agent` has a time.

No machine reports the launch stages of a chat. Once a chat is asked for, all before it is
`done`, and the `agent` step runs from then on, with a worktree that is made for it.

The last step also covers sending the images. It ends when the start does (`endedAt`), and
handing over the messages is no part of its time.

Skills that came while the start asked about them are `done` once it is answered, and not
`skipped`.

### Limits of a start

| What | At most | Kept |
| --- | --- | --- |
| Starts that have not ended | 32 an account, however they were asked for | Until they end |
| Starts that have ended | 50 an account; past that, the first to go are the `browser` starts that started more than 10 minutes ago with nothing for their person to see to, then those that no browser asked for, then the other `browser` starts, and of each kind the oldest | A failed one, one with a message that the chat's queue refused, and a `browser` start that started, 24 hours; any other 10 minutes |
| Clones and new microVMs at work | 5 an account, with those of the clone route | |
| An unanswered question | | 2 hours, then the start fails with `pause_expired` |
| Images | 20 a start, 5 MiB each, 50 MiB a start, 200 MiB an account | 1 hour for a start to take them; then until its session has started, it is stopped or it is no longer held |
| Uploads | 20 a minute and 2 at once for an account, with those to sessions and machines; 2 minutes to send one | |
| Messages | 10 a start, 8,000 bytes each | Until the chat's queue has them |
| Ids | | 30 days |

Old starts and images are cleared every 5 minutes, so they may be there a little longer.
Dismissing a `browser` start drops it at once. Dismissing another only takes it off the
list: its caller can read it until 10 minutes after it ended. When an account's images
are full, its oldest failed starts, but no `uncertain` one, give up theirs and can no
longer be tried again.

### What a start keeps where

| What | Where |
| --- | --- |
| The start, its prompt, choices and steps, and its messages | Memory |
| Its id | The database (`session_start_requests`), from the moment it is held |
| Its images | Files in `start-images` beside the database, readable only by the server's user |
| A new microVM and its temporary project | The database, with their audit events, as they are made |
| The session, with the prompt and the paths of the images in it | The database, when the machine is asked for it |
| Messages for the chat | The chat's queue in the database, once the agent is there |
| What its person is told of it: the agent, the repository or folder, and the start's sentence or question | The database, as a [notification](notifications.md), which stays when the start goes |

A restart takes every start with its prompt, its messages and its images. A session that
was asked for is still under Sessions. A server that closes tells the person of each
start of theirs that it ends and that no page is showing; one that is killed tells nobody.
A microVM that has its project is cleaned up as
any temporary one; one that has none yet is destroyed after an hour, unless something
uses it. A server that closes while it hands over messages puts the rest in the chat's
queue.

Deleting an account stops its starts, waits up to 15 seconds for the microVMs they made to
go, and then drops its other starts and its images. What is still going after that stays
on the person's machine, as their other sessions and microVMs do: a microVM that takes
longer to make or to remove, a clone onto the machine itself that was running, and an
agent whose session had been asked for.

A backup of the server is a copy of the database. It has the ids, the sessions and
the notifications, and none of what is only in memory or in `start-images`.

### What may surprise

- **`uncertain`**: the machine was asked for the session and never said what became of
  it, so an agent may be running. `sentence` says that reet lost touch with the machine,
  and that Try again finds out. Try again checks nothing and sends that very create
  again, under its first id, so there is no second agent. If the agent was running, the
  start has its session. If no session runs, because none began or because it has ended
  since, that try fails and says that it is not running, and the next press starts one.
  Such a try cannot be stopped. Any other caller's start has no Try again: its
  `sentence` says that the agent may have started, and to check the sessions before
  asking again.
- **Another microVM**: a start that failed keeps its microVM once the code is in it, or
  once it runs if it is an empty one, and Try again starts there. It goes about half an hour
  after it was made, as [any that nothing uses](reet-microvms.md#a-vm-ends-when-its-work-is-done).
  If its project there has gone, Try again makes a new microVM. `vmRemade` says that the
  first one had gone too.
- **Other code**: YOLO and the trust in a folder were given for some code. When a try would
  get other code with them, it is refused with `other_code` and the start stays as it was:
  its project has another repository (for a copy, another folder) or is on another machine
  by now, the project that its code is in was moved to another folder or machine, or `from`
  asks for a copy in place of a clone. The person gives them again on a new start. A `POST`
  with one of them is refused in the same way, and holds nothing, when the project has other
  code than its `code` says, or is on another machine than its `agentId`. A page reads its
  projects only every so often. A `POST` with no `code` is not compared.
- **YOLO stays off** in every later try, once its person let the start go on without it.
  Skills are looked at again, and may be asked about again.
- **A microVM can outlive a stop.** A stop removes the one the start made, unless a
  session was ever started in it, another start or a Factory outcome uses it, or somebody
  added or kept a project in it. It also stays when reet cannot find out or its host
  cannot remove it. `sentence` then names it. A microVM that the person chose, and a clone
  on the machine itself, are left alone.

## Known limits

- If a machine is downgraded after a launch was recorded, replaying that request id is
  still answered from the record: the broker looks the id up before it checks what the
  machine can do. The machine has to be connected. A chat that continues an earlier one
  is one exception: its machine is checked first, so a replay gets the 409 update
  sentence. A plain terminal in a desk pane is the other: replayed through the create
  route on a machine that no longer has `desk-shell-v1`, it is sent without its pane, no
  longer matches the record and gets 409.
- Audit is written at most once in practice, but if the reply to the first create
  is lost, that attempt is not audited and the retry that resolves it is. Two
  concurrent retries racing on exactly that path could both write an event; this is
  unlikely because the resolver uses a try-lock.
- tmux 3.2 is the minimum the connector requires. The semicolon rule was checked
  against real tmux 3.4 and 3.5a and, for 3.2, by reading `cmd_parse_from_arguments`
  in the 3.2 source. tmux 3.2 itself was not run.
- Standard clap behaviour ends subcommand matching after `--`, so `codex` is
  probably safe from the subcommand problem, but codex documents `--` only for
  `codex mcp add`. The one-word rule is applied to it regardless.
- `opencode` is safe from a prompt being read as a flag only because
  the prompt cannot begin with `-`. opencode's current parser was not read from
  source; its flags come from its documentation.
- A retry of an already-recorded request id does not look up the binary or the
  folder again. If the binary disappears between the check and tmux starting it,
  the pane ends and the session is reconciled to `exited`, never `running`.
- Windows is not supported; no launch capability is reported there.

## What this does not establish

A started session means only that the connector started the program in tmux in
that folder. It does not establish that the agent is signed in, has network
access, understands the prompt or is making progress, and it does not show that a
model name exists; the agent will say so itself. It does not stop a person typing
something else into the session afterwards.

The web form, its entry points (the Terminals workspace and the machine card)
and the Activity label for `terminal-launch` are described in
[Start an agent session](start-agent-session.md).

## Catalogue and named bases (`agents-v2`)

The controller advertises `agents-v2` alongside the existing feature tokens. A
connector reports `agentsV2:true` and optional `osVersion` only after negotiating
that token. The additional `antigravity-cli-v1` token gates the AGY tool id: an older controller whose `agents-v2` catalogue predates AGY receives no AGY claim. `copilot-cli-v1` gates the `copilot` tool id in both directions: a connector lists the tool only to a controller that advertised the token, refuses a create that names it on a connection without the token, and a controller sends the id (in a create or a model-list request) only to a machine that lists the tool. Without `agents-v2`, the connector reports only the original three tool ids
and never sends the added capability fields. OS version is informational: Linux
reports its kernel release and macOS its product version; a failed local reading
leaves it absent.

Create accepts optional `base`, `effort` and `yolo`. An older peer receives none
of those fields and no new tool id: the controller answers 409
`launch_option_unsupported` with "Update reet on that machine to use that option."
A named base requires a worktree. A connector that negotiated `base-fresh-v1`
fetches that branch from a `github.com` origin and starts the worktree from
GitHub's commit, unless the repository's own branch has commits GitHub does not
have; a failed fetch starts from the last known commit, and with no `github.com`
origin it resolves a local branch first, then a remote-tracking branch, as it
always has ([Worktrees](terminal-worktrees.md#creating)). The fetch uses that
machine's own git credential helpers and its `gh` sign-in, and an ssh origin is
fetched over https with `gh`, or not fetched at all when the machine has no
`gh`. An older connector never fetches: it makes the worktree exactly as it
always did, and reports no base. A missing branch answers 422 `base_missing`,
naming the machine in the sentence. An empty base leaves the branch to the
machine: a `base-fresh-v1` connector starts from the repository's default branch
on GitHub, and an older one keeps the existing HEAD behaviour.

Effort accepts `low`, `medium` or `high`, and for Claude Code `xhigh` and `max` where `effort-levels-v1` was negotiated in both directions: the controller sends a level beyond `high` only to a machine that reports `effortLevels`, and the connector refuses one from a controller that did not advertise the token, because an older peer refuses the value as invalid. Cline 3.0.74 maps these to its
confirmed `--thinking` option, Claude Code 2.1.319 and Antigravity CLI 1.5.0 to `--effort` (and `xhigh` and `max`, which its own help lists, under `effort-levels-v1`), GitHub Copilot CLI 1.0.112 to `--reasoning-effort` (its help lists more levels and says the supported ones depend on the model), and Codex to a `-c model_reasoning_effort=<level>` override (its CLI does not check the value, so only these three are sent; `ultra` is not, because a model that lacks it falls back to `medium`); other presets have no effort mapping until their
exact CLI arguments have captured help evidence. An
unsupported mapping answers `launch_option_unsupported`; it never silently
ignores the choice. YOLO maps to a reviewed option only for Claude Code
(`--dangerously-skip-permissions`), Codex (`--ask-for-approval never --sandbox danger-full-access`), OpenCode (`--auto`), Cline
(`--yolo --tui`), Antigravity (`--dangerously-skip-permissions`) and GitHub Copilot (`--allow-all`); every other preset refuses it with
`launch_option_unsupported`. A machine switch (`reet terminal yolo off`) refuses
it with `yolo_refused`, and the account setting must allow it first. A project with `noYolo` refuses it with
`project_no_yolo`, or `project_no_yolo_unread` when that cannot be read. A Claude Code chat in Gaffer takes YOLO through
the same gates and the confirmation.

Terminal resume exists for OpenCode (`--continue`, and `--session <id>`), Claude Code (`--continue`, and
`--resume <id>`) and Codex (`resume --last`, and `resume <id>`, a subcommand rather than a flag). `--continue` and
`resume --last` continue the tool's most recent conversation in the launch folder. For Codex that is the latest session there that is not a `codex exec` one, and a Gaffer chat's session counts: if a chat in the folder is newer than the terminal session, Continue opens the chat's conversation. When the folder has no such session, Codex starts a new conversation without an error, so a Continue that shows an empty welcome screen was not a resume. Resume, a session id and effort need a `codex` of 0.156.1 or newer, the oldest version they were measured on: the connector reads `codex --version` before starting and refuses an older one with `launch_option_unsupported`, so the machine's CLI never answers with its own parse error. A version it cannot read is not refused. A launch with none of those options, such as a plain start, a model, a prompt or YOLO, never runs `--version`. Older CLIs were probed only far enough to set the floor: `codex resume` exists from 0.38.0 and not in 0.34.0, but through the stand-in provider the effort override reached no request on 0.38.0, 0.60.1 or 0.100.0, so the floor stays at the version that was measured working. The preset carries
`--resume <id>` for a Claude Code session id, but nothing in the browser starts it yet: the only path that sends a session
id is the switch from a running Gaffer chat to the agent's own terminal, which the web offers for OpenCode only. Whether a
Claude Code chat's id is one the CLI's `--resume` opens is not measured, because only the CLI's help was captured. Offering
that switch for Claude Code is a separate, later change. For Codex, a chat's id was measured to open under `codex resume <id>`, from the same
folder and from another, with the earlier turns reaching the provider; that was run against a stand-in provider on codex-cli 0.156.1 and
0.166.0, not with a signed-in account. codex-cli 0.166.0 also keeps a background app-server that can hold a session after its terminal closes,
and a `resume` with a changed configuration can then show "open in another app"; closing that session first avoids it.

Cline 3.0.74 is enabled after a pinned, help-only installation confirmed its
`--auto-approve false --tui` safety and interactive arguments, `--model` and
`--thinking` options. The display catalogue includes Pi and Cursor Agent with the
reason "reet doesn't start this agent yet." Pi 0.73.1 help was captured, but
its lack of a built-in approval policy and its prompt parser's file expansion
leave its safe launch boundary unresolved, so it remains disabled. Cursor Agent
remains disabled because the official download destination was denied by this
environment's network policy and no real help capture could be obtained. That is
a validation limitation, not a runtime refusal shown to users. The owner
authorised the pinned help-only installations; no agent task was run.
The web catalogue holds display names only and never supplies executable paths
or argument vectors. No additional agents were inferred from an unavailable
owner list.

Antigravity CLI 1.5.0 is enabled after capturing only version and help from its
official Linux archive in an isolated home and project. The checksum matches the
Homebrew `antigravity-cli` cask. The connector resolves only `agy`, reports the
`antigravity` tool id only after both `agents-v2` and `antigravity-cli-v1` are negotiated, and passes an opening prompt through
`--prompt-interactive` as one argument. No print, approval-bypass or mode flag is
sent for an ordinary launch. Its models are listed with `agy models`
(see [agent models](agent-models.md)); terminal resume remains unreviewed. The separate native Gaffer integration requires `antigravity-acp-v1`;
see [AGY in Gaffer](https://github.com/eyupio/reet.sh/blob/main/docs/structured-sessions.md#google-antigravity-agy-in-gaffer).

GitHub Copilot CLI 1.0.112 is enabled after capturing only version and help from the
npm package `@github/copilot` (bin `copilot`) in an empty home and project, signed
out. The connector resolves only `copilot`, reports the `copilot` tool id only after
both `agents-v2` and `copilot-cli-v1` are negotiated, and passes an opening prompt
through `--interactive` as one argument: the option its help describes as starting
interactive mode, where `--prompt` exits after one answer. No print, approval-bypass
or mode flag is sent for an ordinary launch; YOLO
adds `--allow-all` and nothing else. Terminal resume is left off on purpose: the
help says `--continue` resumes "the most recent session, preferring one from the
current branch, repository or directory", which may be a conversation from another
folder, and that "A resumed session keeps its conversation, model, agent mode and
allow-all state", which a machine with YOLO switched off must not be handed. A
session id is not mapped either: nothing in reet supplies one for Copilot. Its
`--acp` server and a Gaffer chat are not enabled (its models are listed: see
[agent models](agent-models.md)), and nothing was run signed in: how the interactive session behaves with these arguments is not
verified.

The session listing retains tool, model and effort; it never includes the opening
prompt. The launch audit records `effort`, `base` and `yolo`, without prompt text.
