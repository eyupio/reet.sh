## ISOLATION-VM-3B: a project can require a microVM (28 December 2026)

- `folder_projects.isolation` also takes `vm`. `isolatedProjectAt` is still the one rule: it is now told whether a folder is
  given a worktree, and finds what one of reet's worktrees was made from with `WorktreeSourceDir`.
- A worktree with no record is refused when a project that requires a microVM has a folder of that name. That can refuse
  another repository's; the other way round would let an agent through.
- A worktree is also matched by the folder its session was started in (`WorktreeSessionDirs`): a project saved at a link
  gets worktrees named after the folder the link leads to, and a folder above the link may have that name too.
  `WorktreeSourceDir` itself is unchanged, as branch pruning acts on the folder it returns.
- `CreateOutcome` sets `EachInVM` for such a project before it looks at room, so no route can reach the "if room" fallback.
- MCP, the command and Gaffer are refused as they plan, through the `Only` branches a VM-only machine already had. The page
  does the same through `vmChoice`, which is told the project (`agentIn`). `vmChoiceFor`, its Go twin, did not change:
  its two callers add the project's rule to its answer.
- The person's choices: an outcome already on the machine is stopped at its next stage, and the rule covers the saved
  project and its worktrees, not other copies of the repository.
- Saving it on a machine that cannot run microVMs is allowed, with a warning in the form.

**MicroVM code touched:** none that makes, wakes or removes a VM. `web/src/lib/vmHost.ts` has one more input.

**Not done:** real microVMs and agents were not part of this. A project whose folder moved after a worktree was made no
longer matches that worktree's record, so an agent could still start in that old worktree.
