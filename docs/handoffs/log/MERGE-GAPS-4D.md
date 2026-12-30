## MERGE-GAPS-4D: the known gaps around merges, send-backs and starts from GitHub's latest (30 December 2026)

Eight gaps recorded in HELD-MERGES-4D, SMALL-FIXES-4, MERGE-WAIT-4D, GATE-CONFLICT-4D and DELIVERY-CHECKS-4.

- **One slow machine held up every other's merges made by hand.** `reconcileReady` read one pipeline a pass for all machines.
  It now reads one a pass for each machine, side by side. On one machine it is still one a pass, so past six there each further
  one adds 10 seconds: a machine reads one GitHub view at a time and a merge just approved needs it (see HELD-MERGES-4D).
- **Update branch on GitHub, then merge, was not noticed.** `mergedElsewhere` counts a merge at a commit the folder is not at,
  when it was made after the last of the pipeline's work. An earlier merge does not count, so work sent back after a merge still
  gets its own. With criteria it goes to delivery review, and is never called accepted; without, it is done, and its note names
  the commit. Used at Ready to merge and at the launch of a merge, not for a stage a session is working on.
- **An approval given before reet knew the pull request's number could start a merge session.** The launch now asks whether it is
  merged whenever the merge is about to start. That is one more GitHub read for such a merge, before the gate's own.
- **Waiting for a microVM place, or for room to be followed, counted as starting.** `noRoom` in the pipeline's record says it
  waits. Every other controller write clears it. No migration: a record from before is marked at its next look.
- **A person's send-back did not name a conflict, and the plain Send back… read nothing from GitHub.** Both now say what the merge
  gate says, with how to resolve a conflict. The conflict is left out while auto-merge is on or cannot be read, as the gate does.
  The plain one does not read GitHub first when a merge is approved or running: the person may be stopping it, and a read takes
  up to 20 seconds. The write after the read is refused when the pipeline was sent back or moved on meanwhile.
- **A stage run again in a new session during that read keeps it.** The send-back would have ended only the session it first saw
  and left two agents at work in one folder.
- **A Stop pressed during that read stands.** The send-back is refused when the outcome was stopped after it was asked for; asked
  for again, it sets the outcome going as before. A person's or MCP connection's decision on a delivery (accept or send back)
  had the same gap before this change, and is now refused with `delivery_stopped`.
- **A pasted work order could not send a held merge back.** It can, tied to the merge still being held as well as to its stage.
- **A base that is not on GitHub is refused, now in words that say so.** A start from GitHub's latest never falls back to the
  machine's branch: that would start from something the person did not choose. **Check GitHub** says it before the start. For
  `no_remote` it says that the machine could not compare the two, not that there is no remote: a github.com origin spelled as an
  ssh URL answers the same without `gh`, and then starts from what was last fetched. A 422 (the branch is on neither side, or the
  folder cannot be used) used to read "Either choice still starts"; it now says that a start is likely to be refused.
- **Gaffer off during a wait for checks left the waiting note.** "Off" is remote sessions disabled on the controller, which also
  refuses the person's decision, so MERGE-WAIT-4D's "the person can decide" was not so. The view says that nobody can decide it
  until they are on. Nothing is written, so the stored note is back when they are. The work report prints that note, and the
  pipeline's label is **Remote sessions off**, in place of waiting for checks. The page knows it by the note's first words.

**MicroVM code touched:** one write in `outcome_vm.go`, to set `noRoom` with the note that a machine holds no more. What makes,
starts or removes a microVM is unchanged.

**Checked:** each new test fails with its part of the change taken out. The runs are in the pull request. All on fixtures.

**Not checked:** a real machine, GitHub or two real machines with pipelines at Ready to merge at once.

**Known gaps**
- On one machine, past six pipelines at Ready to merge, each further one still adds about 10 seconds. By design, above.
- GitHub's view says nothing of commits in the folder that were never pushed, so a pipeline without criteria that is done by a merge
  elsewhere does not mention them. Its note does say that the folder is not at what merged.
- The time of a merge is GitHub's and that of the work is the controller's. A controller whose clock is minutes slow could count a
  merge made just before the last work.
- Gaffer's own send-back from the verify stage still leaves a conflict to the merge gate, as decided in GATE-CONFLICT-4D.
