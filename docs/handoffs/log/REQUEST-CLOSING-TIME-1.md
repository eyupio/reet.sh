## REQUEST-CLOSING-TIME-1: a waiting request says when it closes (27 December 2026)

Why. Checkpoint C, trial 6: two approvals in a row closed unanswered after five minutes, with nothing on the card to say
they would, and the page then told the person to "resume the goal", which no button is called. In the same trial a tab
that had been in the background showed the last step's buttons until its next read, and a send-back from Ready to merge
started on Merge, which does no work again. The person chose (askme) to fix the page before trial 7.

What changed.

- The controller sends `closesAt` with a session's `pendingPermission` and `pendingQuestion`: when the request first came
  plus `terminalproto.RequestAnswerLimit`, the five minutes the machine already kept (`acpagent` now reads the same
  constant). A machine that reconnects sends its open requests again, and a restarted controller reads them from the
  stored transcript; neither moves the time (`chatLog.asked`).
- `ClosesIn.svelte` counts it down on the approval card (Factory, Home, the bell), the question on Home and both cards in
  the session. The last minute is in the warning colour. The limit itself is unchanged.
- The Factory page reads again when its tab is shown again, where nothing on it would be lost by a read.
- **Send back…** starts on the code from a merge or a verify (`sendBackStage`), as the delivery review does. Every stage
  is still offered.
- On the Factory page a note that says "resume the goal" says "have Gaffer look again", the button's name. The
  controller's own notes are unchanged: other surfaces and connected agents read them.

Tests. `TestAWaitingRequestSaysWhenItCloses` fails without either half of `asked`. `factory-pieces.e2e.mjs`: the countdown
at 1280 and 390 px, a tab that comes back with the clock stopped, and the send-back's first stage; all four fail on main.
`home-waiting` covers Home and the bell, `chat-claude` the session card.
Unit tests for the words, the stage and the note.

Known. The countdown uses the browser's clock against the server's time. An older controller sends no time and the card
then says nothing, as before.

Not checked. A real expiry on a machine: checkpoint C carries on with this once it is deployed. No microVM code is touched.
