## CODE-REVIEW-3: The report's smaller findings fixed (24 December 2026)

**Why.** `CODE-REVIEW-2` fixed the findings that mattered and left the smaller ones, each true. These are they.

**What.**

- `privateSoftwareArtifact` refuses a machine enrolled with a personal token unless it has a control connection. Not the
  token itself, as the report suggests: no machine sends it with this request, so asking for it would refuse them all.
  Connecting needs a live token and revoking one closes the connection, and a machine downloads only while it carries out
  a request that came over it. `Broker.Connected` rather than `Ready`, which is false for a moment at each reconcile.
- `profileSave` compares what a read-only account's save would change, and refuses anything but the display preferences.
  Refusing a field for being there would have stopped every save, since the page sends the whole form. A new field is
  refused until it is added to the list. The page turns the two groups off and says why.
- `objectstore.Get` reads one byte past its limit, and refuses an object that has it.
- `store.ValidEmail` is the check that team notifications had, now used by sign-up, setup, invitations and single
  sign-on too. Accounts that already have an odd address keep it and can still sign in.
- `mcpBrowserTools` and `mcpBrowserCall` both go by `mcpToolsFor`, so a browser is offered what any other connection with
  its role and access is, and can call nothing else. It had a list of its own, which still held the setup tools for a
  read-only account.
- `Store.SetSettings` saves several settings in one transaction, and the five handlers that looped now use it.
- `internal/skillbackup/copy.go` and `internal/ownfolders` had no tests of their own. They have now, and nothing in
  either needed changing.
- `TestAnAskAgainWithAKnownRequestIDReadsTheStartWithoutConfirm` counted what the machine had been asked while the start
  was still asking for its VM. It waits for that first: 18 of 200 runs failed under load before, and none after.

**Checked.** A test for each, failing before its change (the two packages above apart), the touched packages' suites
without the race detector, and the Account browser suites, with the page looked at in light and dark at 1440 and 390 px.

**Not checked.** On dev, and a real machine's download through the mirror.
