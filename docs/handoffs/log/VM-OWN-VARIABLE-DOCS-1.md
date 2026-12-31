## VM-OWN-VARIABLE-DOCS-1: the microVM guide says how to hand over a variable of your own (31 December 2026)

Why. A person set an API token in the machine's own shell and an agent in a microVM could not read it. reet already
hands over any named value (`reet agent vm signin set NAME --to HOST`), but the guide showed only GitHub's and the AI
providers' keys, and did not say that the machine's environment never reaches a VM.

What changed. `docs/reet-microvms.md` has a section, "A variable of your own", under Sign-ins. No code changed.

Checked. The statements were read against `vmhost.ValidSignIn`, `vmegress.Rules.Decide` (a routed host is allowed) and
`terminalhost.HandedEnv`. The docs checks listed in the pull request were run. No Go or web test was run (docs only).

Left. The command was not run on a real host for this change. A plain shell in a VM still has no sign-ins in its
environment, on purpose (MICRO-VM-12); the guide now says so.
