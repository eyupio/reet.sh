- **Keep Claude Code environment for reet sessions**: a machine that sets `ANTHROPIC_CUSTOM_HEADERS` (for an
  organisation-scoped key's workspace header) or `CLAUDE_CODE_ENTRYPOINT` before it installs or refreshes its services
  now keeps them, so Claude Code started from reet, including Gaffer's Claude adapter, sends them too.
