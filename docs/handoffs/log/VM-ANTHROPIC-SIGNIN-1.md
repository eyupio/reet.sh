## VM-ANTHROPIC-SIGNIN-1: a Claude sign-in handed to VMs under the other name is refused and named (21 December 2026)

Why. In VM-KVM-RETEST-2, test A's chat answered "401 OAuth access token is invalid". The owner uses an Anthropic API
key on PROD_Snicket, but the machine hands its VMs only `CLAUDE_CODE_OAUTH_TOKEN`. Claude Code reads that name as a
subscription token and sends it as one, so an API key kept under it is refused by Anthropic. The proxy swapped the
key in as it should (`Authorization` and `X-Api-Key`); the name was what was wrong. Both kinds already work under
their own names: `ANTHROPIC_API_KEY` and `CLAUDE_CODE_OAUTH_TOKEN` are each routed to api.anthropic.com and let
through to the chat adapter.

What changed. `reet agent vm signin set` refuses an API key (`sk-ant-api…`) under `CLAUDE_CODE_OAUTH_TOKEN` and a
subscription token (`sk-ant-oat…`) under `ANTHROPIC_API_KEY`, naming the right one and keeping nothing.
`reet agent vm status`, with a Claude template, names one already kept under the wrong name and the two commands that
fix it. Neither says the value. `TestAnAnthropicSignInUnderTheOtherNameIsRefusedAndNamed` fails without it.
`go vet ./internal/scan` and `go test ./internal/scan`.

Reaches. The machine's reet, once it runs a build with this.

Next steps. On PROD_Snicket the owner runs `reet agent vm signin remove CLAUDE_CODE_OAUTH_TOKEN`, then
`reet agent vm signin set ANTHROPIC_API_KEY`, and test A is run again (VM-KVM-RETEST-2). Not checked live: that the
stored value there is an API key is the owner's word, not read.
