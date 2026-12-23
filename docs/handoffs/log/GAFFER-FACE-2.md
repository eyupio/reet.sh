## GAFFER-FACE-2: Gaffer's face stops as soon as the browser asks for less motion (23 December 2026)

Why. `phone-gaffer` went red on two pull requests after GAFFER-FACE-1: `gaffer-variety.e2e.mjs` found six animations
running straight after reduced motion was switched on.

Cause. The face stopped only through its `still` class, which the page sets when it hears of the change, a few frames
after the browser has applied it. His other animations have a `prefers-reduced-motion` rule in the stylesheet and stop at
once. He did always stop, within three frames in the case that was caught.

What changed. `gafferRig.css` has the same rule. `gaffer-artwork.e2e.mjs` takes the class away on a reduced-motion page and
checks that no part has a transition left; it fails every time without the rule. `gaffer-variety.e2e.mjs` is as it was.
