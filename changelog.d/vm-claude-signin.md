- **Claude Code in a VM, signed in with an API key or a Claude plan**: a VM handed `ANTHROPIC_API_KEY` or
  `CLAUDE_CODE_OAUTH_TOKEN` now gives it to Claude Code in Claude Code's own files, so a session or chat starts signed
  in with nothing to answer, and a plan's token is no longer limited to inference. A VM is handed one Claude sign-in at
  a time: setting one stops handing the other. With the fence on, `reet agent vm signin claude` signs in to a Claude
  plan once, on the machine: the machine keeps and renews the sign-in, and each VM's proxy sends the current token in
  place of the stand-in the VM holds, trying once more after a refusal if the sign-in was renewed meanwhile. A request
  made after it has expired and could not be renewed is answered with a line saying to sign in again.
