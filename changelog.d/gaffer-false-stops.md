- **Gaffer no longer stops every followed session when you save a provider without changing what it may see**: saving a
  Gaffer provider with only a new name or effort, or with nothing changed, used to make every goal on it say "Session
  access, provider or sharing permission changed" and wait for you, in a loop of needing you and following again each
  minute while the agents worked on. Such a save now keeps the goals followed. A save that changes where session data
  goes or what may be sent (the address, model, key, kind, local-only, enabled or what the provider is allowed) still
  stops them for your review, and they now stay stopped until you have reviewed. A passing fault reading the
  controller's records no longer counts as a change of permission, and a goal stopped for access that holds again with
  nothing changed follows again by itself.
