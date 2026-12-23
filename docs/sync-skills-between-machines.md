---
title: Sync AI agent skills between machines · reet.sh
description: Keep Active skills on machines using Existing sync, archive them in place, and recover saved copies.
topic: SKILLS & SYNC
category: skills
art: skills
art_icon: branch
art_label: IN GOOD ORDER
card_title: Active skills. Every connected machine.
hero_title: Same skills. Every machine.
hero_accent: One library to follow.
related:
- controller-sync.md
layout: article
---

# Sync skills between machines

Machines using **Existing sync** follow your Active and Archived skills. New enrolments start in **Scan only**.

| Choice | In reet | On machines using Existing sync |
| --- | --- | --- |
| Active | Content, notes, tags and history are kept | Installs the current saved version |
| Archived | Kept for later | Backs up and removes the skill |
| Delete | Removes the entry | Backs up and removes its copies |

## Get started

1. [Connect a machine](controller-sync.md#connect-a-machine) and allow local skill writes.
2. Add a skill by link or write one. New skills start Active. Community **Save** and a list's **Add all** offer Active or Archived before saving.
3. Open **Sync** to see each machine's progress. No separate sync plan needs saving or approving.

An Active skill applies to machines using **Existing sync**. New machines start in **Scan only**. On **Machines**, open a machine and its **Skills** tab to choose **Backup only** for reviewed private copies, or **Follow Core** to preview the saved Core set. Saving the mode never installs, replaces or removes skills, and never enables local file permission. Lists, tags and likes organise skills; they do not choose destinations.

## Choose the Core set

Open **Skills → Core skills** and choose the exact saved versions. Core starts empty. Saving the set
does not change Active or Archived status, move an existing pin to a new version, or send files to
a machine. Library items without saved files are not available to select.

Open a machine on **Machines**, then **Skills → Core preview**, to see whether each version
matches the last complete shared-folder scan, could be added or updated, or needs review. Skills outside Core
stay as they are. Under a machine's **Core preview**, select up to eight missing skills and
confirm once. Every choice shows its exact revision and destination. The
machine needs a current Linux or macOS connector, local skill writes
enabled, and a recent complete scan. Reet checks each destination again
before adding files; an occupied path is skipped without blocking the rest.
The review shows the latest batch and an outcome for every requested skill.
Skills that match, need review, or are outside Core stay out of the batch.
If a pinned version changed and the installed files still match Reet's last
confirmed install, choose **Review update**. Compare both revisions and confirm
for that one machine, or choose **Keep local** to leave it alone. A compatible
connector checks the local files again and keeps the old folder on the
destination before installing the new revision. If no receipt arrives, check
both the live folder and the backup location shown in the machine review.
After a confirmed update, **Restore previous version** under **Latest update**
puts that kept folder back on that one machine. The review names the machine,
the folder and both revisions. A compatible connector checks the installed
copy and the kept folder again, moves the installed copy to a new backup folder
named in the receipt, and refuses if either was edited, moved or replaced.
Restoring changes that installation only: Core keeps its pin, and an agent
that is already running keeps what it loaded. VMs cannot be restored.
No automatic updates or removals are scheduled.

## Review skills found on a machine

A skill that reet did not install waits under **Skills → New on a machine**, also linked from Home's **Waiting for you**. It is left alone until you decide:

- **Keep** takes a private copy from that machine and makes it Active. Other machines receive it once the capture succeeds.
- **Archive** keeps it in reet and takes it off machines.

**Import a machine skill…**, in the **More** (⋯) menu at the top of **Machines**, saves a private copy after you review its files. It lands **Archived** and does not install anything. You can pin that saved revision in **Core** and confirm an addition on one machine without activating it. **Restore** or **Keep** makes it Active for machines using Existing sync; that is a different action.

On a machine using Existing sync, an Archived skill that reappears is removed again. A Deleted skill that reappears on a machine is removed again until every machine using Existing sync has confirmed the deletion, or for 30 days if one stays offline. After that it is treated as new, so you decide again. An inventory scan alone never adds a skill to your library.

## Prune without losing your place

Use **Archive**, **Restore** or **Delete** on a card or a selection of cards. The current tab, filters and scroll position stay in place. **Undo** reverses a mistaken action. A short grace period lets Undo cancel work before it reaches machines.

Deleting your own written skill asks for confirmation. If reet has no saved content for a skill, deletion requires confirmation that there is no copy to recover from reet. Machine backups remain a separate recovery route.

## Follow progress

**Sync** shows a sentence for the fleet, a row for each machine and recent activity. A change saved in reet can still be waiting for a machine; it is not reported as installed or removed until the machine answers.

- An offline machine catches up when it reconnects.
- A paused machine is left alone. Resume it when it should follow the library again.
- **Retry** asks a failed machine to try again on its next poll, clearing its retry wait. It does not mean the repair has succeeded.
- An older connector may need updating before it can accept skill work.
- A machine that cannot write skills shows the local command needed to allow it.
- A second reet connector on the same home folder leaves the skills alone, and takes over about ten minutes after the first one stops.

## Where files go

Reet manages `~/.agents/skills`, creating it when needed. It also makes `~/.claude/skills` when `~/.claude` is there and `~/.config/opencode/skills` when `~/.config/opencode` is there, and uses `~/.cursor/skills` only when that folder already exists. Cursor and OpenCode copies link to the shared agents copy; Claude keeps its own copy. Folders that resolve to the same managed location are handled once.

Project folders, `~/.codex/skills` and custom agent configuration roots are outside this reconcile loop. Reet does not install the agent application as part of skill sync. A copy of a library skill in an agent's own folder (`~/.codex/skills`, `~/.pi/agent/skills`, `~/.gemini/config/skills`, `~/.copilot/skills`) is reported on Sync. Reet never changes those folders on its own: **Remove copy** asks the machine to remove that one copy, and only after it confirms the copy matches the library's. A copy that differs is kept.

## Edits, originals and recovery

Edit an opened skill in reet to save a new revision. Machines using Existing sync receive that revision; a Core pin does not move. The original link remains a reference: **Update from original** shows the file changes and asks before replacing reet's copy. It can also fetch the first copy when reet has no content yet.

If someone edits a managed copy on a machine, reet backs up that edit and replaces it with its saved version. A copy changed less than a minute ago is left until it has been still for a minute, so a change still being made is not cut in half. A copy changed again within an hour of reet replacing it is left as it is and shows as failed on Sync until you press **Retry**, so reet and whatever keeps writing into the skill's folder do not take turns. **Use this version** in the opened skill adopts the machine's saved edit into reet, after which machines follow it. **History → Put back** restores an earlier saved library version after confirmation.

An update of a copy that reet installed and nobody edited leaves no backup, because reet's library already holds it. Machine backups are retained for 30 days. For local recovery, see [setup and recovery](controller-sync.md#recover-a-machine-copy).

## When a running agent sees a change

Claude Code, Codex (within about ten seconds), Cline and Cursor pick up a changed skill in a running session. OpenCode reads skills when it starts, so restart it. In Copilot run `/skills reload`, in Pi `/reload`, in Antigravity `/skills reload`. reet does not tell a running session that a skill changed.

Antigravity reads `~/.agents/skills` from version 1.5.16. Copilot started with `COPILOT_HOME` or `--config-dir` does not read `~/.agents/skills`, so it does not get your library. OpenCode in a terminal finds each skill in more than one folder and logs a duplicate name at start; the copies are the same.

## Upgrading from the old model

In use and To test become Active; Parked becomes Archived. Archive and Delete now affect machine files. Update the controller and connectors together; connectors below skills protocol 2 receive no skill work.

Per-machine skill selections, exact sets, list-based plans, preview/approve jobs and the old sync engine are superseded. `reet sync` and `reet agent library-import` only print what replaced them and exit with code 2. Setups skip skill folders, including those in older snapshots; skills come from the library.

## Preview a first sync

Open a machine on **Machines**, then **Skills → Preview a first sync**. This shows the machine’s last reported
access and the saved versions Reet could compare in `~/.agents/skills`. It uses active saved skills as a starting
point. **Could add** means no skill with that name was reported there; the machine must still check the path.
Conflicts need review, not replacement. Local-only skills are left alone in this preview.

The preview never applies files, changes policy, or interrupts existing sync. It does not create a Core set.
If the file report is missing, stale or incomplete, refresh after the machine reports again.

## Recover one saved skill without turning on sync

After a reviewed machine import, go to **Skills → Archived**, open the skill, then **History → Download recovery copy**.
This downloads the current saved revision and its files only. **Restore** on the Skills page is different: it activates the
skill for sync. Keep recovery downloads private; they are not encrypted. Store the file somewhere other than the source
machine. A separate copy is only as durable as the place you keep it.

On the destination Linux or Mac computer, move the download there and choose a new folder under an existing local
directory you can write to. Use its real absolute path, not a symlink. For example:

```sh
reet recover-skill --file ./reet-skill-recovery.json --to /home/me/recovery/my-skill
```

Check the computer, path, saved revision and file list. If correct, run the same command again with the printed
`--confirm` code. Changing the destination or saved file requires a new preview. reet verifies the bytes and executable
bits, and refuses if the destination exists or the filesystem cannot safely place the new folder without replacing it.
It does not run the files, change the shared set, or reach either the original machine or the controller. Use a local
recovery folder first if you want to inspect files before making them available to a coding agent.
