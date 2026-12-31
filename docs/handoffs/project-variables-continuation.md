# Project variables: continue here

Updated 31 December 2026. A fresh session needs only this repository: nothing in an earlier container is required. Trust
`git log` and the pull request over this page where they disagree, then correct the page.

**Keep this page current.** The person asked for it: update "Where it stands" and add new rulings in every push to a pull
request, and again when one merges, so that work can move to a new session at any point.

## Where it stands

| Part | Tasks | State |
|---|---|---|
| Design and plan | | Approved by the person |
| 1. Storage, messages, routes | 1 to 5 | Built, each task reviewed. In [draft #1479](https://github.com/eyupio/reet.sh/pull/1479), with the fixes from the whole-part review. The person has said to merge it when it is ready and green |
| 2. Sessions on the machine | 6 to 8 | Not started |
| 3. MicroVMs | 9 to 11 | Not started |
| 4. The page, the guides, a real host | 12 to 14 | Not started |

Branch: `claude/wizardly-edison-x0quw3`. No session uses a variable yet, and no page shows one.

Next, in order:

1. If #1479 is still open: every review is clean and the whole Go suite passed. Wait for a green CI, then merge.
2. After the merge: start the branch again from `main`, correct this page, and open a new draft pull request for part 2.
   Each later part has its own, and merging each one needs the person's word.
3. First in part 2, small things the last review found, none of which exposes a value:
   - `clearMachineVariables` skips a machine with no rows. A connected machine that serves the feature should always be
     sent remove-all when it is removed. One that is away with no rows gets no warning: reet has no sign that it holds any.
   - Say that a project's variables are deleted too in the revoke confirmation (`MachineFleet.svelte`), the "Live access"
     text (`MachineSettings.svelte`), `reet_forget_machine` in `mcp_tools.json` and `docs/environment-sync.md`.
   - `docs/backups.md`: a variable removed after the copy was taken is listed as set again after a restore. And
     `reet agent vars list` prints project ids, so say how to compare them.
4. Then task 6.

## Read first

1. The design, `docs/superpowers/specs/2026-12-31-project-variables-design.md`. It decides.
2. The plan, `docs/superpowers/plans/2026-12-31-project-variables.md`: 14 tasks with files, names and tests.
3. `docs/handoffs/log/PROJECT-VARS-1.md` for what part 1 does.

## How the person wants it done

- "Security is key." Values stay on the project's machine; the controller keeps names, sites and dates only.
- Agents and terminals get the variables, as each session starts. Only a signed-in browser may change them.
- A fresh implementer for each task, a separate review after each, and a review of the whole at the end. Do not stop
  between tasks to ask. Ask decisions that are theirs one at a time, with a recommendation.
- Pull requests are drafts. A changelog fragment comes with part 4, when there is something to notice.

## Rulings so far

- `sendVariableRemovals` is called before any start of a project, and the start is refused if it fails (task 6). Never
  call it while holding `temporaryGate` or `importMu`.
- One feature name, `project-vars-v1`, covers the whole. A machine refuses `Create.Vars` and `VMMake.Project` until it
  serves them: task 6 lifts that for terminals, 7 for chats, 9 for VMs.
- Messages are decoded strictly, so any further field needs a **new** feature name or it drops a part 1 machine.
- Where the feature is not agreed, tasks 6 and 11 refuse the start. They must not strip the field, as `checkCreate` in
  `internal/terminalbroker/broker.go` does with `in.MCP`.
- A lost answer stores no live variable, but its name is kept as being removed, before the value is sent.
- Rows are keyed by account, project, host and name, so a machine a project has left still owes its removal.
- The controller's clock sets `SetAt` in its rows, since `heldBy` compares it with starts it recorded.
- `reet agent vars clear` asks for no `--confirm`: the design gives it as the step for somebody in a hurry. The person has
  been told and has not objected.

## Notes for the tasks to come

- **6, before any start uses the lookup:** a worktree with no recorded project follows its source folder, so it could be
  given another project's variables if the first moved. It must give none where it is not certain.
- **6 and 11:** fill `heldBy`, with sessions and VMs. It is always empty now.
- **7:** `session_mode.go` (about lines 377 and 391) and `chat_reattach.go` (74) build a `Create` without `Vars`. Carry
  the project there, or a swap or reattach loses them.
- **6 to 10:** log names only, never a `[]Variable`: `slog` prints the values.
- **10:** `vmegress` must not import `projectvars`, which imports it. Fresh keys come through a callback.
- **Marker tests** for a value with sites need one longer than `reet-marker-7f3a9c21d4`, or no stand-in can be made.
- **12 and 13:** show `message`. Do not poll `GET`, which counts as a write. Keep the doubt visible after a lost
  replacement. Another tab may briefly show a new name as being removed.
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
- `TestTerminalPrivateLaunchStartsTheRecordedAgent` failed once on a loaded machine, then passed every time. Watch it in CI.

## Checks

`mkdocs build --strict` before `scripts/check-docs.py`. Four cores: run Go packages in parts, since a timing test failed
under load. The rest is in `CONTRIBUTING.md` and `AGENTS.md`.
