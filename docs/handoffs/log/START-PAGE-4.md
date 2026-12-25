## START-PAGE-4: Start an agent opens its session's page (25 December 2026)

Follows [START-PAGE-3](START-PAGE-3.md), from the same [plan](../../superpowers/plans/2026-12-24-session-start-page.md), tasks 7 to 10, its last.
What START-PAGE-3 says of no page posting a start, and of 'Change the setup' doing nothing, is over.

What changed.

- The form (`StartAgentDialog.svelte`) sends its pictures and then posts one start, in place of its own clone, wait and create. Whoever
  opened it goes to the start's page (`startHref`; `openStart` in `TerminalWorkspace`).
- 'Change the setup' opens the form filled in from the start (`formOf`, and `again` of the form), and the new start takes the old one's place.
- A desk shows the steps in the form's place, and a line for a start whose steps were left (`DeskStart` in `DeskScreen.svelte`).
- The first page of Sessions lists starts under way, and those that failed under "Not started".
- `actOnStart.svelte.ts` is the one place for what a page does with a start: watch it, press its buttons, keep what is typed, fill in
  the form. Sessions and the desk both use it.
- The server gives every refused post a code, also where the create route has only a status. The whole view of a start has `askedImages`
  and `askedDir`. A retry with YOLO or trust that would get other code is refused with `other_code`.
- A browser's start that worked is held for a day, as a failed one is (`startKept`), and no longer ten minutes: its page reads only while
  it is looked at. Over 50 ended starts of an account, the first to go are a browser's that worked more than ten minutes ago with nothing for
  their person to see to, then those that no browser asked for, then a browser's, the oldest first in each (`forget`).
- The help pages say all this to a person: [Start an agent session](../../start-agent-session.md#after-you-press-start).

For parts 4 (the terminal) and 5 (the Factory).

- `StartSteps` with `frame="terminal"` draws the steps in the terminal's colours, today for an agent in a terminal. It has a name and words for the
  step `shell`. `standIn` makes the session that the page draws from while there is none, and `openStart` opens a start in Sessions without a reload.
- A third page that shows a start uses `actOnStart.svelte.ts` and copies nothing.
- Home's launch bar and first session guide, the backlog, the composer, a desk's shells, Continue in a new microVM, the plain terminal and the
  Factory's clone still use the create route and `cloneForStart`, with the progress they had.
- `serveStarts` in `web/tests/helpers/starts.mjs` refuses as the server does, so its machines need capabilities. `machines` and `projects` may be
  functions. A suite with its own session listing passes `sessions: null`.

Worth knowing.

- One press is one request id. It is kept, with the exact start, while the outcome is not known: no answer, or a 5xx without a code, which
  is a proxy's. Any other refusal is certain and lets go of it, but after such an answer only one with a code does. So a new refusal of the
  server needs a code.
- Every `await` between the press and the line that sets `operation` ends in `stopped(pressed)`: what the person pressed Start for may have
  moved meanwhile. A new one needs the same line.
- What only a machine knows (a folder that is gone, a missing sign-in) is said on the start's page. The form asks no machine but for
  the base check.
- Pictures go before the post, under the start's id. The server takes 20 a minute, and the form waits up to 90 s for its turn.
- YOLO and trust are only sent from the person's own yes, which holds for the code it was given for. `codeOf` says which code that is, for
  YOLO, for trust and for whether the microVM from before is used (`kept`). On the server `sameCode` and `hasItsCode` say it for a retry. A project
  that reet made for a start's code and that was moved since is other code.
- A repository "From GitHub" that turns out to be a saved project on that machine keeps the yes: it is the same repository there.
- `takeOver`: for a chat the new start gets all that the old one held, as messages or as its draft, and the old one is dismissed last. A
  terminal has no box, so an old start with something held stays. What could not be sent is the second argument of `onstarted`.
- A start in the microVM from before is posted again once, for a new one, and only after `project_not_found`, `project_folder_mismatch`,
  `project_machine_mismatch` or `vm_destroyed`. That microVM must be among the form's `machines` (`machinesFor`).
- 'Change the setup' reads the start and the projects before it opens the form, and the form goes to the machine its project is on by now.
- A desk's agent gets its tab only while its steps are open (`openStart` there) and the desk is the same (`watching`). `unsent` and `unkept`
  hold text that no chat has yet. A new button or sentence for it goes through `changesSetup` and `unsentStands` together.
- A page says "reet restarted" only of a start that it read within the last minute (`KEPT_MS`). Otherwise the session may have begun: Sessions
  comes first, and 'Change the setup' beside it. A start that names a session is never set up again.
- The workspace's height is only taken while it is on the page (`measure` in `TerminalWorkspace`), and again when a form that hid it goes.

Still open, for a person who uses reet.

- A press that is refused leaves its pictures on the server for an hour, so after about four full tries it has no room for more.
- YOLO's yes stays when another folder on the same machine is chosen by hand.
- Eight starts under way push the running sessions off the first page of Sessions.
- A post that the server still checks after the form's 15 seconds can race the next press.
- The next thing to do: an edit to a project is seen after up to 15 seconds, and until then a start in a new microVM can take the new code
  with a yes for the old. A request that is held and sent again keeps its yes too. The post would name the code that the form showed, and
  the server would compare it.
- A project that is linked to the start and was edited since keeps the yes.
- After a project's folder was edited its repository is not known until its machine reports, so a clone asks for the yes again.
- When a moved project's new machine has no chat, the form turns to the terminal and does not say so.
- A message whose answer was lost twice may be both queued and in the box. A draft over 32 KiB is in memory only.
- When the old start cannot be dismissed it stays listed, with messages that the new one has too.
- 'Change the setup' needs the projects to be read, also for a start without one.
- Lines on a desk of older starts, and text that the browser cannot keep, go when a second desk is left.
- One start open on a desk and on its own page in another tab can put the same text twice in the chat's box. A draft that twenty newer
  ones or a sign-out pushed out counts as handed over.
- After a restart nobody is told of a start whose page was closed, nor of one that had failed, and its prompt is gone. A notification needs
  something stored, and is a follow-up of its own.
- "reet restarted" can still be untrue of a start whose session began within a minute after the page last read it.
- A failed start on a desk's line is not watched: once reet has let go of it, the line still says to open it.
- The next desk's 'Change the setup' can open the form while the stop still goes on. A stop that ended while the page was hidden for more than
  a minute is said as any start that reet no longer holds, with the way to Sessions, though it left no session. A start that is stopped
  with nothing typed closes its steps on the desk without a word.
- A server that is killed during a clone leaves the clone with no record. The next start of that repository takes it over.
- The bell says "Nothing needs you." while a start has failed or waits. The notification is counted in the menu.
- A second page on a failed start does not notice that it was tried again elsewhere. Pressing there starts nothing.
- A desk's form begins on Chat for an agent that has one, and a desk shows terminals only.

Checked: an independent review of each task and of the whole, the findings fixed, nearly all with a test that failed first. `npm run check`.
The whole Go suite with the race detector, on `f04c295c`.

All browser suites run in the checks of the pull request.

Tried on 25 December 2026, on `a9be2bd3`, against a real server, a real machine process and the relay, on one computer, in Chromium: 30 agent
starts, no agent twice, every prompt and every queued message once and in order. A folder and a clone, terminal and chat; the page closed
and opened again; a failed clone, Try again and Change the setup with pictures; Stop; the server stopped, and killed, during a clone; a desk
and Back; a start opened again 11 minutes after it worked. The agent was a stand-in program and GitHub a folder on the disk.

Not tried: a microVM, the skills step, a question, a machine that goes away, Safari, Firefox, a phone, a screen reader.
