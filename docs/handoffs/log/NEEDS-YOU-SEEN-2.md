## NEEDS-YOU-SEEN-2: the bell keeps the focus while Mark seen is still saving (6 December 2026)

Why. On Home, pressing Mark all seen (or an entry's Mark seen, or answering an approval) in the bell took the entries away
at once, but the bell only moved the focus once the seen requests and the reload had ended. Until then the focus sat on
the page's body, so a keyboard or screen reader user lost their place for as long as the server took. The phone-zoom run
of `home.e2e.mjs` caught it on a slow runner ("the focus did not fall to the page").

What changed.

- `settled` (`web/src/lib/shell/Bell.svelte`) starts the action, then keeps the focus in the list (the next entry, else the
  previous one, else the bell) straight away, and again once the action ends. Home's own Waiting for you already did this
  (`keepWaitingFocus` before and after its requests). Off Home the app's handler takes nothing away early, so the first
  check finds the focus still in place and does nothing.

Checked. With the mock's seen reply held for 1.5 s, the "Mark all seen clears what only needs a look and leaves what asks"
block of `home.e2e.mjs` failed at the focus check before the change and passed after it, and passed with no delay.
