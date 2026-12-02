- **A long command in a chat is no longer taken for a stalled agent as it finishes**: a command that printed nothing for a
  long time could, rarely, be reported as "Still working: the provider may be retrying", or stop the whole turn with "The
  turn took too long", in the instant it ended. The idle clock now starts again when the command ends.
