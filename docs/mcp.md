# Connect your shelf to an AI client

reet.sh includes a hosted MCP server in its Go binary. In accounts mode, open
**Account → MCP access**, copy the MCP URL, and add it as a remote connector in
Claude or another MCP client. Choose **OAuth** when the client asks how to sign
in, or leave its authentication choice on automatic. If it asks for a transport,
choose **Streamable HTTP**.

Your client opens reet.sh in a browser. Sign in, check the client name and callback
host, choose read or management permissions, and approve. You return to the client
without copying a secret. The connection appears in Account → MCP access.
OAuth approval enables MCP for your account. You can instead cancel without
granting access. Broader permissions require a new approval in your client.

## Ready-to-paste config

The connect card in **Account → MCP access** shows the MCP URL with a copy
button, a **Test connection** button, and a config for each common client.
Choose the client and copy the block. The card says where that config goes.

| Client | Where the config goes |
| --- | --- |
| Claude Code | Run `claude mcp add --transport http reet <MCP URL>` in a terminal. Add `--scope user` to make it available in every project. |
| Claude Desktop | Settings, Developer, Edit Config; add the `mcpServers` entry to `claude_desktop_config.json` and restart Claude. |
| Cursor | `~/.cursor/mcp.json` for every project, or `.cursor/mcp.json` in one project. |
| VS Code | `.vscode/mcp.json` in the project, then start the server from the MCP panel. |
| Generic JSON | Any client that reads an `mcpServers` object. |

The configs use the same URL and the client's OAuth sign-in unless the client
asks for a header. **Test connection** checks this server for your signed-in
account, not a secret stored by a client. It creates no connection and no token.
A pass says the service is on and answering for your account. It runs inside the
server, so it cannot tell whether your client can reach the URL; a failure says
why and offers **Retry**. A paused account is told to turn MCP access back on.

Remote services need to reach the URL: use a public or otherwise reachable HTTPS
origin for hosted clients. A local desktop client can use a localhost instance.
For a reverse proxy, forward `/mcp`, `/oauth/`, `/.well-known/`, `/api/` and the
web UI to the same instance. Set `REET_PUBLIC_URL=https://reet.example.com` to
pin the canonical origin; it has no path component. When empty, reet.sh follows
the request host and HTTPS proxy header. Configure the proxy to preserve the
public host and replace forwarded headers. Do not strip bearer authorization.

Set `REET_TRUSTED_PROXIES` to the proxy's address (IP addresses and CIDR ranges,
comma-separated) so sign-in limits count each visitor rather than the proxy, and
have the proxy set `X-Forwarded-For`: in Caddy's `reverse_proxy` block,
`header_up X-Forwarded-For {remote_host}`, or in nginx `proxy_set_header X-Forwarded-For $remote_addr;`. List only a proxy that
overwrites or appends that header: a listed proxy that passes it through lets
visitors choose their own address. Empty, the header is ignored.

List only the proxy's own address, not a whole private range. With Docker's
default port publishing, direct connections arrive from the bridge gateway (for
example `172.17.0.1`), so listing `172.16.0.0/12` while the controller's port is
published lets anyone who connects directly choose their own address: bind the
controller to loopback or do not publish its port. A visitor whose own address
is inside a listed range can also choose their address.

No Node process or separate MCP service is needed for the hosted connection.
The optional [stdio bridge](https://github.com/eyupio/reet.sh/blob/main/mcp/README.md) is available for subprocess-only
clients. OAuth and managed MCP credentials require `REET_AUTH=accounts`.

## Your access controls

Every account, including viewers, has its own **MCP access** section:

| Control | Effect |
| --- | --- |
| Enable / pause all access | Enables or blocks OAuth, bearer credentials and browser tools for your account. |
| Read only | Search your skills, Archived ones included, with personal notes, tags, inventories, accessible lists and recent activity. |
| Read & manage | Start agent sessions, read their messages and send follow-ups. Also add skills, archive, restore or delete them, edit notes and tags, create personal lists and add list skills. Archiving or deleting a skill takes it off every machine that follows your library. |
| Pause / resume a client | Blocks or restores that connection without changing its credential. |
| Manage | Rename a connection, reduce its permissions, or change a manual token's expiry. Manual bearer permissions can also be increased within the account's role; reconnect OAuth clients to renew authorization. |
| Replace token | Invalidates a manual bearer's old secret immediately and shows one replacement. OAuth clients reconnect through their own sign-in flow. |
| Session access | Manage automatic access or choose another session and grant this connection a read of its retained context (**Read it**) and permission to queue instructions for it (**Send it messages**, management connections only). With no session chosen it grants account activity counts. Running sessions are listed first; an ended session cannot take a message. Requires an account with write access. |
| Factory access | These five switches are under **Factory access** and belong to your account, not to a connection. Every Read & manage connection, new ones and OAuth clients included, gets what you allow there, and a read only connection never does. Each is off until you turn it on. Details below. |
| May approve Factory merges | **Factory access.** Lets every management connection approve a Factory pipeline's merge. Off until you turn it on. An agent using the connection could then approve its own work, so turn it on only for a client you trust. |
| May choose the crew for Factory work | **Factory access.** Lets every management connection's work order choose the crew when it starts Factory work, and lets it change the agent, model and effort of a stage that has not started (`reet_set_pipeline_stage`), only with agents, models and efforts the project's machine can run, for that outcome only. It also lets it choose or remove a skill on a stage that is not done (`reet_choose_stage_skill`). Off until you turn it on. Your saved crew is never changed. Gaffer has no such switch and is not offered either tool. |
| May stop Factory workers | **Factory access.** Lets every management connection end the running session of a pipeline nothing follows (`reet_stop_pipeline_worker`), as **Stop the worker** does on the Factory page. Off until you turn it on. Its history is kept and nothing is merged or closed. Gaffer is not offered the tool. |
| May control Factory outcomes | **Factory access.** Lets every management connection start Factory outcomes it then runs in Gaffer's place (`reet_start_outcome` with `control: true`): it decides when each stage is done, sends work back and tells the working agent. Work still runs on your machines with your crew. Off until you turn it on, and turned off when the connection is made read-only. Give the agent a connection of its own: an agent on your machines that shares this connection could steer its own stage. Merges, YOLO and folder trust stay yours, and answering stage agents and deciding deliveries keep their own switch. See [Let your own agent run it](factory.md#let-your-own-agent-run-it). |
| Revoke | Permanently blocks that connection and its OAuth refresh family. |
| Revoke all connections | Blocks all OAuth and bearer connections; browser access has its own switch. |

When a Factory tool is refused because a switch is off, the refusal names the
switch (for example **May choose the crew for Factory work**) and says it is
under **Account → MCP access, Factory access**. A client can then explain the
refusal in plain words and ask you to turn that switch on, rather than retrying.

**Project variables.** An agent that a Read & manage connection starts gets its [project's
variables](projects.md#a-projects-variables), and so does one that Factory or Gaffer starts. There is no switch for it. The
agent can use what they open, and can repeat a value it holds. No connection can add, replace or remove a variable, or ask
reet for its value. Any connection, a read only one included, can read a variable's name and sites with
`reet_list_events`, as each change is recorded in Activity.

A session reet starts for a Factory stage has exactly two reet tools, both read-only: `reet_recommend_skills` and
`reet_load_skill`, and nothing else. reet passes them only when the stage's machine runs a reet that takes them, the
stage's agent says it can use an HTTP MCP server, and MCP access is on for your account; otherwise the worker has no
reet tools. They act as your account, reach only your own skills and the built-in ones, and load a skill by the same
rules as any connection. A chat you start yourself is given no reet tools. Either way the worker gets the skills its
stage holds, in its opening prompt, and the skills installed on its machine for its agent. An agent you connect
yourself under Account → MCP access is separate and has the tools that connection allows.

### A Factory stage's own connection

For each Factory stage it starts, reet makes a connection of its own, of kind `session`, and passes it to the stage's
agent at the start of its chat as an MCP server named `reet` (Streamable HTTP, this instance's `/mcp` URL, a bearer
token in the `Authorization` header). It is made only when the stage's machine runs a reet that takes it (it negotiated
`session-mcp`; an older machine is never sent it), MCP access is on for your account, this instance's public address is
HTTPS, and the agent's own answer says it can use an HTTP MCP server; otherwise the stage starts as before, with no reet
tools. A plain HTTP address, even a loopback one such as `http://localhost:8080`, gets none: a machine that reaches the
controller another way would be told to send the token to its own `localhost`, where another program may be listening.

- It is read only and lists exactly `reet_recommend_skills` and `reet_load_skill`; any other tool is refused.
- It acts as your account, so it reaches only your own skills and the built-in ones, and it loads a skill by the same
  rules as any connection: a SKILL.md over 12,000 bytes is refused, and a stage that holds such a skill names its
  installed copy in its opening prompt instead.
- It works while its session is starting or running, is refused while the session is lost, and ends when the session
  ends or after 24 hours, whichever comes first. Pausing all MCP access for your account pauses it too.
- It is not listed under Account → MCP access and cannot be changed there; **Revoke all connections** revokes it.
- Its token is sent to the machine once, held there only in memory for that start, and passed to the agent; reet keeps
  only its hash. It is never stored with the session's launch or written to the activity log. A chat reconnected in
  place, or a stage started again, gets a new connection or none.
- reet keeps the token in memory on the machine and sends it only over the agent's own channel. An agent's adapter may
  still hand its MCP settings to the agent's command-line program as an argument, where another local user of that
  machine could read it while the stage runs. Such a token would let them do what the connection does: for at most 24
  hours, read only, and only your account's skills. It stops working when the session ends.

The page shows connection type, state, permission, expiry, last use and the
client that last connected (the name and version the client gave, or "not seen
yet" until its first request). Secrets are shown once and stored only as hashes. Expired or revoked credentials cannot
access the server. Account disabling, viewer role changes and administrative
token revocation also apply immediately on subsequent requests. An in-flight
operation may already have completed; check the shelf before retrying a write.

Account and list permissions apply to every operation. A connection cannot read
another person's private shelf. It cannot manage credentials, passwords,
administration, backups or list sharing, and it cannot execute or install skills.
Browser sessions alone cannot authenticate the hosted MCP endpoint. MCP bearer
credentials cannot be used as general REST API tokens or to create new credentials.
Use a signed-in browser to maintain access.

## Manual bearer tokens

For a client that supports bearer headers instead of OAuth, enable access and
expand **Manual connection with a bearer token**. Give the client a recognizable
name, choose permissions and expiry, and create the token. Copy the one-time
secret into the client's bearer-token field, using the same MCP URL:

```http
Authorization: Bearer reet_mcp_…
```

Do not put credentials in a URL or use an ordinary API token at `/mcp`. Manual
credentials expire after the selected 7, 30, 90 or 365 days. Replace and revoke
them independently so losing one client does not disrupt the others.

## Browser WebMCP

Enable **Browser WebMCP** to expose the same tools through
`navigator.modelContext` while a reet.sh page is open and signed in. It is off by
default and uses read-only permissions until you choose **Read & manage, with
confirmation**. Every browser tool that changes data opens an on-page review
dialog; cancelling makes no change. Signing out unregisters the tools. Changing
access settings refreshes the registry; the server rechecks permissions on every
call, including after changes made in another tab.

WebMCP browser support is still evolving. The page detects availability and
explains when the current browser does not expose the API. No polyfill is used,
and OAuth and bearer connections continue to work independently. Browser WebMCP
does not start a remote server or require a bearer token.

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

## Share retained reet context

Signed-in accounts with write access can choose **Session access** beside a
connection, or **Browser session access** for WebMCP. Choose account activity
counts or one owned structured session, then under **Read it** select categories,
preview and enable sharing. Read & manage automatically shares status, recent events, message text and follow-up
messaging for new chats started by that OAuth or bearer connection. Other sessions, browser tools
and account counts still require explicit sharing. Downgrading removes automatic grants. Editing
or revoking sharing for one chat takes precedence, and polling a start never restores access.
If either grant cannot be saved (including the 100-scope limit), the started session carries
`session.access_warning`. Check both access lists and keep the same session. Viewers cannot grant or read this data.

`reet_list_context_access` returns only scopes granted to that client. An empty list carries a `note` saying
where a person grants one.
`reet_get_context` reads one exact `session_id`; an empty ID selects granted account
counts. Each client and browser tools have independent grants. Pausing/revoking a
client, pausing account access, disabling browser tools, changing the account role
or archiving the session prevents subsequent reads. The tools cannot grant access,
send instructions, answer approvals or run commands.

Status contains counts or canonical selected-session state, worker type and update
time. Event summaries contain roles/times and tool kinds/states without prose.
Optional message text includes bounded user/agent text, title and goal excerpt;
it can contain code or secrets despite best-effort credential masking. Reasoning,
approval prompts, raw tool arguments/output, files and diffs are always omitted.
At most 16 KiB / 20 projected events are returned, with source timestamps,
retention bounds and truncation/unavailable markers. Reads are limited to 60 per
account per minute. This retained snapshot is not live machine health, current
GitHub checks or the full transcript.

**Stop sharing** revokes one scope. Previously read data cannot be recalled.
Sharing persists until stopped; token replacement retains the same client's grants.
Provider permissions apply to Gaffer conversations separately; an external MCP
client controls its own provider and receives exactly the categories granted here.

The stdio bridge forwards these tools only with a scoped `reet_mcp_` credential.
Legacy general API-token and anonymous stdio clients keep their shelf behaviour
and cannot read context; connect through scoped MCP access instead.

## Send a worker instruction

Choose **Session access** beside a management connection, or **Browser session
access** for WebMCP. Select an owned running structured session, then under **Send it
messages** enable its permission and save. Each client and browser tools have separate grants. Only a management connection starting its own chat receives messaging automatically. You can enable at most 100
session scopes per client.

`reet_list_worker_access` lists that client's granted sessions, with a `note` saying where to grant one when there are none.
`reet_send_worker_message` takes an exact `session_id`, a stable 32-character
lowercase hexadecimal `request_id` and `text` of up to 8,000 UTF-8 bytes. It queues
for the next worker turn through the existing channel. The working model performs
the work under its existing permissions. `reet_get_worker_message` reads the same
request's delivery receipt. Responses contain delivery metadata, not instruction
text or a worker transcript. Matching retries read the original receipt; changing
the text for that ID is rejected. There is no automatic resubmission.

Queued, sending, accepted, blocked, uncertain and removed are distinct outcomes.
Accepted means channel acceptance, not task completion. An uncertain outcome needs
review in the working conversation. A waiting human approval, an ended session or
an unavailable channel blocks admission, and the receipt's note says which. Account, controller, client, session and grant checks
run again at delivery. Revoking permission removes unclaimed instructions; work
already claimed or accepted cannot be recalled. Receipts are bounded to 500 per
account; archive finished sessions or remove old Gaffer conversations for cleanup.

These three tools require management access and a signed-in account with write
access. They cannot grant themselves permission, interrupt a worker, answer an
approval or change its settings. The browser offers a separately confirmed
**Stop worker and send** action for a queued receipt. Browser WebMCP also uses its
existing write confirmation. Legacy API-token/anonymous stdio cannot send worker
messages; use a scoped MCP connection. No offline Gaffer follow goal is created by these tools. Goals are activated
separately in the signed-in session companion; client credentials cannot start
background supervision or grant themselves that authority.

## Read and steer the Factory

Seven tools read the Factory for any connection on a writer account. Two are described here. The other five, `reet_list_factory_projects`,
`reet_list_pathways`, `reet_check_work_order`, `reet_get_work_report` and `reet_list_crew_options`, are described below the controls:

- `reet_list_factory` lists the outcomes, newest first, as short rows: `id`,
  `state`, `objective` (clipped to 200 characters), `project` and, for each
  pipeline, its `key`, `title`, `state`, `updated_at` and `stage_in_hand`
  (with `part_in_hand` at one part of a split stage). It
  is paged with `limit` and `offset`; follow `next_offset` until `has_more` is
  false. Archived outcomes are left out unless `include_archived` is true, and
  then carry `archived_at`. `outcome_id` lists one outcome's row, and `state`
  only the outcomes in that state or with a pipeline in it (`ready_to_merge`
  or `delivery_review`, say). Each page also carries `controller` and `machines`,
  the builds of the controller and of each machine.
  A pipeline that waits for you has `needs`, a few words saying why: `merge approval`, `delivery review` (not while
  Gaffer still waits for GitHub's checks to decide it),
  `its merge has waited over an hour: …` with what it waits for on GitHub (it still merges by itself if that ends),
  `its agent waits for an approval or an answer`, `goal needs you: …` with the goal's note,
  `a decision Gaffer left to you`, `not sure it started: …` for a launch to check with `reet_check_pipeline_launch`,
  `Blocked: …` for one whose `after` pipeline stopped short, which only you start without it or stop, or
  `failed: …` with the pipeline's note, for one whose stage, the first or a later one, could not start and is yours to try
  again or leave, unless it has been archived. Its outcome then has `needs_you: true`. A stage whose session has ended is not
  named in `needs`: knowing that takes a read of each session.
  `progress` says where the outcome stands, from its pipelines: `waiting_for_you` when any pipeline has `needs`
  (a failed one included, even while others run), else `working`, `finished` (every pipeline done) or `stopped`
  (nothing is running and what did not finish was stopped, or failed and was archived). `state` is the controller's own
  record: `settled` means it has no more sessions to start, while pipelines may still be running, so it does not
  mean finished.
  `read_at` is the controller's clock at the read, in epoch milliseconds like every other time, so a client can
  tell how old `updated_at` is. Every Factory read carries it.
  To watch for changes, do not read the list or an outcome over and over: call
  `reet_list_events` with `source=gaffer` and the `after` cursor, and read an
  outcome again only when an event names it. No event marks a merge that has waited an hour: if one was approved and
  nothing has come for it since, read its outcome once after about an hour.
- `reet_get_factory_outcome` reads one outcome in full: each pipeline's state,
  the stage in hand, every stage's state and agent, how its merge is decided,
  and the state of the goal Gaffer follows it with.
  A stage's `skills` are the personal skills its agent was given, each with `id`, `name` and `revision`: the
  skills of its pathway, else those chosen from your pins, favourites (a favourite with no match tags counts for any
  work) and matching tags, at most two. They are named and
  never quoted. The same list is in each stage of `reet_check_work_order`'s plan when it is given an agent, so a
  harness can assert on skills before it starts anything.
  A stage that was split appears once for each part, with the part's name in
  `part`; the entries share a `kind` and run in order.
  A stage's `tier` (`light`, `standard` or `heavy`) is how demanding it was
  judged to be, which chose its agent from the account's saved crew.
  A stage with a second choice has `backup_agent`. One that started on it,
  because its first choice's plan was running low, has `balanced` (why) and
  `first_choice_agent` and `first_choice_model`; `agent` and `model` are then
  the backup's, which is what ran.
  Each stage's `agent`, `model` and `effort` are what was chosen; once its
  session has been asked, `choice` says whether they were applied (`applied`,
  `mismatch` or `unchecked`), with `applied_model`, `applied_effort` and, for
  a difference, `choice_note`.
  A stage whose chosen effort its agent did not offer for the model on that
  machine has `effort_not_offered` (the effort chosen); it started on the
  agent's default effort, and its `effort` is then empty.
  `balance_below` is the share of a plan, in percent, under which a stage of
  the outcome starts on its backup.
  `decisions_by` is `you`, `gaffer` or `agent`: who chooses what happens when a stage
  stops. `gaffer_decisions` lists what Gaffer decided (`pipeline`, `stage`,
  `about`, `choice`, `failed`); its reason, `why`, goes only to a management
  connection. The switch itself is not an MCP tool.
  For an outcome a connection controls (`agent`), `controller` has its `name` and `last_acted_at`
  (any Factory call from it that names the outcome, reads included), and a pipeline waiting on it has `needs_controller`,
  the note saying what it waits for. The controller is the connection's, set when it starts the outcome; only the person
  takes it back, in reet, and no MCP tool does. A controller that is quiet for 30 minutes leaves the pipeline in the
  person's Waiting for you; it keeps the seat until the person takes it.
  A pipeline with no stages carries `choice`, `applied_model`, `applied_effort`
  and `choice_note` on itself, against the outcome's own agent and model.
  A management connection also receives each finished stage's `handover` note,
  clipped to 600 characters, and Gaffer's latest report, which are derived from
  session text; a read-only connection receives states only. An outcome with
  many pipelines can be too long to read whole (replies are capped at 25,000
  characters): `pipeline`, a key from `reet_list_factory`, reads one of them.
  `handover_stage`, with `pipeline`, reads that one stage's whole handover instead of the outcome: `handovers` has
  the note of the stage, or of each part of a split stage, and `truncated: true` if a reply cannot hold all of it.
  It needs management scope, as the clipped notes do. For the stage in hand of a pipeline with `needs_controller`,
  which has no handover yet, `agent_reply` is the working agent's latest reply (`text`, `at`, and `start_omitted` when
  only its last 9 KiB is given), since Gaffer does not review a stage its controller decides.
  The outcome's `objective` is clipped to 200 characters unless `full_objective` is true.
  The outcome carries `progress`, `needs_you` and `read_at`, and each pipeline `needs`, as the list does.
  Each pipeline that has a session also has `session_state`: `running`, `ended` or `gone`. An `unfollowed` pipeline
  whose session is `running` is **Not followed** on the Factory page: nothing follows it and its worker still runs, to
  follow again with `reet_retry_pipeline` or stop with `reet_stop_pipeline_worker`. The list has no `session_state`,
  since knowing it takes a read of each session.
  A management connection is also shown what a pipeline waits on you for.
  `waiting` has what its stage agent has first in line: `approval` (`id`,
  `title`, `tool_kind`, `command` clipped to 240 characters, `path`,
  `truncated`, `more_waiting`) and `question` (`id`, `message`, and `fields`
  with each one's `key`, `kind` and `options`). `delivery_review`, on a
  pipeline in that state, has `criteria` (each `id`, `text` clipped to 300
  characters, `status` and its count of `evidence`), the `commit`,
  `commit_state`, `criteria_revision` and `review_revision` a decision is
  bound to, `send_back_stages`, `default_stage` and `next`. Reading it asks
  the pipeline's machine for the commit, as the review card does.
  Each stage has a `name`: the built-in stage's name, or the name of a stage of the person's own pathway. A pipeline that
  was started on a pathway has `pathway`, its name.

Eighteen more are the person's own controls and need management scope:

| Tool | What it does |
| --- | --- |
| `reet_move_pipeline_on` | Closes the stage in hand as it stands and starts the next, without waiting for Gaffer's review. Needs `confirm: true` and `stage`, the name of the stage you read as in hand, as the outcome lists it (a built-in stage or one of the pathway's own): a pipeline that has moved on since is not moved again. The parts of a split stage share its name, so at one of them `part` (the `part_in_hand` you read) is needed too: a call made twice then does not close the next part. Takes `summary` (up to 600 characters): from the connection controlling the outcome, the handover the next stage starts from; ignored from any other connection. |
| `reet_retry_pipeline` | Tries a pipeline that did not start, or stopped, again. A pipeline whose launch reet is not sure started is refused until `reet_check_pipeline_launch` has settled it, as the Factory page offers only **Check the machine** for it. |
| `reet_check_pipeline_launch` | **Check the machine** for a pipeline reet is not sure started (its `needs` says so): reads what the machine reported about that launch and changes nothing on the machine. A launch it never received, or refused, leaves the pipeline to try again (`failed`, `unfollowed` with no session at a later stage, or `cancelled` when its outcome was stopped meanwhile); a session it started that still runs is taken up, never a second started; one that has ended since leaves the pipeline to try again afresh. While the machine has not answered, nothing changes and the call says so. The answer's `note` says which. |
| `reet_stop_pipeline_worker` | **Stop the worker** for a pipeline that is **Not followed**: `unfollowed`, its `session_state` `running`, and not waiting for a launch check. Ends that session on the machine as the Factory page does: its history is kept, what it wrote stays in its folder and branch, nothing is merged or closed and the outcome is not changed. Needs `confirm: true` and a stable `request_id`; asked again with the same one after its answer was lost, it answers `applied: false` and asks nothing new, even once the pipeline has moved on (the end request is sent again only while the machine has not answered it). Any other pipeline is refused with nothing stopped, one whose session has already ended included. It is allowed on an outcome that runs on YOLO, since it starts and approves nothing. The connection also needs **May stop Factory workers** switched on under Account → MCP access; without it the call is refused. Browser WebMCP acts as you and needs no switch, and Gaffer is not offered the tool. |
| `reet_set_pipeline_stage` | Changes the agent, model and effort of one stage that has not started, as the Factory page does; the stage in hand takes the change for its next start (tried again or sent back), and its running session is left alone. Needs `confirm: true`, `outcome_id`, `pipeline`, `stage` (the stage's name as the outcome lists it), `agent`, optionally `model` and `effort`, and `seen_updated_at`, the pipeline's `updated_at` from the read the change is made on: a pipeline that has changed since is not changed, and so the same call asked again is refused. The connection also needs **May choose the crew for Factory work** switched on under Account → MCP access; without it the call is refused. The agent, model and effort are checked against what the outcome's project machine can run, as a work order's crew is (`reet_list_crew_options` lists it), or what the pipeline's own microVM can run once it is made, and a change it cannot take is refused with nothing changed. As on the page, a machine that is away, or a microVM not made yet, is not judged. An effort the agent offers but the chosen model does not take is not refused: the stage starts on the nearest lower level the model takes, or on the agent's own effort, and says so in `effort_not_offered`. A stage that is done, one of a pathway, a custom stage and an archived outcome are refused. For a stage split into parts, pass `part` (as `part_in_hand` gives it): only that part changes. The answer is the outcome in short and `stage`, that stage as `reet_get_factory_outcome` shows it. Gaffer is not offered this tool: its connection cannot be allowed to choose the crew, so the call would always be refused. |
| `reet_choose_stage_skill` | Gives one stage that is not done a skill, or takes one off, as **Use for this stage** and remove do under **Skills for** a stage on the Factory page. Needs `confirm: true`, `outcome_id`, `pipeline`, `stage` (the stage's name as the outcome lists it), optionally `part` (the part's name, for a stage split into parts: they share the stage's name, so without it the choice is refused and the parts are named), `skill_id` (a `library:` or `builtin:` id from `reet_recommend_skills`), `action` (`use` or `remove`), optionally `revision` (the skill's revision from `reet_recommend_skills`; a skill that has changed since is refused), and `seen_updated_at`, the pipeline's `updated_at` from the read the choice is made on: a pipeline that has changed since is not changed. The connection also needs **May choose the crew for Factory work** switched on under Account → MCP access, the same switch as the crew; without it the call is refused. A stage holds at most two skills within 6,000 bytes of guidance, and a skill's guidance is pinned as it is when chosen, as on the page. A skill that cannot be used is refused by name with the reason: the stage already has two skills, the skill does not fit within the 6,000 bytes (or beside the stage's own instructions and the pipeline's acceptance criteria), or it cannot be loaded. The stage in hand takes the change for its next start (tried again or sent back), as `reet_set_pipeline_stage` does: its running session is left alone, and sending a skill to a running session is done on the Factory page. A stage that is done, an archived outcome or pipeline, an outcome on YOLO (unless this connection controls it), and a skill that cannot be loaded (a community skill not yet in your library, say) are refused, and nothing is changed. The answer is the outcome in short and `stage`, that stage as `reet_get_factory_outcome` shows it, its skills as id, name and revision, never instructions. Gaffer is not offered this tool, for the same reason as `reet_set_pipeline_stage`. |
| `reet_set_pipeline_merge` | Makes a pipeline wait for your approval before merging. It cannot switch one to merge by itself; that is set on the Factory page. It does not withdraw an approval already given or stop a merge that has started, and says so. Sending the pipeline back before the merge starts does. |
| `reet_approve_pipeline_merge` | Records approval for a pipeline that is Ready to merge; its agent merges once checks pass. Needs `confirm: true` and `seen_updated_at`, the pipeline's `updated_at` from the read the approval is made on: a pipeline that has changed since is not approved. The same approval asked again answers `applied: false`, and a `pipeline` the outcome does not have is refused with the keys it has. The connection also needs **May approve Factory merges** switched on under Account → MCP access; without it the call is refused. |
| `reet_stop_outcome` | Stops an outcome. Needs `confirm: true`. An outcome that had already finished answers `applied: false`. |
| `reet_archive_outcome` | Puts a finished outcome away, or brings it back with `archive: false`. Needs `confirm: true`. An outcome still moving is refused: stop it first, which finishes it as far as reet is concerned (sessions already running keep running). Archived outcomes are left out of `reet_list_factory` unless `include_archived` is true. It starts nothing, so it works with remote sessions off, and answers `applied: false` when nothing changed. |
| `reet_request_approval` | Asks you, on the outcome in reet, to switch it to YOLO (`kind: "yolo"`, with a `reason`). Only the connection controlling the outcome may ask, and only when the account and the project allow YOLO. On a YOLO outcome only that connection may steer it; any other connection is still refused. Nothing changes until you tap **Approve YOLO**; the agent then keeps control, now on YOLO, and reads your answer as a `gaffer-approval-answered` event. |
| `reet_report_outcome` | One request to the Gaffer provider for a report; may use its credits. |
| `reet_tell_pipeline_agent` | Queues your instruction for the working agent of a pipeline's stage in hand. Takes a stable `request_id`. `applied` is false when nothing was queued (the agent is waiting on an approval, say); trying again takes a new `request_id`. A bearer-token or OAuth connection is refused while the pipeline waits at Ready to merge or for its delivery review, so the work shown for that decision is not changed under it. |
| `reet_send_pipeline_back` | Has the stage in hand, or an earlier one, done again with your reason. Needs `confirm: true` and `seen_updated_at`, the pipeline's `updated_at` from the read it is made on: asked again once the stage has started over, it is refused. `stage` is the stage's name as the outcome lists it; a name the pipeline does not have is refused with the names it does. A merge that waits for GitHub and has not started can be sent back too, which withdraws its approval. A pipeline already sent back 3 times, by anyone, is refused, listing what was tried: only the person sends it back again. |
| `reet_start_outcome` | Starts an outcome in a project: real agent sessions, with ordinary approvals. Needs `confirm: true`. A pipeline's `tiers` says how demanding a stage is (`light`, `standard` or `heavy`), which picks the agent and backup from the user's saved crew; `balance_below` sets when a backup takes over. A pipeline's `parts` splits a stage into two to four named parts, each with a brief and, if it differs, a tier. A pipeline's `after`, the exact title of one before it, has it start once that one is done; any other title is refused. `pathway` (a pathway's id or its exact name, in any letter case, from `reet_list_pathways`) starts every pipeline on that saved pathway's stages instead; it is refused, with nothing started, if a pipeline also gives `stages`, `tiers` or `parts`, or if no pathway of that name is switched on (the refusal lists the ones that are). It cannot name an agent for a stage or give Gaffer the outcome's decisions. `control: true` starts the outcome with this connection as its controller, in Gaffer's place; it needs **May control Factory outcomes** and is refused, with nothing started, together with automation, `reports_by_itself` or YOLO. `request_id` (32 lowercase hex characters you choose) is required and makes a retry safe: asked again under the same one, it answers the outcome already started with `applied: false`, even if the project's machine has gone offline since. When a pipeline has acceptance criteria, the `note` says it will stop for a delivery review and how one is decided. Takes `work_order`, the text of a work order, in place of `objective`, `pipelines` and `pathway` (a work order and those arguments together are refused, and nothing is started): its objective, pathway and pipelines, with their acceptance criteria, are used, its `project`, if it names one, must be the project of `project_id`, in any letter case, and a `continues` line is refused (use `reet_add_pipelines`). Its `crew` line is applied only for a connection the account's owner allowed to choose the crew (**May choose the crew for Factory work** under Account → MCP access), to the stages of the tiers it names, for that outcome only; the start is refused, with nothing started, if the project's machine cannot run any agent, model or effort in it. Otherwise the crew is ignored and the saved crew decides, and a stage it or a pathway puts on an agent the machine cannot run has the start refused, with nothing started. Every other rule here holds unchanged. |
| `reet_add_pipelines` | Adds up to five pipelines to an outcome. Needs `confirm: true`. Takes `pathway` as `reet_start_outcome` does, with the same refusals. A pipeline's `after` may also name one the outcome already has. Takes `work_order` in place of `pipelines`, as `reet_start_outcome` does; its `continues` line must be this `outcome_id`. A title already in the outcome is refused, saying so, and nothing is added, so a call sent twice adds once. A stage whose agent the outcome's machine cannot run is refused too, and nothing is added. |
| `reet_answer_pipeline_agent` | Answers what a pipeline's stage agent is waiting on you for, as `waiting` in `reet_get_factory_outcome` shows it: `approval_id` with `allow` (true or false), or `question_id` with `answers` (each field's key to its answer) or `decline: true`. Needs `confirm: true` and `seen_updated_at`. Only what is first in line is answered, and an approval shown `truncated` can only be denied. The connection needs **May answer stage agents and decide deliveries** switched on under Account → MCP access. |
| `reet_decide_delivery` | Accepts a delivery or sends it back, for a pipeline in delivery review. Needs `confirm: true`, `decision` (`accept` or `send_back`), a stable `request_id`, and the `criteria_revision`, `review_revision`, `commit` and `statuses` (each criterion's id to its status) from `delivery_review` in the read: if any has changed, nothing is recorded. `send_back` takes `stage` and `notes`. Accepting approves no merge, and is refused, naming each, while a check on the pull request fails, a review thread is open or a reviewer asked for changes, as far as the project's delivery policy holds them against it. It never overrides the policy: only the person can, where the project allows it. `send_back` counts towards the same limit of 3 send-backs as `reet_send_pipeline_back`. The same `request_id` asked again answers `applied: false`. It needs the same switch as `reet_answer_pipeline_agent`. |

`reet_list_factory_projects` (a read) lists the projects an outcome can run in.

`reet_list_pathways` (a read) lists the person's saved pathways that are switched on: each one's `id`, `name`,
`description`, `stages` (their names, in order) and `problems`, the sentences that would refuse a start on it, empty when
none. A pathway that is switched off is not listed. A stage's own prompt, model and skills are not included. The
answer is paged like the other lists: `limit` and `offset`, with the rows in `items`.

`reet_check_work_order` (a read) takes `work_order`, the text of a work order, and says what it would start without starting
anything: `ok`, `problems` (always an array; each has a `line`, 0 when it is about the whole text), `plan` (each pipeline's
`title`, its `stages` with `kind`, `name`, and `part` and `tier` where given, its number of `criteria` and the title it starts `after`, if any; a pipeline on a
pathway lists the pathway's stages by name) and, when the order suggests a crew, a `note` saying whether this connection
may have it applied. With `project_id` it also answers `crew`: `allowed` (whether this connection may choose the crew) and
`problems` (each agent, model or effort the project's machine cannot take, with what to choose from). A crew model
whose last slash part is not an effort its agent offers, such as `gpt-6.1-sol/extreme`, is read as part of the model
name, and the `note` says so with its line. That is advice: it changes no `problems`, `ok` or `would_start`, and a start
goes ahead as written. When a pipeline
has criteria, the `note` also says it will stop for a delivery review, and that `reet_decide_delivery` decides one for a
connection allowed to. With `project_id`
and `agent` (and `model`), the two a start takes, it does what a start does short of saving anything: each stage in `plan`
then says its `agent`, `model`, `effort` and `backup_agent`, as `reet_get_factory_outcome` names them after a start, and
`would_start` says whether a start would go ahead. When it would not, `start_refusal` is the sentence the start would give.
It is the start's own code, so it catches what a start catches: an agent the machine cannot run, a crew it cannot take
(for a connection allowed to choose the crew; for any other the work order's crew is ignored, as a start ignores it), a
saved crew or a pathway that puts a stage on an agent the machine cannot run, a saved crew that puts one on Antigravity,
which an MCP start cannot give folder trust, no room for the
pipelines (said with an agent's refusal too, where the pipelines would have worked in microVMs), and what stops a start before it is planned: a connection without management access, a fenced controller
and remote sessions switched off. `ok` stays about whether the order reads. A work order that continues an outcome is for `reet_add_pipelines`
and gets no `would_start`. It also gives
`project_id` and `pathway_id` where it finds the project and pathway the order names. `## Tell:` and `## Send back:`
sections are listed under `steering`, each with its `line`, and the `note` says they apply only when the work order is
pasted in reet: `reet_start_outcome` and `reet_add_pipelines` refuse a work order that has them, and nothing starts.
Use `reet_tell_pipeline_agent` and `reet_send_pipeline_back` instead.

`reet_list_crew_options` (a read) takes either `project_id` or a `machine` id from `reet_list_machines` and answers what a work order's crew can name there: `agents`, each
agent the project's machine can run as a Factory chat, with `tool`, `name`, `sign_in_not_found: true` when the machine
read the places the agent keeps a sign-in and found none (it may be signed in another way, such as an API key, and a
start does not ask, so it is still listed; its stage fails when it starts if it is not signed in), up to 12
`models` (favourites first; `more_models` counts the rest, `models_listed` is false when the machine has not listed them,
`models_partial` is true when the list is not every name the agent takes: always, except for a whole OpenCode list) and the `efforts` it offers (`efforts_listed` is false when the
machine names none), and `model_efforts`, by model id, the efforts of each listed model whose own differ from the
agent's (an empty list is a model that takes none); `saved_tiers`, the tiers with a saved crew; and a `note`. A model the list does not hold is
refused on start only when the list is listed and whole; an effort only when efforts are listed and neither the agent
nor the chosen model offers it. An effort the agent offers and the model does not take is noted by
`reet_check_work_order`, and its stage starts on the nearest lower level. With `agent`, the answer is that agent's row
with `items` in place of `models`: every model its list holds, a page at a time (`limit`, `offset`, `next_offset`),
each `{model, efforts}` with `efforts` only where they differ from the agent's. A crew member is
`agent[/model[/effort]]`, and a model may hold slashes (`opencode/anthropic/claude-sonnet-4-5/high`): with three or more
parts the last is the effort only when it is one of the efforts agents offer (`low`, `medium`, `high`, `xhigh`, `max`,
`ultra`), never `default`. With management access, read `preferences` for session and project defaults,
ordered favourites, default efforts and the saved crew for each tier in primary and backup order.
Each agent has a `balance` and a map of `model_balances` by model id (or `items[].balance` when paging).
Use the model reading first. It shows the smallest `remaining_percent` across applicable plan windows,
the reading time `read_at` and, when known for an exhausted plan, `resets_at` in Unix milliseconds.
Skip `exhausted` choices and prefer a saved `ok` backup over a `low` choice below `balance_below`.
An estimate uses other models' windows. Missing, failed, expired or over six-hour-old readings
give `unknown` or `stale` without a percentage. These figures guide selection and reserve no capacity.

`reet_get_work_report` (a read) takes `outcome_id` and answers `report`: the outcome as a Markdown work report for an outside
agent. Only a connection with management scope receives each finished stage's handover; other connections receive none.
A pipeline waiting in or past its delivery review has its criteria read live from its branch when its machine answers,
within the delivery review's own wait; the line after them says whether they were live or as last recorded.

Each control answers with the outcome in short, as `reet_list_factory` gives it, with `applied` and a `note`. Call `reet_get_factory_outcome` for every stage.

An outcome you started on the Factory page with YOLO has agents that act
without approvals. Over MCP it can be read, made to wait for approval before
merging, asked for a report and stopped, and nothing else: telling or
answering its agent, adding pipelines, sending a stage back, trying a pipeline
again, changing a stage's agent or skills, moving it on, deciding its delivery
and approving its merge are refused, and are done on the Factory page.

Without Full control, an agent can request YOLO with
`reet_request_approval` and you approve on the outcome. The agent then keeps
steering it; its steering tools work on that outcome as on any it controls.

An MCP outcome uses the approval mode described above,
without folder trust, with your usual limits of 12 reviews over 24 hours, and
every pipeline stops at Ready to merge. Those choices stay yours on the Factory
page. It is refused unless the project's machine has reported that it can run
the chosen agent as a chat, so a machine that is offline or has never connected
starts nothing.

They are the calls the Factory page makes, under the same rules, and each is
recorded in Activity with the connection's name. A client should pass `confirm: true` only
when you asked for exactly that change, or to steer an outcome its own connection controls: a merge
approval in particular is yours to give, not the client's.

## OAuth implementation and limits

The default flow uses OAuth authorization code with mandatory PKCE S256, public
client registration, exact callback matching, resource binding, a signed-in
consent screen and one-use five-minute codes. The server advertises RFC 9728
protected-resource metadata and RFC 8414 authorization-server discovery.
Only `mcp:read` and `mcp:write` scopes are supported.

Access tokens last one hour. Refresh tokens rotate on use; replay of a used
refresh token revokes the connection family. Authorization lasts 30 days unless
the user reduces its expiry or revokes it. Scope changes cannot expand an
already consented OAuth grant. Clients with other OAuth grant types, private
client secrets or client-ID metadata documents must use the supported public
dynamic-registration flow or manual bearer authentication.

The 74 tool definitions are shared with the optional stdio package. For accounts
with write access, read-only connections discover 26 tools and management
connections all 74, including the two scoped context reads, three
management-only worker messaging tools and the 25 Factory tools (7 reads and 18
management-only controls). Viewer accounts retain 12 read tools.
Collections support bounded pages and filters. Responses are capped at 25,000
characters; use smaller pages or more specific filters for large shelves.
`reet_list_skills` has `compact: true` (or `fields`) for large libraries; it
returns only id, name, source, sourceType, status, liked, tags and
environment_count. A page shortened to fit the limit says so in `truncated` and
`truncated_reason`; follow `next_offset` for the rest.
If a change succeeds but its response exceeds the limit, the error explicitly
says the change succeeded. Read the saved state before making another change;
do not retry the write just to retrieve its response.
Recent activity pages with `before`/`after` event-ID cursors and can be filtered
by `action`, `source` and skill. Changes made through the `/mcp` endpoint are
recorded with `source: "mcp"` and the connection's name in the event detail.
The source comes from how the request signed in, so the stdio bridge, which
uses a personal API token, is recorded as `source: "token"` with
`claimedClient: "mcp"`: a claim, not a checked fact.
Inventories include scan time and completeness: an old or incomplete scan does
not prove what is installed today.
`reet_list_environments` lists the most recently seen environments first. `seen_within_days` leaves out machines
long gone, and `compact: true` leaves out each environment's per-skill content report (`content.skills`) and gives
`content.skillCount` in its place.

## Machines

With management access call `reet_get_machine_inventory` with `{"machine":"<id from reet_list_machines>"}`.
Use the hosted `/mcp` endpoint. If a client lists only old library tools, refresh its tools and check its
server URL and scope against `GET /mcp/v1/tools`. Reconnect with the person's approval if needed.

- `agents[]` gives `tool`, `terminal`, `chat`, `terminal_efforts`, `chat_efforts` and cached model counts.
  These describe capabilities. Check machine health separately and use crew options for Factory eligibility.
- `preferences` includes session, worktree, pull_latest, cline_source, favourites, efforts, tiers, factory
  (pipelines_at_once of 0 means unlimited) and the default gaffer provider and model when configured.
  Saved defaults may be missing on a machine. They never grant permission to merge or run work.
- `plans[]` gives tool, plan, state, limits_state, read_at and windows with kind, label, status,
  remaining_percent and resets_at. Times are epoch milliseconds, zero means unreported.
  Treat refused or renew as unverified. A null percentage is unknown. A cached report may outlive a connection.
- Repeat with `{"machine":"<id>","agent":"opencode","limit":20,"offset":0}` for each tool including
  terminal-only agents. Follow `next_offset` while `has_more`. Each item gives model, name, provider,
  balance and optional efforts (empty means none). Check `agent.models_state`, `models_read_at` and
  `models_more` for stale or partial lists. Only use the matching plan for billing. OpenCode's
  `ollama-cloud/` models use ollama, `opencode-go/` uses opencode and other providers are unknown.

`reet_list_machines` says which of your machines are up. It lists one row for each enrolled machine: `id`, `name`,
`online` (control connection to this controller now), `locked`, `paused`, `terminal_access`, `version`, `commit`, `last_seen`,
`live_sessions` (sessions on it not yet closed; none for a read-only account), `aliases` (names merged into it),
`enrolled_via` (`code`, `session`, `token` or `open`), `sync` (`online`, polled in the last five minutes; `state`;
`failed`, how many skills failed), `tools` (agents found on the machine), `chat_tools` (those with a chat adapter
available) and `health`, the machine's last report when the controller holds one: `cpu_percent`,
`memory_used_percent`, `disk_free_bytes`, `uptime_seconds`, `fresh` and `age_ms`. `read_at` is the controller's clock at the read. It is what the Machines page shows: no
machine is asked anything, and no path, command or session text is included. It is available to every connection,
and changes nothing.

`reet_get_sync_status` says whether each enrolled machine has caught up with your library: one row per machine with
its state (for one that does not follow the library, its mode: `scan-only`, `backup-only` or `follow-core`), the skills
that failed there with the reason, and those still waiting, plus the skills found on a machine that follows the library
and not in your library yet (`new_on_machines`). It changes nothing. `reet_sync_action` acts on what it shows:
`action: "retry"` asks one machine (`agent_id`) to try the named failed skills again, `keep` makes skills found on a
machine Active (installed on every machine that follows the library) and `archive` makes them Archived (removed from
those machines, with a backup). A refusal carries the controller's own sentence.

`reet_forget_machine` removes a machine by its exact name, from `reet_list_machines` or `reet_list_environments`: it
deletes its scan reports and ends its enrolment, so it stops receiving skills until it is enrolled again. Its
projects' variables are deleted on the machine too, if it answers. It is a dry run until `confirm: true`. On the
hosted server the dry run also counts its open sessions and projects, and a machine with open sessions is refused
unless `force: true`.

`reet_merge_machines` merges the name `from` into `to`. When `to` is a name no machine or report has, it renames
`from` instead and the answer says `rename: true`; a dry run says so too. `from` must be a name that exists.

## Active, Archived and Delete

A skill in your library is **Active**, on every machine that follows the
library, or **Archived**, kept in reet and off those machines.

| Tool | What happens on your machines |
| --- | --- |
| `reet_list_skills` | Nothing. `status: "active"` or `"archived"` narrows the list, and each skill carries its `status`. A skill with no shelf entry, such as one you wrote and never published, is listed by its library id, with no likes, tags or machines, so a filter on those leaves it out. |
| `reet_list_archived` | Nothing. Lists Archived skills, each with its library `id`, its `shelfId` (its ID in `reet_list_skills`, where it has one) and `counts` of Active and Archived skills. Its `name` is the skill's folder name, the name machines know it by; `reet_list_skills` shows the display name. |
| `reet_update_skill` | `status: "archived"` takes the skill off every machine that follows the library, and each keeps a backup for 30 days. `status: "active"` installs it on them again. Likes and notes change nothing on machines. |
| `reet_restore_skill` | Makes an Archived skill Active: it is installed again on every machine that follows the library. |
| `reet_bulk_update_skills` | The same as `reet_update_skill`, for up to 500 skills, with a dry run. An archived skill reet has no copy of is copied in first, as on the Skills page. |
| `reet_remove_skill` | Deletes the skill: it is removed from every machine that follows the library, and each keeps a backup for 30 days. |
| `reet_add_skill` | A new skill is Active and installed on every machine that follows the library, unless `status: "archived"`. |

`reet_update_skill`, `reet_restore_skill` and `reet_remove_skill` take a skill's
ID from `reet_list_skills` or its library `id` from `reet_list_archived`.
`reet_remove_skill` changes nothing and answers HTTP 409 when the delete needs
your say-so: `[no-copy]` when reet holds no copy of the skill, so only the
machines' backups would remain (pass `noCopyConfirmed: true`), and `[written]`
for a skill you wrote, whose writing and any public page go with it (pass
`writtenConfirmed: true`). These are the Skills page's own Archive, Restore and
Delete.

**Removed tools.** `reet_list_ignored` and `reet_unignore_skill` are gone with
the ignore list: use `reet_list_archived` and `reet_restore_skill`, since a skill
you don't want on your machines is now Archived. `reet_list_sync_targets` is
gone with saved sync plans: a machine that follows the library gets
what is Active, so read `reet_list_skills` with `status` instead. Calling a removed
tool fails as an unknown tool. `reet_list_skills` and `reet_bulk_update_skills` take
`status` in place of `stage`, and `reet_update_skill` takes `status` in place of
`used` and `bookmarked`. `reet_remove_skill` no longer takes `ignore`. Skill replies still carry
`bookmarked` and `used` for the JSON backup; read `status`.

Environment reports can be deleted or merged by ID. Deletes and merges default
to a dry run and need `confirm: true`. A delete refuses a report that still has skills
(`environment_has_skills`) unless `force: true`. A merge has no `force`. Owner
settings prune empty `reet-server` reports after one day unless an administrator sets another number
of days, or 0 to keep them.
Local skills can be added to personal lists only; shared or published lists return
`local_skill_not_allowed_in_list`. Ambiguous display names return
`ambiguous_skill_id` with the exact candidate IDs.

## Validation

Go tests exercise hosted MCP discovery/calls, credentials, scope, lifecycle,
OAuth grant binding and rotation, and browser API enforcement. The optional
TypeScript package tests real SDK interoperability with the Go HTTP endpoint
and scoped stdio forwarding. The web UI is type-checked with `npm run check` in
`web/`. Reproducible read-only evaluation tasks live in
[`mcp/evaluations`](https://github.com/eyupio/reet.sh/blob/main/mcp/evaluations/README.md).

## Setups

Three reads show the setups reet keeps. They need a scoped connection to a reet server and are not offered to viewer
accounts. None starts, undoes or applies a copy: that stays a reviewed step, with its typed confirmation, on the
Setups page.

- `reet_list_setups` lists the saved setups (`id`, `name`, `source_host`, `read_at`, `files` as agent, kind, name and
  bytes, `offered_to_new_machines`, `machines` as they stood the last time they were compared, and `new_machines`) and
  the account's setup `profiles` (`name`, `revision`, `updated_at`). A machine that a copy or an undo may have changed
  since is `left_out` with the code `files_changed` until it is compared again, and one not compared since the setup was
  saved over is `left_out` with the code `saved_over` and has no `checked_at` (a comparison that began before the save and
  answered after it is still listed with its own answer and its old `checked_at`). Nothing is asked of a machine.
- `reet_compare_setup` takes a `setup_id` and, optionally, up to 100 `machine_ids`. It asks each machine for its plan
  against the whole saved setup and answers each machine's `state` (`same`, `differs` or `left_out`, with a `code` and
  `reason` for one left out) and, for each file, its `state` and the `fields` that would change. No diff line,
  fingerprint, path or file text is returned. The answer is remembered, so the Setups page shows it too. It holds no
  read, so a copy cannot be started from it.
- `reet_get_setup_copy` reads one copy of a setup, the newest or the one named by `copy_id`: where it was read from,
  its `state` and each machine's `state`, `code` and whether it was `undone`. No journal or text is returned.

## JSON API for external harnesses

Use the same connection for MCP and HTTP. A harness can call the controller directly with an OAuth
access token for its `/mcp` resource or a bearer token issued under **Account → MCP access**.
For example, with the controller origin in `REET_URL` and the token supplied securely in `TOKEN`:

```sh
curl -fsS -H "Authorization: Bearer $TOKEN" "$REET_URL/mcp/v1/tools"
curl -fsS -H "Authorization: Bearer $TOKEN" --json '{}' "$REET_URL/mcp/v1/tools/reet_list_machines"
```

The catalogue returns `tools` with descriptions and JSON schemas for this connection. POST an arguments
object matching the tool's `inputSchema` to `/mcp/v1/tools/{name}`. Read `data` on success or `error` on failure.
The API covers Factory, machines, events, session starts, granted context and worker messages.
Management access and the usual Factory switches still apply. Keep each request ID across retries.
For the controller loop and standalone sessions, load the `factory-controller` skill at
`/eyupio/factory-controller` and read its `api.md`.
