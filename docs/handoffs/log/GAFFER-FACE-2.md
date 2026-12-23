## GAFFER-FACE-2: Gaffer's face stops at once when a device asks for less motion (23 December 2026)

**Why:** `gaffer-variety` failed once in CI, with six things still moving after the switch to reduced motion. The avatar's
own animations are stopped by a media query, but the rig's transitions waited for the `still` class, which comes from a
script that hears of the preference a moment later on a busy machine. In that moment the face could still move.

**What changed:** `gafferRig.css` turns the rig's transitions off under `prefers-reduced-motion: reduce`, as the avatar's
stylesheet does for its animations. The `still` class stays, for the person's own preference and a hidden page.

**Checked:** telling the page of the preference 60 ms late gave the same six moving parts, and none with the fix.
`gaffer-variety` has a check that fails without it. `gaffer-artwork`, `gaffer-progress`, the theme and the face's unit
tests pass.

**Not checked:** Safari, Firefox or a real device.
