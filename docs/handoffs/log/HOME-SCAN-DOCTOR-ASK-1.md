## HOME-SCAN-DOCTOR-ASK-1: scan and doctor can ask for a server and a token from reet's terminal home (28 December 2026)

Why. Home ran both in its output view, which takes no input. With no server or token, scan failed and doctor only warned,
where the same commands ask from a shell.

What changed.

- `cmd/reet/home.go`: `connectionMissing` gives scan and doctor the real terminal when they would ask before anything else.
  A machine that is enrolled and has no personal token keeps the output view: it does not need one.
- A rejected token is only known once the controller has answered. So the output of scan and doctor offers `t`
  (`mayAsk`, and `RunOutput`'s `again`), which runs the command again in the terminal. Nothing runs again by itself.
- `argValue` reads a flag's value, and `passphraseInFile` now uses it.
- `internal/scan/home_status.go`: `Enrolled`.

Checked.

- `go vet` of the changed packages, and the tests of `cmd/reet`, `internal/cliui` and `internal/scan`.
- The built binary in tmux against a throwaway `reet serve`: scan with nothing set and with no token, doctor with nothing
  set, with a rejected token, then `t` and a new one, and with everything set.

Not checked, and left.

- That an enrolled machine is not asked was seen with an enrolment whose personal token had been taken out by hand. That
  controller refused its scan, so a scan that reports with a machine's own credential was not seen from home.
- Other commands do not offer `t`.
