## TOKEN-REVOKE-MACHINES-1: A machine enrolled with a personal token follows that token on every connection (5 December 2026)

Why. The public routes already require a machine enrolled with a personal token to send a live token. Its private
connections (hello, control and terminal data) now follow the same rule, and revoking tokens reconnects such machines so
the rule is applied.

What changed.

- `tokenStillLive` (`internal/api/enrol.go`): true unless the instance uses accounts and the machine was enrolled with a
  personal token; then true only when the request carries a live personal token of the machine's account.
  `privateHello`, `privateControl` and the terminal data route refuse with 403 and "This machine was enrolled with a
  personal token that was not sent or is no longer valid. Run reet agent enroll --again on it with a code from Machines,
  Add a machine." when it is false. The software mirror is unchanged: the connector sends no token there.
- `cutTokenMachines` ends the live connections of every token-enrolled machine of an account. It runs after a token is
  revoked and after each of the three places an administrator revokes a user's tokens (disable, password reset, revoke).
  A machine whose own token is still live reconnects by itself; one whose token was revoked fails at hello and stops.
- Removing a machine enrolled with a personal token adds `REMOVE_TOKEN_NOTE` (`web/src/lib/machines.ts`) to the
  confirmation in `MachineFleet.svelte`.
- Test fixtures that stand in for a machine on a private route are enrolled by code (`privateFixture`, the Gaffer
  integration harness, the worktree integration tests). Tests that need a token-enrolled machine enrol their own.

Checked.

- `TestATokenEnrolledMachineStopsWithItsTokenOnThePrivateListenerToo` failed on the secret-alone hello, the surviving
  connection and the revoked token, and passes. `TestPrivateBootstrapTokenModeUsesTheInstanceToken` now also checks that a
  private hello by secret alone still works in instance-token mode.
- The whole `internal/api` package passes; `web/src/lib/machines.test.mjs` and `npm run check` pass.

Not checked.

- Not tried against a real connector with a revoked token.
- Which token enrolled which machine is not recorded, so revoking any token reconnects every token-enrolled machine.
