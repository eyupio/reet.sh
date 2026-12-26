## FACTORY-START-1: A Factory outcome shows how it starts (26 December 2026)

Follows [FACTORY-START-0](FACTORY-START-0.md): part 5 of
[the design for starting a session](../../superpowers/specs/2026-12-23-starting-a-session-design.md), whole, and the last of it.

What changed.

- A pipeline's record keeps the steps of its microVM (`vm.steps` and `vm.repo`, `StartStep` in `internal/store`), told by `PipelineVMs.Make`
  as the clone goes on. `settleSteps`, called with every write of an outcome, ends the step at work when its pipeline has a session, fails, is
  stopped or is put back in line, and begins afresh on another try. A step is saved without raising the outcome's revision
  (`SaveGafferVMStepsFor`), so no button is refused for it.
- A pipeline that waits for another's microVM says so (`turnNote`). **Stop starting sessions** starts nothing more, also while a microVM is
  made: what the making came to stays on the record, and Try again goes on from it. After half an hour without use such a microVM is shut down
  with its disk kept, and the scheduled clean-up counts its days from then (`LeftUnstarted`).
- The browser turns the record into the start that parts 3 and 4 draw (`pipelineStart.ts`): `StartLine` in the list, `StartSteps` with
  `columns` in the detail (`PipelineStart.svelte`), and `StartSaid`, taken out of `StartSteps`, for a screen reader. The server's clock is
  `serverClock.svelte.ts`, for these and for a session's start. The page reads every two seconds while something starts.
- Start leaves the form for the Factory, on the first pipeline (`onopen` of `GafferOutcome`, `openStarted` in `Factory.svelte`). The
  results step is still there for an outcome that an agent controls, with its prompt to copy, and for a work order with a ticked Tell or Send
  back.
- A stop that comes after the launch was sent no longer says "Not started" of that pipeline, but that its session may still start. On the
  machine itself nearly every stop is such a one.
- The help pages say all this: [While a pipeline starts](../../factory.md#while-a-pipeline-starts). Two older sentences there were no longer
  true and are put right: New Factory outcome picks a microVM first where there is one, and over MCP `each_in_vm` decides.

Worth knowing.

- `starting` in `factoryList.ts` decides the chip, the band and how often the page reads. The saved state is still `waiting` while a microVM is
  made; `vm.state` is `waiting` where nothing is at work on it.
- Only the band of the pipeline that is open tells a screen reader of its steps. The list has no live region, as several pipelines would talk
  over each other.
- Two rules decide what a stop leaves: `setUnlessStopped` for everything before a launch is sent, and a launch that was sent is taken up. In
  the store the pipeline is still `waiting` or `starting` after a stop; `settleStoppedOutcome` makes it `cancelled` for whoever reads it.
- Pipelines that Gaffer proposes and that are added on the page itself keep their notice: the person is on that outcome already.
- In `openStarted`, `pushed` says whether ‹ Factory goes back in the history. It does where the form was opened over the list, and not where it
  was opened over a chosen pipeline, as in a wide window that is made narrow afterwards.
- Back makes the browser put the list where it was, after `popstate`. `returnTo` scrolls to the pipeline a frame later, or that would undo it.

Still open, for a person who uses reet.

- **Try again** makes another microVM where reet knows that the kept one has gone (`retryPipeline`). reet is not told of one destroyed with
  `reet agent vm destroy` on the machine itself, so Try again still goes back to that one. Where a launch sent there was never answered, it
  takes one press more: the first finds out what became of that launch.
- A microVM that a restart of reet left half made goes after about an hour. Try again after that, on a machine with no free place, fails once
  in place of waiting for one.
- After reet restarts, a pipeline further back in line can say for up to a minute that its machine is not connected, though it is back: its
  sentence is only written again when its turn comes.
- An outcome that was starting when a controller was restored from a copy keeps the step it was at in its record. The page shows nothing of it.
- A pipeline stopped just before a later stage says "Not started: this outcome was stopped first.", though its first stage is done.
- A form that was reloaded before Start leaves one press of Back that does nothing on a phone.
- After Start the Working section is open; after a reload it is closed again, with the pipeline still chosen.

Of the design, still open: the check by hand on a machine with microVMs (an agent, a terminal, and an outcome of two pipelines, with the page
closed during each clone). The lists of what each part left are in [START-PAGE-4](START-PAGE-4.md), [START-PAGE-5](START-PAGE-5.md) and
[START-TERMINAL-1](START-TERMINAL-1.md).

Checked.

- Each task's own tests as it was built, nearly all seen to fail first. The first five tasks had an independent review each, and the whole
  branch had one after the sixth: what matters is fixed, and some small things were left. The fixes after that had one too. The one
  change that it asked for (`launchSent` before `startedNothing`) was tried by its reviewer, and not read again.
- With `-race`: all of `internal/store` and `internal/gaffer`, and the tests of `internal/api` with Start, VM, Pipeline, Outcome or Factory in
  their name, again after the last fixes but for `internal/store`, which they do not touch. `TestAVMDestroyedWhileItsStartWaits` failed once
  there; it does on `main` too, and is in the [list of unstable tests](../flaky-tests.md) with its cause.
- The unit tests of the web client and the type check.
- 24 browser suites on one build, in Chromium: those of the Factory and its form, Home, desks, and a session's and a terminal's start. After
  the last fixes nine of them again, on one build of the last code: `start-page`, `gaffer-factory`, `gaffer-outcome`, `factory-delivery`,
  `factory-templates`, `work-order`, `terminal-start`, `vm-start` and `home`. `desks` fails at its command bar when `REET_UI_SCREENSHOTS` is
  set, on `main` too; without it, as in CI, it passes.
- By hand in Chromium, with a real server and one connected machine whose agent and model were stand-ins, at 1440 and 390 px, light and dark,
  and once with reduced motion: two pipelines on the machine itself, a reload while the first starts, a start that failed and Try again, and
  Stop starting sessions. The list at 600, 820, 1100 and 1250 px on the tests' fixture.
- The same for two pipelines in microVMs, but with the Go tests' stand-in for the machine: reet restarted during the first clone, a stop during
  the second, and Try again after it.

Not checked: a real microVM, Safari, Firefox, a phone in the hand, and a screen reader.
