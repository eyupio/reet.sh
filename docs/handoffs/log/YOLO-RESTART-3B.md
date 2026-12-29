## YOLO-RESTART-3B: a restored YOLO chat asks the Allow YOLO setting again (29 December 2026)

- **The gap:** a chat brought back on YOLO by a machine restart asked its project again, but never the server's **Allow YOLO**
  setting, though `docs/structured-sessions.md` said so. NO-YOLO-1 left it for the owner, who chose this.
- **The rule** is in `settleYoloRecheck` (`internal/terminalbroker/project_yolo.go`): the setting is asked after the project,
  before the next message, queued message, steer or terminal view. Either one saying no puts the chat on Ask me with a notice.
  This replaces amendment A4 in [no-yolo.md](../no-yolo.md).
- **The way from the agent's own terminal to the chat** starts the agent on YOLO again and clears the mark, so `switchReady`
  refuses it while the setting is off.
- `yoloSettingOff` tells an unread setting from one that is off: one failed read must not take a chat off YOLO.
- The setting's refusals use the project's codes, `project_no_yolo` and `project_no_yolo_unread`. No migration, no protocol
  change; only the server needs updating.
- **Owner's choice:** a chat already running on YOLO carries on until reet restarts on its machine. Settings says so.

**MicroVM code touched:** none.

**Not checked:** real agents, machines and microVMs, a physical phone, a screen reader.

**Known gaps**
- An idle restored chat shows YOLO until something is sent. If an agent began work by itself after a restore, nothing would
  ask first. NO-YOLO-1 has the same gap.
- With Codex's "Let Codex decide", Codex's own reviewer still decides, so the notice's "now asks you first" says too much. The
  project's notice has the same flaw.
- Turning YOLO on, reconnecting and moving to the agent's terminal still say an owner can allow YOLO when the setting could not
  be read. Nothing is started.
- When the machine's own YOLO switch is off, the machine puts a restored chat on Ask me, apparently without telling the page.
  Read in the code only.
- With the setting off, Factory does not offer **Continue on Ask me**, and shows a run as YOLO while its agent asks.
