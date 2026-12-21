## VM-GH-SIGNIN-FRESH-1: a VM start hands this machine's current gh sign-in (21 December 2026)

Why. The owner asked for VMs to handle the GitHub sign-in as the reference microVM implementation does. Compared on
21 December 2026, reet already matches it on the main points:
- a fenced VM gets a stand-in for `GH_TOKEN` that reet's proxy swaps for the real one, inside Basic auth too;
- an agent's own `git push` works, because `HandedEnv` gives its sessions gh's credential helper through
  `GIT_CONFIG_COUNT`;
- the machine's gh login is offered as the source.

The reference names the command that renews the token (`gh auth token`). reet took a copy once, so `gh auth login` on
the machine left VMs on the old token. The owner chose to close that gap only (21 December 2026). Not done, at the
owner's choice:
- limiting the token to the VM's own repository (which would block `gh pr create`, as GraphQL);
- giving unfenced VMs a stand-in instead of the real token.

- `vmSettings.GHLogin` records that `GH_TOKEN` was taken from this machine's gh (`signin set` at a terminal, offered
  and accepted, including through `reet agent vm setup`). A token typed or piped in clears it, and so does `signin
  remove GH_TOKEN`.
- `vmStart` calls `vmFreshGHLogin` first: with `GHLogin`, it runs `gh auth token` as this user and saves a different,
  valid token before anything is handed. A fenced start's proxy reads the saved one; an unfenced start hands it.
  An empty answer (gh signed out, or gh not on the service's PATH) keeps the saved token.

Checked: `go vet` and `go test ./internal/scan`; `TestAStartHandsTheGHSignInTheMachineHasNow` hands the stale token
without the change. darwin build of `internal/scan`.

**Not done:** a VM already running keeps the token it was handed until it starts again. A fenced start is not tested
separately; it reads the same saved setting.
