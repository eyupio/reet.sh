## VM-STAGE-SKILLS-1: A Factory stage in a microVM finds the skills installed there (24 December 2026)

**Why:** an outcome on dev, each pipeline in a microVM, stopped with "Not started: caveman-learn is not installed for
OpenCode on vm-7add.PROD_Snicket yet. Open Skills to see that machine's progress, then try again." Trying again could
never work. There were two causes, one behind the other.

- **The check read a record no VM has.** `stageSkillReachOn` read the inventory (`InstalledSkillsFor`), and a VM's
  credential does not open the inventory scan (`vmRoutes`), so every skill held by reference was refused in every VM.
  For a VM it now reads the skills report (`store.VMSkillsFor`), the record `vmAwaitSkills` already waits for before the
  first stage starts. Machines are judged by the inventory as before. A skill Archived or deleted since does not count
  on either, though a copy is still there.
- **A new VM had no OpenCode skills to find.** The connector puts skills in `~/.config/opencode/skills` only where
  `~/.config/opencode` is there. OpenCode makes it when it first runs, and in the template it runs only in npm's
  postinstall, under `sudo`, so the folder made is root's. OpenCode chats read no other skills folder
  (`OPENCODE_DISABLE_EXTERNAL_SKILLS`). The template's OpenCode script now makes the user's folder.
- **The sentence for a VM is its own.** Skills shows no VM, so "Open Skills" led nowhere. It now says to try again in a
  moment, and then to run `reet agent vm prepare` on the machine and start a new outcome.

**Reaches:** the first and third, the controller. The second, a template made again by a reet that has this: a VM made
from an older one is still refused for OpenCode, with the new sentence. A pipeline tried again takes up the VM it had.

**Checked:** `TestAStageInAVMIsJudgedByTheVMsSkillsReport` and `TestATemplatesOpenCodeHasAFolderForItsSkills`, both
failing first, the first with the sentence above. OpenCode 1.19.5 itself: its npm postinstall and its first run make
`~/.config/opencode`. Ubuntu 24.04's `sudo` sets `HOME=/root`.

**Not checked:** a real microVM, and the outcome that failed.

**Two more of the same kind, found on the way and fixed here.**

- **A matched large skill was left off every new outcome.** `outcomeWhere` looked up the project's `Host` as a machine
  name, and it is the machine's id, so no machine was found and `addStageSkill` dropped any skill held by reference that
  came by a tag or the crew's verify skills. It now goes through `existingOutcomeWhere`, as adding pipelines does. The
  test built its `stageWhere` by hand and so never asked; it now asks `outcomeWhere` with a saved project.
- **The Skills list of a session in a VM was empty.** `sessionSkillsFor` read the inventory too. For a VM it now lists
  the Active library skills its report has in place (`reportedSkills`), so the list, what is missing and the sentence
  that asks an agent to use a skill are right there. New skills found in a VM are still not listed: a VM's own files are
  not offered to the library (`followingAgent`).

**To know:** a matched skill is judged on the machine that hosts the microVMs, as they are not made yet. One made from
an OpenCode template older than this then refuses a stage that used to start without the skill, and says to run
`reet agent vm prepare`.

**Checked:** `TestAMatchedLargeSkillIsAttachedOnlyWhereItsAgentCanReadIt` and `TestAVMsSkillsAreTheOnesItReported`, both
failing first.
