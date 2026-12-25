## CI-RELEASE-WEB-1: Three style rules that took minutes to compile (25 December 2026)

Main's `dev` binaries stopped at c4a1403a (24 December, 16:49 UTC). In the `binary release` runs of the six merges after it whose `web` job
started, that job was cut off by its 15 minute limit, so `verify`, `build` and `publish` never ran. No test failed. The job runs the unit
tests, the type check and the build in turn, and the last run that passed had taken 14 minutes.

The time went into one file. Of the 218 seconds that Svelte needed to compile all 328 components, `GafferOutcome.svelte` took 209, and of
those `.work-side .readiness li .btn` took nearly all. To see which elements a rule can apply to, the compiler goes through every ancestor of
every `.btn`. In a snippet it goes on through each place that draws the snippet, so an ancestor is met once for every way that leads to it,
and each further step of the selector multiplies that. The type check and the build each compile the file once.

What changed. `.btn` stands directly in its `li`, so the three rules say `.readiness li>.btn`. The compiler then looks at one parent. The rules
apply to the same button and weigh the same. That file now takes 13 seconds or less.

Worth knowing.

- The rule came with #1320 and grew slower with each snippet and element that was added since. If a build is slow again, time `compile` from
  `svelte/compiler` for each component: all others take 0.3 seconds or less.
- The limits of the jobs are as they were, and no check was taken out.

Checked, on a 4-core machine: the compiled component differs from the one before in those three rules only (same scope hash given to both).
The unit tests, the type check and the build pass, run at the same time: 99, 64 and 33 seconds. The build took about 230 seconds there before,
the type check more than 4 minutes. Not checked before the merge: `binary release` on main itself, which publishes only from there.
