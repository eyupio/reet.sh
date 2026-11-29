## GAFFER-WIDGET-REVIEW-1: The Gaffer chat widget after a design critique and a technical audit (2026-11-29)

A critique (24/40) and an audit (13/20) of the floating Gaffer widget, measured in Chromium at 1440, 768, 390 and 320 px
in both themes, found five things to fix before anything else. The owner chose to fix all of it, to lift the panel
above the composer rather than dock it as a column, and to move the layout controls into Chat options.

- **Approve was unstyled.** `class="primary"` matched nothing (the rule is `.btn.primary`); Approve and Decline are now
  `btn primary` and `btn` (`GafferChatWidget.svelte`).
- **The open panel covered the session composer's Send.** The dialog now uses `keepLauncherClear` too, and
  `--gaffer-floor` is `var(--launcher-clearance, var(--gaffer-rest))` for launcher and panel alike, so the panel rests
  above any `data-floating-clearance` dock under it and gets shorter if it must.
- **The layout row is gone from the panel.** Size, side and snap back are in Chat options (not shown on a phone or in
  full screen, where they do nothing). `gaffer-widget-ux.e2e.mjs` reaches them there and checks the panel clears docks.
- **Dark focus rings were 2.66:1.** The widget's rings use `--focus`; the pending tool border, the follow dot and
  pressed borders use `--accent-text`.
- **Replies were silent to a screen reader.** A hidden `role="status"` line says what a streamed turn became, or that
  Gaffer asks to use a tool. It is set only from the stream, so opening a saved chat announces nothing.
- A failed last turn has "Try again" (`send(undefined, prompt)`: the prompt is sent as it was and a draft is left
  alone), and its error carries the "!" mark instead of a bar down one side.
- General chat's subtitle reads "General chat · Factory ›"; only "Factory" is the link, where the whole title used to
  be. "New Factory outcome" in the welcome is no longer the primary button.
- Touch targets: header tools 44 px wide on a phone, the follow bar's Stop, `.quiet` and the tool Result summary 44 px
  high on a coarse pointer.
- `ConfirmDialog` was as wide as the screen on a desktop: the shell's `dialog[data-shell][open]` max-width outranked
  its own 440 px. This was every confirmation, not only Gaffer's.
- Small: "New conversation" is a plus, not a pencil; `WorkspaceDialog`'s backdrop uses `--scrim`; the launcher no
  longer claims `aria-expanded="false"`; the Ask Gaffer entries and Look after say they open a dialog; the phone-chat
  `MutationObserver` reads once a frame.

Not done, and why:

- Text in the widget is sized in px, so a larger root font size does not enlarge it (browser zoom does). The house
  style writes sizes in px; changing one component would not fix it.
- The launcher still passes over list rows while a page scrolls (Skills' Delete at 390 px). Marking every row
  `avoid` would make it jump as the list moves; the page keeps a reserve at its foot instead. Home at 768 px still has
  the launcher over "All session history" at the end of the page.
- The open panel still covers Home's controls beside it; only marked docks are cleared.
- No shortcut opens Gaffer and Escape does not close it from the page: a global key would be taken from terminals.
- The composer field's edge is 1.34:1 against the card, as inputs are across the product (`--line`, `--line-strong`).
- The chip colours behind the avatar in `gafferCompanionAvatar.css` are still literals matched to the artwork.

After review: the panel's clearance counts only a dock in the lower half of the screen (`keepLauncherClear`'s `dock`
option), so a marked region above it, such as a decision under the session header, no longer squeezes the panel
against the top; `gaffer-widget-ux.e2e.mjs` checks it. The announcement line is cleared when a message is sent or a
tool is answered, so two replies in a row with the same words are both announced.

After CI: `stage-follow` failed in CI (not locally) because the lifted panel had moved up whole and covered the stage
tracker it clicks. The panel's top now stays where its preset puts it and only its foot comes up (`--gaffer-lift`), so
a lifted panel covers a part of what it covered before and nothing new.
