- **A Factory pipeline no longer loses the worktree its first stage works in**: when a machine's connection dropped just as
  an agent started, reet could forget which folder that was and use your project's own folder in its place. Later stages
  then started without the first one's work, and the delivery checks read your checkout. A machine now says which folder
  each agent works in every time it reconnects, and until reet knows it the pipeline stops at **Check the machine**. A
  pipeline this already happened to has to be started again. Update reet on your machines to get the first part.
- **Reconnecting a chat, or switching it to the agent's terminal, never starts its agent in your own checkout**: with its
  worktree unknown for the same reason, both did. reet now says that the machine has not named the folder yet.
