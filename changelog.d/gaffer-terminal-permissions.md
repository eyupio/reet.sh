Gaffer can now work in a plain terminal session with a per-session permission: **read**, **propose** (ask before each
command) or **update** (run commands). The person can raise the grant when approving a command. The grant lives in
controller memory and returns to **read** after a restart. Pending command cards show the exact command, and a command
that follows untrusted terminal or tool text still waits for approval even on **update**.
