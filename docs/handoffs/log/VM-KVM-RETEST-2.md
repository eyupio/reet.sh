## VM-KVM-RETEST-2: microVM retest on a KVM machine after the fenced restart fix (20 December 2026)

Why. A retest, on PROD_Snicket (a KVM machine enrolled in dev.reet.sh), of reet microVMs after PR 1265 (M, 973aa779):
an agent in a fenced VM restarts itself with the fence's proxy settings, and a machine that refuses a VM says how to
start on the machine itself. Tests A to G of the brief: a project start with no `where`, a folder copy round trip,
Claude in a VM, a too-large VM refused, the refusal when VMs are off and `--on-machine`, `session list` and `end`,
and the proxy settings of the agent in a VM.

Set-up. reet on the machine is dev 1a6d695 (contains M). The agent re-executed itself on the new binary at 17:58:56,
so it was not restarted again. dev.reet.sh updated itself to af19ed7b at 18:02:51 (contains M). The template was made
again at 18:02 with `reet agent vm prepare --agent claude`. The old scratch folder `~/reet-vm-check` was removed. No
earlier test sessions were left (the sessions listed are the owner's own).

### Found 1: a machine's changed capabilities never reached the controller until it reconnected

Test A was refused for minutes after the template was made: "PROD_Snicket cannot run reet microVMs yet. It is still
checking whether it can run VMs." The machine's own check had answered (its `check.json` held no reasons), but the
controller's stored report (`remote_agent_capabilities`, read-only) was the one from the reconnect at 18:02:53 and
never changed. Changing `reet agent vm limits --vms 3` and back did not change it either.

Root cause. The agent re-sends its capabilities every 5 seconds when they change (`consentControl`), but first checks
them against its own feature list (`terminalFeatures`). That list left out `models-refresh-v1`, which the machine
reports whenever the controller agreed it and model listing is allowed. So every update failed the machine's own check
and was dropped without a word: a template made again, VMs turned on or off, limits, terminal access and the lock all
waited for the next reconnect. The handshake is not checked that way, which is why a reconnect always carried the
truth.

Changed. `terminalFeatures` lists `models-refresh-v1` when it was agreed. `TestModelsRefreshCapabilityFollowsTheControllerAdvertisement`
now checks the capabilities against the machine's own list, as the other feature tests do, and fails without the fix.

Checked. `go vet` and `go test ./internal/agenthealth`.

Reaches. The machine's reet (the agent), not dev.reet.sh or the template: it takes effect on a machine once it runs a
reet with this change.

### Results so far

- A: refused (Found 1). To retest once the machine has reconnected or runs the fix.
- B, C, F, G: not run yet (need a VM start, blocked as A).
- D, E: not run yet.

### Not checked

- Anything in a VM until Found 1 is cleared on this machine.
