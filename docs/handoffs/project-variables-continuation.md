# Project variables: continue here

Updated 1 January 2027. A fresh session needs only this repository: nothing in an earlier container is required. Trust
`git log` and the pull request over this page where they disagree, then correct the page.

**Keep this page current.** The person asked for it: update "Where it stands" and add new rulings in every push to a pull
request, and again when one merges, so that work can move to a new session at any point.

## Where it stands

| Part | Tasks | State |
|---|---|---|
| Design and plan | | Approved by the person |
| 1. Storage, messages, routes | 1 to 5 | **Merged** 31 December 2026, [#1479](https://github.com/eyupio/reet.sh/pull/1479) (`5b2c896c4`) |
| 2. Sessions on the machine | 6 to 8 | **Merged** 31 December 2026, [#1481](https://github.com/eyupio/reet.sh/pull/1481) (`34cc6d1c1`) |
| 3. MicroVMs | 9 to 11 | **Merged** 1 January 2027, [#1482](https://github.com/eyupio/reet.sh/pull/1482) (`ca5c6b5ea`) |
| 4. Web UI and guides | 12 and 13 | Implemented in [#1487](https://github.com/eyupio/reet.sh/pull/1487). Includes fenced shell proxy settings. |
| 4. Real-host verification | 14 | Pending on a KVM machine. [Runbook and results](real-agent-checks.md#10-project-variables-on-a-kvm-host). |

The PR branch is `claude/wizardly-edison-x0quw3`. The owner requested review and merge on green CI.
The KVM run is still pending. Review fixes cover unconfirmed creates and reconnects that leave a chat lost. The checks against fixtures are recorded in
[PROJECT-VARS-4](log/PROJECT-VARS-4.md). The separate account-wide microVM defaults feature is outside this PR.

### What to do next

1. Run the [stage 4 checks](real-agent-checks.md#10-project-variables-on-a-kvm-host) on the candidate build. Use a
   disposable project, a fresh template and test-only credentials. Include the stress cases below. Record actual results
   or gaps in that checklist. Never include tokens, VM environments or complete logs.
2. Address failures and check the latest GitHub run and review. Confirm that a failed mode switch clears the displayed
   variable names and a project terminal can reach the fenced proxy with and without project variables.
3. Record the merge commit here when it lands. Keep task 14 open until the real-host results are recorded.

## Read first

1. The design, `docs/superpowers/specs/2026-12-31-project-variables-design.md`. It decides.
2. The plan, `docs/superpowers/plans/2026-12-31-project-variables.md`: 14 tasks with files, names and tests.
3. `docs/handoffs/log/PROJECT-VARS-1.md`, `PROJECT-VARS-2.md` and `PROJECT-VARS-3.md` for what parts 1 to 3 do.

## How the person wants it done

- "Security is key." Values stay on the project's machine; the controller keeps names, sites and dates only.
- Agents and terminals get the variables, as each session starts. Only a signed-in browser may change them.
- A fresh implementer for each task, a separate review after each, and a review of the whole at the end. Do not stop
  between tasks to ask. Ask decisions that are theirs one at a time, with a recommendation.
- Pull requests are drafts. The feature's own changelog fragment comes with part 4, when the page does.

## Rulings so far

- `sendVariableRemovals` is called before any start of a project, and the start is refused if it fails (task 6). Never
  call it while holding `temporaryGate` or `importMu`.
- A machine refuses `Create.Vars` and `VMMake.Project` until it serves them: task 6 lifted that for terminals, 7 does for
  chats, 9 for VMs.
- Names that choose an agent's account, provider, settings or approvals are refused (`internal/projectvars/names.go`), at
  the save and at every start. `GH_HOST` and `OLLAMA_HOST` stay allowed.
- After a restart a chat is not restored if one of its names has gone, and does not get names added since until it is
  reconnected. A removal in the middle of a switch ends the session, with its conversation kept.
- Hiding (task 8): in an approval the start of a value is hidden only where the text was really cut, and then "Allow once"
  is off; elsewhere it reads `[hidden: start of NAME]`. Ids, options and settings match whole values only.
- History goes into a chat only when the machine knows what its sessions were given, by session, conversation and folder.
  The machine keeps a record, without names or values, of those started with none.
- A VM is sent a project's variables only when it is sure which project it is. Two projects of one repository, or none:
  none are sent, and nothing is refused for that.
- Nothing a guest says takes its VM off `heldBy`. The host's answer to a start says, under `project-vars-vm-v1`, whether
  it booted the VM itself; only then do older requests go. A VM can be listed without need, so say "may still hold".
- A session is refused in a VM that may still hold another project's values, until the host has booted it again.
- `vars` and `varNames` are left out of the terminal registry, whose reader in an older reet is strict.
- An unfenced VM is handed the real values with the machine's sign-ins, in the guest's memory only. A port with no name or
  value in it (`reet.2`) tells the guest that variables are coming, so a session waits for them or is refused. The VM's
  record says when the hand-over finished; a running VM without that is not "given".
- A fenced VM is handed stand-ins. The proxy on the host puts the real value in, for the variable's sites only, and asks the
  variables file at each request: gone, changed, added again or unreadable means refused, also on an open connection.
- A variable's stand-in shows only a listed public tag (`ghp_`), the length and whether the rest is hexadecimal. Sign-ins
  keep their own rule. A tool that checks a token's inner shape may need Real value.
- Response headers have the value put back to the stand-in in every usual form, for sign-ins too. Bodies are not touched.
- A template or a VM's disk whose reet does not know variables is refused, naming `reet agent vm prepare`.
- What an agent itself sends to reet through a connection or token the person gave it is not hidden: it would need a
  proxy on the machine. The design and `SECURITY.md` say so.
- A start needs `project-vars-start-v1`, which carries the names the controller lists; saving and removing need only
  `project-vars-v1`. Names on the machine that the controller does not list are never given. `VMMake` has the same field.
- Messages are decoded strictly, so any further field needs a **new** feature name or it drops a part 1 machine.
- Where the feature is not agreed, tasks 6 and 11 refuse the start. They must not strip the field, as `checkCreate` in
  `internal/terminalbroker/broker.go` does with `in.MCP`.
- A lost answer stores no live variable, but its name is kept as being removed, before the value is sent.
- Rows are keyed by account, project, host and name, so a machine a project has left still owes its removal.
- The controller's clock sets `SetAt` in its rows, since `heldBy` compares it with starts it recorded.
- `reet agent vars clear` asks for no `--confirm`: the design gives it as the step for somebody in a hurry. The person has
  been told and has not objected.

## Notes for the tasks to come

- **12:** the page says a VM "may still hold" a value. Removing a project should name the VMs that may still hold its
  values, since no page is left to list them. The start pill and the sidebar still say "Lost touch", where the heading now
  says that reet does not know whether the agent started.
- **13:** after `reet agent vm stop`, "Start it again" shows only after about five minutes. Where a project was removed and
  its repository added again with variables, the old VM is refused: the guide says how to reach work on its disk.
  `--unfenced-once` hands a fenced VM the real values.
- **6 to 10:** log names only, never a `[]Variable`: `slog` prints the values.
- **10:** `vmegress` must not import `projectvars`, which imports it. Fresh keys come through a callback.
- **Marker tests** for a value with sites need one longer than `reet-marker-7f3a9c21d4`, or no stand-in can be made.
- **12 and 13:** show `message`. Do not poll `GET`, which counts as a write. Keep the doubt visible after a lost
  replacement. Another tab may briefly show a new name as being removed.
  A session in a worktree with no recorded project gets none once its project has been edited or reordered: say "Gets no
  project variables". After a replacement whose answer was lost, sessions with the old value are not in `heldBy`: say so.
  A path through a link inside one project into another gets the variables of the project whose path was named.
  A restored chat that lacks a newer variable: say "Reconnect to get NAME". Factory and pipeline workers that lost a
  variable stay down until someone opens the chat: say so in the guide.
  A removed project's sessions that still run with its values are listed nowhere, since `heldBy` goes with its route.
  Say plainly: a site that shows the value in an answer's body gives it to the agent, and so perhaps to the stored chat; a
  cookie or token the site issued goes on working after a removal; the sites stay reachable until the VM stops; refused
  requests show in `egress.log` and `reet agent vm status` only.
  A VM made while its project had no variables gets none when started by hand, until reet has started it once; a hand
  start leaves out names added since the last start. `reet agent vm prepare` is needed once, then new VMs.
- **14, in a real VM:** time the first hand-over against the first restored chat, also on a loaded host; stop the host's
  reet between boot and hand-over, then open a chat, an agent and a terminal; search the VM's folder, disk, console log,
  journal and `ps` on both sides for a marker; 16 values of 8192 bytes with quotes; replace and remove a value, then start
  the VM again; an older reet on the host and back; what the page shows while a session waits. In a fenced one, with a real
  site: git, curl, node and python with a stand-in; a redirect that keeps a query key; a site that sets a cookie or a
  signed `Location`; replace, remove and add again on an open connection and during a long upload.
- **14** needs a host with KVM and the person's help. Chromium has exercised the UI with fixtures. The KVM and live provider checks are pending.

- **12:** a save refused because the machine did not confirm clearing older values answers 504 `variable_not_sent`.

## Known and left

Each was judged minor in review.

- **The page:** two projects with the same name get the same warning text. Kept warnings go when the tab closes, and name
  sessions without a link. A save that was never answered keeps its note until the variable is replaced or removed.
  `owton.io` and `owton.io:443` count as two sites. The controller does not know whether a machine's VMs are fenced, so a
  row says "In a fenced microVM, only sent to ...". `terminal-focus.e2e.mjs` failed once in a review run and then passed
  twice: find the cause if it fails again.

- `private()` accepts a folder where a file is meant; `os.Chmod` on `.lock` follows a link swapped in after the check, only
  where others can already write to the folder; removing by name trusts what a group-writable file then holds.
- The bounds 8192 and 4 are written in two packages, since neither may import the other.
- A save can land just after the machine is locked, while it waits up to 10 seconds for the store's lock.
- `--config` with a trailing slash, or empty, looks one folder higher. The output names the folder it used.
- If machine names cannot be read, removing a machine asks none and says "The machine".
- One 30-second limit is shared by the machines of one project; what it misses stays owed and is sent later.
- A first save clears what the machine held for the project, then saves, within one 30-second limit. A slow clear can leave
  the save's result unknown, which is safe: its removal is owed.
- Variables of a machine removed by a controller older than this table stay listed as being removed. They are never used.
- A stray backtick in a name is styled as code in toasts and the activity lists. Dismissing the notice on Machines does not
  put the focus back, and a later notice replaces it; the activity list still has the message.
- A terminal given variables that outlives a restart of reet is not remembered as such. Later: keep on disk, without names
  or values, the folders where one was given some.
- The note of a session without variables is synced to disk under the chats' lock, about 1.5 ms a start. A slow disk holds
  up the machine's chats; only taking a note out needs the sync.
- The start of a value used as a subagent's type can show in an approval, which cuts it at 64 bytes.
- The guard test for new ways to send chat text works by function: a second send in a listed function goes unnoticed.
- `OPENAI_ORGANIZATION` and `OPENAI_PROJECT` are allowed: nothing here shows an agent reading them.
- `session_variables` is never trimmed: at most 16 small rows a session.
- `TestTerminalPrivateLaunchStartsTheRecordedAgent` failed once on a loaded machine, then passed every time. Watch it in CI.

## Checks

`mkdocs build --strict` before `scripts/check-docs.py`. Four cores: run Go packages in parts, since a timing test failed
under load. The rest is in `CONTRIBUTING.md` and `AGENTS.md`.
