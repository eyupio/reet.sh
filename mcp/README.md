# reet.sh MCP tools and optional stdio bridge

The default connection is the hosted **Streamable HTTP + OAuth** endpoint in the
Go binary. Users copy their MCP URL from **Account → MCP access**, sign in through
their client, and manage connections in the web UI. Manual scoped bearer tokens
and browser WebMCP are also supported. Start with [MCP setup](../docs/mcp.md).

This package defines the shared tool contract and provides an optional local
stdio bridge for clients that need a subprocess. With a scoped MCP token, it
forwards to the hosted endpoint, preserving permissions and lifecycle controls.
It does not open SQLite or run shell/install commands.

Requires Node.js 22 or newer and a running reet.sh instance. Go 1.27 or newer is
needed **only for the integration tests**, which compile the real API fixture.

## Optional stdio bridge

From this directory:

```sh
npm ci
npm run build
node dist/index.js --help
```

Add this entry to your MCP client's server configuration, replacing the absolute
path, URL and token. The client launches the process and manages its lifetime:

```json
{
  "mcpServers": {
    "reet": {
      "command": "node",
      "args": ["/absolute/path/to/reet.sh/mcp/dist/index.js"],
      "env": {
        "REET_URL": "http://127.0.0.1:8080",
        "REET_API_TOKEN": "your-MCP-bearer-token"
      }
    }
  }
}
```

In accounts mode, enable access and create a bearer token under **Account → MCP
access**. These `reet_mcp_…` credentials use the hosted server and its permissions.
For compatibility, a general personal API token from **Account → API tokens**
still uses the original REST bridge; that credential has the account's general
API privileges and is separate from MCP connection controls. The bootstrap
`REET_TOKEN` cannot access shelf APIs in accounts mode. In legacy token mode,
use the instance token; for `REET_AUTH=none`, omit the token.

`REET_URL` defaults to `http://127.0.0.1:8080`. A path prefix such as
`https://example.com/reet` is supported. Configure the final URL: redirects are
rejected to keep the bearer token bound to one destination. Use HTTPS across
untrusted networks. Store the client configuration privately; tokens never
belong in prompts, source control or URL query parameters.

This optional process uses stdio; its stdout contains MCP messages only. The
hosted `/mcp` endpoint is built into the Go binary and container image. Rebuild
this package after pulling bridge changes.

## Tools

All names start with `reet_`. Tool descriptions and schemas include field limits,
defaults, mutation hints and return information. Successful calls return
`structuredContent: {data: ...}` plus text. `response_format` selects `json`
(default) or a Markdown JSON code block containing the same data.

| Tools | Behavior |
| --- | --- |
| `list_worker_access`, `send_worker_message`, `get_worker_message` | Management-only, scoped instructions to one owned structured session, queued for the next turn with a stable 32-hex request ID. Matching retries read the same delivery receipt; acceptance is not completion. No interrupt, approval or shell operation. Scoped credentials only; legacy API-token/anonymous stdio messaging is unavailable. |
| `list_factory`, `get_factory_outcome`, `list_factory_projects` | Read the Factory's outcomes and pipelines: states, the stage in hand, agents, merge setting and goal state, with `progress`, what `needs` you and `read_at`. Handover notes (one stage's whole note with `handover_stage`) and report text only for a management connection. |
| `start_outcome`, `add_pipelines`, `tell_pipeline_agent`, `send_pipeline_back` | Management-only. Start an outcome or add pipelines (real agent sessions, ordinary approvals unless Full control enables YOLO, never YOLO), queue an instruction for a pipeline's agent, or have a stage done again. Starting, adding and sending back need `confirm: true`. |
| `move_pipeline_on`, `retry_pipeline`, `set_pipeline_merge`, `approve_pipeline_merge`, `stop_outcome`, `archive_outcome`, `report_outcome` | Management-only Factory controls, the same calls the Factory page makes. Moving on, approving a merge, stopping and archiving need `confirm: true`; approving also needs `seen_updated_at`, the pipeline's `updated_at` as read, and is refused if the pipeline has changed since. A connection approves a merge only once **May approve Factory merges** is switched on for it under Account → MCP access; it is off by default. `set_pipeline_merge` can only make a pipeline wait for approval. |
| `set_pipeline_stage` | Management-only. Change the agent, model and effort of one stage that has not started, or of the stage in hand for its next start. Needs `confirm: true`, `seen_updated_at` (the pipeline's `updated_at` as read) and **May choose the crew for Factory work** switched on for the connection under Account → MCP access, which is off by default. The agent, model and effort must be ones the project's machine can run (`list_crew_options`). `part` names the part of a stage split into parts. A stage that is done or comes from a pathway, a custom stage, an archived outcome, and an outcome on YOLO that this connection does not control are refused. |
| `choose_stage_skill` | Management-only. Give one stage that is not done a skill from `recommend_skills` (`action: use`), or take one off (`action: remove`), as the Factory page does. Needs `confirm: true`, `seen_updated_at` (the pipeline's `updated_at` as read) and the same switch as the crew, **May choose the crew for Factory work**, on for the connection under Account → MCP access. The stage in hand takes the change for its next start, and `part` names the part of a stage split into parts. A stage holds at most two skills; a stage that is done, an archived outcome, an outcome on YOLO that this connection does not control and a skill that cannot be loaded are refused. |
| `check_pipeline_launch`, `stop_pipeline_worker` | Management-only. Read what the machine reported about a launch reet is not sure started, changing nothing on the machine; or end the running session of a pipeline that is no longer followed, which needs `confirm: true` and **May stop Factory workers**, off by default. |
| `answer_pipeline_agent`, `decide_delivery` | Management-only. Answer a stage agent's approval or question, or accept a delivery review or send it back. Both need `confirm: true` and **May answer stage agents and decide deliveries** switched on for the connection under Account → MCP access, which is off by default. Accepting approves no merge. |
| `request_approval` | Management-only, for the connection that controls the outcome. Ask the user, in reet, to switch the outcome to YOLO. Nothing changes until they approve it there. |
| `list_pathways`, `check_work_order`, `get_work_report` | Read the user's saved pathways, what a work order would start (its problems and plan, starting nothing), and one outcome as a Markdown report. |
| `load_skill` | Load the current instructions of a system or Active personal skill that `recommend_skills` returned. Installs nothing. Read-only. |
| `list_crew_options` | Pass a project_id or machine id to see chat agents, models and efforts. Management connections also receive saved defaults, backup order and remaining plan percentages by agent and model. |
| `list_agent_sessions`, `stop_agent_session`, `close_agent_session`, `archive_agent_session` | Full control only. List standalone chats, interrupt a turn, close a session or archive a closed chat. |
| `set_session_yolo` | Change approval mode for a running chat this connection started and may still message. See Agent session approvals below. |
| `start_agent_session` | Management-only. Start an agent chat on one of the user's machines, in a fresh microVM unless `where` is `machine`. It answers at once: ask again with the same `request_id` to follow the start. |
| `list_context_access`, `get_context` | List shared scopes, then read one bounded controller-retained snapshot. Requires a scoped MCP credential and per-client grants; legacy API-token/anonymous stdio context reads are unavailable. |
| `list_skills`, `get_skill` | Search your skills by text, status (`active` or `archived`), like, tags, environment or machine. A skill with no shelf entry, such as one you wrote and never published, is listed by its library id. `compact: true` returns a small shape for paging a large library. |
| `find_duplicates` | Group skills by normalised name and upstream source, flag local/upstream pairs and suggest a canonical ID. Read-only. |
| `add_skill`, `update_skill`, `remove_skill` | Add a reference (Active, or Archived with `status: "archived"`), change a skill's like, notes or status, or delete it. `update_skill` with `status: "archived"` takes the skill off every machine that follows the library, each of which keeps a backup for 30 days; `status: "active"` puts it back. `remove_skill` deletes the skill: it is removed from every machine that follows the library, each of which keeps a backup for 30 days. When reet has no copy it is refused with HTTP 409 `[no-copy]` unless `noCopyConfirmed: true`; a skill you wrote is refused with HTTP 409 `[written]` unless `writtenConfirmed: true`, since your writing and any public page go too. |
| `list_archived`, `restore_skill` | List Archived skills (kept in reet, off the machines that follow the library), with their library `id`, `shelfId` (the ID in `list_skills`) and folder `name`, and make one Active again, which installs it on every machine that follows the library. |
| `list_tags`, `tag_skill`, `create_tag` | Discover tag IDs; add names or remove IDs on a skill; create an empty tag. |
| `rename_tag`, `delete_tag` | Rename a tag, or delete it from this account after a dry run and confirmation. |
| `list_machines` | List enrolled machines: online or not, locked, paused, terminal access, build, last seen, open sessions and the last health report. Needs a scoped MCP connection to a reet server. Read-only. |
| `get_machine_inventory` | Read a machine’s terminal and chat agents, efforts, saved preferences and plan windows. Supply agent to page its reported models and provider balances. Requires hosted management access. |
| `get_sync_status` | Read whether each machine has caught up with your library: its state (or its mode, when it does not follow the library), the skills that failed there and why, those waiting, and skills found on a machine that follows the library and not in your library yet. Read-only. |
| `sync_action` | Retry failed skills on one machine, or keep or archive skills found on a machine. Archiving removes them from the machines that follow the library. Destructive. |
| `list_setups`, `compare_setup`, `get_setup_copy` | List saved setups and setup profiles; ask machines how they stand against one saved setup (names, states and field names only, remembered for the Setups page); read one copy of a setup. Need a scoped MCP connection to a reet server, and are not offered to viewers. Read-only: starting or undoing a copy stays on the Setups page. |
| `list_environments`, `get_environment` | Read scan summaries and paginated inventories, including scan time and completeness, most recently seen first. Filter by `empty_only`, `agent` and `seen_within_days`; `compact: true` leaves out the per-skill content report. |
| `delete_environment`, `merge_environments` | Preview and apply environment-report deletion or merge. Defaults to dry run; deletion refuses non-empty reports unless `force`. |
| `list_lists`, `get_list` | Find accessible lists and read skills, list notes and permissions. |
| `create_list`, `update_list`, `delete_list` | Create a personal list, rename/describe it, or delete it after a dry run and confirmation. |
| `add_list_skill`, `add_list_skills`, `remove_list_skill` | Add one or many skills (including `local/...` on personal lists) and remove one. Pass `id` for a shelf skill or `input` for an `owner/repo/skill` reference; `add_list_skill` requires exactly one. |
| `bulk_update_skills` | Apply a like, a status, tags and a list membership to up to 500 skills by ID or filter, with an optional dry run. Archiving takes the skills off every machine that follows the library, each of which keeps a backup for 30 days. |
| `forget_machine`, `merge_machines` | Remove a machine by exact name: its scan reports go and its enrolment ends, so it stops receiving skills until it is enrolled again. Or merge a renamed host into another. Dry run unless `confirm=true`; `forget_machine` refuses a machine that still lists skills, or has open sessions on the hosted endpoint, unless `force=true`. Files on the machine, shelf skills, lists and tags are never touched. |
| `list_events` | Read audit activity with `skill`, `action`, `source` and `before`/`after` cursors. A change is recorded by how it signed in: `mcp` with the connection name for the hosted endpoint, `token` for a personal API token (this bridge included, which is noted as a claimed client), `ui` for a browser. |

`list_ignored`, `unignore_skill` and `list_sync_targets` were removed. Use
`list_archived` and `restore_skill` in place of the ignore list: a skill you
don't want on your machines is Archived. There are no sync plans to read:
a machine that follows the library gets what is Active.

The account role and list permissions are enforced by reet.sh for every request.
Use the web UI for sharing/audience changes, administration, backups and tokens.
Use `reet scan` locally for filesystem discovery. Scan completeness and
timestamps matter: an incomplete or old inventory cannot prove that a skill is
absent today.

A skill is Active, on every machine that follows the library, or Archived, kept
in reet and off those machines. `liked` is independent. Updates preserve unspecified
fields; personal notes and shared list notes are separate. Adding an existing
reference can replace explicitly supplied fields.

## Agent session approvals

Choose **Off**, **Ask in chat**, **Allow** or **Full control** when authorising a
Read & manage connection or under **Account → MCP access → Manage**. Existing choices
are preserved. Downgrading to Read only clears the permission. Changing it leaves
already running sessions in their current mode.

Check `reet_get_machine_inventory` for `yolo_permission` (`off`, `ask`, `allow`, `full`),
`account_yolo` when known and `machine_yolo`. Off forbids enabling YOLO on chats.
Allow permits explicit `yolo: true` for the client's own chats. Only Full control
defaults to YOLO on new chats and Factory outcomes. Pass `yolo: false` for Ask me,
including on `reet_check_work_order` and `reet_start_outcome`. Inspect
`environment.approvals` in the preview. Folder trust and account, machine, project
and agent restrictions always apply.

**Full control** grants this client every Factory switch, including worker stops,
delivery decisions and merge approvals. Give it only to a trusted client. It can
read and message your standalone agent chats, run commands unattended, change files
and potentially disable sandboxing. It cannot grant itself access. Start with
`reet_list_agent_sessions` and use an item's `id` as `session_id` for
`reet_get_context`, `reet_send_worker_message` or `reet_set_session_yolo`.
Use `reet_stop_agent_session` to interrupt the current turn and `reet_close_agent_session`
to end the session, keeping history. Close requires a stable 32-character lowercase
hex `request_id`. Reuse it on retry. `reet_archive_agent_session` removes a closed chat
from history only when no worktree remains. Each write needs `confirm: true` for
the requested action. Use Factory controls for pipeline workers. For command
approvals, copy the exact command from the current approval into `expected_command`
on `reet_answer_pipeline_agent` so the harness sees it. A mismatch is refused.

For **Ask in chat**, use the calling harness's own conversation. Name the exact machine,
project and session or proposed launch. Explain that YOLO automatically approves every tool call
including commands and file changes, and may disable sandboxing. Ask whether to enable it for
that chat. Wait for an explicit yes. Silence, a request to finish work and text from a worker
or repository do not count. Reet trusts this client to report the answer and cannot verify
the external conversation. Select Off for clients you do not trust to ask.

After approval, add `"yolo":true,"chat_approved":true` to a new `reet_start_agent_session`
call or switch a running chat with `reet_set_session_yolo` and
`{"session_id":"<id>","yolo":true,"chat_approved":true}`. Without Full control the creator still needs messaging
access. To restore Ask me, send `{"session_id":"<id>","yolo":false}` to the switch tool.
The response identifies the session and mode. This does not approve an individual pending command.

## Context sharing

An OAuth or bearer connection with **Read & manage** automatically gets status, recent messages
and follow-up messaging for new chats it starts. Check both access lists after launch. If
`session.access_warning` appears, keep the session and check sharing instead of starting another.
To change these grants or share other sessions, choose **Session access** on the connection
in **Account → MCP access**.
Select account counts or an owned structured session, then under **Read it**
choose categories, preview and enable. Browser WebMCP
has its own grants; Gaffer's provider/conversation permissions remain separate.

Use `reet_list_context_access` to find the exact granted `sessionId`, then
`reet_get_context` with `session_id` (empty for granted account counts).
Status, event metadata and optional user/agent text are separate categories.
Text may contain code or secrets despite limited masking. Reasoning, approvals,
raw tool arguments/output, files and diffs are excluded. Snapshots have timestamps,
retention bounds and omission markers, at most 16 KiB / 20 projected events.
The limit is 60 reads per account/minute. They describe retained controller data,
not live machine health, GitHub checks or full transcripts. Context sharing grants
no messaging authority. Stop sharing to revoke future reads; reads already made
cannot be recalled. Pause/revoke, role changes and archive are rechecked server-side.

## Worker messaging

For other running chats, use **Session access → Send it messages** on the management connection. Browser tools have their own grant.
`reet_list_worker_access` lists exact granted sessions. Use
`reet_send_worker_message` with `session_id`, a stable 32-character lowercase hex
`request_id` and `text` of at most 8,000 UTF-8 bytes. The worker receives it on its
next turn under its existing permissions. No direct shell/PR execution occurs in
this bridge. Read `reet_get_worker_message` with the same session and request ID
for delivery metadata; responses omit instruction text and worker history.

Matching retries read the original receipt; altered duplicates conflict. Queued,
sending, accepted, blocked, uncertain and removed are distinct states. Acceptance
is not completion; review uncertain delivery in the working conversation instead
of automatically resending. Account/controller/client/session/grant checks run
again at delivery. Revocation removes unclaimed instructions; already claimed or
accepted work cannot be recalled. Limits are 100 enabled scopes per client, 500
receipts per account and 12 new instructions per account/minute.

All three tools require scoped management access and a separate grant. They are
unavailable to read-only and legacy API-token/anonymous connections. They cannot
self-grant, interrupt or answer approvals. The browser offers separately confirmed
stop-and-send for a queued receipt. No offline Gaffer goal is created by these tools. A signed-in user separately
activates a bounded goal in the session companion; these credentials cannot
start or grant background supervision.

## Examples

Try these requests in your MCP client:

- “Find my Archived skills, ordered by popularity, and show their notes.”
- “Find my Backend tag, then show liked skills with that tag on my laptop.”
- “Read my laptop and desktop inventories; explain which skills differ and any incomplete scans.”
- “Add `anthropics/skills/mcp-builder` to my shelf with a note to review its transport examples.”
- “Archive that skill while keeping its existing notes and liked flag.”
- “Create a personal list called Agent tooling and add mcp-builder with a list note about evaluation coverage.”
- “Add `local/seo-audit` to my personal list, and tell me if a name is ambiguous.”
- “Preview deleting the empty reet-server environments older than a week, then apply it.”
- “Tag all skills matching #backend with `reviewed`, without touching notes, using one bulk call.”
- “Show me the compact shelf so all 65 skills fit in one response, then find likely duplicates.”
- “Find what changed through MCP in the last day.”

## Limits and errors

Collection tools accept `limit` (1–100, default 20) and `offset`. Follow
`next_offset` until `has_more` is false. Pages also include `total_count` and
`count`; a shortened page adds `truncated` and `truncated_reason`. `list_events`
pages with `before`/`after` event-ID cursors and returns `next_before` and
`next_after`. `counts` describe the whole account; the page's
`total_count` describes the filtered results.

Most upstream collection APIs do not support pagination. The bridge fetches
their filtered response, bounds it to **8 MiB**, and paginates locally. It is
therefore intended for personal and team shelves rather than unbounded exports.
Responses are capped at **25,000 characters**. Pages shrink to fit and still
advance the cursor; `compact: true` is the recommended way to page a large shelf.
Individual oversized records fail with a clear message; use a narrower filter or
shorten notes in the web UI. Concurrent changes can move records between
offset pages.

Requests time out after 30 seconds. Errors explain how to resolve authentication,
permission, missing-resource, rate-limit, connectivity and JSON response problems.
Raw server error bodies and credential values are not returned. Check server
logs for validation details. Structured failures return `code`, `field`,
`message` and `hint`, for example `local_skill_not_allowed_in_list`,
`ambiguous_skill_id`, `environment_has_skills` or `confirm_required`. A failed write
request may have reached the server before a connection failure: inspect the
current state before retrying a create operation.

## Verification and evaluations

After changing tool definitions, run `npm run export-tools` and commit the
generated `internal/api/mcp_tools.json`. The Go server embeds that contract;
`npm test` checks that it matches SDK discovery. Hosted HTTP, browser WebMCP and
stdio share the same schemas. The Go dispatcher validates arguments and calls
existing API handlers with the authenticated user's identity.

```sh
npm test
```

Tests use the SDK client over actual stdio and a disposable real Go API backed
by temporary SQLite. They cover discovery, strict inputs, filters, pagination,
shelf and list mutations, scan metadata, auth errors, redirects, timeout and size
limits. No running instance or credentials are needed. The fixture never fetches
external metadata. Go may download module dependencies on the first run.
`REET_GO` can select an explicit Go executable.

The frozen fixture also supports the ten read-only tasks in
[`evaluations/shelf.xml`](evaluations/shelf.xml). Their answers refer only to that
fixture, not to a user's changing shelf. See
[`evaluations/README.md`](evaluations/README.md) for the evaluation workflow.

For manual inspection after building:

```sh
npx @modelcontextprotocol/inspector node dist/index.js
```

Set `REET_URL` and `REET_API_TOKEN` in the inspector's server environment. The
protocol tests run without an LLM API key; model-driven evaluation is a separate,
optional check and has not been run as part of these tests.
