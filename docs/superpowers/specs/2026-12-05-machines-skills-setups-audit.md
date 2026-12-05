# Machines, skills and setups: audit

5 December 2026, code at `61002e2`. Nothing in the repository was changed to produce this.

## What was asked

A deep review of how reet handles machines, skills and setups: gaps, inconsistencies and unfinished parts; how skills
and setups move between machines and the reet instance; how skills are used across sessions and in Factory sessions;
how skills can be changed while work is running. And a coding plan for what was found. The plans are listed at the end.

## How it was done

- Eight passes, one per area, each reading the code of that area in full: the reconcile loop (A), the library and every
  way a skill gets into it (B), setups (C), skills in sessions (D), skills in the Factory (E), machines (F), the four
  surfaces: web, MCP, CLI and docs (G), and what each agent's own client reads from disk (H).
- A finding that a test can show was reproduced with a scratch test kept outside the repository
  (`go test -overlay`). The tables say **ran** for those and **read** for findings traced in the source only.
- Every High finding was re-run or re-read a second time before it was accepted. All of them held.
- One running controller with one enrolled machine was read through its MCP endpoint, read-only (findings L).
- For H, the published package of each agent's client was unpacked and read. Nothing downloaded was run.
- Not done: the web app was not built or run, so what a page shows is taken from its source and from the API answers;
  no macOS or Windows host was used; no controller in single-token mode was run against a real connector.

Severity: **High** means something reet promises does not work, or work is lost or misdirected without a word.
**Medium** means it works but misleads or blocks people in ordinary use. **Low** is an edge case, dead code or stale
text.

Findings keep the id of the pass that found them (A-1, B-3, …). Ids missing from a sequence were reported privately,
as `SECURITY.md` asks: five findings and part of a sixth concern security and are not described here.

## The short answer

| Question | What works | What does not |
| --- | --- | --- |
| Do skills sync between the instance and machines? | Yes, in accounts mode: one library per account, every Active skill is installed on every enrolled machine that allowed it, within about 15 seconds, with a backup of anything replaced. | Not at all in single-token or open mode (A-1). Claude Code gets nothing on a machine where its skills folder does not exist yet, and the page still says "In sync" (A-2). Keeping a skill found on a machine fails for most real names (B-1) and for any name kept once before (A-3). Nothing shows which agents receive skills (A-9). |
| Do setups sync between machines and the instance? | A person can copy one live machine's instruction files and a short list of settings to other machines from the web, with a preview and an undo. A machine can back its setup up to an encrypted local file. | The instance keeps no setup at all: a "profile" is a name and a digest (C-1). A new machine gets no setup, nothing detects drift, the copy needs the source online and a person each time, and the command line restore can wipe fields it does not carry (C-2). |
| Can skills be used across sessions? | A session's picker lists what the machine has; Suggested skills offers short guidance; pins carry a choice to later work. | The picker and the start dialog offer skills the session's agent cannot see (D-1, D-2, D-3). Only guidance under 1,500 bytes can be added (D-7). Nothing but account-wide pins carries from one session to the next (D-14), and one dead pin blocks every pin change (D-8). |
| Can Factory sessions use skills? | A stage can carry up to two skills as text in its opening prompt, from a pin, a tag, the crew's Verify skills, a pathway, a template or a choice on the page. | The page does not show what a stage really holds (E-1). The prompt can silently lose a skill's end and the whole brief (E-2). A skill over 12,000 bytes or with supporting files cannot be used at all, and the copy installed on the machine is never referred to (E-3). |
| Can skills be changed while work is running? | A library change reaches the machine's folders within seconds. Claude Code, Codex and Cline pick up a changed folder while they run. | reet never tells a session that a skill changed or whether the agent must be restarted (D-12, A-10); OpenCode reads skills only at start. A session or stage that already holds a skill can never take its new version (D-4, E-5). A stage's guidance is frozen when attached; the first stage and the stage in hand cannot be changed (E-4); a running worker cannot be given a skill in a way that is recorded (E-10). |

## How it works today

**Library to machines.** One library per account. A library item is Active or Archived and points at one revision of
its files. The controller builds the list of skills each machine should have; the connector (`reet agent`) polls every
5 seconds, downloads what it lacks, and makes four home folders match: `~/.agents/skills` (its own copy, the only folder
reet creates), `~/.claude/skills` (its own copy), `~/.cursor/skills` and `~/.config/opencode/skills` (links to the
shared copy). A status change waits 10 seconds first. Anything replaced or removed goes to a backup folder for 30 days.
A skill found on a machine that the library does not know shows under "New on a machine" with Keep and Archive. The
person must have run `reet agent allow-apply on` on the machine. Nothing is pushed; pages refresh every 15 seconds.

**Setups.** Two systems that share a package and nothing else. On the command line, `reet setup backup` writes a
passphrase-encrypted snapshot of allowlisted settings, MCP declarations and instruction files to that machine, and
`restore` writes one back; a "profile" names snapshots, and only the profile's name and digests are pushed to the
controller. On the web, "Copy to other machines" reads instruction files and a narrower list of settings from one
online machine, shows a plan per target, applies it one machine at a time and can undo it; the text lives in the
controller's memory for 15 minutes and in a table until the copy settles.

**Skills in a session.** Three ways: the start dialog's "Use a skill" (writes "use the X skill" into the opening
prompt), the session's Skills picker (inserts the same sentence for a skill the machine reports), and Suggested skills
(sends the skill's text itself, up to 1,500 bytes). An agent can also call `reet_recommend_skills` and
`reet_load_skill` over MCP if the person connected that agent to reet by hand.

**Skills in the Factory.** A stage stores the full text of up to two skills (6,000 bytes together). The text is fixed
when it is attached and pasted into the stage's opening prompt, which is capped at 8,000 bytes. Nothing is installed
for a stage and the machine's skill folders are never consulted.

**Machines.** A machine is an enrolment row, inventory rows per agent folder, permanent name aliases, and terminal
state keyed by the enrolment id. The connector keeps a control connection to the controller, over which sessions,
chats, setup copies and software installs run.

## What each agent reads, and what reet writes

From the agents' published clients (H) and reet's reconcile and launch code (A, F). Versions read: Claude Code 2.1.337,
Codex 0.174.0, OpenCode 1.19.6, Cline CLI 3.0.76, Copilot CLI 1.0.121, Pi 1.8.0, Antigravity 1.5.0 and 1.5.25, Cursor
CLI 2026.12.04. "Reloads" is whether a running agent notices a changed skills folder.

| Agent | Reads from home | reet writes | A same-name copy elsewhere | Reloads while running | Started by reet | Chat | Setup copy |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Claude Code | `~/.claude/skills` only. Never `~/.agents/skills`. Skips a folder named `synced`. | `~/.claude/skills`, only if it exists | two real copies are two skills | yes | yes | yes, with its adapter | yes |
| Codex | `~/.codex/skills` and `~/.agents/skills` | shared folder only | both listed, and the plain `$name` mention stops resolving | yes, within about 10 s | yes | yes, with its adapter | yes |
| OpenCode | `~/.claude/skills`, `~/.agents/skills`, `~/.config/opencode/skills`. In a chat reet starts, only the last. | link in `~/.config/opencode/skills`, only if it exists | one shown, two warnings per skill at each start; which copy wins is not fixed | no, start only | yes | yes | yes |
| Cline | `~/.cline/skills` and `~/.agents/skills` | shared folder only | the shared folder wins | yes | yes | yes | no |
| Copilot CLI | `~/.copilot/skills` and `~/.agents/skills`; not the shared folder when started with `COPILOT_HOME` or `--config-dir` | shared folder only | one per name; order not confirmed | on `/skills reload` | yes | no | no |
| Antigravity | `~/.gemini/config/skills`; `~/.agents/skills` only from 1.5.16, and reet accepts 1.5.0 | shared folder only | its own folder wins, silently | on `/skills reload` | yes | yes | no |
| Pi | `~/.pi/agent/skills` and `~/.agents/skills` | shared folder only | its own folder wins, with a warning | on `/reload` | no (switched off) | no | yes |
| Cursor CLI | `~/.cursor/skills`, `~/.agents/skills`, and by default `~/.claude/skills` and `~/.codex/skills` | link in `~/.cursor/skills`, only if it exists | collapsed to one; reet's link wins | yes | no (switched off) | no | local snapshot only |

What follows from the table:

- The shared folder serves every agent except Claude Code, which is the one agent whose own folder reet does not create
  (A-2). No new folder needs writing beyond that and the OpenCode link.
- In a chat reet starts, OpenCode sees the library only through reet's link, so that link is load-bearing (D-2); with a
  custom `XDG_CONFIG_HOME` such a chat sees no library skill at all.
- An Antigravity older than 1.5.16 does not see the library, and reet counts the machine as in sync.
- A stale copy in an agent's own folder can double the library skill (Codex) or win over it (Pi, Antigravity). reet
  scans the Codex folder and says nothing (L-4), and does not scan the other two.
- Whether a running session sees a changed skill depends on the agent, and reet says nothing about it (D-12).

## Findings

### 1. Skills reaching machines (plan A)

**A-1 High (ran). In single-token or open mode no machine can install any skill.** The poll hands the machine its
list, and every download answers 403: the revision route sits behind a check written for browsers,
`validAccount := s.authMode == AuthAccounts && s.uid(r) > 0` (`internal/api/private_skills.go:16-37`, route at `:49`,
download at `internal/scan/reconcile_agent.go:87-98`). Keep and "Use this version" fail the same way. Both modes are
documented as supported (`README.md:156-157`) and no sync doc says accounts mode is needed. The only test of these
modes asserts the refusal. Also found as G-1.

**A-2 High (ran). A machine whose Claude Code has no `~/.claude/skills` folder yet gets no Claude skills and reads
"In sync".** Only the shared folder is created (`internal/scan/reconcile.go:110-117`); a machine's state is "ok" when
one folder has the skill (`internal/store/store_skill_reports.go:687-714`). Claude Code reads only its own folder. The
same holds for the Cursor and OpenCode folders, and reet's own OpenCode chats read only that folder (D-2).

**A-3 High (ran). A name that was once kept from a machine can never be kept again.** The second Keep stays "copying"
for ever: `RequestSkillCaptureFor` counts an old `completed` request for `local/<name>` as still active and returns
without queuing (`internal/store/store_skill_content.go:320-326`). Deleting the skill does not clear the old request.

| Id | Sev | What happens | Where | How checked |
| --- | --- | --- | --- | --- |
| A-4 | Medium | An edited copy is replaced within 5 s on every pass, with no settle time. A skill that writes into its own folder is backed up and replaced on every pass. | `internal/scan/reconcile.go:357-467` | ran |
| A-5 | Medium | File requests have a lifetime cap and are never pruned: after 128 rows "Use this version" is refused, after 1,024 Keep silently stops. | `internal/store/store_remote_import.go:225-235` | read twice |
| A-7 | Medium | Two enrolments on one home folder undo each other for ever, one backup per turn. | `internal/scan/agent.go:108-126,464` | ran |
| A-8 | Medium | A copy reet cannot read (a link inside it, over 256 files, over 8 MiB) is replaced and cannot be adopted; Keep of it fails with no reason given. | `internal/skillbundle/manifest.go:21-30,271`, `internal/scan/reconcile.go:427-437` | read |
| A-9 | Medium | Nothing shows which agents on a machine receive skills. | `internal/scan/reconcile.go:25`, `internal/api/terminal_skills.go:117-135` | read |
| A-10 | Medium | An update is not atomic on disk, a running session is not told, and every update leaves a full backup of the unedited old revision. | `internal/scan/reconcile.go:398-459` | read |
| L-3 | Medium | Byte-level evidence of what is on a machine exists for the first folder only: 8 MiB is reserved per skill and given back only on success, and a linked skill folder (reet's own layout for Cursor and OpenCode) fails and burns it. On the live machine three of four folders read "incomplete". | `internal/scan/content_observations.go:88-160`, `internal/skillbundle/manifest.go:119-121` | live, then read |
| L-4 | Medium | An unmanaged second copy of a library skill in `~/.codex/skills` breaks Codex's `$name` mention; reet scans that folder and says nothing. | `internal/scan/scan.go:43-54`, `internal/scan/reconcile_roots.go:30` | live, then read |
| H-1 | Low | A library skill named `synced` is written to `~/.claude/skills/synced` and never loaded: Claude Code reserves that name. | agent client | read |
| H-2 | Medium | An Antigravity older than 1.5.16 never reads the shared folder, reet accepts 1.5.0, and the machine reads "In sync". | `internal/acpagent/antigravity.go:17`, agent client | read |
| H-3 | Low | A same-name copy in `~/.pi/agent/skills` or `~/.gemini/config/skills` wins over the library copy; reet scans neither folder, nor `~/.copilot/skills`. | `internal/scan/scan.go:43-54`, agent clients | read |
| H-4 | Low | A chat reet starts in OpenCode on a machine with a custom `XDG_CONFIG_HOME` gets no library skills. | `internal/acpagent/opencode.go:84-97`, `internal/scan/reconcile_roots.go` | read, not run |
| A-11 | Low | While a machine answers file requests it neither polls nor reconciles. | `internal/scan/agent.go:690-693` | read twice |
| A-12 | Low | "A deleted skill that reappears is treated as new" holds only once every machine has confirmed, which can take 30 days. | `internal/store/store_skill_reports.go:327-364` | read |
| A-13 | Low | The controller compares names by lower case only; the connector also normalises Unicode, and refuses a list that then holds a name twice. | `internal/store/store_skill_desired.go:42-102`, `internal/scan/reconcile.go:127-178` | read |
| A-14 | Low | Demoting the account that enrolled a machine to viewer cuts the machine off, and the machine blames its token. | `internal/api/sync_control.go:19-31`, `internal/scan/agent_status.go:81` | read |
| A-15 | Low | `reet agent restore NAME` always refuses for an edited Active skill, and the doc does not say so. | `internal/scan/backups.go:685` | read |
| A-17 | Low | Skills cut from an oversized report read "installing" for ever; every 5 s pass hashes every copy again. | `internal/scan/reconcile_agent.go:372-418` | ran in part |
| A-18 | Low | No test covers: the loop in single-token or open mode, a home without an agent's folder, a second Keep, the request cap, two enrolments on one home, Unicode names, a cut report, a demoted account. | `internal/scan/reconcile_test.go` and neighbours | read |

How long a change takes to reach a machine (nothing is pushed and no time is shown):

| Change | Before the machine acts | Then shown |
| --- | --- | --- |
| New skill or new content | next poll, up to 5 s, plus the download | up to 15 s |
| Archive, restore, delete | 10 s grace plus up to 5 s | up to 15 s |
| Machine offline | on its next poll; "Offline" after 5 minutes | |
| Failed install | retried after 5 s, doubling to 5 minutes; Retry ends the wait | |
| Paused, or `allow-apply` off | never, until switched back | "Paused by you" or blocked |

### 2. The library and the ways into it (plan B)

**B-1 High (ran twice on the store side, read on the connector side). Keep or Archive of a skill found on a machine never
lands unless its name meets the rule for public pages.** The connector marks a skill valid with
`store.ValidateHostedSkill` (lower case and hyphens, up to 64, and the `name` in `SKILL.md` exactly equal to the
folder; `internal/scan/remote_import.go:159-166`), and an invalid one is never approved
(`internal/skillimport/remote.go:64-67`). After three tries the item reads "did not send its files". The controller
itself accepts looser names for the same capture.

**B-2 High (ran twice). The JSON "personal library backup" restores Archived skills as Active and carries no content.**
`RestoreSnapshotFor` never reads the status and writes shelf rows only (`internal/store/store_users.go:1246-1380`), so
a restore makes every archived skill Active again, and it goes to every machine as soon as its content is next copied. Written skills, version history, private
content and lists are not in the file, while the page says "Take your library with you"
(`web/src/lib/Tools.svelte:124-129`). Restoring a personal backup copy goes through the same function
(`internal/backup/service.go:1409`) and loses the Archived status the same way.

**B-3 High (ran twice on the store side). A reviewed machine import makes an Active skill that goes to every machine, while its dialog
and docs say it only saves a private copy.** `recordLibraryPrivateRevision` creates the item Active
(`internal/store/store_canonical_library.go:236-242`); the dialog says "Saved privately in reet."
(`web/src/lib/MachineSkillImports.svelte:28,126`) and the docs say the command "never installs".

| Id | Sev | What happens | Where | How checked |
| --- | --- | --- | --- | --- |
| L-2 | Medium | A skill reet installed is reported back by the machine's scan as a separate `local/<name>` row, so the library item shows 0 machines and the duplicates tool lists reet's own installs. On the live controller every hosted skill showed 0 machines and 18 false duplicate groups. | `internal/api/skill_import.go:85-175` | live, then read |
| B-4 | Medium | One file reet will not copy (`.env`, `settings.json`, a key file and others) stops the whole skill, with no reason on the Skills page and no way to leave the file out. | `internal/skillimport/selection.go:60-81`, `internal/skillfetch/fetch.go:120-134` | read |
| B-5 | Medium | A library skill whose name is not lower case and hyphens, or whose `SKILL.md` names it loosely, cannot be edited. | `internal/store/store_private_skills.go:144-189` | ran |
| B-6 | Medium | Renaming a written skill drops its version history and, until the library is next listed, tells machines to install the new folder with the old content. | `internal/store/store_hosted.go:433-514` | ran |
| B-7 | Medium | The worker that copies content runs only when kicked, and five ways in do not kick it; there is no start-up or timed run. | `internal/api/skill_copies.go:200`, `internal/api/skill_import.go:176-368`, `internal/api/export.go:322-337` | read |
| B-8 | Medium | Executable bits are lost whenever a skill passes through a public page. | `internal/store/store_hosted_sync.go:24-35`, `internal/skillfetch/fetch.go:499` | read |
| B-9 | Medium | A skill added from another person's page on the same reet never gets "Update from original". | `internal/api/skill_copies.go:428-432` | read |
| B-10 | Medium | Size limits depend on the way in: 256 files and 8 MiB for a private copy, 100 files and 2 MiB for a public page. | `internal/store/store_private_skills.go:20-24`, `internal/store/store_hosted.go:157-176` | read |
| B-11 | Medium | Nothing moves a library with its content between two instances or accounts: lists carry names and addresses only. | `internal/store/store_lists.go:601-654`, `internal/api/list_import.go:261-295` | read |
| B-14 | Low | `reet_find_duplicates` reports rows that are already one library item, and its hint names a tool that does not exist. | `internal/store/store_tidy.go:529-609` | read |
| B-15 | Low | A restore folds two different upstream skills of one name into one item; the ordinary add refuses the second. | `internal/store/store_users.go:1267-1380` | ran |
| B-16 | Low | A built-in skill cannot be added to the library from its own page on the instance. | `internal/api/hosted.go:514-523` | read |
| B-17 | Low | `/library` is a second, thinner status page beside Skills, and its status change leaves no Activity record (G-8, ran). | `web/src/lib/Library.svelte`, `internal/api/canonical_library.go:105-118` | ran |
| B-19 | Low | No test covers: Keep of a loosely named skill, restore of an archived skill, the status a machine import lands in, a rename's history. | `internal/store` tests | read |

### 3. Setups (plan C)

**C-1 High (read twice). No setup is ever kept on the controller.** A pushed profile is a name, revision ids and
digests (`internal/api/setup_profiles.go:56-83`); the page itself says "The synced profile is metadata, not the
encrypted snapshot". A fleet copy's text is deleted when the copy settles
(`internal/store/store_setup_batches.go:494-533`). So a machine that enrols later gets skills and no setup, nothing
compares machines with a setup afterwards, and every reuse needs the source machine online and a person at the page.
The product's own words promise more: "sync skills and setups … bring an empty machine up to speed with one command"
(`README.md:41`), "your agents, skills and setups go with you" (`web/src/lib/SignUp.svelte:54`).

**C-2 High (ran). `reet setup restore --on-conflict replace` writes a file that holds only the snapshot's fields.**
Every machine in use already has the files, so every action is a conflict; `skip` restores nothing and `replace` drops
everything the snapshot does not carry (`internal/setup/restore_apply.go:467-503`; only the fleet copy merges,
`internal/setup/fleet.go:328`). On `~/.claude.json` that removes the sign-in and every project entry. A rollback copy
exists, so it can be undone, but the flag help says only "replaces it".

| Id | Sev | What happens | Where | How checked |
| --- | --- | --- | --- | --- |
| C-5 | Medium | The path the Setups page recommends first cannot be finished on another machine: the wizard never uploads the snapshot and no command uploads an existing one. | `internal/setup/wizard.go:100`, `internal/setup/cli.go:160,217-222` | read |
| C-6 | Medium | Coverage differs by mechanism: snapshots know five agents, the fleet copy four, both Linux and macOS only; Cline, Antigravity and Copilot are covered by neither. | `internal/setup/adapters.go:26-66`, `internal/terminalproto/setup.go:109-115` | read |
| C-7 | Medium | The library types `portable_settings` and `agent_definition` are storage only: stored and listed, never delivered, with a wider field list than the fleet copy allows. | `internal/store/store_library_content.go:29-78` | read |
| C-8 | Medium | A fleet copy is all or nothing: no choice of agent or file, and one long instruction file blocks every copy from that machine (60 KB for the whole read). | `internal/api/setup_fleet.go:455`, `internal/terminalproto/setup.go:46-51` | read |
| C-9 | Medium | MCP servers restored from a snapshot can come back without their address, or switched on when they were off: `url` is left out by default and `enabled` and `disabled_tools` are never carried. | `internal/setup/policy.go:170-196` | read |
| C-10 | Medium | "Every copy can be undone" holds only in the browser that ran it, until "Start another copy". A machine skipped after a lost connection may have been changed with no undo offered. | `web/src/lib/FleetSetup.svelte:50-108,253-254`, `internal/setuprun/run.go:293-304` | read |
| C-11 | Medium | No MCP tool covers setups, so an agent can neither see nor move one. | `internal/api/mcp_access.go:31-89` | read |
| C-12 | Low | A fleet merge rewrites the whole target file: key order and comments go, also for fields the copy does not touch. | `internal/setup/restore_apply.go:474-498` | ran |
| C-13 | Low | A machine that keeps OpenCode settings in `opencode.jsonc` gets a second file `opencode.json` beside it. | `internal/setup/fleet.go:258` | ran |
| C-14 | Low | A source whose config is a link or does not parse is read as having less, or nothing, with no word about the file left out. | `internal/setup/fleet.go:131-149` | read |
| C-15 | Low | The command line and `docs/setup-discovery.md` still say backup, restore and rollback do not exist. | `internal/setup/components.go:68`, `internal/setup/discovery.go:119` | read |
| C-16 | Low | An undo that fails part-way is reported as "Nothing was changed", and cannot be tried again from the web. | `internal/setup/rollback.go:165-197`, `internal/api/setup_fleet.go:189` | read |
| C-17 | Low | Journals and rollback copies, which hold the whole previous file, are never removed from a machine. | `internal/setup/prune.go:45` | read |

Every setup mechanism and its state:

| Mechanism | Carries | Stored | Started from | State |
| --- | --- | --- | --- | --- |
| Local snapshot | Allowlisted settings, MCP declarations, instruction files, Codex memory | Encrypted file on that machine; the person's own bucket with `--s3` | command line | finished |
| Restore, verify, rollback | Writes a snapshot to this machine | Journal and `.bak` copies on that machine | command line | finished; no merge (C-2) |
| Profile on the controller | Name, revisions, digests, exclusions | `setup_profiles` | command line push and pull; web list, rename, delete | metadata only (C-1) |
| Fleet setup copy | Global instruction files and a narrower settings list, four agents | Controller memory 15 minutes; a table until the copy settles | web only | finished; needs a live source each time |
| Library types for settings and agent definitions | One settings file or one agent definition | Private bundle storage | raw API only | stub (C-7) |

### 4. Skills in sessions (plan D)

**D-1 High (read twice; agent side confirmed by H). The session picker lists shared-folder skills as "On this
machine" for Claude Code, which does not read that folder.** `isNative := agent == tool || agent == "agents"`
(`internal/api/terminal_skills.go:135`) treats the shared folder as native to every agent. On a machine where reet did
not write `~/.claude/skills` (A-2), the picker inserts "Use the X skill" for a skill Claude Code cannot see.

**D-2 High (read twice). A structured OpenCode chat is started with external skills off, and its picker offers them
anyway.** reet starts every OpenCode chat with `OPENCODE_DISABLE_EXTERNAL_SKILLS=1`
(`internal/acpagent/opencode.go:84-97`), so the agent sees a library skill only through `~/.config/opencode/skills`,
which reet writes only if it already existed. The picker handler passes the tool and not whether the session is a chat
(`internal/api/terminal_skills.go:259,280`). Swapping the same session to its terminal makes the skills work; swapping
back stops them.

**D-3 High (read twice). "Use a skill" in the start dialog and `{{skill:}}` tokens name any library skill, with no
check that the chosen machine or agent has it.** The picker lists the whole library, archived aside
(`web/src/lib/home/SkillPromptPicker.svelte:56-60`), on the stated assumption that "reet's copy is on every machine"
(`web/src/lib/install.ts:89-96`). It also leaves out skills written and never published (B-12).

**D-4 High (ran). After a skill's guidance changes, a session that already added it can never add the new version.**
Inspect returns the stored record with the old revision (`internal/api/skill_buddy.go:281-292`), the page sends that
revision back, and the server answers 409 "This skill changed. Review its current guidance before choosing it."
(`:356-366`), every time. The same loop exists for a Factory stage (E-5).

| Id | Sev | What happens | Where | How checked |
| --- | --- | --- | --- | --- |
| D-5 | Medium | The picker gives no sign of Active skills that have not reached the session's machine, and no way to get them there. | `internal/api/terminal_skills.go:158-184,263-266` | read |
| D-6 | Medium | A published doc still describes an Install flow in the picker that was removed; its route and client function have no caller. | `docs/terminal-workspace.md:354-430`, `internal/api/terminal_skills_install.go` | read |
| D-7 | Medium | In a session only guidance up to 1,500 bytes can be added; a longer skill gets a hint that is wrong in a terminal, and supporting files never travel. | `internal/api/skill_buddy.go:149-150,363-365` | read |
| D-8 | Medium | One archived or deleted pinned skill blocks every later change to pins, with "A pinned skill must be an Active skill in your library." | `internal/api/skill_preferences.go:42-48` | ran |
| D-9 | Medium | Stage pins never apply in a chat, and twelve selector values the page offers can never match in a session. | `internal/skillbuddy/resolve.go:18-52`, `internal/skillbuddy/taxonomy.go:107-114` | ran |
| D-10 | Medium | One matching library skill hides every system suggestion, and the list left can be one where nothing can be added. | `internal/skillbuddy/resolve.go:124-156` | ran |
| D-11 | Medium | Desk panes have no Suggested skills, and in a terminal suggestions are matched on the session title alone. | `web/src/lib/desks/DeskToolbar.svelte:45`, `web/src/lib/terminal/TerminalPane.svelte:682` | read |
| D-12 | Medium | Changing the library while a session runs gives the session no signal, and reet never says whether the agent must be restarted. | `internal/api/terminal_skills.go:250-281` | read |
| D-13 | Medium | Use of a skill is recorded only for the Suggested skills panel, so Skill insights misses the picker, the start dialog and MCP loads. | `internal/api/skill_buddy.go:238,340-422` | read |
| D-14 | Medium | Nothing about skills carries from one session to the next except account-wide pins: no project, folder or agent default. | `internal/api/session_backlog.go:76-93` | read |
| D-15 | Low | System skills admin: a custom skill cannot be deleted on the page, an override hides later defaults, a disabled skill gives a misleading sentence. | `internal/api/skill_buddy_admin.go:25-49,129-137` | read |
| D-16 | Low | A deleted skill whose files are still on the machine is still offered as native. | `internal/api/terminal_skills.go:285-293` | ran |
| D-17 | Low | In a terminal the panel says "Added to your message" and records it even when nothing was inserted. | `web/src/lib/terminal/TerminalPane.svelte:166-169,682` | read |
| D-18 | Low | Suggestions are skewed by guidance already in the draft and by the verb "go". | `internal/skillbuddy/recommend.go:74` | ran |
| D-19 | Low | The slash-command check can never match, so a skill the agent announces as a command is listed twice. | `internal/api/terminal_skills.go:48-62` | read |
| D-20 | Low | "Built-in" means two different sets, and 14 of the 15 skills reet ships are listed nowhere. | `internal/api/builtin_skills.go`, `internal/skillbuddy/defaults.json` | read |
| D-21 | Low | reet gives a session no MCP tools of its own (`"mcpServers": []`), so "agents can call `reet_load_skill`" holds only where the person set it up by hand. Also E-11. | `internal/acpagent/spec.go:196` | read |
| D-22 | Low | No test covers: a revision change after a draft, a pin save with a dead pin, selectors a chat cannot reach, what each agent really loads. | `internal/api/*_test.go` | read |

### 5. Skills in the Factory (plan E)

**E-1 High (ran). Skills attached automatically at approval are in the worker's prompt, but the Factory page shows
them as suggestions, cannot remove them, and never records "Opening prompt prepared".** Receipts are written only when
a pathway was used (`recordPathwaySkills`, `internal/api/gaffer_templates.go:155-159`), and the page reads receipts,
never the stage. MCP reads the stage and tells the truth.

**E-2 High (ran). A stage's opening prompt can lose the end of its guidance and the whole brief, and the receipt
still says "prepared".** Guidance is appended to the text that gets clipped (`internal/gaffer/outcome_runs.go:408-450`).
With two skills at the 6,000-byte limit, a 1,500-byte handover drops the brief and a 4,000-byte handover also cuts the
second skill mid-sentence. Nobody is told.

**E-3 High (read twice; matches the live controller). A stage can only be given a small `SKILL.md` as text.** Over
12,000 bytes a skill cannot be loaded at all (`internal/api/skill_buddy.go:187-195`); between 6,000 and 12,000 it loads
and every stage refuses it; supporting files never travel. The refusal says "Use its installed version", but a stage
has no way to ask for an installed skill and no Factory code looks at what the machine has. On the live controller a
favourite personal skill could not be given to any stage.

| Id | Sev | What happens | Where | How checked |
| --- | --- | --- | --- | --- |
| E-4 | Medium | The first stage and the stage in hand can never have their skills changed, though agent, model and effort can for the next start. The web shows no stage's skills before approval. | `internal/api/skill_buddy.go:85,385-391` | read |
| E-5 | Medium | After a send back, the page has no Remove for a "prepared" skill; if the skill changed since, it can be neither replaced nor removed on the web. | `web/src/lib/SkillBuddy.svelte:76` | ran |
| E-6 | Medium | A pin or tag for the verify stage reaches no stage, unless the plan lists verify and the crew has no Verify skills. | `internal/api/skill_buddy_factory.go:17-29` | ran |
| E-7 | Medium | A template holds each skill at one revision with no way to move to the current one, so any edit of a skill leaves "Start without these skills". | `internal/gaffer/templates.go:463-482,549-560` | read |
| E-8 | Medium | Stage choices, pathways, templates, pins and the crew's Verify skills each follow a different rule for when the text is fixed and what a missing skill does. Template launches and stages added later get no pins. | `internal/gaffer/pathways.go:174-206`, `internal/api/gaffer_templates.go:176-206` | read |
| E-9 | Medium | A pinned or tagged skill that does not fit is dropped without a word, and the page then offers a choice it will refuse. Pinning a skill over 12,000 bytes says it is not Active. | `internal/api/skill_buddy_factory.go:65-80` | ran |
| E-10 | Medium | There is no skill-aware way to give a running worker a skill; what is sent by hand is not recorded on the stage and is lost when the stage starts again. | `internal/gaffer/outcome_manage.go:940-963` | read |
| E-11 | Medium | A Factory worker cannot look up or load a skill by itself: reet gives its session no MCP server. | `internal/acpagent/spec.go:194-197` | read |
| E-12 | Medium | Switching a system skill off, or archiving a personal one, does not reach stages that already hold a copy, and nothing on the stage says so. | `internal/gaffer/outcome_runs.go:408-410` | read |
| E-13 | Medium | Web and MCP do not offer the same Factory skill actions and neither offers them all; pathways and templates cannot be exported or shared. | table below | read |
| E-14 | Low | Gaffer's tool settings offer two tools Gaffer is always refused. | `internal/api/gaffer_tools.go:47-99` | ran |
| E-15 | Low | Pathway and pin problems show raw ids and a raw storage error. | `internal/gaffer/pathways.go:190-193` | ran |
| E-16 | Low | The stages a system skill is set for are advice only. | `internal/api/skill_buddy.go:170-173` | read |
| E-17 | Low | No "prepared" when a launch is asked again after a lost reply; receipts expire after 90 days while the stage keeps its guidance. | `internal/api/gaffer_outcomes.go:855-862` | read |
| E-18 | Low | No test covers: a full guidance budget with a long handover, receipts after an ordinary start, the resolver order through a create. | `internal/gaffer/skill_buddy_test.go` | read |

What each runtime action does to a stage's skills:

| Action | Stage in hand | Later stages | Can skills change afterwards |
| --- | --- | --- | --- |
| Approve, add pipelines | fixed at once | fixed, open to change | later stages only |
| Retry | same frozen text, new session | unchanged | later stages only |
| Send back to stage X | X keeps its text and starts again | keep theirs, back to pending | stages after X; X itself no |
| Worker replaced on a usage limit | same text plus a line about the hand-over | unchanged | later stages only |
| Add a stage | | the new stage has no skills, pins included | yes, by hand |
| Tell the worker | free text, not recorded as a skill | unchanged | |
| Skill edited, archived or switched off meanwhile | frozen copy still used | frozen copy still used | no notice (E-12) |

Web and MCP for Factory skill actions:

| Action | Web | MCP |
| --- | --- | --- |
| See what a stage really holds | no | yes |
| See each stage's skills before approving | no | yes |
| Give or remove a skill on a later stage | yes | yes |
| Same for one part of a split stage, or on a YOLO outcome | yes | no |
| Same on the first stage or the stage in hand | no | no |
| Pin a skill, set the crew's Verify skills, edit a pathway, anything about templates | yes | no |
| Export, import or share a pathway or template | no | no |
| Give a running worker a skill | no | no |

### 6. Machines (plan F)

**F-1 High (ran twice). Four chat features the controller advertises never reach the connector's dispatcher.** The
controller lists `acp-tool-details-v1`, `acp-model-catalogue-v1`, `acp-usage-v1` and `acp-background-v1`
(`internal/api/private_control.go:20`); the connector rebuilds the list for its dispatcher from booleans that have no
entry for any of the four (`internal/agenthealth/agent.go:1100-1375`), and the dispatcher reads only that list
(`internal/terminalagent/conn.go:99-113`). So on every real connection tool rows lose their command, path and diff, no
token usage is sent for chats, a model list over 16 is cut, and the background count is always 0. Unit tests pass
because they hand the dispatcher a list directly. Not seen on a live deployment.

**F-2 High (ran twice). Enrolling with a code under a name that is another machine's name or alias takes that machine
over.** The name is resolved through aliases and the existing row gets the new secret
(`internal/store/store_enrol.go:75-87`): same id, the real machine locked out, its sessions list, projects and desks
inherited. Aliases are never deleted, so any name once merged into a machine is that machine's name for ever. The
token and session path refuses the same case.

**F-3 High (ran; also G-4). The MCP tool `reet_forget_machine` says it deletes scan reports; it also ends the
enrolment and deletes the machine's sessions, and its dry run lists reports only.** An agent tidying duplicates can
take a live machine off the account. It also cannot remove an enrolled machine that never scanned.

| Id | Sev | What happens | Where | How checked |
| --- | --- | --- | --- | --- |
| L-1 | Medium | On the live controller 27 of 32 inventory rows were stale `reet-server` rows, one per container restart: the server's own row is keyed by the container hostname and pruning is off unless a setting is given. | `internal/store/store_tidy.go:115-140`, `internal/store/store_sync.go:55-68` | live, then read |
| F-5 | Medium | Removing a machine says its sessions end; the agents keep running on the machine, their worktrees and transcripts are orphaned, and enrolling again gives a new id so projects stay unlinked. | `internal/store/store_sync_control.go:304-317`, `internal/store/store_enrol.go:79-82` | ran |
| F-6 | Medium | `reet scan --env NAME --reconcile` with a personal token renames and merges another enrolled machine when two machines share an OS hostname. There is no unmerge. | `internal/scan/report.go:128-170`, `internal/store/store_machines.go:54-169` | ran |
| F-7 | Medium | A changed OS hostname leaves the connector reporting "locked"; restart, `enroll` and `enroll --again` all fail; only deleting `agent.json` by hand recovers. | `internal/scan/agent.go:120-124`, `internal/scan/agent_enrol_again.go:22` | ran |
| F-9 | Medium | The one-paste install stops at skill sync. Terminal access, agent clients, the Claude and Codex chat adapters and sign-ins are manual on every machine, and the Add a machine dialog does not say what is left. | `scripts/install.sh:164-173`, `web/src/lib/AddMachineDialog.svelte` | read |
| F-10 | Medium | Agent support is written down in some thirty separate lists that disagree: Factory over MCP leaves Antigravity out, setup copy covers an agent that cannot be started and none of three that can, "waiting for you" exists for three agents. | `internal/terminalproto/acp_agents.go:163-175`, `mcp/src/server.ts:153,180` and the lists in the machines report | read |
| F-11 | Low | "Online" is computed four ways (90 s, 5 minutes, a live connection, 14 days), so one machine can be online on Sync and offline on Machines. | `web/src/lib/MachineFleet.svelte:191,198`, `internal/store/store_sync_machines.go:98` | read |
| F-13 | Low | Machine tools over MCP are split by key and by confirm style, and cannot read aliases, sync state or which agents a machine can run. | `internal/api/mcp_machines.go:33-34`, `internal/api/mcp_server.go:350-374` | read |
| F-14 | Low | Stale machine docs: `docs/add-machine-in-context.md` describes machine tokens and "no pairing codes"; two docs repeat that removal ends sessions. | `docs/add-machine-in-context.md:13-43` | read |
| F-15 | Low | Two scans as `Laptop` and `laptop` make two cards; "Forget install location" on a connected machine comes back within a minute. | `internal/store/store_sync.go:251-268` | ran |

A new machine, step by step ("up to speed with one command"):

| Step | From the controller? |
| --- | --- |
| Install, enrol, allow, start the sync service | one paste on the machine, by design |
| Skills arrive | yes, automatic |
| Terminal access | no: a second, interactive command, not offered by the Add a machine dialog |
| Agent clients | OpenCode on Linux amd64 only; everything else by hand |
| Chat adapters for Claude Code and Codex | no |
| Sign-ins | no, read only |
| Setup | a copy from another machine that is online, one target at a time |
| Projects | yes, one by one, keyed by the enrolment id |

Windows: nothing works, and the docs say so consistently.

### 7. Web, MCP, command line and docs (plan G)

| Id | Sev | What happens | Where | How checked |
| --- | --- | --- | --- | --- |
| G-3 | Medium | The Library page, History and Put back, "Import a machine skill…" and "Copy to other machines" are shown outside accounts mode and always fail there, with a Try again that can never work. | `web/src/App.svelte:190,831-835` | ran |
| G-5 | Medium | Over MCP an agent can cause installs and cannot check them: no tool reads whether a skill reached each machine, retries or pauses a machine, keeps or archives a new skill, or changes a skill's text. Duplicates, bulk update by filter and tag rename exist only over MCP. | `internal/api/mcp_access.go:31-89` | read |
| G-6 | Medium | Hosted `reet_update_list` and `reet_remove_list_skill` return the whole list where the npm bridge returns three fields; on a large list the reply passes 25,000 characters and the call reports an error for a change that applied. | `internal/api/mcp_server.go:559-561` | ran twice |
| G-7 | Medium | Public docs still promise the retired plan, preview and approve flow, and tools that no longer exist. | `docs/index.md:90`, `docs/quick-start.md:89`, `docs/self-host-mcp-server.md:58-59,109`, `docs/mcp.md:430-438`, `docs/environment-sync.md:35-88` | read |
| A-6 | Medium | The consent a person gives on the machine still describes approving plans; what it allows now is unattended install and removal. | `internal/scan/agent_apply.go:18,40,42`, `internal/scan/agent.go:272,412` | read |
| G-9 | Low | Six old shelf routes have no caller, among them two that delete library skills; `POST /api/v2/sync/jobs` can only fail; one MCP allowlist entry has no tool. | `internal/api/api.go:351-358` | read |
| A-16 | Low | Remnants of the retired engine are still wired: a `scan` job branch, a write-only `keep_synced`, empty `runs` and `targets`. | `internal/store/store_sync_jobs.go:122-135` | read |
| G-10, B-13 | Low | Shelf-stage fields and controls survive in replies, exports and bulk actions the docs call replaced. The Markdown export lists every Active skill under "Parked". | `internal/store/store.go:128-156`, `internal/api/export.go:262-320` | ran |
| G-11 | Low | `reet help` and the generated reference list 2 of 15 `reet agent` commands and 6 of 14 `reet setup` commands. | `internal/cliui/commands.go:43-46` | read |
| G-12, B-18 | Low | Three stage hand-off notes sit in the public "Skills and sync" navigation and read as current. | `mkdocs.yml`, `docs/browser-skill-import.md`, `docs/machine-skill-import.md` | read |
| G-13 | Low | Revoking, pausing or resuming a machine from the web leaves no Activity record; removing one does. The same call answers 200 for a machine id the account does not have. | `internal/api/sync_control.go:120-134` | read |
| G-14 | Low | An Active skill reads "Off every machine" when no machine follows the library yet. | `internal/store/store_skill_reports.go:441,546-551` | read |

Words that mean two things, and will mislead a person or an agent: "environment" is a machine in `reet scan` and one
agent folder's report in MCP; "agent" is the connector and a coding tool; `host` and `name` are the same value in two
MCP tools; "shelf" and "library" name the same collection.

## Checked and found sound

- A failed install puts the previous copy back and never overwrites something that appeared meanwhile; staged copies
  are read back and digest-checked before they take the name.
- Backups are separate per managed folder; pruning after 30 days keeps backups whose record is undelivered.
- Pause, Retry and the protocol gate agree on both sides; viewers cannot change anything in sync.
- Keep of copies that differ between machines makes the person choose.
- Every web API call in these areas reaches a registered route; retired routes answer 410 with a plain sentence.
- The MCP tool list is generated from one source and checked; the hosted endpoint and the browser share one executor.
- No request body can inject skill text into a Factory stage; a stage choice checks the revision the person reviewed;
  receipts move with their stage; every stage is a session of its own.
- A fleet setup copy re-plans on the target and refuses a target that changed since the preview; its text is deleted
  when the copy settles and scrubbed from backups.
- Enrolment codes are single use and expire; code re-enrolment and Revoke close live connections; removing an
  enrolment cascades to sessions, models, accounts and skill reports.

## Not checked

- The web app was read, not run. Browser behaviour named above is from the components and the API answers.
- F-1 is proved on the code and by a test, not seen on a deployment.
- Agent facts come from each client's code, embedded docs and changelog, not from running it. Copilot's loader is
  compiled, and Antigravity's shared folder rests on one changelog sentence. Desktop editors were not checked.
- macOS behaviour is inferred. Controller move, software install and binary update paths were not audited.
- Behaviour with more than 1,024 Active skills or a report over 8,192 entries was not run.

## Decisions the plans assume

The plans are written for the first answer in each row. Each plan marks the tasks that change with the other answer.
On 5 December 2026 the owner chose the first answer in every row; for D5 the per-session entry is built, as the last
task of plan E.

| | Question | Chosen | The other answer |
| --- | --- | --- | --- |
| D1 | Should the controller keep setups? (C-1) | Yes: saved setups, applied without the source online, offered when a machine enrols, compared with machines later. | No: only the wording and the upload path are fixed. |
| D2 | Where does a reviewed machine import land? (B-3) | Archived, as its dialog says, with a clear step to make it Active. | Active, and the dialog and docs are corrected. |
| D3 | Which folders does reet write? (A-2, A-9, D-1) | The skills folder of every agent it finds installed, created if missing, and the pages show which agents receive skills. | Only folders that exist, said plainly. |
| D4 | How do large skills reach a session or stage? (E-3, D-7) | By reference to the installed copy, offered only where the machine and agent have it. | Limits are raised; supporting files stay behind. |
| D5 | Should sessions reet starts get reet's skill tools? (E-11, D-21) | The docs say so now. A narrow per-session entry (two read-only skill tools) is built as the last task. | Build it first. |
| D6 | Skill sync outside accounts mode? (A-1, G-3) | An enrolled machine may download its skills in every mode; other accounts-only features are hidden with a plain line. | Skill sync is refused up front in those modes. |
| D7 | The `/library` page? (B-17, G-8) | Retired; its address opens Skills. | Kept, with the same Activity record. |
| D8 | Moving a library? (B-2, B-11) | The JSON backup is made honest first; a full export and import with content follows. | Only the first. |

## Plans

Seven plans, one per area, each able to ship alone. A plan carries the letter of the findings it closes. Order of
value: plan A and plan F's first task first (they decide whether skills and chats work at all), then B, E, D, C, G.

| Plan | File | Covers |
| --- | --- | --- |
| A | `docs/superpowers/plans/2026-12-05-audit-a-skills-reach-machines.md` | A, L-3, L-4, H-1 to H-5 |
| B | `docs/superpowers/plans/2026-12-05-audit-b-library-and-import.md` | B, L-2, G-8 |
| C | `docs/superpowers/plans/2026-12-05-audit-c-setups.md` | C |
| D | `docs/superpowers/plans/2026-12-05-audit-d-skills-in-sessions.md` | D, B-12 |
| E | `docs/superpowers/plans/2026-12-05-audit-e-skills-in-the-factory.md` | E |
| F | `docs/superpowers/plans/2026-12-05-audit-f-machines.md` | F, L-1 |
| G | `docs/superpowers/plans/2026-12-05-audit-g-surfaces-and-clean-up.md` | G, A-6, A-16, B-13, B-18, C-15, F-3, F-14, the dead route of D-6 |
