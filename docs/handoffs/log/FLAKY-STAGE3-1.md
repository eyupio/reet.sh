## FLAKY-STAGE3-1: Record the browser failures seen on main during stage 3 (20 December 2026)

While each stage 3 merge was checked on `main`, five browser checks failed once and passed on their pull requests and on later
`main` runs: two `desks` cases, one `phone-chat` case, the phone size in `terminal ui (real)` and one `terminal-workspace` case. None
of those merges changed web code. Each now has a line in [flaky-tests.md](../flaky-tests.md) with what is known. Only the `phone-chat`
cause is known (a toast over the button); it is not fixed here.

**Checked:** `mkdocs build --strict`; `scripts/check-docs.py`.

**Not done:** none of the five is fixed, and none has an owner yet.
