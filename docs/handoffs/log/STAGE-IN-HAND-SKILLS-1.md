## STAGE-IN-HAND-SKILLS-1: the stage in hand can change its skills, a running worker can be sent one, and a part can be named over MCP (5 December 2026)

Why. A stage could have its skills changed only while it was pending and after the stage in hand, so the stage that
mattered most (one being tried again or sent back) could not be given a skill, and a worker already running could not be
sent one. `reet_choose_stage_skill` refused every part of a split stage, because the parts share a name.

What changed.

- The editable rule for a Factory stage (`buddyScope`, `internal/api/skill_buddy.go`) is: the outcome and pipeline are
  not archived, the stage is not done, and it is the stage in hand or one still to come. The stage in hand takes a skill
  for its next start (tried again or sent back); a session that is already running keeps what it started with. A refusal
  says which of three things it is: `This stage is done, so its skills cannot be changed.`, `This pipeline is archived.
  Bring it back before changing its skills.` or `This outcome is archived. Bring it back before changing its skills.`
  The recommendations answer carries it as `refusal`, and the page shows it in place of `This stage has already started.`
- `buddyPlace.nextStart` (the stage is the one in hand and not pending) and `buddyPlace.live` (it is also running, and the
  pipeline has a session and a conversation) are in the recommendations answer as `nextStart` and `live`.
- New action `"sent"` on `POST /api/v2/skill-buddy/choose`, with `requestId` (32 hex), accepted only when the place is
  `live`: the choice is made as `selected` is (same limits), the guidance is sent with `TellPipelineAgentAsSeen` for the
  stage chosen, the receipt becomes `sent` (`SkillBuddySentFor`, new, which `SkillBuddyPreparedFor` turns to `prepared`
  at the next start), and the event `gaffer-pipeline-agent-told` carries `skill`. When the tell fails the stage keeps the
  skill and the answer is `<Name> is kept for this stage's next start, but could not be sent to the running session: <why>`
  with the tell's own status. `sent` reads as chosen everywhere `prepared` does (`heldState`, inspect, the page, the
  insights totals).
- The page: after a choice on the stage in hand the note is `Selected. Used when this stage starts again; a session that is
  already running keeps what it started with.`; with `live` the preview has `Send to the running session`, whose note is
  `Sent to the running session, and kept for this stage if it starts again.`
- `reet_choose_stage_skill` takes `part` (string, optional). With more than one stage of that name and no part it answers
  `More than one stage of that pipeline is called “code”. Pass part, one of: api, web. Nothing was changed.`; a part on a
  stage that has none is refused. The tool count does not change; `mcp_tools.json` was regenerated. It does not send to a
  running session: that is the page's action.
- Docs: `docs/skill-buddy.md` (Remove works until the stage is done; the stage in hand; Send to the running session),
  `docs/mcp.md`, `docs/factory.md`.

Folded in from review of earlier tasks.

1. `TestAFullStageSaysItHasTwoSkills` pinned nothing, so its last assertion could not fail. It now pins the third skill
   and requires its row, with `cannotLoad` equal to `This stage already has two skills. Remove one to use this.`
2. `buddyFlagUnloadable` puts the two-skills and does-not-fit sentences on a row only when the place is editable: a done
   or archived stage cannot have a skill removed, so "Remove one to use this." would mislead
   (`TestADoneStageDoesNotTellYouToRemoveASkill`).
3. `TestPathwayProblemsUseAPersonsWords` has a case for `templateSkills`: a `library:` id that is no longer there is
   refused when a pathway is saved (422) with `That skill is no longer in your library.` and no storage text.

Tests. `TestTheStageInHandTakesASkillForItsNextStart`, `TestASkillSentToTheRunningSessionIsKeptOnTheStage`,
`TestChooseStageSkillByPart` (Review Focus 5), `TestMCPChooseStageSkillTakesTheStageInHand`,
`TestSkillBuddySentReceiptIsPreparedByTheNextStart` (store), and a case for each note in
`web/tests/skill-buddy.e2e.mjs`. `TestSkillBuddyFutureStagePinsReviewedGuidanceAndRefusesRunningStage` was renamed
`...RefusesADoneStage` and the cases that asserted the old rule were changed.

Left as it was. The refusal a failed tell gives is the tell route's own sentence, which for a missing grant names MCP
session access; it is not reworded here.

Review fixes. A worker that cannot take the message (waiting for approval, changing settings, channel down) answers the
tell with no error and a `blocked` receipt; `buddySend` now treats a `blocked`, `uncertain`, `removed` or `failed`
receipt as a failed send (409, the same sentence, the receipt's own reason) and leaves the skill `selected`, not `sent`.
Sending the same `requestId` twice queues one message. `nextStart` is now true only when the stage is also editable.
On the page, one request id is kept per skill and context until the server answers (a timeout keeps it, so the next
click repeats the request; a refusal or success clears it), and **Send to the running session** shows only for a skill
that is `selected`, never for a `prepared` one or one not yet chosen.

Second review fix. The page dropped the send's request id on any answer with an HTTP status, so a 502 or 504 that came
after the server queued the message made the next click a second send. It now drops the id only on a 4xx other than 408
and 429, and keeps it for a server error, a 408, a 429 and a lost connection. `buddySend`'s own 500 (`<Name> was sent
and is kept for this stage, but its receipt could not be saved.`) needed no change: a repeat with the same `requestId`
makes the same choice again (the stage's copy is replaced, not added), the tell is answered from the stored message by
its id (`WorkerMessage` compares the text and returns the receipt), so nothing is queued twice, and the receipt is
written then (the repeat case in `TestASkillSentToTheRunningSessionIsKeptOnTheStage` covers that path). Found while testing it: after a failed send the page read the list again, and that good
read cleared the failure's reason, so a failed send said nothing; the reason now stays. `web/tests/skill-buddy.e2e.mjs`
answers the first send with a 502 and checks the reason is shown and the repeat carries the same `requestId`.
A receipt whose delivery is `uncertain` (the instruction may already be with the worker) now answers 409 with the code
`send_uncertain`, and the page keeps the request id for it as it does for a server error, so the next click is answered
from that receipt by `WorkerMessage` rather than sent under a new id; a `blocked`, `removed` or `failed` receipt is a
definite refusal and gets a new id (`TestASendThatMayHaveArrivedIsMarkedForTheSameRequest`, and a 409 case in the e2e).
