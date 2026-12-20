## VM-KVM-RETEST-1: a fenced VM's agent restarts with its proxy, and a VM the machine refuses says how to start on it (20 December 2026)

Why. A retest on a live KVM machine after VM-REFUSE-NOT-FALLBACK-1 and VM-CLI-FOLLOWUPS-1:

- Passed: the deploy, a same-version upgrade, `reet agent --help`, the template line in `reet agent vm status`, the
  too-large refusal for a folder copy, `--on-machine` with VMs off, and `reet agent session end`.
- Failed: starts from a project, from a folder (`--from folder`) and with Claude all ended "vm-… started on
  PROD_Snicket and did not connect".
- Read wrong: with VMs just turned off (`reet agent vm off`), a start with no `--on-machine` gave the bare "cannot run
  a VM from here" sentence, with no `--on-machine` and no "Nothing was started.".

Causes and what changed.

- Did not connect. The guest's agent lacked the proxy settings, so it tried DNS on a guest with no network device.
  `UseFenceEnv` set them at `reet agent run`, but net/http reads the proxy environment once and keeps the answer, and
  the MCP SDK's `oauthex` package already reads it as the program loads (`defaultDiscoveryTransport` calls
  `proxyConfigured`). Proved with a program that only loads that package: a proxy set afterwards reads as none, while
  one set before the start is seen. `vmhost.RestartWithFenceEnv` (`internal/vmhost/signins.go`), called by `reet
  agent run` in place of `UseFenceEnv`, sets the names and runs the program again in place (`exec`) when a fenced guest
  started without them, so they are there from the start for every transport. It never loops: run again with them, it
  carries on. The private connection's own proxy hook (`internal/privateconn/client.go`) is unchanged.
- VMs just turned off. The controller still had VMs on from the machine's last report, asked for a VM, and the machine
  refused (`vm_unsupported`). `runSessionStart` (`internal/api/session_starts.go`) now adds how to start on the
  machine, for a VM the start chose itself, and "Nothing was started."; a locked or busy machine adds "Nothing was
  started." too. The hint is `onMachineHint`, shared with the refusal at planning.

The live machine's retest made its own fixes locally (a package reading the proxy afresh in each transport); they were
never pushed. This entry does both differently, as above.

Tests. `TestAFencedGuestStartedWithoutItsProxyRestartsWithIt`,
`TestAVMTheMachineRefusesSaysHowToStartOnItAndThatNothingStarted` (failed before the change). The scan tests replace
the restart (`restartWithFenceEnv`) in `TestMain`: a real one replaced the test program with itself, over and over.

Next steps. On the KVM machine, once this is deployed: `reet upgrade --version dev`, restart the agent, run `reet
agent vm prepare --agent claude` so the template has the new reet, then start from a project, a folder and with Claude
again, and check that work in a folder copy comes back. Not checked: the restart in a real guest, which only a fenced
VM can show.
