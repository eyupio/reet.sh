## VM-GITHUB-PANEL-1: the GitHub panel reads with the VM's handed sign-in (23 December 2026)

**Why:** on a real machine, an agent in a new VM ran `gh auth status` and was signed in by `GH_TOKEN`, while the
session's GitHub panel said "GitHub status is unavailable. This needs a github.com origin and the GitHub CLI signed in on
this machine."

**What changed:** `inspectRunGH`, which reads the pull request, ran `gh` with the agent's own environment, which holds no
sign-in in a VM. It is now given `handedGitHubEnv` and the fence's proxy, as reet's other `gh` runs are. On an ordinary
machine both are empty, and `gh` keeps the environment it had.

**Checked:** the new test fails without the change, in a VM's case only. `go vet` and the tests of
`internal/terminalhost`.

**Not checked:** the panel on a real VM. The machine needs the new release and `reet agent vm prepare` first.
