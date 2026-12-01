## OPERATOR-TOKEN-1: the owner can make a token that does a controller's upkeep and nothing more (1 December 2026)

Why. A person or team that runs a controller for other people automates its upkeep: a scheduled sealed copy and its
download, taking a leaver's access away, setting how sign-in works. With accounts on, `adminBrowser` refuses a personal
token on those routes (so a leaked token cannot take a database copy), which left that work needing a person at a
browser. The need is a credential narrower than a personal token that the owner grants on purpose, not a way round the
protection. A personal token is still refused on every route `adminBrowser` guards.

What changed.

- **Storage.** `operator_tokens` (`internal/store/store.go`, `store_operator_tokens.go`): `user_id` is the owner who made
  it, the secret is stored as `auth.HashToken` of a `reet_op_` value, and `expires_at` (0 for none), `last_used_at`
  (stamped at most once a minute, as a personal token's is) and `revoked_at` sit beside it. It is a separate table, so a
  personal token's hash never matches. `OperatorTokenFor` also requires the maker to be an enabled owner, so anything
  that stops being true of the owner ends their tokens. `TransferOwner` revokes the old owner's tokens (so they do not
  return with the role), `RevokeUserTokens` includes them (a password reset), and `AdaptDatabaseFile` revokes them with
  `--drop-tokens`, counted as `OperatorTokensRevoked` in the restore report.
- **Making, listing and revoking** (`internal/api/operator_tokens.go`): `GET`, `POST` and `DELETE
  /api/v2/admin/operator-tokens`, `browserOnly` and `requireOwner`, so no token of any kind reaches them. The name is
  required (80 characters); `expiresInDays` is 1 to 3650 or left out; the reply is `201` with the token once and
  `Cache-Control: no-store`.
- **The gate.** In `auth`, beside the personal token lookup, a `reet_op_` value goes to `operatorAuth`. A dead token is
  `401` "operator token is revoked, expired or invalid". A live one is allowed only on `operatorRoutes`, the six routes
  below, matched with a `ServeMux` as `machineRoute` is; anything else is `403` "an operator token cannot do this; do
  this from a signed-in browser", before any handler runs. Until a listed route's own wrapper says otherwise the request
  is a read-only account with no id.
- **The six routes**, each registered with `adminOrOperator` in place of `adminBrowser`: `POST
  /api/v2/admin/backups/run`, `GET .../backups/items/{id}/download`, `PATCH .../backups` and `PATCH .../sso` (the owner's
  role: those routes ask for it), `PATCH .../users` and `POST .../users/revoke` (an admin's role). The wrapper takes the
  role from `r.Pattern`, the route the router matched, and gives the call a user with that role, the token's name and no
  id: it is never the owner's account, so `adminTarget`'s rules (no admin made, no admin or owner changed) all hold.
  `PATCH .../sso` is only partly open to it: `operatorHeldSSO` refuses a change to `adminGroups`, `memberGroups`,
  `viewerGroups`, `groupsClaim`, `emailClaim`, `linkByEmail` or `autoCreate` (`403`, naming each, nothing stored),
  because through them someone with an account at the provider could sign in as an admin, demote one or take over an
  account. A review caught this; the owner's browser is not held to it, and a whole set sent back with those fields
  as they are is accepted (`TestAnOperatorTokenCannotChangeWhoSingleSignOnMakesWhat`).
  `TestTheRoutesThatTakeAnOperatorTokenAreExactlyTheOperatorList` reads the route table and fails if the wrapper and the
  list disagree, or a route runs with a role other than the one it asks for.
- **Audit.** Every call, refused ones included, writes `operator-call` (source `operator`, user the owner's) with the
  token's name, method, path without its query, and status. `eventSource` says `operator`, so `user-role`,
  `user-disable`, `user-revoke` and `sso-settings` carry it with the token's name where a browser's carry a person's.
  `GET /api/version` lists `operator-token`.
- **UI.** **Admin → Operator tokens** (`AdminOperatorTokens.svelte`, owner and accounts only): a name, an expiry
  (starts at 90 days), the token shown once with a copy button, the list with last use and end, and Revoke behind a
  confirmation. `events.ts` words the three new actions.
- **Docs.** `docs/operator-tokens.md`, with links from the Backups and Single sign-on pages, the README and
  `SECURITY.md`.

Checked. New Go tests in `internal/store` and `internal/api` (`operator_tokens_test.go`) and `web/tests/admin-operator-tokens.e2e.mjs`.
Each rule was removed once to see a test fail: the list check in `operatorAuth` (`TestAnOperatorTokenWorksOnNoRouteOutsideTheList`,
`TestAnOperatorTokenCannotMakeOrRevokeOrListAnyToken`), the role (`TestAnOperatorTokenNeverMakesAnOwnerOrAnAdminOrTouchesOne`),
the audit row (`TestEveryOperatorCallIsInTheActivityLogUnderTheTokenNameAndNeverItsValue`), the `operator` source, expiry,
revocation, the owner check, the hand-over and reset revokes, and `--drop-tokens`.

Not done, on purpose. The fence's raise, lift and readdress stay browser only. The token cannot list copies; a personal
token still reads `GET /api/v2/admin/backups`. Nothing in `cmd/reet` sends an operator token yet.

Where the brief was loose. Its commit `808cfd56` is not in the shallow clone this was built from, so the behaviour was
read from the source. `PATCH /api/v2/admin/sso` asks for the owner, as the copy routes do, so it runs with the owner's
role too, though it is not a copy route, which is why it needed the limit above.
