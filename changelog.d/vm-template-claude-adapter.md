- **Claude starts in a reet microVM**: a template made with `--agent claude` now has the chat adapter a Claude session
  runs through, and the Node.js 22 it needs. Before, every Claude session in a VM failed with "cannot find the adapter
  its chat needs (claude-agent-acp)". Run `reet agent vm prepare --agent claude` again to get it.
