# Remote machines: operator runbook

## Enablement and network

Remote terminals ship disabled. Configure `REET_AUTH=accounts` and a canonical
HTTPS `REET_PUBLIC_URL` (for example `https://reet.sh`). On the controller, run:

```sh
reet terminal start
reet terminal status
reet terminal stop
reet terminal restart
```

Use the same OS user and data directory as `reet serve`; pass
`--data-dir /absolute/controller/data` (or `REET_DATA_DIR`) when needed. For Docker,
execute the command inside the controller container with its mounted data directory.
The commands automatically reuse `.env` (`REET_ENV_FILE` or `--env-file PATH`
selects another file), including `REET_PUBLIC_URL`/`REET_URL` and `REET_DATA_DIR`.
Exported settings and explicit flags win; a missing URL prompts interactively.
The guided start/restart flow validates missing answers and persists them. It
asks before saving accounts authentication if needed, and reuses saved or active
controller values on subsequent runs. A confirmed authentication change applies
on the next controller start and is reported as restart-required, never active.
Start/restart can repair a running accounts controller's missing public origin
from this configuration and persist it. `reet serve` loads the same `.env`
defaults. A pre-existing server process must be restarted once after upgrading
to this loader/control protocol; upgrading the on-disk binary alone cannot
change the code already running in memory.
These commands manage web terminal availability, not the controller process or
the host agent. They require no browser token or public administration endpoint.
Start/stop persist for subsequent controller starts; offline restart is rejected.
Offline status reports the saved setting and explicitly identifies a stopped
controller. Live status distinguishes configured-on from availability blocked by
missing accounts/HTTPS configuration. Starting access still requires host-local
terminal consent. No shell is created by these commands.

Settings are stored in private `terminal-control/state.json` below the data
directory. A private Unix control socket applies changes to a running controller.
Saved commands take precedence over `REET_REMOTE_TERMINALS`, which remains a legacy
initial default only when no saved state exists. Restart fences current attachments
and tickets before enabling fresh authorization. Private host connections briefly
reconnect and reconcile; independent tmux shells and jobs remain running.
Retain `terminal-control/state.json` with the controller configuration during
backup/recovery. Do not restore a stale control socket or delete the setting to
stop access: use `reet terminal stop`, so a legacy environment default cannot
silently re-enable access on the next restart.

## Connection liveness and reconnect

The agent treats a control connection as dead when it delivers nothing for 90
seconds, rather than waiting for the next request to fail, so a half-open
socket is replaced promptly. Any control write that cannot complete in five
seconds, or a handshake that is not acknowledged within 15 seconds, also ends
the connection; the underlying cause is recorded in the agent log, which is
what makes a drop diagnosable.

A request that gives up does not end the connection, at either end. The
connection carries every terminal and chat on the machine, so a request that
has already given up sends nothing, and a message already being written
finishes under its own five-second limit rather than the request's. Before
this, the websocket library closed the whole connection whenever the request
that a write belonged to ended at the wrong moment.

Reconnects back off exponentially from one second to 15 seconds. The delay
resets only after a connection has stayed up for 30 seconds: a link that
accepts the handshake and then drops at once keeps backing off, because each
reconnect fences the previous generation and detaches that machine's live
terminals and chats. Unstable retries use full jitter so a fleet that lost the
controller does not redial in lockstep. Each generation's workers are joined
before the next begins, so a reconnect never leaves two readers or duplicate
timers behind. Both the 90-second liveness window and the 30-second stability
period are configurable on `AgentConfig`; the defaults are the ones above.

A revoked or expired enrollment (the bootstrap answering 401 or 403) is a
permanent condition, so the agent retries it at the 15-second ceiling rather
than climbing there, and reports that re-enrolling is the fix rather than a bare
HTTP status. It keeps retrying so a machine re-enrolled while the service runs
recovers without a restart.

HTTP is accepted only for localhost/loopback development. Health and sync
work independently of this flag. Configure and retain the existing private-
connection sealing key (`REET_BACKUP_KEY`, or the instance's protected
`backup.key`); see [backup keys](backups.md). Generate a key with `reet backup keygen` only when
initialising an instance; preserve the existing key during upgrades/recovery.

Folder browse and branch listing (`docs/folder-browse.md`) send the folder path,
filter and repository folder in the query string of `GET /api/v2/machines/{id}/browse`
and `.../branches`. reet's own request log never records query strings, but a reverse
proxy's default access log does: drop the query from those two routes, or treat the
proxy's access logs as holding the folder paths people browse on their machines.

The browser needs no VPN client. It uses same-origin HTTPS/WebSocket to reet.sh.
The controller decrypts browser traffic and bridges it over the authenticated,
encrypted, host-initiated Tailcat connection. This is not browser-to-host end-to-end
encryption: the controller is trusted with terminal bytes in memory. Relays carry
encrypted Tailcat traffic. Do not add public SSH, terminal ports or host fallback
URLs. Outbound relay discovery/connectivity and the configured relay map must be
available. A relay outage pauses remote access; it does not end host tmux shells.

Use the same updated reet binary on controller and hosts. The UI identifies old
agents and missing tmux/supervision, and shows each machine's reported build next
to the latest published build, with the update's steps while it runs and its
outcome afterwards. Automatic updates are on by default per machine and are set
in the machine's **Settings**; they wait an hour after an attempt that ended.
Turning them off leaves **Review update** on the card for a deliberate one. An update
keeps the previous binary and restores it automatically if the new build cannot
report to the controller, or is started a second time before it has reported
(a build that crashes as it starts, once its service or you start it again). New terminal control is negotiated separately from
health; older health-only agents keep monitoring without gaining shells.

## Host setup and root

Run enrollment and all lifecycle commands as the OS user that should own shells.
Root-owned enrollments are supported. Root requires the same explicit local
consent and private file ownership as any other account; the browser cannot
choose another OS user or escalate an existing enrollment. A project directory
is not a sandbox. Existing enrollments default to terminal access disabled.

Install tmux 3.2 or newer, then:

```sh
reet agent terminal enable
reet agent service install
reet agent status
```

The installer performs the standalone-to-native handoff automatically
and verifies the resulting native process. An interactive `reet terminal start`
offers to complete missing local host steps instead of merely printing commands.
It asks before enrollment, shell consent, package installation or service repair;
saved consent is reused. `status` and `stop` remain noninteractive. A successful
handoff reports native supervision; a still-running standalone process is not
accepted as proof that native installation succeeded.

Add `--config /absolute/path/agent.json` consistently for a non-default enrollment.
The agent and tmux run as separate native services; stopping/restarting the agent
must leave the terminal service alone. Non-root Linux services need a functioning
user manager; enable lingering for that OS user if work must survive logout.
Root enrollments use independent system services in `/etc/systemd/system` on
Linux and LaunchDaemons in `/Library/LaunchDaemons` on macOS. They need neither
a root user bus nor a root GUI login. Ordinary users retain their per-user units
and LaunchAgents; no command automatically elevates a non-root enrollment.
Verify active status instead of assuming installation proves connectivity.
Non-root macOS LaunchAgents depend on a logged-in user session. Host reboot and
OS logout that terminates tmux remain outside shell persistence guarantees.
For an earlier root user-service installation, stop the old agent locally and
preserve/finish its tmux work before migrating to system services. Installation
refuses to adopt or kill an existing unmanaged tmux server silently.

`reet agent run` / `start` returns after starting a background process. `status`
queries its private local control socket; `status --remote` also checks the
controller. `stop`, `start`, and `restart` manage the agent, preserving tmux.
Without installed native services the detached fallback survives terminal closure
but has no reboot/crash supervisor. `--foreground` is for explicit supervision
or diagnostics. Stop an older foreground agent once before switching to the new
lifecycle commands. Never infer a running process from a stale PID file.

## Sessions and recovery

Only the account that enrolled the machine can use its terminals. Viewers,
administrators of another account, API/MCP tokens and anonymous users cannot.
Sessions are created explicitly. A refresh, reconnect or restart never silently
creates a replacement shell. Closing the browser or detaching preserves work;
End session requires confirmation and stops the shell and its jobs.

There is one controlling browser per shell. Continue here explicitly transfers
control and fences the old attachment. Disconnected input is discarded. If a
connection fails during a command write, delivery is uncertain: inspect the
shell before repeating the command. Reconnection obtains fresh authorization
and redraws the current tmux screen; recent history is a separate bounded
snapshot rather than a recording/replay service.

The browser workspace applies the session limits: 24 active sessions per host and 64 per account,
counting creating, running and pending-end sessions. The controller and the machines no longer count live
sessions, so the limits do not bind the API, MCP or other clients. An offline end stays pending until acknowledged.
Retry uncertain creates/ends using their original request key; never manufacture
a replacement. Registry capacity errors require inspection, not automatic
deletion. The private host registry is capped at 16 MiB / 4,096 session records /
16,384 operation receipts; archived metadata is not silently pruned.

```sh
reet agent terminal status
reet agent terminal sessions
reet agent terminal end --session EXACT_PHYSICAL_NAME
```

Local names are physical tmux identifiers from the listing, not editable web
titles. For manual recovery, the status command prints the private socket; use
`tmux -S SOCKET list-sessions` / `attach-session -t EXACT_NAME` as its owning OS
user. Keep the enrollment file, private socket/config directory and registry
permissions intact. Do not delete the registry, replace identities or run a
second untracked tmux server to repair an uncertain operation. Reconciliation
marks a genuinely missing shell lost; it does not recreate its processes.

## Health semantics and privacy

Host RTT is a controller-to-host application round trip over the private
connection, not browser ping. CPU is a 0–100 host-wide observation (or explicitly
container-environment observation); the first CPU sample can be unavailable. Memory used derives
from total and available bytes; disk available is on the agent home filesystem.
Uptime is observed host uptime, never extrapolated from agent uptime. Missing or
unsupported counters remain null with a reason. Resource freshness uses controller
receipt time and becomes stale after 90 seconds or disconnect; connection health
and resource freshness are separate. In a container these OS-visible counters
may reflect the host; they are not cgroup/quota accounting. Sync pause affects
jobs, not monitoring. Connection diagnostics expose RTT p50/p95 over recent valid
probes, consecutive missed probes and controller-observed reconnects; those
reconnect counts reset on controller restart. An unreported path stays unknown.

History retains 24 hours of minute aggregates. CPU chart points are valid-sample
means and RTT points are per-minute medians, never averaged percentiles. Gaps are
missing observations, not zero load. Traffic counts terminal payload bytes, not
an estimate of encrypted/framing/network throughput. A container scope is not a
claim about the whole host.

Terminal content is not recorded to the controller database, host registry,
analytics, browser storage or application logs. tmux and the active browser hold
bounded screen/scrollback in memory; explicitly requested history/clipboard and
user screenshots can contain secrets. The controller sees bytes while bridging.
Do not enable WebSocket/body capture in reverse proxies, session-replay analytics
or error-reporting products on these routes. Normal request logs contain path,
status and duration only, with no tickets in URLs. Back up configuration and
metadata according to the existing backup policy; retain the sealing key
separately and securely. SQLite backups do not checkpoint/restore running OS
processes or tmux scrollback. Losing the sealing key is not repaired by rotating
the identity while pretending enrolled hosts are unchanged.

One thing on the machine does read a screen. For a terminal session an agent was started in, and only for Claude
Code, Codex and OpenCode, the connector reads the session's visible screen to tell whether the agent has stopped to
ask a question, because an agent does not always ring the bell when it does. The text is matched against a few
fixed patterns in the last 16 lines and dropped: it is not stored, logged or sent, and what leaves the machine is the
same time a bell would have set. A plain shell, and an agent reet has no patterns for, are never read. The screen is
read only when the window's activity says it may have changed, at most every two seconds while it keeps changing.

There is one bounded exception, for a controller that negotiated `terminal-question-v1`. When the screen is a Claude
Code or Codex dialog the patterns matched, and it reads as one the agent drew, the connector sends what is listed
below. It reads as the agent's only with one block of 1 to 9 numbered options, exactly one of them selected with the
agent's own mark (`❯` for Claude Code, `›` for Codex, never a plain `>`); for a boxed dialog, the options inside the
question's box and the box closed under them; and nothing under the options but the box's bottom and the agent's key
hints ("Esc to cancel", "Press enter to confirm or esc to cancel"). A dialog's words printed by a command, with the
agent's input box, a shell prompt or any other text under them, are not a question. The connector sends:

- `question`: the dialog's own text, one screen line per line, joined by newlines: its subject lines (the command or
  file it asks about, a plan's heading and steps) followed by the question sentence. At most 500 characters in all.
  When it does not fit, whole lines are dropped from the top, so what is kept is the end nearest the options.
- `truncated`: set when lines were dropped, or when a Claude dialog began above the visible screen (its top border is
  not on it), so the person knows the rest is in the terminal. Nothing is cut without it.
- `options`: up to 9 numbered options, each up to 200 characters, and which one is selected. An option whose label
  was cut to fit carries `truncated`, so it is never shown as if it were whole.
- `fingerprint`: a SHA-256 of the pane, the question sentence, the options and the dialog's own lines above the
  options (from its box's top, or for Codex from its question), all in full, before any cap, even when `question` or
  an option's label was cut: options that differ only past their 200 characters are different questions. A status line
  ticking above the dialog does not change it. For a Claude dialog drawn without a box, whose start cannot be told,
  every line above the options is hashed instead, so a change there refuses an answer rather than risk one. When the
  agent draws the same dialog again after it was answered, it gets a new fingerprint and can be answered again.

Control, format, bidi and zero-width characters and box borders are removed first; a newline in `question` is the only
control character the controller accepts. Nothing else on the screen is sent: not the conversation above the dialog,
not the lines under the options. The machine keeps the question in memory, never in its registry, and the controller
keeps it in memory only: never in its database and never in its logs, so it is gone after a restart until the
machine sends it again.

An answer from the web (`POST /api/v2/terminal/sessions/{id}/answer` with the fingerprint and an option number) is
terminal input, with the same rules as typing: the owner's signed-in browser, never a viewer or an API token. The
machine reads the screen again, and only if the fingerprint still matches does it send keys to that pane: the arrow
keys from the selected option to the chosen one, then Enter. The browser never sends keys. A question is answered
once; asking again for the same fingerprint answers "already answered" and sends nothing. A pane whose process has
ended takes no answer. The read and the keys are two tmux calls a few milliseconds apart, so someone typing in the
terminal in that gap can move the selection first. The audit log records the option number, never the question.

What remains: a command whose output ends with a complete imitation of the agent's dialog (the right box, marks and
key hints, as the last thing on the screen, with the agent drawing nothing under it) is read as a question. Its text
is sent to the controller within the bounds above, and an answer sends arrow keys and Enter to the terminal, where
the agent or the command reads them. Only the session's owner can answer, from their own browser, and the card shows
the same text the terminal does.

Linux services use journal retention. Rotate macOS service logs and the detached
fallback's private agent log with the host's log management; restart the agent
after rotating a fallback log so its file descriptor reopens. Without rotation
the agent log is still bounded: when the agent starts and finds its `agent.log`
over 10 MiB it keeps the last 1 MiB. Never rotate by
collecting terminal streams. For production use prefer native supervision.

## Disable, revoke, update and rollback

For immediate server rollback, run `reet terminal stop` against the controller's
data directory. Attachments close; no pending terminal commands are
dispatched while disabled. Owner-only metadata and health remain readable.
Surviving local tmux sessions and registries remain intact. Run `reet terminal start`
with the same database, sealing key and enrollments, then resume existing sessions.

`reet agent terminal disable` removes local remote-terminal consent and closes
attachments; local shells remain. `reet terminal browse off` (also `reet agent terminal browse off`)
keeps terminal access but stops reet listing this machine's folders; `on` allows it
again and `status` shows it. It is on by default and also refused while terminal
access is off. `reet terminal uploads on|off|status` (also `reet agent terminal uploads …`)
controls whether the browser may attach an image to a session; it is on by default,
writes only to the private terminal directory, and is refused while terminal access
is off. `reet terminal clipboard on|off|status` (also `reet agent terminal clipboard …`)
controls whether an agent's OSC 52 write reaches the browser; it is on by default and
only changes what the attached tmux server forwards. `reet terminal models on|off|status` (also
`reet agent terminal models …`) controls whether reet may read the model list an agent on the machine
reports; it is on by default and refused while terminal access is off. `reet terminal yolo on|off|status`
(also `reet agent terminal yolo …`) controls whether reet may start a session where the agent skips its
own approval prompts; it is on by default, still needs the account setting and a per-session
confirmation, and is refused while terminal access is off. Revoking enrollment cuts private
access and prevents new authorization; it does not terminate independent local tmux work.
`reet agent lock` locks the machine against its controller until `reet agent unlock`
is run there (`reet agent lock status` shows it, since when, and how many sessions are running, and
`reet agent status` shows it too). While locked the machine serves only reconcile, end,
detach, chat cancel, worktree status, the native-view check and probes; everything else
the controller asks is refused with ``Locked on the machine. Run `reet agent unlock` there.``
It also refuses the controller's `reet` update job, remote skill imports and skill
installs, while inventory scans, health reports and following a controller move carry
on. Taking the lock acts within these bounds: a new request is refused at once;
attachments close and an upload in progress stops within about a second; chat output
stops at once; the text of an agent's on-screen question is no longer read, and the
controller is told none is waiting, at the next session sweep (a few seconds); the
machine reports terminal access off (with `locked` to a controller that knows the
lock) within 5 seconds. Work already under way when the lock was taken, such as a
software install, a git branch operation or a worktree removal, runs to the end; the
next step of a launch or a chat start is refused. Sessions and chats keep running.
While locked, a chat's latest state and anything waiting on you (a permission or a
question) are kept for the controller; older output may be missing after a long locked
turn, because the machine keeps at most 1000 events (256 KiB) per chat. Ending a desk
shell while locked keeps its history file. The lock is stored in the enrolment file,
so it survives restarts, updates, moves and `reet agent enroll --again`; every
command that rewrites that file waits for the others, so none drops the lock.

The lock stops the controller from starting or reaching anything new; it does not
contain processes already running on the machine. A session started before the lock
runs as the same user and can run `reet agent unlock` itself. `reet agent lock` says
how many sessions are still running; `reet agent lock --end-sessions` locks and then
ends every terminal session and chat reet runs on the machine (as ending them from
reet does), and says how many it ended. It also shuts down every VM reet runs
there, keeping each one's disk.
Sign-out closes that browser login's attachments. Forgetting an inventory report
is not credential revocation. End work locally if the controller is unavailable.

Update the binary and refresh services without restarting the terminal unit.
Service refresh preserves a matching running tmux server and refuses foreign or
unmanaged servers. New tmux configuration takes effect on an explicit local
terminal-service restart, which ends its shells. `reet agent service uninstall`
stops both services and therefore ends tmux sessions; it is not the rollback
procedure. Enrollment/consent and metadata remain for inspection.

Native shells retain the enrolling OS user's normal sudo policy. Older Linux
units applied an inherited no-new-privileges restriction; replacing templates
does not clear it in a live tmux server. Service install/status reports a detected
restricted server. Follow the [sudo migration procedure](terminal-controller-commands.md#sudo-in-a-machine-terminal)
from normal SSH after finishing terminal work; no automatic service refresh
restarts tmux or silently ends jobs.

## Pilot and release evidence

Start with a small disposable fleet. Verify the displayed OS user (including root
when intended), real resource readings, relay reachability and original shell/
job PIDs through browser refresh, agent kill, controller restart and rollback.
Check vim/top, phone keyboard/IME and real logout/reboot behavior on the actual
OS/service configuration before wider activation. Stop rollout for unexpected
shell replacement, persistent input, ownership failures or misleading health.

CI evidence and remaining boundaries were recorded in the stage 9
notes (removed in the docs tidy-up; see git history before bd9e56c). Automated local-relay tests, component restart
tests and native manager tests complement each other; they are not a claim that
a production fleet has been deployed or piloted.
