- **Share variables across microVMs**. Open Manage projects and expand Shared microVM variables to set a value once
  for all your microVM hosts. Each project's own values take precedence. The controller keeps an encrypted copy.

  A controller restart keeps shared variables in place. Restoring a backup reports any shared values that need
  to be entered again and queues removal of unreadable copies from hosts.
