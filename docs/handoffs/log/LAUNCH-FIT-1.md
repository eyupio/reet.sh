## LAUNCH-FIT-1: The launch pages fit a laptop, and their buttons stay in view (22 December 2026)

LAUNCH-WORKSPACE-1 put the action row after the content, never pinned. With a real account (a saved crew, several
projects, a machine that makes microVMs) the page was longer than the window, so the button was often the thing out of
view: at 1440x780 Start an agent was 247 to 399 px too long and Confirm 1,161 px. The owner chose a pinned bar, so that
rule is reversed.

`LaunchPage.svelte` owns the bar as three global classes. `.launch-foot` is the row, `.launch-say` the text about what
will happen, `.launch-actions` the buttons with whatever blocks them. On a phone the row is `display:contents` and only
`.launch-actions` is pinned, above the tabs, so the text stays in the page and the bar is one or two rows. In a window
480 px high or less (a phone on its side, or with its keyboard up) nothing is pinned. A sticky element is held inside
its grid area, so a bar must be the last child of a flex column, not a cell of `.compose` or `.work-grid`.

The rest is less height for the same facts: labels beside choices, hints that span a pair of fields, permissions in the
side panel on Confirm, and two folds. The stages on Confirm are folded when there is more than one pipeline, but
`checkedOn` opens them when the plan check answers with another agent, model or effort than the one chosen: nothing else
on the page says so before the start. `RunsChoice` and `LatestCodeChoice` are shared with the launch bar, the composer
and plain terminals, which get the tighter rows too.

A page wider than the phone takes a pinned bar with it, so two old faults of that kind are fixed at their source: a long
stage name in `PathwayChoice` and a long address in `AgentPrompt` now wrap. On the hand-over step **Copy the prompt** is
the main button, inside the form, so on a phone it is pinned by itself until the page reaches its place. The bar clears a
home indicator where there is no tab bar under it.

At 1440x780 every ordinary state of both pages now fits. Still longer than that window: Advanced settings when open, a
Confirm with long warnings, and a crew with an agent the machine lacks (by a line). At 1366x650 the pages scroll by up
to about 210 px with the button in view; a phone still scrolls. The plain terminal and session chooser pages were left as
they are. Checked in Chromium with made-up accounts, light and dark; not on a real phone or with its keyboard.
