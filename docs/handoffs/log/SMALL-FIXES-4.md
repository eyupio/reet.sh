## SMALL-FIXES-4: six small faults, each reproduced before it was changed (29 December 2026)

- **Your own send-back did not say what GitHub holds.** `DecideDelivery` gives `sentBackWords` the list `verifyDecides` gives its
  own (`heldAgainst`). A plan or design stage is not given it, because the words end "put that right on this branch and push".
  The person's notes keep their 900 bytes and come first, then the criteria that need work, then GitHub's list, which is cut
  before they are. Keep that order: a full stage prompt keeps only the first 400 bytes of these words, and the history 240.
- **A start in several projects ignored GitHub's latest.** `selectionLatest` asks `isolatedBase` with the base already settled
  (the project's, else the account's), and the run is saved with the answer, so a retry of a lost reply sends the same base.
  A project whose machine said it has no GitHub repository is left on its own branch: origin/… does not exist there.
- **A started issue came back as new** once its outcome was dropped (only the thirty newest are kept). The create that drops
  it hides the issue in the same transaction. Deleting an outcome by hand still brings its issue back.
- **A restored chat still said YOLO with the machine's own switch off.** `settleYoloRecheck` reads the machine's report too.
- **By itself when green** took a merge stage's own Ask me off without asking the YOLO rule. `SetPipelineAutoMerge` asks it.
- **`reet_set_pipeline_merge`** said it worked while a merge started by itself was running, followed or not, or its start was not
  answered yet (`MergeMayRun`). It now says that waiting does not stop it: `applied: false` when nothing changed, `applied: true` with the warning when it did switch off merging by itself.

**Decided by the owner** (29 December 2026): an issue whose old outcome is dropped is hidden, with **Bring back**.

**MicroVM code touched:** none. No migration, no machine update.

**Checked:** each new test fails with its own part of the change taken out. The runs are listed in the pull request. All on fixtures.

**Not checked:** real agents, machines or GitHub.

**Known gaps**
- A person's send-back does not name a merge conflict; the review says to put it in the notes. The plain **Send back…** outside
  a delivery review reads nothing from GitHub.
- A restored chat says YOLO until something is sent, as before. A machine too old to switch a live chat refuses the message then.
- The machine's switch is read at the next message, not as it was at the restart. Turned on again in between, the chat goes on
  saying YOLO while its agent asks first. It is safe, and as before.
- A base that is not on GitHub yet is refused in a start in several projects from GitHub's latest, as in a start in one.
- An issue that was not listed when its outcome was dropped (its label was off) is new again if the label comes back.
