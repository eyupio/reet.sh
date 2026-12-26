- **Continue with history works for a chat that ran in a worktree**: it was refused, saying the chat's history or its folder
  was not right. The new chat opens in the same worktree and stays in the same project. If reet never learned which folder
  the worktree was, it now says so, rather than starting the chat in your own checkout.
- **A worktree is never removed while a session still works in it**: a clean-up, or removing the session that made it, could
  delete the folder a continued session was working in. It is now kept until that session has ended.
