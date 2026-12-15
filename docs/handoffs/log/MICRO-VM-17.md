## MICRO-VM-17: a VM a session runs in is called a reet microVM (15 December 2026)

Why. The owner asked for a better name than "In a VM" on the choice at start, and chose "reet microVM" over "reet
secure microVM": the line under the choice already says what is kept apart, and the name makes no promise the
trust-model text in `SECURITY.md` has not yet made. They chose how far it reaches: the start flows and the names of
sessions, not the Machines page or the command line.

What changed. Words only, in the web client.

- The choice reads "In a reet microVM" in Start an agent and in the launch bar's repository dialog, and its lines say
  "A fresh reet microVM from this machine's template…", "HOST cannot run reet microVMs yet…", "…to start a session
  in a reet microVM", "A reet microVM needs a repository on GitHub…".
- The steps read "Starting a reet microVM on HOST…" and "Cloning REPO in the microVM…". After its first mention it is
  "the microVM": "The microVM is ready, but…", "reet starts a fresh microVM on HOST…" (so reet is not said twice).
- A session's machine reads "HOST · reet microVM" and "HOST · reet microVM, destroyed" wherever sessions are listed,
  and a destroyed one's record says "This microVM was destroyed."
- The three changelog fragments that quote these words, none released yet, say the new ones.

Checked. The words were changed in the tests first (`web/src/lib/vmHost.test.mjs`, `web/src/lib/cloneForStart.test.mjs`
and the browser suites `vm-start`, `vm-session`, `add-project-github`), seen to fail, and then in the source. The
checks that a machine with no VMs "says nothing about VMs" now look for "VM" anywhere, so they catch the new name
too. `npm run check` passes, and so do those suites and `desks`, `sessions`, `home`, `session-board`, `start-agent`,
`session-workspace`, `sessions-phone`, `terminal-phone` and `machine-vm-host`.

After review. The session navigation capitalises a machine's name, so it drew the name as "Studio · Reet MicroVM".
What follows the host's name there now keeps its own letters (`web/src/lib/terminal/SessionSidebar.svelte`), with a
case in `vm-session` that reads the row as drawn and was seen to fail first. The launch bar's new lines from
MICRO-VM-16's review ("The microVM is ready. Reading its details…", "…could not be read yet…", "The microVM stays on
HOST until you destroy it on Machines.") use the name too. The fragment `vm-session-machine` now calls it a reet
microVM throughout.

Left.

- The Machines page (a host's set-up, its list of VMs, destroying one), the command line (`reet agent vm …`) and the
  controller's own sentences in a failed start ("HOST could not start a VM…") still say VM.
- The design (`docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`) still gives the words as "In a VM".
  Part 3 (the Factory) is built from it: use the name from this entry there.
- Earlier handoff entries (MICRO-VM-14 to 16) quote the words as they were when written.
