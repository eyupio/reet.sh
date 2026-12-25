## START-PAGE-5: What the start's page had left open (25 December 2026)

Follows [START-PAGE-4](START-PAGE-4.md). Of its "Still open", these are done: the yes for code that was edited seconds ago, a start that a
restart ends, the bell, the desk's form, and the moved project whose new machine has no chat.

What changed.

- A server that closes tells of every browser's start that it ends or that had just failed (`tellOfStart`), before the store closes. The link
  goes to `/sessions` alone: the start is gone by then, and with a machine in it that page opens the first session running there.
- A failed or paused start of the browser waits on Home, in the bell and in the title (`startCards` in `whatWaits.ts`). It is a `NeedCard` with
  `start: true`: its `sessionId` is `start:<id>`, which must never be sent as a session's. A failed one leaves once its page was read, which
  the server says as `seen` on the start; `followStart` tells the bell to read again.
- A post for a saved project in a new microVM names the code that the form showed (`code`). With YOLO or trust, other code, or a project that
  is on another machine than the post's, is refused with `other_code` (`codeRefusal`). The form then reads that project again (`readCode`) and
  lets go of both. It does the same when a start on the machine itself is refused with `project_folder_mismatch`; one for the microVM from
  before (`op.kept`) has its own way, which goes for the same code and keeps both.
- A project that moved to another machine keeps what was chosen for it in the form, such as **Copy my folder** (`moved`).
- A desk passes `terminalFirst` to the form.
- **Sessions** beside 'Change the setup' opens another tab, on the page and on a desk's line: the choices are in that page's memory only.

Worth knowing.

- `code` is empty from a page that was open before an update, and is not compared then.
- In the form `reread` wins over the page's list only until that is read again: a list may know more by then, as an edit clears a project's
  remote until its machine has said it. A desk reads its list once, as the form opens.

Still open, for a person who uses reet.

- A server that is killed (or runs out of memory) tells nobody of the starts it had.
- A failed start whose page was read by one browser leaves the bell in all of them.
- The rest of the list in START-PAGE-4.

Checked: the server's 313 tests of starts, sessions and closing with `-race` (the whole Go suite is left to CI); the web client's unit tests
and type check; and in Chromium `start-page`, `vm-start`, `start-agent`, `desks`, `home-waiting`, `home` and `attention-contract`. One
independent review of the change: its findings are in it. Pictures of Home, the bell and the refused form were looked at, light and dark, at
390 px and 1440 px. Not checked: a real restart of a server with a start under way, real microVMs, Safari, Firefox, a phone in the hand, and
a screen reader.
