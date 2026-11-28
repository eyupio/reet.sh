## FACTORY-LIST-ACTIONS-1: The Factory list's cards open the session and put finished outcomes away (28 November 2026)

**Why.** A critique of the list on a tablet found a Running or Finished card offered Details alone: the session was two
taps away, archive two, delete three, and clearing N finished outcomes took 2N taps.

**What changed.**

- `WaitingItem.svelte` takes three optional props. `sessionLabel` links any card to its session when the need offers no
  "open" choice of its own (and the filled button does not already open it). `putaway` is a quiet button after Details.
  `note` is a muted line under the status sentence. Home passes none of them, so its cards are unchanged.
- `Factory.svelte` passes them: the session word ("Open the session", "Read the ended session", nothing for a removed
  session), the account's put-away choice for a finished, unarchived outcome (with the pipeline count when it holds
  several, since putting away is per outcome), and the note for a finished pipeline of an outcome still on the line.
  An archived outcome's card still offers only Details, as the existing suite requires.
- "Archive all N finished outcomes" heads the Finished or stopped section when two or more outcomes in view are
  finished. It calls the archive request once per outcome, in turn; there is no bulk request. It always archives,
  whatever the account's default, because archiving can be undone.
- `PipelineDetail.svelte`: under 600 px the outcome's menu hangs from its button's left edge. It was measured 30 px off
  the left of a 390 px screen.

**Checked.** `gaffer-factory.e2e.mjs` has a new 390 px block (session link, card archive, bulk archive). That suite,
`factory-pieces`, `factory-decision`, `factory-delivery`, `gaffer-factory-session`, `home-waiting`, `home-followups`,
`attention-contract`, `gaffer-outcome` and `gaffer-floor` pass, as do `npm test` and `svelte-check`. The list was looked
at in light at 390 px.

**Not checked.** The menu's new position was not looked at or measured after the change. Dark, a real tablet and the
desktop list (whose items are single buttons, so they gain only the bulk button) were not looked at. A bulk archive
that fails part-way was not exercised: it should report "Archived n of N, then stopped" with the server's reason.

**Added after, from the same critique.**

- A finished pipeline's card on a tablet or phone draws its stages as the small dots the desktop list uses. It saves
  about 24 px a card at 390 px, no more: the caption and the status sentence are kept.
- With archived outcomes shown, Finished or stopped counts them apart ("2 · 1 archived"), so it agrees with the header.
- The outcome's menu names its two ways of putting away as the bar does: "Archive outcome" and "Delete outcome…".
  `gaffer-factory.e2e.mjs` and `factory-pieces.e2e.mjs` now find them inside the menu, since the names are no longer
  unique on the page. `factory-templates` was run too.
