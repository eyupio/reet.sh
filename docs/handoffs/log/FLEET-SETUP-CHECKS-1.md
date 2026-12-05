## FLEET-SETUP-CHECKS-1: a setup copy checks its files for more credential shapes and says what the check covers (5 December 2026)

Why. The setup copy page said "Credentials ... are never copied", which read as a promise about every credential. What
reet does is check each file for shapes it knows and refuse the read when one matches. The check knew private key blocks
and a short list of token shapes; people also keep other tokens, and passwords written into an approved command or an
address, in the files a copy carries. The page now says what the check does, and the check knows more shapes.

What changed.

- `fleetLooksLikeCredential` (`internal/setup/fleet.go`) is the check a setup copy uses in its three places: the source
  machine's read, the controller's `CheckFleetItems`, and a target's plan (which marks a file `HoldsCredential` so none of
  its lines are quoted in the review). It is the shared skill check plus two patterns: `fleetTokens` (chat, code host,
  payment, package registry and model hub tokens, and signed web tokens), refused in any file; and `fleetSecrets` (a
  bearer value, `NAME_PASSWORD=value` and the like, an address with a password), checked in settings files only.
- The looser shapes are not checked in instruction files (`CLAUDE.md`, `AGENTS.md`): there the same text is nearly always
  a placeholder (`PGPASSWORD=your-password-here`, `postgres://user:password@localhost/app`), and refusing those would stop
  most copies. `kept` in `TestFleetRefusesMoreCredentialShapes` pins which texts pass, and `docs/fleet-setup.md` tells
  people to read what would be copied.
- A target's own file is checked with the looser shapes whatever its kind: a false match there only costs the line diff,
  and the target's lines stay on the target.
- A match still refuses the whole read with today's sentence, naming the agent and file and never the text. An approved
  command that only looks like a secret (`--token=` and eight characters) does the same; the refusal names
  `settings.json`, which is the file to edit.
- No protocol change: the reason `credential` exists already. A connector on an older release sends what its own check
  lets through; the controller checks again after the read and holds nothing.
- Copy: `NEVER_COPIED` (`web/src/lib/fleetSetup.ts`) is now "MCP servers, model defaults and project files are never
  copied. A file that looks like it holds a credential is refused."; `docs/fleet-setup.md` lists what the check covers; the
  comment on `SetupReadFeature` says the same.
- The shared skill check in `internal/skillimport` is not touched.

Checked.

- `TestFleetRefusesMoreCredentialShapes` (ten refused, four kept) failed on all ten refused cases before the change.
  `TestReadFleetRefusesAPasswordInAnApprovedCommand`, `TestPlanFleetNeverQuotesATargetFileThatHoldsAPlainPassword` and the
  new part of `TestSetupFleetRefusesTheSourceAloneAndCredentials` (422 `setup_credential`, names `settings.json`, no
  `readId`, no text) also failed before and pass now.
- `go test ./internal/setup ./internal/terminalproto ./internal/terminalagent`, `go test ./internal/api -run
  TestSetupFleet`, `npm run check` in `web/`, and `web/tests/fleet-setup.e2e.mjs` against a built UI.

Not checked.

- Not tried between two real machines.
- Not built: leaving out only the one file that matched and copying the rest. A read cannot yet list files it left out;
  the note on `fleetLooksLikeCredential` says where that goes.
