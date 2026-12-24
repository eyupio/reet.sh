## FOLLOW-LIBRARY-1: A machine can be set to follow your library (24 December 2026)

**Why:** Every new machine starts in Scan only, and nothing let a person choose the mode that installs their library. It
was called Existing sync, was offered only to machines already in it, and could not be chosen again after leaving it. The
rest of reet went on saying that every machine follows the library. This is the
[plan](../../superpowers/plans/2026-12-24-follow-library.md), from the
[design](../../superpowers/specs/2026-12-24-follow-library-design.md).

**What a person gets:**

- **Follow library** in a machine's skill mode, on its Skills tab in Machines, for any machine reet can compare
  with the library (see Limits), and again after leaving it.
- Before it can be saved, the page says how many skills it would add there, and names the ones it would replace or take
  off. The button stays off, with the reason above it, until a recent complete scan has been read.
- The words everywhere else say "machines that follow your library", and what to do when none does. The switch in Write a
  skill now sends a person to Machines, not to Core skills.
- In the Machines list the open machine keeps its place while it is being used, so going down the list after each save
  reaches every machine. It settles when they leave it, or change the search, the status or the sort.

**What changed on the server:**

- `PATCH /api/v2/sync/skills/policy` accepts `legacy`, the stored value of the mode. The value keeps its name, so there is
  no migration. New machines still start as `scan-only`.
- `GET /api/v2/sync/skills/compare` also answers `library`: a `state` (`compared`, `not_reported`, `incomplete`,
  `too_many`, `stale` or `paused`), `reportedAt`, the names under `add`, `replace` and `remove` (each with its reason),
  and how many it would `leave`. It is worked out by `libraryFollow` in `internal/store/store_skill_compare.go`, for the
  four folders the machine's own pass goes through.
- A followed folder that a scan has found since the last report makes that report too old to compare. The connector sends
  no new report while any folder's scan fails, so the folder would otherwise be taken as empty for five minutes.
- A content report with no folders leaves one row that names no folder (agent and project are empty). Without it a
  machine with no skills folder looked as if it had never reported.

**Worth knowing:**

- `machines` on the Skills page counts the machines that follow the library, not all of them. So do "On 3 machines" on a
  skill's row and the question Add all asks.
- A delete promises a backup only when a machine follows the library, so `onMachines` in
  `web/src/lib/skills/skillsPage.ts` is false whenever `health.total` is 0, whatever the state. An Active skill reet has
  no copy of is never `off`: it says how the copy is going.
- **New on a machine** lists only what machines that follow the library reported.
- The words for MCP tools are in `mcp/src/server.ts`. `internal/api/mcp_tools.json` and `docs/cli-reference.md` are
  generated; do not edit them by hand.
- An unreadable copy of an Active skill is listed under Replace, though the machine leaves it alone if its files match.
- `web/src/lib/MachineFleet.svelte` holds the open machine above the ones that were below it (`held.below`), not at a row
  number: rows above it leave on a later poll. When the order changes it also scrolls the open detail back to where it
  was, as the browser follows another row when the open one is moved (on a phone the form jumped off the screen). It does
  not when the person changed the search, status or sort. A repeat click on a row's header is ignored, because the rows
  can move under a double-click.

**Limits:** what the list can't tell a person, as the guide says too, under
[What Follow library does first](../../sync-skills-between-machines.md#what-follow-library-does-first):

- A file, or a folder without a `SKILL.md`, is in no scan. If it has the name of a skill in the library, archived or
  deleted, it is moved to the kept copies without being named.
- A broken link in any skills folder a machine scans, a project's included, stops its report. The state is `incomplete`
  and the mode can't be chosen until the link is mended.
- The connector reports up to 512 skills (`contentobs.MaxSkills`), counted over every folder and project on the machine.
  When that cuts a followed folder short the state is `too_many` and the mode can't be chosen. It is `too_many` too when
  a followed folder holds a skill reet can't read and the limit is reached anywhere on the machine, as the report can't
  show whether that folder was cut short. About 128 Active skills in all four folders are enough, so a machine that
  follows and leaves may not be able to come back from the page. Raising the limit needs a change to the connector, and
  to the server's check of its report.
- A host's VMs take its mode and are not in its list. The page says so.

The delete dialog has limits too:

- `health.total` leaves paused machines out, so with the only machine that follows paused, the dialog doesn't say that its
  copy comes off when it resumes.
- An Archived skill whose files could not be fetched says only "Deleting removes it.", though a machine that has it takes
  it off.

The Machines list, sorted by free space with every machine's number changing at every poll, can still pass a machine over
when going down it.

**Left for later:**

- A skill folder with an invisible character in its name makes the connector refuse its whole report. This is older than
  this change.
- Naming files without a `SKILL.md`, and getting past a broken link, both need a change to the connector.
- On a phone, when a search that hid the open machine is cleared and that machine then fails before its form has been
  touched, the form can still jump. `stay` in `MachineFleet.svelte` compares with `held`, which is empty then.
- "Sync on" stands beside a Scan only machine on Sync. The switch only pauses, so it reads oddly there.

**Checked:** `go vet ./...`; all of `internal/store`, `internal/api`, `internal/scan`, `internal/setup`,
`internal/cliui`, `cmd/...`, `scripts` and `web`; a real server and a real agent going from Scan only to Follow library
and back (`FollowsTheLibrary` in `internal/scan`), and what they answer either side of the 512 limit (170 and 171 skills
in each of three folders); the MCP tests; every web unit test and `svelte-check`; the strict docs build and its link
check. On the built page: `machine-skill-review`, `machines-fleet`, `core-skills`, `machine-import`, `machine-vm-host`,
`write-skill`, `skill-open`, `skill-card`, `skills-new`, `skills-prune`, `first-skills`, `community`, `lists`, `chat`,
`terminal-organisation`, `sync-page`, `add-machine`, `first-machine`, `account-profile`, `session-board`, `navigation`,
`supporting-nav`, `empty-states`, `written-skill-record`, `list-panel`, `machines-search`, `vm-session`, `vm-start` and
`start-agent`. The changed places were looked at 390 px dark and 1440 px light.

**Not checked:** the other browser suites, Safari, Firefox, a real phone, a screen reader, and a machine whose reet is
newer than the server.
