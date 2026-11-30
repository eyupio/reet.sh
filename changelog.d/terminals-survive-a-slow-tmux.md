- **A slow tmux no longer takes a machine's terminals away**: when tmux took more than five seconds to answer (a busy
  machine, a flooded pane), the machine's agent closed its terminal manager for good. Every terminal then answered
  "terminal manager is closed" until the agent reconnected, while the machine still reported itself healthy. The agent
  now looks again a second later.
