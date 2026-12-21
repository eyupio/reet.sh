## LAUNCH-WORKSPACE-1: Factory outcomes, agent sessions and terminals start on full pages (21 December 2026)

Home and Factory used to have separate containers for starting an outcome. Both now enter
`/factory?outcome=1`. Home stays mounted on an in-app handoff so Back can return to the
same work and focus. Only the project goes into the URL. The unsent brief lives in memory.
Refresh still starts a fresh review. Factory owns history, template selection and the draft
guard. Its background rail pauses during creation. A blocked plan keeps its own readiness poll.

`LaunchPage.svelte` supplies the heading, Back, focus and document layout. A launcher inside
a rail or active terminal moves to the main landmark for its lifetime, keeping the underlying
session connected. The Gaffer shortcut sits in the heading so it cannot cover inputs. The
session chooser, Start an agent and plain terminal settings use the same layout. Explicit
quick starts and Home's separate multi-project launch bar retain their earlier behaviour.

`GafferOutcome.svelte` keeps the existing planning, validation and approval rules. The
external workflows share `factory/AgentPrompt.svelte`, including manual selection if the
clipboard write fails. Inspect full prompt, Advanced settings and crew controls expand in
place. Decisions, limits and trust open beside the review. Adding work directly to a running
outcome and explicit safety confirmations retain their dialogs.

The Chromium fixtures use synthetic accounts and machines. The regression matrix measures
document width, vertical overflow, configuration scrolling and action placement across seven
viewport sizes. See the PR for screenshots, commands and results. No live provider, software
keyboard on a phone, real terminal or microVM was provisioned for these checks.

After the first browser run, the phone Start, Zoom, chat, workbench, terminal lifecycle and VM start checks were updated for the full-page launchers. Home now reads the chosen terminal before closing its launch page, so New terminal still creates and opens the session. Those suites pass locally against the built UI.
