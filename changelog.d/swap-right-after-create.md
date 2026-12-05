- **Switching a session between chat and terminal right after starting it is no longer sometimes refused as busy**: a
  swap sent the moment a create (or a reattach, or an end) had answered could arrive before the machine had let go of
  the session, and was answered "conflict" with nothing changed. The session is now released just before the answer.
