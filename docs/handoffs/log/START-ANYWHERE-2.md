## START-ANYWHERE-2: Start an agent offers the same ways on from every page, and Back keeps the form (30 December 2026)

What [ORDER-EVERYWHERE-2](ORDER-EVERYWHERE-2.md), [ORDER-ANYWHERE-2B](ORDER-ANYWHERE-2B.md) and
[CARRY-TASK-2B](CARRY-TASK-2B.md) left out.

- **Back from Factory opens the form as it was left**, from Home too. `startBack.svelte.ts` holds the one form that went to
  Factory, in the page's memory only. `StartAgentDialog` leaves it there in the shape that a start set up again already uses
  (`again`), so the pages open it the same way. App hands it over on Back, only to the address it was left at. It is dropped
  once the work goes on in Factory, also when New Factory outcome stays open on its results, and when the person signs out. YOLO and the trust tick are not kept.
- `again.left` holds what a start would not say. The Project and Folder fields as they stood: without them a form with nothing
  chosen, or with **Type a path…** and no path yet, came back on the home folder, ready to start there. And which of the
  agent, model, effort, source, session and place the person chose, with the defaults that the rest came from, so a project
  picked after Back brings its own. A start that is set up again has no `left`: all it was asked with counts as chosen.
- Forward to Factory from a form that came back takes the words and project it has then, as its button does, in the same
  history entry. From any other form it shows the words last sent, and Back has the form in both cases.
  `DesksPage` answered that Forward by showing the desk list for a moment, which threw the form away; it now ignores an
  address that is Factory's.
- **Save for later and Deliver it as a reviewed change on every page.** Deliver uses `onworkorder`, which App gives only to
  accounts with Factory and Home's board. Away from Home, Save for later opens the board's own `SessionComposer` over the
  form, so it saves the same item; leaving it goes back to the form. A work order reviewed from there goes into the form
  first, with its project, so Back has it. Home still moves to its board.
- **A saved item's card offers Review the work order** when its prompt holds one. Start is still there. With images it is not
  offered, as elsewhere.
- **A reload of New Factory outcome asks** when there are words in it, the outcome's or the task's of the other two routes, or
  an image. An issue's own words can be opened again, so they do not count under either.

**Already right:** a work order in a code fence or after other words is recognised and offered; that it can still be started
or saved is meant, as it is an offer. A desk on Back is on the same running sessions, with its tabs and panes and the tab that
was open; a new part of the desks suite shows it, and passed on the code before this change too.

**Checked:** Svelte checks, 178 unit test files, and with fixtures only the workbench (390 and 1440 px, both themes),
factory-issues, the five desks suites, start-agent, start-agent-source, start-page (with its setup, chat and shell suites),
vm-start, session-board, first-session, gaffer-outcome, work-order, launch, factory-controller, factory-delivery,
gaffer-return and navigation suites. The new parts of the workbench suite, and the question for changed
words in factory-issues, fail without the change each is for.

**Not checked:** a real machine, Factory or phone.

**Not done:** after a reload the words are gone; they are never stored, on purpose. Attached images do not go to Factory or the
backlog. Home's launch bar and the backlog's composer close when they hand a work order over, and Back does not open them
again. A saved item that is no work order cannot be sent to Factory. A start still running its steps on a desk that is left
gets no tab there, as when any desk is left.
