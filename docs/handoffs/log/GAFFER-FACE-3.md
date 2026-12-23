## GAFFER-FACE-3: One more check that Gaffer's face holds still by the stylesheet alone (23 December 2026)

Why. GAFFER-FACE-2 stops the face at once under reduced motion and checks it on the progress card, in
`gaffer-variety.e2e.mjs`. The same fix was made here at the same time; this keeps the one part main did not have.

What changed. `gaffer-artwork.e2e.mjs` makes the same check on both drawings, the portrait and the bust, on a page that
asked for less motion from the start. It fails without the rule in `gafferRig.css`. Nothing in the page changed.
