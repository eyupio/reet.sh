- **Setups**: undoing a restore that merged into your files now works with the snapshot (`reet setup rollback --last
  SNAPSHOT`), and an undo that stopped part way can be finished the same way. A merged MCP server keeps its own fields
  (its `env`, its address) under the saved ones. After a copy, a machine clears only its own fleet copy journals and
  keeps them for 90 days, so the journals of `reet setup restore` stay. You can keep up to 50 saved setups, and save the
  setup of your only machine before a second one is connected. A copy that carries both `opencode.json` and
  `opencode.jsonc` writes each to its own file, and a copy that was abandoned after a lost connection still tells you
  to check that machine.
