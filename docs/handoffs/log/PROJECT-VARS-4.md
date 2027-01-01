## PROJECT-VARS-4: project variables in the web UI (1 January 2027)

[#1487](https://github.com/eyupio/reet.sh/pull/1487) implements the page and guides from tasks 12 and 13.
The [KVM checks](../real-agent-checks.md#10-project-variables-on-a-kvm-host) are still pending.

### Using the page

In **Manage projects**, edit a saved project on its original machine. Expand **Variables** and choose **Add**.
Save each variable separately. The browser can replace or remove a value but cannot retrieve it. The machine
keeps the value. The controller records the name, sites and dates. See the [project guide](../../projects.md)
for site restrictions and the limits of removal.

**Start an agent** previews the names for that launch. **Details** shows what the session received. If a switch
fails without a definite answer, the page clears the old names. The launch layout test now measures the launch
status even when a variable warning also has a status role.

A plain project terminal in a fenced VM now receives the guest proxy and CA settings. This also covers a shell
with no project variables. The [terminal regression](VM-FENCE-TERMINAL.md) explains why a TUI started by hand
could otherwise fail to resolve a provider. Update the template and use a fresh VM for this check.

### Verification

- The web build and all 181 web test files passed. Chromium passed the project variable editor suite and the
  session details suite, including eight theme and width combinations.
- The MCP build and 20 tests passed. Strict MkDocs and rendered documentation checks passed for 82 pages.
- The tmux regression reproduced the missing settings before the change and passed afterwards. The test used a
  simulated fence port. It also checked that the machine's GitHub token stayed out of the shell.
- The full local Go run reported a watchdog timing failure in
  `internal/acpagent.TestSilentRecoverySkipsTurnsWithProgress/progress_after_the_read` under parallel load.
  The watchdog never read the live error source. No timeout or assertion was changed.

### Still required

Task 14 needs a KVM host. This workspace has no `/dev/kvm`. The [runbook and evidence table](../real-agent-checks.md#10-project-variables-on-a-kvm-host)
cover the agent, plain terminal, provider TUI, replacement, removal, site restrictions and storage checks.
Record the candidate build and actual observations there, including any gaps. See [the continuation](../project-variables-continuation.md) for stress cases.

### Review follow-up

Details now waits for a successful create receipt or reconciliation before showing the requested names.
A refused or unanswered start shows none. A confirmed session keeps its history after losing contact.
Finishing a reconnect refreshes Details even when the chat stays lost. The store and Chromium regressions
both reproduced the stale information before the fixes.

The owner subsequently requested review and merge on green CI. The KVM checks remain outstanding.
