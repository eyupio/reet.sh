## GAFFER-FACE-1: Gaffer's face is drawn in parts that move, and replaces the still picture on his own surfaces (23 December 2026)

Why. The person asked for better mascot animations, more of them, and for them to be used where a static Gaffer image
was shown. They chose: rig the existing face (no new artwork), calm and reacting to events, and all his own surfaces but
not the app's general empty states.

What changed.

- **The rig.** `gafferArt.ts` holds paths traced from his own artwork, `gafferFace.ts` the motion as data (moods, loops,
  fidgets, one-shot acts, each a list of `[ms, partial face]` beats) and `GafferRig.svelte` draws it: one rectangle in
  `currentColor` behind an SVG mask, so the dark parts stay truly transparent on any background. Timers step the beats
  and CSS transitions ease between them, so nothing animates while he is at rest. The rectangle takes no pointer events;
  without that it swallows clicks beside him.
- **On a session's card** (`GafferAvatar.svelte`) the rig replaces the still busts, so he eases between phases in one
  element. Twelve full-body gestures still play from the two sprite sheets, each now with its own frame timing. Eight new
  acts use the rig: wink, eyebrow, whistle, yawn, chuckle, straighten-cap, doze and thumbs-up. Concern and attention poses
  refuse the decorative ones.
- **Thumbs up** plays when a turn ends with a handover, no failed step and nothing asking for attention
  (`GafferProgress.svelte`). It skips the five-second gap between gestures, because his "replying" nod always comes just
  before the end. It never plays for history being replayed.
- **The small round face** (`GafferCompanionAvatar.svelte`) takes `size`, `mood` and `lively`. `lively` is off on every
  reply but the newest. It greets a pointer or focus on the button it sits in. New places: chat loading, Gaffer settings,
  sign-in, Factory with nothing in it (only once its setup card, which has him already, is gone), nothing on the floor, and
  an empty job sheet.
- **The launcher thinks while the chat is closed.** Closing the chat stops its stream, so the widget reads the
  conversation every five seconds, only while the panel is closed and a reply is running, and stops at the first failed
  read.
- `gafferStill` (`gafferMotion.ts`) is the one switch for stillness: his own pause, reduced motion, or a hidden page.
- The sprite sheets were re-encoded from 2.5 MB to 0.3 MB together. Four images nothing uses any more were removed
  (`gaffer-companion.png`, `gaffer-companion-sitting.png`, `gaffer-grid.webp`, `gaffer-phosphor.webp`).

Tests. `gafferFace.test.mjs` (every act starts at once, runs in order, ends at rest inside its time, and sets only parts
the drawing has). `gaffer-artwork.e2e.mjs` plays each new act, and checks reduced motion and that he takes no clicks.
`gaffer-variety.e2e.mjs`: a clean finish gives a thumbs up, one with a failed step does not. `gaffer-chat.e2e.mjs`: the
launcher thinks with the panel closed, stops when the reply is done, and the reads stop with it. `gaffer-progress.e2e.mjs`
now looks for the rig where it looked for a picture. Pages were looked at in light and dark at 390 px and 1280 px: launcher,
chat (welcome, replies, loading), Factory (setup, empty, archived floor), job sheet, Gaffer settings and sign-in.

Traps. A class on a part of the rig is a class on the page: `.head` clashed with a suite's `.session-screen .head`, so the
parts have names nothing else uses. The empty Factory box is held to 200 px by `gaffer-factory.e2e.mjs`, which is why his
face there is 44 px.

Not checked. A real phone or a real controller: everything above ran on fixtures in headless Chromium.

To add a performance: add its beats to `GAFFER_ACTS`, its length to `gafferMotion.ts`, its name to `GafferReaction`, and
a line to a repertoire in `gafferPersonality.ts`. `gafferFace.test.mjs` fails if the beats and the length disagree.
