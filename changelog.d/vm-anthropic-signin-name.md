- **A Claude sign-in under the wrong name is caught**: `reet agent vm signin set CLAUDE_CODE_OAUTH_TOKEN` refuses an
  Anthropic API key, and `signin set ANTHROPIC_API_KEY` refuses a subscription token, naming the one to use, since
  under the other name Claude Code in a VM sends it the wrong way and Anthropic answers "OAuth access token is
  invalid". `reet agent vm status` names one kept that way before, never showing its value.
