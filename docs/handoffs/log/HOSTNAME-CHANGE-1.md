## HOSTNAME-CHANGE-1: a renamed machine is told how to recover and `reet agent enroll --again` keeps its enrolment (5 December 2026)

Why. A machine whose hostname changed (a laptop renamed, a DHCP name, a cloud instance rebuilt) failed every agent command with
"enrollment belongs to another local machine or user; enroll this installation separately". That sentence gave no way
out except enrolling a second machine, which left the old one behind with its sessions and aliases.

What changed.

- `loadAgentConfig` (`internal/scan/agent.go`) is now `readAgentConfig` (file checks and parsing only) plus the comparison
  of hostname and home. When only the hostname differs, the error says what it was, what it is now, and gives both ways
  out: `reet agent enroll --again` for a rename, or remove the file and enrol afresh for a copy. A different home keeps the
  old sentence.
- `editAgentConfig` is `editAgentConfigFrom(config, loadAgentConfig, edit)`; `enrolAgain` uses `readAgentConfig`, checks
  the home itself (a different home is still refused), and only after the controller accepts the code writes the new id,
  secret and the current hostname. It then says "This machine was called X when it was enrolled; the enrolment now belongs
  to Y." before its usual line.
- Every other caller of `loadAgentConfig` keeps the strict comparison, so a renamed machine's agent, scan, terminal and
  set-server commands still refuse until it has been enrolled again.
- `docs/controller-sync.md` says `--again` records a new hostname.

Checked.

- `TestEnrolAgainKeepsARenamedMachine` failed on the old sentence, and passes. It also checks a wrong code leaves the
  recorded hostname alone and that the id and local settings are kept.
- The whole `internal/scan` package passes.

Not checked.

- Not tried on a machine that was really renamed, or against a running agent service.
