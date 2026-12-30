- **A long command no longer wipes the chat history**: a command that printed a lot, or one long reply, could push every
  earlier message out of a Gaffer chat, so after a reload only the last output was left. The chat now keeps the latest
  state of each command and each reply as one entry, and the conversation stays. When a very long chat does lose its
  oldest messages, a quiet line at the top of the log says so instead of a red warning. Long chats also use less of the
  page's time while a reply streams.
