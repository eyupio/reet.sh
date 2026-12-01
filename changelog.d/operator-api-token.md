- **Operator tokens for whoever looks after a controller**: with accounts on, the owner can make a named token under
  Admin, Operator tokens, with an optional expiry, that a script can use to take and download an instance copy, set how
  copies are kept and single sign-on's button and password setting, and change or cut off a person's access, with no
  browser open. It does nothing else, cannot make or end tokens, cannot change who single sign-on makes an admin, and
  never acts as the owner's own account. A personal token is still refused on those routes. It is shown once, listed
  with when it was last used, and revoked at once from the same page; every call it makes is in the activity log under
  its name. `GET /api/version` lists `operator-token` under `features`. See
  [Operator tokens](docs/operator-tokens.md).
