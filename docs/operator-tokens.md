# Operator tokens

Someone who runs a reet.sh controller for other people (an organisation's IT person, a consultancy running one for
another team) wants to automate its upkeep: a scheduled sealed copy and its download, taking a person's access away
the day they leave, setting how sign-in works.

With accounts on, a personal API token cannot do those. The owner's and admins' changes to the whole instance are
refused with `403` and "do this from a signed-in browser", so a leaked token cannot take a copy of the database or
the accounts. That protection stays exactly as it is.

An **operator token** is a narrower credential the owner makes on purpose, for whoever looks after the controller. It
works on six routes and no others, it is never made or widened by a token, and the owner can end it at once.

## Make one

Only the owner, from a signed-in browser, with accounts on: **Admin → Operator tokens**.

- **Name** (required, up to 80 characters). The activity log says which token acted by this name, so give each
  script or person its own.
- **Expires after**: 30 days, 90 days (the page starts on this), 1 year or never.

The token is shown once, when it is made, and only its hash is stored. The list shows each token's name, when it was
made, when it was last used (written at most once a minute) and when it ends. **Revoke** asks first, and the token
stops working at once.

The same is available over the API, from the owner's signed-in browser and never with a token of any kind:

| Request | Answer |
| --- | --- |
| `GET /api/v2/admin/operator-tokens` | `{"tokens": [{"id", "name", "createdAt", "expiresAt", "lastUsedAt"}]}`; the last two are left out when there is none |
| `POST /api/v2/admin/operator-tokens` with `{"name": "nightly copy", "expiresInDays": 90}` | `201` with the token's `id`, `name`, `createdAt`, `expiresAt` and `token`, the one time it is shown. `expiresInDays` is optional, from 1 to 3650; left out, the token does not expire |
| `DELETE /api/v2/admin/operator-tokens?id=3` | `204` |

A token starts `reet_op_`. Send it as `Authorization: Bearer reet_op_…`, or in `X-Reet-Token`. Keep it in a file
rather than on a command line: `curl -H @operator.header …`, where the file holds the one line
`Authorization: Bearer reet_op_…`.

A client can ask whether a controller has this: `GET /api/version` lists `operator-token` under `features`.

## What it can do

| Request | What it does | Runs with |
| --- | --- | --- |
| `POST /api/v2/admin/backups/run` | Takes an instance copy. A body of `{"password": "…"}` seals that copy alone, as [Backups](backups.md#a-password-for-one-copy) describes | the owner's role |
| `GET /api/v2/admin/backups/items/{id}/download` | Fetches a copy (`?format=zip` for the zip form) | the owner's role |
| `PATCH /api/v2/admin/backups` | Sets how copies are kept: schedule, how many to keep, destination, compression, copy password | the owner's role |
| `PATCH /api/v2/admin/sso` | Sets how [single sign-on](single-sign-on.md#changing-them-over-the-api) looks and works: the button's `label`, `passwordLogin`, `defaultRole` (member or viewer), `nameClaim` and `scopes`. It cannot change who is made what; see below | the owner's role |
| `PATCH /api/v2/admin/users` | Changes a person's role to `viewer` or `member`, or disables or enables them | an admin's role |
| `POST /api/v2/admin/users/revoke` | Revokes a person's API tokens and MCP connections | an admin's role |

Each route runs with the role it asks for and no more. The token is not the owner and never acts as the owner's
account:

- It cannot make anyone an admin or an owner, and it cannot change an admin or the owner: the people routes apply
  an admin's limits, and the rule that the owner cannot be changed there by anyone still holds.
- Its entries in the activity log are the instance's own, not the owner's.
- It cannot change who single sign-on makes an admin, or whose account a sign-in reaches. Through the group mappings,
  the claims they and the address are read from, and the switches that create or link an account, someone with an
  account at the identity provider could sign in as an admin, demote one, or take over an account. So `adminGroups`,
  `memberGroups`, `viewerGroups`, `groupsClaim`, `emailClaim`, `linkByEmail` and `autoCreate` stay the owner's, from a
  signed-in browser. A request that changes any of them is refused with `403` and "an operator token cannot change
  adminGroups; do this from a signed-in browser" (naming each), and nothing is stored. A whole set sent back with
  those fields as they are is fine.

A copy run returns the new copy's `id`, which is what the download takes. The token cannot list copies; a personal
token still reads `GET /api/v2/admin/backups` and verifies a copy with `POST /api/v2/admin/backups/items/{id}/verify`.

```sh
# Take a copy sealed with a password the team chose (kept in run.json as {"password": "…"}), then fetch it.
id=$(curl -fsS -X POST -H @operator.header -H 'Content-Type: application/json' \
  --data @run.json https://reet.example/api/v2/admin/backups/run | jq -r .id)
curl -fsS -H @operator.header -o "$id.reetbackup" \
  "https://reet.example/api/v2/admin/backups/items/$id/download"

# The day someone leaves: cut off their access.
curl -fsS -X PATCH -H @operator.header -H 'Content-Type: application/json' \
  -d '{"id": 7, "disabled": true}' https://reet.example/api/v2/admin/users
```

## What it cannot do

Everything else. A request outside the six is refused before the route runs, whatever its own checks say, with `403`
and "an operator token cannot do this; do this from a signed-in browser". That includes anything that reads or
changes the owner's own account, makes, lists or revokes any token (this kind or a personal one), deletes or prunes a
copy, deletes or transfers a person, resets a password, invites people, stages an import, changes the fence, mail or
any other setting, and every read. Reads that a personal token already makes keep working with a personal token.

| Answer | Meaning |
| --- | --- |
| `401` "operator token is revoked, expired or invalid" | The token has ended, or was never made here |
| `403` "an operator token cannot do this; do this from a signed-in browser" | The route is not one of the six |
| `403` "an operator token cannot change adminGroups; do this from a signed-in browser" | A sign-in setting that decides who is made what (listed above) |
| `403` "do this from a signed-in browser" | A personal token on one of the six, as before |
| the route's own answers | A request the route refuses, for example `403` "only the owner can make an admin" |

## When a token ends

A token ends when it is revoked, when it expires, and also when the owner it was made by stops being the owner:

- **Handing over ownership** revokes the old owner's tokens, so they do not come back if the role does.
- **The owner's password being reset** with the forgotten-password link revokes them with the owner's other tokens.
- **A disabled owner**, or an account that is no longer the owner for any other reason, stops them working.
- **Restoring a copy with `--drop-tokens`** revokes them with the personal tokens and MCP connections. Without it a
  copy's operator tokens come across, as its personal tokens do.

## The activity log

Every call a token makes is recorded as `operator-call`, with source `operator` and the token's name, the method, the
path (never the query string) and the status. A refused call is recorded too. Where the route records its own entry
for a browser's change it records that too: `user-role`, `user-disable` and `sso-settings` with source `operator` and
the token's name where a browser's entry has a person's, and `backup-run` and `backup-settings` with the source
`backup` they always have. Making and revoking a token are `operator-token-create` and `operator-token-revoke`,
against the owner.

The token's value is never in an entry, a response after its one showing, an error or the server's log.
