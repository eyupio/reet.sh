## BACKUP-MACHINE-3B: a stage never moves to an agent the machine does not have (29 December 2026)

Closes the first gap named by [CREW-CHECK-3B](CREW-CHECK-3B.md).

- **One rule**, `machineAgents` (`internal/gaffer/outcome_balance.go`), taken out of `agentsOnMachine`: what the machine the
  pipeline's next stage starts on says it can run. A machine that is away, never described its chats, or is a microVM not
  made yet is not judged. A microVM that is made is judged on its own word, never its host's.
- **Backups** (`runnable`): passed over when a plan runs low (`balanceStage`), after a usage limit where Gaffer decides
  (`recoverPipelineWorker`, `automatic`), and when judging whether every plan is used up (`usedUp`). Without the last, a
  stage whose only backup cannot run would start on a plan with nothing left.
- **No backup can run after a limit**: nothing starts, the stopped session stays open, the stage waits for the person.
  **Restart this stage** in the stage panel already waits for a plan the machine reports at nothing left. If the machine
  reports a backup later while the stage still waits, `rebalanceStopped` moves the stage to it, without comparing plans.
- **While the machine is away** `rebalanceStopped` moves nothing. Without that a stage left for the person went to the missing
  agent, its session ended, as soon as the machine dropped, because a machine that is away is not judged.
- **A microVM that was shut down** with its host there is not away: a start wakes it, so nothing waits for its next report. It
  is judged on its last one.
- **Sent back**: a stage does not move up to a tier whose first agent the machine lacks. It is done again on its own agent.
  The send-back itself is not refused, unlike the handoff's suggestion: Gaffer and the merge gate send back by themselves.
- **Edited or added stage** (page and HTTP): refused with the sentence a start gives, `422 agent_unavailable`. For a pipeline
  in a microVM it names the microVM and offers only another agent. MCP already refused such a change in its own words.
- The usage-limit card of a pipeline in a microVM is judged on the microVM.

**Decided by the owner** (29 December 2026): when no backup can run after a limit, stop and leave it to the person.

**An older test race, fixed.** `TestALaunchedTemplateIsItsPlanWithTheCrewOfTheMoment` read an outcome and stopped it while its
supervisor could still write it, and failed when it did. The `stop` helper now reads it again when it changed in between.

**MicroVM code touched:** none that makes, starts or removes one. A pipeline in a microVM is now judged on what that microVM says
it can run.

**Checked:** each part of the change has a test that fails with it taken out. All on fixtures. **Not checked:** a real agent,
machine, microVM or plan.

**Known gaps**
- Nothing on the page says that a stage sent back did not move up a tier for this reason.
- The person's own card still names only the next backup; when the machine lacks it, a later one is not offered.
- `reet_set_pipeline_stage` still judges a machine that is away on its last report, and a microVM by its host first.
- Balancing still reads a microVM pipeline's plan figures from its host.
