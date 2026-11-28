- **Gaffer no longer stops every followed session when you save a provider without changing what it may see**: saving a
  Gaffer provider with only a new name, effort or key, or with nothing changed, used to make every goal on it say
  "Session access, provider or sharing permission changed" and wait for you, in a loop of needing you and following
  again each minute while the agents worked on. Such a save now keeps the goals followed. A save that changes where
  session data goes or what may be sent (the address, model, kind, local-only, enabled or what the provider is allowed)
  still stops them, and they now stay stopped until you allow them again. In the Factory and in the session, **Have
  Gaffer look again** on such a stop now asks whether to allow Gaffer the session again and, if you agree, does so and
  reviews the stage, where it used to answer with an error. Gaffer no longer spends one of a stage's decisions on a
  stop only you can clear. A passing fault reading the controller's records no longer counts as a change of
  permission, and a goal stopped for access that holds again with nothing changed follows again by itself.
