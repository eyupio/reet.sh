## SIDE-PANEL-POLISH-1: Home's Projects and the Sessions panel are tidier and easier to scan (27 December 2026)

The owner sent three screenshots (Home's rail open and folded, and the Sessions panel) and called them not clean, clear or
polished. The screens were rebuilt from fixtures first, so each fault has a cause.

Faults found.

- The empty pills on the folded strip were the global `.badge` in `app.css` meeting a class of the same name in `ProjectRail.svelte`.
- The strip drew projects in stored order, not the order of the open rail, with one letter each: four "R"s.
- A card's **+** was laid over its second line. The hidden drag grip kept its width, so names stood in from the text under them.
- Home's group arrow pointed the wrong way: right when open.
- In the Sessions panel "reet microVM" and the Chat mark each wrapped to a line of their own, so a session took four lines.
- A coloured left border on a rounded row drew a curved bracket. Three header bars were stacked above the first session.

What changed.

- Both panels: one column for marks and one for names (a group's projects stand in a little), the same + and ⋯ icons, and the project's colour worn by its own mark.
- Home's card: "idle" is no longer drawn (its spoken name still says it). The reason a temporary project was kept moved from the
  card to its menu, in full; the card says "temporary, kept".
- The strip and the mini rail of sessions show two letters (`monogram` in `home.ts`). The strip follows the rail's order.
- A session's state is never cut for its machine. The machine shortens, then gives way; the tooltip names both.
- A session that needs you has a bold title and an amber mark and state, in the mini rail too, instead of an amber edge.
- **Manage projects** went to the panel's foot, beside **Manage machines**. **Add a project** went to the Projects heading.
- With a mouse, a heading's ⋯ waits for hover or focus, as a session's did. On touch it always shows, now 44 px wide.

Left as it is.

- The Sessions panel's rules stop 8 px short of its edge, where the resize handle is. The panel's scrollbar must stay clear of it.
- A touch tablet's docked panel is narrow (240 px less the grip's 36 px). An open group hides its count there so its name fits.

Checked.

- By eye, before and after, in Chromium against `vite preview`: light and dark, desktop, a touch tablet (1180 px) and a phone
  (390 px), folded, open and hovered.
- 23 browser suites that draw these panels (home, sessions, terminal, desks, launch, projects, start page and others), and
  `npm run check`. After a last change to a focused button's background, home, sessions, terminal-focus,
  terminal-organisation and tablet ran again on that build.
- Three checks are new: `monogram`, the strip's order (`home.e2e.mjs`) and a state read whole in a narrow row
  (`sessions.e2e.mjs`). Three changed with the design: the strip's letters, the kept reason, and an open group's count on a tablet.
- Not checked: a real server, a real phone or tablet, and browsers other than Chromium.
