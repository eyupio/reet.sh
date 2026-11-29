- **opencode usage from this machine's own store**: the Usage page now adds up what opencode recorded for each
  assistant message on the controller, per day and per model, with input, output, reasoning, cache read, cache write
  and the cost opencode stored. It reads `~/.local/share/opencode` (or `OPENCODE_DATA_DIR`), says which directory it
  read, and leaves out entries it cannot read. Days are UTC, and nothing is sent anywhere.
