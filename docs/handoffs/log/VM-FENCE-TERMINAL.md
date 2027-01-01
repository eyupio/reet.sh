## VM-FENCE-TERMINAL: plain terminals get the fenced guest’s proxy settings (1 January 2027)

The tmux server starts with a limited environment. An agent launch adds the proxy and CA settings through
HandedEnv. A plain terminal skips that step, even when it uses session-env --shell for project variables.
Tools started by hand could then try to resolve public names in a guest with no network device.

Manager.Create now passes the fixed guestFenceEnv entries to tmux for each new shell. This works with an
existing tmux server. Open a fresh terminal after updating the guest agent. Sign-ins still stay out of the
shell and the host still decides which destinations it allows.

Checked with real tmux and a simulated fence port. Shells with and without project variables lacked proxy
settings before the change and received them afterwards. Neither received the machine’s GH_TOKEN.
The full terminalhost suite passed with child reaping and system Git configuration disabled for Git commands.
Live provider requests in a running microVM were not tested.
