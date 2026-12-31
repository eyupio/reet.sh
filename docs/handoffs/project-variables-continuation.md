# Project variables: continue here

Updated 31 December 2026. A fresh session needs only this repository: nothing in an earlier container is required. Trust
`git log` and the pull request over this page where they disagree, then correct the page.

**Keep this page current.** The person asked for it: update "Where it stands" and add new rulings in every push to a pull
request, and again when one merges, so that work can move to a new session at any point.

## Where it stands

| Part | Tasks | State |
|---|---|---|
| Design and plan | | Approved by the person |
| 1. Storage, messages, routes | 1 to 5 | **Merged** 31 December 2026, [#1479](https://github.com/eyupio/reet.sh/pull/1479) (`5b2c896c4`) |
| 2. Sessions on the machine | 6 to 8 | In progress, in a draft pull request from the branch below |
| 3. MicroVMs | 9 to 11 | Not started |
| 4. The page, the guides, a real host | 12 to 14 | Not started |

Branch: `claude/wizardly-edison-x0quw3`. On this branch terminals and chats get their variables. No page shows one.

Next, in order:

1. Done and reviewed: the small things left from part 1 (`e039a6617`), and no variables for a worktree where whose it is is
   not certain (`3b1048bd8`).
2. Tasks 6 (terminals), 7 (chats) and 8 (hiding values in chat text) are built and approved. The review of the whole part
   found nothing critical; what it asked for is in `a80bdfd49` to `193a54d47`, checked by the same reviewer.
   `main` was red at #1479's merge (`verify (api-1)`): a test of part 1 raced a clock. The person chose to carry the fix in
   part 2 (`PROJECT-VARS-1B.md`), so until it is merged that job can fail again on `main`.
3. A full Go suite, a green CI, and the automatic review once the pull request is marked ready.
4. Merge part 2: the person said "Merge when green and continue" on 31 December 2026, so once step 3 is done, merge it
   and start part 3. Until then it stays a draft.
   Something keeps marking it ready from their account; it is not them, and they asked that it be put back each time.
   Parts 3 and 4 each get their own pull request, and each needs the person's word.

## Read first

1. The design, `docs/superpowers/specs/2026-12-31-project-variables-design.md`. It decides.
2. The plan, `docs/superpowers/plans/2026-12-31-project-variables.md`: 14 tasks with files, names and tests.
3. `docs/handoffs/log/PROJECT-VARS-1.md` for what part 1 does.

## How the person wants it done

- "Security is key." Values stay on the project's machine; the controller keeps names, sites and dates only.
- Agents and terminals get the variables, as each session starts. Only a signed-in browser may change them.
- A fresh implementer for each task, a separate review after each, and a review of the whole at the end. Do not stop
  between tasks to ask. Ask decisions that are theirs one at a time, with a recommendation.
- Pull requests are drafts. The fragment for removing a machine is in part 2. The feature's own comes with
  part 4, when the page does.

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
- Until task 9 a microVM is refused for a project with variables: made, woken, or for a new, switched or reconnected
  session in one that runs. A project set to require a microVM therefore starts no agent while it has variables.
- `vars` and `varNames` are left out of the terminal registry, whose reader in an older reet is strict.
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

- **9:** replace the refusal above (`VMVariablesProjectFor` and its callers).
- **11:** add VMs to `heldBy`, which names sessions now.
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
- **14** needs a host with KVM and the person's help. Nothing has run on a real machine, browser or KVM host.

- **12:** a save refused because the machine did not confirm clearing older values answers 504 `variable_not_sent`.

## Known and left

Each was judged minor in review.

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
