- **A message you queue is sent when the agent finishes**: in a long OpenCode chat, or one with large edits, reet could miss
  that the agent had finished. The chat said Ready while your message stayed in the queue, and **Stop and send** then ended
  the chat and left you to press **Retry**. The end of a turn is no longer missed, and stopping never ends a chat whose agent
  is already idle. Update reet on your machines to get this.
- **Stop and send means it**: if a stop does have to end the chat, the message goes by itself once the chat reconnects.
- **A message typed after a failed turn is sent**, rather than refused until you press Retry. A chat that is still reopening
  after a restart keeps its queued messages, and the queue says plainly when a message was not sent.
