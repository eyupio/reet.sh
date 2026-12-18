## VM-SIGNIN-TRIM-1: a VM sign-in is kept without the spaces around it (18 December 2026)

Why. On a live machine a fenced start failed with "CLAUDE_CODE_OAUTH_TOKEN cannot be swapped for a stand-in: the value
uses characters no key alphabet holds". `reet agent vm signin set` kept a value typed at the hidden prompt exactly as
pasted, and a pipe lost only one line ending, so a space or a second line break pasted with a token was kept. Unfenced
starts hand the value as it is, so nothing said so until the machine was fenced.

What changed.

- `internal/scan/agent_vm.go` `vmSecret`: both the prompt and a pipe keep the value less the spaces and line breaks
  around it. Spaces inside are kept (a plain header line such as `ANTHROPIC_CUSTOM_HEADERS` has them).
- `internal/vmegress/fake.go`: a value with a space or line break inside is refused as "holds a space or line break,
  which a key never has", rather than the alphabet sentence. `agent_vm_fence.go` adds "reet agent vm signin set NAME
  sets it again." to every stand-in refusal. Neither ever quotes the value.

- `Fake`: a printable ASCII character outside base64url (such as `#`) is a separator. When no key alphabet holds the
  whole value, the fake keeps each separator in its place and makes up the rest from the smallest alphabet holding
  what is left; the 64-bit floor counts only the made-up characters. The live machine's subscription token was 92
  characters with a `#` at 48, and it signed Claude Code in on the host, so it is a real format, not a bad paste.
  Ruling: a separator's position is not secret.

Tests. `TestAFakeKeepsASeparatorNoAlphabetHoldsWhereItIs`, `TestASignInIsKeptWithoutTheSpacesAroundIt`, `TestAFakeOfAValueWithASpaceSaysSo`; both failed before.

Not checked. A value already stored with a space must be set again; nothing rewrites stored values.
