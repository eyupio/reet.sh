## CODE-ENROLLED-CONTROL-1: a machine enrolled by code never opened its private connection (13 December 2026)

Why. Task 4 of the micro VM spike enrolled a guest with an enrolment code. It appeared on the controller and synced,
and inside the guest both services were installed and verified active, but it never came online and terminal access
stayed off. The controller's log held no private bootstrap request from it at all.

What was wrong. `internal/agenthealth` refused to start private monitoring unless the machine had a personal API token
as well as its id and secret. A machine enrolled by code keeps no token (`internal/scan/agent.go` clears it after
enrolment, and `agentConfig.Token` says so), so the check failed, the error went to the agent's own log, and the
machine polled for skills for ever without a control connection. The only machine the person had was enrolled by
token, which is why it had not been seen. The controller already authenticates the private handshake by id and secret
alone (`privateHello`), so nothing changes there.

What changed. The check asks for the id and secret only. `TestRunAgentRejectsUnsafeConfiguration` listed "no token" as
unsafe; that case is now "no secret", and a new test holds that a machine with no token is accepted and sends no token
header.

Checked. The new test failed before the change with the refusal above and passes after; `go test ./internal/agenthealth/`
and `go vet ./internal/agenthealth/ ./internal/scan/` pass.

Not checked. A real machine enrolled by code connecting after the fix: it needs this build published and installed on
one. The micro VM spike's task 4 is that check.

Next. Once the `dev` build carries this, run task 4 of `docs/superpowers/plans/2026-12-13-micro-vm-spike.md` again and
record the result in `docs/research/micro-vm-spike.md`.
