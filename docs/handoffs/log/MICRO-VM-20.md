## MICRO-VM-20: a saved project in a reet microVM from Home's launch bar (15 December 2026)

Why. MICRO-VM-19 offered a reet microVM for a saved project in Start an agent only. Home's launch bar still reached
one only through **A repository from GitHub…**. The owner chose a slot of its own in the sentence, after the machine,
for chats and terminal sessions alike. The plan is `docs/superpowers/plans/2026-12-15-micro-vm-launch-bar-saved.md`.

What changed.

- `web/src/lib/launchBar.ts`: `microVMRepo(choice, projects, machines)` is the repository a microVM would clone (one
  saved project with `origin` or `remote`, on a machine where `vmChoice` offers one), and `inMicroVM` adds that the
  person did not choose the machine itself (`LaunchChoice.onMachine`). `sentence()` then has a `runs` slot after the
  machine: "in [a reet microVM]" or "on [the machine itself]". In a microVM there is a branch and no worktree, and
  the note under the sentence says what is cloned and that work on the machine that isn't there is not in it.
  `summary()` (the phone's line) ends "· develop · reet microVM". `withProject` drops `onMachine`, so another project
  starts in a microVM again.
- `web/src/lib/launch/LaunchBar.svelte`: the **Runs** slot and its two choices, with a line under them saying what a
  microVM is and when reet destroys it. `start()` hands a microVM start to `startInVM`: `cloneForStart` with `vm` and
  `like`, the bar busy throughout (a step of its own in the stepper, "This can take a few minutes."), then the
  microVM's project is chosen with what the sentence said and `start()` runs as for any project. The base question
  about the machine's folder is not asked.
- YOLO: the yes is forgotten when **Runs** changes, and a microVM start asks "Start this session on YOLO?" once the
  microVM exists, naming it. Nothing about a microVM turns YOLO on.
- A repository put **On the machine** in **A repository from GitHub…** keeps that answer in the bar (`repoChosen`
  sets `onMachine`), so Start does not move it into a microVM. An older test section caught this.
- The line under the sentence was hidden in the phone's Change sheet by the rule that hides the bar's own copy
  (`.rows .checkout` now says `display: block`). That showed "Works in the checkout on main." nowhere on a phone.

Checked. `web/src/lib/launchBar.test.mjs`: where a microVM is offered and where not, the sentence, the phone line, the
machine itself, another project. `web/tests/add-project-github.e2e.mjs`: a saved project starts in a microVM from the
bar (1440 light, 390 dark) with one clone request carrying `like`, the session created in the microVM at the
project's base, Start disabled meanwhile and no question about the machine's folder; the machine itself clones
nothing; a microVM that cannot be made says why and starts nothing; YOLO is asked again for the microVM; a microVM
without the agent starts nothing; one without its skills waits for a second press and makes no second microVM. The
first three sections were seen to fail before the bar changed. `npm run check`.

Rulings.

- The microVM's project is what the bar names after a start ("site (2) at studio · reet microVM"), not the saved
  project it stands for. A second session from there starts in the same microVM, which is what the bar says.
- The Branch list in a microVM is still the machine's own list. A branch that is not on GitHub is found out when the
  session is created in the microVM, as in MICRO-VM-19.
- A project's "open with YOLO selected" still selects YOLO in the bar for the saved project; the microVM start then
  asks for it, as above. It is not copied to the microVM's project.

Left.

- A start with no answer ("We didn't hear back") may have made a microVM; pressing Start again makes another. The
  clean-up destroys the unused one half an hour later.
- Leaving Home while a microVM is made leaves it for the clean-up, as in Start an agent.
- A rail card's **+** on such a project starts a microVM too, with no dialog. Nothing says so before the press except
  the sentence once the card is chosen.
- Several projects selected together still start on their machines: a microVM is offered for one project only.
- The other pages still read a project on a VM as "machine not ready".
- Not run against a real VM.
