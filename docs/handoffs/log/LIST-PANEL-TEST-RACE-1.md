## LIST-PANEL-TEST-RACE-1: The launcher check on Machines waits for the rows to load before it scrolls (23 December 2026)

Why. `terminal ui (3)` went red once on `main` (7d60289): `list-panel.e2e.mjs` found the Ask Gaffer button over two rows'
menus at 320 px. The same code passed on the next two pull requests.

Cause. The test scrolled as soon as the button could be seen, while the page's data was still arriving. When the rows
moved in the very frame it looked, the button had not moved clear yet; it does so one frame later
(`floatingLauncher.ts` hears of the change from a `ResizeObserver`, then measures in the next frame). Nobody using the page
would see that frame. With the page's requests delayed by up to 0.7 s at random, the page moved during the check on 35 of
49 loads, and the overlap was reproduced both with and without GAFFER-FACE-1, always gone by the next frame.

What changed. The test waits for `networkidle` before it scrolls. With the same random delays the page then moved on 0 of
21 loads. No product code changed, and no timeout was raised.
