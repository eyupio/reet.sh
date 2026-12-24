# Let a machine follow your library

Approved on 24 December 2026, with the first of the ways below: name what would change, then save.

## Why

- A machine you add starts in **Scan only**, and nothing can change it to follow your library. The server refuses it on purpose.
- So **On my machines**, the main switch on Write a skill, does nothing by itself for a new machine.
- The page for connecting a machine has a ticked box, "Keep my shared skill library synced on this machine". Today that is not true.

## What you would see

**On a machine's Skills tab**, a fourth choice: **Follow library**, beside Scan only, Backup only and Follow Core. It takes the
place of the name "Existing sync". Machines that have that now show Follow library and work exactly as before.

**Before it is saved**, the page names what it would do on that machine, from its last full scan:

- **Adds** Active skills that are not there.
- **Replaces** a skill of the same name whose files differ. Each is named. The old files are kept on the machine for 30 days.
- **Takes off** skills that are Archived or Deleted in reet. Each is named, and kept for 30 days too.
- **Leaves alone** every skill reet does not know. They are listed as new on the Skills page, as today.

**After it is saved**, the machine starts at its next check-in. You can choose another mode at any time; that leaves its files as
they are.

**When it can't start yet**, the page says why:

| What | What the page does |
| --- | --- |
| The machine may not let reet change its skills | Always shows the command to run there, `reet agent allow-apply on`: a machine in Scan only does not report whether it is allowed. If it is not, nothing changes, and the machine's page says so after its next check-in |
| No recent full scan, or it is offline | Asks you to wait, as it can't name what would change |
| reet on it is too old | Asks you to update it first |
| It is a VM | Says that it takes its host's mode, as today |

**On Write a skill and Skills**, when no machine follows your library, the way on is Machines, not Core skills.

**On the connect page**, the box says what it does: "Let reet change skills on this machine", with a line that the machine starts in
Scan only and where to change that.

**Every sentence that says "every machine"** says "machines that follow your library" instead: the Skills page's introduction, Tools,
Community, Add all on a list, Account, and the docs. I told you these would come right by themselves if you chose this. They would
not, because new machines still start in Scan only.

## What stays as it is

- New machines start in Scan only. Nothing is installed until you choose it.
- No change to the database or to the program on your machines, so no update is needed there.
- You still can't choose machines skill by skill.

## Other ways I looked at

1. **Name what would change, then save (recommended).** You see which files would be replaced or taken off before it happens.
2. **Say the rules in words, then save.** Smaller, but you would not know which of your skills are touched until it is done.
3. **Follow straight away when that box is ticked on connecting.** Fewest steps, but it could replace files on a machine before you
   have seen what is there.

## The risk

This is the one choice on that tab that changes files by itself. The list comes from the last scan, so a file changed after it could be
replaced without being named. The 30 days of kept copies cover that.

## How it would be checked

Tests of the server's rule and of the list, the browser pages in light and dark at phone and desktop widths, and a real server with a
real agent going from Scan only to Follow library: one skill added, one replaced, one taken off, one left alone, and the kept copies
read back. One pull request, built and reviewed the same way as the last four.
