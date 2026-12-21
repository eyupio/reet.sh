# VM-GH-SIGNIN-1: offer the machine's gh sign-in as a VM's GH_TOKEN

## What changed

`reet agent vm signin set GH_TOKEN`, typed at a terminal, first asks whether to hand each VM the token the machine's
own `gh` is signed in to github.com with (`gh auth token --hostname github.com`, run as this user, 10 seconds at
most). Yes keeps it as GH_TOKEN without showing it; no, or no `gh` sign-in, asks for a value as before. A value
piped in is taken as it is and `gh` is not asked. `reet agent vm setup` runs that command for its GitHub question, so
it offers the same. The question says the token reaches every repository that sign-in can.

Code: `vmSecret` in `internal/scan/agent_vm.go`; `vmAtTerminal` and `vmGHToken` in `agent_vm_github.go`, which
tests replace. Tests: `agent_vm_github_test.go`.

## Open

- Only github.com: a `gh` signed in to GitHub Enterprise is not offered.
