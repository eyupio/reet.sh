## LIST-PANEL-2: The launcher check in list-panel waits for the machine rows (23 December 2026)

`terminal ui (3)` failed on main at 7d60289, in the check that LIST-PANEL-1 added: "covered at 320 px, scrolled 120", with
two rows' More buttons under the floating launcher.

- Cause: the check started scrolling as soon as the launcher showed. The rows, and then what their skills are doing,
  arrive after it, and the launcher moves in the frames that follow. In every hit recorded here it still had its resting
  distance (72 px), and two frames later it was clear.
- Fix: the check waits for the "In sync" filter, which needs both answers, before it scrolls. Nothing in the page changed.

Checked on a build of main: the check's own timing repeated 32 times hit it once (5 of 32 on an earlier build) and with the
wait never in 128. With the suite's four machines, looked at every 10 px of scroll at 390 and 320 px wide, the launcher
covers no filter and no row button once the rows are in (measured on main before #1338, which left its placing alone).

Known limit, not changed: with a dozen machines that report no processor, memory or disk, the rows are 87 px tall and the
launcher has no gap to rest in, so it can overlap up to 16 px of a 44 px More button. The middle of the button stays clear.
