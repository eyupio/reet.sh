## PASSWORD-TOGGLE-NAME-1: a password field's show/hide button states its state once (24 December 2026)

`web/src/lib/PasswordInput.svelte` changed both the button's `aria-label` ("Show password", "Hide password") and its
`aria-pressed`. With the password shown, a screen reader said "Hide password, pressed": the name says what the button
will do and the pressed state says it is already done. The name already carries the state, so `aria-pressed` is gone. A
toggle either keeps one name and sets `aria-pressed`, or changes its name and leaves `aria-pressed` out.

Nothing changes on screen: no style reads the attribute.

Not done: **Theatre view** in `sessions/SessionScreen.svelte` changes its name and sets `aria-pressed` in the same way.

Checked: `web/src/lib/passwordInput.test.mjs`, seen to fail on the old component, and `npm run check` in `web/`. Not run:
the browser suites, the Go suite (no Go file changed) and a real screen reader.
