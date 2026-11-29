- **A terminal notices a dead connection by itself**: after a laptop sleeps or the network changes, a terminal could
  go on saying it was live for minutes while what was typed was lost. The controller now pings each open terminal
  every 10 seconds, and a terminal that hears nothing for 25 seconds says "Connection interrupted. Your shell keeps
  running; input is paused." and reconnects. The controller also frees a terminal whose browser has gone within about
  20 seconds, so it is not left held open elsewhere.
