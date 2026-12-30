## YOLO-GAPS-3B: a restored chat says what its machine did, and the pages say YOLO is off before the press (30 December 2026)

The recorded gaps of SMALL-FIXES-4, YOLO-SETTING-3B and YOLO-RESTART-3B.

- **A machine's own switch off for a restart and on again** left the chat saying YOLO for good while its agent asked.
  `BeginRemoteConnectionFor` now takes a machine's chats off YOLO as it connects as a new process with the switch off, so
  the label is right at once, idle or not. The mark (`yolo_recheck`) stays: `settleYoloRecheck` still has the machine
  confirm Ask me before the next message, because the machine reads its switch as it opens each chat, a little after it
  reported it. No third value of the mark and no migration.
- A locked machine, one with terminals off and one that starts nothing report YOLO off whatever the switch is, so they
  change no label. An agent in its own terminal is not restarted, and keeps its label.
- A switch to the agent's terminal clears the mark of such a chat only once it worked: if it fails the old agent goes on.
- **Reconnect** keeps the mark of such a chat, even once it worked: a machine that cannot start the agent keeps its own
  record on YOLO, and one that runs the chat already takes it as it is. The next message has it confirmed.
- `ClearYoloRecheckFor` takes the YOLO value the caller read, so a restart that takes the chat off YOLO in between keeps
  its new mark.
- **Codex:** the notice says "asks you first" only in the two modes that ask the person (`yoloAnswers` on the machine).
- **A setting that could not be read** is `project_no_yolo_unread` with "Try again" everywhere the broker and the Factory
  routes ask it, not `yolo_not_allowed`: `yoloAllowed` in the broker, `yoloRefused` in the API.
- **The pages:** `yoloRule` takes `yoloAllowed` as it comes with the outcomes, so the stage panel, Home's stage details and
  **Approve YOLO** follow it, and `addOnYoloWhy` too. Only `false` counts. A work order added to a run reads the setting
  once, as its dialog opens.
- **Continue on Ask me on a stage that failed for another reason** is right and stays: while YOLO is off, **Try again**
  would be refused for that, whatever stopped the stage before.

**MicroVM code touched:** none. No machine update.

**Checked:** each new Go test fails without its part, and the new browser steps fail on a build without the page changes.
All on fixtures.

**Not checked:** real agents, machines and microVMs, a physical phone, a screen reader.

**Known gaps**
- A machine that restarts while it cannot reach reet, with its switch off, and has it on again before it connects, says
  nothing of it: the chat says YOLO while its agent asks. Its report would have to name the mode of each chat, which needs a
  machine update. The same goes for a switch turned off and on in the moments between connecting and opening the chats, for
  a chat that was recorded as exited when the machine came back, and for one a restart caught on its way from the terminal.
- An idle restored chat still says YOLO where only Settings or the project forbids it. That is true: its agent is on YOLO
  until the next message.
- The start forms, and Factory's run switch before the outcomes were read, still take a failed read of the setting for off.
