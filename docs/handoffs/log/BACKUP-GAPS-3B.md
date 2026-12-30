## BACKUP-GAPS-3B: the known gaps left by the missing-agent work (30 December 2026)

Closes what [BACKUP-MACHINE-3B](BACKUP-MACHINE-3B.md), [SMALL-FIXES-4](SMALL-FIXES-4.md) and
[CREW-CHECK-3B](CREW-CHECK-3B.md) listed about agents, backups, microVMs and issues. The owner asked for the known gaps to
be fixed.

- **A stage sent back that did not move up says why.** The send-back saves `tierHeld` on the stage, and the pipeline's
  detail and stage panel show it. Changing the stage's agent in the stage panel or over MCP, or sending it back again,
  clears it. A stage that later moves to a backup or another model keeps it, so the text says only what happened at the
  send-back.
- **The usage-limit card offers the first backup the machine can run, by name.** This replaces the rule that only the next
  one was offered. `offeredBackup` picks it; `nextUsageBackupLacks` lists the ones passed over and the card names them. The
  button sends the name it showed (`backup`), and `ContinueOnBackup` starts that one or nothing. An older page, which
  sends no name, is still refused when the next backup is missing.
- **`reet_set_pipeline_stage` follows the page's rule** (`StageMachine`, over `machineAgents`): a machine that is away, or a
  microVM not made yet, is not judged, and a microVM is judged on what it can run itself. One that is judged and can run no agent at all
  is refused in those words.
- **Balancing read a microVM pipeline's plan figures from its host.** That was wrong: a microVM reports its own accounts.
  `balanceStage` now asks `MachineFor`. The plan figures on the Factory page and the agents and models under **Choose
  another model** had the same fault.
- **An issue is not new again when its label comes back.** Dropping an old outcome to make room now writes the hidden
  row for its issue even when the issue was not listed then. An outcome a person deletes still gives its issue back as new. No migration: the row's columns were all there.
- **The live check of added pipelines** sends the `eachInVm` of the outcome they are added to.
- **A start that fell back to the machine for lack of microVM room says so** when the machine lacks an agent.
- **With a pathway, the Verify stage criteria add is shown** (`withPathwayVerify`, the client's `WithVerifyStage`), with who
  does it, in New Factory outcome and Add pipelines. A missing agent holds the button there. It has no **Customise**: a
  start's overrides are of the pathway's own stages.
- **In microVMs a missing agent on the host holds nothing on those pages**, as on the server: `launchReadiness` takes `inVM`
  and says that the microVM is not checked, for every stage and not only Verify. **Edit multiple stages** no longer counts such a stage as incompatible.

**MicroVM code touched:** none that makes, starts or removes one.

**Checked:** Go tests for each server change, each seen to fail without it; browser suites `pathways-choice`,
`gaffer-stops`, `gaffer-factory` and `work-order` and the unit tests of `launchReadiness` and `pathways` have the new cases.
All on fixtures.

**Not checked:** real agents, machines, microVMs and GitHub, a physical phone, a screen reader.

**Known gaps**
- New Factory outcome and Add pipelines still offer the host's agents, models and efforts for pipelines in microVMs, and
  outside a pathway put the outcome's agent in place of a saved crew member the host lacks.
- An outcome dropped before this change left no row for an issue that was not listed, so that issue can still be new once.
- The refusal of a missing Verify agent also suggests changing the stage in the pathway, which has none; changing the crew
  or removing the criteria is what helps.
