## VM-REFUSE-NOT-FALLBACK-1: a start that names no place is refused when no VM can be used (20 December 2026)

Why. A check on a live KVM machine found three faults in one start. `reet agent session start --from folder --agent
claude` on a machine that could not copy the folder into a VM quietly ran on the machine itself, in a new worktree and
branch, with only a hint line above "Started". With `--agent claude` it was refused with "cannot start a claude chat"
and no reason, and the list it offered (opencode) was the machine's, because the start had already moved there.

What changed.

- `internal/api/session_starts.go` `planSessionStart`: an empty `where` is the VM when `vmChoiceFor` offers it, and is
  otherwise refused with its `Why` and how to start on the machine: `--on-machine` for the command (`By: "machine"`),
  `where "machine"` for MCP and Gaffer. A machine that runs agents only in VMs is refused with that sentence first.
  The `vm_why` answer field is gone; the command still prints one from an older controller.
- `internal/api/gaffer_start_session.go` `createReviewedChat`: a gated chat (claude, codex) that the account has off
  says so and where to turn it on (Settings > Agents, as `chatOffMessage` does). That was the live machine's claude
  refusal: the store reads a gated chat the account has off as unverified whatever the machine reported, so the
  refusal could not say more. A tool whose adapter is missing or too old says which adapter and what to do. "or choose
  an agent it can start" is left out when there is none.
- `internal/scan/agent.go`: `reet agent --help`, `-h` and `help` print the usage; an unknown command adds it.
- `internal/cliui/commands.go` lists `agent session start`; `docs/cli-reference.md` regenerated.
- MCP `start_agent_session` description and `docs/reet-microvms.md` say a start is refused, not moved.

Tests. `TestAnEmptyWhereThatCannotRunInAVMIsRefusedAndSaysHowToStartOnTheMachine`,
`TestAFolderCopyAMachineCannotMakeIsRefused`, `TestAMachineThatCannotRunVMsIsRefusedAndToldAboutOnMachine`,
`TestAgentHelpListsItsCommands`, `TestAChatWhoseAdapterIsMissingSaysWhichAndWhatToDo`, and the gate sentence in
`TestAnAgentTheMachineCannotChatWithFailsTheStartLater`.
Tests that start on machines without VMs now ask for `where: "machine"`.

Not checked. In a new VM the adapter sentence says to install it on the VM; `reet agent vm prepare --agent` is the
lasting fix, and the sentence does not say so. Why the live machine could not copy the folder (most likely the template copy was never made) was not
confirmed. Listing and ending sessions from the command, and status saying a stored setup script was reused, are not
done.
