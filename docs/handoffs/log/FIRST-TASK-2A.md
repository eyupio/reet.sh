## FIRST-TASK-2A: Offer a useful first task after the guide's read-only look (19 December 2026)

Stage 2A of [the roadmap](../../roadmap.md). The first-session guide keeps its folder check. After the first reply it
offers three read-only tasks (explain the project, explain how to run its tests, suggest improvements) and Describe my
own task, which also sits beside Ask so the look can be skipped. Each opens the existing Start an agent dialog with the
task in its opening prompt (a new `initialPrompt` prop) on the guide's machine and, when the guide looked in a project,
that project. Nothing is sent until Start, so the dialog's project, trust, YOLO, VM and model choices apply unchanged.
No launch request, permission, VM control or stored preference changed. The guide's existing handling of a machine
that is not ready, no agent installed, terminal-only agents and a missing sign-in already covered 2A's guidance cases,
so it was left as it is.

Web build, Svelte checks, the first-run unit tests and the first-session and workbench browser suites passed, with
captures at 1280 light and 390 dark. The home-waiting suite failed now and then on its Gaffer launcher overlap check on
this branch and on `main` alike; it is recorded in [the flaky-test ledger](../flaky-tests.md). No real agents,
providers or VMs were used. First-time user observation (checkpoint A) remains open.

Found for stage 3: the guide sends its look with `dir` only, while Start an agent sends `projectId` for a project, so
the look in a project is not listed under that project.
