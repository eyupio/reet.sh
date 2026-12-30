## REQUEST-AGE-1: a late approval says how long it has waited (28 December 2026)

Finding 25 of [checkpoint C](../checkpoint-c.md). The machine closes a request five minutes after the agent asks. The
controller counted them from when it first heard of the request, so a lost connection was added to the countdown.

- With `acp-request-age-v1` the machine sends how long the request has waited, measured at each send. It is an age, not a
  time: the two clocks can differ. `noteAsked` in `internal/terminalbroker/chat.go` takes it off the time of receipt.
- The controller keeps the age with the event, so a restart shows the same time. An age that comes only with a later send
  is kept in memory: after a restart it is right again once the machine is back and has sent the request again.
- An older controller is never sent the field, also when a failed send is repeated to one. An older machine sends none,
  and its countdown is as before. Nothing about when or how a request closes has changed.

The cause was reproduced both for a request raised while away and for one lost on a dead link; that the trial met exactly
this is likely, not proven. The countdown still uses the browser's own clock.

Other fixes from the trial are in the findings table there.
